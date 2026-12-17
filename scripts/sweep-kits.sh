#!/usr/bin/env bash
# Print the kits a full sweep tests, as `kits=<JSON array>`.
#
# Usage:
#   scripts/sweep-kits.sh                        # every kit
#   KITS='goose claude' scripts/sweep-kits.sh    # only these
#
# A sweep is a run that tests kits whether or not they changed: the scheduled
# run of tck.yml and a manual one. With KITS empty or unset the list is every
# kit scripts/discover-kits.sh finds. Otherwise KITS names the kits, separated
# by whitespace or commas, and each one has to be a discovered kit: the list is
# typed by hand into a form, and a misspelt name must fail here, not become a
# job that tests nothing.
#
# The line goes to stdout, and to $GITHUB_OUTPUT too when that is set.
#
# Environment:
#   KITS       optional, see above
#   KIT_ROOT   default repo root   directory holding <kit>/<kit>.yaml
#
# Exit codes: 0 listed · 1 discovery failed, or KITS names something that is
# not a kit (nothing is printed on stdout).
set -euo pipefail

SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)

all=$("$SCRIPT_DIR/discover-kits.sh") || exit 1

wanted=$(printf '%s' "${KITS-}" | tr -s ',[:space:]' '\n' | sed '/^$/d' | LC_ALL=C sort -u)
if [ -z "$wanted" ]; then
  wanted=$all
fi

# Each line of $all is one fixed pattern that has to match a whole name.
unknown=$(printf '%s\n' "$wanted" | { grep -vxF -e "$all" || true; })
if [ -n "$unknown" ]; then
  echo "::error::sweep-kits: not a kit in this repository: $(printf '%s' "$unknown" | tr '\n' ' ')" >&2
  exit 1
fi

line="kits=$(printf '%s\n' "$wanted" | jq -R 'select(length > 0)' | jq -sc .)"
printf '%s\n' "$line"
if [ -n "${GITHUB_OUTPUT:-}" ]; then
  printf '%s\n' "$line" >>"$GITHUB_OUTPUT"
fi
