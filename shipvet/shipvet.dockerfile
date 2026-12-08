# syntax=docker/dockerfile:1.7
# shipvet CLI and stdio MCP server as a zero-dependency overlay.
FROM node:22-alpine AS build

ARG SHIPVET_VERSION=1.4.0
ARG SHIPVET_SHA256=c40d43f120a75c9c5808665890ad729ac149a5760b17ef06f28cd38b755bcdec

RUN set -eu; \
    wget -qO /tmp/shipvet.tgz \
      "https://registry.npmjs.org/shipvet/-/shipvet-${SHIPVET_VERSION}.tgz"; \
    echo "${SHIPVET_SHA256}  /tmp/shipvet.tgz" | sha256sum -c -; \
    mkdir -p /out/usr/local/lib/shipvet /out/usr/local/bin; \
    tar -xzf /tmp/shipvet.tgz -C /out/usr/local/lib/shipvet --strip-components=1; \
    rm -f /tmp/shipvet.tgz; \
    cat <<'EOF' > /out/usr/local/bin/shipvet
#!/bin/sh
set -eu
SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
exec node "${SCRIPT_DIR}/../lib/shipvet/bin/shipvet.mjs" "$@"
EOF
    chmod 0755 /out/usr/local/bin/shipvet /out/usr/local/lib/shipvet/bin/shipvet.mjs; \
    chown -R 0:0 /out/usr/local; \
    reported="$(/out/usr/local/bin/shipvet --version)"; \
    echo "shipvet --version: ${reported}"; \
    [ "${reported}" = "${SHIPVET_VERSION}" ] || { \
      echo "pin mismatch: kit declares ${SHIPVET_VERSION}, shipvet reports '${reported}'" >&2; \
      exit 1; \
    }

FROM scratch
COPY --from=build /out /
