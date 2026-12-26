//go:build linux

package main

import (
	"fmt"
	"syscall"
)

type NetlinkTransport struct{}

func openTransport() (Transport, error) {
	return NetlinkTransport{}, nil
}

func openNetlinkSocket(timeoutSec int64) (int, error) {
	fd, err := syscall.Socket(syscall.AF_NETLINK, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, netlinkNetfilter)
	if err != nil {
		return -1, fmt.Errorf("socket(AF_NETLINK, NETLINK_NETFILTER): %w", err)
	}
	if err := syscall.Bind(fd, &syscall.SockaddrNetlink{Family: syscall.AF_NETLINK}); err != nil {
		syscall.Close(fd)
		return -1, fmt.Errorf("bind netlink socket: %w", err)
	}
	tv := syscall.Timeval{Sec: timeoutSec}
	if err := syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &tv); err != nil {
		syscall.Close(fd)
		return -1, fmt.Errorf("setsockopt timeout: %w", err)
	}
	return fd, nil
}

func sendNetlink(fd int, req []byte) error {
	return syscall.Sendto(fd, req, 0, &syscall.SockaddrNetlink{Family: syscall.AF_NETLINK})
}

func recvDatagram(fd int) ([]byte, error) {
	buf := make([]byte, 1<<20)
	n, _, err := syscall.Recvfrom(fd, buf, 0)
	if err != nil {
		return nil, err
	}
	return buf[:n], nil
}

func (NetlinkTransport) SendDelete(req []byte, seq uint32) (Ack, error) {
	fd, err := openNetlinkSocket(3)
	if err != nil {
		return Ack{}, err
	}
	defer syscall.Close(fd)

	if err := sendNetlink(fd, req); err != nil {
		return Ack{}, fmt.Errorf("send delete request: %w", err)
	}
	for {
		data, err := recvDatagram(fd)
		if err != nil {
			return Ack{}, fmt.Errorf("receive delete ACK: %w", err)
		}
		msgs, err := parseNetlinkDatagram(data)
		if err != nil {
			return Ack{}, err
		}
		for _, m := range msgs {
			if m.seq != seq {
				return Ack{}, fmt.Errorf("unexpected netlink sequence %d, want %d", m.seq, seq)
			}
			switch m.typ {
			case nlmsgError:
				return ParseAckPayload(m.payload, seq)
			case nlmsgNoop:
				continue
			default:
				return Ack{}, fmt.Errorf("unexpected netlink reply type %d while waiting for ACK", m.typ)
			}
		}
	}
}

func (NetlinkTransport) DumpEntries(family uint8) ([]Identity, error) {
	const seq = uint32(1)
	req, err := BuildDumpRequest(family, seq)
	if err != nil {
		return nil, err
	}
	fd, err := openNetlinkSocket(3)
	if err != nil {
		return nil, err
	}
	defer syscall.Close(fd)

	if err := sendNetlink(fd, req); err != nil {
		return nil, fmt.Errorf("send dump request: %w", err)
	}

	var entries []Identity
	for {
		data, err := recvDatagram(fd)
		if err != nil {
			return nil, fmt.Errorf("receive dump reply: %w", err)
		}
		msgs, err := parseNetlinkDatagram(data)
		if err != nil {
			return nil, err
		}
		for _, m := range msgs {
			if m.seq != seq {
				return nil, fmt.Errorf("unexpected netlink sequence %d, want %d", m.seq, seq)
			}
			switch {
			case m.typ == nlmsgDone:
				return entries, nil
			case m.typ == nlmsgError:
				ack, err := ParseAckPayload(m.payload, seq)
				if err != nil {
					return nil, err
				}
				if !ack.Success {
					return nil, fmt.Errorf("dump failed: %d (%s)", ack.Errno, ack.Error)
				}
				continue
			case m.typ == uint16((nfnlSubsysCtnetlink<<8)|ipCtnlMsgCtNew):
				id, err := ParseEntryPayload(m.payload)
				if err != nil {
					return nil, fmt.Errorf("parse conntrack dump entry: %w", err)
				}
				entries = append(entries, id)
			default:
				return nil, fmt.Errorf("unexpected netlink reply type 0x%x during dump", m.typ)
			}
		}
	}
}
