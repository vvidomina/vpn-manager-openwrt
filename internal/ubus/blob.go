package ubus

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// Кодирование blob сверено с libubox ff13b89e:
//
//	struct blob_attr { uint32_t id_len; char data[]; } __packed;
//	#define BLOB_ATTR_ID_MASK  0x7f000000
//	#define BLOB_ATTR_ID_SHIFT 24
//	#define BLOB_ATTR_LEN_MASK 0x00ffffff   /* длина вместе с заголовком */
//	#define BLOB_ATTR_ALIGN    4
//	#define BLOB_ATTR_EXTENDED 0x80000000
//
// Поле id_len хранится в big-endian: blob_len() = (be32 & LEN_MASK) - 4,
// blob_pad_len() = align4(blob_len() + 4), blob_id() = (be32 & ID_MASK) >> 24.
const (
	blobAttrHeaderSize = 4
	blobAttrAlign      = 4
	blobAttrIDMask     = 0x7f000000
	blobAttrIDShift    = 24
	blobAttrLenMask    = 0x00ffffff
	blobAttrExtended   = 0x80000000

	// blobmsgHdrSize — размер struct blobmsg_hdr (uint16_t namelen).
	blobmsgHdrSize = 2
)

// ErrMalformedBlob — повреждённый или небезопасный blob. Все ошибки разбора
// оборачивают эту ошибку, чтобы вызывающий мог отличить форматную проблему
// от транспортной.
var ErrMalformedBlob = errors.New("ubus: malformed blob")

func malformed(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrMalformedBlob, fmt.Sprintf(format, args...))
}

func align4(n int) int {
	return (n + blobAttrAlign - 1) &^ (blobAttrAlign - 1)
}

// blobAttr — разобранный атрибут blob. raw включает 4-байтовый заголовок и
// payload без хвостового выравнивания; payload — данные после заголовка.
type blobAttr struct {
	id      uint32
	ext     bool
	raw     []byte
	payload []byte
	padded  int
}

// parseBlobAttr разбирает один атрибут в начале buf. Требует наличия полного
// заголовка и payload; хвостовое выравнивание не проверяется (его проверяет
// parseBlobAttrList на уровне списка).
func parseBlobAttr(buf []byte) (blobAttr, error) {
	var a blobAttr
	if len(buf) < blobAttrHeaderSize {
		return a, malformed("attribute header needs %d bytes, got %d", blobAttrHeaderSize, len(buf))
	}
	idLen := binary.BigEndian.Uint32(buf[:blobAttrHeaderSize])
	rawLen := int(idLen & blobAttrLenMask)
	if rawLen < blobAttrHeaderSize {
		return a, malformed("attribute length %d is smaller than header", rawLen)
	}
	if rawLen > len(buf) {
		return a, malformed("attribute length %d exceeds buffer %d", rawLen, len(buf))
	}
	a.id = (idLen & blobAttrIDMask) >> blobAttrIDShift
	a.ext = idLen&blobAttrExtended != 0
	a.raw = buf[:rawLen]
	a.payload = buf[blobAttrHeaderSize:rawLen]
	a.padded = align4(rawLen)
	if a.padded > len(buf) {
		return a, malformed("attribute padding %d exceeds buffer %d", a.padded, len(buf))
	}
	return a, nil
}

// parseBlobAttrList разбирает последовательность атрибутов (payload корневого
// blob или вложенной таблицы). Каждый следующий атрибут начинается с
// выравнивания 4 байта.
func parseBlobAttrList(data []byte) ([]blobAttr, error) {
	if len(data) == 0 {
		return nil, nil
	}
	out := make([]blobAttr, 0, 8)
	pos := 0
	for pos < len(data) {
		if len(data)-pos < blobAttrHeaderSize {
			return nil, malformed("trailing %d bytes are shorter than an attribute header", len(data)-pos)
		}
		a, err := parseBlobAttr(data[pos:])
		if err != nil {
			return nil, err
		}
		if a.padded > len(data)-pos {
			return nil, malformed("attribute padding exceeds remaining %d bytes", len(data)-pos)
		}
		out = append(out, a)
		if len(out) > MaxTableAttrs {
			return nil, malformed("more than %d attributes", MaxTableAttrs)
		}
		pos += a.padded
	}
	return out, nil
}

// encodeBlobAttr собирает атрибут с выравниванием до 4 байт. Используется для
// вложенных blob (UBUS_ATTR_DATA, UBUS_ATTR_SIGNATURE, UBUS_ATTR_SUBSCRIBERS).
func encodeBlobAttr(id uint32, payload []byte) []byte {
	rawLen := blobAttrHeaderSize + len(payload)
	out := make([]byte, align4(rawLen))
	binary.BigEndian.PutUint32(out, (id<<blobAttrIDShift)|uint32(rawLen))
	copy(out[blobAttrHeaderSize:], payload)
	return out
}

// encodeRootBlob собирает корневой blob сообщения без хвостового выравнивания:
// libubus передаёт blob_raw_len(msg), то есть ровно длину из id_len.
func encodeRootBlob(payload []byte) []byte {
	rawLen := blobAttrHeaderSize + len(payload)
	out := make([]byte, rawLen)
	binary.BigEndian.PutUint32(out, uint32(rawLen))
	copy(out[blobAttrHeaderSize:], payload)
	return out
}

// blobmsgHdrLen — длина имени вместе с заголовком и NUL, выровненная до 4:
// blobmsg.h: blobmsg_hdrlen(namelen) = BLOBMSG_PADDING(sizeof(hdr) + namelen + 1).
func blobmsgHdrLen(namelen int) int {
	return align4(blobmsgHdrSize + namelen + 1)
}

// parseBlobmsgHeader проверяет расширенный атрибут с именем и возвращает имя,
// тип и payload после заголовка имени.
//
// Проверки повторяют blobmsg_check_attr_len (libubox blobmsg.c): атрибут обязан
// быть extended, namelen не больше MaxNameLen, длина payload не меньше
// blobmsg_hdrlen(namelen), байт name[namelen] равен нулю.
func parseBlobmsgHeader(a blobAttr) (string, uint32, []byte, error) {
	if !a.ext {
		return "", 0, nil, malformed("message attribute %d is not a blobmsg attribute", a.id)
	}
	if a.id > TypeDouble {
		return "", 0, nil, malformed("unknown blobmsg type %d", a.id)
	}
	if len(a.payload) < blobmsgHdrSize {
		return "", 0, nil, malformed("blobmsg payload is shorter than its header")
	}
	namelen := int(binary.BigEndian.Uint16(a.payload[:blobmsgHdrSize]))
	if namelen > MaxNameLen {
		return "", 0, nil, malformed("attribute name length %d exceeds %d", namelen, MaxNameLen)
	}
	hdrLen := blobmsgHdrLen(namelen)
	if len(a.payload) < hdrLen {
		return "", 0, nil, malformed("attribute %d is shorter than its name header", a.id)
	}
	if a.payload[blobmsgHdrSize+namelen] != 0 {
		return "", 0, nil, malformed("attribute name is not NUL-terminated")
	}
	name := string(a.payload[blobmsgHdrSize : blobmsgHdrSize+namelen])
	return name, a.id, a.payload[hdrLen:], nil
}

// encodeBlobmsgAttr собирает именованный атрибут blobmsg с выравниванием.
func encodeBlobmsgAttr(name string, typ uint32, payload []byte) []byte {
	namelen := len(name)
	hdrLen := blobmsgHdrLen(namelen)
	rawLen := blobAttrHeaderSize + hdrLen + len(payload)
	out := make([]byte, align4(rawLen))
	binary.BigEndian.PutUint32(out, blobAttrExtended|(typ<<blobAttrIDShift)|uint32(rawLen))
	binary.BigEndian.PutUint16(out[blobAttrHeaderSize:], uint16(namelen))
	copy(out[blobAttrHeaderSize+blobmsgHdrSize:], name)
	// bytes between the name and the payload stay zero (NUL terminator + padding).
	copy(out[blobAttrHeaderSize+hdrLen:], payload)
	return out
}
