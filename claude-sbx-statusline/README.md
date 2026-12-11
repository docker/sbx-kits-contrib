> **This v2 kit is discontinued. Use [`docker.io/sbx/claude-sbx-statusline`](https://hub.docker.com/r/sbx/claude-sbx-statusline) instead**, the Sandbox Kit v3 version ([source](https://github.com/docker/sbx-kits-contrib/tree/main/claude-sbx-statusline)).
>
> This copy is the older Sandbox Kit v2 build, frozen on the `v2` branch: no fixes, no builds, no releases. sbx does not mix v2 kits with v3 kits or the built-in agents, so `#ref=v2&dir=claude-sbx-statusline` is only an option when every kit in the sandbox, the agent included, is v2.
>
> Details: [docker/sbx-kits-contrib#550](https://github.com/docker/sbx-kits-contrib/issues/550).

# claude-sbx-statusline

A two-line [Claude Code status line](https://docs.claude.com/en/docs/claude-code/statusline)
for Docker Sandboxes. Compose this mixin onto the built-in `claude` agent and every
session renders a compact dashboard of where you are and what the session is costing:

- **Line 1** — 🐳 Docker Sandboxes · sandbox host · working directory · git branch
  (with a `*` dirty marker).
- **Line 2** — model · context-window used % (colour-coded) · memory used/total ·
  1-minute load average · session cost in USD.

The kit ships the script to `~/.claude/statusline.sh` and registers it under `statusLine`
in `~/.claude/settings.json` — **merging** into the file so the claude base image's other
settings are preserved. Only the `statusLine` key is written; if the file already had one,
it is replaced with this kit's script (that's the point of installing the kit), and every
other key is left as-is.

## What you get

```
🐳🏖️  Docker Sandboxes · my-sandbox · /home/agent/workspace (main*)
Claude Opus 4.8 · ctx 32%/200k · mem 1.2/8.0G · load 0.41 · $0.87
```

Segments are omitted when there's nothing to show (e.g. the git segment is blank outside a
repo, the context segment is blank early in a session). Memory reads the cgroup v2 limit so
it reflects the sandbox's allocation, not the host's.

## Quick start

Pair the mixin with the `claude` agent via `--kit`, from its published OCI artifact on Docker Hub:

```console
sbx run claude --kit "docker.io/sbx/claude-sbx-statusline-kit:latest" .
```

Or pull it straight from this repo over git (pinned by ref):

```console
sbx run claude --kit "git+https://github.com/docker/sbx-kits-contrib.git#ref=v2&dir=claude-sbx-statusline" .
```

Or with a local clone of this repo:

```console
sbx run claude --kit ./claude-sbx-statusline .
```

## How it works

- **`files/home/.claude/statusline.sh`** is copied to `~/.claude/statusline.sh` at sandbox
  start. The copy's mode is not guaranteed to keep the executable bit, so the install hook
  below `chmod +x`es it — without that, Claude Code silently renders no status line. The
  script receives the session JSON on stdin and prints the two lines.
- **The `install` hook** (run as root) merges the `statusLine` block into
  `~/.claude/settings.json` with `jq`:

  ```json
  {
    "statusLine": { "type": "command", "command": "~/.claude/statusline.sh" }
  }
  ```

  It creates the file if missing and leaves every other key untouched — only `statusLine`
  is set (replacing a prior one if present) — then `chown`s back to the `agent` user exactly
  the paths it touched: `~/.claude`, `~/.claude/settings.json`, and `~/.claude/statusline.sh`.
  The chown is deliberately **not** recursive — `~/.claude` holds runtime-managed content this
  kit doesn't own, so a `chown -R` over the parent would claim ownership of paths outside the
  kit's control. Re-running is idempotent. The temp file is created inside `~/.claude`
  so the final `mv` is an atomic same-filesystem rename rather than a cross-device copy.
- Note that the script does _not_ perform any checks to verify that you are indeed inside a sandbox. Care should be taken to not put this status line to your host's Claude Code installation as it would then incorrectly state that you are inside a sandbox when you are not.

## Requirements

The script and the install merge both use `jq`, which is present on the `claude-code` base
image. It also uses `git`, `awk`, and `hostname` — all standard on the base image.
