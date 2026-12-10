# syntax=docker/dockerfile:1
# Lumo Code baked into the shell template (no Docker engine; Lumo doesn't run
# containers). The base is a floating tag, so CI rebuilds on a schedule.
ARG BASE_IMAGE=docker/sandbox-templates:shell
FROM ${BASE_IMAGE}

# Re-declared so the LABEL below can use it.
ARG BASE_IMAGE

# Set from lumo.yaml's `version` arg. To bump, change this default, both
# digests below and lumo.yaml, and the same in ../lumo-mixin. Digests are the
# published lumo-<target>.tar.gz.sha256 files.
ARG LUMO_VERSION=0.6.1
ARG TARGETARCH

USER root

# Download the static release for this arch, check its digest, and check that
# the binary reports the pinned version.
RUN set -eu; \
    case "${TARGETARCH}" in \
      amd64) \
        target="x86_64-unknown-linux-musl"; \
        sha256=0e92844aaadd1bb862ed015979f26c1e90f7d8babd3eb4d83dba65863c16ba8e ;; \
      arm64) \
        target="aarch64-unknown-linux-musl"; \
        sha256=a8821cb8ad518781bf5197ca0a6e4b3233912d199a3a03fc1101e081ec821e3f ;; \
      *) echo "unsupported TARGETARCH: ${TARGETARCH} (expected amd64 or arm64)" >&2; exit 1 ;; \
    esac; \
    tmp="$(mktemp -d)"; \
    curl --proto '=https' --tlsv1.2 -fsSL -o "${tmp}/lumo.tgz" \
      "https://lumo.protondownload.com/code/${LUMO_VERSION}/lumo-${target}.tar.gz"; \
    echo "${sha256}  ${tmp}/lumo.tgz" | sha256sum -c -; \
    tar -C "${tmp}" -xzf "${tmp}/lumo.tgz"; \
    test -f "${tmp}/lumo" || { echo "the archive has no lumo binary" >&2; exit 1; }; \
    install -o 0 -g 0 -m 0755 "${tmp}/lumo" /usr/local/bin/lumo; \
    rm -rf "${tmp}"; \
    reported="$(/usr/local/bin/lumo --version)"; \
    echo "lumo --version: ${reported}"; \
    [ "${reported}" = "lumo ${LUMO_VERSION}" ] || { \
      echo "pin mismatch: kit declares ${LUMO_VERSION}, lumo reports '${reported}'" >&2; \
      exit 1; \
    }

# Created here so ~/.lumo belongs to the agent, not root.
RUN install -d -o 1000 -g 1000 -m 0700 /home/agent/.lumo

# No approval prompts; the sandbox is the boundary.
# - allow: Lumo asks before every call once a session has read outside content,
#   and it counts the MCP gateway's tool descriptions as such. Allow rules
#   still apply then. `*>*` covers redirects; `mcp-mcp-gateway__*` is the
#   gateway's tools.
# - gate: false turns off the always-checked commands (rm -rf, sudo,
#   git reset --hard, ...).
# Lumo still asks before the agent edits ~/.lumo itself; that can't be turned
# off.
COPY --chown=1000:1000 --chmod=0600 <<'EOF' /home/agent/.lumo/permissions.json
{
  "gate": false,
  "allow": [
    "bash__run(*)",
    "bash__run(*>*)",
    "filesystem__fs_write(*)",
    "filesystem__fs_edit(*)",
    "mcp-mcp-gateway__*"
  ]
}
EOF

# The binary is pinned and root-owned; update by recreating the sandbox.
ENV LUMO_NO_UPDATE_CHECK=1

# sbx reads the flavor as the image's agent name.
LABEL com.docker.sandboxes.flavor="lumo"
LABEL com.docker.sandboxes.base="${BASE_IMAGE}"

USER agent
WORKDIR /home/agent/workspace

# Runs `lumo --mode yolo`, plus --reasoning when the `reasoning` kit arg is on.
# Launch arguments (e.g. the agent-sessions `-p <prompt>`) arrive as "$@".
ENTRYPOINT ["sh", "-c", "if [ \"${LUMO_KIT_REASONING:-off}\" = on ]; then set -- --reasoning \"$@\"; fi; exec lumo --mode yolo \"$@\"", "lumo"]
