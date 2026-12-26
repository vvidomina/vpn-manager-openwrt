package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

type dumpOutput struct {
	Family  uint8      `json:"family"`
	Entries []Identity `json:"entries"`
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: m05-ctnetlink dump|delete [flags]")
		return 64
	}
	switch args[0] {
	case "dump":
		return runDump(args[1:])
	case "delete":
		return runDelete(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q: use dump or delete\n", args[0])
		return 64
	}
}

func parseFamily(s string) (uint8, error) {
	s = strings.TrimSpace(s)
	switch s {
	case "4":
		return afInet, nil
	case "6", "any", "0":
		return 0, fmt.Errorf("unsupported address family %q: only IPv4 (4) is supported", s)
	default:
		return 0, fmt.Errorf("unsupported address family %q: only IPv4 (4) is supported", s)
	}
}

func runDump(args []string) int {
	fs := flag.NewFlagSet("dump", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	familyStr := fs.String("family", "4", "address family (only 4 is supported)")
	asJSON := fs.Bool("json", false, "print entries as JSON")
	if err := fs.Parse(args); err != nil {
		return 64
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "dump: unexpected positional arguments")
		return 64
	}
	family, err := parseFamily(*familyStr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "refused: %v\n", err)
		return 64
	}
	tr, err := openTransport()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	entries, err := (&Client{Transport: tr}).Dump(family)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	if entries == nil {
		entries = []Identity{}
	}
	if *asJSON {
		out := dumpOutput{Family: family, Entries: entries}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(out); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			return 1
		}
		return 0
	}
	for _, e := range entries {
		fmt.Println(e)
	}
	fmt.Printf("entries: %d\n", len(entries))
	return 0
}

func parseIPv4Arg(name, s string) (netip.Addr, error) {
	if strings.TrimSpace(s) == "" {
		return netip.Addr{}, fmt.Errorf("missing %s", name)
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil {
		return netip.Addr{}, fmt.Errorf("malformed %s %q: %v", name, s, err)
	}
	if !addr.Is4() {
		return netip.Addr{}, fmt.Errorf("unsupported %s %q: only IPv4 is supported", name, s)
	}
	return addr, nil
}

func parsePortArg(name, s string) (uint16, error) {
	if strings.TrimSpace(s) == "" {
		return 0, fmt.Errorf("missing %s", name)
	}
	v, err := strconv.ParseUint(strings.TrimSpace(s), 10, 16)
	if err != nil || v == 0 {
		return 0, fmt.Errorf("invalid %s %q: want 1..65535", name, s)
	}
	return uint16(v), nil
}

func parseZoneArg(s string) (uint16, error) {
	if strings.TrimSpace(s) == "" {
		return 0, fmt.Errorf("missing zone: CTA_ZONE is required")
	}
	v, err := strconv.ParseUint(strings.TrimSpace(s), 10, 16)
	if err != nil {
		return 0, fmt.Errorf("invalid zone %q: want 0..65535", s)
	}
	return uint16(v), nil
}

func parseIDArg(s string) (uint32, error) {
	if strings.TrimSpace(s) == "" {
		return 0, fmt.Errorf("missing id: CTA_ID is required")
	}
	v, err := strconv.ParseUint(strings.TrimSpace(s), 10, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid id %q: want 0..4294967295", s)
	}
	return uint32(v), nil
}

func parseTupleFlags(prefix, src, sport, dst, dport, proto string) (Tuple, error) {
	var t Tuple
	var err error
	if t.Src, err = parseIPv4Arg(prefix+" source", src); err != nil {
		return Tuple{}, err
	}
	if t.Dst, err = parseIPv4Arg(prefix+" destination", dst); err != nil {
		return Tuple{}, err
	}
	if t.SrcPort, err = parsePortArg(prefix+" source port", sport); err != nil {
		return Tuple{}, err
	}
	if t.DstPort, err = parsePortArg(prefix+" destination port", dport); err != nil {
		return Tuple{}, err
	}
	if t.Protocol, err = parseProtoArg(proto); err != nil {
		return Tuple{}, err
	}
	return t, nil
}

func runDelete(args []string) int {
	fs := flag.NewFlagSet("delete", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	familyStr := fs.String("family", "4", "address family (only 4 is supported)")
	proto := fs.String("proto", "", "protocol: tcp or udp")
	origSrc := fs.String("orig-src", "", "original source IPv4 address")
	origSport := fs.String("orig-sport", "", "original source port")
	origDst := fs.String("orig-dst", "", "original destination IPv4 address")
	origDport := fs.String("orig-dport", "", "original destination port")
	replySrc := fs.String("reply-src", "", "reply source IPv4 address")
	replySport := fs.String("reply-sport", "", "reply source port")
	replyDst := fs.String("reply-dst", "", "reply destination IPv4 address")
	replyDport := fs.String("reply-dport", "", "reply destination port")
	zoneStr := fs.String("zone", "", "conntrack zone (explicit, 0..65535)")
	idStr := fs.String("id", "", "CTA_ID (explicit, 0..4294967295)")
	apply := fs.Bool("apply-test-delete", false, "TEST ONLY: actually send the targeted delete request (default: dry-run)")
	asJSON := fs.Bool("json", false, "print the delete report as JSON")
	if err := fs.Parse(args); err != nil {
		return 64
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "delete: unexpected positional arguments")
		return 64
	}

	family, err := parseFamily(*familyStr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "refused: %v\n", err)
		return 64
	}
	orig, err := parseTupleFlags("original", *origSrc, *origSport, *origDst, *origDport, *proto)
	if err != nil {
		fmt.Fprintf(os.Stderr, "refused: %v\n", err)
		return 64
	}
	reply, err := parseTupleFlags("reply", *replySrc, *replySport, *replyDst, *replyDport, *proto)
	if err != nil {
		fmt.Fprintf(os.Stderr, "refused: %v\n", err)
		return 64
	}
	zone, err := parseZoneArg(*zoneStr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "refused: %v\n", err)
		return 64
	}
	ctID, err := parseIDArg(*idStr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "refused: %v\n", err)
		return 64
	}

	id := Identity{
		Family:      family,
		Orig:        orig,
		Reply:       reply,
		ZonePresent: true,
		Zone:        zone,
		IDPresent:   true,
		ID:          ctID,
	}
	if err := ValidateIdentity(id); err != nil {
		fmt.Fprintf(os.Stderr, "refused: %v\n", err)
		return 64
	}

	tr, err := openTransport()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	report, err := (&Client{Transport: tr}).Delete(id, *apply)
	if err != nil {
		var refusal *RefusalError
		if errors.As(err, &refusal) {
			fmt.Fprintf(os.Stderr, "refused: %v\n", refusal)
			return 64
		}
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			return 1
		}
	} else {
		printDeleteReport(report)
	}

	switch report.Outcome {
	case "dry-run", "deleted":
		return 0
	case "ack-error":
		return 2
	case "verification-failed", "readback-error", "transport-error":
		return 3
	default:
		return 1
	}
}

func printDeleteReport(r DeleteReport) {
	if r.DryRun {
		fmt.Println("DRY-RUN: delete request not sent")
	}
	fmt.Printf("identity: %s\n", r.Identity)
	if r.Ack != nil {
		if r.Ack.Success {
			fmt.Printf("ACK: success (seq=%d)\n", r.Ack.Seq)
		} else {
			fmt.Printf("ACK: error %d (%s) (seq=%d)\n", r.Ack.Errno, r.Ack.Error, r.Ack.Seq)
		}
	}
	if r.ReadBack != nil {
		fmt.Printf("read-back: total=%d exact_present=%t tuple_present=%t matching_ids=%v\n",
			r.ReadBack.TotalEntries, r.ReadBack.ExactPresent, r.ReadBack.TuplePresent, r.ReadBack.MatchingIDs)
	}
	if r.Error != "" {
		fmt.Printf("error: %s\n", r.Error)
	}
	fmt.Printf("outcome: %s\n", r.Outcome)
}
