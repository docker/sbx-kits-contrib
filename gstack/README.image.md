> **This image is discontinued. Use [`docker.io/sbx/gstack`](https://hub.docker.com/r/sbx/gstack) instead**, the Sandbox Kit v3 version ([source](https://github.com/docker/sbx-kits-contrib/tree/main/gstack)).
>
> It is the base image of the frozen Sandbox Kit v2 `gstack` kit and is no longer rebuilt: no base image, package or agent updates.
>
> Details: [docker/sbx-kits-contrib#550](https://github.com/docker/sbx-kits-contrib/issues/550).

# sbx/gstack-image

Base image for the gstack agent kit for
[Docker Sandboxes](https://docs.docker.com/ai/sandboxes/).

## Contents

Built on `docker.io/sbx/claude-image`, the claude kit's image, so Claude
Code is available out of the box. On top of that:

- Bun 1.3.10, installed to `/usr/local`
- Chromium + fonts/system deps under `/opt/playwright-browsers`, for
  gstack's headless-Chromium `/browse` daemon
- `~/.claude/skills/gstack` — a checkout of
  [gstack](https://github.com/garrytan/gstack) at a pinned commit SHA,
  with `./setup` already run: compiled binaries (browse, pdf, design, ...)
  and every skill registered under `~/.claude/skills/<name>/`

Runs as the non-root `agent` user, with `CMD ["claude"]`.

## Kit

[`docker.io/sbx/gstack-kit`](https://hub.docker.com/r/sbx/gstack-kit)
