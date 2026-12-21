# All locked CLI dependencies are JavaScript. Install once on the builder's
# architecture, then copy Node and its C++ libraries for each target.
FROM --platform=$BUILDPLATFORM node:24.24.0-bookworm-slim@sha256:115c0283a4266dd3efe6c0cd3841738842d8fd66fb8b4fd2eebbaee2ff7d27b8 AS deps
WORKDIR /app
COPY package.json package-lock.json ./
ARG TAVILY_CLI_VERSION
RUN npm ci --ignore-scripts --omit=dev --no-fund --no-audit \
    && reported="$(node node_modules/@tavily/cli/dist/cli.js --version)" \
    && echo "$reported" && test "$reported" = "tavily-cli $TAVILY_CLI_VERSION"

FROM node:24.24.0-bookworm-slim@sha256:115c0283a4266dd3efe6c0cd3841738842d8fd66fb8b4fd2eebbaee2ff7d27b8 AS runtime

FROM scratch
COPY --from=deps /app/node_modules/ /usr/local/lib/tavily/node_modules/
COPY --from=runtime /usr/local/bin/node /usr/local/lib/tavily/node
COPY --from=runtime /usr/lib/*-linux-gnu/libstdc++.so.6* /usr/local/lib/tavily/lib/
COPY --from=runtime /lib/*-linux-gnu/libgcc_s.so.1 /usr/local/lib/tavily/lib/
COPY --from=runtime /usr/local/LICENSE /usr/local/lib/tavily/LICENSE.node
COPY --chmod=0755 tvly /usr/local/bin/tvly
COPY --from=runtime /usr/share/doc/gcc-12-base/copyright /usr/local/lib/tavily/COPYRIGHT.gcc
COPY --from=runtime /usr/share/common-licenses/GPL-3 /usr/local/lib/tavily/GPL-3
COPY THIRD_PARTY_NOTICES.md /usr/local/lib/tavily/
