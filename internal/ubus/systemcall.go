package ubus

import (
	"context"
	"errors"
	"fmt"
)

// CallFunction performs one read-only outgoing ubus call over an existing
// Caller and returns the DATA table decoded into plain Go values. It is used
// by Device Manager discovery for hostapd/iwinfo reads and keeps the protocol
// implementation in one package.
func CallFunction(ctx context.Context, caller Caller, object, method string, args map[string]any) (map[string]any, error) {
	if caller == nil {
		return nil, errors.New("ubus caller is not available")
	}
	id, err := caller.Lookup(ctx, object)
	if err != nil {
		return nil, err
	}
	req := tableFromMap(args)
	msgs, status, err := caller.Call(ctx, id, method, req.marshal())
	if err != nil {
		return nil, err
	}
	if status != StatusOK {
		return nil, fmt.Errorf("ubus call %s.%s returned status %d", object, method, status)
	}
	for _, m := range msgs {
		if m == nil || m.Type != MsgData {
			continue
		}
		payload, ok := m.attr(AttrData)
		if !ok {
			continue
		}
		table, err := parseMsgTable(payload)
		if err != nil {
			return nil, err
		}
		return argsToMap(table), nil
	}
	return nil, errors.New("ubus call returned no data")
}
