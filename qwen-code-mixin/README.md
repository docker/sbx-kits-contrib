> [!NOTE]
> <strong>Experimental: Sandbox Kit v3</strong>
>
> This kit uses the experimental [Sandbox Kit specification](https://github.com/docker/sandbox-kit-spec), specifically [v3](https://github.com/docker/sandbox-kit-spec/blob/main/docs/spec/SPEC-v3.md). The format and runtime behavior may change before v3 is stable.

# qwen-code-mixin

[Qwen Code](https://github.com/QwenLM/qwen-code), Alibaba's open-source
terminal coding agent, as a `kind: mixin` kit: an overlay you layer onto a
workload of your choice, instead of a sandbox image of its own. The workload
form is [`../qwen-code`](../qwen-code).

## Prerequisites

- An `sbx` release that loads v3 kits (a release candidate or nightly, not the
  stable line).
- An API key for one backend, bound on the host. The table is the same as the
  workload's:

| You have | Bind it with | Add |
| --- | --- | --- |
| A Model Studio (DashScope) pay-as-you-go key, Singapore | `sbx secret set dashscope` | nothing, this is the default |
| The same, Beijing or Virginia | `sbx secret set dashscope` | `--kit-arg provider=modelstudio-cn` or `modelstudio-us` |
| A Model Studio **Coding Plan** key (`sk-sp-…`) | `sbx secret set bailian-coding-plan` | `--kit-arg provider=coding-plan-intl` or `coding-plan-cn` |
| A QwenCloud key | `sbx secret set qwencloud` | `--kit-arg provider=qwencloud-intl` or `qwencloud-cn` |
| An OpenRouter key | `sbx secret set openrouter` | `--kit-arg provider=openrouter` |

The default model is `qwen3.7-plus` (`qwen/qwen3.7-plus` on OpenRouter);
choose another with `--kit-arg model=<id>`.

## Usage

A mixin lands on a workload, so name one. The plain shell workload is the
simplest base:

```console
sbx run docker.io/sbx/shell:latest --kit docker.io/sbx/qwen-code-mixin:latest .
```

Or alongside another agent, so both are available in one sandbox:

```console
sbx run docker.io/sbx/claude:latest --kit docker.io/sbx/qwen-code-mixin:latest .
```

Or from a git URL targeting this repo, or a local clone:

```console
sbx run shell --kit "git+https://github.com/docker/sbx-kits-contrib.git#dir=qwen-code-mixin" .
sbx run shell --kit ./qwen-code-mixin .
```

The base keeps its own launch command, so nothing starts Qwen Code for you.
Run it from the shell:

```console
qwen            # interactive
qwen --yolo     # auto-approve tool calls, as the workload kit does
qwen -p "..."   # one-shot, headless
```

Composing this kit *and* `../qwen-code` is refused: both provide `qwen-code`,
and one capability name has one owner.

## What it carries

- **Qwen Code on its own Node.** The overlay is `/opt/qwen-code` (a pinned,
  checksummed Node 24 runtime and the npm package installed against it) plus a
  launcher at `/usr/local/bin/qwen` that runs the package with that Node by
  absolute path. It needs nothing from the base except `/bin/sh` and glibc. It
  does not touch the base's own `node`, `npm` or global npm prefix.
- **The four optional provider credentials** (`dashscope`,
  `bailian-coding-plan`, `qwencloud`, `openrouter`), each proxy-managed, and
  the runtime egress to their endpoints. The real key never enters the
  sandbox.
- **The install hook** that writes `~/.qwen/settings.json` from the `provider`
  and `model` args, if the file does not already exist, with auto-update and
  usage statistics off.
- **The startup hook** that registers the sandbox's MCP gateway, when there is
  one, with `qwen mcp add`.
- **`QWEN_USAGE_STATISTICS_ENABLED=false`** and
  **`QWEN_CODE_SUPPRESS_YOLO_WARNING=1`** in the environment.

[`../qwen-code/README.md`](../qwen-code/README.md) explains the credentials,
the seeded configuration and the network policy in full. They are identical
here.

## How it differs from the workload

- **It brings its own Node.** The workload installs into the template's Node,
  which it can check at build time. A mixin cannot see the base it lands on,
  and Qwen Code needs Node 22 or later. The overlay therefore carries Node
  24.23.0, checked against the SHA-256 from nodejs.org.
- **No launch command.** The mixin sets no `ENTRYPOINT`, so `--yolo` is yours
  to pass.
- **No session verbs.** `agent-sessions@1` appends to the workload's launch
  command, which under a mixin is the base's.
- **No profile filename.** `agent-context@1`'s `filename` is workload-only, so
  this kit contributes only the guidance text. Qwen Code reads both `AGENTS.md`
  and `QWEN.md`, so whichever file the base workload uses reaches it.
- **Same release.** `version` pins the same `@qwen-code/qwen-code` release as
  the workload. Bump both in the same change.

## How the install works

The recipe's build stage downloads the official Node tarball for the target
architecture, verifies it, and unpacks it into `/opt/qwen-code/node`. It then
runs `npm install -g --prefix /opt/qwen-code @qwen-code/qwen-code@<version>`
with that Node's npm and writes the launcher. Everything is owned by root,
because npm tarballs keep their publisher's uids, and on an unknown base those
uids can belong to real accounts.

The version check runs after the overlay is copied onto a clean base. It runs
as the agent user, with no network and with `PATH` emptied. `qwen --version`
has to print exactly the pinned version. Emptying `PATH` means the base's own
Node cannot stand in for the overlay's.

npm 11 skips `@qwen-code/audio-capture`'s install script and warns about it.
That script only looks for a microphone prebuild, which ships in the package
anyway, and its failure is non-fatal by design. A sandbox has no microphone.

## How it was verified

- Built through the v3 frontend and read back from an OCI layout:
  `provides: qwen-code@0.29.7`, kind `mixin`, no `sbx@1`, no session verbs.
- Composed onto a bare `ubuntu:24.04` with no Node installed, as uid 1000:
  `qwen --version` printed `0.29.7`, and every file in the overlay is owned by
  root.
- On that composition, the hooks from the built descriptor passed the same
  checks as the workload's: all eight providers, an explicit model, an
  existing file left alone, an unknown provider rejected, and the gateway
  registered twice without changing other keys. `qwen --yolo -p` against a
  recording endpoint sent the seeded model with
  `Authorization: Bearer <value of envKey>`.
- Composed onto `docker/sandbox-templates:shell-docker`: `qwen` resolves to
  the overlay's launcher, and the base's Node 22 and npm prefix are unchanged.

Not verified here: a run through `sbx` itself with a live key, and the
`linux/arm64` build. The arm64 Node checksum was checked against the actual
download.

## Cleanup

The kit writes nothing to the host. Remove a stored key with, for example,
`sbx secret rm dashscope`.
