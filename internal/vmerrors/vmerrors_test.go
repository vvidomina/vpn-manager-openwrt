package vmerrors

import (
	"errors"
	"strings"
	"testing"
)

func TestCodeOfWrapped(t *testing.T) {
	inner := New(CodeStorage, "storage.read", "нет доступа")
	wrapped := Wrap(CodeInternal, "core.start", inner)
	if got := CodeOf(wrapped); got != CodeInternal {
		t.Fatalf("код = %q, ожидался VM_ERR_INTERNAL", got)
	}
	if !Is(wrapped, CodeInternal) {
		t.Fatal("Is не распознал код")
	}
	if !errors.Is(wrapped, inner) {
		t.Fatal("цепочка Unwrap нарушена")
	}
	if !strings.Contains(wrapped.Error(), "VM_ERR_INTERNAL") || !strings.Contains(wrapped.Error(), "storage.read") {
		t.Fatalf("сообщение не содержит контекст: %q", wrapped.Error())
	}
}

func TestPlainErrorHasNoCode(t *testing.T) {
	if got := CodeOf(errors.New("обычная ошибка")); got != "" {
		t.Fatalf("код обычной ошибки = %q, ожидалась пустая строка", got)
	}
}

func TestUnsupported(t *testing.T) {
	err := Unsupported("xray.start", "Xray Manager")
	if !Is(err, CodeUnsupported) || !strings.Contains(err.Error(), "этапе 1") {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
}

func TestNilSafe(t *testing.T) {
	if CodeOf(nil) != "" {
		t.Fatal("CodeOf(nil) должен быть пустым")
	}
}

func TestCodeOfJoined(t *testing.T) {
	vmErr := New(CodeStorage, "storage.read", "boom")
	joined := errors.Join(errors.New("plain"), vmErr)
	if got := CodeOf(joined); got != CodeStorage {
		t.Fatalf("code = %q, want %q", got, CodeStorage)
	}
	if !errors.Is(joined, vmErr) {
		t.Fatal("joined error must contain VM error")
	}
}

func TestCodeOfJoinedLaterMember(t *testing.T) {
	vmErr := New(CodeValidation, "validate", "bad")
	joined := errors.Join(errors.New("plain first"), vmErr)
	if got := CodeOf(joined); got != CodeValidation {
		t.Fatalf("code = %q, want %q", got, CodeValidation)
	}
}

func TestCodeOfNestedJoined(t *testing.T) {
	vmErr := New(CodeInternal, "core", "panic")
	inner := errors.Join(errors.New("plain"), vmErr)
	outer := errors.Join(errors.New("outer plain"), inner)
	if got := CodeOf(outer); got != CodeInternal {
		t.Fatalf("code = %q, want %q", got, CodeInternal)
	}
}

func TestCodeOfJoinedNoCode(t *testing.T) {
	joined := errors.Join(errors.New("a"), errors.New("b"))
	if got := CodeOf(joined); got != "" {
		t.Fatalf("code = %q, want empty", got)
	}
}

func TestCodeOfNilAndPlain(t *testing.T) {
	if got := CodeOf(nil); got != "" {
		t.Fatalf("nil code = %q", got)
	}
	if got := CodeOf(errors.New("plain")); got != "" {
		t.Fatalf("plain code = %q", got)
	}
}
