package ubus

import "testing"

// expectedMethods зафиксирован вручную по №12 §6 (матрица прав) и №12 §3
// (таблицы методов). Это независимая копия ожиданий, а не вывод из registry.go.
var expectedMethods = map[string][]string{
	"vpnmanager":               {"status", "enable", "disable", "reload"},
	"vpnmanager.config":        {"get", "set", "validate", "apply", "discard", "recover"},
	"vpnmanager.servers":       {"list", "get", "get_strategy", "set_strategy", "set_override"},
	"vpnmanager.subscriptions": {"list", "report", "get_autoupdate", "add", "preview", "confirm", "cancel_preview", "update", "remove", "reorder", "set_autoupdate"},
	"vpnmanager.profiles": {"list", "get", "save", "remove", "assign", "apply", "preview", "happ_preview", "happ_import",
		"geodata_list", "geodata_updater_info", "geodata_categories", "geodata_register_url", "geodata_download", "geodata_delete",
		"geodata_upload_begin", "geodata_upload_chunk", "geodata_upload_finish", "geodata_upload_cancel"},
	"vpnmanager.devices":     {"list", "rename", "set_mode", "delete"},
	"vpnmanager.policy":      {"status", "set_udp", "remove"},
	"vpnmanager.maintenance": {"status", "enter", "exit"},
	"vpnmanager.audit":       {"list", "undo"},
	"vpnmanager.logs":        {"list", "tail", "get_rotation"},
	"vpnmanager.diagnostics": {"report", "listeners"},
	"vpnmanager.backup":      {"list", "create", "restore"},
	"vpnmanager.operation":   {"status", "cancel"},
}

func TestRegistryObjectAndMethodSet(t *testing.T) {
	objects := Registry()
	if len(objects) != 13 {
		t.Fatalf("objects = %d, want 13", len(objects))
	}
	if len(expectedMethods) != len(objects) {
		t.Fatalf("expected table has %d objects", len(expectedMethods))
	}
	for _, obj := range objects {
		want, ok := expectedMethods[obj.Name]
		if !ok {
			t.Fatalf("unexpected object %q", obj.Name)
		}
		if len(obj.Methods) != len(want) {
			t.Fatalf("%s: methods = %d, want %d", obj.Name, len(obj.Methods), len(want))
		}
		for i, name := range want {
			if obj.Methods[i].Name != name {
				t.Fatalf("%s: method[%d] = %q, want %q", obj.Name, i, obj.Methods[i].Name, name)
			}
		}
	}
	if got := totalMethods(objects); got != 67 {
		t.Fatalf("total methods = %d, want 67", got)
	}
}

func TestRegistryAccessSplit(t *testing.T) {
	var read, control, admin int
	for _, obj := range Registry() {
		for _, m := range obj.Methods {
			switch m.Access {
			case AccessRead:
				read++
			case AccessControl:
				control++
			case AccessAdmin:
				admin++
			default:
				t.Fatalf("%s.%s: unknown access %d", obj.Name, m.Name, m.Access)
			}
		}
	}
	// Matrix 12 section 6: 21 read, 27 control, 5 admin (delete, create,
	// restore, policy.remove, config.recover).
	if read != 26 || control != 36 || admin != 5 {
		t.Fatalf("access split = %d/%d/%d, want 26/36/5", read, control, admin)
	}
}

func TestRegistryAdminOnlyMethods(t *testing.T) {
	want := map[string]bool{
		"vpnmanager.devices.delete": true,
		"vpnmanager.backup.create":  true,
		"vpnmanager.backup.restore": true,
		"vpnmanager.policy.remove":  true,
		"vpnmanager.config.recover": true,
	}
	got := make(map[string]bool)
	for _, obj := range Registry() {
		for _, m := range obj.Methods {
			if m.Access == AccessAdmin {
				got[obj.Name+"."+m.Name] = true
			}
		}
	}
	if len(got) != len(want) {
		t.Fatalf("admin methods = %v", got)
	}
	for k := range want {
		if !got[k] {
			t.Fatalf("admin method %s is missing", k)
		}
	}
}

func TestRegistrySignatures(t *testing.T) {
	byName := map[string]Object{}
	for _, obj := range Registry() {
		byName[obj.Name] = obj
	}

	// Выборочная сверка аргументов с №12 §3.
	cases := []struct {
		object string
		method string
		args   []Arg
	}{
		{"vpnmanager", "status", nil},
		{"vpnmanager.config", "set", []Arg{
			{"patch", TypeTable}, {"expected_revision", TypeInt32}, {"client_token", TypeString},
		}},
		{"vpnmanager.subscriptions", "add", []Arg{
			{"url", TypeString}, {"file", TypeString}, {"json", TypeString}, {"name", TypeString},
			{"restricted", TypeBool}, {"client_token", TypeString},
		}},
		{"vpnmanager.devices", "rename", []Arg{{"mac", TypeString}, {"label", TypeString}}},
		{"vpnmanager.devices", "delete", []Arg{{"mac", TypeString}, {"confirm", TypeBool}}},
		{"vpnmanager.policy", "set_udp", []Arg{{"allowlist", TypeArray}}},
		{"vpnmanager.logs", "tail", []Arg{{"file", TypeString}, {"lines", TypeInt32}}},
		{"vpnmanager.operation", "cancel", []Arg{{"op_id", TypeString}}},
	}
	for _, tc := range cases {
		obj, ok := byName[tc.object]
		if !ok {
			t.Fatalf("object %s is missing", tc.object)
		}
		m, ok := obj.FindMethod(tc.method)
		if !ok {
			t.Fatalf("%s.%s is missing", tc.object, tc.method)
		}
		if len(m.Args) != len(tc.args) {
			t.Fatalf("%s.%s: args = %d, want %d", tc.object, tc.method, len(m.Args), len(tc.args))
		}
		for i, a := range tc.args {
			if m.Args[i] != a {
				t.Fatalf("%s.%s: arg[%d] = %+v, want %+v", tc.object, tc.method, i, m.Args[i], a)
			}
		}
	}
}

func TestRegistryIsACopy(t *testing.T) {
	first := Registry()
	first[0].Name = "mutated"
	first[0].Methods[0].Name = "mutated"
	second := Registry()
	if second[0].Name != "vpnmanager" || second[0].Methods[0].Name != "status" {
		t.Fatal("Registry() exposes its internal storage")
	}
}

func TestRegistryContainsNoExcludedObjects(t *testing.T) {
	for _, obj := range Registry() {
		switch obj.Name {
		case "vpnmanager.dns", "vpnmanager.blocklists", "vpnmanager.ipv6":
			t.Fatalf("excluded object %q must not be registered", obj.Name)
		}
	}
}

func TestValidateRegistryRejectsBrokenInput(t *testing.T) {
	good := Registry()
	if err := validateRegistry(good); err != nil {
		t.Fatalf("valid registry rejected: %v", err)
	}

	broken := Registry()
	broken[0].Name = broken[1].Name
	if err := validateRegistry(broken); err == nil {
		t.Fatal("duplicate object accepted")
	}

	broken = Registry()
	broken[0].Methods = append(broken[0].Methods, broken[0].Methods[0])
	if err := validateRegistry(broken); err == nil {
		t.Fatal("duplicate method accepted")
	}

	broken = Registry()
	broken[0].Methods[0].Args = []Arg{{Name: "a", Type: TypeString}, {Name: "a", Type: TypeString}}
	if err := validateRegistry(broken); err == nil {
		t.Fatal("duplicate argument accepted")
	}

	broken = Registry()
	broken[0].Methods[0].Args = []Arg{{Name: "a", Type: 99}}
	if err := validateRegistry(broken); err == nil {
		t.Fatal("invalid argument type accepted")
	}

	broken = Registry()[:12]
	if err := validateRegistry(broken); err == nil {
		t.Fatal("12 objects accepted")
	}
}

func TestSignatureMatchesDeclaredArgs(t *testing.T) {
	obj, _ := Registry()[0].FindMethod("enable")
	if len(obj.Args) != 3 {
		t.Fatalf("enable args = %d", len(obj.Args))
	}
	sig := Object{Name: "vpnmanager", Methods: []Method{obj}}.signature()
	parsed, err := parseMsgTable(sig)
	if err != nil {
		t.Fatalf("signature is not a valid blobmsg table: %v", err)
	}
	enable, ok := parsed["enable"]
	if !ok || enable.typ != TypeTable {
		t.Fatalf("signature has no enable table: %#v", parsed)
	}
	for _, a := range obj.Args {
		v, ok := enable.table[a.Name]
		if !ok {
			t.Fatalf("signature has no argument %q", a.Name)
		}
		if got, ok := v.int32Value(); !ok || uint32(got) != a.Type {
			t.Fatalf("signature %q = %d ok=%t, want %d", a.Name, got, ok, a.Type)
		}
	}
}
