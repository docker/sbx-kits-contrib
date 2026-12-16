> **This image is discontinued. Use [`docker.io/sbx/vibe`](https://hub.docker.com/r/sbx/vibe) instead**, the Sandbox Kit v3 version ([source](https://github.com/docker/sbx-kits-contrib/tree/main/vibe)).
>
> It is the base image of the frozen Sandbox Kit v2 `vibe` kit and is no longer rebuilt: no base image, package or agent updates.
>
> Details: [docker/sbx-kits-contrib#550](https://github.com/docker/sbx-kits-contrib/issues/550).

# sbx/vibe-image

Base image for the Mistral Vibe kit for [Docker Sandboxes](https://docs.docker.com/ai/sandboxes/).

It is built on `docker.io/sbx/shell-docker-image` and installs [Mistral Vibe](https://github.com/mistralai/mistral-vibe) from PyPI with `uv tool install`, as the non-root `agent` user. The `VIBE_VERSION` build argument pins a release; the default, `latest`, is what the nightly rebuild tracks. The image requests Docker-in-Docker through the standard sandbox image label.

## Kit

[`docker.io/sbx/vibe-kit`](https://hub.docker.com/r/sbx/vibe-kit)
