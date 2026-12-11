> **This image is discontinued.** There is no Sandbox Kit v3 version under this name in this repository; the current kits are listed on [`main`](https://github.com/docker/sbx-kits-contrib/tree/main).
>
> It is the base image of the frozen Sandbox Kit v2 `shell-docker` kit and is no longer rebuilt: no base image, package or agent updates.
>
> Details: [docker/sbx-kits-contrib#550](https://github.com/docker/sbx-kits-contrib/issues/550).

# sbx/shell-docker-image

Base image for the `shell-docker` kit for [Docker Sandboxes](https://docs.docker.com/ai/sandboxes/): the [`sbx/shell-image`](https://hub.docker.com/r/sbx/shell-image) sandbox with a Docker engine.

It is `docker.io/sbx/shell-image:latest` plus `containerd.io` and `docker-ce` from download.docker.com, and it requests Docker-in-Docker through the standard sandbox image label. Everything else (bash, git, apt, curl, gh, jq, make, build tools, Node with npm, Python 3 with pip, Go, a headless JDK, uv, the Docker CLI with compose and buildx, the non-root `agent` user with passwordless sudo, the login-shell prompt) comes from the base. No agent is installed, and the image declares no credentials of its own; the kit does that.

CI rebuilds this image in the same run as the shell image, nightly included.

## Kit

[`docker.io/sbx/shell-docker-kit`](https://hub.docker.com/r/sbx/shell-docker-kit)
