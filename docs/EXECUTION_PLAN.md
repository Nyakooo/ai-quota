# AIQuota — Execution Plan

> **Document status:** Initial implementation specification  
> **Project status:** Live ChatGPT/Codex and Antigravity usage is available through the local Core and session D-Bus. Antigravity requires its supported CLI statusline hook to be active.
> **Primary target:** Ubuntu with GNOME Shell  
> **License target:** MIT

This document is the implementation source of truth for AIQuota. If a future implementation choice conflicts with this document, update the specification before changing the architecture.

## 1. Product definition

AIQuota is a lightweight native GNOME top-bar utility that lets a user see the remaining usage, quota windows, credits, and reset times of multiple AI services from one compact popup.

The user should be able to glance at the top bar, click the AI indicator, and immediately see the current status of all enabled providers. The application is a monitor, not an AI client, proxy, billing platform, or general dashboard.

### 1.1 Product principles

1. **Native first:** integrate with GNOME Shell instead of embedding a web page.
2. **Fast and lightweight:** Go handles data work; GJS only handles GNOME UI and IPC.
3. **One glance, one click:** top bar shows one AI icon; clicking opens the popup directly.
4. **Provider-neutral:** normalize different provider quota formats without pretending unlike units are directly comparable.
5. **Privacy by default:** credentials stay on the local machine and are sent only to the corresponding provider.
6. **Honest data:** distinguish subscription quota, API billing balance, and API consumption. Never invent a percentage or reset time when a provider does not expose it.
7. **Small scope:** no web dashboard, calendar, team/group management, charts, or unrelated productivity features.

## 2. Confirmed technology and architecture

| Layer | Decision | Responsibility |
| --- | --- | --- |
| GNOME UI | GJS | Panel indicator, popup, preferences, notifications |
| Core service | Go | Provider adapters, authentication, polling, normalization, cache |
| IPC | D-Bus session bus | Local communication between extension and Go service |
| Process lifecycle | systemd user service | Start and supervise the Go service in the logged-in user session |
| Secret storage | Secret Service / GNOME Keyring | Store user-entered API keys and tokens |
| User settings | GSettings or a small XDG config file | Enabled providers, refresh preferences, display preferences |
| Cached snapshots | XDG cache directory | Last successful quota snapshots; no database required |

### 2.1 Explicitly rejected

- Electron, Chromium, WebView, and a web-based dashboard.
- Flutter for the GNOME Shell extension.
- Node.js as a runtime dependency.
- Docker, Redis, message queues, or a separate database.
- Running the Go service as root.
- Browser automation or scraping as the default provider integration strategy.

### 2.2 Runtime architecture

```text
                    GNOME Shell
                         |
                  GJS Extension
             (panel indicator + popup)
                         |
                  D-Bus session bus
                         |
                AIQuota Go Core
          +--------------+--------------+
          |              |              |
     Provider       Scheduler       Snapshot
     Adapters       / Backoff       Cache
          |
    Provider APIs / explicitly supported local CLI auth
```

The Go Core runs as the logged-in user. The GNOME extension must remain responsive if the Core is starting, restarting, offline, or unable to reach a provider.

### 2.3 Suggested repository layout

```text
ai-quota/
├── cmd/
│   └── ai-quota/
│       └── main.go
├── internal/
│   ├── auth/
│   ├── cache/
│   ├── config/
│   ├── dbus/
│   ├── provider/
│   │   ├── anthropic/
│   │   ├── openai/
│   │   ├── openrouter/
│   │   ├── deepseek/
│   │   └── ...
│   ├── scheduler/
│   └── usage/
├── gnome/
│   └── ai-quota@aiquota/
│       ├── extension.js
│       ├── prefs.js
│       ├── metadata.json
│       ├── stylesheet.css
│       └── schemas/
├── packaging/
│   └── debian/
├── docs/
│   ├── DBUS.md
│   ├── EXECUTION_PLAN.md
│   ├── snapshot.schema.json
│   └── UI_SPEC.md
├── .github/
│   └── workflows/
├── go.mod
├── LICENSE
└── README.md
```

Keep provider implementations isolated. A provider adapter must not import GNOME/GJS concepts or depend on UI code.

## 3. Component responsibilities

### 3.1 Go Core

The Go Core is responsible for:

- Provider discovery and provider-specific authentication.
- Fetching usage, quota, credit, and reset information.
- Normalizing provider responses into a shared data model.
- Scheduling refreshes and respecting provider rate limits.
- Caching the last successful snapshot.
- Reporting errors and stale-data state.
- Emitting snapshot updates over D-Bus.

The Core must be a small, single-purpose process. Avoid unnecessary frameworks and background infrastructure.

### 3.2 GJS GNOME extension

The extension is responsible for:

- Creating one GNOME top-bar indicator.
- Showing the AIQuota icon without a cross-provider usage status.
- Opening the native popup immediately on click.
- Rendering provider rows and quota windows.
- Showing loading, stale, unavailable, and error states.
- Providing minimal preferences.
- Subscribing to D-Bus updates and requesting refreshes.

Do not implement provider HTTP clients or provider-specific authentication in GJS.

### 3.3 D-Bus contract

Use the session bus, not the system bus. The interface should be versioned. Full signatures and payload rules are in [DBUS.md](DBUS.md):

- Bus name: `io.github.nyakooo.AIQuota`
- Object path: `/io/github/nyakooo/AIQuota`
- Interface: `io.github.nyakooo.AIQuota1`

Initial method contract:

| Method / signal | Purpose |
| --- | --- |
| `GetSnapshot() -> s` | Return all enabled providers' independent normalized snapshots as a JSON array |
| `GetProviders() -> s` | Return provider metadata and enablement state as JSON |
| `Refresh(provider_id: s) -> b` | Request a provider refresh; empty ID means refresh all enabled providers |
| `SetProviderEnabled(provider_id: s, enabled: b) -> b` | Enable or disable a provider |
| `SnapshotChanged(json: s)` | Signal that a snapshot changed |

JSON strings are used at the IPC boundary to keep the initial contract simple and extensible. Validate payloads and version the JSON schema. Do not send credentials over D-Bus unless a later design explicitly requires it; credentials should be resolved by the Core through Secret Service.

If the D-Bus service is unavailable, the extension must show cached data if available and must not block the GNOME Shell main loop.

## 4. Provider integration strategy

Provider support must be evidence-based. Different products from the same company may expose different quota systems. An AI subscription quota is not the same thing as API billing balance.

### 4.1 Integration levels

- **Level A — existing local login:** read a supported CLI's local authentication state in read-only mode, with clear user consent and strict file-permission checks.
- **Level B — official API/key:** use a provider's documented API and a user-supplied key stored in Secret Service.
- **Level C — custom JSON source:** allow an explicitly configured JSON endpoint with documented field mapping.
- **Unsupported:** if no reliable interface exists, show the provider as unsupported rather than scraping private web pages or fabricating data.

Prefer documented APIs and stable local auth formats. Undocumented endpoints may be evaluated separately, but must be isolated behind an experimental adapter and clearly marked as potentially breakable.

### 4.2 Initial provider candidates

The first release should prioritize providers with a reliable way to retrieve useful quota or balance data.

| Priority | Provider / product | Candidate data | Integration approach |
| --- | --- | --- | --- |
| P0 | OpenAI Codex | Session and weekly usage windows, reset times, credits if available | Supported local Codex login or a verified supported endpoint |
| P0 | Anthropic Claude / Claude Code | Session and weekly usage, reset times, credits if available | Supported local Claude Code login or a verified supported endpoint |
| P0 | OpenRouter | Credit balance and usage | Official API key |
| P0 | DeepSeek | Balance / usage where exposed | Official API key |
| P1 | Z.AI / GLM | Plan usage and reset data where exposed | Official API key |
| P1 | Moonshot / Kimi | Plan quota and reset data where exposed | Official API key |
| P1 | Ollama Cloud | Usage windows or credits where exposed | Official API key |
| P1 | Custom JSON | User-defined quota data | Configurable JSON endpoint |
| Research | Google Gemini, GitHub Copilot, Cursor, Qwen and other mainstream services | Product-specific quota data | Add only after confirming a stable, permitted data source |

This is a prioritization list, not a claim that every provider exposes every metric or that the adapters already exist. Before implementing an adapter, record the endpoint/source, authentication method, returned fields, rate limits, and known limitations in a provider note.

### 4.3 Provider adapter interface

Each adapter should implement a small common contract:

```go
type Provider interface {
    ID() string
    Name() string
    Capabilities() []Capability
    Fetch(ctx context.Context) (Snapshot, error)
}
```

The adapter owns provider-specific HTTP requests, response parsing, authentication lookup, and error translation. It must return normalized data and must not write directly to the UI.

### 4.4 Unified usage data model

A provider can expose multiple independent quota windows. Store them as separate metrics rather than combining them into one artificial total.

```json
{
  "schema_version": 1,
  "provider_id": "openai-codex",
  "provider_name": "OpenAI Codex",
  "account_label": null,
  "status": "ok",
  "fetched_at": "2026-01-01T12:00:00Z",
  "metrics": [
    {
      "id": "session",
      "label": "Session",
      "used": 42,
      "limit": 100,
      "remaining": 58,
      "unit": "percent",
      "used_percent": 42,
      "resets_at": "2026-01-01T15:00:00Z",
      "period": "rolling"
    }
  ],
  "source": "provider-api",
  "stale": false,
  "error": null
}
```

Rules:

- `used_percent` is optional. Only calculate it when used and limit are meaningful and comparable.
- `remaining` may be a balance, a count, a percentage, or another unit; always include `unit`.
- `resets_at` is optional. Never invent a reset time.
- A provider may return multiple metrics, such as session, weekly, monthly, credits, or model-specific limits.
- Keep provider timestamps in UTC; format them in the user's local timezone in the UI.
- Include `fetched_at`, `stale`, and error metadata so the UI can distinguish fresh data from cached data.

### 4.5 Per-provider status

For each provider, derive status from the most severe valid metric returned by that provider:

1. Critical — any tracked quota is at or above the critical threshold.
2. Warning — no critical metric exists, but at least one metric is in warning range.
3. Normal — all available tracked metrics are below warning range.
4. Unknown — no enabled provider has usable data yet.

Initial default thresholds:

- Normal: below 70% used.
- Warning: 70% to below 90% used.
- Critical: 90% used or more.

Thresholds should be configurable later. Balance-only providers without a known limit must not be assigned a made-up percentage; show the balance in that provider's section and exclude it from percentage-based status. Do not calculate a combined usage total or status across providers.

## 5. Refresh, cache, and failure handling

- Default refresh interval: 5 minutes.
- Respect provider rate limits and `Retry-After` headers.
- Apply per-provider backoff after failures; do not repeatedly hammer an unavailable endpoint.
- Refresh enabled providers only.
- Opening the popup may request a refresh if the cached snapshot is older than the configured freshness interval.
- Provide a manual refresh action in the popup.
- Keep the last successful snapshot visible when a refresh fails and mark it as stale.
- Show the last successful update time.
- Do not clear valid cached data because of a transient network error.
- Use a small JSON cache under `$XDG_CACHE_HOME/ai-quota/`; no database is required for the initial version.

## 6. Security and privacy

1. Store user-entered API keys and tokens in Secret Service / GNOME Keyring.
2. Never write credentials into plain-text settings, logs, crash reports, or cached snapshots.
3. When reading supported CLI authentication files, use read-only access, validate ownership and permissions, and do not copy secrets into debug output.
4. Send each credential only to its corresponding provider over HTTPS.
5. Do not collect telemetry, analytics, or usage data centrally.
6. Do not require root privileges at runtime.
7. Keep the systemd unit as a user service.
8. Provide a clear way to remove stored credentials when a provider is disconnected.
9. Avoid logging full provider responses if they may contain account identifiers or secrets; redact sensitive fields.

## 7. UI and interaction

The authoritative visual and interaction requirements are in [UI_SPEC.md](UI_SPEC.md).

Summary:

- One AI icon in the GNOME top bar, without a cross-provider total or aggregate status.
- Clicking the indicator opens the quota popup directly.
- The popup lists all enabled providers by default.
- Provider sections show quota bars, remaining usage, and reset times where available.
- Use compact native GNOME styling and follow light/dark theme settings.
- No separate dashboard, calendar, groups, or charts.

## 8. Packaging and release

### 8.1 Primary package

The primary deliverable is a Debian package:

- `ai-quota_<version>_amd64.deb`
- `ai-quota_<version>_arm64.deb`

The package should install:

- The Go Core executable.
- The GNOME Shell extension in the system extension directory.
- The systemd user-service unit.
- Desktop metadata and required schemas/resources.
- Uninstallation scripts that remove application files without silently deleting user credentials or configuration.

The Go Core must run as the logged-in user, never as root. The package may install the user-service unit, but must not assume that a root post-install script can safely enable an extension for every desktop user.

After installation, provide a clear enable command, for example:

```bash
gnome-extensions enable ai-quota@aiquota
```

The exact extension UUID must be consistent across `metadata.json`, packaging, documentation, and release artifacts.

### 8.2 Secondary artifacts

- `ai-quota-gnome-extension.zip` — standalone GNOME extension for manual installation.
- `ai-quota-linux-amd64.tar.gz` — standalone Go Core for development or manual use.
- `SHA256SUMS` — checksums for release artifacts.

No Go, Node.js, Flutter, or Docker runtime should be required after installing the DEB. GJS and GNOME platform libraries are provided by the desktop environment.

### 8.3 CI and release checks

GitHub Actions should:

- Run Go formatting, vetting, and unit tests.
- Validate GJS syntax and extension metadata.
- Run provider adapter tests using mocked HTTP responses.
- Build the Go Core for `amd64` and `arm64`.
- Build Debian packages and the standalone extension ZIP.
- Generate SHA256 checksums.
- Publish artifacts only from version tags.

Do not publish duplicate or redundant build artifacts. Release assets should be clearly named and include only user-installable packages and useful checksums.

## 9. Testing strategy

### Go Core

- Unit tests for every provider parser and normalization rule.
- Mock HTTP tests for success, authentication failure, rate limiting, malformed payloads, and provider outages.
- Scheduler tests for refresh intervals and backoff.
- Cache tests for stale-data behavior.
- D-Bus contract tests.

### GNOME extension

- Validate extension metadata and supported Shell versions.
- Test startup when the Core is unavailable.
- Test popup open/close, loading, empty, stale, and error states.
- Test light and dark themes.
- Test keyboard navigation and accessibility labels.
- Test that D-Bus callbacks do not block the GNOME Shell main loop.

### Packaging

- Install and uninstall on clean Ubuntu GNOME environments.
- Verify the user service runs without root.
- Verify the extension can be enabled and disabled.
- Verify upgrade preserves user configuration and credentials.
- Verify both `amd64` and `arm64` package metadata.

## 10. Implementation milestones

### Phase 0 — Foundation

- Create the Go module and repository structure.
- Add license, contribution basics, and CI skeleton.
- Define the normalized snapshot schema and D-Bus contract.
- Add a mock provider returning deterministic data.

**Exit criteria:** Core builds; schema and D-Bus contract are documented and tested.

### Phase 1 — GNOME shell prototype

- Create the GJS extension and top-bar indicator.
- Implement the compact popup using mock data.
- Implement light/dark theme behavior and status states.
- Connect the extension to the Core over D-Bus.

**Exit criteria:** The user can click the top-bar icon and see mock provider quota data without a web view.

### Phase 2 — Core runtime

- Implement systemd user service.
- Implement refresh scheduler, cache, backoff, and manual refresh.
- Implement Secret Service integration.
- Add service health and stale-data reporting.

**Exit criteria:** The extension remains responsive across Core restarts and network failures.

### Phase 3 — First provider adapters

- Implement Codex and Claude integrations after verifying supported local auth/data sources.
- Implement API-key adapters with documented endpoints, starting with OpenRouter and other validated candidates.
- Add provider setup and disconnect flows.
- Document source limitations per provider.

**Exit criteria:** At least two provider integrations return real, verified quota data; failures are represented honestly.

### Phase 4 — Provider expansion and polish

- Add remaining validated provider candidates.
- Add custom JSON provider support.
- Refine popup density, loading feedback, accessibility, and localization.
- Add notifications only if they remain unobtrusive and useful.

**Exit criteria:** Provider behavior is consistent and the UI remains compact as providers are added.

### Phase 5 — Debian packaging and release

- Build `amd64` and `arm64` DEBs.
- Add extension ZIP and checksums.
- Test install, upgrade, enable, disable, and uninstall.
- Publish the first tagged release.

**Exit criteria:** A clean Ubuntu GNOME installation can install the DEB, enable the extension, and use the monitor without installing development runtimes.

## 11. Definition of done for v1

- [ ] One AI icon appears in the GNOME top bar without a cross-provider total or aggregate status.
- [ ] Clicking the indicator opens the popup directly.
- [ ] All enabled providers are visible in one compact popup.
- [ ] Multiple quota windows per provider are supported.
- [ ] Reset times are shown only when supplied by a trusted source.
- [ ] Stale data and provider errors are clearly distinguishable.
- [ ] Go Core runs as a user service and communicates over session D-Bus.
- [ ] Credentials are stored in Secret Service / GNOME Keyring.
- [ ] No telemetry or remote data collection is present.
- [ ] The DEB installs the Core, extension, and user-service unit.
- [ ] `amd64` and `arm64` release artifacts are built and checksummed.
- [ ] Documentation explains provider limitations and installation steps.

## 12. Non-goals for v1

- Windows, macOS, KDE Plasma, or other desktop environments.
- A web dashboard or browser extension.
- Team accounts, shared quotas, or organization administration.
- AI request routing, model selection, proxying, or chat functionality.
- Historical analytics and chart dashboards.
- Scraping provider web interfaces as a required integration path.
