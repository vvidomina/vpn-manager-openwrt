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

// Source is a subscription input: exactly one of URL, File or JSON is used.
// JSON is a manual Xray JSON document and is never persisted.
type Source struct {
	URL  string
	File string
	JSON string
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
	SubscriptionID  string
	Accepted        int
	Rejected        int
	Format          string
	Candidates      int
	Expanded        int
	Reasons         []string
	Entries         []RejectedEntry
	Warnings        []string
	IgnoredSections []string
}

// ImportMeta describes a parsed input without exposing source content.
type ImportMeta struct {
	Format          string
	Candidates      int
	Expanded        int
	Warnings        []string
	IgnoredSections []string
}

// PreviewServer is the non-secret server summary shown before confirmation.
type PreviewServer struct {
	Name      string
	Protocol  string
	Host      string
	Port      int
	Transport string
	Security  string
}

// Preview is a non-mutating import preview. The opaque ID is bound to the
// authorized session that created it and expires after a short lifetime.
type Preview struct {
	ID              string
	ExpiresAt       time.Time
	Format          string
	Candidates      int
	Accepted        int
	Rejected        int
	Expanded        int
	ProtocolCounts  map[string]int
	Servers         []PreviewServer
	Rejections      []RejectedEntry
	Warnings        []string
	IgnoredSections []string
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
	SpiderX        string
	Flow           string
	Path           string
	HostHeader     string
	ServiceName    string
	GRPCAuthority  string
	GRPCMultiMode  bool
	XHTTPMode      string
	XHTTPExtra     string
	Alpn           string
	KCPMTU         int
	KCPTTI         int
	KCPUplink      int
	KCPDownlink    int
	KCPCwnd        int
	KCPWindow      int
	Name           string
	Order          int
	Enabled        bool
	Restricted     bool
	FirstSeen      time.Time
	LastSeen       time.Time
	// Secrets. Never serialized into an API response.
	UUID                 string
	Password             string
	Encryption           string
	HysteriaAuth         string
	ECHConfigList        string
	PinnedPeerCertSHA256 string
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
	GRPCAuthority  string `json:"grpc_authority,omitempty"`
	GRPCMultiMode  bool   `json:"grpc_multi_mode,omitempty"`
	XHTTPMode      string `json:"xhttp_mode,omitempty"`
	XHTTPExtra     string `json:"xhttp_extra,omitempty"`
	SpiderX        string `json:"spider_x,omitempty"`
	Alpn           string `json:"alpn,omitempty"`
	KCPMTU         int    `json:"kcp_mtu,omitempty"`
	KCPTTI         int    `json:"kcp_tti,omitempty"`
	KCPUplink      int    `json:"kcp_uplink_capacity,omitempty"`
	KCPDownlink    int    `json:"kcp_downlink_capacity,omitempty"`
	KCPCwnd        int    `json:"kcp_cwnd_multiplier,omitempty"`
	KCPWindow      int    `json:"kcp_max_sending_window,omitempty"`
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
		GRPCAuthority:  s.GRPCAuthority,
		GRPCMultiMode:  s.GRPCMultiMode,
		XHTTPMode:      s.XHTTPMode,
		XHTTPExtra:     s.XHTTPExtra,
		SpiderX:        s.SpiderX,
		Alpn:           s.Alpn,
		KCPMTU:         s.KCPMTU,
		KCPTTI:         s.KCPTTI,
		KCPUplink:      s.KCPUplink,
		KCPDownlink:    s.KCPDownlink,
		KCPCwnd:        s.KCPCwnd,
		KCPWindow:      s.KCPWindow,
		Name:           s.Name,
		Order:          s.Order,
		Enabled:        s.Enabled,
		Restricted:     s.Restricted,
		HasCredentials: s.UUID != "" || s.Password != "" || s.HysteriaAuth != "",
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
