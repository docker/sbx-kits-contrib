> **This image is discontinued. Use [`docker.io/sbx/paperclip`](https://hub.docker.com/r/sbx/paperclip) instead**, the Sandbox Kit v3 version ([source](https://github.com/docker/sbx-kits-contrib/tree/main/paperclip)).
>
> It is the base image of the frozen Sandbox Kit v2 `paperclip` kit and is no longer rebuilt: no base image, package or agent updates.
>
> Details: [docker/sbx-kits-contrib#550](https://github.com/docker/sbx-kits-contrib/issues/550).

# sbx/paperclip-image

Base image for the Paperclip agent-management kit for
[Docker Sandboxes](https://docs.docker.com/ai/sandboxes/).

## Contents

Built on `docker.io/sbx/claude-image`, the claude kit's image, so Claude
Code is available for Paperclip's `claude_local` adapter. On top of that:

- Node 24 (its npm 11 is what resolves paperclipai's dependency tree; see the recipe)
- `paperclipai`, installed globally at a pinned version — `@paperclipai/server`,
  the built React UI, and sharp prebuilds
- Distro PostgreSQL (not the bundled embedded-postgres, whose arm64 binaries
  fail to load under the sandbox microVM's 16KB-page kernel)
- `/usr/local/bin/paperclip-start`, the entrypoint that runs
  `paperclipai onboard --yes` then starts the server

Runs as the non-root `agent` user, with `CMD ["/usr/local/bin/paperclip-start"]`.

## Kit

[`docker.io/sbx/paperclip-kit`](https://hub.docker.com/r/sbx/paperclip-kit)
