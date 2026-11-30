package ubus

import (
	"bytes"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

// Эталонные векторы выведены вручную из закреплённых исходников libubox
// ff13b89e (blob.h, blobmsg.h, blobmsg.c), а не сгенерированы этим кодеком.
// Правила:
//
//	id_len (BE) = extended(0x80000000) | type<<24 | (4 + hdrlen + payload)
//	hdrlen      = align4(2 + namelen + 1)
//	blob_len    = (id_len & 0x00ffffff) - 4
//	выравнивание всего атрибута — 4 байта, нулями.

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		t.Fatalf("hex: %v", err)
	}
	return b
}

func TestGoldenBlobAttrs(t *testing.T) {
	tests := []struct {
		name string
		got  func() []byte
		want string
	}{
		{
			name: "int32 attribute id 1 value 42",
			got:  func() []byte { return encodeBlobAttr(1, mustHex(t, "0000002a")) },
			want: "01000008 0000002a",
		},
		{
			name: "string attribute id 2 hi",
			got:  func() []byte { return encodeBlobAttr(2, []byte("hi\x00")) },
			want: "02000007 686900 00",
		},
		{
			name: "blobmsg string a=hi",
			got:  func() []byte { return encodeBlobmsgAttr("a", TypeString, []byte("hi\x00")) },
			want: "8300000b 0001 6100 686900 00",
		},
		{
			name: "empty blobmsg table with empty name",
			got:  func() []byte { return encodeBlobmsgAttr("", TypeTable, nil) },
			want: "82000008 0000 0000",
		},
		{
			name: "blobmsg table t{n:7}",
			got: func() []byte {
				inner := encodeBlobmsgAttr("n", TypeInt32, mustHex(t, "00000007"))
				return encodeBlobmsgAttr("t", TypeTable, inner)
			},
			want: "82000014 0001 7400 8500000c 0001 6e00 00000007",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			want := mustHex(t, tc.want)
			got := tc.got()
			if !bytes.Equal(got, want) {
				t.Fatalf("bytes mismatch\n got %x\nwant %x", got, want)
			}
			if len(got)%blobAttrAlign != 0 {
				t.Fatalf("attribute is not %d-byte aligned: %d", blobAttrAlign, len(got))
			}
		})
	}
}

func TestDecodeGoldenVectors(t *testing.T) {
	// Разбор тех же байтов независимо от encoder: проверяются имена, типы и
	// значения.
	raw := mustHex(t, "82000014 0001 7400 8500000c 0001 6e00 00000007")
	root, err := parseBlobAttr(raw)
	if err != nil {
		t.Fatalf("parse root: %v", err)
	}
	name, typ, payload, err := parseBlobmsgHeader(root)
	if err != nil {
		t.Fatalf("parse header: %v", err)
	}
	if name != "t" || typ != TypeTable {
		t.Fatalf("name=%q type=%d, want t/table", name, typ)
	}

	tbl, err := parseMsgTable(payload)
	if err != nil {
		t.Fatalf("parse table: %v", err)
	}
	v, ok := tbl["n"]
	if !ok {
		t.Fatal("attribute n is missing")
	}
	if n, ok := v.int32Value(); !ok || n != 7 {
		t.Fatalf("n = %d ok=%t, want 7", n, ok)
	}
}

func TestGoldenMessageHeader(t *testing.T) {
	raw := mustHex(t, "0002 0102 0a0b0c0d")
	if raw[0] != ProtocolVersion || raw[1] != MsgData {
		t.Fatalf("header version/type = %d/%d", raw[0], raw[1])
	}
	if raw[2] != 0x01 || raw[3] != 0x02 {
		t.Fatalf("seq must be big-endian, got %x", raw[2:4])
	}
	if !bytes.Equal(raw[4:8], []byte{0x0a, 0x0b, 0x0c, 0x0d}) {
		t.Fatalf("peer must be big-endian, got %x", raw[4:8])
	}
}

func TestGoldenSignature(t *testing.T) {
	// Объект с одним методом без аргументов: таблица {"status": {}}.
	obj := Object{Name: "x", Methods: []Method{{Name: "status"}}}
	want := mustHex(t, "82000010 0006 737461747573 00 000000")
	if got := obj.signature(); !bytes.Equal(got, want) {
		t.Fatalf("signature mismatch\n got %x\nwant %x", got, want)
	}
}

func TestTableRoundTripAndUnicode(t *testing.T) {
	tbl := &msgTable{}
	tbl.SetString("name", "значение")
	tbl.SetBool("flag", true)
	tbl.SetInt32("count", -3)
	tbl.SetInt64("big", 1<<40)
	nested := tbl.SetTable("inner")
	nested.SetString("k", "v")
	arr := tbl.SetArray("items")
	arr.AddString("one")
	arr.AddInt32(2)
	arr.AddTable().SetBool("x", false)

	parsed, err := parseMsgTable(tbl.marshal())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if s, _ := parsed["name"].string(); s != "значение" {
		t.Fatalf("unicode string = %q", s)
	}
	if b, ok := parsed["flag"].boolValue(); !ok || !b {
		t.Fatalf("bool = %t ok=%t", b, ok)
	}
	if n, _ := parsed["count"].int32Value(); n != -3 {
		t.Fatalf("int32 = %d", n)
	}
	if n, _ := parsed["big"].int64Value(); n != 1<<40 {
		t.Fatalf("int64 = %d", n)
	}
	inner, ok := parsed["inner"]
	if !ok || inner.typ != TypeTable {
		t.Fatalf("inner table missing: %#v", parsed["inner"])
	}
	if s, _ := inner.table["k"].string(); s != "v" {
		t.Fatalf("nested value = %q", s)
	}
	items, ok := parsed["items"]
	if !ok || len(items.array) != 3 {
		t.Fatalf("array length = %d", len(items.array))
	}
	if s, _ := items.array[0].string(); s != "one" {
		t.Fatalf("array[0] = %q", s)
	}
	if n, _ := items.array[1].int32Value(); n != 2 {
		t.Fatalf("array[1] = %d", n)
	}
	if b, ok := items.array[2].table["x"].boolValue(); !ok || b {
		t.Fatalf("array[2].x = %t", b)
	}
}

func TestEmptyAndAbsentValues(t *testing.T) {
	tbl := &msgTable{}
	tbl.SetString("empty", "")
	tbl.SetArray("none")
	parsed, err := parseMsgTable(tbl.marshal())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if s, ok := parsed["empty"].string(); !ok || s != "" {
		t.Fatalf("empty string = %q ok=%t", s, ok)
	}
	if got, ok := parsed["none"]; !ok || len(got.array) != 0 {
		t.Fatalf("empty array = %#v", got)
	}
	if _, ok := parsed["absent"]; ok {
		t.Fatal("absent key must not be present")
	}
}

func TestMalformedBlobs(t *testing.T) {
	// Каждый вектор — payload таблицы blobmsg, который обязан быть отвергнут.
	tests := []struct {
		name string
		data []byte
	}{
		{"short attribute header", []byte{0x01, 0x00}},
		{"length below header", mustHex(t, "01000002")},
		{"length beyond buffer", mustHex(t, "01000020 00000001")},
		{"name length beyond payload", mustHex(t, "83000008 00ff 00 00")},
		{"string without NUL", encodeBlobmsgAttr("a", TypeString, []byte("abc"))},
		{"string with embedded NUL", encodeBlobmsgAttr("a", TypeString, []byte("a\x00b\x00"))},
		{"int32 wrong length", encodeBlobmsgAttr("a", TypeInt32, []byte{1, 2, 3})},
		{"unknown type", encodeBlobmsgAttr("a", 9, []byte{1, 2, 3, 4})},
		{"non-extended message attr", encodeBlobAttr(7, []byte{1, 2, 3, 4})},
		{"table attribute without a name", encodeBlobmsgAttr("", TypeString, []byte("x\x00"))},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseMsgTable(tc.data)
			if err == nil {
				t.Fatalf("malformed vector %q was accepted", tc.name)
			}
			if !errors.Is(err, ErrMalformedBlob) {
				t.Fatalf("error %v is not ErrMalformedBlob", err)
			}
		})
	}
}

func TestTruncatedAndBrokenNested(t *testing.T) {
	inner := encodeBlobmsgAttr("n", TypeInt32, []byte{0, 0, 0, 7})

	// Обрезанный вложенный атрибут: длина в заголовке больше буфера.
	if _, err := parseMsgTable(inner[:len(inner)-2]); err == nil {
		t.Fatal("truncated nested attribute was accepted")
	}

	// Повреждённая длина вложенного атрибута.
	broken := append([]byte(nil), inner...)
	broken[3] = 0x40
	if _, err := parseMsgTable(broken); err == nil {
		t.Fatal("broken nested attribute length was accepted")
	}

	// Пустой payload — корректная пустая таблица.
	if tbl, err := parseMsgTable(nil); err != nil || len(tbl) != 0 {
		t.Fatalf("empty payload: table=%v err=%v", tbl, err)
	}
}

func TestDeepNestingRejected(t *testing.T) {
	tbl := &msgTable{}
	cur := tbl
	for i := 0; i < MaxBlobDepth+2; i++ {
		cur = cur.SetTable("n")
	}
	cur.SetString("leaf", "x")
	if _, err := parseMsgTable(tbl.marshal()); err == nil {
		t.Fatal("deep nesting was accepted")
	}
}

func TestTooManyAttrsRejected(t *testing.T) {
	var buf []byte
	for i := 0; i < MaxTableAttrs+1; i++ {
		buf = append(buf, encodeBlobmsgAttr("a", TypeInt8, []byte{1})...)
	}
	if _, err := parseMsgTable(buf); err == nil {
		t.Fatal("too many attributes were accepted")
	}
}

func TestDuplicateAttrRejected(t *testing.T) {
	buf := append(encodeBlobmsgAttr("a", TypeInt8, []byte{1}), encodeBlobmsgAttr("a", TypeInt8, []byte{0})...)
	if _, err := parseMsgTable(buf); err == nil {
		t.Fatal("duplicate attribute name was accepted")
	}
}

func TestNonNulTerminatedName(t *testing.T) {
	buf := encodeBlobmsgAttr("ab", TypeInt8, []byte{1})
	// name[2] должен быть NUL; повреждаем его.
	buf[4+2+2] = 'x'
	if _, err := parseMsgTable(buf); err == nil {
		t.Fatal("non-NUL-terminated name was accepted")
	}
}

func TestAttrIDAndFlags(t *testing.T) {
	raw := encodeBlobmsgAttr("a", TypeString, []byte("x\x00"))
	a, err := parseBlobAttr(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !a.ext {
		t.Fatal("blobmsg attribute must have the extended flag")
	}
	if a.id != TypeString {
		t.Fatalf("id = %d, want %d", a.id, TypeString)
	}
	if a.padded != len(raw) {
		t.Fatalf("padded = %d, raw = %d", a.padded, len(raw))
	}
}
