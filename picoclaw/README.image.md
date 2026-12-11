> **This image is discontinued. Use [`docker.io/sbx/picoclaw`](https://hub.docker.com/r/sbx/picoclaw) instead**, the Sandbox Kit v3 version ([source](https://github.com/docker/sbx-kits-contrib/tree/main/picoclaw)).
>
> It is the base image of the frozen Sandbox Kit v2 `picoclaw` kit and is no longer rebuilt: no base image, package or agent updates.
>
> Details: [docker/sbx-kits-contrib#550](https://github.com/docker/sbx-kits-contrib/issues/550).

# sbx/picoclaw-image

Base image for the PicoClaw kit for
[Docker Sandboxes](https://docs.docker.com/ai/sandboxes/).

## Contents

Built on `docker.io/sbx/shell-image`, the standard sandbox toolchain
with no Docker engine (PicoClaw is an agent CLI plus a channel gateway; neither
touches a container engine). On top of that:

- [PicoClaw](https://github.com/sipeed/picoclaw), the pinned `v0.2.9`
  release binary for the image's target architecture, downloaded and
  SHA256-verified at build time
- `/usr/local/bin/picoclaw-start`, a copy of the kit's entrypoint script so
  the image also runs standalone outside `sbx`

Runs as the non-root `agent` user, with `CMD ["/usr/local/bin/picoclaw-start"]`.

## Kit

[`docker.io/sbx/picoclaw-kit`](https://hub.docker.com/r/sbx/picoclaw-kit)
