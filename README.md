# AIQuota

A lightweight GNOME top-bar monitor for AI provider usage, quotas, credits, and reset times.

AIQuota targets Linux desktops using GNOME Shell. It combines a native GJS shell extension with a small Go background service.

> **Project status:** Usable GNOME monitor for ChatGPT/Codex and Google Antigravity. Codex quota is read through its local app-server; Antigravity quota is supplied by the official CLI statusline JSON hook.

## Product goals

- Show one AI icon in the GNOME top bar.
- Open a compact native popup directly when the top-bar item is clicked.
- Display enabled AI providers, their available quota windows, remaining usage, and reset times.
- Keep the interface compact, orderly, and consistent with GNOME light/dark themes.
- Implement provider adapters, polling, and usage normalization in Go; implement GNOME Shell UI in GJS.
- Ship Ubuntu/Debian packages as the primary installation format.

## Design reference

The popup's visual direction is inspired by [AI Usage Bar](https://github.com/wilfison/ai-usagebar): compact provider sections, clear horizontal usage bars, restrained status colors, and visible reset information.

AIQuota will implement its own UI and code. The reference is for visual direction only; no source code, assets, or branding are copied.

## Technology

| Layer | Technology | Responsibility |
| --- | --- | --- |
| GNOME integration | GJS | Top-bar indicator, popup, preferences, GNOME notifications |
| Usage service | Go | Provider adapters, authentication integration, polling, normalization, cache |
| Local IPC | D-Bus session bus | Communication between GJS and Go |
| User service | systemd --user | Run the Go service in the logged-in user session |
| Credentials | Secret Service / GNOME Keyring | Store user-supplied API credentials |
| Packaging | Debian package | Install the Go service, GNOME extension, and user-service unit |

No Electron, WebView, Node.js runtime, Flutter runtime, Docker, or separate web dashboard is planned.

## Documentation

- [Execution plan](docs/EXECUTION_PLAN.md) — architecture, provider strategy, data model, security, packaging, milestones, and acceptance criteria.
- [UI specification](docs/UI_SPEC.md) — top-bar behavior, popup layout, visual rules, and interaction requirements.
- [D-Bus contract](docs/DBUS.md) and [snapshot schema](docs/snapshot.schema.json) — the initial Core/UI boundary.

Each provider is reported independently. AIQuota does not calculate a combined usage total or status across providers.

## Debian package

Build a package on an amd64 or arm64 Debian/Ubuntu system with Go and dpkg installed.

```bash
./scripts/build-deb.sh
sudo apt install "./dist/ai-quota_0.1.1_$(dpkg --print-architecture).deb"
```

The package requires GNOME Shell 50. Search for **AIQuota** in the app launcher and open it to start the user service and enable the top-bar icon. If GNOME has not discovered the newly installed extension, log out and back in before opening AIQuota. The top-bar menu has **刷新** and **退出** buttons. Quit stops the user service and hides the icon. Open AIQuota again to resume monitoring.

Codex/GPT uses the signed-in local Codex app-server. Antigravity uses the local CLI statusline cache. For a fresh setup, add the following entry to the Antigravity CLI settings file at `~/.gemini/antigravity-cli/settings.json` and restart the CLI. Merge it into the existing JSON and preserve any custom statusline you already use.

```json
{
  "statusLine": {
    "type": "command",
    "command": "/usr/libexec/ai-quota/antigravity-statusline",
    "enabled": true
  }
}
```

Use `/usage` in the Antigravity CLI to request fresh quota data from Google. The panel's refresh button re-reads the statusline cache and requests fresh Codex/GPT quota. After 10 minutes without a new Antigravity snapshot, the panel keeps the last cached values and marks them stale, including after a service restart.

### Migrate from the old user installer

The old installer placed a user unit, extension, and launcher in paths that take precedence over the Debian package. From your desktop session, stop and move them aside once. The old Antigravity statusline can continue writing the same cache until you switch its command to the package path above.

```bash
gnome-extensions disable ai-quota@aiquota
systemctl --user disable --now ai-quota.service
backup=$(mktemp -d "$HOME/ai-quota-legacy.XXXXXX")
mv "$HOME/.local/bin/ai-quota" "$HOME/.config/systemd/user/ai-quota.service" \
   "$HOME/.local/share/gnome-shell/extensions/ai-quota@aiquota" "$backup/"
systemctl --user daemon-reload
```

After installing the package, log out and back in so GNOME loads the system copy, then open AIQuota from the app launcher.

### Remove

Click **退出** in AIQuota to stop the current desktop session's service. If the Antigravity CLI statusline points at the packaged helper, remove or replace that setting before uninstalling.

```bash
sudo apt remove ai-quota
```

You can also use `sudo dpkg -i ./path/to/ai-quota.deb` to install when dependencies are already present, and `sudo dpkg -r ai-quota` to uninstall.

## License

MIT. Provider names and trademarks belong to their respective owners. AIQuota is an independent project and is not affiliated with the listed AI providers.
