# Scripts

Standalone utilities for kit authors and maintainers. Each script is self-contained — no module dependencies outside the Go standard library — so it can be run directly via `go run` without pulling in the rest of `sbx-kits-contrib`.

## `migrate-v1-to-v2.go` — v1 → v2 spec.yaml migration

Mechanical converter for kit authors moving from schemaVersion 1 to schemaVersion 2 of the unified kit spec. The script reads a kit's `spec.yaml`, applies the renames and shape changes that landed across the v2 migration's phases, writes the result back in place, and leaves a `.bak` of the original.

### Usage

```bash
go run scripts/migrate-v1-to-v2.go <path-to-kit-directory>
```

For a kit at `~/work/my-kit/`:

```bash
go run scripts/migrate-v1-to-v2.go ~/work/my-kit
```

The script writes:

- `~/work/my-kit/spec.yaml` — rewritten in place
- `~/work/my-kit/spec.yaml.bak` — copy of the original

If the spec is already v2 (no transforms apply), the script prints `no changes needed in <path>` and exits cleanly without writing a `.bak`. Running on a directory where `spec.yaml.bak` already exists is refused — clean the previous backup before re-running.

### What it migrates

The script loads a kit through the same normalization pass the engine itself
uses, then re-emits it in v2 form — so it picks up every v1→v2 field rename
that pass knows about, not a separately-maintained list. That includes (among
others): `kind: agent`→`kind: sandbox`, the `agent:`→`sandbox:` block,
`memory:`/`agentContext:`→`agentInstructions.content`, the
`entrypoint`/`command` split, the network/credentials surfaces unifying into
`permissions.network`/`credentials[]`, `commands:`→`setup:`, and
`tmpfs:`/`volumes:` normalization. See
[`spec/SPEC-v2.md`](../spec/SPEC-v2.md) for the full v1→v2 field reference,
and [`skills/kit-author/topics/v1-migration.md`](../skills/kit-author/topics/v1-migration.md)
for a worked-example migration walkthrough.

### What it doesn't migrate

- **Engine-side workspace state** — sandboxes you've already created will have a `kits-memory/` directory in their workspace. The engine handles that rename transparently on the next kit add/run; no need to migrate it manually.
- **The `settings:` block** — in v2 the per-kit container-settings behavior is lifted into the kit's own `setup.install`/`setup.startup` entries, not a spec-level field. The script can't auto-translate it (the v2 replacement is kit-side setup, not spec data), so it prints the settings deprecation/lift notice when it encounters a `settings:` block and leaves the rest of the spec transformed. See `skills/kit-author/topics/v1-migration.md`'s manual-migration section for the recipe and a before/after example.

### Tests

```bash
go test ./scripts/...
```

Golden-file tests live under `scripts/testdata/` — one v1 input fixture and one v2 expected fixture per scenario. To add a new transform: drop the v1 form into the input fixture, the expected output into the expected fixture, and the test compares byte-for-byte. The fixture format preserves comments, blank lines, and block-scalar formatting so the migration's whitespace fidelity is part of the contract.

## `discover-kits.sh` — what counts as a kit

Prints every kit directory at the repo root, one per line, sorted. A kit is any
directory holding a descriptor named after itself — `<dir>/<dir>.yaml`.

```bash
./scripts/discover-kits.sh
```

There is no registration list, so adding a kit needs no change here or in any
caller (`build-and-publish-kits.yml`, `hub-overview.yml`, `tck.yml`). The
matching-stem rule is also what keeps `spec/`, `tck/`, `scripts/` and `skills/`
out without an ignore list: they hold no file named after themselves, so they
are not kits by construction rather than by exception.

A name is also checked against `check-kit-name.sh` below; a refusal fails the
listing rather than silently dropping the directory.

## `check-kit-name.sh` — names that would publish over something else

Refuses a kit name ending in `-kit` or `-image`. Exit 0 usable, 1 reserved,
2 usage.

```bash
./scripts/check-kit-name.sh claude        # ok
./scripts/check-kit-name.sh claude-kit    # refused
```

A v3 kit publishes as `<registry>/<namespace>/<name>`, and `-kit` / `-image`
are the v2 scheme's two names for one kit, frozen at their last publish from
the `v2` branch, in the same `sbx` namespace. So `foo-kit` would resolve to
`sbx/foo-kit` and overwrite the v2 artifact belonging to `foo`.

The rule lives in one file because it has to hold at three moments:
`discover-kits.sh` lists kits, and `publish-kit.sh` and `kit-meta.sh` compose a
reference from an argument. The last two are not fed by discovery, so a guard
in the lister alone would not cover a hand-run `publish-kit.sh claude-kit`.

## `kit-version.sh` — the version a kit publishes under

Resolves the version that becomes the kit's image tag. One resolver, so
`publish-kit.sh` and anything else that asks cannot disagree about what a kit's
version is.

```bash
./scripts/kit-version.sh claude     # 2.1.267
./scripts/kit-version.sh --all      # every kit, with where the number came from
```

Four sources, first match wins: a literal top-level `version:`; a
`version: "${{ kit.args.<name> }}"` reference resolved to that arg's `default:`;
an arg named `version` with no `version:` field at all; or a single pinned
`provides: ["<tool>@<version>"]` entry. The last three are the same statement at
decreasing levels of indirection — *this kit's version is the version of the
thing it provides* — which is why they are all accepted. A kit answering to none
of them cannot be published and fails loudly rather than being tagged with an
invented number.

`--all` exits non-zero if any kit is unresolvable, which is how
`build-and-publish-kits.yml` gates every kit's publish on it.

## `publish-kit.sh` — build and push a kit

Publishes one kit as an image to `<registry>/<namespace>/<kit>`, tagged
with its resolved version and (unless `MOVE_LATEST=false`) the rolling tag, both
from one `docker buildx build` so they cannot resolve to different digests.
`publish-one-kit.yml` is wiring around this; the command line is here so it can
be exercised without pushing a branch and waiting for CI:

```bash
DRY_RUN=1 scripts/publish-kit.sh claude     # build it, push nothing
scripts/publish-kit.sh claude               # build and push
```

`REGISTRY`, `IMAGE_NAMESPACE` and `IMAGE_TAG_LATEST` default to
`docker.io`, `sbx` and `latest`. A real run needs a
`docker login` to the namespace; nothing else has to be installed, because the
kit frontend is named on the descriptor's first line and BuildKit pulls it.

A dry run still **builds** — with `--output type=cacheonly` instead of `--push`.
That is the whole value of the pull-request run: the frontend validates the
descriptor as part of the build, so a dry run that stopped at "resolved the tag"
would let a kit that cannot build report green and fail on merge.

Note that `<version>` is not an immutable tag. The nightly rebuild re-pushes it
over fresh upstream content, which is the point of the nightly — pin a digest,
not a version, if you need the bytes to hold still.

## `verify-kit-image.sh`: is the built image launchable?

Builds a `kind: workload` kit for one platform (`VERIFY_PLATFORM`, default
`linux/amd64`) into the local daemon and checks the image config, as the
image's own user: the launch binary (ENTRYPOINT, else CMD) resolves on PATH (or
is an absolute path a `path:` entry in the kit's descriptor writes), the user is
set and not root, the `com.docker.sandboxes.flavor` label equals the kit name,
and a `start-docker=true` label is backed by `dockerd`, `docker` and
`containerd`. The kit frontend copies the recipe's image config as-is. It
rejects only a workload with neither ENTRYPOINT nor CMD, so it checks none of
the rest.

```bash
scripts/verify-kit-image.sh claude                    # build, check, remove the image
IMAGE=myimage:tag scripts/verify-kit-image.sh claude  # check an existing image
```

Every failed assertion prints one `FAIL <kit>: ...` line with the observed value,
and the script exits 1 after running all of them. A `kind: mixin` kit is skipped
(exit 0). A `kind: set` kit fails with its own message: the script reads
the authored `kind:`, and a set's derived kind is recorded only in the
published manifest, which `--load` does not keep. Any other `kind` is a
failure. `BUILDER`, `CACHE_FROM` and `NO_CACHE` are passed to buildx as
in `publish-kit.sh`; `KIT_ROOT` overrides the directory holding
`<kit>/<kit>.yaml`.
`publish-one-kit.yml` runs it before publishing, on pull requests too.

## `kit-dependents.sh`: which kits build on a base?

Prints, as a JSON array, the discovered kits whose recipe builds `FROM` or
`ARG BASE_IMAGE=` on `<registry>/<namespace>/<base>`. The recipe is the
descriptor's inline `build:` block, the file its `dockerfile:` field names, or
any `<kit>/*.dockerfile`.
`build-and-publish-kits.yml` uses it to rebuild dependents after their base.

```bash
scripts/kit-dependents.sh shell          # for example: ["claude","goose"]
REGISTRY=ghcr.io scripts/kit-dependents.sh shell
```

`REGISTRY` and `IMAGE_NAMESPACE` default as in `publish-kit.sh`; `KIT_ROOT`
overrides the directory scanned. The header of the script lists the matching
rules. The output is `[]` when nothing matches, and the exit code is 2 for a
usage error and 1 when discovery refuses the root. Tests run with
`go test ./scripts/...`, against fixtures in
`scripts/testdata/kit-dependents/`.

## `kit-waves.sh`: cut a kit list into waves

Sorts a list of kits (`LC_ALL=C`), drops duplicates, and cuts it into waves of
at most 10: wave 1 is the first 10 kits, wave 2 the next 10, and so on. It
prints two lines, which also go to `$GITHUB_OUTPUT` when that is set:

```console
$ KITS='goose claude' scripts/kit-waves.sh
waves=[{"wave":1,"kits":"[\"claude\",\"goose\"]"}]
wave-count=1
```

`waves` is a JSON array with one entry per wave that holds a kit, made to be
the `include` of a matrix. `kits` in an entry is a JSON array written as a
string, so a workflow passes it on as it is to an input that takes a JSON array
of kits. `wave-count` is the number of entries. No kit is `waves=[]` and
`wave-count=0`.

```bash
KITS='["goose","claude"]' scripts/kit-waves.sh       # a JSON array
KITS="$(scripts/discover-kits.sh)" scripts/kit-waves.sh   # or names split by whitespace
```

`tck.yml` runs it in `detect-changes`. Each lane is then one job: a matrix
over `waves` with `max-parallel: 1`, where a leg calls the reusable workflow
that holds the per-kit jobs. A leg calls a workflow and needs no runner of its
own, so the per-kit jobs of a wave are expected to be created only when that
wave's call starts, and a lane then never holds more than 10 of them. A single
matrix over every kit creates all its jobs at once, and a cap on how many run
only holds them. The comment at the top of `tck.yml` says how to check the
expectation on a run. A matrix over no entry is an error, so a lane job checks
`wave-count` before it reads `waves`.

The wave size is the one setting, `WAVE_SIZE` at the top of the script. GitHub
allows one matrix 256 jobs, so more than 256 waves (2,560 kits at a size of 10)
is exit 1, with a message that says to raise `WAVE_SIZE`, and prints nothing: a
kit must never be dropped in silence. Exit 2 is a `KITS` that starts with `[`
but is not one JSON array of names.

`build-and-publish-kits.yml` and `hub-overview.yml` cut their kit lists with it
the same way. `kit_waves_test.go` tests the output and checks that every lane
job of the three workflows runs its waves one at a time.

## `sweep-kits.sh`: the kits a full sweep tests

Prints `kits=<JSON array>` for a run that tests kits whether or not they
changed: the scheduled run of `tck.yml`, and a manual one.

```bash
scripts/sweep-kits.sh                       # every kit
KITS='goose, claude' scripts/sweep-kits.sh  # only these
```

With no `KITS` it is every kit `discover-kits.sh` lists. Otherwise the names,
separated by whitespace or commas, each have to be a discovered kit. A name
that is not one is exit 1 and names it, because the list of a manual run is
typed by hand. `KIT_ROOT` overrides the directory scanned.

## `install-sbx.sh` — install the sbx CLI

```bash
GITHUB_TOKEN=… scripts/install-sbx.sh            # rc, the default
GITHUB_TOKEN=… scripts/install-sbx.sh nightly    # nightly
GITHUB_TOKEN=… scripts/install-sbx.sh v0.12.3    # pinned
```

Prints the directory to add to `PATH` on stdout, so CI can do
`./scripts/install-sbx.sh >> "$GITHUB_PATH"`. Linux only.

The default is `rc` rather than the stable line, and that is not a preference:
a stable `sbx` has no v3 kit load path, so it cannot run anything in this
repository. Pass `release` only to test that assumption on the day it changes.

## `test-kit.sh` — conformance for one kit

```bash
./scripts/test-kit.sh <kit>                  # build to an OCI layout, judge with kit-tck
./scripts/test-kit.sh --validate-only <kit>  # build only, no artifact, no kit-tck
./scripts/test-kit.sh --ref <reference>      # judge an already-published kit
```

Builds the kit into a throwaway OCI layout and hands it to `kit-tck`, so it
needs no registry and runs on a pull request. The frontend validates the
descriptor during that build, which is why `--validate-only` is a meaningful
check on its own and the only one available without access to `kit-tck`'s
(currently private) repository.

## `test-kit-e2e.sh` — run one kit under a scoped daemon

```bash
./scripts/test-kit-e2e.sh <kit>
```

Drives `sbx run` against a throwaway workspace under a scoped app name with a
`deny-all` default policy, so a kit's declared egress is tested rather than
assumed. A blocked request fails the run unless the host is listed in the kit's
`testdata/e2e-expected-blocked` (telemetry, update checks: the user's call to
open). A mixin is composed onto a resolved base automatically. Needs an `sbx`
that understands v3 kits — see `install-sbx.sh` above — and Docker Hub
credentials for the scoped daemon.

## `sbx-runtime-backend.sh`: turn the Runtime backend on, and prove it

```bash
scripts/sbx-runtime-backend.sh
```

Runs `sbx settings set feature.runtime-backend true`, then `sbx daemon
restart`, then `sbx diagnose --format json`, all scoped to `APP_NAME` as in
`test-kit-e2e.sh`. The diagnosis has to say `backend: runtime` on its stdout,
in any letter case, with or without the quotes JSON puts around the key and the
value, with `backend` as the whole key and `runtime` as the whole value.
Otherwise the script prints what the diagnosis said and fails with "backend not
proven": a build can accept the setting and still start the classic backend,
and results from it must not be reported as Runtime results. `e2e.yml` runs it
for `backend: runtime`, after the Docker Hub sign-in.

## `hub-pull-login.sh`: sign in to Docker Hub for pulls

```bash
HUB_USERNAME=... HUB_TOKEN=... scripts/hub-pull-login.sh
```

Signs the Docker CLI in with the project's read-only Hub account, so the pulls
of a CI job (the buildx builder image, base images) do not depend on the
sign-in a hosted runner comes with. CI runs it before `setup-buildx-action` in
the conformance, e2e and publish jobs. With no username or token, as on a pull
request from a fork, it does nothing. A failed login is retried, because Hub
answers 429 when many jobs sign in at once.

## `hub-repo-ready.sh` — does a Hub repository hold anything?

```bash
scripts/hub-repo-ready.sh sbx/claude
```

Prints `ready=true` or `ready=false`. The overview sync asks this first: Hub only
renders an overview for a repository with at least one image, and PATCHing an
absent one fails, so a kit awaiting its first publish is skipped rather than
failing the job.

Unauthenticated, so a **private** repository reads as not-ready — it 404s exactly
like an absent one. That is the safe direction to be wrong in. A transport
failure exits non-zero rather than reporting `false`, so a flaky network shows up
as something to investigate instead of a silently skipped sync.

## `hub-logo.sh` — sync one kit's logo to its Hub repository

```bash
DRY_RUN=true scripts/hub-logo.sh claude     # resolve, validate, compare; upload nothing
scripts/hub-logo.sh claude                  # needs HUB_USERNAME / HUB_TOKEN
```

Downloads the descriptor's `iconUrl` and uploads it to the kit's Hub repository
through Hub's media endpoint. No `iconUrl` is a skip; an `iconUrl` that is the
repository's own Hub logo URL is a skip too (nothing to mirror). Fetches what
Hub serves and uploads only when the bytes differ, or when `FORCE=true`. The
upload is the raw image body with its MIME type as `Content-Type`, which is the
shape Hub's media endpoint accepts (a multipart form is rejected).

A logo that cannot be used is **refused**, which is a different outcome from an
error. These are all the refusals. The first group is the script's local
checks. They run before logging in, so a dry run reports them:

- the `iconUrl` is not an `https://` URL (the scheme in any case). Nothing else is downloaded, and a
  redirect that leaves https is not followed (that one is an error, exit 1);
- the `iconUrl` answers 404 or 410;
- the file is empty, or over `MAX_LOGO_BYTES` (1 MiB);
- the file is neither PNG nor SVG by content;
- it is a PNG without an IHDR header;
- it is a PNG wider or taller than `MAX_LOGO_PIXELS` (1000; Docker Hub answers
  `maximum logo size is 1000x1000`);
- it is an SVG with NUL bytes (UTF-16, or not text);
- it is an SVG with an entity or attribute-list declaration (the bytes
  `<!ENTITY` or `<!ATTLIST`);
- it is an SVG that the XML parser cannot read as UTF-8 up to its root
  element: malformed, or cut short before the root's tag ends. Only the root
  element is read. What follows its tag is not checked;
- it is an SVG whose root element is not `svg`. The root may have no
  namespace or be in the SVG namespace, under any prefix (`<svg:svg>` is
  fine). `<SVG>` and an `<svg>` inside `<html>` are refused;
- it is an SVG root without both a `width` and a `height` as plain pixel
  numbers (`64`, `64px`, `25.5`), over 0 and at most `MAX_LOGO_PIXELS`. `100%`,
  `1em` and `24pt` are refused. A `viewBox` is not a size: a root with a
  `viewBox` and no `width` and `height` is refused (Docker Hub answers
  `invalid svg height` for a root without a size).

The last refusal is Docker Hub's, and only a real run can meet it:

- Docker Hub answers the upload with 400, 413, 415 or 422. Its reason is reported.

Two of the local checks repeat rules Docker Hub has refused logos over: the PNG
pixel limit and the SVG root without a size. The others are this script's own
rules. A logo that passes a dry run has passed the local checks. Docker Hub has
not seen it, and can still refuse it at the upload.

The file is uploaded as it was downloaded, or not at all. The script never
resizes or rewrites a logo.

The script needs `curl` and `jq`. For an SVG it also needs `python3`, standard
library only, which reads the root element. Without `python3` an SVG logo is an
error (exit 1), not a refusal.

`ON_REFUSAL` decides what a refusal does. `fail`, the default, is exit 3: the
pull-request leg of `hub-overview.yml` uses it, so a logo that breaks a local
check fails the pull request that adds it. That leg runs for the kits the pull
request builds, after their dry-run build succeeds. A pull request that changes
this script or `hub-overview.yml` runs it for every kit. `warn`
is exit 0 with `action=refused`: the default-branch leg uses it, so a refused
logo does not fail an overview job whose README sync has already succeeded. Under GitHub Actions a refusal also prints an
`::error::` or `::warning::` annotation and adds a line to the job summary, both
naming the kit and the rule.

Prints `source=`, `action=` (`uploaded`, `unchanged`, `skipped`, `dry-run`,
`refused`) and `detail=` for `$GITHUB_OUTPUT`. Exit 1 is a transport or Hub
error (a failed login, a 401, 403 or 5xx at the upload, a download that fails
for any reason other than 404 or 410, no `python3` for an SVG) under either policy, 2 a usage or kit
error, 3 a refused logo.
`HUB_API` points it at a stand-in server; `hub_logo_test.go` runs it against one,
over TLS, because an `iconUrl` has to be https.
Logo files are not kept in this repository, on purpose.

## `kit-meta.sh` — Hub-facing metadata from a descriptor

Reads a kit's Hub-facing metadata out of its `<kit>/<kit>.yaml`: the repository
name, the title and the short description. `hub-overview.yml` consumes it.

```bash
scripts/kit-meta.sh claude
```

Only a **top-level** `displayName:`/`description:` counts — several kits carry
an indented `description:` on a build arg or a credential, and those describe a
field, not the kit. Most v3 descriptions are `>-` folded block scalars over
several lines, so the value is folded to one line before being capped at Hub's
100-character limit here, rather than surfacing as an API error mid-publish.

A v3 kit is one image, so there is one Hub repository per kit. The
`image-repository=`/`image-short-description=` keys that described v2's separate
`<kit>-image` repository are no longer emitted; `hub-overview.yml` already
treats an absent `image-repository` as "nothing to sync", so its base-image
steps skip cleanly.
