package main

import (
	"errors"
	"fmt"
)

// Transport is the small netlink boundary used by the client. The real
// implementation is Linux NETLINK_NETFILTER; tests use a fake.
type Transport interface {
	DumpEntries(family uint8) ([]Identity, error)
	SendDelete(req []byte, seq uint32) (Ack, error)
}

// RefusalError means the prototype refused to construct or send a request.
type RefusalError struct {
	Err error
}

func (e *RefusalError) Error() string { return e.Err.Error() }
func (e *RefusalError) Unwrap() error { return e.Err }

// Ack is the kernel netlink ACK result for one delete request.
type Ack struct {
	Seq     uint32 `json:"seq"`
	Success bool   `json:"success"`
	Errno   int32  `json:"errno"`
	Error   string `json:"error,omitempty"`
}

// ReadBack records the post-delete dump state.
type ReadBack struct {
	TotalEntries int      `json:"total_entries"`
	ExactPresent bool     `json:"exact_present"`
	TuplePresent bool     `json:"tuple_present"`
	MatchingIDs  []uint32 `json:"matching_ids,omitempty"`
}

// DeleteReport is the complete result of one targeted delete operation.
type DeleteReport struct {
	DryRun   bool      `json:"dry_run"`
	Applied  bool      `json:"applied"`
	Identity Identity  `json:"identity"`
	Ack      *Ack      `json:"ack,omitempty"`
	ReadBack *ReadBack `json:"read_back,omitempty"`
	Outcome  string    `json:"outcome"`
	Error    string    `json:"error,omitempty"`
}

// Client owns the delete workflow and read-back verification.
type Client struct {
	Transport Transport
}

func evaluateReadBack(target Identity, entries []Identity) ReadBack {
	rb := ReadBack{TotalEntries: len(entries)}
	for _, e := range entries {
		if exactIdentity(target, e) {
			rb.ExactPresent = true
		}
		if sameOrigTupleZone(target, e) {
			rb.TuplePresent = true
			if e.IDPresent {
				rb.MatchingIDs = append(rb.MatchingIDs, e.ID)
			}
		}
	}
	return rb
}

// Delete validates the identity before any socket operation. Without apply it
// is a strict dry-run and sends nothing.
func (c *Client) Delete(id Identity, apply bool) (DeleteReport, error) {
	rep := DeleteReport{Identity: id, DryRun: !apply}
	if err := ValidateIdentity(id); err != nil {
		return DeleteReport{}, &RefusalError{Err: err}
	}
	if !apply {
		rep.Outcome = "dry-run"
		return rep, nil
	}
	if c.Transport == nil {
		return DeleteReport{}, errors.New("no netlink transport configured")
	}

	req, err := BuildDeleteRequest(id, 1)
	if err != nil {
		return DeleteReport{}, &RefusalError{Err: err}
	}
	rep.Applied = true

	ack, sendErr := c.Transport.SendDelete(req, 1)
	if sendErr != nil {
		rep.Error = fmt.Sprintf("delete request transport error: %v", sendErr)
		entries, dumpErr := c.Transport.DumpEntries(afInet)
		if dumpErr != nil {
			rep.Error += fmt.Sprintf("; read-back dump failed: %v", dumpErr)
		} else {
			rb := evaluateReadBack(id, entries)
			rep.ReadBack = &rb
		}
		rep.Outcome = "transport-error"
		return rep, nil
	}
	rep.Ack = &ack

	entries, dumpErr := c.Transport.DumpEntries(afInet)
	if dumpErr != nil {
		rep.Error = fmt.Sprintf("read-back dump failed: %v", dumpErr)
		rep.Outcome = "readback-error"
		return rep, nil
	}
	rb := evaluateReadBack(id, entries)
	rep.ReadBack = &rb

	if !ack.Success {
		rep.Outcome = "ack-error"
		return rep, nil
	}
	if rb.ExactPresent {
		rep.Outcome = "verification-failed"
		rep.Error = "kernel ACK reported success, but read-back still finds the exact identity"
		return rep, nil
	}
	rep.Outcome = "deleted"
	return rep, nil
}

// Dump reads conntrack entries. It is read-only.
func (c *Client) Dump(family uint8) ([]Identity, error) {
	if family != afInet {
		return nil, &RefusalError{Err: fmt.Errorf("unsupported address family %d: only IPv4 (2) is supported", family)}
	}
	if c.Transport == nil {
		return nil, errors.New("no netlink transport configured")
	}
	return c.Transport.DumpEntries(family)
}
