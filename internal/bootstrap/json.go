package bootstrap

import "encoding/json"

// jsonMarshalIndent is a small indirection so the snapshot encoding is defined
// in one place.
func jsonMarshalIndent(v any) ([]byte, error) { return json.MarshalIndent(v, "", "  ") }
