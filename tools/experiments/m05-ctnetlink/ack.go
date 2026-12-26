package main

import (
	"encoding/binary"
	"fmt"
)

func errnoString(errno int32) string {
	switch errno {
	case 0:
		return ""
	case -1:
		return "operation not permitted"
	case -2:
		return "no such file or directory"
	case -12:
		return "cannot allocate memory"
	case -13:
		return "permission denied"
	case -22:
		return "invalid argument"
	case -95:
		return "operation not supported"
	default:
		return fmt.Sprintf("errno %d", errno)
	}
}

// ParseAckPayload parses the payload of NLMSG_ERROR (struct nlmsgerr).
func ParseAckPayload(payload []byte, seq uint32) (Ack, error) {
	if len(payload) < 4 {
		return Ack{}, fmt.Errorf("netlink ACK payload is %d bytes, want at least 4", len(payload))
	}
	errno := int32(binary.NativeEndian.Uint32(payload[:4]))
	if errno > 0 {
		return Ack{}, fmt.Errorf("unexpected positive netlink error value %d", errno)
	}
	return Ack{
		Seq:     seq,
		Success: errno == 0,
		Errno:   errno,
		Error:   errnoString(errno),
	}, nil
}
