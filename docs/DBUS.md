# D-Bus contract

AIQuota uses the session bus. JSON strings keep the initial interface extensible; each JSON object represents one provider and is validated against [`snapshot.schema.json`](snapshot.schema.json).

| Element | Signature | Behavior |
| --- | --- | --- |
| Bus name | `io.github.nyakooo.AIQuota` | Session bus name owned by the Go Core |
| Object path | `/io/github/nyakooo/AIQuota` | Core object |
| Interface | `io.github.nyakooo.AIQuota1` | Version 1 contract |
| `GetSnapshot()` | `() -> s` | JSON array of independent enabled-provider snapshots |
| `GetProviders()` | `() -> s` | JSON array of provider metadata and enabled state |
| `Refresh(provider_id: s)` | `(s) -> b` | Queue a provider refresh. An empty ID requests all enabled providers. Returns false for unknown IDs or an identical request already pending |
| `SetProviderEnabled(provider_id: s, enabled: b)` | `(sb) -> b` | Set provider enablement |
| `SnapshotChanged(json: s)` | signal | Emitted when one or more provider snapshots change; payload uses the same array format as `GetSnapshot()` |

Status is calculated per provider from that provider's own metrics. There is no cross-provider usage total or aggregate status. Credentials do not cross the D-Bus boundary.
