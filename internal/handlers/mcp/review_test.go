package mcp

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/techorionai/constellation-platform-go/auth"
	"github.com/techorionai/constellation-platform-go/mcpserver"

	"github.com/techorionai/constellation-helpdesk/api/openapi"
	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/handlers/apimap"
)

// R14: each input schema is closed, so a key that the schema does not name is an
// error of the schema check.
func TestInputSchemasAreClosed(t *testing.T) {
	ops, err := loadOperations(openapi.Spec)
	if err != nil {
		t.Fatal(err)
	}
	for _, def := range toolDefs {
		in := ops[def.Operation].Input
		if in == nil || in.AdditionalProperties == nil || in.AdditionalProperties.Not == nil {
			t.Errorf("%s: additionalProperties is not false: %+v", def.Name, in)
		}
	}
}

// R14: a value that is not a UUID gives invalid_arguments.
func TestCanonicalID(t *testing.T) {
	id, err := canonicalID("ticketId", "0192F2C4-7B1E-7C3A-9D4E-5A6B7C8D9E0F")
	if err != nil || id != "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f" {
		t.Fatalf("id = %q, error = %v", id, err)
	}
	for _, bad := range []string{"", "not-a-uuid", "not-a-uuid VALUE"} {
		_, err := canonicalID("ticketId", bad)
		var te *mcpserver.ToolError
		if !errors.As(err, &te) || te.Code != CodeInvalidArguments || len(te.Fields) != 1 || te.Fields[0].Field != "/ticketId" {
			t.Fatalf("value %q: error = %v", bad, err)
		}
		if strings.Contains(te.Message, "VALUE") || strings.Contains(te.Fields[0].Message, "VALUE") {
			t.Fatalf("the error has the value: %+v", te)
		}
	}
}

// R12: a bad ID is an error and not the zero UUID.
func TestMappersRefuseBadIDs(t *testing.T) {
	if _, err := apimap.Customer(domain.Customer{ID: "x"}); err == nil {
		t.Fatal("want an error for a customer")
	}
	if _, err := apimap.Ticket(domain.Ticket{ID: "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f", CustomerID: "x"}); err == nil {
		t.Fatal("want an error for a ticket")
	}
	if _, err := apimap.Ticket(domain.Ticket{ID: "x", CustomerID: "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f"}); err == nil {
		t.Fatal("want an error for a ticket")
	}
}

// R9: the wait time of a 503 is in the message.
func TestToolErrorRetryAfter(t *testing.T) {
	err := toolError(ToolGetTicket, apperrors.NewUnavailable())
	var te *mcpserver.ToolError
	if !errors.As(err, &te) || te.Code != "unavailable" || !strings.Contains(te.Message, "5 seconds") {
		t.Fatalf("error = %+v", err)
	}
}

// R7: an unknown keyword is an error, and allOf keeps the properties and the
// required lists of all parts.
func TestCleanSchema(t *testing.T) {
	root := map[string]any{}
	if _, err := cleanSchema(root, map[string]any{"type": "string", "nullable": true}, 0); err == nil {
		t.Fatal("want an error for an unknown keyword")
	}
	node := map[string]any{
		"allOf": []any{
			map[string]any{"type": "object", "required": []any{"a"}, "properties": map[string]any{"a": map[string]any{"type": "string"}}},
			map[string]any{"required": []any{"b"}, "properties": map[string]any{"b": map[string]any{"type": "string"}}},
		},
		"required":   []any{"c"},
		"properties": map[string]any{"c": map[string]any{"type": "string"}},
	}
	out, err := cleanSchema(root, node, 0)
	if err != nil {
		t.Fatal(err)
	}
	props, _ := out["properties"].(map[string]any)
	req, _ := out["required"].([]any)
	if len(props) != 3 || len(req) != 3 {
		t.Fatalf("properties = %v, required = %v", props, req)
	}
}

// R14: the schema check refuses a key that differs from a property only by case
// folding, for example U+017F for s and U+212A for K.
func TestSchemaRefusesFoldedKeys(t *testing.T) {
	ops, err := loadOperations(openapi.Spec)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := ops["Tickets_update"].Input.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	id := "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f"
	if err := resolved.Validate(map[string]any{"ticketId": id, "status": "closed"}); err != nil {
		t.Fatalf("a good call is refused: %v", err)
	}
	for _, key := range []string{"ſtatus", "ticKetId", "Status"} {
		if err := resolved.Validate(map[string]any{"ticketId": id, key: "done"}); err == nil {
			t.Errorf("the key %q is accepted", key)
		}
	}
}

type noVerifier struct{}

func (noVerifier) Verify(context.Context, string) (auth.Principal, error) {
	return auth.Principal{}, auth.ErrInvalidToken
}

// U1: Register on a server from mcpserver.New gives no error for the 9 tools.
// The AddTool check of the library accepts the closed schemas of the service.
func TestU1_RegisterPassesAddToolCheck(t *testing.T) {
	s, err := mcpserver.New(mcpserver.Config{
		App: "helpdesk", Name: "helpdesk", Version: "test", Verifier: noVerifier{},
		ResourceURL:          "https://helpdesk.example.com/mcp",
		AuthorizationServers: []string{"https://id.example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := Register(s, Deps{}); err != nil {
		t.Fatalf("Register: %v", err)
	}
}
