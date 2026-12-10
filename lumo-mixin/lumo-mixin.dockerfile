# syntax=docker/dockerfile:1
# Lumo Code as an overlay for any base: the static binary in /usr/local/bin
# and an agent-owned ~/.lumo. The base is a floating tag, so CI rebuilds on a
# schedule.
ARG BASE_IMAGE=docker/sandbox-templates:shell
FROM ${BASE_IMAGE} AS build

# Same pin and digests as ../lumo; bump both together.
ARG LUMO_VERSION=0.6.1
ARG TARGETARCH

USER root

# Same download and checks as ../lumo, staged under /out.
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
    mkdir -p /out/usr/local/bin; \
    # Owned by root, not by whatever uid the archive recorded.
    install -o 0 -g 0 -m 0755 "${tmp}/lumo" /out/usr/local/bin/lumo; \
    rm -rf "${tmp}"; \
    reported="$(/out/usr/local/bin/lumo --version)"; \
    echo "lumo --version: ${reported}"; \
    [ "${reported}" = "lumo ${LUMO_VERSION}" ] || { \
      echo "pin mismatch: kit declares ${LUMO_VERSION}, lumo reports '${reported}'" >&2; \
      exit 1; \
    }

# ~/.lumo owned by the agent. /home/agent too, because an overlay's directory
# entries replace the base's. Numeric ids, since scratch has no /etc/passwd.
RUN install -d -m 0700 /out/home/agent/.lumo \
 && chown -R 1000:1000 /out/home/agent

# Keep identical to ../lumo/lumo.dockerfile, which explains each rule.
COPY --chown=1000:1000 --chmod=0600 <<'EOF' /out/home/agent/.lumo/permissions.json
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

# Check the overlay on a fresh base, as the agent, without network.
FROM ${BASE_IMAGE} AS verified
USER root
COPY --from=build /out /out
COPY --from=build /out /
USER agent
RUN --network=none lumo --version

FROM scratch
COPY --from=verified /out /

# Merges into the composed image. Updates are off: the binary is pinned and
# root-owned.
ENV LUMO_NO_UPDATE_CHECK=1
