package ubus

import "fmt"

// AccessLevel — категория доступа метода по реестру №12 §6. Значение не
// используется для решения о доступе в E2 (решение принимает Authorizer по
// паре object/function); оно фиксирует структуру прав и проверяется тестами.
type AccessLevel int

const (
	AccessRead    AccessLevel = iota + 1 // есть во всех трёх группах ACL
	AccessControl                        // только control и admin
	AccessAdmin                          // только admin
)

func (a AccessLevel) String() string {
	switch a {
	case AccessRead:
		return "read"
	case AccessControl:
		return "control"
	case AccessAdmin:
		return "admin"
	default:
		return "unknown"
	}
}

// Arg — аргумент метода и его тип blobmsg (числовые id из blobmsg.h).
type Arg struct {
	Name string
	Type uint32
}

// Method — метод объекта: имя, аргументы, категория доступа.
type Method struct {
	Name   string
	Args   []Arg
	Access AccessLevel
}

// Object — ubus-объект с методами. Имена плоские, с точками.
type Object struct {
	Name    string
	Methods []Method
}

// FindMethod возвращает метод по имени.
func (o Object) FindMethod(name string) (Method, bool) {
	for _, m := range o.Methods {
		if m.Name == name {
			return m, true
		}
	}
	return Method{}, false
}

// signature собирает UBUS_ATTR_SIGNATURE так, как это делает libubus
// (ubus_push_object_type/ubus_push_method_data): таблица «метод → таблица
// {аргумент: int32(id типа)}».
func (o Object) signature() []byte {
	t := &msgTable{}
	for _, m := range o.Methods {
		mt := t.SetTable(m.Name)
		for _, a := range m.Args {
			mt.SetInt32(a.Name, int32(a.Type))
		}
	}
	return t.marshal()
}

// Registry возвращает реестр v1: ровно 13 объектов и 48 методов из №12 §6.
// Возвращается копия, чтобы вызывающий не мог изменить реестр.
func Registry() []Object {
	objects := registrySource()
	out := make([]Object, len(objects))
	for i, o := range objects {
		methods := make([]Method, len(o.Methods))
		for j, m := range o.Methods {
			args := make([]Arg, len(m.Args))
			copy(args, m.Args)
			methods[j] = Method{Name: m.Name, Args: args, Access: m.Access}
		}
		out[i] = Object{Name: o.Name, Methods: methods}
	}
	return out
}

// registrySource — единственное объявление реестра. Порядок объектов и методов
// совпадает с №12 §6; аргументы — с таблицами запросов №12 §3.
func registrySource() []Object {
	return []Object{
		{Name: "vpnmanager", Methods: []Method{
			{Name: "status", Access: AccessRead},
			{Name: "enable", Access: AccessControl, Args: []Arg{
				{Name: "server_id", Type: TypeString},
				{Name: "profile_id", Type: TypeString},
				{Name: "client_token", Type: TypeString},
			}},
			{Name: "disable", Access: AccessControl, Args: []Arg{
				{Name: "reason", Type: TypeString},
				{Name: "client_token", Type: TypeString},
			}},
			{Name: "reload", Access: AccessControl},
		}},
		{Name: "vpnmanager.config", Methods: []Method{
			{Name: "get", Access: AccessRead},
			{Name: "set", Access: AccessControl, Args: []Arg{
				{Name: "patch", Type: TypeTable},
				{Name: "expected_revision", Type: TypeInt32},
				{Name: "client_token", Type: TypeString},
			}},
			{Name: "validate", Access: AccessControl, Args: []Arg{
				{Name: "settings", Type: TypeTable},
			}},
			{Name: "apply", Access: AccessControl, Args: []Arg{
				{Name: "expected_revision", Type: TypeInt32},
				{Name: "client_token", Type: TypeString},
			}},
			{Name: "discard", Access: AccessControl, Args: []Arg{
				{Name: "expected_revision", Type: TypeInt32},
			}},
			{Name: "recover", Access: AccessAdmin},
		}},
		{Name: "vpnmanager.servers", Methods: []Method{
			{Name: "list", Access: AccessRead, Args: []Arg{
				{Name: "subscription_id", Type: TypeString},
				{Name: "offset", Type: TypeInt32},
				{Name: "limit", Type: TypeInt32},
			}},
			{Name: "get", Access: AccessRead, Args: []Arg{
				{Name: "id", Type: TypeString},
			}},
			{Name: "get_strategy", Access: AccessRead},
			{Name: "set_strategy", Access: AccessControl, Args: []Arg{
				{Name: "strategy", Type: TypeString},
				{Name: "client_token", Type: TypeString},
			}},
			{Name: "set_override", Access: AccessControl, Args: []Arg{
				{Name: "server_id", Type: TypeString},
				{Name: "client_token", Type: TypeString},
			}},
		}},
		{Name: "vpnmanager.subscriptions", Methods: []Method{
			{Name: "list", Access: AccessRead},
			{Name: "report", Access: AccessRead, Args: []Arg{
				{Name: "id", Type: TypeString},
			}},
			{Name: "get_autoupdate", Access: AccessRead},
			{Name: "add", Access: AccessControl, Args: []Arg{
				{Name: "url", Type: TypeString},
				{Name: "file", Type: TypeString},
				{Name: "json", Type: TypeString},
				{Name: "name", Type: TypeString},
				{Name: "restricted", Type: TypeBool},
				{Name: "client_token", Type: TypeString},
			}},
			{Name: "preview", Access: AccessControl, Args: []Arg{
				{Name: "url", Type: TypeString},
				{Name: "file", Type: TypeString},
				{Name: "json", Type: TypeString},
				{Name: "name", Type: TypeString},
				{Name: "restricted", Type: TypeBool},
			}},
			{Name: "confirm", Access: AccessControl, Args: []Arg{
				{Name: "preview_id", Type: TypeString},
				{Name: "allow_partial", Type: TypeBool},
			}},
			{Name: "cancel_preview", Access: AccessControl, Args: []Arg{
				{Name: "preview_id", Type: TypeString},
			}},
			{Name: "update", Access: AccessControl, Args: []Arg{
				{Name: "id", Type: TypeString},
				{Name: "client_token", Type: TypeString},
			}},
			{Name: "remove", Access: AccessControl, Args: []Arg{
				{Name: "id", Type: TypeString},
				{Name: "confirm", Type: TypeBool},
			}},
			{Name: "reorder", Access: AccessControl, Args: []Arg{
				{Name: "ids", Type: TypeArray},
			}},
			{Name: "set_autoupdate", Access: AccessControl, Args: []Arg{
				{Name: "enabled", Type: TypeBool},
				{Name: "interval_hours", Type: TypeInt32},
				{Name: "client_token", Type: TypeString},
			}},
		}},
		{Name: "vpnmanager.profiles", Methods: []Method{
			{Name: "list", Access: AccessRead},
			{Name: "get", Access: AccessRead, Args: []Arg{
				{Name: "id", Type: TypeString},
			}},
			{Name: "save", Access: AccessControl, Args: []Arg{
				{Name: "profile", Type: TypeTable},
				{Name: "expected_revision", Type: TypeInt32},
				{Name: "client_token", Type: TypeString},
			}},
			{Name: "remove", Access: AccessControl, Args: []Arg{
				{Name: "id", Type: TypeString},
				{Name: "confirm", Type: TypeBool},
			}},
			{Name: "assign", Access: AccessControl, Args: []Arg{
				{Name: "server_id", Type: TypeString},
				{Name: "profile_id", Type: TypeString},
			}},
			{Name: "apply", Access: AccessControl, Args: []Arg{
				{Name: "id", Type: TypeString},
				{Name: "expected_revision", Type: TypeInt32},
				{Name: "client_token", Type: TypeString},
			}},
			{Name: "preview", Access: AccessRead, Args: []Arg{
				{Name: "profile", Type: TypeTable},
			}},
			{Name: "happ_preview", Access: AccessRead, Args: []Arg{
				{Name: "link", Type: TypeString},
				{Name: "provider_json", Type: TypeString},
				{Name: "json", Type: TypeString},
				{Name: "route_order", Type: TypeString},
			}},
			{Name: "happ_import", Access: AccessControl, Args: []Arg{
				{Name: "link", Type: TypeString},
				{Name: "provider_json", Type: TypeString},
				{Name: "json", Type: TypeString},
				{Name: "route_order", Type: TypeString},
				{Name: "confirm_urls", Type: TypeBool},
			}},
			{Name: "geodata_list", Access: AccessRead},
			{Name: "geodata_updater_info", Access: AccessRead},
			{Name: "geodata_categories", Access: AccessRead, Args: []Arg{
				{Name: "kind", Type: TypeString},
				{Name: "query", Type: TypeString},
			}},
			{Name: "geodata_register_url", Access: AccessControl, Args: []Arg{
				{Name: "id", Type: TypeString},
				{Name: "name", Type: TypeString},
				{Name: "kind", Type: TypeString},
				{Name: "source_name", Type: TypeString},
				{Name: "source_url", Type: TypeString},
			}},
			{Name: "geodata_download", Access: AccessControl, Args: []Arg{
				{Name: "id", Type: TypeString},
			}},
			{Name: "geodata_delete", Access: AccessControl, Args: []Arg{
				{Name: "id", Type: TypeString},
				{Name: "confirm", Type: TypeBool},
			}},
			{Name: "geodata_upload_begin", Access: AccessControl, Args: []Arg{
				{Name: "kind", Type: TypeString},
				{Name: "name", Type: TypeString},
				{Name: "dataset_id", Type: TypeString},
				{Name: "origin", Type: TypeString},
				{Name: "filename", Type: TypeString},
				{Name: "total_bytes", Type: TypeInt32},
			}},
			{Name: "geodata_upload_chunk", Access: AccessControl, Args: []Arg{
				{Name: "upload_id", Type: TypeString},
				{Name: "offset", Type: TypeInt32},
				{Name: "data", Type: TypeString},
			}},
			{Name: "geodata_upload_finish", Access: AccessControl, Args: []Arg{
				{Name: "upload_id", Type: TypeString},
			}},
			{Name: "geodata_upload_cancel", Access: AccessControl, Args: []Arg{
				{Name: "upload_id", Type: TypeString},
			}},
		}},
		{Name: "vpnmanager.devices", Methods: []Method{
			{Name: "list", Access: AccessRead},
			{Name: "rename", Access: AccessControl, Args: []Arg{
				{Name: "mac", Type: TypeString},
				{Name: "label", Type: TypeString},
			}},
			{Name: "set_mode", Access: AccessControl, Args: []Arg{
				{Name: "mac", Type: TypeString},
				{Name: "mode", Type: TypeString},
			}},
			{Name: "delete", Access: AccessAdmin, Args: []Arg{
				{Name: "mac", Type: TypeString},
				{Name: "confirm", Type: TypeBool},
			}},
		}},
		{Name: "vpnmanager.policy", Methods: []Method{
			{Name: "status", Access: AccessRead},
			{Name: "set_udp", Access: AccessControl, Args: []Arg{
				{Name: "allowlist", Type: TypeArray},
			}},
			{Name: "remove", Access: AccessAdmin},
		}},
		{Name: "vpnmanager.maintenance", Methods: []Method{
			{Name: "status", Access: AccessRead},
			{Name: "enter", Access: AccessControl, Args: []Arg{
				{Name: "reason", Type: TypeString},
			}},
			{Name: "exit", Access: AccessControl, Args: []Arg{
				{Name: "force", Type: TypeBool},
			}},
		}},
		{Name: "vpnmanager.audit", Methods: []Method{
			{Name: "list", Access: AccessRead, Args: []Arg{
				{Name: "filter", Type: TypeTable},
				{Name: "period", Type: TypeString},
				{Name: "limit", Type: TypeInt32},
			}},
			{Name: "undo", Access: AccessControl, Args: []Arg{
				{Name: "entry_id", Type: TypeString},
				{Name: "client_token", Type: TypeString},
			}},
		}},
		{Name: "vpnmanager.logs", Methods: []Method{
			{Name: "list", Access: AccessRead},
			{Name: "tail", Access: AccessRead, Args: []Arg{
				{Name: "file", Type: TypeString},
				{Name: "lines", Type: TypeInt32},
			}},
			{Name: "get_rotation", Access: AccessRead},
		}},
		{Name: "vpnmanager.diagnostics", Methods: []Method{
			{Name: "report", Access: AccessRead, Args: []Arg{
				{Name: "kind", Type: TypeString},
			}},
			{Name: "listeners", Access: AccessRead},
		}},
		{Name: "vpnmanager.backup", Methods: []Method{
			{Name: "list", Access: AccessRead},
			{Name: "create", Access: AccessAdmin, Args: []Arg{
				{Name: "include_secrets", Type: TypeBool},
				{Name: "confirm", Type: TypeBool},
			}},
			{Name: "restore", Access: AccessAdmin, Args: []Arg{
				{Name: "path", Type: TypeString},
				{Name: "confirm", Type: TypeBool},
				{Name: "client_token", Type: TypeString},
			}},
		}},
		{Name: "vpnmanager.operation", Methods: []Method{
			{Name: "status", Access: AccessRead, Args: []Arg{
				{Name: "op_id", Type: TypeString},
			}},
			{Name: "cancel", Access: AccessControl, Args: []Arg{
				{Name: "op_id", Type: TypeString},
			}},
		}},
	}
}

// validateRegistry проверяет уникальность объектов, методов и аргументов и
// корректность типов. Ошибка означает расхождение с реестром №12 §6.
func validateRegistry(objects []Object) error {
	if len(objects) != 13 {
		return fmt.Errorf("registry must contain 13 objects, got %d", len(objects))
	}
	seenObj := make(map[string]bool, len(objects))
	for _, o := range objects {
		if o.Name == "" {
			return fmt.Errorf("object with empty name")
		}
		if seenObj[o.Name] {
			return fmt.Errorf("duplicate object %q", o.Name)
		}
		seenObj[o.Name] = true
		if len(o.Methods) == 0 {
			return fmt.Errorf("object %q has no methods", o.Name)
		}
		seenMethod := make(map[string]bool, len(o.Methods))
		for _, m := range o.Methods {
			if m.Name == "" {
				return fmt.Errorf("object %q has a method with empty name", o.Name)
			}
			if seenMethod[m.Name] {
				return fmt.Errorf("object %q has duplicate method %q", o.Name, m.Name)
			}
			seenMethod[m.Name] = true
			if m.Access < AccessRead || m.Access > AccessAdmin {
				return fmt.Errorf("method %s.%s has invalid access level %d", o.Name, m.Name, m.Access)
			}
			seenArg := make(map[string]bool, len(m.Args))
			for _, a := range m.Args {
				if a.Name == "" {
					return fmt.Errorf("method %s.%s has an argument with empty name", o.Name, m.Name)
				}
				if seenArg[a.Name] {
					return fmt.Errorf("method %s.%s has duplicate argument %q", o.Name, m.Name, a.Name)
				}
				seenArg[a.Name] = true
				if a.Type < TypeArray || a.Type > TypeDouble {
					return fmt.Errorf("method %s.%s argument %q has invalid type %d", o.Name, m.Name, a.Name, a.Type)
				}
			}
		}
	}
	return nil
}

// totalMethods — число методов реестра (для отчёта и тестов).
func totalMethods(objects []Object) int {
	n := 0
	for _, o := range objects {
		n += len(o.Methods)
	}
	return n
}
