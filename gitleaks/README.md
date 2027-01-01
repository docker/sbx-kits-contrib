> [!NOTE]
> <strong>Experimental: Sandbox Kit v3</strong>
>
> This kit uses the experimental [Sandbox Kit specification](https://github.com/docker/sandbox-kit-spec), specifically [v3](https://github.com/docker/sandbox-kit-spec/blob/main/docs/spec/SPEC-v3.md). The format and runtime behavior may change before v3 is stable.

# gitleaks

A mixin kit that installs [Gitleaks](https://github.com/gitleaks/gitleaks), a scanner for hardcoded secrets such as API keys, tokens and private keys. Agents can check their own changes before they commit. It needs no account, no token and no network access, and pairs with any base agent.

## Usage

```console
sbx run --kit "docker.io/sbx/gitleaks:latest" claude
```

Or from this repo over git, or a local clone:

```console
sbx run --kit "git+https://github.com/docker/sbx-kits-contrib.git#dir=gitleaks" claude
sbx run --kit ./gitleaks/ claude
```

Inside the sandbox:

```console
gitleaks git --staged --redact -v .   # staged changes
gitleaks dir --redact -v .            # files on disk, tracked or not
gitleaks git --redact -v .            # full git history
```

It exits 0 when nothing is found, and 1 when secrets are found or the scan fails.

Keep `--redact`. Without it, `-v` and report files contain the secrets themselves, which puts them in the agent's conversation.

## Configuration

Gitleaks reads a `.gitleaks.toml` and a `.gitleaksignore` from your project if they exist. Otherwise it uses its built-in rules. See the [Gitleaks documentation](https://github.com/gitleaks/gitleaks#configuration).

## What it does not do

- **It does not scan automatically.** The agent is told to run it before committing, but nothing enforces that. To enforce it, add a git hook or a CI check to your project.
- **It does not check whether a secret is still active.** That would need network access.
- **It can miss secrets.** It matches known patterns, so a clean scan is not proof.

## Gitleaks or gitguardian?

| | `gitleaks` | [`gitguardian`](../gitguardian) |
|---|---|---|
| Account and API key | Not needed | Needed |
| Where it scans | Inside the sandbox, offline | Through the GitGuardian API |
| When it scans | When the agent or you run it | Automatically, as a Claude Code hook |
| Agents | Any | Claude Code |

## Project status

Upstream describes Gitleaks as feature complete: it gets security patches, but no new features. Its author now works on a successor, [Betterleaks](https://github.com/betterleaks/betterleaks).

## Network policy

None. The binary is downloaded when the kit is built and its rules are compiled in, so the kit grants no hosts.

## Updating Gitleaks

Change the `version` default in `gitleaks.yaml` and both checksums in `gitleaks.dockerfile`, using the `linux_x64` and `linux_arm64` lines of `gitleaks_<version>_checksums.txt` from the [release](https://github.com/gitleaks/gitleaks/releases). The build runs the binary and fails if its version disagrees.
