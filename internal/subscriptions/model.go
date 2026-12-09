// Package subscriptions implements subscription import and the server registry
// (document 11 section 8, document 13 sections 1-5, document 12 section 3.4).
//
// Parsing, validation, normalization and reporting are pure functions; physical
// persistence is done only through internal/storage. Secrets (UUIDs, passwords,
// subscription URLs) stay inside the protected files and never reach the API,
// logs or reports.
package subscriptions

import (
	"time"
)

// SchemaVersion is the supported schema version of subscriptions.json and
// servers.json.
const SchemaVersion = 1

// Canonical persistent file names inside the persistent root.
const (
	SubscriptionsFile = "subscriptions.json"
	ServersFile       = "servers.json"
	SettingsFile      = "settings.json"
)

// Documented limits (document 13 section 6).
const (
	MaxSubscriptions = 16
	MaxServers       = 512
	maxFeedBytes     = 1 << 20 // 1 MiB, separate import limit (document 12 section 1)
	maxNameLength    = 128
	maxReasonLength  = 256
)

// Subscription states (document 13 section 5.1).
const (
	StateNeverUpdated = "never_updated"
	StateUpdating     = "updating"
	StateOK           = "ok"
	StateFailed       = "failed"
	StateStale        = "stale"
	StateRestricted   = "restricted"
)

// Source is a subscription input: exactly one of URL or File is used.
type Source struct {
	URL  string
	File string
}

// Subscription is the public view of a saved subscription. URL and File are
// secrets and are never returned by the API.
type Subscription struct {
	ID         string
	Name       string
	Restricted bool
	State      string
	Order      int
	Servers    int
	UpdatedAt  time.Time
	LastError  string
}

// Report is the result of one import. Rejected entries carry actionable,
// non-secret reasons. MaskedURL never contains the full source.
type Report struct {
	SubscriptionID string
	Accepted       int
	Rejected       int
	Reasons        []string
	Entries        []RejectedEntry
}

// RejectedEntry describes one rejected feed entry.
type RejectedEntry struct {
	Index  int
	Reason string
}

// Server is one normalized connection node. Credential fields are populated
// only from the protected servers.json.
type Server struct {
	ID             string
	SubscriptionID string
	Protocol       string
	Host           string
	Port           int
	Transport      string
	Security       string
	SNI            string
	Fingerprint    string
	PublicKey      string
	ShortID        string
	Flow           string
	Path           string
	HostHeader     string
	ServiceName    string
	Alpn           string
	Name           string
	Order          int
	Enabled        bool
	Restricted     bool
	FirstSeen      time.Time
	LastSeen       time.Time
	// Secrets. Never serialized into an API response.
	UUID       string
	Password   string
	Encryption string
}

// ServerView is the API representation of a server. It has no secrets and no
// availability fields: availability belongs to the Xray Observatory.
type ServerView struct {
	ID             string `json:"id"`
	SubscriptionID string `json:"subscription_id"`
	Protocol       string `json:"protocol"`
	Host           string `json:"host"`
	Port           int    `json:"port"`
	Transport      string `json:"transport"`
	Security       string `json:"security"`
	SNI            string `json:"sni,omitempty"`
	Fingerprint    string `json:"fingerprint,omitempty"`
	Flow           string `json:"flow,omitempty"`
	Path           string `json:"path,omitempty"`
	HostHeader     string `json:"host_header,omitempty"`
	ServiceName    string `json:"service_name,omitempty"`
	Alpn           string `json:"alpn,omitempty"`
	Name           string `json:"name"`
	Order          int    `json:"order"`
	Enabled        bool   `json:"enabled"`
	Restricted     bool   `json:"restricted"`
	HasCredentials bool   `json:"has_credentials"`
	FirstSeen      int64  `json:"first_seen"`
	LastSeen       int64  `json:"last_seen"`
}

// View strips every secret from a server.
func (s Server) View() ServerView {
	return ServerView{
		ID:             s.ID,
		SubscriptionID: s.SubscriptionID,
		Protocol:       s.Protocol,
		Host:           s.Host,
		Port:           s.Port,
		Transport:      s.Transport,
		Security:       s.Security,
		SNI:            s.SNI,
		Fingerprint:    s.Fingerprint,
		Flow:           s.Flow,
		Path:           s.Path,
		HostHeader:     s.HostHeader,
		ServiceName:    s.ServiceName,
		Alpn:           s.Alpn,
		Name:           s.Name,
		Order:          s.Order,
		Enabled:        s.Enabled,
		Restricted:     s.Restricted,
		HasCredentials: s.UUID != "" || s.Password != "",
		FirstSeen:      unixMilli(s.FirstSeen),
		LastSeen:       unixMilli(s.LastSeen),
	}
}

// rejectedError is a non-secret parse failure with an actionable reason.
type rejectedError struct{ reason string }

func (e rejectedError) Error() string { return e.reason }

func reject(reason string) error {
	if len(reason) > maxReasonLength {
		reason = reason[:maxReasonLength]
	}
	return rejectedError{reason: reason}
}

func unixMilli(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixNano() / int64(time.Millisecond)
}

func timeFromMilli(ms int64) time.Time {
	if ms == 0 {
		return time.Time{}
	}
	return time.Unix(0, ms*int64(time.Millisecond)).UTC()
}
