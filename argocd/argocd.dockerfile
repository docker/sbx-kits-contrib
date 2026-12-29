# syntax=docker/dockerfile:1
# The Argo CD CLI as an overlay: one pinned, digest-verified static binary.
ARG BASE_IMAGE=docker/sandbox-templates:shell-docker
FROM ${BASE_IMAGE} AS build

# Handed in from the descriptor's `version` arg, so the release is stated once.
# No default: the guard below fails rather than building a nonsense URL.
ARG ARGOCD_VERSION
ARG TARGETARCH

USER root

# The digests come from the release's cli_checksums.txt and are pinned to one
# release, so overriding `version` alone fails here instead of installing
# something the kit does not describe.
RUN set -eu; \
    [ -n "${ARGOCD_VERSION}" ] || { echo "ARGOCD_VERSION must be set" >&2; exit 1; }; \
    case "${TARGETARCH}" in \
      amd64) sha256=ba0626c66c1edb9f2e0b19ed3bae641c9994c915abb586e3ff226a58bd19034b ;; \
      arm64) sha256=073bd0bb7efd6c3d095aeed40b251e59146cec8cb29b75131a343c9679864bc4 ;; \
      *) echo "unsupported TARGETARCH: ${TARGETARCH} (expected amd64 or arm64)" >&2; exit 1 ;; \
    esac; \
    curl --proto '=https' --tlsv1.2 -fsSL -o /tmp/argocd \
      "https://github.com/argoproj/argo-cd/releases/download/v${ARGOCD_VERSION}/argocd-linux-${TARGETARCH}"; \
    echo "${sha256}  /tmp/argocd" | sha256sum -c -; \
    mkdir -p /out/usr/local/bin; \
    install -m 0755 -o 0 -g 0 /tmp/argocd /out/usr/local/bin/argocd; \
    rm -f /tmp/argocd

# The version in `provides` is a claim about content, so check it. The CLI
# prints `argocd: v3.6.7+803c55c`; the build metadata after `+` is dropped.
RUN set -eu; \
    reported="$(/out/usr/local/bin/argocd version --client --short)"; \
    installed="$(printf '%s\n' "${reported}" | sed -n 's/^argocd: v\([^+]*\).*/\1/p')"; \
    [ "${installed}" = "${ARGOCD_VERSION}" ] || { \
      echo "pin mismatch: kit declares ${ARGOCD_VERSION}, argocd reports '${reported}'" >&2; \
      exit 1; \
    }

# No ENTRYPOINT: the base workload keeps its launch command.
FROM scratch
COPY --from=build /out /
# Go straight to gRPC-Web, which is ordinary HTTPS requests through HTTPS_PROXY.
# Without this the CLI first tries native gRPC, which does not use that proxy,
# then falls back with a warning on every command.
ENV ARGOCD_OPTS=--grpc-web
