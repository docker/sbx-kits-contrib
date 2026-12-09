# syntax=docker/dockerfile:1
# The overlay: Freehand landing on a shell base.
#
# `uv tool install` cannot be relocated: the venv has absolute-path shebangs
# and the Python 3.12 it downloads lives under ~/.local/share/uv/python. So
# the install runs unmodified on the workload's base and the whole of
# /home/agent/.local is staged at the path it was built for. The bin entry
# alone would land a launcher with nothing behind it.
ARG BASE_IMAGE=docker/sandbox-templates:shell
FROM ${BASE_IMAGE} AS build

# Supplied by the descriptor's `version` arg; no default, so the pin lives in
# freehand-mixin.yaml alone and a missing value fails the build.
ARG FREEHAND_VERSION

USER agent
WORKDIR /home/agent

# The same layout as ../freehand: the real launcher outside PATH, the sandbox
# wrapper (files/freehand) as ~/.local/bin/freehand.
COPY --chown=1000:1000 --chmod=0755 files/freehand /home/agent/.local/bin/freehand
RUN <<'EOF'
set -eu
[ -n "${FREEHAND_VERSION}" ] || { echo "FREEHAND_VERSION must be set" >&2; exit 1; }
UV_TOOL_BIN_DIR=/home/agent/.local/libexec/freehand \
  uv tool install --python 3.12 "freehand-ai==${FREEHAND_VERSION}"
reported="$(/home/agent/.local/bin/freehand --version)"
case "${reported}" in
  *"${FREEHAND_VERSION}"*) ;;
  *) echo "pin mismatch: descriptor says ${FREEHAND_VERSION}, freehand reports '${reported}'" >&2; exit 1 ;;
esac
EOF

# Staged into /out rather than copied with `COPY --chown`, which would ship
# /home itself owned by the agent: an overlay's directory entries override
# the base's. Numeric ownership, because scratch has no /etc/passwd.
# ~/.freehand is created here so it belongs to the agent; the runtime writes
# AGENTS.md and mounts skills into it, and a directory it creates itself is
# root's, which Freehand then cannot write.
USER root
RUN mkdir -p /out/home/agent \
 && cp -a /home/agent/.local /out/home/agent/.local \
 && install -d -m 0700 /out/home/agent/.freehand \
 && chown -R 1000:1000 /out/home/agent

# The payload on a fresh base, run as the agent with no network: proves the
# staged tree is complete, not only the install it was copied from. The
# export below copies from this stage, so the check cannot be skipped.
FROM ${BASE_IMAGE} AS verified
USER root
COPY --from=build /out /out
COPY --from=build /out /
USER agent
RUN --network=none /home/agent/.local/bin/freehand --version \
 && /home/agent/.local/bin/freehand --help >/dev/null

FROM scratch
COPY --from=verified /out /
