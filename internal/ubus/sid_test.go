package ubus

import (
	"strings"
	"testing"
)

const validTestSID = "0123456789abcdef0123456789abcdef"

func TestValidSID(t *testing.T) {
	cases := []struct {
		sid  string
		want bool
	}{
		{validTestSID, true},
		{"00000000000000000000000000000000", true},
		{"", false},
		{"0123456789abcdef0123456789abcde", false},   // 31
		{"0123456789abcdef0123456789abcdef0", false}, // 33
		{strings.ToUpper(validTestSID), false},       // верхний регистр не принимается
		{"0123456789abcdef0123456789abcdeZ", false},
		{"0123456789abcdef0123456789abcde-", false},
		{"0123456789abcdef0123456789abcde ", false},
		{"0123456789abcdef0123456789abcde\u0000", false},
	}
	for _, tc := range cases {
		if got := ValidSID(tc.sid); got != tc.want {
			t.Fatalf("ValidSID(%q) = %t, want %t", tc.sid, got, tc.want)
		}
	}
}

func TestRedactSIDNeverReturnsFullValue(t *testing.T) {
	if got := RedactSID(validTestSID); got != "sid:01234567" {
		t.Fatalf("redacted = %q", got)
	}
	if strings.Contains(RedactSID(validTestSID), validTestSID) {
		t.Fatal("redacted value contains the full SID")
	}
	if got := RedactSID(""); got != "sid:<none>" {
		t.Fatalf("empty SID redacted = %q", got)
	}
	if got := RedactSID("not-a-sid"); got != "sid:<invalid>" {
		t.Fatalf("invalid SID redacted = %q", got)
	}
	if got := RedactSID("0123456789abcdef0123456789abcdeZ"); strings.Contains(got, "0123456789abcdef") {
		t.Fatalf("invalid SID leaked: %q", got)
	}
}
