package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"net/netip"
	"strings"
	"testing"
)

func testIdentity() Identity {
	src := netip.MustParseAddr("10.201.1.2")
	dst := netip.MustParseAddr("10.201.3.2")
	return Identity{
		Family: afInet,
		Orig: Tuple{
			Src: src, Dst: dst, SrcPort: 42001, DstPort: 41001, Protocol: protoUDP,
		},
		Reply: Tuple{
			Src: dst, Dst: src, SrcPort: 41001, DstPort: 42001, Protocol: protoUDP,
		},
		ZonePresent: true,
		Zone:        7,
		IDPresent:   true,
		ID:          0x11223344,
	}
}

func tupleAttrsForTest(t Tuple) []byte {
	src := t.Src.As4()
	dst := t.Dst.As4()
	var ipPayload []byte
	ipPayload = putAttr(ipPayload, ctaIPSrc, src[:])
	ipPayload = putAttr(ipPayload, ctaIPDst, dst[:])

	port := make([]byte, 2)
	var protoPayload []byte
	protoPayload = putAttr(protoPayload, ctaProtoNum, []byte{t.Protocol})
	binary.BigEndian.PutUint16(port, t.SrcPort)
	protoPayload = putAttr(protoPayload, ctaProtoSrcPort, port)
	binary.BigEndian.PutUint16(port, t.DstPort)
	protoPayload = putAttr(protoPayload, ctaProtoDstPort, port)

	var inner []byte
	inner = putNested(inner, ctaTupleIP, ipPayload)
	inner = putNested(inner, ctaTupleProto, protoPayload)
	return inner
}

func entryPayloadForTest(id Identity, includeZone, includeID bool) []byte {
	payload := putNfgenmsg(nil, id.Family)
	// putTupleAttr expects to append to a destination; use a local accumulator.
	attrs := putTupleAttr(nil, ctaTupleOrig, id.Orig)
	attrs = putTupleAttr(attrs, ctaTupleReply, id.Reply)
	if includeZone {
		z := make([]byte, 2)
		binary.BigEndian.PutUint16(z, id.Zone)
		attrs = putAttr(attrs, ctaZone, z)
	}
	if includeID {
		v := make([]byte, 4)
		binary.BigEndian.PutUint32(v, id.ID)
		attrs = putAttr(attrs, ctaID, v)
	}
	status := make([]byte, 4)
	binary.BigEndian.PutUint32(status, 0x1)
	attrs = putAttr(attrs, ctaStatus, status)
	return append(payload, attrs...)
}

func TestBuildDeleteRequestLayout(t *testing.T) {
	id := testIdentity()
	msg, err := BuildDeleteRequest(id, 42)
	if err != nil {
		t.Fatalf("BuildDeleteRequest: %v", err)
	}
	if len(msg) < 20 {
		t.Fatalf("message length %d < 20", len(msg))
	}
	if got := binary.NativeEndian.Uint32(msg[0:4]); int(got) != len(msg) {
		t.Fatalf("nlmsg_len=%d, want %d", got, len(msg))
	}
	if got := binary.NativeEndian.Uint16(msg[4:6]); got != 0x102 {
		t.Fatalf("nlmsg_type=0x%x, want 0x102 (CTNETLINK DELETE)", got)
	}
	if got := binary.NativeEndian.Uint16(msg[6:8]); got != nlmFRequest|nlmFAck {
		t.Fatalf("nlmsg_flags=0x%x, want REQUEST|ACK", got)
	}
	if got := binary.NativeEndian.Uint32(msg[8:12]); got != 42 {
		t.Fatalf("nlmsg_seq=%d, want 42", got)
	}
	if msg[16] != afInet || msg[17] != nfnlV0 || msg[18] != 0 || msg[19] != 0 {
		t.Fatalf("nfgenmsg=%v, want family=2 version=0 res_id=0", msg[16:20])
	}

	attrs, err := splitAttrs(msg[20:])
	if err != nil {
		t.Fatalf("splitAttrs: %v", err)
	}
	if len(attrs) != 4 {
		t.Fatalf("attribute count=%d, want exactly 4 (orig, reply, zone, id)", len(attrs))
	}
	byType := map[uint16]nlAttr{}
	for _, a := range attrs {
		if _, exists := byType[a.typ]; exists {
			t.Fatalf("duplicate attribute type %d", a.typ)
		}
		byType[a.typ] = a
	}
	for _, typ := range []uint16{ctaTupleOrig, ctaTupleReply, ctaZone, ctaID} {
		if _, ok := byType[typ]; !ok {
			t.Fatalf("missing attribute type %d", typ)
		}
	}
	if _, ok := byType[25]; ok {
		t.Fatal("request contains CTA_FILTER, which would be a broad delete")
	}
	orig, err := parseTupleAttrs(byType[ctaTupleOrig].payload, "orig")
	if err != nil {
		t.Fatalf("parse orig tuple: %v", err)
	}
	reply, err := parseTupleAttrs(byType[ctaTupleReply].payload, "reply")
	if err != nil {
		t.Fatalf("parse reply tuple: %v", err)
	}
	if orig.tuple != id.Orig || reply.tuple != id.Reply {
		t.Fatalf("tuples differ: orig=%+v reply=%+v", orig.tuple, reply.tuple)
	}
	zone := byType[ctaZone]
	if len(zone.payload) != 2 || binary.BigEndian.Uint16(zone.payload) != id.Zone {
		t.Fatalf("CTA_ZONE payload=%v, want %d big-endian", zone.payload, id.Zone)
	}
	ctID := byType[ctaID]
	if len(ctID.payload) != 4 || binary.BigEndian.Uint32(ctID.payload) != id.ID {
		t.Fatalf("CTA_ID payload=%v, want %d big-endian", ctID.payload, id.ID)
	}
}

func TestBuildDumpRequest(t *testing.T) {
	msg, err := BuildDumpRequest(afInet, 9)
	if err != nil {
		t.Fatalf("BuildDumpRequest: %v", err)
	}
	if len(msg) != 20 {
		t.Fatalf("dump request length=%d, want 20", len(msg))
	}
	if got := binary.NativeEndian.Uint16(msg[4:6]); got != 0x101 {
		t.Fatalf("type=0x%x, want 0x101", got)
	}
	if got := binary.NativeEndian.Uint16(msg[6:8]); got != nlmFRequest|nlmFDump {
		t.Fatalf("flags=0x%x, want REQUEST|DUMP", got)
	}
	if msg[16] != afInet || msg[17] != nfnlV0 {
		t.Fatalf("nfgenmsg=%v", msg[16:20])
	}
	if _, err := BuildDumpRequest(10, 1); err == nil {
		t.Fatal("BuildDumpRequest accepted unsupported family")
	}
}

func TestParseEntryPayloadRoundTrip(t *testing.T) {
	id := testIdentity()
	parsed, err := ParseEntryPayload(entryPayloadForTest(id, true, true))
	if err != nil {
		t.Fatalf("ParseEntryPayload: %v", err)
	}
	if !exactIdentity(id, parsed) {
		t.Fatalf("parsed identity %s differs from %s", parsed, id)
	}

	// Default zone entries have no CTA_ZONE attribute in kernel dumps. Parsing
	// must preserve absence rather than silently inventing zone 0.
	noZone, err := ParseEntryPayload(entryPayloadForTest(id, false, true))
	if err != nil {
		t.Fatalf("ParseEntryPayload(no zone): %v", err)
	}
	if noZone.ZonePresent {
		t.Fatal("missing CTA_ZONE was reported as present")
	}
	if err := ValidateIdentity(noZone); err == nil || !strings.Contains(err.Error(), "CTA_ZONE") {
		t.Fatalf("validation error=%v, want missing CTA_ZONE refusal", err)
	}

	noID, err := ParseEntryPayload(entryPayloadForTest(id, true, false))
	if err != nil {
		t.Fatalf("ParseEntryPayload(no id): %v", err)
	}
	if noID.IDPresent {
		t.Fatal("missing CTA_ID was reported as present")
	}
	if err := ValidateIdentity(noID); err == nil || !strings.Contains(err.Error(), "CTA_ID") {
		t.Fatalf("validation error=%v, want missing CTA_ID refusal", err)
	}
}

func TestParseEntryPayloadRejectsMalformed(t *testing.T) {
	id := testIdentity()
	zonePayload := make([]byte, 2)
	binary.BigEndian.PutUint16(zonePayload, 7)
	idPayload := make([]byte, 4)
	binary.BigEndian.PutUint32(idPayload, 0x11223344)

	valid := entryPayloadForTest(id, true, true)

	origOnly := append(putNfgenmsg(nil, afInet), putTupleAttr(nil, ctaTupleOrig, id.Orig)...)
	replyOnly := append(putNfgenmsg(nil, afInet), putTupleAttr(nil, ctaTupleReply, id.Reply)...)

	icmp := id
	icmp.Orig.Protocol = 1
	icmp.Reply.Protocol = 1

	mismatch := id
	mismatch.Reply.Protocol = protoTCP

	dupID := append([]byte{}, valid...)
	dupID = append(dupID, putAttr(nil, ctaID, idPayload)...)
	// Fix the outer nlmsg/entry length is not needed: ParseEntryPayload does
	// not read an nlmsghdr length, only attribute lengths.

	badZoneLen := append(putNfgenmsg(nil, afInet), putTupleAttr(nil, ctaTupleOrig, id.Orig)...)
	badZoneLen = append(badZoneLen, putTupleAttr(nil, ctaTupleReply, id.Reply)...)
	badZoneLen = append(badZoneLen, putAttr(nil, ctaZone, []byte{1})...)

	badIDLen := append(putNfgenmsg(nil, afInet), putTupleAttr(nil, ctaTupleOrig, id.Orig)...)
	badIDLen = append(badIDLen, putTupleAttr(nil, ctaTupleReply, id.Reply)...)
	badIDLen = append(badIDLen, putAttr(nil, ctaID, []byte{1, 2})...)

	missingTupleIP := putNested(nil, ctaTupleProto, func() []byte {
		port := make([]byte, 2)
		binary.BigEndian.PutUint16(port, id.Orig.SrcPort)
		p := putAttr(nil, ctaProtoNum, []byte{protoUDP})
		p = putAttr(p, ctaProtoSrcPort, port)
		binary.BigEndian.PutUint16(port, id.Orig.DstPort)
		p = putAttr(p, ctaProtoDstPort, port)
		return p
	}())
	missingTupleIP = append(putNfgenmsg(nil, afInet), putNested(nil, ctaTupleOrig, missingTupleIP)...)
	missingTupleIP = append(missingTupleIP, putTupleAttr(nil, ctaTupleReply, id.Reply)...)

	badPortAttr := putNested(nil, ctaTupleIP, func() []byte {
		src := id.Orig.Src.As4()
		dst := id.Orig.Dst.As4()
		p := putAttr(nil, ctaIPSrc, src[:])
		return putAttr(p, ctaIPDst, dst[:])
	}())
	badPortAttr = append(badPortAttr, putNested(nil, ctaTupleProto, func() []byte {
		p := putAttr(nil, ctaProtoNum, []byte{protoUDP})
		p = putAttr(p, ctaProtoSrcPort, []byte{1}) // wrong length
		return putAttr(p, ctaProtoDstPort, []byte{0, 53})
	}())...)
	badPortMsg := append(putNfgenmsg(nil, afInet), putNested(nil, ctaTupleOrig, badPortAttr)...)
	badPortMsg = append(badPortMsg, putTupleAttr(nil, ctaTupleReply, id.Reply)...)

	ipv6Tuple := putNested(nil, ctaTupleIP, putAttr(nil, 3, make([]byte, 16)))
	ipv6Tuple = append(ipv6Tuple, putNested(nil, ctaTupleProto, func() []byte {
		port := make([]byte, 2)
		binary.BigEndian.PutUint16(port, id.Orig.SrcPort)
		p := putAttr(nil, ctaProtoNum, []byte{protoUDP})
		p = putAttr(p, ctaProtoSrcPort, port)
		binary.BigEndian.PutUint16(port, id.Orig.DstPort)
		p = putAttr(p, ctaProtoDstPort, port)
		return p
	}())...)
	ipv6Msg := append(putNfgenmsg(nil, afInet), putNested(nil, ctaTupleOrig, ipv6Tuple)...)
	ipv6Msg = append(ipv6Msg, putTupleAttr(nil, ctaTupleReply, id.Reply)...)

	unsupportedFamily := entryPayloadForTest(id, true, true)
	unsupportedFamily[0] = 10

	badVersion := entryPayloadForTest(id, true, true)
	badVersion[1] = 1

	truncatedAttr := append(putNfgenmsg(nil, afInet), byte(5), 0, 0, 0)
	truncatedAttr = append(truncatedAttr, 1, 2)

	cases := []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"short_nfgenmsg", []byte{2, 0, 0}},
		{"no_tuples", putNfgenmsg(nil, afInet)},
		{"missing_orig", origOnly},
		{"missing_reply", replyOnly},
		{"unsupported_family", unsupportedFamily},
		{"bad_version", badVersion},
		{"truncated_attr", truncatedAttr},
		{"duplicate_id", dupID},
		{"bad_zone_length", badZoneLen},
		{"bad_id_length", badIDLen},
		{"missing_tuple_ip", missingTupleIP},
		{"bad_port_length", badPortMsg},
		{"ipv6_tuple", ipv6Msg},
		{"icmp_protocol", entryPayloadForTest(icmp, true, true)},
		{"mismatched_protocols", entryPayloadForTest(mismatch, true, true)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseEntryPayload(tc.data); err == nil {
				t.Fatal("ParseEntryPayload accepted malformed payload")
			}
		})
	}

	// Keep the compiler honest that zone/id fixture bytes were exercised.
	_ = zonePayload
}

func TestValidationRefusals(t *testing.T) {
	valid := testIdentity()
	if err := ValidateIdentity(valid); err != nil {
		t.Fatalf("valid identity rejected: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*Identity)
		want   string
	}{
		{"missing_zone", func(i *Identity) { i.ZonePresent = false }, "CTA_ZONE"},
		{"missing_id", func(i *Identity) { i.IDPresent = false }, "CTA_ID"},
		{"bad_family", func(i *Identity) { i.Family = 10 }, "unsupported address family"},
		{"ipv6_source", func(i *Identity) { i.Orig.Src = netip.MustParseAddr("2001:db8::1") }, "IPv4"},
		{"zero_port", func(i *Identity) { i.Orig.SrcPort = 0 }, "source port"},
		{"missing_reply", func(i *Identity) { i.Reply = Tuple{} }, "reply tuple"},
		{"invalid_proto", func(i *Identity) {
			i.Orig.Protocol = 1
			i.Reply.Protocol = 1
		}, "protocol"},
		{"protocol_mismatch", func(i *Identity) { i.Reply.Protocol = protoTCP }, "does not match"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			id := valid
			tc.mutate(&id)
			err := ValidateIdentity(id)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ValidateIdentity error=%v, want substring %q", err, tc.want)
			}
			if _, err := BuildDeleteRequest(id, 1); err == nil {
				t.Fatal("BuildDeleteRequest accepted invalid identity")
			}
		})
	}
}

type fakeTransport struct {
	entries   []Identity
	ack       Ack
	sendErr   error
	dumpErr   error
	sendCalls int
	dumpCalls int
	sent      []byte
}

func (f *fakeTransport) DumpEntries(family uint8) ([]Identity, error) {
	f.dumpCalls++
	if f.dumpErr != nil {
		return nil, f.dumpErr
	}
	return append([]Identity(nil), f.entries...), nil
}

func (f *fakeTransport) SendDelete(req []byte, seq uint32) (Ack, error) {
	f.sendCalls++
	f.sent = append([]byte(nil), req...)
	return f.ack, f.sendErr
}

func TestDryRunAndRefusalNeverSend(t *testing.T) {
	id := testIdentity()

	ft := &fakeTransport{}
	rep, err := (&Client{Transport: ft}).Delete(id, false)
	if err != nil {
		t.Fatalf("dry-run returned error: %v", err)
	}
	if rep.Outcome != "dry-run" || !rep.DryRun || rep.Applied {
		t.Fatalf("unexpected dry-run report: %+v", rep)
	}
	if ft.sendCalls != 0 || ft.dumpCalls != 0 {
		t.Fatalf("dry-run touched transport: send=%d dump=%d", ft.sendCalls, ft.dumpCalls)
	}

	bad := id
	bad.ZonePresent = false
	ft = &fakeTransport{}
	if _, err := (&Client{Transport: ft}).Delete(bad, true); err == nil {
		t.Fatal("delete accepted missing zone")
	} else {
		var refusal *RefusalError
		if !errors.As(err, &refusal) {
			t.Fatalf("error type=%T, want *RefusalError", err)
		}
	}
	if ft.sendCalls != 0 || ft.dumpCalls != 0 {
		t.Fatalf("refused delete touched transport: send=%d dump=%d", ft.sendCalls, ft.dumpCalls)
	}

	bad = id
	bad.IDPresent = false
	ft = &fakeTransport{}
	if _, err := (&Client{Transport: ft}).Delete(bad, true); err == nil {
		t.Fatal("delete accepted missing CTA_ID")
	}
	if ft.sendCalls != 0 || ft.dumpCalls != 0 {
		t.Fatalf("refused delete touched transport: send=%d dump=%d", ft.sendCalls, ft.dumpCalls)
	}
}

func TestParseAckPayload(t *testing.T) {
	ack, err := ParseAckPayload([]byte{0, 0, 0, 0}, 7)
	if err != nil {
		t.Fatalf("ACK 0: %v", err)
	}
	if !ack.Success || ack.Errno != 0 || ack.Seq != 7 {
		t.Fatalf("unexpected ACK: %+v", ack)
	}
	payload := make([]byte, 4)
	var enoent int32 = -2
	binary.NativeEndian.PutUint32(payload, uint32(enoent))
	ack, err = ParseAckPayload(payload, 7)
	if err != nil {
		t.Fatalf("ACK -ENOENT: %v", err)
	}
	if ack.Success || ack.Errno != -2 || !strings.Contains(ack.Error, "no such file") {
		t.Fatalf("unexpected -ENOENT ACK: %+v", ack)
	}
	if _, err := ParseAckPayload([]byte{1, 2}, 7); err == nil {
		t.Fatal("short ACK payload accepted")
	}
	binary.NativeEndian.PutUint32(payload, 5)
	if _, err := ParseAckPayload(payload, 7); err == nil {
		t.Fatal("positive error value accepted")
	}
}

func TestDeleteWorkflowWithFakeTransport(t *testing.T) {
	id := testIdentity()
	replacement := id
	replacement.ID = id.ID + 1

	t.Run("deleted_with_replacement_surviving", func(t *testing.T) {
		ft := &fakeTransport{
			ack:     Ack{Seq: 1, Success: true, Errno: 0},
			entries: []Identity{replacement},
		}
		rep, err := (&Client{Transport: ft}).Delete(id, true)
		if err != nil {
			t.Fatalf("Delete: %v", err)
		}
		if rep.Outcome != "deleted" || !rep.Applied || rep.Ack == nil || !rep.Ack.Success {
			t.Fatalf("unexpected report: %+v", rep)
		}
		if rep.ReadBack == nil || rep.ReadBack.ExactPresent || !rep.ReadBack.TuplePresent {
			t.Fatalf("unexpected read-back: %+v", rep.ReadBack)
		}
		if len(rep.ReadBack.MatchingIDs) != 1 || rep.ReadBack.MatchingIDs[0] != replacement.ID {
			t.Fatalf("matching IDs=%v, want [%d]", rep.ReadBack.MatchingIDs, replacement.ID)
		}
		wantReq, _ := BuildDeleteRequest(id, 1)
		if !bytes.Equal(ft.sent, wantReq) {
			t.Fatal("sent delete request differs from BuildDeleteRequest")
		}
		if ft.sendCalls != 1 || ft.dumpCalls != 1 {
			t.Fatalf("calls send=%d dump=%d, want 1/1", ft.sendCalls, ft.dumpCalls)
		}
	})

	t.Run("verification_failed_when_exact_remains", func(t *testing.T) {
		ft := &fakeTransport{
			ack:     Ack{Seq: 1, Success: true},
			entries: []Identity{id, replacement},
		}
		rep, err := (&Client{Transport: ft}).Delete(id, true)
		if err != nil {
			t.Fatalf("Delete: %v", err)
		}
		if rep.Outcome != "verification-failed" || rep.ReadBack == nil || !rep.ReadBack.ExactPresent {
			t.Fatalf("unexpected report: %+v", rep)
		}
	})

	t.Run("ack_error_preserves_replacement", func(t *testing.T) {
		ft := &fakeTransport{
			ack:     Ack{Seq: 1, Success: false, Errno: -2, Error: "no such file or directory"},
			entries: []Identity{replacement},
		}
		rep, err := (&Client{Transport: ft}).Delete(id, true)
		if err != nil {
			t.Fatalf("Delete: %v", err)
		}
		if rep.Outcome != "ack-error" || rep.Ack == nil || rep.Ack.Success || rep.Ack.Errno != -2 {
			t.Fatalf("unexpected report: %+v", rep)
		}
		if rep.ReadBack == nil || rep.ReadBack.ExactPresent || !rep.ReadBack.TuplePresent {
			t.Fatalf("unexpected read-back: %+v", rep.ReadBack)
		}
	})

	t.Run("transport_error_with_readback", func(t *testing.T) {
		ft := &fakeTransport{
			sendErr: errors.New("timeout"),
			entries: []Identity{replacement},
		}
		rep, err := (&Client{Transport: ft}).Delete(id, true)
		if err != nil {
			t.Fatalf("Delete returned Go error: %v", err)
		}
		if rep.Outcome != "transport-error" || rep.Ack != nil || rep.ReadBack == nil {
			t.Fatalf("unexpected report: %+v", rep)
		}
		if !strings.Contains(rep.Error, "timeout") {
			t.Fatalf("error=%q, want timeout", rep.Error)
		}
	})

	t.Run("readback_error", func(t *testing.T) {
		ft := &fakeTransport{
			ack:     Ack{Seq: 1, Success: true},
			dumpErr: errors.New("dump failed"),
		}
		rep, err := (&Client{Transport: ft}).Delete(id, true)
		if err != nil {
			t.Fatalf("Delete returned Go error: %v", err)
		}
		if rep.Outcome != "readback-error" || rep.ReadBack != nil {
			t.Fatalf("unexpected report: %+v", rep)
		}
	})
}

func TestEvaluateReadBackSemantics(t *testing.T) {
	id := testIdentity()
	replacement := id
	replacement.ID = 99
	otherZone := replacement
	otherZone.Zone = 8
	noID := replacement
	noID.IDPresent = false

	rb := evaluateReadBack(id, []Identity{replacement, otherZone, noID})
	if rb.ExactPresent {
		t.Fatal("exact matched a different ID or zone")
	}
	if !rb.TuplePresent {
		t.Fatal("replacement tuple was not detected")
	}
	// otherZone has the same orig and ID 99 but a different zone. only the
	// same-zone replacement can contribute an ID to MatchingIDs.
	if len(rb.MatchingIDs) != 1 || rb.MatchingIDs[0] != replacement.ID {
		t.Fatalf("matching IDs=%v, want [%d]", rb.MatchingIDs, replacement.ID)
	}

	rb = evaluateReadBack(id, []Identity{id})
	if !rb.ExactPresent || !rb.TuplePresent {
		t.Fatalf("exact identity not detected: %+v", rb)
	}
}

func TestParseNetlinkDatagram(t *testing.T) {
	mk := func(typ, flags uint16, seq uint32, payload []byte) []byte {
		msg := make([]byte, 16+len(payload))
		binary.NativeEndian.PutUint32(msg[0:4], uint32(len(msg)))
		binary.NativeEndian.PutUint16(msg[4:6], typ)
		binary.NativeEndian.PutUint16(msg[6:8], flags)
		binary.NativeEndian.PutUint32(msg[8:12], seq)
		copy(msg[16:], payload)
		for len(msg)%4 != 0 {
			msg = append(msg, 0)
		}
		binary.NativeEndian.PutUint32(msg[0:4], uint32(len(msg)))
		return msg
	}

	var datagram []byte
	datagram = append(datagram, mk(0x100, nlmFMulti, 1, []byte{1, 2, 3, 4})...)
	datagram = append(datagram, mk(nlmsgDone, nlmFMulti, 1, []byte{0, 0, 0, 0})...)
	msgs, err := parseNetlinkDatagram(datagram)
	if err != nil {
		t.Fatalf("parseNetlinkDatagram: %v", err)
	}
	if len(msgs) != 2 || msgs[0].typ != 0x100 || msgs[1].typ != nlmsgDone {
		t.Fatalf("unexpected messages: %+v", msgs)
	}
	if !bytes.Equal(msgs[0].payload, []byte{1, 2, 3, 4}) {
		t.Fatalf("payload=%v", msgs[0].payload)
	}

	if _, err := parseNetlinkDatagram([]byte{1, 2, 3}); err == nil {
		t.Fatal("short datagram accepted")
	}
	bad := mk(0x100, 0, 1, nil)
	binary.NativeEndian.PutUint32(bad[0:4], 17)
	if _, err := parseNetlinkDatagram(bad); err == nil {
		t.Fatal("oversized nlmsg_len accepted")
	}
}
