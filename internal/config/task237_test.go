package config

import (
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

const task237SnapshotID = "lg-0123456789abcdef0123456789abcdef"

func task237SnapshotAndMarker(t *testing.T, id string) ([]byte, []byte) {
	t.Helper()
	now := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	snapBytes, snap, err := MarshalLastGoodSnapshot(id, "op-task237", Default(),
		[]byte(`{"inbounds":[],"outbounds":[]}`),
		SnapshotPolicy{Generation: 1, Mode: "capture"}, "", now)
	if err != nil {
		t.Fatalf("MarshalLastGoodSnapshot: %v", err)
	}
	markerBytes, _, err := MarshalConfirmedSnapshotMarker(snapBytes, snap, now, "op-task237")
	if err != nil {
		t.Fatalf("MarshalConfirmedSnapshotMarker: %v", err)
	}
	return snapBytes, markerBytes
}

type task237ErrorReader struct {
	memReader
	failName string
}

func (r task237ErrorReader) Read(name string) ([]byte, error) {
	if name == r.failName {
		return nil, vmerrors.New(vmerrors.CodeStorage, "mem.read", "io unavailable")
	}
	return r.memReader.Read(name)
}

func TestTask237SnapshotFileNameUsesOwnerPrefix(t *testing.T) {
	id := task237SnapshotID
	if got, want := SnapshotFileName(id), "last-good/ovpnmngr_lg-0123456789abcdef0123456789abcdef.json"; got != want {
		t.Fatalf("SnapshotFileName = %q, want %q", got, want)
	}
	if got, want := LegacySnapshotFileName(id), "last-good/lg-0123456789abcdef0123456789abcdef.json"; got != want {
		t.Fatalf("LegacySnapshotFileName = %q, want %q", got, want)
	}
}

func TestTask237ReadConfirmedSnapshotPrefersNewAndReadsLegacy(t *testing.T) {
	id := task237SnapshotID
	body, marker := task237SnapshotAndMarker(t, id)

	cases := []struct {
		name string
		read memReader
	}{
		{"new prefixed file", memReader{SnapshotFileName(id): body}},
		{"legacy file", memReader{LegacySnapshotFileName(id): body}},
		{"new preferred over legacy", memReader{
			SnapshotFileName(id):       body,
			LegacySnapshotFileName(id): []byte(`{"invalid":"legacy shadow"}`),
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snap, gotMarker, raw, err := ReadConfirmedSnapshot(tc.read, marker)
			if err != nil {
				t.Fatalf("ReadConfirmedSnapshot: %v", err)
			}
			if snap.SnapshotID != id || gotMarker.SnapshotID != id || string(raw) != string(body) {
				t.Fatalf("unexpected snapshot/marker result: snap=%q marker=%q", snap.SnapshotID, gotMarker.SnapshotID)
			}
		})
	}
}

func TestTask237ReadConfirmedSnapshotDoesNotFallbackFromInvalidNewFile(t *testing.T) {
	id := task237SnapshotID
	body, marker := task237SnapshotAndMarker(t, id)

	cases := []struct {
		name string
		read Reader
	}{
		{"corrupt prefixed file", memReader{
			SnapshotFileName(id):       []byte(`{"schema_version":`),
			LegacySnapshotFileName(id): body,
		}},
		{"hash-mismatched prefixed file", memReader{
			SnapshotFileName(id):       []byte(`{"schema_version":1}`),
			LegacySnapshotFileName(id): body,
		}},
		{"unreadable prefixed file", task237ErrorReader{
			memReader: memReader{LegacySnapshotFileName(id): body},
			failName:  SnapshotFileName(id),
		}},
		{"missing both files", memReader{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, _, err := ReadConfirmedSnapshot(tc.read, marker); err == nil {
				t.Fatal("expected an error, got a confirmed snapshot")
			}
		})
	}
}
