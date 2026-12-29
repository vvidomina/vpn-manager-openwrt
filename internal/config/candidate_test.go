package config

import (
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func TestCandidateMarshalParseRoundTrip(t *testing.T) {
	cfg := Default()
	cfg.DirectOnFail = false
	cfg.UDP.Allowlist = []PortRange{{From: 443, To: 443}}
	body, err := MarshalCandidate(cfg)
	if err != nil {
		t.Fatalf("MarshalCandidate: %v", err)
	}
	back, err := ParseCandidate(body)
	if err != nil {
		t.Fatalf("ParseCandidate: %v", err)
	}
	if back.DirectOnFail || len(back.UDP.Allowlist) != 1 || back.SchemaVersion != SchemaVersion {
		t.Fatalf("round trip mismatch: %+v", back)
	}
	again, err := MarshalCandidate(back)
	if err != nil || string(again) != string(body) {
		t.Fatalf("serialization is not deterministic: %v", err)
	}
}

func TestCandidateParseRejectsInvalidDocuments(t *testing.T) {
	validSettings := `{"schema_version":1,"intent":"disabled"}`
	cases := map[string]string{
		"empty":              ``,
		"broken json":        `{"schema_version":`,
		"missing schema":     `{"settings":` + validSettings + `}`,
		"unsupported schema": `{"schema_version":2,"settings":` + validSettings + `}`,
		"unknown envelope":   `{"schema_version":1,"settings":` + validSettings + `,"extra":true}`,
		"missing settings":   `{"schema_version":1}`,
		"invalid settings":   `{"schema_version":1,"settings":{"schema_version":2}}`,
		"unknown setting":    `{"schema_version":1,"settings":{"schema_version":1,"monitor":{}}}`,
		"oversize candidate": `{"schema_version":1,"settings":` + validSettings + `,"pad":"` + strings.Repeat("x", MaxCandidateBytes) + `"}`,
		"second json value":  `{"schema_version":1,"settings":` + validSettings + `}{"schema_version":1}`,
		"trailing bytes":     `{"schema_version":1,"settings":` + validSettings + `} trailing`,
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseCandidate([]byte(in)); err == nil {
				t.Fatal("expected an error")
			} else if vmerrors.CodeOf(err) != vmerrors.CodeValidation {
				t.Fatalf("code = %q, want VM_ERR_VALIDATION (%v)", vmerrors.CodeOf(err), err)
			}
		})
	}
}

func TestConfirmedMarkerRoundTripAndRejection(t *testing.T) {
	body, err := MarshalConfirmedMarker(42)
	if err != nil {
		t.Fatalf("MarshalConfirmedMarker: %v", err)
	}
	rev, err := ParseConfirmedMarker(body)
	if err != nil || rev != 42 {
		t.Fatalf("ParseConfirmedMarker = %d, %v", rev, err)
	}
	if _, err := MarshalConfirmedMarker(-1); err == nil {
		t.Fatal("negative revision accepted")
	}
	bad := map[string]string{
		"empty":              ``,
		"broken json":        `{"schema_version":`,
		"unsupported schema": `{"schema_version":2,"state":"confirmed","revision":1}`,
		"wrong state":        `{"schema_version":1,"state":"unknown","revision":1}`,
		"negative revision":  `{"schema_version":1,"state":"confirmed","revision":-1}`,
		"unknown field":      `{"schema_version":1,"state":"confirmed","revision":1,"extra":true}`,
		"missing schema":     `{"state":"confirmed","revision":1}`,
		"missing state":      `{"schema_version":1,"revision":1}`,
		"missing revision":   `{"schema_version":1,"state":"confirmed"}`,
		"null revision":      `{"schema_version":1,"state":"confirmed","revision":null}`,
		"second json value":  `{"schema_version":1,"state":"confirmed","revision":1}{"schema_version":1,"state":"confirmed","revision":1}`,
		"trailing bytes":     `{"schema_version":1,"state":"confirmed","revision":1} trailing`,
		"oversize confirmed": `{"schema_version":1,"state":"confirmed","revision":1,"pad":"` + strings.Repeat("x", 5000) + `"}`,
	}
	for name, in := range bad {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseConfirmedMarker([]byte(in)); err == nil {
				t.Fatal("expected an error")
			} else if vmerrors.CodeOf(err) != vmerrors.CodeValidation {
				t.Fatalf("code = %q, want VM_ERR_VALIDATION (%v)", vmerrors.CodeOf(err), err)
			}
		})
	}
	// Whitespace after the single JSON value is not trailing data.
	if rev, err := ParseConfirmedMarker([]byte(" {\"schema_version\":1,\"state\":\"confirmed\",\"revision\":7}\n\t ")); err != nil || rev != 7 {
		t.Fatalf("marker with whitespace = %d, %v", rev, err)
	}
}
