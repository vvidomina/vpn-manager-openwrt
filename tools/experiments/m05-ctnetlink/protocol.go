package main

import (
	"fmt"
	"net/netip"
	"strings"
)

// Linux netfilter and conntrack netlink constants from the Linux 6.12.112 UAPI.
const (
	afInet = 2

	protoTCP = 6
	protoUDP = 17

	netlinkNetfilter = 12

	nlmFRequest = 0x01
	nlmFMulti   = 0x02
	nlmFAck     = 0x04
	nlmFDump    = 0x300

	nlmsgNoop  = 1
	nlmsgError = 2
	nlmsgDone  = 3

	nfnlSubsysCtnetlink = 1
	nfnlV0              = 0

	ipCtnlMsgCtNew    = 0
	ipCtnlMsgCtGet    = 1
	ipCtnlMsgCtDelete = 2

	ctaTupleOrig  = 1
	ctaTupleReply = 2
	ctaStatus     = 3
	ctaID         = 12
	ctaZone       = 18

	ctaTupleIP    = 1
	ctaTupleProto = 2
	ctaTupleZone  = 3

	ctaIPSrc = 1
	ctaIPDst = 2

	ctaProtoNum     = 1
	ctaProtoSrcPort = 2
	ctaProtoDstPort = 3

	nlaFNested  = 0x8000
	nlaTypeMask = 0x3fff
)

// Tuple is a normalized IPv4 conntrack tuple.
type Tuple struct {
	Src      netip.Addr `json:"src"`
	Dst      netip.Addr `json:"dst"`
	SrcPort  uint16     `json:"sport"`
	DstPort  uint16     `json:"dport"`
	Protocol uint8      `json:"protocol"`
}

// Identity is the exact conntrack entry identity captured from a dump.
// Presence flags are explicit because zone 0 and ID 0 are valid values.
type Identity struct {
	Family      uint8  `json:"family"`
	Orig        Tuple  `json:"orig"`
	Reply       Tuple  `json:"reply"`
	ZonePresent bool   `json:"zone_present"`
	Zone        uint16 `json:"zone"`
	IDPresent   bool   `json:"id_present"`
	ID          uint32 `json:"id"`
}

// MarshalJSON keeps the standard field layout; netip.Addr marshals as a string.

func protoName(p uint8) string {
	switch p {
	case protoTCP:
		return "tcp"
	case protoUDP:
		return "udp"
	default:
		return fmt.Sprintf("proto-%d", p)
	}
}

func parseProtoArg(s string) (uint8, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "tcp":
		return protoTCP, nil
	case "udp":
		return protoUDP, nil
	default:
		return 0, fmt.Errorf("invalid protocol %q: only tcp and udp are supported", s)
	}
}

func validateTuple(name string, t Tuple) error {
	if !t.Src.Is4() {
		return fmt.Errorf("%s source %q is not a valid IPv4 address", name, t.Src)
	}
	if !t.Dst.Is4() {
		return fmt.Errorf("%s destination %q is not a valid IPv4 address", name, t.Dst)
	}
	if t.Protocol != protoTCP && t.Protocol != protoUDP {
		return fmt.Errorf("%s protocol %d is unsupported: only tcp and udp are supported", name, t.Protocol)
	}
	if t.SrcPort == 0 {
		return fmt.Errorf("%s source port is missing or zero", name)
	}
	if t.DstPort == 0 {
		return fmt.Errorf("%s destination port is missing or zero", name)
	}
	return nil
}

// ValidateIdentity enforces the exact-delete preconditions. No tuple-only
// fallback is permitted: family, both tuples, zone and CTA_ID are required.
func ValidateIdentity(id Identity) error {
	if id.Family != afInet {
		return fmt.Errorf("unsupported address family %d: only IPv4 (2) is supported", id.Family)
	}
	if err := validateTuple("original tuple", id.Orig); err != nil {
		return err
	}
	if err := validateTuple("reply tuple", id.Reply); err != nil {
		return err
	}
	if id.Orig.Protocol != id.Reply.Protocol {
		return fmt.Errorf("original protocol %d does not match reply protocol %d", id.Orig.Protocol, id.Reply.Protocol)
	}
	if !id.ZonePresent {
		return fmt.Errorf("missing conntrack zone: CTA_ZONE is required")
	}
	if !id.IDPresent {
		return fmt.Errorf("missing CTA_ID: target identity is required")
	}
	return nil
}

func (t Tuple) String() string {
	return fmt.Sprintf("%s:%d -> %s:%d (%s)", t.Src, t.SrcPort, t.Dst, t.DstPort, protoName(t.Protocol))
}

func (id Identity) String() string {
	zone := "absent"
	if id.ZonePresent {
		zone = fmt.Sprintf("%d", id.Zone)
	}
	idText := "absent"
	if id.IDPresent {
		idText = fmt.Sprintf("%d", id.ID)
	}
	return fmt.Sprintf("orig=[%s] reply=[%s] zone=%s id=%s", id.Orig, id.Reply, zone, idText)
}

func exactIdentity(a, b Identity) bool {
	return a.Family == b.Family &&
		a.Orig == b.Orig &&
		a.Reply == b.Reply &&
		a.ZonePresent && b.ZonePresent &&
		a.Zone == b.Zone &&
		a.IDPresent && b.IDPresent &&
		a.ID == b.ID
}

func sameOrigTupleZone(a, b Identity) bool {
	return a.Family == b.Family &&
		a.Orig == b.Orig &&
		a.ZonePresent && b.ZonePresent &&
		a.Zone == b.Zone
}
