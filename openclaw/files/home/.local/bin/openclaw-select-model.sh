#!/bin/sh
# Point OpenClaw's default model at a provider the host actually bound.
# OpenClaw only lists models for configured providers, so a default on an
# unbound one leaves the model picker with nothing else to choose.
#
# Shipped as kit content under files/home/, copied into the kit's own image
# by its recipe. Called by openclaw-gateway-up.sh before the gateway starts, with
# OPENCLAW_ANTHROPIC_BOUND=yes|no (that script owns oauth detection). Other
# providers are bound when SBX_CRED_<SERVICE>_MODE is not none. Only a default
# this script could have written is replaced, so a model the user picked with
# /model survives a restart. Fails soft: no bound provider keeps OpenClaw's own
# default.
#
# OpenAI runs on OpenClaw's own runtime whenever it is bound, not only as the
# default: its default Codex runtime installs the codex plugin from npm during
# gateway start, which outlasts the readiness wait in openclaw-gateway-up.sh.
PATH="/usr/local/bin:/usr/bin:/bin:$PATH"
export PATH

KEY=agents.defaults.model.primary
ANTHROPIC_MODEL=anthropic/claude-opus-5-5
OPENAI_MODEL=openai/gpt-6-astra
GOOGLE_MODEL=google/gemini-3.1-pro-preview
XAI_MODEL=xai/grok-4.7
GROQ_MODEL=groq/openai/gpt-oss-120b

bound() {
    [ "$(eval "printf %s \"\${SBX_CRED_$1_MODE:-none}\"")" != none ]
}

if bound OPENAI; then
    openclaw config set models.providers.openai.agentRuntime.id openclaw >/dev/null 2>&1 || true
fi

if [ "${OPENCLAW_ANTHROPIC_BOUND:-no}" = yes ]; then
    want=$ANTHROPIC_MODEL
elif bound OPENAI; then
    want=$OPENAI_MODEL
elif bound GOOGLE; then
    want=$GOOGLE_MODEL
elif bound XAI; then
    want=$XAI_MODEL
elif bound GROQ; then
    want=$GROQ_MODEL
else
    exit 0
fi

current=$(openclaw config get "$KEY" 2>/dev/null) || current=""
case "$current" in
    "" | "$ANTHROPIC_MODEL" | "$OPENAI_MODEL" | "$GOOGLE_MODEL" | "$XAI_MODEL" | "$GROQ_MODEL") ;;
    *) exit 0 ;;
esac

[ "$current" = "$want" ] || openclaw config set "$KEY" "$want" >/dev/null 2>&1 || true
