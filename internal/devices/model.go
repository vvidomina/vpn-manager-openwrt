// Package devices implements the Phase 5 Device Manager. It owns MAC-based
// device identity, persistent user labels and permanent modes, and read-only
// discovery aggregation. It never changes firewall, routing, DNS or system
// network configuration; Policy Manager remains the sole networking owner.
package devices

import (
	"context"
	"errors"
	"net"
	"strings"
	"unicode/utf8"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// Device modes. Temporary DIRECT, groups, MAC merging and per-device profiles
// are deliberately absent from v1.
type Mode string

const (
	ModeFollow       Mode = "follow"
	ModeAlwaysDirect Mode = "always_direct"
)

// Persistent schema and limits.
const (
	DevicesFile         = "devices.json"
	MigrationBackupFile = "devices.json.pre-migration"
	SchemaVersion       = 2
	MaxDevices          = 256
	MaxLabelBytes       = 64
)

// Presence values exposed by the API.
const (
	PresenceOnline  = "online"
	PresenceOffline = "offline"
	PresenceUnknown = "unknown"
)

// Discovery states and source statuses.
const (
	DiscoveryComplete = "complete"
	DiscoveryLimited  = "limited"
	DiscoveryDegraded = "degraded"

	SourceOK           = "ok"
	SourceUnavailable  = "unavailable"
	SourceNotInstalled = "not_installed"
)

// Record is one persistent device-owned record. Only identity and user data
// are stored: no transient discovery observations and no timestamps.
type Record struct {
	MAC   string `json:"id"`
	Label string `json:"label"`
	Mode  Mode   `json:"mode"`
}

// Meta carries audit identity for a user-authorized mutation. Actor comes from
// the verified ubus session when available; Source is "luci" or "api".
type Meta struct {
	Actor  string
	Source string
}

// AuditEntry is one settings-audit record for a Device Manager mutation.
type AuditEntry struct {
	Actor  string
	Source string
	Object string
	Field  string
	Old    string
	New    string
}

// AuditFunc writes one audit record. Device Manager does not own a separate
// history or analytics subsystem.
type AuditFunc func(ctx context.Context, entry AuditEntry) error

// CanonicalMAC validates a MAC address and returns the canonical lowercase
// colon form. Locally administered unicast addresses are accepted. Zero,
// broadcast and multicast addresses are rejected.
func CanonicalMAC(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if len(s) != 17 {
		return "", errors.New("invalid MAC address")
	}
	var hw [6]byte
	separator := s[2]
	if separator != ':' && separator != '-' {
		return "", errors.New("invalid MAC address")
	}
	for i := 0; i < 6; i++ {
		off := i * 3
		hi, ok1 := hexNibble(s[off])
		lo, ok2 := hexNibble(s[off+1])
		if !ok1 || !ok2 {
			return "", errors.New("invalid MAC address")
		}
		if i < 5 && s[off+2] != separator {
			return "", errors.New("invalid MAC address")
		}
		hw[i] = hi<<4 | lo
	}
	if hw[0]&1 != 0 {
		return "", errors.New("multicast or broadcast MAC address")
	}
	zero := true
	for _, b := range hw {
		if b != 0 {
			zero = false
			break
		}
	}
	if zero {
		return "", errors.New("zero MAC address")
	}
	const hexdigits = "0123456789abcdef"
	out := make([]byte, 17)
	for i, b := range hw {
		off := i * 3
		out[off] = hexdigits[b>>4]
		out[off+1] = hexdigits[b&0x0f]
		if i < 5 {
			out[off+2] = ':'
		}
	}
	return string(out), nil
}

func hexNibble(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}

// ValidateLabel normalizes and validates a user label. An empty label clears
// the user label. Invalid UTF-8, control characters and labels over 64 bytes
// are rejected.
func ValidateLabel(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if !utf8.ValidString(s) {
		return "", errors.New("label is not valid UTF-8")
	}
	if len(s) > MaxLabelBytes {
		return "", errors.New("label is longer than 64 bytes")
	}
	for _, r := range s {
		if r <= 0x1f || r == 0x7f {
			return "", errors.New("label contains a control character")
		}
	}
	return s, nil
}

// ParseMode accepts only the two permanent modes.
func ParseMode(raw string) (Mode, error) {
	switch strings.TrimSpace(raw) {
	case string(ModeFollow):
		return ModeFollow, nil
	case string(ModeAlwaysDirect):
		return ModeAlwaysDirect, nil
	default:
		return "", errors.New("mode must be follow or always_direct")
	}
}

func validMode(m Mode) bool { return m == ModeFollow || m == ModeAlwaysDirect }

// ValidateMAC returns the canonical MAC or a structured invalid-argument error.
func ValidateMAC(op, raw string) (string, error) {
	mac, err := CanonicalMAC(raw)
	if err != nil {
		return "", vmerrors.New(vmerrors.CodeInvalidArgument, op, "invalid MAC address")
	}
	return mac, nil
}

func normalizeDynamicHostname(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || s == "*" || !utf8.ValidString(s) || len(s) > 253 {
		return ""
	}
	for _, r := range s {
		if r <= 0x1f || r == 0x7f {
			return ""
		}
	}
	return s
}

func validIPv4(raw string) (net.IP, bool) {
	ip := net.ParseIP(strings.TrimSpace(raw))
	if ip == nil {
		return nil, false
	}
	v4 := ip.To4()
	if v4 == nil {
		return nil, false
	}
	return v4, true
}
