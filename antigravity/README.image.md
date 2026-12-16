> **This image is discontinued. Use [`docker.io/sbx/antigravity`](https://hub.docker.com/r/sbx/antigravity) instead**, the Sandbox Kit v3 version, maintained as a Docker Hardened Image.
>
> It is the base image of the frozen Sandbox Kit v2 `antigravity` kit and is no longer rebuilt: no base image, package or agent updates.
>
> Details: [docker/sbx-kits-contrib#550](https://github.com/docker/sbx-kits-contrib/issues/550).

# sbx/antigravity-image

Base image for the Google Antigravity kit for [Docker Sandboxes](https://docs.docker.com/ai/sandboxes/).

It is built on `docker.io/sbx/shell-docker-image` and installs Google's `agy` terminal coding agent with the official installation script. The installer resolves the current release and verifies its published checksum. The image runs as the non-root `agent` user and requests Docker-in-Docker through the standard sandbox image label.

## Kit

[`docker.io/sbx/antigravity-kit`](https://hub.docker.com/r/sbx/antigravity-kit)
