package ubus

import (
	"encoding/binary"
	"math"
)

// argsToMap converts parsed blobmsg arguments into plain Go values for the
// application handler. Tables become map[string]any, arrays become []any.
func argsToMap(data map[string]msgValue) map[string]any {
	out := make(map[string]any, len(data))
	for name, v := range data {
		out[name] = valueToAny(v)
	}
	return out
}

func valueToAny(v msgValue) any {
	switch v.typ {
	case TypeString:
		s, _ := v.string()
		return s
	case TypeBool:
		b, _ := v.boolValue()
		return b
	case TypeInt32:
		n, _ := v.int32Value()
		return int64(n)
	case TypeInt64:
		n, _ := v.int64Value()
		return n
	case TypeInt16:
		if len(v.data) == 2 {
			return int64(int16(binary.BigEndian.Uint16(v.data)))
		}
		return int64(0)
	case TypeDouble:
		if len(v.data) == 8 {
			return math.Float64frombits(binary.BigEndian.Uint64(v.data))
		}
		return float64(0)
	case TypeTable:
		return argsToMap(v.table)
	case TypeArray:
		arr := make([]any, 0, len(v.array))
		for _, item := range v.array {
			arr = append(arr, valueToAny(item))
		}
		return arr
	default:
		return nil
	}
}

// tableFromMap builds a blobmsg table from a handler result. Unsupported value
// types are skipped instead of failing the whole response.
func tableFromMap(values map[string]any) *msgTable {
	t := &msgTable{}
	for name, v := range values {
		addValue(t, name, v)
	}
	return t
}

func addValue(t *msgTable, name string, v any) {
	switch value := v.(type) {
	case nil:
		return
	case string:
		t.SetString(name, value)
	case bool:
		t.SetBool(name, value)
	case int:
		t.SetInt32(name, int32(value))
	case int32:
		t.SetInt32(name, value)
	case int64:
		t.SetInt64(name, value)
	case float64:
		t.SetDouble(name, value)
	case []string:
		arr := t.SetArray(name)
		for _, item := range value {
			arr.AddString(item)
		}
	case []any:
		arr := t.SetArray(name)
		for _, item := range value {
			addArrayValue(arr, item)
		}
	case map[string]any:
		nested := t.SetTable(name)
		for key, item := range value {
			addValue(nested, key, item)
		}
	}
}

func addArrayValue(arr *msgArray, v any) {
	switch value := v.(type) {
	case nil:
		arr.AddString("")
	case string:
		arr.AddString(value)
	case bool:
		if value {
			arr.AddInt32(1)
		} else {
			arr.AddInt32(0)
		}
	case int:
		arr.AddInt32(int32(value))
	case int32:
		arr.AddInt32(value)
	case int64:
		arr.AddInt32(int32(value))
	case map[string]any:
		nested := arr.AddTable()
		for key, item := range value {
			addValue(nested, key, item)
		}
	}
}
