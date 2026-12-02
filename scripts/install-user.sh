#!/usr/bin/env bash
set -euo pipefail

repo_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
bin_dir="$HOME/.local/bin"
lib_dir="$HOME/.local/lib/ai-quota"
unit_dir="$HOME/.config/systemd/user"
settings_file="$HOME/.gemini/antigravity-cli/settings.json"
statusline="$lib_dir/antigravity-statusline.sh"
cache_home="${XDG_CACHE_HOME:-$HOME/.cache}"

command -v go >/dev/null || { echo "Go is required." >&2; exit 1; }
command -v jq >/dev/null || { echo "jq is required for Antigravity statusline setup." >&2; exit 1; }

install -d -m 755 "$bin_dir" "$lib_dir" "$unit_dir" "$(dirname "$settings_file")"
go build -o "$bin_dir/ai-quota" "$repo_dir/cmd/ai-quota"
install -m 755 "$repo_dir/scripts/antigravity-statusline.sh" "$statusline"

if [[ -f "$settings_file" ]]; then
  existing_command=$(jq -r '.statusLine.command // empty' "$settings_file")
  if [[ -n "$existing_command" && "$existing_command" != "$statusline" ]]; then
    echo "An Antigravity statusLine command is already configured; left it unchanged:" >&2
    echo "  $existing_command" >&2
    echo "Add $statusline as a wrapper manually, then rerun this installer." >&2
    exit 1
  fi
  tmp_settings=$(mktemp "$(dirname "$settings_file")/.settings.XXXXXX")
  trap 'rm -f "$tmp_settings"' EXIT
  jq --arg command "$statusline" \
    '.statusLine = ((.statusLine // {}) + {type:"command", command:$command, enabled:true})' \
    "$settings_file" >"$tmp_settings"
  chmod 600 "$tmp_settings"
  mv -f "$tmp_settings" "$settings_file"
  trap - EXIT
else
  jq -n --arg command "$statusline" \
    '{statusLine:{type:"command",command:$command,enabled:true}}' >"$settings_file"
  chmod 600 "$settings_file"
fi

cat >"$unit_dir/ai-quota.service" <<EOF
[Unit]
Description=AIQuota provider usage monitor
After=default.target

[Service]
ExecStart=$bin_dir/ai-quota
Environment=XDG_CACHE_HOME=$cache_home
Restart=on-failure
RestartSec=5

[Install]
WantedBy=default.target
EOF
chmod 644 "$unit_dir/ai-quota.service"
systemctl --user daemon-reload
systemctl --user enable --now ai-quota.service

gnome-extensions pack --force --extra-source=ai-quota-symbolic.svg \
    --out-dir /tmp "$repo_dir/gnome/ai-quota@aiquota"
gnome-extensions install --force /tmp/ai-quota@aiquota.shell-extension.zip
if ! gnome-extensions enable ai-quota@aiquota; then
  echo "GNOME will discover the extension after you log out and back in; then run:" >&2
  echo "  gnome-extensions enable ai-quota@aiquota" >&2
fi

echo "AIQuota installed. Restart Antigravity CLI so its statusline begins publishing quota data."
