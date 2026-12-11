> **This image is discontinued. Use [`docker.io/sbx/codex`](https://hub.docker.com/r/sbx/codex) instead**, the Sandbox Kit v3 version, maintained as a Docker Hardened Image.
>
> It is the base image of the frozen Sandbox Kit v2 `codex` kit and is no longer rebuilt: no base image, package or agent updates.
>
> Details: [docker/sbx-kits-contrib#550](https://github.com/docker/sbx-kits-contrib/issues/550).

# sbx/codex-image

Base image for the Codex agent kit for
[Docker Sandboxes](https://docs.docker.com/ai/sandboxes/).

## Contents

Built on `docker.io/sbx/shell-docker-image`: the standard sandbox tool
chain plus a Docker engine, requesting Docker-in-Docker via
`com.docker.sandboxes.start-docker=true`. On top of that:

- `@openai/codex`, OpenAI's Codex CLI, installed via its standalone installer
  (a prebuilt native binary, not the npm package)
- `xdg-utils`, so the `xdg-open` that the kit's `BROWSER` variable names exists
  (installed without its recommends, which are the X11 half of the package)

Runs as the non-root `agent` user, with `CMD ["codex"]`.

## Kit

[`docker.io/sbx/codex-kit`](https://hub.docker.com/r/sbx/codex-kit)
