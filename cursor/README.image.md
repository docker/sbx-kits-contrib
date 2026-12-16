> **This image is discontinued. Use [`docker.io/sbx/cursor`](https://hub.docker.com/r/sbx/cursor) instead**, the Sandbox Kit v3 version, maintained as a Docker Hardened Image.
>
> It is the base image of the frozen Sandbox Kit v2 `cursor` kit and is no longer rebuilt: no base image, package or agent updates.
>
> Details: [docker/sbx-kits-contrib#550](https://github.com/docker/sbx-kits-contrib/issues/550).

# sbx/cursor-image

Base image for the Cursor agent kit for
[Docker Sandboxes](https://docs.docker.com/ai/sandboxes/).

## Contents

Built on `docker.io/sbx/shell-docker-image`: the standard sandbox tool
chain plus a Docker engine, requesting Docker-in-Docker via
`com.docker.sandboxes.start-docker=true`. On top of that:

- `cursor-agent`, Cursor's CLI coding agent, installed via the upstream install
  script into `/home/agent/.local/bin/cursor-agent`

Runs as the non-root `agent` user, with
`CMD ["/home/agent/.local/bin/cursor-agent"]`.

## Kit

[`docker.io/sbx/cursor-kit`](https://hub.docker.com/r/sbx/cursor-kit)
