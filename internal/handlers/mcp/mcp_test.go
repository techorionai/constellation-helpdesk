package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/techorionai/constellation-platform-go/audit"
	"github.com/techorionai/constellation-platform-go/auth"
	"github.com/techorionai/constellation-platform-go/mcpserver"
	"gopkg.in/yaml.v3"

	"github.com/techorionai/constellation-helpdesk/api/openapi"
	"github.com/techorionai/constellation-helpdesk/internal/app/commands"
	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
)

// rawSpec reads the OpenAPI file as plain maps, without the code under test.
func rawSpec(t *testing.T) map[string]any {
	t.Helper()
	var root map[string]any
	if err := yaml.Unmarshal(openapi.Spec, &root); err != nil {
		t.Fatal(err)
	}
	return root
}

// deref follows a local $ref with a plain walk.
func deref(t *testing.T, root map[string]any, node any) map[string]any {
	t.Helper()
	m, _ := node.(map[string]any)
	for {
		ref, ok := m["$ref"].(string)
		if !ok {
			return m
		}
		var cur any = root
		for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
			cur = cur.(map[string]any)[part]
		}
		m, _ = cur.(map[string]any)
	}
}

// flatten gives the keywords of a property schema, with allOf merged.
func flatten(t *testing.T, root map[string]any, node any) map[string]any {
	t.Helper()
	m := deref(t, root, node)
	out := map[string]any{}
	if all, ok := m["allOf"].([]any); ok {
		for _, part := range all {
			for k, v := range flatten(t, root, part) {
				out[k] = v
			}
		}
	}
	for k, v := range m {
		if k != "allOf" {
			out[k] = v
		}
	}
	return out
}

func findOperation(t *testing.T, root map[string]any, id string) map[string]any {
	t.Helper()
	for _, item := range root["paths"].(map[string]any) {
		for _, op := range item.(map[string]any) {
			if m, ok := op.(map[string]any); ok && m["operationId"] == id {
				return m
			}
		}
	}
	t.Fatalf("operation %s is not in the OpenAPI file", id)
	return nil
}

func ptrInt(p *int) any {
	if p == nil {
		return nil
	}
	return float64(*p)
}

func ptrFloat(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}

// compareProperty compares the checked keywords of a tool property with the
// keywords of the contract.
func compareProperty(t *testing.T, tool, name string, got *jsonschema.Schema, want map[string]any) {
	t.Helper()
	norm := func(v any) any {
		switch n := v.(type) {
		case int:
			return float64(n)
		case int64:
			return float64(n)
		}
		return v
	}
	checks := []struct {
		key string
		got any
	}{
		{"type", nilIfEmpty(got.Type)},
		{"format", nilIfEmpty(got.Format)},
		{"pattern", nilIfEmpty(got.Pattern)},
		{"minLength", ptrInt(got.MinLength)},
		{"maxLength", ptrInt(got.MaxLength)},
		{"minimum", ptrFloat(got.Minimum)},
		{"maximum", ptrFloat(got.Maximum)},
	}
	for _, c := range checks {
		if w := norm(want[c.key]); !reflect.DeepEqual(c.got, w) {
			t.Errorf("%s.%s: %s = %v, want %v", tool, name, c.key, c.got, w)
		}
	}
	var enum []any
	enum = append(enum, got.Enum...)
	wantEnum, _ := want["enum"].([]any)
	if !reflect.DeepEqual(enum, wantEnum) {
		t.Errorf("%s.%s: enum = %v, want %v", tool, name, enum, wantEnum)
	}
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// U2: each tool schema against the parameters, the request body, and the
// response of its operation.
func TestU2_ToolSchemas(t *testing.T) {
	root := rawSpec(t)
	ops, err := loadOperations(openapi.Spec)
	if err != nil {
		t.Fatal(err)
	}
	for _, def := range toolDefs {
		t.Run(def.Name, func(t *testing.T) {
			op := ops[def.Operation]
			raw := findOperation(t, root, def.Operation)

			want := map[string]map[string]any{}
			wantRequired := map[string]bool{}
			for _, p := range raw["parameters"].([]any) {
				param := deref(t, root, p)
				name := param["name"].(string)
				// The header Idempotency-Key is the argument idempotencyKey.
				if name == "Idempotency-Key" {
					name = "idempotencyKey"
				}
				want[name] = flatten(t, root, param["schema"])
				if req, _ := param["required"].(bool); req {
					wantRequired[name] = true
				}
			}
			if body, ok := raw["requestBody"].(map[string]any); ok {
				schema := deref(t, root, body["content"].(map[string]any)["application/json"].(map[string]any)["schema"])
				for name, p := range schema["properties"].(map[string]any) {
					want[name] = flatten(t, root, p)
				}
				reqList, _ := schema["required"].([]any)
				for _, r := range reqList {
					wantRequired[r.(string)] = true
				}
			}

			if op.Input.Type != "object" {
				t.Fatalf("input type = %q", op.Input.Type)
			}
			var gotNames, wantNames []string
			for n := range op.Input.Properties {
				gotNames = append(gotNames, n)
			}
			for n := range want {
				wantNames = append(wantNames, n)
			}
			sort.Strings(gotNames)
			sort.Strings(wantNames)
			if !reflect.DeepEqual(gotNames, wantNames) {
				t.Fatalf("properties = %v, want %v", gotNames, wantNames)
			}
			var gotRequired, wantReq []string
			gotRequired = append(gotRequired, op.Input.Required...)
			for n := range wantRequired {
				wantReq = append(wantReq, n)
			}
			sort.Strings(gotRequired)
			sort.Strings(wantReq)
			if !reflect.DeepEqual(gotRequired, wantReq) {
				t.Fatalf("required = %v, want %v", gotRequired, wantReq)
			}
			for name, w := range want {
				compareProperty(t, def.Name, name, op.Input.Properties[name], w)
			}

			// The output schema is the schema of the success response.
			if _, noContent := raw["responses"].(map[string]any)["204"]; noContent {
				// U15: a 204 response has the closed empty object as output schema.
				if op.Output == nil || op.Output.Type != "object" || len(op.Output.Properties) != 0 ||
					op.Output.AdditionalProperties == nil || op.Output.AdditionalProperties.Not == nil {
					t.Fatalf("output schema of a 204 operation = %+v", op.Output)
				}
				return
			}
			code := "200"
			for _, c := range []string{"201", "202"} {
				if _, ok := raw["responses"].(map[string]any)[c]; ok {
					code = c
				}
			}
			resp := deref(t, root, raw["responses"].(map[string]any)[code])
			wantOut := deref(t, root, resp["content"].(map[string]any)["application/json"].(map[string]any)["schema"])
			if op.Output == nil || op.Output.Type != "object" {
				t.Fatalf("output schema = %+v", op.Output)
			}
			var gotOut []string
			for n := range op.Output.Properties {
				gotOut = append(gotOut, n)
			}
			var wantOutNames []string
			for n := range wantOut["properties"].(map[string]any) {
				wantOutNames = append(wantOutNames, n)
			}
			sort.Strings(gotOut)
			sort.Strings(wantOutNames)
			if !reflect.DeepEqual(gotOut, wantOutNames) {
				t.Fatalf("output properties = %v, want %v", gotOut, wantOutNames)
			}
			for name, p := range wantOut["properties"].(map[string]any) {
				if _, nested := flatten(t, root, p)["properties"]; nested {
					continue
				}
				if items, ok := flatten(t, root, p)["items"]; ok && items != nil {
					continue
				}
				compareProperty(t, def.Name+" output", name, op.Output.Properties[name], flatten(t, root, p))
			}

			// Each schema must resolve, as AddTool needs.
			if _, err := op.Input.Resolve(nil); err != nil {
				t.Fatalf("input schema does not resolve: %v", err)
			}
			if _, err := op.Output.Resolve(nil); err != nil {
				t.Fatalf("output schema does not resolve: %v", err)
			}
		})
	}

	t.Run("D2a properties", func(t *testing.T) {
		props := func(op string) map[string]*jsonschema.Schema { return ops[op].Input.Properties }
		for _, tc := range []struct {
			op   string
			want []string
		}{
			{"Customers_get", []string{"customerId"}},
			{"Customers_update", []string{"customerId", "name", "email", "phone"}},
			{"Tickets_get", []string{"ticketId"}},
			{"Tickets_update", []string{"ticketId", "subject", "description", "priority", "status"}},
			// U11: the filter slaBreached and the SLA policy arguments.
			{"Tickets_list", []string{"status", "priority", "customerId", "slaBreached", "teamId", "assigneeId", "pageToken", "pageSize"}},
			// U14: the arguments of the team tools and of assign_ticket.
			{"Teams_list", []string{"pageToken", "pageSize"}},
			{"Teams_get", []string{"teamId"}},
			{"Teams_create", []string{"name", "description"}},
			{"Teams_update", []string{"teamId", "name", "description"}},
			{"Teams_delete", []string{"teamId"}},
			{"TeamMembers_list", []string{"teamId"}},
			{"TeamMembers_add", []string{"teamId", "principalId", "principalType"}},
			{"TeamMembers_remove", []string{"teamId", "principalId"}},
			{"Tickets_assign", []string{"ticketId", "teamId", "assigneeId"}},
			{"SlaPolicies_update", []string{"priority", "firstResponseMinutes", "resolutionMinutes"}},
			{"SlaPolicies_list", []string{}},
			{"Customers_list", []string{"pageToken", "pageSize"}},
			{"Customers_create", []string{"name", "email", "phone"}},
			{"Tickets_create", []string{"subject", "description", "priority", "customerId"}},
		} {
			for _, name := range tc.want {
				if props(tc.op)[name] == nil {
					t.Errorf("%s has no property %s", tc.op, name)
				}
			}
			if len(props(tc.op)) != len(tc.want) {
				t.Errorf("%s has %d properties, want %d", tc.op, len(props(tc.op)), len(tc.want))
			}
		}
		if _, has := props("Customers_list")["email"]; has {
			t.Error("list_customers has an email property")
		}
		lookup := ops["Customers_lookup"].Input
		email := lookup.Properties["email"]
		if len(lookup.Required) != 1 || lookup.Required[0] != "email" || email == nil ||
			email.MinLength == nil || *email.MinLength != 1 || email.MaxLength == nil || *email.MaxLength != 254 {
			t.Errorf("lookup_customer input = %+v", lookup)
		}
	})
}

// U3: the scopes of the tools against x-required-scopes of the embedded spec.
func TestU3_ToolScopes(t *testing.T) {
	ops, err := loadOperations(openapi.Spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(toolDefs) != 22 {
		t.Fatalf("tools = %d, want 22", len(toolDefs))
	}
	seen := map[string]bool{}
	for _, def := range toolDefs {
		op, ok := ops[def.Operation]
		if !ok {
			t.Errorf("tool %s: no operation %s", def.Name, def.Operation)
			continue
		}
		if !reflect.DeepEqual(def.Scopes, op.Scopes) {
			t.Errorf("tool %s: scopes = %v, want %v", def.Name, def.Scopes, op.Scopes)
		}
		// A write tool has a scope of the write scope list, and has audit data.
		isWrite := strings.HasSuffix(def.Scopes[0], ":write") || def.Scopes[0] == "helpdesk:ticket:reply"
		if isWrite != def.write() {
			t.Errorf("tool %s: write = %v, scopes = %v", def.Name, def.write(), def.Scopes)
		}
		seen[def.Operation] = true
	}
	// Each operation of the contract has a tool.
	for id := range ops {
		if !seen[id] {
			t.Errorf("operation %s has no tool", id)
		}
	}
}

// U4: the error map.
func TestU4_ErrorMap(t *testing.T) {
	te := func(t *testing.T, err error) *mcpserver.ToolError {
		t.Helper()
		var out *mcpserver.ToolError
		if !errors.As(err, &out) {
			t.Fatalf("error = %v, want a ToolError", err)
		}
		return out
	}
	t.Run("domain conflict", func(t *testing.T) {
		got := te(t, toolError(ToolCreateCustomer, apperrors.NewConflict("customer_email_taken", "Another customer has this email address.")))
		if got.Code != "customer_email_taken" || len(got.Fields) != 0 {
			t.Fatalf("error = %+v", got)
		}
	})
	t.Run("validation with two fields", func(t *testing.T) {
		got := te(t, toolError(ToolCreateCustomer, &apperrors.ValidationError{Code: "validation_failed", Fields: []apperrors.FieldError{
			{Field: "/name", Code: "required", Message: "m1"}, {Field: "/email", Code: "too_long", Message: "m2"},
		}}))
		if got.Code != "validation_failed" || len(got.Fields) != 2 || got.Fields[0].Field != "/name" || got.Fields[1].Field != "/email" {
			t.Fatalf("error = %+v", got)
		}
	})
	t.Run("unavailable", func(t *testing.T) {
		got := te(t, toolError(ToolGetTicket, apperrors.NewUnavailable()))
		if got.Code != "unavailable" {
			t.Fatalf("error = %+v", got)
		}
	})
	t.Run("lookup address error", func(t *testing.T) {
		const value = "secret-value@example.com"
		got := te(t, toolError(ToolLookupCustomer, apperrors.NewBadRequest("invalid_request", "The request is not valid.")))
		if got.Code != "invalid_arguments" || len(got.Fields) != 1 || got.Fields[0].Field != "/email" {
			t.Fatalf("error = %+v", got)
		}
		b, _ := json.Marshal(got)
		if strings.Contains(string(b), value) {
			t.Fatalf("the error has the value: %s", b)
		}
	})
	t.Run("lookup not found", func(t *testing.T) {
		got := te(t, toolError(ToolLookupCustomer, apperrors.NewNotFound("customer_not_found", "The customer does not exist.")))
		if got.Code != "customer_not_found" {
			t.Fatalf("error = %+v", got)
		}
	})
	t.Run("other error stays", func(t *testing.T) {
		in := errors.New("boom")
		if got := toolError(ToolGetTicket, in); !errors.Is(got, in) {
			t.Fatalf("error = %v", got)
		}
	})
}

// U5: the link templates of the config.
func TestU5_LinkTemplates(t *testing.T) {
	set := LinkTemplates("https://helpdesk.example.com")
	if set.App != "helpdesk" || set.BaseURL != "https://helpdesk.example.com" || len(set.Templates) != 2 {
		t.Fatalf("set = %+v", set)
	}
	if err := set.Validate("helpdesk"); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"ticket": "{base_url}/tickets/{id}", "customer": "{base_url}/customers/{id}"}
	for _, tpl := range set.Templates {
		if want[tpl.ResourceType] != tpl.Template {
			t.Errorf("template %+v", tpl)
		}
	}
	if err := LinkTemplates("http://localhost:8081").Validate("helpdesk"); err != nil {
		t.Fatal(err)
	}
}

// U7: the target ID rule of the hooks.
func TestU7_TargetRule(t *testing.T) {
	const id = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f"
	update, _ := defByName(ToolUpdateTicket)
	create, _ := defByName(ToolCreateTicket)
	cases := []struct {
		name    string
		def     toolDef
		args    string
		wantID  string
		wantTyp string
	}{
		{"valid ID", update, fmt.Sprintf(`{"ticketId":%q,"status":"done"}`, id), id, "ticket"},
		{"no ID", update, `{"status":"done"}`, "", "ticket"},
		{"bad ID", update, `{"ticketId":"abc"}`, "", "ticket"},
		{"ID with upper case is kept lower case", update, fmt.Sprintf(`{"ticketId":%q}`, strings.ToUpper(id)), id, "ticket"},
		{"ID is a number", update, `{"ticketId":5}`, "", "ticket"},
		{"not an object", update, `[1,2]`, "", "ticket"},
		{"null", update, `null`, "", "ticket"},
		{"create", create, fmt.Sprintf(`{"customerId":%q}`, id), "", "ticket"},
		{"duplicate ID key, other value", update, fmt.Sprintf(`{"ticketId":%q,"ticketId":"0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e00"}`, id), "", "ticket"},
		{"duplicate ID key, same value", update, fmt.Sprintf(`{"ticketId":%q,"ticketId":%q}`, id, id), "", "ticket"},
		{"duplicate other key", update, fmt.Sprintf(`{"ticketId":%q,"status":"a","status":"b"}`, id), id, "ticket"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			typ, got := target(tc.def, json.RawMessage(tc.args))
			if typ != tc.wantTyp || got != tc.wantID {
				t.Fatalf("target = %q %q, want %q %q", typ, got, tc.wantTyp, tc.wantID)
			}
		})
	}
}

// The hooks write one entry for a write tool and no entry for a read tool. The
// entry has the action of the tool and the channel in the context.
func TestHooksWriteOnlyForWriteTools(t *testing.T) {
	var got []commands.Refused
	var channelOK bool
	onRefused, onInvalid := Hooks(func(ctx context.Context, _ auth.Principal, f commands.Refused) {
		got = append(got, f)
		channelOK = commands.ChannelOf(ctx) == commands.ChannelMCP
	})
	ctx := auth.ContextWithPrincipal(context.Background(), auth.Principal{ID: "p1"})
	onRefused(ctx, mcpserver.Refusal{Tool: ToolListTickets, Missing: []string{"helpdesk:ticket:read"}})
	onInvalid(ctx, mcpserver.Refusal{Tool: ToolGetCustomer})
	onInvalid(ctx, mcpserver.Refusal{Tool: "unknown"})
	if len(got) != 0 {
		t.Fatalf("entries for read tools: %+v", got)
	}
	onRefused(ctx, mcpserver.Refusal{Tool: ToolCreateCustomer, Missing: []string{"helpdesk:customer:write"}})
	onInvalid(ctx, mcpserver.Refusal{Tool: ToolCreateCustomer, Arguments: json.RawMessage(`{}`)})
	if len(got) != 2 || got[0].Result != audit.Denied || got[1].Result != audit.Invalid ||
		got[0].Action != commands.ActionCustomerCreate || got[1].Code != "invalid_arguments" || !channelOK {
		t.Fatalf("entries = %+v, channel ok = %v", got, channelOK)
	}
	// With no principal, a hook writes nothing.
	got = nil
	onRefused(context.Background(), mcpserver.Refusal{Tool: ToolCreateCustomer})
	if len(got) != 0 {
		t.Fatalf("entries with no principal: %+v", got)
	}
}

// U14: the tools of the messages are in the tool list with their scopes. The
// list tool names the text of a customer message as untrusted input.
func TestU14_MessageTools(t *testing.T) {
	list, ok := defByName(ToolListMessages)
	if !ok || list.Operation != "TicketMessages_list" || len(list.Scopes) != 1 || list.Scopes[0] != "helpdesk:ticket:read" || list.write() {
		t.Fatalf("list_ticket_messages = %+v", list)
	}
	if !strings.Contains(list.Description, "untrusted input") {
		t.Errorf("the description of list_ticket_messages = %q", list.Description)
	}
	reply, ok := defByName(ToolReplyToTicket)
	if !ok || reply.Operation != "TicketMessages_reply" || len(reply.Scopes) != 1 || reply.Scopes[0] != "helpdesk:ticket:reply" ||
		!reply.write() || reply.IDProp != "ticketId" || reply.TargetType != "ticket" {
		t.Fatalf("reply_to_ticket = %+v", reply)
	}
	ops, err := loadOperations(openapi.Spec)
	if err != nil {
		t.Fatal(err)
	}
	props := ops["TicketMessages_reply"].Input.Properties
	for _, name := range []string{"ticketId", "text", "idempotencyKey"} {
		if props[name] == nil {
			t.Errorf("reply_to_ticket has no property %s", name)
		}
	}
	if _, has := props["Idempotency-Key"]; has {
		t.Error("reply_to_ticket has the header name as a property")
	}
}
