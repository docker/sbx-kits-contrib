# syntax=docker/dockerfile:1
# Content recipe for the `qwen-code` workload kit: the sandbox template with
# Qwen Code baked in, so creating a sandbox downloads nothing and the
# descriptor needs no install-phase egress.
#
# The base is the Docker-enabled template, the one most agent workloads here
# use, so the agent can build and run containers for the project it is working
# on. It floats, which is why the Node floor below is asserted rather than
# assumed.
ARG BASE_IMAGE=docker/sandbox-templates:shell-docker
FROM ${BASE_IMAGE}

# Re-declared inside the stage: an ARG before the first FROM is visible only to
# FROM lines, and the LABEL below needs it.
ARG BASE_IMAGE

# THE PIN. The kit's `version` arg arrives as this build arg; qwen-code.yaml
# validates its shape and expands the same value into `provides` and into its
# own `version:` field.
#
# No default here, deliberately: an empty value would make the install below
# resolve `latest` while the descriptor went on asserting a number. A missing
# value fails the build instead; see the guard in the RUN.
ARG QWEN_CODE_VERSION

# The install runs as the agent, into the npm global prefix the template
# already gives the agent (NPM_CONFIG_PREFIX=/usr/local/share/npm-global,
# owned by uid 1000, on PATH). That is upstream's own documented install,
# `npm install -g @qwen-code/qwen-code`, unmodified apart from the pin, and it
# leaves the tree owned by the user who runs it.
USER agent

# Notes on the parts that are not obvious:
#
#   - The Node gate. The package declares engines.node >=22.0.0 and the
#     template's node satisfies that today (22.x when this was written), but
#     BASE_IMAGE floats and npm only *warns* on an engines mismatch. Asserting
#     the major here turns a template moving to an older Node into a failed
#     build rather than an image whose agent refuses to start.
#   - `@<version>`, not a range: npm resolves an exact version or fails, so a
#     value naming no published release fails the download rather than
#     installing something nearby.
#   - The package has no dependencies, only platform optionalDependencies
#     (a native helper, node-pty, sharp, clipboard, a bun runtime). npm picks
#     the ones matching the build platform, which is what makes each leg of a
#     multi-platform build carry its own native bits.
#   - `qwen --version` prints the bare version and reaches no network, so the
#     comparison is exact. It is what keeps the provide honest: the descriptor
#     publishes `qwen-code@${QWEN_CODE_VERSION}`, and an install that resolved
#     to anything else would publish a provide that lies about its content.
RUN set -eux; \
    [ -n "$QWEN_CODE_VERSION" ] || { echo "QWEN_CODE_VERSION must be set" >&2; exit 1; }; \
    node_major="$(node -p 'process.versions.node.split(".")[0]')"; \
    [ "$node_major" -ge 22 ] || { echo "Qwen Code needs Node >= 22; base has $(node --version)" >&2; exit 1; }; \
    npm install -g --no-fund --no-audit --no-update-notifier "@qwen-code/qwen-code@${QWEN_CODE_VERSION}"; \
    npm cache clean --force; \
    reported="$(qwen --version)"; \
    echo "qwen --version: $reported"; \
    [ "$reported" = "$QWEN_CODE_VERSION" ] || { \
      echo "pin mismatch: descriptor says $QWEN_CODE_VERSION, binary reports '$reported'" >&2; \
      exit 1; \
    }

# /usr/local/bin/qwen, pointing at npm's bin entry. The npm prefix is only on
# PATH because this template's image config puts it there; a lifecycle hook's
# PATH is the platform baseline, and the MCP-gateway startup hook resolves
# `qwen` through /usr/local/bin for exactly that reason. Absolute, so it does
# not depend on npm's relative link layout.
USER root
RUN set -eux; \
    ln -sf "$(npm prefix -g)/bin/qwen" /usr/local/bin/qwen; \
    test -x /usr/local/bin/qwen

# Only this kit sets these, so ENV is right for them (no merge conflict with
# another kit is possible).
#
#   QWEN_USAGE_STATISTICS_ENABLED=false -- the environment wins over
#     settings.json for this flag, so the telemetry beacon and the models.dev
#     refresh stay off even when the user brings their own settings, which the
#     seeding hook leaves alone. The network policy does not allow either host.
#   QWEN_CODE_SUPPRESS_YOLO_WARNING=1 -- `--yolo` without Qwen Code's own
#     sandbox prints a warning on every headless run. Here the microVM is the
#     sandbox, so the warning is noise on the agent-sessions output.
ENV QWEN_USAGE_STATISTICS_ENABLED=false \
    QWEN_CODE_SUPPRESS_YOLO_WARNING=1

# Overrides the base's flavor: sbx reads it as the image's agent, and
# scripts/verify-kit-image.sh requires it to equal the kit name.
LABEL com.docker.sandboxes.flavor="qwen-code"

# Informational: the base is a floating tag, so this records what the image
# was actually built on. start-docker=true is inherited from the base, which
# is what keeps the Docker engine running for the agent.
LABEL com.docker.sandboxes.base="${BASE_IMAGE}"

# The published identity is the platform floor's user; sbx@1 wants the image
# config to state it rather than inherit it.
USER agent

# Where the host places the workspace under sbx@1.
WORKDIR /home/agent/workspace

# `--yolo` auto-approves tool calls: the sandbox is the safety boundary, as it
# is for the other agent workloads here. The agent-sessions prompt tail
# appends to this, making the headless argv `qwen --yolo -p <prompt>`.
ENTRYPOINT ["qwen", "--yolo"]
