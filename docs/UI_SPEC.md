# AIQuota — UI Specification

> **Status:** Confirmed visual direction for implementation  
> **Primary platform:** GNOME Shell  
> **Reference:** [AI Usage Bar](https://github.com/wilfison/ai-usagebar)

## 1. Design direction

AIQuota should use **AI Usage Bar as its primary visual reference**. The reference establishes the desired feel: a compact GNOME top-bar entry, a popup that opens directly from the panel, clear provider-level quota sections, restrained progress bars, and readable reset information.

This is a visual and interaction reference only. AIQuota must implement its own GJS UI and must not copy the reference project's source code, icons, screenshots, or branding.

### What to take from the reference

- Compact native GNOME popup rather than a large application window.
- Clear provider identity and orderly provider sections.
- Horizontal usage bars that make remaining quota easy to understand.
- Restrained green / amber / red status colors.
- Reset countdowns or reset timestamps near the corresponding quota.
- Consistent spacing, typography, and visual hierarchy.
- No unnecessary decoration.

### What AIQuota changes

- The top bar shows **one AI icon plus one overall status**, not a separate label for every provider.
- The popup opens directly when the top-bar item is clicked.
- The popup shows all enabled providers together by default.
- AIQuota uses the Go Core + GJS architecture; the UI is not a port of the reference implementation.

## 2. Top-bar indicator

### Default appearance

- One compact AI-themed icon.
- One small overall status marker or restrained status text.
- No provider name list in the panel.
- No large percentage or multi-line label.
- Must not make the GNOME panel crowded.

### Overall status

| State | Meaning | Visual treatment |
| --- | --- | --- |
| Normal | All available tracked quotas are below the warning threshold | Neutral/green status |
| Warning | At least one tracked quota is approaching its limit | Amber status |
| Critical | At least one tracked quota is at or above the critical threshold | Red status |
| Unknown | No provider data is available yet | Muted/neutral status |

The overall status is derived from the most severe valid provider metric. Do not add together percentages from unrelated providers.

### Interaction

- Primary click: open the quota popup immediately.
- Click again or click outside: close the popup, following normal GNOME popup behavior.
- Optional keyboard shortcut may be added later, but is not required for the first prototype.
- Do not use scroll-to-switch-provider as the primary interaction.

## 3. Popup layout

The popup should feel like a focused status panel, not a mini dashboard.

### Structure

```text
┌──────────────────────────────────────────────┐
│ AI Usage                              ↻  ⚙   │
├──────────────────────────────────────────────┤
│ OPENAI / CODEX                               │
│ Session             42% used                 │
│ ████████████░░░░░░░░░░             Resets 2h │
│ Weekly              68% used                 │
│ ████████████████░░░░░░             Resets 3d │
├──────────────────────────────────────────────┤
│ ANTHROPIC / CLAUDE                           │
│ Session             31% used                 │
│ ████████░░░░░░░░░░░░░             Resets 1h  │
│ Weekly              54% used                 │
│ █████████████░░░░░░░░             Resets 4d  │
├──────────────────────────────────────────────┤
│ OPENROUTER                                   │
│ Credits remaining                 $xx.xx     │
│ Last updated 2 min ago                       │
└──────────────────────────────────────────────┘
```

The illustration is structural, not a pixel-perfect mockup. Final spacing and typography should be tuned in the running GNOME Shell environment.

### Provider section

Each enabled provider section may contain:

1. Provider icon or short provider mark.
2. Provider name.
3. One or more quota metrics.
4. Used percentage and/or remaining amount.
5. Horizontal progress bar when a meaningful limit exists.
6. Reset countdown or local reset timestamp when supplied by the provider.
7. A subtle stale/error state when the latest refresh failed.

Providers with balance-only data should show the balance as text. Do not invent a progress bar when no meaningful limit is known.

### Ordering

- Show all enabled providers by default.
- Use a stable, predictable order.
- Do not hide providers behind tabs or a provider switcher.
- If the provider list becomes long, allow the popup content to scroll without making each section oversized.

## 4. Visual rules

### Density and spacing

- Prefer compact, consistent rows.
- Keep provider sections visually distinct but avoid oversized cards.
- Align provider names, metric labels, values, bars, and reset information.
- Avoid excessive whitespace and oversized headings.
- Use one consistent spacing scale.

### Progress bars and colors

Initial status thresholds:

- Normal: below 70% used.
- Warning: 70% to below 90% used.
- Critical: 90% used or more.

Use muted GNOME-compatible status colors. Color must not be the only way to communicate state; retain text or accessible labels.

### Typography

- Follow GNOME system typography.
- Use compact secondary text for reset times and update timestamps.
- Keep numbers easy to scan and consistently aligned.
- Avoid decorative display fonts.

### Theme

- Follow the active GNOME light/dark theme automatically.
- Prefer GNOME theme colors and native widgets.
- Do not hard-code a light-only palette.
- Check contrast in both themes.

### Icons

- Use provider marks only when licensing and distribution terms allow them.
- Otherwise use consistent text abbreviations or neutral symbolic icons.
- Do not copy icon assets from AI Usage Bar.

## 5. Loading, empty, and error states

| State | Expected behavior |
| --- | --- |
| Initial loading | Show a compact loading state; do not freeze the popup |
| No providers enabled | Explain that no providers are enabled and provide a settings entry |
| Provider not configured | Show provider name and a concise setup hint |
| Refresh failed, cache exists | Keep last successful values and mark them as stale |
| Refresh failed, no cache | Show unavailable/error state without fake values |
| Core unavailable | Show a service-unavailable hint; keep the GNOME Shell UI responsive |
| Provider has balance only | Show the balance without a fabricated percentage or reset |

Always display the age of stale data in a subtle way.

## 6. Settings

Settings should remain small and focused. They are not a second dashboard.

Required first-version settings:

- Enable / disable a provider.
- Configure or remove that provider's credential.
- Set the refresh interval within provider rate-limit constraints.
- Show the last refresh status.

Potential later settings:

- Warning and critical thresholds.
- Notification preferences.
- Provider ordering.
- Optional compact display preferences.

Do not add calendar, groups, team management, historical charts, or unrelated settings.

## 7. Native implementation requirements

- Implement the popup with GJS and GNOME Shell-native UI primitives.
- Implement preferences using supported GNOME extension preferences APIs.
- Do not embed HTML, WebView, or a browser runtime.
- Do not perform network requests or heavy parsing in the GNOME Shell main loop.
- Obtain normalized snapshots from the Go Core over D-Bus.
- Handle Core restarts and D-Bus disconnection without crashing the extension.
- Support keyboard navigation, accessible names, and visible focus states.

## 8. UI acceptance checklist

- [ ] One AI icon and overall status are visible in the top bar.
- [ ] A click opens the popup directly.
- [ ] All enabled providers appear in one popup.
- [ ] Provider sections are compact and consistently aligned.
- [ ] Quota bars use restrained status colors.
- [ ] Reset information is shown only when known.
- [ ] Balance-only providers do not display fabricated percentages.
- [ ] Light and dark GNOME themes both look correct.
- [ ] Loading, stale, unavailable, and error states are understandable.
- [ ] No calendar, groups, charts, or unrelated dashboard elements appear.
