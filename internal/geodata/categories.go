package geodata

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
)

// parseCategories reads the native Xray .dat protobuf list without linking
// Xray. GeoIPList and GeoSiteList both use repeated field 1 entries, and each
// entry starts with field 1 string code.
func parseCategories(kind Kind, data []byte) ([]string, error) {
	if len(data) == 0 {
		return nil, errors.New("empty geodata file")
	}
	seen := map[string]bool{}
	categories := make([]string, 0, 64)
	err := walkProto(data, func(field, wire int, _ uint64, body []byte) error {
		if field != 1 || wire != 2 {
			return nil
		}
		var code string
		err := walkProto(body, func(f, w int, _ uint64, b []byte) error {
			if f == 1 && w == 2 {
				code = string(b)
			}
			return nil
		})
		if err != nil {
			return err
		}
		code = trimCode(code)
		if code == "" {
			return errors.New("geodata entry has empty category code")
		}
		if !seen[code] {
			seen[code] = true
			categories = append(categories, code)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("malformed %s geodata: %w", kind, err)
	}
	if len(categories) == 0 {
		return nil, fmt.Errorf("geodata file has no %s categories", kind)
	}
	sort.Strings(categories)
	return categories, nil
}

func trimCode(v string) string {
	for len(v) > 0 && (v[0] == ' ' || v[0] == '\t' || v[0] == '\n' || v[0] == '\r') {
		v = v[1:]
	}
	for len(v) > 0 && (v[len(v)-1] == ' ' || v[len(v)-1] == '\t' || v[len(v)-1] == '\n' || v[len(v)-1] == '\r') {
		v = v[:len(v)-1]
	}
	return v
}

func walkProto(data []byte, fn func(field, wire int, value uint64, body []byte) error) error {
	for len(data) > 0 {
		tag, n := readVarint(data)
		if n <= 0 {
			return errors.New("truncated protobuf tag")
		}
		data = data[n:]
		field := int(tag >> 3)
		wire := int(tag & 7)
		if field <= 0 {
			return errors.New("invalid protobuf field")
		}
		switch wire {
		case 0:
			v, m := readVarint(data)
			if m <= 0 {
				return errors.New("truncated protobuf varint")
			}
			data = data[m:]
			if err := fn(field, wire, v, nil); err != nil {
				return err
			}
		case 1:
			if len(data) < 8 {
				return errors.New("truncated protobuf fixed64")
			}
			data = data[8:]
			if err := fn(field, wire, 0, nil); err != nil {
				return err
			}
		case 2:
			length, m := readVarint(data)
			if m <= 0 || length > uint64(len(data)-m) {
				return errors.New("truncated protobuf field")
			}
			body := data[m : m+int(length)]
			data = data[m+int(length):]
			if err := fn(field, wire, 0, body); err != nil {
				return err
			}
		case 5:
			if len(data) < 4 {
				return errors.New("truncated protobuf fixed32")
			}
			data = data[4:]
			if err := fn(field, wire, 0, nil); err != nil {
				return err
			}
		default:
			return errors.New("unsupported protobuf wire type")
		}
	}
	return nil
}

func readVarint(data []byte) (uint64, int) {
	var v uint64
	for i := 0; i < len(data) && i < 10; i++ {
		b := data[i]
		v |= uint64(b&0x7f) << (7 * uint(i))
		if b < 0x80 {
			return v, i + 1
		}
	}
	return 0, 0
}

// Keep encoding/binary imported for future checksum/protobuf helpers? Avoid
// unused import by compile-time assertion of little-endian not needed.
var _ = binary.LittleEndian
