> **This image is discontinued. Use [`docker.io/sbx/droid`](https://hub.docker.com/r/sbx/droid) instead**, the Sandbox Kit v3 version, maintained as a Docker Hardened Image.
>
> It is the base image of the frozen Sandbox Kit v2 `droid` kit and is no longer rebuilt: no base image, package or agent updates.
>
> Details: [docker/sbx-kits-contrib#550](https://github.com/docker/sbx-kits-contrib/issues/550).

# sbx/droid-image

Base image for the Droid agent kit for
[Docker Sandboxes](https://docs.docker.com/ai/sandboxes/).

## Contents

Built on `docker.io/sbx/shell-docker-image`: the standard sandbox tool
chain plus a Docker engine, requesting Docker-in-Docker via
`com.docker.sandboxes.start-docker=true`. On top of that:

- `droid`, Factory's Droid CLI, installed via the upstream install script

Runs as the non-root `agent` user, with `CMD ["droid"]`.

## Kit

[`docker.io/sbx/droid-kit`](https://hub.docker.com/r/sbx/droid-kit)
