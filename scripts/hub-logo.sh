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
# so a dry run reports them. The other local checks are this script's own
# rules, not Hub's. Passing them does not mean Hub takes the image: Hub can
# still refuse it at the upload, which a dry run never reaches.
#
# One case is repaired instead of refused: an SVG root with a `viewBox` and
# neither attribute gets `width` and `height` from the viewBox, which changes
# no drawing. Hub has not been seen to take a repaired SVG yet. A PNG is never
# resized.
#
# A REFUSED logo is its own outcome, apart from an error. The image is at a
# third-party URL, so it can turn unacceptable with no change in this
# repository. These are all the refusals. The local ones, checked before
# logging in, so a dry run reports them:
#
#   - the `iconUrl` is not an https:// URL
#   - the `iconUrl` answers 404 or 410
#   - the file is empty, or over MAX_LOGO_BYTES
#   - the file is neither PNG nor SVG by content
#   - a PNG without an IHDR header, or wider or taller than MAX_LOGO_PIXELS
#   - an SVG with NUL bytes (UTF-16, or not text)
#   - an SVG whose root element cannot be read: the first element after the
#     prolog is not `<svg`, or its tag is cut short or malformed
#   - an SVG root with `width` and `height` that are not plain pixel numbers
#     ("64" or "64px"), or are 0, or are over MAX_LOGO_PIXELS
#   - an SVG root with only one of `width` and `height`, or with neither and
#     no `viewBox` that gives a width and a height over 0
#
# And the one only a real run can meet: Hub answers the upload with 400, 413,
# 415 or 422. ON_REFUSAL decides what a refusal does:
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
#   MAX_LOGO_PIXELS           width and height cap (default: 1000, Hub's limit
#                             for a PNG; applied to an SVG's size too)
#   REPO_ROOT                 repository root (default: the parent of this script's directory)
#
# Exit codes: 0 synced/unchanged/skipped, or refused under ON_REFUSAL=warn ·
# 1 transport or Hub error · 2 usage or kit error · 3 the logo was refused.
set -euo pipefail
# Bytes, not characters: the logo is read as it was served, in any encoding,
# and awk writes a decimal point whatever the caller's locale is.
export LC_ALL=C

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
# die <message> [exit code]. Flattened like emit: the message can carry text
# from Hub, and a line of it starting with `::` would be a workflow command.
die() { log "error: $(printf '%s' "$1" | tr '\r\n' '  ')"; exit "${2:-1}"; }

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
# The value comes from a descriptor, and the real run has Hub credentials in
# its environment. Only https is fetched, redirects included, and --url keeps
# a value starting with `-` from being read as a curl option.
case "$icon" in
  https://*) ;;
  *) refuse "iconUrl '$icon' is not an https:// URL" ;;
esac
# A URL that is gone is the logo's fault and will not fix itself; anything else
# (DNS, a timeout, a 5xx, a rate limit) is transport and may.
# curl prints 000 itself when it fails, and `|| echo` adds another: keep three.
code=$(curl --silent --show-error --location --max-time 30 --output "$logo" \
         --proto '=https' --proto-redir '=https' \
         --write-out '%{http_code}' --url "$icon" || echo 000)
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
  { [ "${#ihdr}" -eq 48 ] && [ "${ihdr:24:8}" = "49484452" ]; } \
    || refuse "$source_detail is a PNG without an IHDR header"
  width=$((16#${ihdr:32:8})); height=$((16#${ihdr:40:8}))
  { [ "$width" -le "$MAX_LOGO_PIXELS" ] && [ "$height" -le "$MAX_LOGO_PIXELS" ]; } \
    || refuse "$source_detail is a ${width}x${height} PNG; Docker Hub accepts a logo of at most ${MAX_LOGO_PIXELS}x${MAX_LOGO_PIXELS} pixels"
  dimensions="${width}x${height}"
else
  # Text only. NUL bytes mean UTF-16 or a file that is not text, and stripping
  # them would upload something that is neither.
  [ "$(tr -d '\0' <"$logo" | wc -c | tr -d ' ')" -eq "$size" ] \
    || refuse "$source_detail is an SVG with NUL bytes (UTF-16, or not text); a UTF-8 file is needed"
  # The trailing x keeps the file's final newlines through $(...).
  svg_text=$(cat "$logo"; printf x); svg_text=${svg_text%x}

  # The root element is the first thing after the prolog, so the prolog is
  # skipped piece by piece: a byte order mark, white space, the XML declaration
  # and other processing instructions, comments, a DOCTYPE. An `<svg` inside
  # one of those is not the root, and neither is a nested <svg>.
  svg_rest=$svg_text
  [[ "$svg_rest" == $'\xef\xbb\xbf'* ]] && svg_rest=${svg_rest:3}
  while :; do
    svg_rest=${svg_rest#"${svg_rest%%[![:space:]]*}"}
    case "$svg_rest" in
      '<!--'*'-->'*) svg_rest=${svg_rest#*-->} ;;
      '<?'*'?>'*)    svg_rest=${svg_rest#*\?>} ;;
      '<!DOCTYPE'*'>'*)
        svg_doctype=${svg_rest%%>*}
        if [[ "$svg_doctype" == *'['* ]]; then
          # An internal subset holds declarations with their own `>`: the
          # DOCTYPE ends at its `]>`.
          [[ "$svg_rest" == *']'* ]] || break
          svg_rest=${svg_rest#*]}
          svg_rest=${svg_rest#"${svg_rest%%[![:space:]]*}"}
          [[ "$svg_rest" == '>'* ]] || break
          svg_rest=${svg_rest#>}
        else
          svg_rest=${svg_rest#*>}
        fi
        ;;
      *) break ;;
    esac
  done
  # `<svg` and then white space, `/` or `>`: `<svg:svg` and `<svgfoo` are other
  # names, and XML is case-sensitive, so `<SVG` is too.
  svg_unreadable="$source_detail is an SVG without a readable root <svg> element"
  case "$svg_rest" in
    '<svg'[[:space:]/\>]*) ;;
    *) refuse "$svg_unreadable" ;;
  esac
  svg_before=${svg_text:0:$((${#svg_text} - ${#svg_rest}))}

  # The root tag's attributes, one at a time, up to its closing `>`. Reading
  # them as name="value" pairs is what keeps a word inside another attribute's
  # value (aria-label="the width = 1") from passing for an attribute.
  svg_attrs=${svg_rest:4}
  svg_attr='^([^[:space:]=/>"'\''<]+)[[:space:]]*=[[:space:]]*("([^"]*)"|'\''([^'\'']*)'\'')'
  has_width=false; has_height=false; has_viewbox=false
  svg_width=""; svg_height=""; viewbox=""
  while :; do
    svg_attrs=${svg_attrs#"${svg_attrs%%[![:space:]]*}"}
    case "$svg_attrs" in '>'*|'/>'*) break ;; esac
    [[ "$svg_attrs" =~ $svg_attr ]] || refuse "$svg_unreadable"
    svg_value="${BASH_REMATCH[3]}${BASH_REMATCH[4]}"
    case "${BASH_REMATCH[1]}" in
      width)   $has_width   || { has_width=true;   svg_width=$svg_value; } ;;
      height)  $has_height  || { has_height=true;  svg_height=$svg_value; } ;;
      viewBox) $has_viewbox || { has_viewbox=true; viewbox=$svg_value; } ;;
    esac
    svg_attrs=${svg_attrs:${#BASH_REMATCH[0]}}
  done

  number='^[0-9]+(\.[0-9]+)?$'
  if $has_width && $has_height; then
    # Read, not only found: the size is held to the same cap as a PNG's and as
    # a size taken from a viewBox. This is the script's rule. Hub has not been
    # seen to refuse a larger SVG, or one sized in another unit.
    width=${svg_width%px}; height=${svg_height%px}
    { [[ "$width" =~ $number ]] && [[ "$height" =~ $number ]]; } \
      || refuse "$source_detail is an SVG whose root element has width='${svg_width}' and height='${svg_height}'; each has to be a plain number of pixels, like 64 or 64px"
    awk -v w="$width" -v h="$height" -v max="$MAX_LOGO_PIXELS" \
      'BEGIN { exit !(w > 0 && h > 0 && w <= max && h <= max) }' \
      || refuse "$source_detail is a ${width}x${height} SVG; the width and the height have to be over 0 and at most ${MAX_LOGO_PIXELS}"
    dimensions="width=${width} height=${height}"
  elif ! $has_width && ! $has_height && $has_viewbox; then
    # The viewBox is "min-x min-y width height", separated by spaces or commas.
    # Its last two numbers become the size, scaled down together when one is
    # over the cap: the viewBox stays, so the drawing is the same. The size is
    # written in plain decimals (never 1e-05), and one that rounds to 0 is no size.
    read -r _ _ vb_width vb_height vb_extra <<<"${viewbox//,/ }" || true
    if [[ "${vb_width:-}" =~ $number ]] && [[ "${vb_height:-}" =~ $number ]] && [ -z "${vb_extra:-}" ]; then
      svg_size=$(awk -v w="$vb_width" -v h="$vb_height" -v max="$MAX_LOGO_PIXELS" '
        function plain(n,  s) { s = sprintf("%.4f", n); sub(/0+$/, "", s); sub(/\.$/, "", s); return s }
        BEGIN {
          longest = (w > h) ? w : h
          if (longest > max) { w = w * max / longest; h = h * max / longest }
          w = plain(w); h = plain(h)
          if (w == 0 || h == 0) exit 1
          printf "%s %s", w, h
        }') || svg_size=""
    else
      svg_size=""
    fi
    [ -n "$svg_size" ] \
      || refuse "$source_detail is an SVG whose root element has no width and height, and its viewBox '${viewbox}' does not give a size; Docker Hub rejects it as an invalid svg height"
    width=${svg_size% *}; height=${svg_size#* }
    printf '%s<svg width="%s" height="%s"%s' "$svg_before" "$width" "$height" "${svg_rest:4}" >"$logo"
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
code=${code: -3}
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

{ [ -n "${HUB_USERNAME:-}" ] && [ -n "${HUB_TOKEN:-}" ]; } \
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
code=${code: -3}
case "$code" in
  2*) log "$kit: uploaded (HTTP $code)" ;;
  400|413|415|422)
    # Hub read the image and said no. Its reason is the rule to report.
    reason=$(jq -r '.details.reason // .message // empty' <"$response" 2>/dev/null || true)
    [ -n "$reason" ] || reason=$(head -c 300 "$response")
    refuse "Docker Hub refused $source_detail (HTTP $code): $reason"
    ;;
  000) die "could not reach $alias_url for the upload" ;;
  *)  die "upload to $alias_url failed with HTTP $code: $(head -c 300 "$response")" ;;
esac

emit source "$source_kind"; emit action uploaded; emit detail "$source_detail"
