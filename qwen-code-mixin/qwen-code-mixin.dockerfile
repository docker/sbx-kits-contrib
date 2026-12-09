# syntax=docker/dockerfile:1
# Qwen Code as an overlay.
#
# WHY THIS OVERLAY CARRIES ITS OWN NODE, where the workload (../qwen-code)
# uses the template's: the workload owns its root filesystem and can assert
# the Node it stands on, but a mixin lands on a base it cannot see. Qwen Code
# needs Node >= 22; a base may have an older Node, a Node on a different path,
# or none at all (an agent workload built on something other than the
# sandbox templates). Relying on the base's would make the overlay work on
# some bases and fail at launch on others -- and nothing in requires/provides
# can state "Node >= 22", because no base provides a name for its runtime.
#
# So everything lives under one private prefix, /opt/qwen-code: a pinned,
# checksummed Node, and the npm package installed against it. The only thing
# outside the prefix is a launcher in /usr/local/bin that runs the package
# with that Node by absolute path. Nothing here touches the base's own node,
# npm or global prefix, so composing this onto a workload that has its own
# Node (or its own Qwen Code) changes neither.
ARG BASE_IMAGE=docker/sandbox-templates:shell-docker
FROM ${BASE_IMAGE} AS build

# THE PINS. QWEN_CODE_VERSION is the kit's `version` arg (qwen-code-mixin.yaml
# validates it and expands it into `provides` and `version:`); no default, so
# a missing value fails the build instead of installing `latest`.
ARG QWEN_CODE_VERSION

# The Node runtime the overlay carries. Not a kit arg: it is an implementation
# detail of this overlay, not something a user selects, and the checksums
# below have to move with it. 24.x is the LTS line ../openclaw-mixin also
# pins; Qwen Code declares engines.node >=22.0.0. To bump, take the newest
# 24.x from https://nodejs.org/dist/index.json and both sums from
# https://nodejs.org/dist/v<version>/SHASUMS256.txt.
ARG NODE_VERSION=24.23.0
ARG NODE_SHA256_AMD64=2fc22187ff0f84142061112bb34fa8e1f5161172f0735b8aa98ba45917fa2369
ARG NODE_SHA256_ARM64=2887a787e600588c0bac69748f8544b5627aff1e6957634225e6f59940297d7b
ARG TARGETARCH

# Root, because /opt belongs to root on every base this composes onto and the
# overlay ships it that way.
USER root

# The runtime: the official linux tarball, verified against the pinned
# SHA-256 before anything in it runs. These builds link only against glibc,
# which is what lets them run on any glibc base. `--no-same-owner` because
# the tarball records its builder's uid.
RUN set -eux; \
    case "${TARGETARCH}" in \
      amd64) arch=x64;   sha="${NODE_SHA256_AMD64}" ;; \
      arm64) arch=arm64; sha="${NODE_SHA256_ARM64}" ;; \
      *) echo "unsupported TARGETARCH: ${TARGETARCH} (expected amd64 or arm64)" >&2; exit 1 ;; \
    esac; \
    tarball="node-v${NODE_VERSION}-linux-${arch}.tar.xz"; \
    curl --proto '=https' --tlsv1.2 -fsSL -o "/tmp/${tarball}" "https://nodejs.org/dist/v${NODE_VERSION}/${tarball}"; \
    echo "${sha}  /tmp/${tarball}" | sha256sum -c -; \
    mkdir -p /opt/qwen-code/node; \
    tar -xJf "/tmp/${tarball}" -C /opt/qwen-code/node --strip-components=1 --no-same-owner; \
    rm "/tmp/${tarball}"; \
    [ "$(/opt/qwen-code/node/bin/node --version)" = "v${NODE_VERSION}" ]

# The package, installed by that Node's own npm into the private prefix.
#
#   - `--prefix /opt/qwen-code` overrides the template's NPM_CONFIG_PREFIX, so
#     the package lands beside its runtime and not in the base's global tree.
#   - PATH puts the private Node first for the duration of the install, so
#     any install script of an optional dependency runs under the Node the
#     package will run under.
#   - `@<version>` is exact: a value naming no release fails here.
#   - The package has no dependencies, only platform optionalDependencies
#     (a native helper, node-pty, sharp, clipboard, a bun runtime); npm picks
#     the ones for the build platform, so each leg of a multi-platform build
#     carries its own native bits.
#   - The npm that ships with this Node gates dependency install scripts and
#     warns that it skipped one: @qwen-code/audio-capture's `node install.js`.
#     That script only looks for a microphone prebuild (which ships inside the
#     package regardless) and exits 0 whatever happens -- its own header says
#     a failure is non-fatal and voice input falls back to SoX/arecord. A
#     sandbox has no microphone, so the warning is left standing rather than
#     widening which scripts run at build time.
RUN set -eux; \
    [ -n "$QWEN_CODE_VERSION" ] || { echo "QWEN_CODE_VERSION must be set" >&2; exit 1; }; \
    export PATH="/opt/qwen-code/node/bin:$PATH" HOME=/root; \
    npm install -g --prefix /opt/qwen-code --no-fund --no-audit --no-update-notifier \
      "@qwen-code/qwen-code@${QWEN_CODE_VERSION}"; \
    npm cache clean --force; \
    test -f /opt/qwen-code/lib/node_modules/@qwen-code/qwen-code/cli-entry.js

# The launcher. A script rather than npm's bin symlink because that symlink's
# target starts `#!/usr/bin/env node` and would run under whatever `node` the
# base has first on PATH -- the exact dependency this overlay exists to cut.
# exec keeps signals and the exit status the CLI's own.
RUN set -eux; \
    printf '%s\n' \
      '#!/bin/sh' \
      '# Installed by the qwen-code-mixin kit: Qwen Code on its own pinned Node.' \
      'exec /opt/qwen-code/node/bin/node /opt/qwen-code/lib/node_modules/@qwen-code/qwen-code/cli-entry.js "$@"' \
      > /usr/local/bin/qwen; \
    chmod 0755 /usr/local/bin/qwen

# Staged into /out: the private prefix and the launcher, nothing under /home.
#
# npm tarballs keep whatever uid their publisher had, and an overlay's file
# owners are real accounts on the base it lands on; the whole prefix is
# normalized to root, which is how a root-installed tree looks anyway. Nothing
# writes into it at run time: auto-update is off in the settings the install
# hook seeds, and the network policy does not allow the update host.
RUN set -eux; \
    mkdir -p /out/opt /out/usr/local/bin; \
    cp -a /opt/qwen-code /out/opt/qwen-code; \
    cp -a /usr/local/bin/qwen /out/usr/local/bin/qwen; \
    chown -R 0:0 /out/opt/qwen-code /out/usr/local/bin/qwen

# The gate, run where the overlay will actually live: the staged tree copied
# onto a clean base, as the agent user, with no network and with PATH emptied
# so neither the base's node nor its npm prefix can stand in for the overlay's.
# The version comparison is what keeps the provide honest -- the descriptor
# publishes `qwen-code@${QWEN_CODE_VERSION}` -- and `qwen --version` reaches no
# network, so the comparison is exact.
FROM ${BASE_IMAGE} AS verified
ARG QWEN_CODE_VERSION
USER root
COPY --from=build /out /out
COPY --from=build /out /
USER agent
RUN --network=none set -eux; \
    reported="$(env -i HOME=/home/agent PATH=/nonexistent /usr/local/bin/qwen --version)"; \
    echo "qwen --version: $reported"; \
    [ "$reported" = "$QWEN_CODE_VERSION" ] || { \
      echo "pin mismatch: descriptor says $QWEN_CODE_VERSION, overlay reports '$reported'" >&2; \
      exit 1; \
    }

# The overlay: the private prefix and its launcher, landing on any base. No
# ENTRYPOINT -- the base workload's launch command stays and the user runs
# `qwen` from its shell.
FROM scratch
COPY --from=verified /out /

# Only this kit sets these, so they merge into the composed image without a
# conflict. They are on the final stage because build-stage config is
# discarded with the stage.
#
#   QWEN_USAGE_STATISTICS_ENABLED=false -- the environment wins over
#     settings.json for this flag, so the telemetry beacon and the models.dev
#     refresh stay off even with a settings.json the install hook left alone.
#   QWEN_CODE_SUPPRESS_YOLO_WARNING=1 -- the microVM is the sandbox, so the
#     warning `--yolo` prints about Qwen Code's own sandbox being off is noise.
ENV QWEN_USAGE_STATISTICS_ENABLED=false \
    QWEN_CODE_SUPPRESS_YOLO_WARNING=1
