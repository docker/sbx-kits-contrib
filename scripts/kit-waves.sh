#!/usr/bin/env bash
# Split a list of kits into waves of at most WAVE_SIZE kits.
#
# Usage:
#   KITS='["goose","claude"]' scripts/kit-waves.sh   # a JSON array of names
#   KITS='goose claude'       scripts/kit-waves.sh   # or names split by whitespace
#   KITS="$(scripts/discover-kits.sh)" scripts/kit-waves.sh
#
# The list is sorted (LC_ALL=C) and de-duplicated, then cut in order: wave 1 is
# the first WAVE_SIZE kits, wave 2 the next WAVE_SIZE, and so on. It prints two
# lines:
#
#   waves=[{"wave":1,"kits":"[\"claude\",\"goose\"]"}]
#   wave-count=1
#
# `waves` is a JSON array with one entry per wave that holds a kit, made to be
# the `include` of a matrix. `kits` in an entry is a JSON array written as a
# string, so a workflow passes `matrix.kits` on as it is to an input that takes
# a JSON array of kits. `wave-count` is how many entries there are.
#
# The lines go to stdout, and to $GITHUB_OUTPUT too when that is set, so a
# workflow step reads them as `steps.<id>.outputs.waves` and
# `steps.<id>.outputs.wave-count`. An empty or unset KITS is no kit at all:
# `waves=[]` and `wave-count=0`. A matrix over no entry is an error, so a
# workflow checks `wave-count` before it reads `waves`.
#
# Why waves: a matrix over the whole list creates a job per kit at once, and
# GitHub counts a job as waiting from the moment it is created. The workflows
# instead run a matrix over the waves, one wave at a time, where each wave
# calls a workflow that holds the per-kit jobs. tck.yml says what that relies
# on and how to check it.
#
# Exit codes: 0 sliced · 1 more waves than one matrix holds · 2 KITS starts
# with `[` but is not one JSON array of names. Nothing is printed on stdout
# unless it is 0.
set -euo pipefail

# The one setting: at most WAVE_SIZE kits side by side in a lane.
WAVE_SIZE=10

# Not a setting: GitHub allows one matrix 256 jobs, and each wave is one.
MATRIX_LIMIT=256

kits=${KITS-}

if [[ $kits =~ ^[[:space:]]*\[ ]]; then
  # Slurped (-s), so that two arrays one after the other are refused too.
  if ! names=$(jq -rs '
      if length == 1 and (.[0] | type == "array" and all(.[]; type == "string" and test("^[^[:space:]]+$")))
      then .[0][]
      else error("not one array of names")
      end' <<<"$kits" 2>/dev/null); then
    echo "kit-waves: KITS is not one JSON array of kit names: ${kits}" >&2
    exit 2
  fi
else
  names=$(printf '%s' "$kits" | tr -s '[:space:]' '\n')
fi

sorted=$(printf '%s\n' "$names" | LC_ALL=C sort -u | sed '/^$/d')

total=0
if [ -n "$sorted" ]; then
  total=$(printf '%s\n' "$sorted" | wc -l)
  total=$((total))
fi
count=$(((total + WAVE_SIZE - 1) / WAVE_SIZE))
if [ "$count" -gt "$MATRIX_LIMIT" ]; then
  echo "::error::kit-waves: ${total} kits make ${count} waves of ${WAVE_SIZE}, and one matrix holds" \
    "${MATRIX_LIMIT} at most. Raise WAVE_SIZE in scripts/kit-waves.sh." >&2
  exit 1
fi

# Built before anything is printed, and assigned on its own line so that
# `set -e` sees a failing jq: inside the arguments of printf it would not, and
# the line would come out as `waves=` with no value.
waves=$(printf '%s\n' "$sorted" | jq -Rnc --argjson size "$WAVE_SIZE" '
  [inputs | select(length > 0)] as $kits
  | [range(0; $kits | length; $size) as $first
     | {wave: ($first / $size + 1), kits: ($kits[$first:$first + $size] | tojson)}]')

lines="waves=${waves}"$'\n'"wave-count=${count}"$'\n'

if [ -n "${GITHUB_OUTPUT:-}" ]; then
  printf '%s' "$lines" | tee -a "$GITHUB_OUTPUT"
else
  printf '%s' "$lines"
fi
