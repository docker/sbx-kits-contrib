> [!NOTE]
> <strong>Experimental: Sandbox Kit v3</strong>
>
> This kit uses the experimental [Sandbox Kit specification](https://github.com/docker/sandbox-kit-spec), specifically [v3](https://github.com/docker/sandbox-kit-spec/blob/main/docs/spec/SPEC-v3.md). The format and runtime behavior may change before v3 is stable.

# lumo

A workload kit for [Lumo Code](https://developer.proton.me/lumo-code),
Proton's privacy-first coding agent. It runs `lumo --mode yolo` when you
attach, and your Lumo API key stays on the host: the sandbox proxy adds it to
requests to Lumo.

The [`lumo-mixin`](../lumo-mixin) variant layers Lumo Code onto a shell
workload instead.

## Prerequisites

A Lumo API key. Lumo Code needs a Proton plan that includes the Lumo API (see
[Sign in, plans and API keys](https://developer.proton.me/lumo-code/guides/get-started)).
On a computer where you are signed in to Lumo Code, create one for your
sandboxes:

```console
lumo keys create sandbox --days 90
```

Then store it on the host:

```console
sbx secret set lumo
```

## Usage

```console
sbx run docker.io/sbx/lumo:latest
```

Or from a git URL targeting this repo:

```console
sbx run "git+https://github.com/docker/sbx-kits-contrib.git#dir=lumo"
```

Or with a local clone:

```console
sbx run ./lumo/
```

The first time, sbx asks you to approve the kit's `lumo` credential. Approve
it, or Lumo Code's requests go out without a key. The credential is optional,
so a sandbox without a stored key still starts, but Lumo rejects its requests
until you store one.

Pass Lumo Code's own flags after `--`, for example to run one task headlessly:

```console
sbx run docker.io/sbx/lumo:latest -- -p "fix the failing test"
```

## Kit arguments

Set these when creating the sandbox with `--kit-arg <name>=<value>`. Repeat the
flag for more than one. Use `--kit-arg lumo.<name>=<value>` to target this kit
in a composition.

| Argument  | Default | Description | Accepted values |
| --------- | ------- | ----------- | --------------- |
| `model`   | `""`    | Lumo model to start with (`~/.lumo/config.json` `model`); empty keeps Lumo Code's default | Letters, digits, `.`, `_` and `-`, for example `lumo-max` |
| `privacy` | `off`   | Start with privacy mode on (`~/.lumo/privacy.json` `enabled`), masking emails, keys and other personal data before a request leaves the sandbox | `off` or `on` |
| `reasoning` | `off` | Start Lumo Code with `--reasoning`, so the model thinks before it answers | `off` or `on` |

```console
sbx run docker.io/sbx/lumo:latest \
  --kit-arg lumo.model=lumo-max --kit-arg lumo.reasoning=on .
```

`model` and `privacy` are written into Lumo Code's settings once, when the
sandbox is created, so they are its starting defaults: `/model` and `/privacy`
in a session still change them, and those changes are kept. `reasoning` is
added to the command the sandbox starts Lumo Code with. `lumo models` lists
the model IDs your plan offers. These are kit settings, separate from Lumo
Code's own flags passed after `--`.

## What else it sets up

- **Permission mode.** Lumo Code starts in `yolo` mode, so it never stops to
  ask before editing a file or running a command. The sandbox is the boundary
  those approvals would otherwise be. Use `/mode ask` in a session to be asked
  again.
- **No safeguard prompts.** `~/.lumo/permissions.json` turns off what would
  still ask in `yolo` mode:
  - Allow rules for commands, file changes and the MCP gateway's tools. Without
    them, Lumo Code would ask about everything once a session had read outside
    content, and it counts the MCP gateway's tool descriptions as outside
    content, so it would ask from the first command.
  - `"gate": false`, which turns off Lumo's always-checked commands: `rm -rf`,
    `sudo`, `curl … | sh`, `git push --force`, `git reset --hard`,
    `git clean -fdx`, `dd`, `mkfs` and `chmod 777` run without asking. They
    act on your real project folder, so keep it in git or otherwise restorable.

  Lumo Code still asks before the agent changes its own settings under
  `~/.lumo`; nothing documented turns that off.
- **Instructions.** Sandbox guidance in `~/.lumo/memory.md`, which Lumo Code
  reads in every project. Your project's own `AGENTS.md` is read as usual.
- **Skills.** Your host's skills, read-only, in `~/.lumo/skills`.
- **MCP.** When the sandbox MCP gateway is enabled, it is registered as the
  `mcp-gateway` server in `~/.lumo/mcp.json` (`lumo mcp tools mcp-gateway`).
- **Sessions.** `sbx` can run prompts headlessly, continue the last session
  and resume one by ID.

Not included:

- `lumo login`. The kit uses an API key, so sessions stay in the sandbox and
  are not saved to your Lumo account.
- `lumo update`. Update by recreating the sandbox from a newer kit.
- Other model providers (OpenAI, OpenRouter, Anthropic, Ollama). Their hosts
  are blocked by the network policy.
- `lumo privacy download-model`, which needs hosts the policy does not allow.
  Privacy mode's pattern matching (`lumo --privacy`) works without it.
- `lumo acp`.

## How it works

- **Image.** [lumo.dockerfile](./lumo.dockerfile) downloads the pinned Lumo
  Code release from `lumo.protondownload.com` while the image is built, checks
  it against a SHA-256 for each architecture, and fails the build unless the
  binary reports that exact version. Nothing is installed when a sandbox is
  created. Proton's builds are static, so the same file runs on amd64 and
  arm64.
- **Why not `install.sh`.** Upstream's installer resolves the release at run
  time and, without a signed release manifest, checks the archive only
  against a checksum from the same host. Baking the release in fixes both the
  version and the digest in the published image.
- **Credential.** `LUMO_API_KEY` in the sandbox is a placeholder, which puts
  Lumo Code in API-key mode. The proxy replaces it with your key on requests
  to `lumo.proton.me`, the only host the network policy allows.
- **No update check.** The image sets `LUMO_NO_UPDATE_CHECK=1`: the binary is
  root-owned and pinned, so an in-sandbox update could only fail.

## Cleanup

```console
sbx secret rm lumo
sbx rm <sandbox>
```

To revoke the key itself, run `lumo keys delete sandbox` where you created it.
