# syntax=docker/dockerfile:1
# Content of the `freehand` workload kit: Freehand baked into the shell
# template, so sandbox creation only pulls the image and the network policy
# has no install phase. PyPI and uv's Python download happen here, at build,
# which no policy phase governs.
#
# The base is a floating tag, which is why CI also rebuilds on a schedule.
ARG BASE_IMAGE=docker/sandbox-templates:shell
FROM ${BASE_IMAGE}

# Re-declared inside the stage: an ARG defined before the first FROM is
# visible only to FROM lines, and the LABEL below needs it.
ARG BASE_IMAGE

USER agent
WORKDIR /home/agent

# Supplied by the descriptor's `version` arg; no default here, so the pin
# lives in freehand.yaml alone and a missing value fails the build.
ARG FREEHAND_VERSION

# Python 3.12, as upstream's own install.sh uses, rather than the base's
# newer interpreter. UV_TOOL_BIN_DIR puts the real launcher outside PATH:
# ~/.local/bin/freehand is the sandbox wrapper (files/freehand), which hands
# every command except `login` and `web` straight to it.
#
# The checks run after the wrapper is in place and go through it, so they
# prove the command users type, not only the install.
COPY --chown=1000:1000 --chmod=0755 files/freehand /home/agent/.local/bin/freehand
RUN <<'EOF'
set -eu
[ -n "${FREEHAND_VERSION}" ] || { echo "FREEHAND_VERSION must be set" >&2; exit 1; }
UV_TOOL_BIN_DIR=/home/agent/.local/libexec/freehand \
  uv tool install --python 3.12 "freehand-ai==${FREEHAND_VERSION}"
test -x /home/agent/.local/libexec/freehand/freehand
reported="$(/home/agent/.local/bin/freehand --version)"
echo "freehand --version: ${reported}"
case "${reported}" in
  *"${FREEHAND_VERSION}"*) ;;
  *) echo "pin mismatch: descriptor says ${FREEHAND_VERSION}, freehand reports '${reported}'" >&2; exit 1 ;;
esac
/home/agent/.local/bin/freehand --help >/dev/null
# Freehand's home, created here so it belongs to the agent: the runtime
# writes AGENTS.md and mounts skills into it, and a directory it has to
# create itself ends up root's, which Freehand then cannot write.
install -d -m 0700 /home/agent/.freehand
EOF

# Overrides the base's flavor: sbx reads it as the image's agent identifier.
LABEL com.docker.sandboxes.flavor="freehand"
# Informational: the floating base this image was actually built on.
LABEL com.docker.sandboxes.base="${BASE_IMAGE}"

# Under sbx@1 the working directory is where the host places the workspace.
WORKDIR /home/agent/workspace
ENTRYPOINT ["freehand"]
