#!/usr/bin/env bash
# Turn the Runtime backend on for a scoped sbx daemon, and prove it is on.
#
# Usage:
#   scripts/sbx-runtime-backend.sh
#
# It runs three commands, in this order:
#   sbx settings set feature.runtime-backend true
#   sbx daemon restart
#   sbx diagnose --format json
# The backend is chosen when the daemon starts, so the restart is what applies
# the setting. The setting alone proves nothing: a build can accept it and
# still start the classic backend. So the diagnosis has to say `backend:
# runtime` on its stdout, in any letter case, with or without the quotes JSON
# puts around the key and the value. `backend` has to be the whole key and
# `runtime` the whole value: `requested_backend: runtime` is not the backend in
# use, and `backend: runtime-something` or `backend: runtime (...)` is another
# backend or a remark about this one. When the diagnosis does not say it, the
# script prints what it said and fails with "backend not proven", because a
# run that goes on from there would report results for a backend it never
# used.
#
# Run it after the daemon is signed in: `settings set` talks to the daemon and
# starts one when none is running.
#
# Environment:
#   APP_NAME   default sbx-kits-contrib-tck   the scoped daemon, as in
#              test-kit-e2e.sh
#
# Exit codes: 0 the Runtime backend is on · 1 the diagnosis does not name the
# Runtime backend · the status of `sbx settings set` or `sbx daemon restart`
# when one of them fails (127 when there is no sbx).
set -euo pipefail

APP_NAME=${APP_NAME:-sbx-kits-contrib-tck}

sbx --app-name "$APP_NAME" settings set feature.runtime-backend true
sbx --app-name "$APP_NAME" daemon restart

# Judged on what it prints, not on its exit status: a diagnosis that reports a
# problem elsewhere can exit non-zero and still name the backend. Only stdout
# is the diagnosis. stderr goes to the log as it is: an error message or a hint
# there can hold the words without the backend being on.
seen=$(sbx --app-name "$APP_NAME" diagnose --format json) || true

# The key starts at `backend` and the value ends at `runtime`: after it comes
# the closing quote, or a comma, a closing brace or the end of the line.
proof='(^|[^[:alnum:]_-])backend"?[[:space:]]*:[[:space:]]*"?runtime("|[[:space:]]*([,}]|$))'
if ! grep -qiE "$proof" <<<"$seen"; then
  echo "::error::backend not proven: \`sbx diagnose --format json\` does not say \`backend: runtime\`. It said:" >&2
  printf '%s\n' "$seen" >&2
  exit 1
fi

echo "Runtime backend is on."
