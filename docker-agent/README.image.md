> **This image is discontinued. Use [`docker.io/sbx/docker-agent`](https://hub.docker.com/r/sbx/docker-agent) instead**, the Sandbox Kit v3 version, maintained as a Docker Hardened Image.
>
> It is the base image of the frozen Sandbox Kit v2 `docker-agent` kit and is no longer rebuilt: no base image, package or agent updates.
>
> Details: [docker/sbx-kits-contrib#550](https://github.com/docker/sbx-kits-contrib/issues/550).

# sbx/docker-agent-image

Base image for the Docker Agent kit for
[Docker Sandboxes](https://docs.docker.com/ai/sandboxes/).

## Contents

Built on `docker.io/sbx/shell-docker-image`: the standard sandbox tool
chain plus a Docker engine, requesting Docker-in-Docker via
`com.docker.sandboxes.start-docker=true`. On top of that:

- `docker-agent`, Docker's agentic coding CLI, installed from its GitHub
  release into `/opt/docker-agent/bin/docker-agent`, with
  `/usr/local/bin/docker-agent` as a symlink to it

The `/opt` location is owned by the `agent` user so the agent's in-place
self-update can rewrite its own binary.

Build args:

- `BASE_IMAGE` — re-point or digest-pin the base.
- `DOCKER_AGENT_VERSION` — pin a release tag (`v1.2.3`). Left empty, the build
  resolves the newest release from github.com's `/releases/latest` redirect.
- `TARGETARCH` — supplied by BuildKit; selects the release asset.

Runs as the non-root `agent` user, with `CMD ["docker-agent"]`.

## Kit

[`docker.io/sbx/docker-agent-kit`](https://hub.docker.com/r/sbx/docker-agent-kit)
