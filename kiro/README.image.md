> **This image is discontinued. Use [`docker.io/sbx/kiro`](https://hub.docker.com/r/sbx/kiro) instead**, the Sandbox Kit v3 version, maintained as a Docker Hardened Image.
>
> It is the base image of the frozen Sandbox Kit v2 `kiro` kit and is no longer rebuilt: no base image, package or agent updates.
>
> Details: [docker/sbx-kits-contrib#550](https://github.com/docker/sbx-kits-contrib/issues/550).

# sbx/kiro-image

Base image for the Kiro agent kit for
[Docker Sandboxes](https://docs.docker.com/ai/sandboxes/).

## Contents

Built on `docker.io/sbx/shell-docker-image`: the standard sandbox tool
chain plus a Docker engine, requesting Docker-in-Docker via
`com.docker.sandboxes.start-docker=true`. On top of that:

- `kiro-cli`, installed from its `latest` channel
- `/home/agent/.local/bin/kiro` — a wrapper that runs `kiro-cli whoami` and
  falls back to `kiro-cli login --use-device-flow`, then execs `kiro-cli`
- `~/.local/share/kiro-cli/data.sqlite3`, created at build time by
  `kiro-cli settings list` so it can be placed on a volume

Runs as the non-root `agent` user, with `CMD ["kiro"]`.

## Kit

[`docker.io/sbx/kiro-kit`](https://hub.docker.com/r/sbx/kiro-kit)
