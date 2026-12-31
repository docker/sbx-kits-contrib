# syntax=docker/dockerfile:1
# mcp-grafana is a pinned native binary, so v3 can carry it in the mixin
# overlay instead of downloading it for every sandbox. The Python client stays
# a lifecycle hook because it must install against the composed base's Python.
FROM dhi.io/debian-base:trixie-dev AS build
# Handed in from the descriptor's `version` arg, so the release is stated once.
# No default: the guard below fails rather than building a nonsense URL.
ARG MCP_GRAFANA_VERSION
ARG TARGETARCH

# hadolint ignore=DL3008
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl \
 && rm -rf /var/lib/apt/lists/*

# The digests are pinned to one release, so overriding `version` alone fails
# here instead of installing something the kit does not describe. They come
# from the release's mcp-grafana_<version>_checksums.txt.
RUN set -eu; \
    [ -n "${MCP_GRAFANA_VERSION}" ] || { echo "MCP_GRAFANA_VERSION must be set" >&2; exit 1; }; \
    case "${TARGETARCH}" in \
      amd64) archive_arch=x64; sha256=d1b787e4c0739056da4bf073dac0d5f3dd726ddd381fcd0bf919a537fdb6bc7d ;; \
      arm64) archive_arch=arm64; sha256=62e72b00b2c06c6d245dc7413953c15ebfa0e9cb4d2ad75e50826eca1a3d3085 ;; \
      *) echo "unsupported TARGETARCH: ${TARGETARCH} (expected amd64 or arm64)" >&2; exit 1 ;; \
    esac; \
    mkdir -p /out/home/agent/.local/bin; \
    curl -fsSL -o /tmp/mcp-grafana.tgz \
      "https://github.com/grafana/mcp-grafana/releases/download/v${MCP_GRAFANA_VERSION}/linux.${archive_arch}.grafana.tar.gz"; \
    echo "${sha256}  /tmp/mcp-grafana.tgz" | sha256sum -c -; \
    tar -xzf /tmp/mcp-grafana.tgz -C /out/home/agent/.local/bin mcp-grafana; \
    chmod 0755 /out/home/agent/.local/bin/mcp-grafana; \
    [ "$(/out/home/agent/.local/bin/mcp-grafana --version)" = "${MCP_GRAFANA_VERSION}" ]

# The v2 kit's files/ tree ships these runbooks. Create /home as root-owned and
# normalize only /home/agent to uid 1000, preserving overlay ownership rules.
COPY files/home/runbooks /out/home/agent/runbooks
RUN chown 0:0 /out/home \
 && chown -R 1000:1000 /out/home/agent

# NO_PROXY is appended at shell start rather than set in the image config: the
# composer refuses two kits that set one variable to different values, and the
# base already sets NO_PROXY.
#
# GRAFANA_URL is joined here too, from the variables the host, scheme and path
# args export. Those exist only at create, so an image ENV could not hold it.
RUN mkdir -p /out/etc/profile.d \
 && printf '%s\n' \
      'export NO_PROXY="${NO_PROXY:+$NO_PROXY,}host.docker.internal"' \
      'export no_proxy="$NO_PROXY"' \
      'export GRAFANA_URL="${GRAFANA_SCHEME:-http}://${GRAFANA_HOST:-host.docker.internal:3000}${GRAFANA_PATH:-}"' \
      > /out/etc/profile.d/grafana-env.sh

# The overlay: no entrypoint, so the base workload keeps its launch command.
FROM scratch
COPY --from=build /out /
