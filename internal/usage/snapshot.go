package usage

import "time"

type Snapshot struct {
	SchemaVersion int       `json:"schema_version"`
	ProviderID    string    `json:"provider_id"`
	ProviderName  string    `json:"provider_name"`
	AccountLabel  *string   `json:"account_label"`
	Status        Status    `json:"status"`
	FetchedAt     time.Time `json:"fetched_at"`
	Metrics       []Metric  `json:"metrics"`
	Source        string    `json:"source"`
	Stale         bool      `json:"stale"`
	Error         *string   `json:"error"`
}

type Status string

const (
	StatusOK       Status = "ok"
	StatusWarning  Status = "warning"
	StatusCritical Status = "critical"
	StatusUnknown  Status = "unknown"
	StatusError    Status = "error"
)

func StatusForMetrics(metrics []Metric) Status {
	status := StatusUnknown
	for _, metric := range metrics {
		if metric.UsedPercent == nil {
			continue
		}
		if *metric.UsedPercent >= 90 {
			return StatusCritical
		}
		if *metric.UsedPercent >= 70 {
			status = StatusWarning
		} else if status == StatusUnknown {
			status = StatusOK
		}
	}
	return status
}

type Metric struct {
	ID          string     `json:"id"`
	Label       string     `json:"label"`
	Used        *float64   `json:"used"`
	Limit       *float64   `json:"limit"`
	Remaining   *float64   `json:"remaining"`
	Unit        string     `json:"unit"`
	UsedPercent *float64   `json:"used_percent"`
	ResetsAt    *time.Time `json:"resets_at"`
	Period      string     `json:"period,omitempty"`
}
