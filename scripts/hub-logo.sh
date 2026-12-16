#!/usr/bin/env bash
# Sync one kit's logo to its Docker Hub repository.
#
# Usage:
#   scripts/hub-logo.sh <kit>
#
# The logo is the descriptor's top-level `iconUrl`, downloaded and uploaded to
# the kit's Hub repository. An `iconUrl` that is this repository's own Hub logo
# URL is skipped: it would only copy Hub onto Hub. No `iconUrl` is a skip, not
# an error. Logo files are deliberately not kept in this repository: they are
# third-party trademarks, and this tree is Apache-2.0.
#
# Hub judges the image, and two of its rules are known because it has refused
# logos over them: a PNG larger than 1000x1000 ("maximum logo size is
# 1000x1000") and an SVG whose root element has no `width` and `height`
# ("invalid svg height"). Both are checked here, before anything is uploaded,
# so a dry run reports them. One case is repaired instead of refused: an SVG
# root with a `viewBox` and neither attribute gets `width` and `height` from
# the viewBox, which changes no drawing. A PNG is never resized.
#
# A REFUSED logo is its own outcome, apart from an error. The image is at a
# third-party URL, so it can turn unacceptable with no change in this
# repository. Refusals are: not PNG or SVG, over a size limit, an SVG without a
# usable size, an `iconUrl` that answers 404 or 410, and an upload Hub answers
# with 400, 413, 415 or 422. ON_REFUSAL decides what a refusal does:
#
#   fail (default)  exit 3. A pull request uses this: the logo is stopped
#                   before it is merged.
#   warn            exit 0 with `action=refused`. The default branch uses this:
#                   the overview is already synced, and a logo Hub will not
#                   take must not turn that job red on every push.
#
# Under GitHub Actions a refusal is also an annotation (`::error::` or
# `::warning::`) and a line in the job summary, naming the kit and the rule.
#
# The upload is idempotent: the current logo is fetched through Hub's media
# alias and compared byte for byte; identical bytes upload nothing unless
# FORCE=true.
#
# Emits `source=`, `action=` and `detail=` on stdout, for $GITHUB_OUTPUT.
# `action` is one of uploaded, unchanged, skipped, dry-run, refused.
# Diagnostics go to stderr.
#
# Environment:
#   HUB_USERNAME, HUB_TOKEN   Hub login for the upload (not needed for DRY_RUN)
#   IMAGE_NAMESPACE           Hub namespace (default: sbx)
#   HUB_API                   Hub base URL (default: https://hub.docker.com);
#                             tests point it at a local server
#   DRY_RUN                   "true": resolve, validate and compare, never log in or upload
#   FORCE                     "true": upload even when the bytes already match
#   ON_REFUSAL                "fail" (default) or "warn": what a refused logo does
#   MAX_LOGO_BYTES            size cap (default: 1048576)
#   MAX_LOGO_PIXELS           width and height cap (default: 1000, Hub's limit)
#   REPO_ROOT                 repository root (default: the parent of this script's directory)
#
# Exit codes: 0 synced/unchanged/skipped, or refused under ON_REFUSAL=warn ·
# 1 transport or Hub error · 2 usage or kit error · 3 the logo was refused.
set -euo pipefail

SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
REPO_ROOT=${REPO_ROOT:-$(cd "$SCRIPT_DIR/.." && pwd)}
IMAGE_NAMESPACE=${IMAGE_NAMESPACE:-sbx}
HUB_API=${HUB_API:-https://hub.docker.com}
DRY_RUN=${DRY_RUN:-false}
FORCE=${FORCE:-false}
MAX_LOGO_BYTES=${MAX_LOGO_BYTES:-1048576}
MAX_LOGO_PIXELS=${MAX_LOGO_PIXELS:-1000}
ON_REFUSAL=${ON_REFUSAL:-fail}
case "$ON_REFUSAL" in fail|warn) ;; *) echo "error: ON_REFUSAL must be fail or warn, not '$ON_REFUSAL'" >&2; exit 2 ;; esac

usage() { echo "usage: $0 <kit>" >&2; exit 2; }
[ $# -eq 1 ] || usage
kit=$1
case "$kit" in */*|.|..|"") echo "error: '$kit' is not a kit name" >&2; exit 2 ;; esac
[ -d "$REPO_ROOT/$kit" ] || { echo "error: no kit directory $REPO_ROOT/$kit" >&2; exit 2; }

exec 3>&1 1>&2
# One line per key: a value is flattened, so text that came from a descriptor
# or from Hub cannot start a second key in $GITHUB_OUTPUT.
emit() { printf '%s=%s\n' "$1" "$(printf '%s' "$2" | tr '\r\n' '  ')" >&3; }
log() { printf '%s\n' "$*" >&2; }
die() { log "error: $*"; exit "${2:-1}"; }

workdir=$(mktemp -d)
trap 'rm -rf "$workdir"' EXIT

repo="${IMAGE_NAMESPACE}/${kit}"

# refuse <rule>: the logo itself is not acceptable. Not an error of this run:
# see ON_REFUSAL in the header.
refuse() {
  local rule level=error
  rule=$(printf '%s' "$1" | tr '\r\n' '  ')
  [ "$ON_REFUSAL" = warn ] && level=warning
  log "${level}: ${repo} logo not synced: ${rule}"
  if [ "${GITHUB_ACTIONS:-}" = true ]; then
    # `%` is the escape character of a workflow command.
    log "::${level} title=Hub logo not synced (${repo})::${kit}: ${rule//%/%25}"
    if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
      printf -- '- **%s** logo not synced: %s\n' "$repo" "$rule" >>"$GITHUB_STEP_SUMMARY"
    fi
  fi
  emit source "${source_kind:-iconUrl}"; emit action refused; emit detail "$rule"
  [ "$ON_REFUSAL" = warn ] && exit 0
  exit 3
}

alias_url="${HUB_API}/api/media/repos_logo/v1/${IMAGE_NAMESPACE}%2F${kit}"

# --- 1. the source: iconUrl --------------------------------------------------

descriptor_icon_url() {
  local d="$REPO_ROOT/$1/$1.yaml"
  [ -f "$d" ] || d="$REPO_ROOT/$1/$1.yml"
  [ -f "$d" ] || return 0
  awk '
    /^[[:space:]]*#/ { next }
    index($0, "iconUrl:") == 1 {
      sub(/^iconUrl:[[:space:]]*/, "")
      sub(/[[:space:]]+#.*$/, "")
      gsub(/^["'"'"']|["'"'"']$/, "")
      print
      exit
    }
  ' "$d"
}

source_kind=""; source_detail=""; logo="$workdir/logo"
icon=$(descriptor_icon_url "$kit")
if [ -z "$icon" ]; then
  log "$kit: no iconUrl in the descriptor; skipping"
  emit source none; emit action skipped; emit detail "no iconUrl"
  exit 0
fi
if [ "$icon" = "$alias_url" ] || [ "$icon" = "${alias_url}?type=logo" ] \
   || [ "$icon" = "https://hub.docker.com/api/media/repos_logo/v1/${IMAGE_NAMESPACE}%2F${kit}" ]; then
  log "$kit: iconUrl is this repository's own Hub logo; nothing to mirror"
  emit source none; emit action skipped; emit detail "iconUrl points at ${repo}'s own Hub logo"
  exit 0
fi
source_kind="iconUrl"; source_detail="$icon"
# A URL that is gone is the logo's fault and will not fix itself; anything else
# (DNS, a timeout, a 5xx, a rate limit) is transport and may.
code=$(curl --silent --show-error --location --max-time 30 --output "$logo" \
         --write-out '%{http_code}' "$icon" || echo 000)
code=${code: -3}
case "$code" in
  200) ;;
  404|410) refuse "could not download iconUrl $icon (HTTP $code): the file is not there" ;;
  *) die "could not download iconUrl $icon (HTTP $code)" ;;
esac

# --- 2. validate what we are about to upload --------------------------------

size=$(wc -c <"$logo" | tr -d ' ')
[ "$size" -gt 0 ] || refuse "$source_detail is empty"
[ "$size" -le "$MAX_LOGO_BYTES" ] || refuse "$source_detail is ${size} bytes, over the ${MAX_LOGO_BYTES}-byte cap"

magic=$(head -c 8 "$logo" | od -An -tx1 | tr -d ' \n')
head_text=$(head -c 512 "$logo" | tr -d '\0')
if [ "${magic:0:16}" = "89504e470d0a1a0a" ]; then
  mime=image/png
elif printf '%s' "$head_text" | grep -qi '<svg'; then
  mime=image/svg+xml
else
  refuse "$source_detail is neither PNG nor SVG by content"
fi

# Hub's own limits, checked here so that a dry run (a pull request) reports
# them and a real run stops before logging in.
if [ "$mime" = image/png ]; then
  # A PNG opens with its IHDR chunk: 4 bytes of length, "IHDR", then the width
  # and the height as big-endian 32-bit integers.
  ihdr=$(head -c 24 "$logo" | od -An -tx1 | tr -d ' \n')
  [ "${#ihdr}" -eq 48 ] && [ "${ihdr:24:8}" = "49484452" ] \
    || refuse "$source_detail is a PNG without an IHDR header"
  width=$((16#${ihdr:32:8})); height=$((16#${ihdr:40:8}))
  [ "$width" -le "$MAX_LOGO_PIXELS" ] && [ "$height" -le "$MAX_LOGO_PIXELS" ] \
    || refuse "$source_detail is a ${width}x${height} PNG; Docker Hub accepts a logo of at most ${MAX_LOGO_PIXELS}x${MAX_LOGO_PIXELS} pixels"
  dimensions="${width}x${height}"
else
  # The root element only: a nested <svg> or a shape with its own width does
  # not count. sed reads to the end, so the pipeline cannot die of SIGPIPE.
  svg_root=$(tr -d '\0' <"$logo" | tr '\n\r\t' '   ' | grep -ao '<svg[^>]*>' | sed -n 1p)
  [ -n "$svg_root" ] || refuse "$source_detail is an SVG without a readable root <svg> element"
  root_has() { printf '%s' "$svg_root" | grep -Eq "[[:space:]]$1[[:space:]]*="; }
  if root_has width && root_has height; then
    dimensions="width and height set"
  elif ! root_has width && ! root_has height && root_has viewBox; then
    # The viewBox is "min-x min-y width height", separated by spaces or commas.
    # Its last two numbers become the size, scaled down together when one is
    # over the cap: the viewBox stays, so the drawing is the same.
    viewbox=$(printf '%s' "$svg_root" | sed -nE "s/.*[[:space:]]viewBox[[:space:]]*=[[:space:]]*[\"']([^\"']*)[\"'].*/\1/p")
    read -r _ _ vb_width vb_height vb_extra <<<"${viewbox//,/ }" || true
    number='^[0-9]+(\.[0-9]+)?$'
    if [[ "${vb_width:-}" =~ $number ]] && [[ "${vb_height:-}" =~ $number ]] && [ -z "${vb_extra:-}" ]; then
      svg_size=$(awk -v w="$vb_width" -v h="$vb_height" -v max="$MAX_LOGO_PIXELS" 'BEGIN {
        if (w <= 0 || h <= 0) exit 1
        longest = (w > h) ? w : h
        if (longest > max) { w = w * max / longest; h = h * max / longest }
        printf "%g %g", w, h
      }') || svg_size=""
    else
      svg_size=""
    fi
    [ -n "$svg_size" ] \
      || refuse "$source_detail is an SVG whose root element has no width and height, and its viewBox '${viewbox}' does not give a size; Docker Hub rejects it as an invalid svg height"
    width=${svg_size% *}; height=${svg_size#* }
    # The trailing x keeps the file's final newlines through $(...).
    svg_text=$(tr -d '\0' <"$logo"; printf x); svg_text=${svg_text%x}
    svg_before=${svg_text%%<svg*}
    printf '%s<svg width="%s" height="%s"%s' "$svg_before" "$width" "$height" "${svg_text:$((${#svg_before} + 4))}" >"$logo"
    size=$(wc -c <"$logo" | tr -d ' ')
    dimensions="width=${width} height=${height} added from viewBox '${viewbox}'"
  else
    refuse "$source_detail is an SVG whose root element needs both a width and a height, or neither and a viewBox to take them from; Docker Hub rejects it as an invalid svg height"
  fi
fi
log "$kit: logo from $source_kind ($source_detail): $mime, ${size} bytes, ${dimensions}"

# --- 3. compare with what Hub serves now ------------------------------------

current="$workdir/current"
code=$(curl --silent --show-error --location --max-time 30 --output "$current" \
         --write-out '%{http_code}' "$alias_url" || echo 000)
case "$code" in
  200)
    if cmp -s "$logo" "$current"; then
      if [ "$FORCE" != "true" ]; then
        log "$kit: Hub already serves these exact bytes"
        emit source "$source_kind"; emit action unchanged; emit detail "$source_detail"
        exit 0
      fi
      log "$kit: bytes match but FORCE=true, uploading anyway"
    else
      log "$kit: Hub serves a different logo ($(wc -c <"$current" | tr -d ' ') bytes); will replace it"
    fi
    ;;
  404) log "$kit: Hub has no logo for $repo yet" ;;
  000) die "could not reach $alias_url" ;;
  *)   die "$alias_url answered HTTP $code" ;;
esac

if [ "$DRY_RUN" = "true" ]; then
  log "$kit: dry run, not uploading"
  emit source "$source_kind"; emit action dry-run; emit detail "$source_detail"
  exit 0
fi

# --- 4. upload ---------------------------------------------------------------

[ -n "${HUB_USERNAME:-}" ] && [ -n "${HUB_TOKEN:-}" ] \
  || die "HUB_USERNAME and HUB_TOKEN are required to upload (set DRY_RUN=true to only check)" 2

jwt=$(
  jq -cn --arg username "$HUB_USERNAME" --arg password "$HUB_TOKEN" \
    '{username: $username, password: $password}' |
    curl --fail --silent --show-error --max-time 30 \
      --header 'Content-Type: application/json' --data-binary @- \
      "${HUB_API}/v2/users/login/" |
    jq -r '.token // empty'
) || die "Hub login failed"
[ -n "$jwt" ] || die "Hub login returned no token"

# The media endpoint takes the image as the raw request body with its MIME
# type as Content-Type; a multipart form is rejected as application/octet-stream.
response="$workdir/response"
code=$(curl --silent --show-error --max-time 60 --output "$response" --write-out '%{http_code}' \
         --request POST --header "Authorization: JWT $jwt" \
         --header "Content-Type: ${mime}" --data-binary "@${logo}" \
         "$alias_url" || echo 000)
case "$code" in
  2*) log "$kit: uploaded (HTTP $code)" ;;
  400|413|415|422)
    # Hub read the image and said no. Its reason is the rule to report.
    reason=$(jq -r '.details.reason // .message // empty' <"$response" 2>/dev/null || true)
    [ -n "$reason" ] || reason=$(head -c 300 "$response")
    refuse "Docker Hub refused $source_detail (HTTP $code): $reason"
    ;;
  *)  die "upload to $alias_url failed with HTTP $code: $(head -c 300 "$response")" ;;
esac

emit source "$source_kind"; emit action uploaded; emit detail "$source_detail"
