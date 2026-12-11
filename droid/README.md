> **This v2 kit is discontinued. Use [`docker.io/sbx/droid`](https://hub.docker.com/r/sbx/droid) instead**, the Sandbox Kit v3 version, maintained as a Docker Hardened Image.
>
> This copy is the older Sandbox Kit v2 build, frozen on the `v2` branch: no fixes, no builds, no releases. sbx does not mix v2 kits with v3 kits or the built-in agents, so `#ref=v2&dir=droid` is only an option when every kit in the sandbox, the agent included, is v2.
>
> Details: [docker/sbx-kits-contrib#550](https://github.com/docker/sbx-kits-contrib/issues/550).

# droid

A standalone sandbox kit (`kind: sandbox`, `schemaVersion: "2"`) for
[Droid CLI](https://docs.factory.ai/cli/getting-started/quickstart), Factory's
agentic coding CLI. The kit runs `droid` as the entrypoint and authenticates
through a single credential the sandbox proxy resolves per request: an
`apiKey` if `FACTORY_API_KEY` is set on the host, or an interactive OAuth
device/token flow otherwise.

Droid was previously a built-in `sbx` agent, run as `sbx run droid`. This kit
replaces that, and is backed by a base image built from the
[`Dockerfile`](./Dockerfile) in this directory rather than by the
`docker/sandbox-templates` release train.

## Prerequisites

Either of these works — you do not need both:

- `FACTORY_API_KEY`, exported on your host — a Factory API key. The proxy
  injects it as `Authorization: Bearer <token>` on outbound requests to
  `api.factory.ai`, `app.factory.ai`, and `relay.factory.ai`.
- Nothing set at all — Droid falls back to its own OAuth device/token flow
  against `api.workos.com`, handled inside the sandbox at first use.

## Usage

```console
sbx run --kit "docker.io/sbx/droid-kit:latest" droid
```

Or from a git URL targeting this repo:

```console
sbx run --kit "git+https://github.com/docker/sbx-kits-contrib.git#ref=v2&dir=droid" droid
```

Or with a local clone of this repo:

```console
sbx run --kit ./droid/ droid
```

The trailing `droid` is required, not redundant: for `kind: sandbox` kits,
`sbx` enforces that the agent name matches the kit's own `name`.

## Passing arguments

The entrypoint is a bare `droid`, with no default flags — unlike some other
kits here, arguments you pass are not appended to anything.

## How auth works

The kit declares one credential, `droid`, with both an `apiKey` and an
`oauth` block:

- `apiKey` holds `FACTORY_API_KEY`, injected as `Authorization: Bearer <token>`
  into `api.factory.ai`, `app.factory.ai`, and `relay.factory.ai`.
- `oauth` points at Factory's WorkOS-backed token endpoint
  (`api.workos.com/user_management/authenticate`), used for the interactive
  device/token-exchange flow when no `apiKey` is bound.

When both are declared on one credential, the `apiKey` takes precedence
whenever it resolves — a host with `FACTORY_API_KEY` bound never triggers the
interactive flow. The spec also carries a `skipIfEnv: [FACTORY_API_KEY]` entry
under `oauth`, inherited unchanged from the built-in agent's spec, but it has
no effect here: it's a host-env-driven shortcut that only applies to older,
non-binding kit schemas, not to this kit's binding-driven credential
resolution. It's kept for parity with the built-in spec rather than dropped.

> [!NOTE]
> Unlike most apiKey-based kits here, this kit does not set
> `apiKey.proxyManaged`. That flag sets `FACTORY_API_KEY` to a sentinel whether
> or not a credential is bound, which would leave Droid always believing it has
> a key and stop the OAuth device flow above from ever running. `claude` and
> `cursor` omit it for the same reason. The proxy still substitutes the real key
> on the three domains listed above; the kit simply does not advertise a key
> when none is bound.

## Network policy

`permissions.network.allow` mirrors every domain the credential block injects
into or resolves against, plus the apt sources the base image ships with
(needed because the startup hook runs `apt-get update`, which fails wholesale
if any configured source is unreachable).

> [!IMPORTANT]
> This list has not been verified end-to-end under `sbx policy init deny-all`
> from this repo. Droid CLI may reach further hosts (telemetry, self-update,
> the extension registry) that aren't captured yet. If something fails under
> deny-all, inspect what was blocked and widen the list:
>
> ```console
> $ sbx policy log
> ```
>
> then add the reported hosts to `permissions.network.allow` in `spec.yaml`.

## Base image

Unlike a `kind: mixin` kit, which layers onto the image of the agent it is
composed with, a `kind: sandbox` kit *is* the whole environment, so it names the
image the sandbox boots from. This kit builds and publishes its own, from the
`Dockerfile` in this directory.

The image is **`docker.io/sbx/droid-image`**, built on
`docker.io/sbx/shell-docker-image`, so it carries a Docker engine and
requests Docker-in-Docker.

The `-image` suffix distinguishes the base image from the kit itself: the kit
itself is published as an OCI artifact at `docker.io/sbx/droid-kit` (see
[Usage](#usage) above).
The name is derived from the kit directory and enforced repo-wide — see
[PUBLISHING.md](../PUBLISHING.md#naming).

There is no flavour suffix and no dockerless variant. The sandbox templates
distinguish `droid` from `droid-docker` because a user picks a template
directly, but a kit picks its own image — so the Docker-in-Docker detail never
reaches the user, just as `sbx run droid` already resolves to the Docker
flavour today. And a `kind: sandbox` kit names exactly one `sandbox.image`, so
a second image would be unreachable without a second kit to consume it.

### Building and publishing

How the image is named, tagged, verified and pushed is the same for every kit
in this repo that builds its own image — see
**[PUBLISHING.md](../PUBLISHING.md)** for the pipeline, the tagging scheme,
the coordinates, and the Docker Hub OIDC setup. Only the droid-specific parts
are below.

### Building locally

```console
docker build -t docker.io/sbx/droid-image:latest droid
```

`BASE_IMAGE` is a build arg, so the base can be re-pointed or digest-pinned
without editing the `Dockerfile`: `--build-arg BASE_IMAGE=…` accepts a tag or a
digest.
