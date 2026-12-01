#!/usr/bin/env bash
set -euo pipefail

state_dir="${XDG_CACHE_HOME:-$HOME/.cache}/ai-quota"
install -d -m 700 "$state_dir"
input=$(cat)
quota=$(jq -c '
  def valid_fraction: type == "number" and . >= 0 and . <= 1;
  def valid_amount: type == "number" and . >= 0;
  (.quota | objects // {}) | with_entries(
    select(.value | objects | .disabled != true) |
    .value |= {
      remaining_fraction: (.remaining_fraction | if valid_fraction then . else null end),
      remaining_amount: (.remaining_amount | if valid_amount then . else null end),
      reset_time: (.reset_time | strings // null),
      reset_in_seconds: ((.reset_in_seconds | numbers | select(. >= 0 and . == floor)) // null)
    } |
    select(.value.remaining_fraction != null or .value.remaining_amount != null)
)' <<<"$input")
# A CLI startup can emit status before the quota payload is available.
if [[ "$quota" == '{}' || -z "$quota" ]]; then
  exit 0
fi
fetched_at=$(date -u +%Y-%m-%dT%H:%M:%SZ)
snapshot=$(jq -cn --arg fetched_at "$fetched_at" --argjson quota "$quota" \
  '{schema_version:1,provider_id:"google-antigravity",provider_name:"Google Antigravity",source:"antigravity-cli-statusline",fetched_at:$fetched_at,quota:$quota}')

temporary_file=$(mktemp "$state_dir/.antigravity.XXXXXX")
trap 'rm -f "$temporary_file"' EXIT
printf '%s\n' "$snapshot" >"$temporary_file"
chmod 600 "$temporary_file"
mv -f "$temporary_file" "$state_dir/antigravity.json"
trap - EXIT

jq -r '(.quota // {}) | to_entries | map(
  .key + " " + (if .value.remaining_fraction != null then
    ((.value.remaining_fraction * 100 | round | tostring) + "% left")
  elif .value.remaining_amount != null then
    (.value.remaining_amount | tostring) + " left"
  else "quota"
  end)
) | join(" · ")' <<<"$snapshot"
