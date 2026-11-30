# AIQuota

A lightweight GNOME top-bar monitor for AI provider usage, quotas, credits, and reset times.

AIQuota targets Linux desktops using GNOME Shell. It combines a native GJS shell extension with a small Go background service.

> **Project status:** Planning and architecture stage. Implementation has not started. Provider integrations and release artifacts described here are targets, not claims of currently working functionality.

## Product goals

- Show one AI icon and an overall usage status in the GNOME top bar.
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

## Planned release artifacts

- `ai-quota_<version>_amd64.deb`
- `ai-quota_<version>_arm64.deb`
- `ai-quota-gnome-extension.zip` (standalone GNOME extension package)
- `ai-quota-linux-amd64.tar.gz` (standalone Go service)
- `SHA256SUMS`

The DEB is the primary distribution channel. It installs the Core, extension, and user-service unit. The extension is enabled in the user's GNOME session after installation.

## License

MIT. Provider names and trademarks belong to their respective owners. AIQuota is an independent project and is not affiliated with the listed AI providers.
