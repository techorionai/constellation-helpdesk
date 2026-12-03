package mcp

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/techorionai/constellation-platform-go/audit"
	"github.com/techorionai/constellation-platform-go/auth"
	"github.com/techorionai/constellation-platform-go/mcpserver"

	"github.com/techorionai/constellation-helpdesk/internal/app/commands"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
)

// RefusalWriter writes the audit entry of a refused request. The Write method of
// the Refusals type of the commands package is the production value.
type RefusalWriter func(ctx context.Context, p auth.Principal, f commands.Refused)

// Hooks returns the OnRefused hook and the OnInvalid hook of the server. A
// refused write tool writes a denied entry or an invalid entry, with the same
// action, target rule, and limit as a refused REST request. A refused read tool
// writes no entry. The hooks do not log the arguments.
func Hooks(write RefusalWriter) (onRefused, onInvalid func(ctx context.Context, r mcpserver.Refusal)) {
	hook := func(result audit.Result, code, summary string) func(context.Context, mcpserver.Refusal) {
		return func(ctx context.Context, r mcpserver.Refusal) {
			def, ok := defByName(r.Tool)
			if !ok || !def.write() || write == nil {
				return
			}
			p, ok := auth.PrincipalFromContext(ctx)
			if !ok {
				return
			}
			targetType, targetID := target(def, r.Arguments)
			write(commands.WithChannel(ctx, commands.ChannelMCP), p, commands.Refused{
				Action: def.Action, Result: result, TargetType: targetType, TargetID: targetID,
				Code: code, Summary: summary,
			})
		}
	}
	return hook(audit.Denied, commands.CodeForbidden, "Request denied"),
		hook(audit.Invalid, CodeInvalidArguments, "Request not valid")
}

// target returns the target of the audit entry of a refused call of a write
// tool. An update tool has the ID in its arguments. The ID is empty if the
// arguments are not a JSON object, or the ID is missing or is not a UUID in text
// form. A bad value never goes into the audit trail. A create tool has no ID.
func target(def toolDef, arguments json.RawMessage) (targetType, targetID string) {
	if def.IDProp == "" {
		return def.TargetType, ""
	}
	var args map[string]json.RawMessage
	if json.Unmarshal(arguments, &args) != nil {
		return def.TargetType, ""
	}
	if hasDuplicateKey(arguments, def.IDProp) {
		return def.TargetType, ""
	}
	var raw string
	if json.Unmarshal(args[def.IDProp], &raw) != nil {
		return def.TargetType, ""
	}
	if def.PriorityID {
		// The ID is a priority. A value that is not a priority never goes into
		// the audit trail.
		if p := domain.TicketPriority(raw); p.Valid() {
			return def.TargetType, string(p)
		}
		return def.TargetType, ""
	}
	if len(raw) != 36 {
		return def.TargetType, ""
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return def.TargetType, ""
	}
	return def.TargetType, id.String()
}

// hasDuplicateKey reports whether the top-level object has the key more than
// once. json.Unmarshal keeps the last value, so the ID of the entry could differ
// from the ID that the caller selected. A body that is not valid gives false.
//
// The check covers only key. The other keys need no check here: mcpserver
// (platform-go v0.16.0) refuses a duplicate key and an unknown key of any name
// before the handler runs, so the audit entry of a refused call has no other
// duplicate key to resolve.
func hasDuplicateKey(body json.RawMessage, key string) bool {
	dec := json.NewDecoder(bytes.NewReader(body))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return false
	}
	count := 0
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return false
		}
		if k, ok := tok.(string); ok && k == key {
			count++
		}
		var skip json.RawMessage
		if dec.Decode(&skip) != nil {
			return false
		}
	}
	return count > 1
}
