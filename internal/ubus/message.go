package ubus

import (
	"encoding/binary"
	"errors"
	"io"
)

// Message — разобранное сообщение ubus: заголовок и корневой blob.
type Message struct {
	Type uint8
	Seq  uint16
	Peer uint32
	Blob []byte // корневой blob вместе с 4-байтовым заголовком
}

// errMessageTooLarge — сообщение превышает MaxMessageSize.
var errMessageTooLarge = errors.New("ubus: message exceeds size limit")

// readMessage читает одно сообщение: 8-байтовый заголовок, затем корневой blob.
// Порядок сверен с libubus-io.c (get_next_msg): сначала читается заголовок и
// первый blob_attr, длина берётся из id_len, затем дочитывается остаток.
// Частичное чтение (EOF посреди сообщения) возвращает ошибку, а не панику.
func readMessage(r io.Reader) (*Message, error) {
	var hdr [HeaderSize]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	if hdr[0] != ProtocolVersion {
		return nil, malformed("unsupported protocol version %d", hdr[0])
	}

	var lenBuf [blobAttrHeaderSize]byte
	if _, err := io.ReadFull(r, lenBuf[:]); err != nil {
		return nil, err
	}
	idLen := binary.BigEndian.Uint32(lenBuf[:])
	rawLen := int(idLen & blobAttrLenMask)
	if rawLen < blobAttrHeaderSize {
		return nil, malformed("message blob length %d is smaller than header", rawLen)
	}
	if align4(rawLen) > MaxMessageSize {
		return nil, errMessageTooLarge
	}
	if idLen&blobAttrExtended != 0 || idLen&blobAttrIDMask != 0 {
		return nil, malformed("message root blob is not a plain attribute")
	}

	blob := make([]byte, rawLen)
	copy(blob, lenBuf[:])
	if _, err := io.ReadFull(r, blob[blobAttrHeaderSize:]); err != nil {
		return nil, err
	}
	return &Message{
		Type: hdr[1],
		Seq:  binary.BigEndian.Uint16(hdr[2:4]),
		Peer: binary.BigEndian.Uint32(hdr[4:8]),
		Blob: blob,
	}, nil
}

// attrs разбирает атрибуты сообщения (плоские blob, без имён).
func (m *Message) attrs() ([]blobAttr, error) {
	root, err := parseBlobAttr(m.Blob)
	if err != nil {
		return nil, err
	}
	if root.ext || root.id != 0 {
		return nil, malformed("message root blob has id %d extended=%t", root.id, root.ext)
	}
	return parseBlobAttrList(root.payload)
}

// attr возвращает payload атрибута с указанным id. Повторяющиеся атрибуты не
// сливаются: используется первый, как в blob_parse_untrusted.
func (m *Message) attr(id uint32) ([]byte, bool) {
	attrs, err := m.attrs()
	if err != nil {
		return nil, false
	}
	for _, a := range attrs {
		if a.id == id {
			return a.payload, true
		}
	}
	return nil, false
}

// writeMessage собирает и записывает сообщение. Запись выполняется одним
// вызовом с проверкой короткой записи.
func writeMessage(w io.Writer, typ uint8, seq uint16, peer uint32, attrs ...[]byte) error {
	var payloadLen int
	for _, a := range attrs {
		payloadLen += len(a)
	}
	payload := make([]byte, 0, payloadLen)
	for _, a := range attrs {
		payload = append(payload, a...)
	}
	root := encodeRootBlob(payload)

	buf := make([]byte, HeaderSize+len(root))
	buf[0] = ProtocolVersion
	buf[1] = typ
	binary.BigEndian.PutUint16(buf[2:4], seq)
	binary.BigEndian.PutUint32(buf[4:8], peer)
	copy(buf[HeaderSize:], root)

	return writeFull(w, buf)
}

func writeFull(w io.Writer, buf []byte) error {
	for len(buf) > 0 {
		n, err := w.Write(buf)
		if err != nil {
			return err
		}
		if n <= 0 {
			return io.ErrShortWrite
		}
		buf = buf[n:]
	}
	return nil
}

// messageAttrString читает строковый атрибут сообщения (OBJPATH, METHOD).
func messageAttrString(m *Message, id uint32) (string, bool) {
	payload, ok := m.attr(id)
	if !ok || len(payload) == 0 || payload[len(payload)-1] != 0 {
		return "", false
	}
	return string(payload[:len(payload)-1]), true
}

// messageAttrUint32 читает целочисленный атрибут сообщения (OBJID, OBJTYPE,
// STATUS). Требует ровно 4 байта, как blob_get_u32 в libubus.
func messageAttrUint32(m *Message, id uint32) (uint32, bool) {
	payload, ok := m.attr(id)
	if !ok || len(payload) != 4 {
		return 0, false
	}
	return binary.BigEndian.Uint32(payload), true
}
