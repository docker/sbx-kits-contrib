# syntax=docker/dockerfile:1
# Valkey as an overlay: the server and CLI from the official image, plus a
# config file and a start script.
#
# WHY THE IMAGE AND NOT THE RELEASE TARBALLS: the arm64 tarballs on
# download.valkey.io have a jemalloc built for 4 KB memory pages. Sandboxes on
# Apple silicon run a kernel with 16 KB pages, where that build aborts with
# "<jemalloc>: Unsupported system page size". The official image builds arm64
# for pages up to 64 KB. A build or a 4 KB kernel cannot catch this, so run the
# kit on Apple silicon before changing the source.

# valkey/valkey:9.2.2, pinned by its multi-arch index digest. The check below
# ties this digest to the descriptor's `version` arg.
FROM valkey/valkey@sha256:4f4df4329a2987d49cc51196136f523cbba2f8bd331cca23a7d85ca058e2d28d AS build

# Handed in from the descriptor's `version` arg.
ARG VALKEY_VERSION

USER root

ADD --checksum=sha256:9a67d40ae9076cd60b9d228135a9c0ce5d60f84f0c54c472965d4e03fdeb8f8f \
  https://raw.githubusercontent.com/valkey-io/valkey/${VALKEY_VERSION}/COPYING /tmp/COPYING
COPY files/ /out/

# `valkey-server --version` prints `Valkey server v=9.2.2 sha=...`. The version
# in `provides` is a claim about content, so check it.
RUN set -eu; \
    install -D -m 0755 -o 0 -g 0 -t /out/usr/local/bin \
      /usr/local/bin/valkey-server /usr/local/bin/valkey-cli; \
    install -D -m 0644 -o 0 -g 0 /tmp/COPYING /out/usr/local/share/doc/valkey/COPYING; \
    chown -R 0:0 /out; \
    chmod 0644 /out/etc/valkey/valkey.conf /out/usr/local/share/valkey/start.sh; \
    reported="$(/out/usr/local/bin/valkey-server --version)"; \
    installed="$(printf '%s\n' "${reported}" | sed -n 's/.* v=\([^ ]*\) .*/\1/p')"; \
    [ "${installed}" = "${VALKEY_VERSION}" ] || { \
      echo "pin mismatch: kit declares ${VALKEY_VERSION}, valkey reports '${reported}'" >&2; \
      exit 1; \
    }

# No ENTRYPOINT: the base workload keeps its launch command.
FROM scratch
COPY --from=build /out /
