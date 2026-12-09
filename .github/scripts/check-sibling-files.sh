#!/usr/bin/env bash
# Fail when a workload kit and its `-mixin` sibling ship different files at the
# same path under files/.
#
# Usage:
#   .github/scripts/check-sibling-files.sh            # every pair in the repo
#   .github/scripts/check-sibling-files.sh <kit>...   # the pairs these kits belong to
#
# Each kit builds with its own directory as the build context, so a file both
# halves COPY has to exist twice. A file at the same relative path in both is
# one file kept in two places, and editing only one copy ships a workload and
# a mixin that behave differently. Files only one half has are not compared.
#
# On GitHub Actions each difference is also reported as an annotation on the
# mixin's copy.
#
# Exit codes: 0 identical or no sibling · 1 copies differ.

set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root"

workloads=()
if [ $# -eq 0 ]; then
  for mixin in *-mixin; do
    [ -d "$mixin" ] && workloads+=("${mixin%-mixin}")
  done
else
  for kit in "$@"; do
    kit=${kit%/}
    kit=${kit##*/}
    workloads+=("${kit%-mixin}")
  done
fi

status=0
for workload in "${workloads[@]}"; do
  mixin=${workload}-mixin
  [ -d "$workload/files" ] && [ -d "$mixin/files" ] || continue
  while IFS= read -r -d '' path; do
    rel=${path#"$workload/files/"}
    [ -f "$mixin/files/$rel" ] || continue
    if ! cmp -s "$path" "$mixin/files/$rel"; then
      echo "error: $workload/files/$rel and $mixin/files/$rel differ; change both copies together" >&2
      if [ -n "${GITHUB_ACTIONS:-}" ]; then
        echo "::error file=$mixin/files/$rel::$workload/files/$rel and $mixin/files/$rel differ; change both copies together"
      fi
      status=1
    fi
  done < <(find "$workload/files" -type f -print0)
done

exit "$status"
