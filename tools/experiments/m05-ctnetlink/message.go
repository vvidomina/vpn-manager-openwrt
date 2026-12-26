package main

import (
	"encoding/binary"
	"fmt"
	"net/netip"
)

type nlAttr struct {
	typ     uint16
	payload []byte
}

type nlMessage struct {
	typ     uint16
	flags   uint16
	seq     uint32
	payload []byte
}

func parseNetlinkDatagram(data []byte) ([]nlMessage, error) {
	var out []nlMessage
	for off := 0; off < len(data); {
		if len(data)-off < 16 {
			return nil, fmt.Errorf("truncated nlmsghdr at offset %d", off)
		}
		length := int(binary.NativeEndian.Uint32(data[off : off+4]))
		if length < 16 {
			return nil, fmt.Errorf("invalid nlmsg_len %d at offset %d", length, off)
		}
		if off+length > len(data) {
			return nil, fmt.Errorf("nlmsg_len %d exceeds datagram remainder %d", length, len(data)-off)
		}
		msgType := binary.NativeEndian.Uint16(data[off+4 : off+6])
		flags := binary.NativeEndian.Uint16(data[off+6 : off+8])
		seq := binary.NativeEndian.Uint32(data[off+8 : off+12])
		payload := append([]byte(nil), data[off+16:off+length]...)
		out = append(out, nlMessage{typ: msgType, flags: flags, seq: seq, payload: payload})
		next := off + align4(length)
		if next > len(data) {
			return nil, fmt.Errorf("nlmsg alignment exceeds datagram length at offset %d", off)
		}
		off = next
	}
	return out, nil
}

func align4(n int) int {
	return (n + 3) &^ 3
}

func putAttr(dst []byte, typ uint16, payload []byte) []byte {
	length := 4 + len(payload)
	header := make([]byte, 4)
	binary.NativeEndian.PutUint16(header[0:2], uint16(length))
	binary.NativeEndian.PutUint16(header[2:4], typ)
	dst = append(dst, header...)
	dst = append(dst, payload...)
	for len(dst)%4 != 0 {
		dst = append(dst, 0)
	}
	return dst
}

func putNested(dst []byte, typ uint16, inner []byte) []byte {
	return putAttr(dst, typ|nlaFNested, inner)
}

func putTupleAttr(dst []byte, attrType uint16, t Tuple) []byte {
	src := t.Src.As4()
	dstIP := t.Dst.As4()

	var ipPayload []byte
	ipPayload = putAttr(ipPayload, ctaIPSrc, src[:])
	ipPayload = putAttr(ipPayload, ctaIPDst, dstIP[:])

	var protoPayload []byte
	protoPayload = putAttr(protoPayload, ctaProtoNum, []byte{t.Protocol})
	port := make([]byte, 2)
	binary.BigEndian.PutUint16(port, t.SrcPort)
	protoPayload = putAttr(protoPayload, ctaProtoSrcPort, port)
	binary.BigEndian.PutUint16(port, t.DstPort)
	protoPayload = putAttr(protoPayload, ctaProtoDstPort, port)

	var inner []byte
	inner = putNested(inner, ctaTupleIP, ipPayload)
	inner = putNested(inner, ctaTupleProto, protoPayload)
	return putNested(dst, attrType, inner)
}

func putNfgenmsg(buf []byte, family uint8) []byte {
	return append(buf, family, nfnlV0, 0, 0)
}

func putNlmsgHeader(buf []byte, msgType, flags uint16, seq uint32) []byte {
	header := make([]byte, 16)
	binary.NativeEndian.PutUint32(header[0:4], 0) // length is filled by caller
	binary.NativeEndian.PutUint16(header[4:6], msgType)
	binary.NativeEndian.PutUint16(header[6:8], flags)
	binary.NativeEndian.PutUint32(header[8:12], seq)
	binary.NativeEndian.PutUint32(header[12:16], 0)
	return append(buf, header...)
}

func finishNlmsg(msg []byte) []byte {
	binary.NativeEndian.PutUint32(msg[0:4], uint32(len(msg)))
	return msg
}

// BuildDumpRequest builds a read-only conntrack dump request for IPv4.
func BuildDumpRequest(family uint8, seq uint32) ([]byte, error) {
	if family != afInet {
		return nil, fmt.Errorf("unsupported address family %d: only IPv4 (2) is supported", family)
	}
	msg := putNlmsgHeader(nil, uint16((nfnlSubsysCtnetlink<<8)|ipCtnlMsgCtGet), nlmFRequest|nlmFDump, seq)
	msg = putNfgenmsg(msg, family)
	return finishNlmsg(msg), nil
}

// BuildDeleteRequest builds a targeted delete request. It always contains
// CTA_TUPLE_ORIG, CTA_TUPLE_REPLY, CTA_ZONE and CTA_ID.
func BuildDeleteRequest(id Identity, seq uint32) ([]byte, error) {
	if err := ValidateIdentity(id); err != nil {
		return nil, err
	}

	var attrs []byte
	attrs = putTupleAttr(attrs, ctaTupleOrig, id.Orig)
	attrs = putTupleAttr(attrs, ctaTupleReply, id.Reply)

	zone := make([]byte, 2)
	binary.BigEndian.PutUint16(zone, id.Zone)
	attrs = putAttr(attrs, ctaZone, zone)

	ctID := make([]byte, 4)
	binary.BigEndian.PutUint32(ctID, id.ID)
	attrs = putAttr(attrs, ctaID, ctID)

	msg := putNlmsgHeader(nil, uint16((nfnlSubsysCtnetlink<<8)|ipCtnlMsgCtDelete), nlmFRequest|nlmFAck, seq)
	msg = putNfgenmsg(msg, id.Family)
	msg = append(msg, attrs...)
	return finishNlmsg(msg), nil
}

func splitAttrs(data []byte) ([]nlAttr, error) {
	var out []nlAttr
	for off := 0; off < len(data); {
		if len(data)-off < 4 {
			return nil, fmt.Errorf("truncated netlink attribute header at offset %d", off)
		}
		length := int(binary.NativeEndian.Uint16(data[off : off+2]))
		rawType := binary.NativeEndian.Uint16(data[off+2 : off+4])
		if length < 4 {
			return nil, fmt.Errorf("invalid netlink attribute length %d at offset %d", length, off)
		}
		if off+length > len(data) {
			return nil, fmt.Errorf("netlink attribute length %d exceeds remaining %d bytes", length, len(data)-off)
		}
		payload := append([]byte(nil), data[off+4:off+length]...)
		out = append(out, nlAttr{typ: rawType & nlaTypeMask, payload: payload})
		next := off + align4(length)
		if next > len(data) {
			return nil, fmt.Errorf("netlink attribute alignment exceeds payload length at offset %d", off)
		}
		off = next
	}
	return out, nil
}

func decodeIPv4Attr(payload []byte, name string) (netip.Addr, error) {
	if len(payload) != 4 {
		return netip.Addr{}, fmt.Errorf("%s attribute has length %d, want 4", name, len(payload))
	}
	var b [4]byte
	copy(b[:], payload)
	return netip.AddrFrom4(b), nil
}

type parsedTuple struct {
	tuple       Tuple
	zonePresent bool
	zone        uint16
}

func parseTupleAttrs(data []byte, name string) (parsedTuple, error) {
	attrs, err := splitAttrs(data)
	if err != nil {
		return parsedTuple{}, fmt.Errorf("%s: %w", name, err)
	}
	var (
		ipAttr, protoAttr, zoneAttr *nlAttr
	)
	for i := range attrs {
		a := &attrs[i]
		switch a.typ {
		case ctaTupleIP:
			if ipAttr != nil {
				return parsedTuple{}, fmt.Errorf("%s: duplicate CTA_TUPLE_IP", name)
			}
			ipAttr = a
		case ctaTupleProto:
			if protoAttr != nil {
				return parsedTuple{}, fmt.Errorf("%s: duplicate CTA_TUPLE_PROTO", name)
			}
			protoAttr = a
		case ctaTupleZone:
			if zoneAttr != nil {
				return parsedTuple{}, fmt.Errorf("%s: duplicate CTA_TUPLE_ZONE", name)
			}
			zoneAttr = a
		}
	}
	if ipAttr == nil {
		return parsedTuple{}, fmt.Errorf("%s: missing CTA_TUPLE_IP", name)
	}
	if protoAttr == nil {
		return parsedTuple{}, fmt.Errorf("%s: missing CTA_TUPLE_PROTO", name)
	}

	ipAttrs, err := splitAttrs(ipAttr.payload)
	if err != nil {
		return parsedTuple{}, fmt.Errorf("%s IP: %w", name, err)
	}
	var srcAttr, dstAttr *nlAttr
	for i := range ipAttrs {
		a := &ipAttrs[i]
		switch a.typ {
		case ctaIPSrc:
			if srcAttr != nil {
				return parsedTuple{}, fmt.Errorf("%s IP: duplicate IPv4 source", name)
			}
			srcAttr = a
		case ctaIPDst:
			if dstAttr != nil {
				return parsedTuple{}, fmt.Errorf("%s IP: duplicate IPv4 destination", name)
			}
			dstAttr = a
		case 3, 4:
			return parsedTuple{}, fmt.Errorf("%s IP: unsupported IPv6 attribute %d", name, a.typ)
		}
	}
	if srcAttr == nil {
		return parsedTuple{}, fmt.Errorf("%s IP: missing IPv4 source", name)
	}
	if dstAttr == nil {
		return parsedTuple{}, fmt.Errorf("%s IP: missing IPv4 destination", name)
	}
	src, err := decodeIPv4Attr(srcAttr.payload, name+" source")
	if err != nil {
		return parsedTuple{}, err
	}
	dst, err := decodeIPv4Attr(dstAttr.payload, name+" destination")
	if err != nil {
		return parsedTuple{}, err
	}

	protoAttrs, err := splitAttrs(protoAttr.payload)
	if err != nil {
		return parsedTuple{}, fmt.Errorf("%s proto: %w", name, err)
	}
	var numAttr, sportAttr, dportAttr *nlAttr
	for i := range protoAttrs {
		a := &protoAttrs[i]
		switch a.typ {
		case ctaProtoNum:
			if numAttr != nil {
				return parsedTuple{}, fmt.Errorf("%s proto: duplicate protocol number", name)
			}
			numAttr = a
		case ctaProtoSrcPort:
			if sportAttr != nil {
				return parsedTuple{}, fmt.Errorf("%s proto: duplicate source port", name)
			}
			sportAttr = a
		case ctaProtoDstPort:
			if dportAttr != nil {
				return parsedTuple{}, fmt.Errorf("%s proto: duplicate destination port", name)
			}
			dportAttr = a
		}
	}
	if numAttr == nil {
		return parsedTuple{}, fmt.Errorf("%s proto: missing protocol number", name)
	}
	if len(numAttr.payload) != 1 {
		return parsedTuple{}, fmt.Errorf("%s proto: protocol number attribute has length %d, want 1", name, len(numAttr.payload))
	}
	proto := numAttr.payload[0]
	if proto != protoTCP && proto != protoUDP {
		return parsedTuple{}, fmt.Errorf("%s proto: unsupported protocol %d", name, proto)
	}
	if sportAttr == nil {
		return parsedTuple{}, fmt.Errorf("%s proto: missing source port", name)
	}
	if dportAttr == nil {
		return parsedTuple{}, fmt.Errorf("%s proto: missing destination port", name)
	}
	if len(sportAttr.payload) != 2 {
		return parsedTuple{}, fmt.Errorf("%s proto: source port attribute has length %d, want 2", name, len(sportAttr.payload))
	}
	if len(dportAttr.payload) != 2 {
		return parsedTuple{}, fmt.Errorf("%s proto: destination port attribute has length %d, want 2", name, len(dportAttr.payload))
	}

	out := parsedTuple{
		tuple: Tuple{
			Src:      src,
			Dst:      dst,
			SrcPort:  binary.BigEndian.Uint16(sportAttr.payload),
			DstPort:  binary.BigEndian.Uint16(dportAttr.payload),
			Protocol: proto,
		},
	}
	if zoneAttr != nil {
		if len(zoneAttr.payload) != 2 {
			return parsedTuple{}, fmt.Errorf("%s: CTA_TUPLE_ZONE attribute has length %d, want 2", name, len(zoneAttr.payload))
		}
		out.zonePresent = true
		out.zone = binary.BigEndian.Uint16(zoneAttr.payload)
	}
	return out, nil
}

// ParseEntryPayload parses a conntrack dump message payload (nfgenmsg + attrs).
func ParseEntryPayload(payload []byte) (Identity, error) {
	if len(payload) < 4 {
		return Identity{}, fmt.Errorf("conntrack message is shorter than nfgenmsg")
	}
	family := payload[0]
	version := payload[1]
	if version != nfnlV0 {
		return Identity{}, fmt.Errorf("unsupported nfnetlink version %d", version)
	}
	if family != afInet {
		return Identity{}, fmt.Errorf("unsupported address family %d: only IPv4 is supported", family)
	}

	attrs, err := splitAttrs(payload[4:])
	if err != nil {
		return Identity{}, err
	}

	var (
		origAttr, replyAttr, idAttr, zoneAttr *nlAttr
	)
	for i := range attrs {
		a := &attrs[i]
		switch a.typ {
		case ctaTupleOrig:
			if origAttr != nil {
				return Identity{}, fmt.Errorf("duplicate CTA_TUPLE_ORIG")
			}
			origAttr = a
		case ctaTupleReply:
			if replyAttr != nil {
				return Identity{}, fmt.Errorf("duplicate CTA_TUPLE_REPLY")
			}
			replyAttr = a
		case ctaID:
			if idAttr != nil {
				return Identity{}, fmt.Errorf("duplicate CTA_ID")
			}
			idAttr = a
		case ctaZone:
			if zoneAttr != nil {
				return Identity{}, fmt.Errorf("duplicate CTA_ZONE")
			}
			zoneAttr = a
		case ctaStatus:
			// Status is informational for this prototype.
		}
	}
	if origAttr == nil {
		return Identity{}, fmt.Errorf("missing CTA_TUPLE_ORIG")
	}
	if replyAttr == nil {
		return Identity{}, fmt.Errorf("missing CTA_TUPLE_REPLY")
	}

	orig, err := parseTupleAttrs(origAttr.payload, "original tuple")
	if err != nil {
		return Identity{}, err
	}
	reply, err := parseTupleAttrs(replyAttr.payload, "reply tuple")
	if err != nil {
		return Identity{}, err
	}
	if orig.tuple.Protocol != reply.tuple.Protocol {
		return Identity{}, fmt.Errorf("original protocol %s does not match reply protocol %s", protoName(orig.tuple.Protocol), protoName(reply.tuple.Protocol))
	}

	id := Identity{
		Family: family,
		Orig:   orig.tuple,
		Reply:  reply.tuple,
	}
	if zoneAttr != nil {
		if len(zoneAttr.payload) != 2 {
			return Identity{}, fmt.Errorf("CTA_ZONE attribute has length %d, want 2", len(zoneAttr.payload))
		}
		id.ZonePresent = true
		id.Zone = binary.BigEndian.Uint16(zoneAttr.payload)
	}
	if idAttr != nil {
		if len(idAttr.payload) != 4 {
			return Identity{}, fmt.Errorf("CTA_ID attribute has length %d, want 4", len(idAttr.payload))
		}
		id.IDPresent = true
		id.ID = binary.BigEndian.Uint32(idAttr.payload)
	}

	for _, tz := range []parsedTuple{orig, reply} {
		if !tz.zonePresent {
			continue
		}
		if !id.ZonePresent {
			return Identity{}, fmt.Errorf("tuple carries CTA_TUPLE_ZONE but top-level CTA_ZONE is missing")
		}
		if tz.zone != id.Zone {
			return Identity{}, fmt.Errorf("tuple zone %d differs from top-level zone %d", tz.zone, id.Zone)
		}
	}
	return id, nil
}
