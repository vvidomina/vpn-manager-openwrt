package ubus

import (
	"encoding/binary"
	"math"
)

// msgValue — разобранное значение blobmsg. Для TABLE и ARRAY значения
// разбираются рекурсивно с ограничением MaxBlobDepth.
type msgValue struct {
	typ  uint32
	name string
	data []byte

	table map[string]msgValue
	array []msgValue
}

// parseMsgTable разбирает payload таблицы blobmsg (UBUS_ATTR_DATA, вложенные
// таблицы, сигнатуры). Имена обязательны: ubusd вызывает
// blobmsg_check_attr(pos, true) для сигнатуры и отвергает пустые имена.
func parseMsgTable(data []byte) (map[string]msgValue, error) {
	return parseMsgTableDepth(data, 0)
}

func parseMsgTableDepth(data []byte, depth int) (map[string]msgValue, error) {
	if depth > MaxBlobDepth {
		return nil, malformed("blobmsg nesting deeper than %d", MaxBlobDepth)
	}
	attrs, err := parseBlobAttrList(data)
	if err != nil {
		return nil, err
	}
	out := make(map[string]msgValue, len(attrs))
	for _, a := range attrs {
		name, typ, payload, err := parseBlobmsgHeader(a)
		if err != nil {
			return nil, err
		}
		if name == "" {
			return nil, malformed("table attribute without a name")
		}
		if _, dup := out[name]; dup {
			return nil, malformed("duplicate attribute %q", name)
		}
		v, err := buildValue(name, typ, payload, depth)
		if err != nil {
			return nil, err
		}
		out[name] = v
	}
	return out, nil
}

// parseMsgArray разбирает payload массива blobmsg.
func parseMsgArray(data []byte) ([]msgValue, error) {
	return parseMsgArrayDepth(data, 0)
}

func parseMsgArrayDepth(data []byte, depth int) ([]msgValue, error) {
	if depth > MaxBlobDepth {
		return nil, malformed("blobmsg nesting deeper than %d", MaxBlobDepth)
	}
	attrs, err := parseBlobAttrList(data)
	if err != nil {
		return nil, err
	}
	out := make([]msgValue, 0, len(attrs))
	for _, a := range attrs {
		name, typ, payload, err := parseBlobmsgHeader(a)
		if err != nil {
			return nil, err
		}
		v, err := buildValue(name, typ, payload, depth)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func buildValue(name string, typ uint32, payload []byte, depth int) (msgValue, error) {
	v := msgValue{typ: typ, name: name, data: payload}
	switch typ {
	case TypeTable:
		tbl, err := parseMsgTableDepth(payload, depth+1)
		if err != nil {
			return msgValue{}, err
		}
		v.table = tbl
	case TypeArray:
		arr, err := parseMsgArrayDepth(payload, depth+1)
		if err != nil {
			return msgValue{}, err
		}
		v.array = arr
	case TypeString:
		if err := checkString(payload); err != nil {
			return msgValue{}, err
		}
	case TypeInt64, TypeDouble:
		if len(payload) != 8 {
			return msgValue{}, malformed("type %d needs 8 bytes, got %d", typ, len(payload))
		}
	case TypeInt32:
		if len(payload) != 4 {
			return msgValue{}, malformed("type %d needs 4 bytes, got %d", typ, len(payload))
		}
	case TypeInt16:
		if len(payload) != 2 {
			return msgValue{}, malformed("type %d needs 2 bytes, got %d", typ, len(payload))
		}
	case TypeInt8:
		if len(payload) != 1 {
			return msgValue{}, malformed("type %d needs 1 byte, got %d", typ, len(payload))
		}
	case TypeUnspec:
		// бинарные данные без интерпретации
	default:
		return msgValue{}, malformed("unsupported blobmsg type %d", typ)
	}
	return v, nil
}

// checkString повторяет ограничения blob_check_type для BLOB_ATTR_STRING:
// значение непустое, завершается NUL. Встроенные NUL отвергаются: строка
// приложения не должна обрезаться на первом нуле.
func checkString(payload []byte) error {
	if len(payload) == 0 {
		return malformed("empty string value")
	}
	if len(payload) > MaxValueLen {
		return malformed("string value longer than %d bytes", MaxValueLen)
	}
	if payload[len(payload)-1] != 0 {
		return malformed("string value is not NUL-terminated")
	}
	for i := 0; i < len(payload)-1; i++ {
		if payload[i] == 0 {
			return malformed("string value contains an embedded NUL")
		}
	}
	return nil
}

func (v msgValue) string() (string, bool) {
	if v.typ != TypeString {
		return "", false
	}
	return string(v.data[:len(v.data)-1]), true
}

func (v msgValue) boolValue() (bool, bool) {
	if v.typ != TypeBool || len(v.data) != 1 {
		return false, false
	}
	return v.data[0] != 0, true
}

func (v msgValue) int32Value() (int32, bool) {
	if v.typ != TypeInt32 || len(v.data) != 4 {
		return 0, false
	}
	return int32(binary.BigEndian.Uint32(v.data)), true
}

func (v msgValue) int64Value() (int64, bool) {
	if v.typ != TypeInt64 || len(v.data) != 8 {
		return 0, false
	}
	return int64(binary.BigEndian.Uint64(v.data)), true
}

// matchesType сообщает, совпадает ли фактический тип значения с ожидаемым по
// сигнатуре метода. INT8 и BOOL — один и тот же тип (BLOBMSG_TYPE_BOOL).
func (v msgValue) matchesType(want uint32) bool {
	return v.typ == want
}

// msgTable — построитель таблицы blobmsg для исходящих сообщений.
type msgTable struct {
	entries []msgEntry
}

type msgEntry struct {
	name    string
	typ     uint32
	payload []byte
	nested  *msgTable
	array   *msgArray
}

type msgArray struct {
	values []msgValueBuilder
}

type msgValueBuilder struct {
	typ     uint32
	payload []byte
	nested  *msgTable
	array   *msgArray
}

func (t *msgTable) SetString(name, value string) {
	t.entries = append(t.entries, msgEntry{name: name, typ: TypeString, payload: append([]byte(value), 0)})
}

func (t *msgTable) SetBool(name string, value bool) {
	b := byte(0)
	if value {
		b = 1
	}
	t.entries = append(t.entries, msgEntry{name: name, typ: TypeBool, payload: []byte{b}})
}

func (t *msgTable) SetInt32(name string, value int32) {
	buf := make([]byte, 4)
	binary.BigEndian.PutUint32(buf, uint32(value))
	t.entries = append(t.entries, msgEntry{name: name, typ: TypeInt32, payload: buf})
}

func (t *msgTable) SetInt64(name string, value int64) {
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, uint64(value))
	t.entries = append(t.entries, msgEntry{name: name, typ: TypeInt64, payload: buf})
}

func (t *msgTable) SetDouble(name string, value float64) {
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, math.Float64bits(value))
	t.entries = append(t.entries, msgEntry{name: name, typ: TypeDouble, payload: buf})
}

func (t *msgTable) SetTable(name string) *msgTable {
	nested := &msgTable{}
	t.entries = append(t.entries, msgEntry{name: name, typ: TypeTable, nested: nested})
	return nested
}

func (t *msgTable) SetArray(name string) *msgArray {
	arr := &msgArray{}
	t.entries = append(t.entries, msgEntry{name: name, typ: TypeArray, array: arr})
	return arr
}

func (a *msgArray) AddString(value string) {
	a.values = append(a.values, msgValueBuilder{typ: TypeString, payload: append([]byte(value), 0)})
}

func (a *msgArray) AddInt32(value int32) {
	buf := make([]byte, 4)
	binary.BigEndian.PutUint32(buf, uint32(value))
	a.values = append(a.values, msgValueBuilder{typ: TypeInt32, payload: buf})
}

func (a *msgArray) AddTable() *msgTable {
	nested := &msgTable{}
	a.values = append(a.values, msgValueBuilder{typ: TypeTable, nested: nested})
	return nested
}

// marshal собирает payload таблицы: последовательность выровненных атрибутов.
func (t *msgTable) marshal() []byte {
	var out []byte
	for _, e := range t.entries {
		if len(e.name) > MaxNameLen {
			continue
		}
		var payload []byte
		switch {
		case e.nested != nil:
			payload = e.nested.marshal()
		case e.array != nil:
			payload = e.array.marshal()
		default:
			payload = e.payload
		}
		out = append(out, encodeBlobmsgAttr(e.name, e.typ, payload)...)
	}
	return out
}

func (a *msgArray) marshal() []byte {
	var out []byte
	for _, v := range a.values {
		var payload []byte
		switch {
		case v.nested != nil:
			payload = v.nested.marshal()
		case v.array != nil:
			payload = v.array.marshal()
		default:
			payload = v.payload
		}
		// Элементы массива именуются пустой строкой: blobmsg_new(name="")
		// даёт namelen 0 и hdrlen 4.
		out = append(out, encodeBlobmsgAttr("", v.typ, payload)...)
	}
	return out
}

// errorTable строит прикладной ответ об ошибке по контракту №12 §1:
// {code, message}. Поле message не содержит SID и деталей проверки.
func errorTable(code, message string) *msgTable {
	t := &msgTable{}
	t.SetString("code", code)
	t.SetString("message", message)
	return t
}
