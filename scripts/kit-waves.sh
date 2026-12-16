#!/usr/bin/env bash
# Split a list of kits into waves, each a JSON array of at most WAVE_SIZE kits.
#
# Usage:
#   KITS='["goose","claude"]' scripts/kit-waves.sh   # a JSON array of names
#   KITS='goose claude'       scripts/kit-waves.sh   # or names split by whitespace
#   KITS="$(scripts/discover-kits.sh)" scripts/kit-waves.sh
#
# The list is sorted (LC_ALL=C) and de-duplicated, then cut in order: wave 1 is
# the first WAVE_SIZE kits, wave 2 the next WAVE_SIZE, and so on. It prints
# exactly WAVE_COUNT lines, one per wave, and a wave with no kit is `[]`:
#
#   wave-1=["claude","goose"]
#   wave-2=[]
#   ...
#
# The lines go to stdout, and to $GITHUB_OUTPUT too when that is set, so a
# workflow step reads them as `steps.<id>.outputs.wave-<n>`. An empty or unset
# KITS is no kit at all: every wave is `[]`.
#
# Why waves: a workflow that turns the whole list into one matrix creates a
# job per kit at once, and GitHub counts a job as waiting from the moment it
# is created. A workflow that calls one wave after another (wave N+1 `needs`
# wave N) only creates the jobs of a wave when the wave before it has ended,
# so no job is created and then held.
#
# Exit codes: 0 sliced · 1 more kits than WAVE_SIZE * WAVE_COUNT · 2 KITS
# starts with `[` but is not one JSON array of names. Nothing is printed on
# stdout unless it is 0.
set -euo pipefail

# The one place that sets the shape of a run: at most WAVE_SIZE kits side by
# side in a lane, and room for WAVE_SIZE * WAVE_COUNT kits. The workflows spell
# out one job per wave and lane, because YAML cannot loop; after raising
# WAVE_COUNT, add those jobs. kit_waves_test.go and publish_waves_test.go fail
# until they are there.
#
# WAVE_COUNT stops at 12. GitHub allows a workflow file 50 calls of reusable
# workflows, a wave costs tck.yml four of them (one per lane), and
# kit_waves_test.go fails over 50. Past 120 kits the knob is WAVE_SIZE, which
# makes every wave that much wider.
WAVE_SIZE=10
WAVE_COUNT=10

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
if [ "$total" -gt $((WAVE_SIZE * WAVE_COUNT)) ]; then
  echo "::error::kit-waves: ${total} kits do not fit in ${WAVE_COUNT} waves of ${WAVE_SIZE}" \
    "($((WAVE_SIZE * WAVE_COUNT)) at most). Raise WAVE_COUNT in scripts/kit-waves.sh, up to 12," \
    "and add a job for each new wave to the workflows that call it. Past 12 waves, raise" \
    "WAVE_SIZE; the comment there says why." >&2
  exit 1
fi

# Every wave is built before any is printed. Each one is assigned on its own
# line so that `set -e` sees a failing jq: inside the arguments of printf it
# would not, and the line would come out as `wave-N=` with no value.
lines=""
i=1
while [ "$i" -le "$WAVE_COUNT" ]; do
  first=$(((i - 1) * WAVE_SIZE + 1))
  last=$((i * WAVE_SIZE))
  wave=$(printf '%s\n' "$sorted" | sed -n "${first},${last}p" | jq -R 'select(length > 0)' | jq -sc .)
  lines+="wave-${i}=${wave}"$'\n'
  i=$((i + 1))
done

if [ -n "${GITHUB_OUTPUT:-}" ]; then
  printf '%s' "$lines" | tee -a "$GITHUB_OUTPUT"
else
  printf '%s' "$lines"
fi
