//go:build !linux

package main

import "fmt"

func openTransport() (Transport, error) {
	return nil, fmt.Errorf("NETLINK_NETFILTER prototype is supported only on Linux")
}
