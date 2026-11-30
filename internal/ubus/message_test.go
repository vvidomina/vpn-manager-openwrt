package ubus

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"
)

func buildMessage(t *testing.T, typ uint8, seq uint16, peer uint32, attrs ...[]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := writeMessage(&buf, typ, seq, peer, attrs...); err != nil {
		t.Fatalf("writeMessage: %v", err)
	}
	return buf.Bytes()
}

func TestMessageRoundTrip(t *testing.T) {
	attrs := [][]byte{
		encodeBlobAttr(AttrObjID, encodeUint32(7)),
		encodeBlobAttr(AttrMethod, []byte("status\x00")),
	}
	raw := buildMessage(t, MsgInvoke, 0x1234, 0xdeadbeef, attrs...)

	msg, err := readMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("readMessage: %v", err)
	}
	if msg.Type != MsgInvoke || msg.Seq != 0x1234 || msg.Peer != 0xdeadbeef {
		t.Fatalf("header = type %d seq %d peer %d", msg.Type, msg.Seq, msg.Peer)
	}
	if id, ok := messageAttrUint32(msg, AttrObjID); !ok || id != 7 {
		t.Fatalf("objid = %d ok=%t", id, ok)
	}
	if method, ok := messageAttrString(msg, AttrMethod); !ok || method != "status" {
		t.Fatalf("method = %q ok=%t", method, ok)
	}
}

func TestMessageWithoutAttributes(t *testing.T) {
	raw := buildMessage(t, MsgHello, 0, 42)
	msg, err := readMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("readMessage: %v", err)
	}
	if attrs, err := msg.attrs(); err != nil || len(attrs) != 0 {
		t.Fatalf("attrs = %v err = %v", attrs, err)
	}
	if _, ok := msg.attr(AttrData); ok {
		t.Fatal("empty message must not contain attributes")
	}
}

func TestMessageRejectsWrongVersion(t *testing.T) {
	raw := buildMessage(t, MsgData, 0, 0)
	raw[0] = 1
	if _, err := readMessage(bytes.NewReader(raw)); err == nil {
		t.Fatal("version 1 was accepted")
	}
}

func TestMessageRejectsOversizedLength(t *testing.T) {
	raw := make([]byte, HeaderSize+4)
	raw[1] = MsgData
	binary.BigEndian.PutUint32(raw[HeaderSize:], uint32(MaxMessageSize+4))
	_, err := readMessage(bytes.NewReader(raw))
	if !errors.Is(err, errMessageTooLarge) {
		t.Fatalf("error = %v, want errMessageTooLarge", err)
	}
}

func TestMessageRejectsShortBlobHeader(t *testing.T) {
	raw := buildMessage(t, MsgData, 0, 0)
	if _, err := readMessage(bytes.NewReader(raw[:HeaderSize+2])); err == nil {
		t.Fatal("truncated blob header was accepted")
	}
}

func TestMessageRejectsTruncatedPayload(t *testing.T) {
	raw := buildMessage(t, MsgData, 0, 0, encodeBlobAttr(AttrStatus, encodeUint32(0)))
	if _, err := readMessage(bytes.NewReader(raw[:len(raw)-2])); err == nil {
		t.Fatal("truncated payload was accepted")
	}
}

func TestMessageEOFIsNotProtocolError(t *testing.T) {
	_, err := readMessage(bytes.NewReader(nil))
	if !errors.Is(err, io.EOF) {
		t.Fatalf("error = %v, want io.EOF", err)
	}
}

func TestMessageRejectsExtendedRoot(t *testing.T) {
	root := encodeBlobmsgAttr("x", TypeTable, nil)
	raw := make([]byte, HeaderSize+len(root))
	raw[1] = MsgData
	copy(raw[HeaderSize:], root)
	if _, err := readMessage(bytes.NewReader(raw)); err == nil {
		t.Fatal("extended root blob was accepted")
	}
}

func TestMessageRejectsRootWithID(t *testing.T) {
	root := encodeBlobAttr(3, nil)
	raw := make([]byte, HeaderSize+len(root))
	raw[1] = MsgData
	copy(raw[HeaderSize:], root)
	if _, err := readMessage(bytes.NewReader(raw)); err == nil {
		t.Fatal("root blob with a non-zero id was accepted")
	}
}
