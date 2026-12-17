# syntax=docker/dockerfile:1
# The herdr mixin's content: an overlay that lands on another workload, carrying
# herdr's static binary, the config herdr reads and the agent skill herdr
# prints. It is the herdr workload's payload without the parts only a workload
# owns: no ENTRYPOINT (a mixin's is ignored, so the workload's launch command
# stays and you start `herdr` from its shell), and no ENV or LABEL (see the end
# of this file).
#
# The version, the two digests and the config are the ones herdr.dockerfile
# carries. A kit's build context is its own directory, so this file keeps its
# own copy of each; bump and edit both kits together.

# Supplied by the frontend from the descriptor's `version` arg (buildArg). The
# default serves a plain `docker build` of this file and moves with the
# descriptor's default and the two digests below. Declared before the first
# FROM so the stage that downloads herdr and the stage that checks it share it.
ARG HERDR_VERSION=0.9.5

# The download needs curl, sha256sum and a shell, and the check below needs a
# base like the ones this overlay lands on: the `shell` kit's own image, which
# herdr.dockerfile builds on too, has all of it. Nothing of this stage ships
# except what it stages under /out.
FROM docker.io/sbx/shell:latest AS build

# TARGETARCH is BuildKit's per-platform arg: it names the platform each leg of
# a multi-platform build targets, so the download picks the matching release
# asset. Staging writes outside $HOME, so this stage runs as root.
ARG TARGETARCH
ARG HERDR_VERSION
USER root

# SHA-256 of herdr-linux-x86_64 and herdr-linux-aarch64 for the default version:
# the digests GitHub records for the official release assets, which match the
# `sha256` values https://herdr.dev/latest.json lists for them. Bumping the
# version without updating both fails the build on purpose.
ARG HERDR_SHA256_AMD64=14d9e8bc8b4a9e0118d77c32266f76d461f09b40342eb23752960bd89f59929d
ARG HERDR_SHA256_ARM64=17d7536f2da50859523680ef279dffcac8e4a235f4e46fe8da6c2ec44141897c

# The release assets are bare static (musl) executables, so the binary needs
# nothing from the libc of the base it lands on. Root-owned in /usr/local/bin,
# which is on PATH on any base.
#
# The kit's own files go under /opt/herdr-kit rather than the workload's
# /usr/local/share/herdr-kit. An overlay's directory entries replace the base's,
# owner included, and the `shell` base hands /usr/local/share to the agent: an
# overlay shipping it root-owned would take it back. /opt is root-owned on any
# base, so shipping it changes nothing.
#
# `herdr --skill` prints the agent skill that matches this exact binary. Written
# here rather than kept in the repo, it cannot drift from the CLI it describes;
# herdr-mixin.yaml declares the directory as an agent-skill@1 source.
RUN <<EOT
set -eux
case "${TARGETARCH}" in
  amd64) asset=herdr-linux-x86_64;  sha="${HERDR_SHA256_AMD64}" ;;
  arm64) asset=herdr-linux-aarch64; sha="${HERDR_SHA256_ARM64}" ;;
  *) echo "unsupported TARGETARCH: ${TARGETARCH}" >&2; exit 1 ;;
esac
curl --proto '=https' --tlsv1.2 -fsSL -o /tmp/herdr \
  "https://github.com/herdrdev/herdr/releases/download/v${HERDR_VERSION}/${asset}"
echo "${sha}  /tmp/herdr" | sha256sum -c -
install -d -o root -g root -m 0755 /out/usr/local/bin
install -o root -g root -m 0755 /tmp/herdr /out/usr/local/bin/herdr
rm -f /tmp/herdr

skill=/out/opt/herdr-kit/skills/herdr
install -d -o root -g root -m 0755 "${skill}"
/out/usr/local/bin/herdr --skill > "${skill}/SKILL.md"
chmod 0644 "${skill}/SKILL.md"
grep -qx 'name: herdr' "${skill}/SKILL.md"
EOT

# herdr's config: the same keys and values as herdr.dockerfile's. Only the
# comments that name the kit, its pristine copy or how herdr starts differ.
# Every key is in `herdr --default-config`; the comments say why each is set.
#
# Two copies. The pristine one stays root-owned beside the skill, so a user who
# breaks or deletes the live one can copy it back. The live one, and the two
# directories above it, are the agent's: herdr writes to the file itself (its
# settings screen saves there) and keeps its logs and session state beside it.
COPY --chmod=0644 <<'EOT' /out/opt/herdr-kit/config.toml
# herdr's settings for this sandbox, from the herdr-mixin kit. They are yours
# to change: herdr reads this file when its server starts, and
# `herdr server reload-config` applies an edit to a running server.
# `herdr --default-config` prints every key with its default, and
# /opt/herdr-kit/config.toml is this file as the kit shipped it.

# No first-run setup screen before the first pane.
onboarding = false

[terminal]
# Every pane is a bash login shell, like the one the `shell` kit opens.
# herdr's defaults would start $SHELL, or /bin/sh when it is unset, and
# never as a login shell on Linux.
default_shell = "/bin/bash"
shell_mode = "login"

[update]
# No background requests to herdr.dev. herdr is pinned in the image, so an
# update notice would have nothing to act on, and agent detection stays
# the rules built into this version.
version_check = false
manifest_check = false

[ui.sound]
# A sandbox has no audio device.
enabled = false
EOT

# The live copy, at the path herdr reads. Unlike the rest of this overlay it
# sits under the agent's home, because that is where herdr looks. Every level
# the overlay ships is stated, because each replaces the base's: /home stays
# root's and /home/agent and below are uid 1000's, the layout every sandbox
# base has (SPEC-v3 §12). Numeric, as the platform floor states them.
RUN install -d -o 0 -g 0 -m 0755 /out/home \
 && install -d -o 1000 -g 1000 -m 0755 /out/home/agent \
      /out/home/agent/.config /out/home/agent/.config/herdr \
 && install -o 1000 -g 1000 -m 0644 /out/opt/herdr-kit/config.toml \
      /out/home/agent/.config/herdr/config.toml

# The check, run against the overlay as it lands rather than against the build
# stage: the staged tree on a fresh base, as the agent user, with no network.
# herdr must resolve on PATH, exit 0 and print the pinned version, and accept
# the config it finds at ~/.config/herdr. The pin is a claim the descriptor
# publishes, so the build enforces it against what ships.
FROM docker.io/sbx/shell:latest AS verified
ARG HERDR_VERSION
USER root
COPY --from=build /out /out
COPY --from=build /out /
USER agent
RUN --network=none <<EOT
set -eux
test "$(command -v herdr)" = /usr/local/bin/herdr
version=$(herdr --version)
test "${version}" = "herdr ${HERDR_VERSION}"
herdr config check
EOT

# The overlay, copied out of the stage that checked it, so BuildKit cannot skip
# the check. No ENTRYPOINT, CMD, USER or WORKDIR: the workload's stay. No ENV:
# the herdr workload's SHELL belongs to the environment, which here is the
# workload's, and two kits setting one variable to different values refuse
# to compose; the config above already makes every pane a bash login shell. No
# LABEL: the flavor label names the workload's agent, not this kit.
FROM scratch
COPY --from=verified /out /
