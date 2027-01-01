# syntax=docker/dockerfile:1
# Gitleaks as an overlay: one pinned, digest-verified static binary.
ARG BASE_IMAGE=docker/sandbox-templates:shell-docker
FROM ${BASE_IMAGE} AS build

# Handed in from the descriptor's `version` arg, so the release is stated once.
# No default: the guard below fails rather than building a nonsense URL.
ARG GITLEAKS_VERSION
ARG TARGETARCH

USER root

# The digests come from the release's gitleaks_<version>_checksums.txt and are
# pinned to one release, so overriding `version` alone fails here instead of
# installing something the kit does not describe.
RUN set -eu; \
    [ -n "${GITLEAKS_VERSION}" ] || { echo "GITLEAKS_VERSION must be set" >&2; exit 1; }; \
    case "${TARGETARCH}" in \
      amd64) asset_arch=x64; sha256=551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb ;; \
      arm64) asset_arch=arm64; sha256=e4a487ee7ccd7d3a7f7ec08657610aa3606637dab924210b3aee62570fb4b080 ;; \
      *) echo "unsupported TARGETARCH: ${TARGETARCH} (expected amd64 or arm64)" >&2; exit 1 ;; \
    esac; \
    curl --proto '=https' --tlsv1.2 -fsSL -o /tmp/gitleaks.tgz \
      "https://github.com/gitleaks/gitleaks/releases/download/v${GITLEAKS_VERSION}/gitleaks_${GITLEAKS_VERSION}_linux_${asset_arch}.tar.gz"; \
    echo "${sha256}  /tmp/gitleaks.tgz" | sha256sum -c -; \
    mkdir /tmp/gitleaks; \
    tar -C /tmp/gitleaks -xzf /tmp/gitleaks.tgz gitleaks LICENSE; \
    # Explicit owner: the tarball carries the publisher's own uid.
    install -D -m 0755 -o 0 -g 0 /tmp/gitleaks/gitleaks /out/usr/local/bin/gitleaks; \
    install -D -m 0644 -o 0 -g 0 /tmp/gitleaks/LICENSE /out/usr/local/share/doc/gitleaks/LICENSE; \
    rm -rf /tmp/gitleaks /tmp/gitleaks.tgz

# The version in `provides` is a claim about content, so check it.
RUN set -eu; \
    installed="$(/out/usr/local/bin/gitleaks version)"; \
    [ "${installed#v}" = "${GITLEAKS_VERSION}" ] || { \
      echo "pin mismatch: kit declares ${GITLEAKS_VERSION}, gitleaks reports '${installed}'" >&2; \
      exit 1; \
    }

# No ENTRYPOINT: the base workload keeps its launch command.
FROM scratch
COPY --from=build /out /
