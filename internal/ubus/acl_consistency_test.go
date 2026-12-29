package ubus

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type aclGroup struct {
	Description string `json:"description"`
	Read        struct {
		Ubus map[string][]string `json:"ubus"`
	} `json:"read"`
	Write *struct {
		Ubus map[string][]string `json:"ubus"`
	} `json:"write"`
}

func loadACLJSON(t *testing.T) map[string]aclGroup {
	t.Helper()
	path := filepath.Join("..", "..", "luci", "acl.d", "luci-app-vpnmanager.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read ACL JSON: %v", err)
	}
	var groups map[string]aclGroup
	if err := json.Unmarshal(data, &groups); err != nil {
		t.Fatalf("parse ACL JSON: %v", err)
	}
	return groups
}

func containsString(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

func TestACLConsistencyForConfigCandidateMethods(t *testing.T) {
	groups := loadACLJSON(t)
	readGroup := groups["luci-app-vpnmanager"]
	controlGroup := groups["luci-app-vpnmanager-control"]
	adminGroup := groups["luci-app-vpnmanager-admin"]

	// config.get stays readable in every group.
	for name, group := range map[string]aclGroup{
		"luci-app-vpnmanager":         readGroup,
		"luci-app-vpnmanager-control": controlGroup,
		"luci-app-vpnmanager-admin":   adminGroup,
	} {
		if !containsString(group.Read.Ubus["vpnmanager.config"], "get") {
			t.Fatalf("%s does not grant vpnmanager.config.get read access", name)
		}
	}
	// Candidate mutation stays control-only; admin/read gain no config write.
	if controlGroup.Write == nil {
		t.Fatal("control group has no write section")
	}
	for _, method := range []string{"set", "apply", "discard", "validate"} {
		if !containsString(controlGroup.Write.Ubus["vpnmanager.config"], method) {
			t.Fatalf("control group does not grant vpnmanager.config.%s", method)
		}
	}
	if readGroup.Write != nil && len(readGroup.Write.Ubus["vpnmanager.config"]) > 0 {
		t.Fatal("read group must not grant config mutation")
	}
	if adminGroup.Write != nil {
		for _, method := range []string{"set", "apply", "discard", "validate"} {
			if containsString(adminGroup.Write.Ubus["vpnmanager.config"], method) {
				t.Fatalf("admin group must not grant config mutation %s", method)
			}
		}
	}
	// Explicit transaction recovery is admin-only and does not broaden the
	// control or read groups.
	if adminGroup.Write == nil || !containsString(adminGroup.Write.Ubus["vpnmanager.config"], "recover") {
		t.Fatal("admin group does not grant vpnmanager.config.recover")
	}
	for name, group := range map[string]aclGroup{
		"luci-app-vpnmanager":         readGroup,
		"luci-app-vpnmanager-control": controlGroup,
	} {
		if group.Write != nil && containsString(group.Write.Ubus["vpnmanager.config"], "recover") {
			t.Fatalf("%s must not grant vpnmanager.config.recover", name)
		}
	}

	// Registry access levels agree with the ACL classification.
	want := map[string]AccessLevel{
		"get": AccessRead, "set": AccessControl, "validate": AccessControl,
		"apply": AccessControl, "discard": AccessControl, "recover": AccessAdmin,
	}
	for _, obj := range Registry() {
		if obj.Name != "vpnmanager.config" {
			continue
		}
		for _, m := range obj.Methods {
			if level, ok := want[m.Name]; !ok || m.Access != level {
				t.Fatalf("registry access for vpnmanager.config.%s = %v, want %v", m.Name, m.Access, level)
			}
		}
	}
}

func TestACLConsistencyForPolicyRemove(t *testing.T) {
	groups := loadACLJSON(t)

	var readGroup, controlGroup, adminGroup string
	for name := range groups {
		switch {
		case name == "luci-app-vpnmanager":
			readGroup = name
		case name == "luci-app-vpnmanager-control":
			controlGroup = name
		case name == "luci-app-vpnmanager-admin":
			adminGroup = name
		}
	}
	if readGroup == "" || controlGroup == "" || adminGroup == "" {
		t.Fatal("expected read, control and admin ACL groups")
	}

	// vpnmanager.policy.status must remain readable by all three ACL groups.
	for _, name := range []string{readGroup, controlGroup, adminGroup} {
		if !containsString(groups[name].Read.Ubus["vpnmanager.policy"], "status") {
			t.Fatalf("%s does not grant read access to vpnmanager.policy status", name)
		}
	}

	// Only the admin group may write vpnmanager.policy.remove.
	if !containsString(groups[adminGroup].Write.Ubus["vpnmanager.policy"], "remove") {
		t.Fatal("admin group does not grant vpnmanager.policy.remove")
	}
	for _, name := range []string{readGroup, controlGroup} {
		if groups[name].Write != nil && containsString(groups[name].Write.Ubus["vpnmanager.policy"], "remove") {
			t.Fatalf("%s incorrectly grants vpnmanager.policy.remove", name)
		}
	}
	for name, group := range groups {
		if name == adminGroup || group.Write == nil {
			continue
		}
		if containsString(group.Write.Ubus["vpnmanager.policy"], "remove") {
			t.Fatalf("%s grants vpnmanager.policy.remove", name)
		}
	}

	// The registry must classify the same method as AccessAdmin.
	found := false
	for _, obj := range Registry() {
		if obj.Name != "vpnmanager.policy" {
			continue
		}
		for _, m := range obj.Methods {
			if m.Name == "remove" {
				if m.Access != AccessAdmin {
					t.Fatalf("registry classifies vpnmanager.policy.remove as %d, want AccessAdmin", m.Access)
				}
				found = true
			}
		}
	}
	if !found {
		t.Fatal("vpnmanager.policy.remove is missing from the registry")
	}
}
