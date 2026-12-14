# vscode

> **Experimental.** This kit needs a display, which is an experimental sbx
> feature. See [Prerequisites](#prerequisites).

A mixin that installs [Visual Studio Code](https://code.visualstudio.com/) and
launches it as a native window on the host desktop. The editor opens the
sandbox workspace on startup, so files you create or edit through the agent are
immediately visible in VS Code, and edits you make in the editor are immediately
visible to the agent.

> **Alternative:** if you want browser-accessible VS Code without a display,
> use the [`code-server`](../code-server/) kit instead.

## Prerequisites

This is a **v3 kit**. Use an `sbx` build that supports v3 kits and the
[`com.docker.sandbox/display@1`](https://github.com/docker/sandbox-kit-spec/blob/main/docs/spec/capabilities/com.docker.sandbox/display@1.md)
capability. Compose it with a v3 agent kit, such as the published `claude` or
`shell` kit. A v1/v2 kit cannot be mixed with a v3 kit.

The kit declares `display@1`, so `sbx` asks you to approve a display when you
create the sandbox. Pass `--display` to approve it up front, for example when
there is no terminal to answer the question. The display is optional: if you
decline it, or there is no terminal and no `--display`, the sandbox still
starts, but without the VS Code window.

## Usage

From a checkout containing this kit:

```console
$ sbx run claude --kit ./vscode ~/my-project
```

Approve the display when `sbx` asks.

To load it directly from Git, replace `<commit-sha>` with the full 40-character
SHA of a commit containing this v3 kit. The source repository must be allowed
by your `kit.allowedSources` policy.

```console
$ sbx run claude \
    --kit "git+https://github.com/docker/sbx-kits-contrib.git#ref=<commit-sha>&dir=vscode" \
    ~/my-project
```

The VS Code window appears on your host desktop. The `claude` terminal session
runs concurrently in the same sandbox — both share the workspace at the path
you passed.

You can use any agent that accepts `--kit`:

```console
$ sbx run shell --kit ./vscode ~/my-project
```

## Build validation

From the repository root, build the descriptor with the v3 kit frontend:

```console
$ ./scripts/test-kit.sh --validate-only vscode
```

To smoke-test the editor, launch the mixin as shown above and approve the
display.
Confirm the VS Code window opens on the host, then save a file in the editor
and check that it appears in the shared sandbox workspace.

## First install

On the first `sbx run`/`sbx create` with this kit, VS Code is downloaded and
installed from Microsoft's apt repository inside the sandbox. Subsequent starts
reuse the installed binary from the sandbox's persistent overlay.

The v3 descriptor declares the display, network access, agent instructions and
lifecycle hooks as capabilities. The startup hook explicitly inherits `WORKSPACE_DIR`
and `PATH` so the editor opens the mounted workspace.

## How the display surface works

Once you approve the display, `sbx` provisions a Wayland socket inside the
microVM and shows its windows on the host. VS Code is started with `--ozone-platform=wayland`, so its
window is a first-class Wayland surface on the host — resize, focus, and
clipboard work as expected.

The startup command runs as root and immediately drops to uid 1000 via `setpriv`
before exec'ing VS Code. This keeps the kit portable across base templates that
use different usernames at uid 1000 (e.g. `agent` in the standard
`docker/sandbox-templates`).

## Troubleshooting

**VS Code window doesn't appear**

Check that you approved the display when you created the sandbox, or passed
`--display`. A sandbox created without a display can't gain one later, so
recreate it. Also check that your `sbx` build supports v3 kits and
`display@1`.

**VS Code window was closed — how to reopen it**

The launch wrapper is on PATH inside the sandbox. Run it from any terminal
session in the sandbox:

```console
$ code &
```

**Extension marketplace is unavailable**

The kit allows `marketplace.visualstudio.com` and its CDN hosts. If you're
seeing marketplace errors, check that your sandbox's network policy isn't
overriding the allow-list with a more restrictive rule:

```console
$ sbx policy log <sandbox-name>
```
