> [!NOTE]
> <strong>Experimental: Sandbox Kit v3</strong>
>
> This kit uses the experimental [Sandbox Kit specification](https://github.com/docker/sandbox-kit-spec), specifically [v3](https://github.com/docker/sandbox-kit-spec/blob/main/docs/spec/SPEC-v3.md). The format and runtime behavior may change before v3 is stable.

# qwen-code

A workload kit (`kind: workload`, `schemaVersion: "3"`) for
[Qwen Code](https://github.com/QwenLM/qwen-code) (`qwen`), Alibaba's
open-source terminal coding agent. The kit ships Qwen Code in its layers,
configures it for the model backend you pick, keeps your provider key on the
host through the sandbox proxy, and runs `qwen --yolo` when you attach.

The declarations live in [`qwen-code.yaml`](./qwen-code.yaml); the recipe
beside it ([`qwen-code.dockerfile`](./qwen-code.dockerfile)) is where the
install happens. To layer Qwen Code onto another workload instead of making it
the whole environment, use [`../qwen-code-mixin`](../qwen-code-mixin).

## Prerequisites

- An `sbx` release that loads v3 kits (a release candidate or nightly, not the
  stable line).
- An API key for one of the backends below, bound on the host under the
  service name in the table. `sbx secret set` prompts for the key; never pass
  it as an argument.

| You have | Bind it with | Create the sandbox with |
| --- | --- | --- |
| An Alibaba Cloud Model Studio (DashScope) pay-as-you-go key, Singapore | `sbx secret set dashscope` | nothing, this is the default |
| The same, Beijing or Virginia region | `sbx secret set dashscope` | `--kit-arg provider=modelstudio-cn` or `modelstudio-us` |
| A Model Studio **Coding Plan** key (`sk-sp-…`), international | `sbx secret set bailian-coding-plan` | `--kit-arg provider=coding-plan-intl` |
| The same, China | `sbx secret set bailian-coding-plan` | `--kit-arg provider=coding-plan-cn` |
| A QwenCloud key, international or China | `sbx secret set qwencloud` | `--kit-arg provider=qwencloud-intl` or `qwencloud-cn` |
| An OpenRouter key | `sbx secret set openrouter` | `--kit-arg provider=openrouter` |

The default model is `qwen3.7-plus` (`qwen/qwen3.7-plus` on OpenRouter). Pick
another with `--kit-arg model=<id>`, for example
`--kit-arg model=qwen3-coder-plus`.

## Usage

```console
sbx run docker.io/sbx/qwen-code:latest .
```

With a different backend:

```console
sbx run docker.io/sbx/qwen-code:latest --kit-arg provider=coding-plan-intl .
```

Or from a git URL targeting this repo:

```console
sbx run "git+https://github.com/docker/sbx-kits-contrib.git#dir=qwen-code" .
```

Or with a local clone of this repo:

```console
sbx run ./qwen-code .
```

Attaching drops you into Qwen Code. Nothing is downloaded when the sandbox is
created: Qwen Code is in the kit's image.

Headless, through the kit's `agent-sessions@1` prompt verb, the agent runs as
`qwen --yolo -p "<prompt>"`.

## How auth works

The kit declares one optional `credential@1` per backend:

| Service | Variable in the sandbox | Injected on |
| --- | --- | --- |
| `dashscope` | `DASHSCOPE_API_KEY` | `dashscope-intl.aliyuncs.com`, `dashscope.aliyuncs.com`, `dashscope-us.aliyuncs.com` |
| `bailian-coding-plan` | `BAILIAN_CODING_PLAN_API_KEY` | `coding-intl.dashscope.aliyuncs.com`, `coding.dashscope.aliyuncs.com` |
| `qwencloud` | `QWENCLOUD_API_KEY` | `maas.qwencloudapi.com`, `maas.qianwenaiapi.com` |
| `openrouter` | `OPENROUTER_API_KEY` | `openrouter.ai` |

Each is `proxyManaged`: the variable inside the sandbox holds a placeholder,
and when Qwen Code calls the provider the proxy writes
`Authorization: Bearer <your key>` into the request. The real key never enters
the sandbox. The variable names are Qwen Code's own: they are what its `/auth`
dialog writes for the same providers.

Coding Plan has a service of its own because its keys are a different
credential from pay-as-you-go keys: they start with `sk-sp-`, and Qwen Code's
own `/auth` dialog accepts them only for Coding Plan and rejects them for
pay-as-you-go. You can bind both and switch with `/model`.

All four credentials are optional, so a sandbox with nothing bound still
creates. Qwen Code then fails its first request with an authentication error.

**Not supported: Qwen OAuth** ("Qwen Account with Subscription" in `/auth`).
That sign-in is a browser flow that stores a real token in `~/.qwen`, which
the sandbox proxy has no way to manage, and its hosts are not in the allow
list. Use an API key for one of the backends above.

## How configuration works

Qwen Code has no default backend. Its environment-only fallback needs three
variables set together, so a bare sandbox would open on the `/auth` dialog,
and a headless run would fail. The kit's install hook therefore writes
`~/.qwen/settings.json` when the sandbox is created, from the `provider` and
`model` args:

```json
{
  "modelProviders": {
    "openai": [
      {
        "id": "qwen3.7-plus",
        "name": "[ModelStudio Standard (Singapore)] qwen3.7-plus",
        "envKey": "DASHSCOPE_API_KEY",
        "baseUrl": "https://dashscope-intl.aliyuncs.com/compatible-mode/v1"
      }
    ]
  },
  "security": { "auth": { "selectedType": "openai" } },
  "model": { "name": "qwen3.7-plus" },
  "general": { "enableAutoUpdate": false },
  "privacy": { "usageStatisticsEnabled": false }
}
```

- `envKey` names the variable that holds the placeholder; the file never holds
  a key.
- The base URL and `envKey` are the ones Qwen Code's `/auth` uses for the same
  provider, so `/auth` and `/model` treat the entry as their own. Add more
  models or providers from inside Qwen Code as usual.
- Auto-update is off because the sandbox is recreated from the kit, not
  updated in place.
- Usage statistics are off because they reach hosts the network policy does
  not allow (see below). The image also sets
  `QWEN_USAGE_STATISTICS_ENABLED=false`, which takes precedence over the file,
  so they stay off with a settings file of your own.

If `~/.qwen/settings.json` already exists, for example on a home directory
kept on a volume, the hook leaves it alone. Delete it and recreate the sandbox
to re-seed it from the args.

When the sandbox has an MCP gateway, a startup hook registers it with
`qwen mcp add --scope user --transport http mcp-gateway …`. The bearer token
in that entry is the gateway's placeholder; the proxy substitutes the real
one. Re-running the command updates the entry and leaves the rest of the file
unchanged, so it runs on every start.

## Network policy

Runtime only, and only the provider endpoints:

- `dashscope-intl.aliyuncs.com`, `dashscope.aliyuncs.com`,
  `dashscope-us.aliyuncs.com`
- `coding-intl.dashscope.aliyuncs.com`, `coding.dashscope.aliyuncs.com`
- `maas.qwencloudapi.com`, `maas.qianwenaiapi.com`
- `openrouter.ai`

There is no install phase. Qwen Code is installed when the kit is built, so
`registry.npmjs.org` is reached by the builder and not by the sandbox, and no
create-time hook opens a socket.

Left out deliberately:

- **Usage statistics** (`*.rum.aliyuncs.com`) **and the model catalog refresh**
  (`models.dev`). Qwen Code's defaults reach both. The kit turns them off.
- **The update and asset host** (`qwen-code-assets.oss-cn-hangzhou.aliyuncs.com`).
  Auto-update is off.
- **A wildcard such as `*.aliyuncs.com`.** It would cover the endpoints in one
  line, and every Alibaba Cloud OSS bucket with them, which is a way to upload
  data out of the sandbox.
- **Qwen OAuth hosts.** See above.
- **Everything a session might need beyond the model**: GitHub, package
  registries for `npx` or `uvx` MCP servers, your base's mirrors. Grant those
  in your own sandbox policy.

## How the install works

The recipe starts from `docker/sandbox-templates:shell-docker`, which has a
Docker engine for the agent and an npm global prefix owned by the agent user.
It runs upstream's documented install, `npm install -g @qwen-code/qwen-code`,
as that user, pinned to the kit's `version` arg, and links `qwen` into
`/usr/local/bin`.

Two checks fail the build instead of shipping a broken image:

- **Node ≥ 22.** Qwen Code requires it, npm only warns about it, and the base
  image tag floats.
- **The pin.** `qwen --version` has to print exactly the version the
  descriptor publishes as `qwen-code@<version>`.

To bump the release:

```console
npm view @qwen-code/qwen-code dist-tags.latest
```

Set that as the `version` arg's default here and in `../qwen-code-mixin`, in
the same change.

The image also sets `QWEN_CODE_SUPPRESS_YOLO_WARNING=1`. `--yolo` without
Qwen Code's own sandbox prints a warning on every headless run; here the
microVM is the sandbox.

## Agent context and skills

Qwen Code reads both `QWEN.md` and `AGENTS.md`, from the workspace, its parent
directories and `~/.qwen`. The kit's guidance is delivered as `AGENTS.md`.
Skills from the host's shared skills store appear in `~/.agents/skills`, which
Qwen Code reads alongside `~/.qwen/skills`.

## How it was verified

The kit's behavior was checked against the published package at the pinned
version, not taken from its documentation:

- Built through the v3 frontend (`docker buildx build . -f qwen-code.yaml`),
  then read back from an OCI layout: `version: 0.29.7`,
  `provides: qwen-code@0.29.7`, all ten capabilities present.
- `scripts/verify-kit-image.sh qwen-code` passes: launch binary on `PATH`,
  non-root user, flavor label, Docker engine.
- The install hook, taken from the built descriptor, was run in the image for
  every `provider` value and an explicit `model`. Each run produced the
  expected base URL, `envKey` and model, and every base URL's host is in both
  the allow list and its credential's inject list. The hook leaves an
  existing file unchanged and rejects an unknown provider.
- The startup hook was run twice with a gateway URL, using only the baseline
  `PATH`. Both runs registered the gateway and kept the other keys. Without a
  gateway URL it does nothing.
- `qwen --yolo -p` was run in the image against a local OpenAI-compatible
  endpoint that records requests. It sent `POST /v1/chat/completions` with
  the seeded model and `Authorization: Bearer <value of envKey>`, and printed
  the reply.
- The CLI was run behind a proxy that logs and refuses every connection. With
  the seeded settings, the only host it tried was the configured provider.
  With upstream defaults it also tried the usage-statistics host and
  `models.dev`.

Not verified here: a run through `sbx` itself and a live provider key, and the
`linux/arm64` build. Please run both before relying on the kit.

## Cleanup

The kit writes nothing to the host. Remove a stored key with, for example,
`sbx secret rm dashscope`.
