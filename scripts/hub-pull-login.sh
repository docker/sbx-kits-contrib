#!/usr/bin/env bash
# Sign the runner's Docker CLI in to Docker Hub with the project's read-only
# account, so image pulls (the buildx builder image, base images) do not depend
# on the sign-in a hosted runner comes with.
#
# Usage:
#   HUB_USERNAME=... HUB_TOKEN=... scripts/hub-pull-login.sh
#
# With no username or no token it does nothing and exits 0: a pull request from
# a fork has no secrets, and its pulls go on as the runner's own sign-in allows.
#
# Many jobs sign in as the same account within a minute, and Hub answers 429
# past its login rate. So a failed login is retried, a little later each time.
#
# Environment:
#   HUB_USERNAME, HUB_TOKEN   the account and its read-only token
#   HUB_LOGIN_ATTEMPTS        default 5
#   HUB_LOGIN_BACKOFF         default 5   seconds, multiplied by the attempt
#
# Exit codes: 0 signed in, or nothing to sign in with · 1 every attempt failed.
set -euo pipefail

attempts=${HUB_LOGIN_ATTEMPTS:-5}
backoff=${HUB_LOGIN_BACKOFF:-5}

# Whitespace pasted into a secret is kept by GitHub, and neither value can
# hold any.
user=$(printf '%s' "${HUB_USERNAME:-}" | tr -d '[:space:]')
token=$(printf '%s' "${HUB_TOKEN:-}" | tr -d '[:space:]')

if [ -z "$user" ] || [ -z "$token" ]; then
  echo "::notice::No Docker Hub read credentials here; pulls use the runner's own sign-in."
  exit 0
fi

n=1
until printf '%s' "$token" | docker login --username "$user" --password-stdin >/dev/null; do
  if [ "$n" -ge "$attempts" ]; then
    echo "::error::Docker Hub sign-in failed $attempts times." >&2
    exit 1
  fi
  sleep $((backoff * n))
  n=$((n + 1))
done
echo "Signed in to Docker Hub for pulls."
