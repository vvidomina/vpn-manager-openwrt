package ubus

import (
	"context"
	"testing"
	"time"
)

func TestDenyAuthorizerNeverAllows(t *testing.T) {
	d := DenyAuthorizer{}
	cases := []struct {
		sid    string
		object string
		method string
	}{
		{validTestSID, "vpnmanager", "status"},
		{"", "vpnmanager", "status"},
		{"garbage", "vpnmanager", "status"},
		{"00000000000000000000000000000000", "vpnmanager", "status"},
		{validTestSID, "vpnmanager.backup", "restore"},
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	for _, tc := range cases {
		decision := d.Authorize(ctx, tc.sid, tc.object, tc.method)
		if decision.Kind == DecisionAllow {
			t.Fatalf("DenyAuthorizer allowed %s.%s", tc.object, tc.method)
		}
		if decision.Reason != ReasonE2Stub {
			t.Fatalf("reason = %q, want %q", decision.Reason, ReasonE2Stub)
		}
	}
}

func TestAuthorizerFuncAdapter(t *testing.T) {
	var gotSID, gotObject, gotMethod string
	a := AuthorizerFunc(func(_ context.Context, sid, object, method string) Decision {
		gotSID, gotObject, gotMethod = sid, object, method
		return AllowDecision()
	})
	d := a.Authorize(context.Background(), validTestSID, "vpnmanager", "status")
	if d.Kind != DecisionAllow {
		t.Fatalf("decision = %v", d.Kind)
	}
	if gotSID != validTestSID || gotObject != "vpnmanager" || gotMethod != "status" {
		t.Fatalf("authorizer arguments = %q/%q/%q", gotSID, gotObject, gotMethod)
	}
}
