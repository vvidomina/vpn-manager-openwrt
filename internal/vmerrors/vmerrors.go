// Package vmerrors defines the approved VM_ERR_* error codes (document 12 §1)
// and a typed error with context. A subsystem error is not mixed with VPN state:
// state is computed separately (internal/state).
package vmerrors

import (
	"fmt"
)

// Code is a stable error identifier.
type Code string

// Approved error codes (document 12 §1, document 11 §1).
const (
	CodeInvalidArgument Code = "VM_ERR_INVALID_ARGUMENT"
	CodeNotFound        Code = "VM_ERR_NOT_FOUND"
	CodeConflict        Code = "VM_ERR_CONFLICT"
	CodeBusy            Code = "VM_ERR_BUSY"
	CodeForbidden       Code = "VM_ERR_FORBIDDEN"
	CodeUnsupported     Code = "VM_ERR_UNSUPPORTED"
	CodeTimeout         Code = "VM_ERR_TIMEOUT"
	CodeInternal        Code = "VM_ERR_INTERNAL"
	CodeStorage         Code = "VM_ERR_STORAGE"
	CodeNoSpace         Code = "VM_ERR_NO_SPACE"
	CodeValidation      Code = "VM_ERR_VALIDATION"
	CodeInvalidState    Code = "VM_ERR_INVALID_STATE"
	CodeRolledBack      Code = "VM_ERR_ROLLED_BACK"
	CodeDeviceLimit     Code = "VM_ERR_DEVICE_LIMIT"

	// Phase 6 Policy Manager codes (analysis/11 §3).
	CodeNft               Code = "VM_ERR_NFT"
	CodeRoute             Code = "VM_ERR_ROUTE"
	CodeRule              Code = "VM_ERR_RULE"
	CodeMarkBusy          Code = "VM_ERR_MARK_BUSY"
	CodeTableBusy         Code = "VM_ERR_TABLE_BUSY"
	CodeTProxyUnavailable Code = "VM_ERR_TPROXY_UNAVAILABLE"
	CodeCapability        Code = "VM_ERR_CAPABILITY"
	CodePolicyEmergency   Code = "VM_ERR_POLICY_EMERGENCY"

	// CodeBrowserCanaryRequired is the approved S-2 rejection result for a
	// direct ubus/CLI Apply without the LuCI browser-originated P6 canary.
	CodeBrowserCanaryRequired Code = "P6_BROWSER_CANARY_REQUIRED"
)

// Error is an error with a code, operation and underlying cause.
type Error struct {
	Code Code
	Op   string
	Msg  string
	Err  error
}

func (e *Error) Error() string {
	switch {
	case e.Op != "" && e.Msg != "" && e.Err != nil:
		return fmt.Sprintf("%s: %s: %s: %v", e.Code, e.Op, e.Msg, e.Err)
	case e.Op != "" && e.Msg != "":
		return fmt.Sprintf("%s: %s: %s", e.Code, e.Op, e.Msg)
	case e.Msg != "" && e.Err != nil:
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Msg, e.Err)
	case e.Msg != "":
		return fmt.Sprintf("%s: %s", e.Code, e.Msg)
	case e.Err != nil:
		return fmt.Sprintf("%s: %v", e.Code, e.Err)
	default:
		return string(e.Code)
	}
}

func (e *Error) Unwrap() error { return e.Err }

// New creates an error without an underlying cause.
func New(code Code, op, msg string) *Error {
	return &Error{Code: code, Op: op, Msg: msg}
}

// Wrap wraps a cause while preserving the code.
func Wrap(code Code, op string, err error) *Error {
	return &Error{Code: code, Op: op, Err: err}
}

// CodeOf returns the error code or an empty string when no code is set.
func CodeOf(err error) Code {
	if err == nil {
		return ""
	}
	if e, ok := err.(*Error); ok {
		return e.Code
	}
	if u, ok := err.(interface{ Unwrap() []error }); ok {
		for _, wrapped := range u.Unwrap() {
			if code := CodeOf(wrapped); code != "" {
				return code
			}
		}
		return ""
	}
	u, ok := err.(interface{ Unwrap() error })
	if !ok {
		return ""
	}
	return CodeOf(u.Unwrap())
}

// Is reports whether the error code matches the expected code.
func Is(err error, code Code) bool { return CodeOf(err) == code }

// Unsupported is the stage-1 placeholder for unimplemented functionality.
// The message is kept for compatibility with existing tests and callers.
func Unsupported(op, feature string) *Error {
	return New(CodeUnsupported, op, "не реализовано на этапе 1: "+feature)
}
