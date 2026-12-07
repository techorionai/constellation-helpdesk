//go:build integration

package services_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.opentelemetry.io/otel/attribute"

	"github.com/techorionai/constellation-helpdesk/resources/test/testserver"
)

// The tests of the MCP tools use the SDK client over HTTP and the live
// dependencies of the test environment. No step uses a mock.

const (
	unknownID = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f"
	mcpCalls  = "constellation.mcp.tool.calls"
)

type bearerTransport struct{ token string }

func (b bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

// mcpConnect opens an MCP session with a token.
func mcpConnect(t *testing.T, srv *testserver.Server, token string) *sdk.ClientSession {
	t.Helper()
	c := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil)
	s, err := c.Connect(context.Background(), &sdk.StreamableClientTransport{
		Endpoint: srv.PublicURL + "/mcp", HTTPClient: &http.Client{Transport: bearerTransport{token}}, DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func mcpCall(t *testing.T, s *sdk.ClientSession, tool string, args any) *sdk.CallToolResult {
	t.Helper()
	res, err := s.CallTool(context.Background(), &sdk.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("call %s: %v", tool, err)
	}
	return res
}

func mcpText(t *testing.T, res *sdk.CallToolResult) string {
	t.Helper()
	if len(res.Content) != 1 {
		t.Fatalf("content items = %d", len(res.Content))
	}
	tc, ok := res.Content[0].(*sdk.TextContent)
	if !ok {
		t.Fatalf("content is %T", res.Content[0])
	}
	return tc.Text
}

// toolErr is the text of a tool result with isError true.
type toolErr struct {
	Code   string `json:"code"`
	Fields []struct {
		Field string `json:"field"`
		Code  string `json:"code"`
	} `json:"fields"`
}

// mcpFail expects a tool result with isError true and returns its error.
func mcpFail(t *testing.T, res *sdk.CallToolResult) toolErr {
	t.Helper()
	if !res.IsError {
		t.Fatalf("the tool result is not an error: %s", mcpText(t, res))
	}
	var e toolErr
	if err := json.Unmarshal([]byte(mcpText(t, res)), &e); err != nil {
		t.Fatalf("the error text is not JSON: %v", err)
	}
	return e
}

// mcpOK expects a tool result with no error and decodes its structured content.
func mcpOK(t *testing.T, res *sdk.CallToolResult, v any) {
	t.Helper()
	if res.IsError {
		t.Fatalf("tool error: %s", mcpText(t, res))
	}
	b, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("structured content %s: %v", b, err)
	}
}

// mcpRaw sends one tools/call request with no session. It gives the HTTP
// response. A refusal of the scope gate is an HTTP 403.
func mcpRaw(t *testing.T, srv *testserver.Server, token, tool string, args any) testserver.Response {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": tool, "arguments": args},
	})
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.PublicURL+"/mcp", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(resp.Body)
	return testserver.Response{Status: resp.StatusCode, Header: resp.Header, Body: data}
}

// auditActions returns the audit entries of an action.
func auditsOf(t *testing.T, r *testserver.StreamReader, action string, n int) []testserver.AuditEntry {
	t.Helper()
	return auditOf(t, r, action, n)
}

// I1: a client with a token of agent-svc lists the tools. Each tool has its
// scopes in _meta.
func TestMCP_I1_ListTools(t *testing.T) {
	srv := started(t)
	s := mcpConnect(t, srv, agentToken(t))
	list, err := s.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"list_customers": customerRead, "get_customer": customerRead, "lookup_customer": customerRead,
		"create_customer": customerWrite, "update_customer": customerWrite,
		"list_tickets": ticketRead, "get_ticket": ticketRead, "create_ticket": ticketWrite, "update_ticket": ticketWrite,
		"list_ticket_messages": ticketRead, "reply_to_ticket": ticketReply,
		"list_sla_policies": ticketRead, "update_sla_policy": slaPolicyWrite,
		"list_teams": ticketRead, "get_team": ticketRead, "create_team": teamWrite, "update_team": teamWrite,
		"delete_team": teamWrite, "list_team_members": ticketRead, "add_team_member": teamWrite,
		"remove_team_member": teamWrite, "assign_ticket": ticketWrite,
	}
	if len(list.Tools) != len(want) {
		t.Fatalf("tools = %d, want %d", len(list.Tools), len(want))
	}
	for _, tool := range list.Tools {
		scopes, _ := tool.Meta["ai.techorion.constellation/requiredScopes"].([]any)
		if len(scopes) != 1 || scopes[0] != want[tool.Name] {
			t.Errorf("tool %s: scopes = %v, want %s", tool.Name, scopes, want[tool.Name])
		}
		wantRO := !strings.HasSuffix(want[tool.Name], ":write") && want[tool.Name] != ticketReply
		if tool.Annotations == nil || tool.Annotations.ReadOnlyHint != wantRO {
			t.Errorf("tool %s: read-only hint is wrong", tool.Name)
		}
	}
}

// I2: create_customer, then create_ticket. The rows, the events, and the audit
// entries are the same as for REST, with the channel mcp in the details.
func TestMCP_I2_CreateCustomerAndTicket(t *testing.T) {
	events, audits := readers(t)
	srv := started(t)
	s := mcpConnect(t, srv, agentToken(t))

	var c customer
	mcpOK(t, mcpCall(t, s, "create_customer", map[string]any{"name": "Ada", "email": "ada@example.com", "phone": "123"}), &c)
	if c.ID == "" || c.Email != "ada@example.com" {
		t.Fatalf("customer = %+v", c)
	}
	var tk ticket
	mcpOK(t, mcpCall(t, s, "create_ticket", map[string]any{"customerId": c.ID, "subject": "Printer", "priority": "high"}), &tk)
	if tk.ID == "" || tk.Status != "open" || tk.Priority != "high" || tk.CustomerID != c.ID {
		t.Fatalf("ticket = %+v", tk)
	}
	if n := count(t, srv, `SELECT count(*) FROM customers`); n != 1 {
		t.Fatalf("customers = %d", n)
	}
	if n := count(t, srv, `SELECT count(*) FROM tickets`); n != 1 {
		t.Fatalf("tickets = %d", n)
	}
	types := map[string]bool{}
	for _, ev := range events.WaitEvents(2) {
		types[ev.Type] = true
		if ev.Actor != "agent-svc" {
			t.Errorf("event actor = %q", ev.Actor)
		}
	}
	if !types["helpdesk.customer.created"] || !types["helpdesk.ticket.created"] {
		t.Fatalf("event types = %v", types)
	}
	entries := testserver.Audit(t, audits.WaitEvents(2))
	for _, e := range entries {
		if e.Actor != "agent-svc" || e.Entry.Result != "success" || e.Entry.Details["channel"] != "mcp" {
			t.Errorf("audit entry = %+v", e)
		}
	}
}

// I3: viewer-svc calls create_ticket and gets 403 with insufficient_scope. One
// denied entry has the channel mcp.
func TestMCP_I3_DeniedWrite(t *testing.T) {
	_, audits := readers(t)
	srv := started(t)
	resp := mcpRaw(t, srv, viewerToken(t), "create_ticket", map[string]any{"customerId": unknownID, "subject": "x"})
	var p problem
	resp.JSON(t, &p)
	if resp.Status != http.StatusForbidden || p.Code != "insufficient_scope" || len(p.MissingScopes) != 1 || p.MissingScopes[0] != ticketWrite {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	entries := testserver.Audit(t, audits.WaitEvents(1))
	e := entries[0]
	if e.Actor != "viewer-svc" || e.Entry.Action != actionTicketCreate || e.Entry.Result != "denied" ||
		e.Entry.Details["channel"] != "mcp" || e.Entry.Target != nil {
		t.Fatalf("audit entry = %+v", e)
	}
	if got := audits.Settle(settle); len(got) != 1 {
		t.Fatalf("audit entries = %d, want 1", len(got))
	}
}

// I4: viewer-svc reads with list_tickets and get_ticket. The results are equal to
// the REST results.
func TestMCP_I4_ReadTools(t *testing.T) {
	srv := started(t)
	agent := agentToken(t)
	c := mustCreate(t, srv, agent, "Ada", "ada@example.com")
	tk := mustTicket(t, srv, agent, c.ID, "Printer", nil)
	s := mcpConnect(t, srv, viewerToken(t))

	var list ticketPage
	mcpOK(t, mcpCall(t, s, "list_tickets", map[string]any{"status": "open"}), &list)
	rest := srv.Do(t, http.MethodGet, "/v1/tickets?status=open", viewerToken(t), nil)
	var restList ticketPage
	rest.JSON(t, &restList)
	if len(list.Items) != 1 || len(restList.Items) != 1 || !reflect.DeepEqual(list.Items[0], restList.Items[0]) {
		t.Fatalf("list = %+v, REST list = %+v", list, restList)
	}
	var got ticket
	mcpOK(t, mcpCall(t, s, "get_ticket", map[string]any{"ticketId": tk.ID}), &got)
	restGet := srv.Do(t, http.MethodGet, "/v1/tickets/"+tk.ID, viewerToken(t), nil)
	var restTicket ticket
	restGet.JSON(t, &restTicket)
	if !reflect.DeepEqual(got, restTicket) {
		t.Fatalf("get = %+v, REST get = %+v", got, restTicket)
	}
	var cs customerPage
	mcpOK(t, mcpCall(t, s, "list_customers", map[string]any{}), &cs)
	var gc customer
	mcpOK(t, mcpCall(t, s, "get_customer", map[string]any{"customerId": c.ID}), &gc)
	if len(cs.Items) != 1 || gc.ID != c.ID || cs.Items[0].ID != c.ID {
		t.Fatalf("customers = %+v, customer = %+v", cs, gc)
	}
	// A page of one item and a next page token.
	mustTicket(t, srv, agent, c.ID, "Second", nil)
	var page ticketPage
	mcpOK(t, mcpCall(t, s, "list_tickets", map[string]any{"pageSize": 1}), &page)
	if len(page.Items) != 1 || page.NextPageToken == "" {
		t.Fatalf("page = %+v", page)
	}
	var next ticketPage
	mcpOK(t, mcpCall(t, s, "list_tickets", map[string]any{"pageSize": 1, "pageToken": page.NextPageToken}), &next)
	if len(next.Items) != 1 || next.Items[0].ID == page.Items[0].ID {
		t.Fatalf("next page = %+v", next)
	}
}

// I5: create_customer with a taken email gives a tool error and one invalid entry
// with the channel mcp.
func TestMCP_I5_EmailTaken(t *testing.T) {
	_, audits := readers(t)
	srv := started(t)
	agent := agentToken(t)
	mustCreate(t, srv, agent, "Ada", "ada@example.com")
	audits.WaitEvents(1)
	s := mcpConnect(t, srv, agent)
	e := mcpFail(t, mcpCall(t, s, "create_customer", map[string]any{"name": "Other", "email": "ADA@example.com"}))
	if e.Code != "customer_email_taken" {
		t.Fatalf("error = %+v", e)
	}
	entries := testserver.Audit(t, audits.WaitEvents(2))
	last := entries[1]
	if last.Entry.Result != "invalid" || last.Entry.Action != actionCreate || last.Entry.Details["channel"] != "mcp" ||
		last.Entry.Details["code"] != "customer_email_taken" {
		t.Fatalf("audit entry = %+v", last)
	}
}

// I6: a token for the audience identity, and a random API token, give 401 with
// resource_metadata.
func TestMCP_I6_Unauthorized(t *testing.T) {
	_, audits := readers(t)
	srv := started(t)
	other := env.Token(t, "helpdesk", "identity", "identity:manifest:publish")
	for label, token := range map[string]string{"audience identity": other, "random API token": randomAPIToken(), "no token": ""} {
		resp := mcpRaw(t, srv, token, "list_customers", map[string]any{})
		if resp.Status != http.StatusUnauthorized || !strings.Contains(resp.Header.Get("WWW-Authenticate"), "resource_metadata=") {
			t.Errorf("%s: status = %d, header = %q", label, resp.Status, resp.Header.Get("WWW-Authenticate"))
		}
	}
	if got := audits.Settle(settle); len(got) != 0 {
		t.Fatalf("audit entries = %d, want 0", len(got))
	}
}

// I7: a read of the link templates resource gives the 2 templates and the base
// URL of the config.
func TestMCP_I7_LinkTemplates(t *testing.T) {
	srv := started(t)
	s := mcpConnect(t, srv, viewerToken(t))
	res, err := s.ReadResource(context.Background(), &sdk.ReadResourceParams{URI: "constellation://helpdesk/link-templates"})
	if err != nil || len(res.Contents) != 1 {
		t.Fatalf("read: %v, %+v", err, res)
	}
	var set struct {
		App       string `json:"app"`
		BaseURL   string `json:"baseUrl"`
		Templates []struct {
			ResourceType string `json:"resourceType"`
			Template     string `json:"template"`
		} `json:"templates"`
	}
	if err := json.Unmarshal([]byte(res.Contents[0].Text), &set); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, tpl := range set.Templates {
		got[tpl.ResourceType] = tpl.Template
	}
	if set.App != "helpdesk" || set.BaseURL != testserver.TestPublicBaseURL || len(got) != 2 ||
		got["ticket"] != "{base_url}/tickets/{id}" || got["customer"] != "{base_url}/customers/{id}" {
		t.Fatalf("link templates = %+v", set)
	}
}

// I8: the protected resource metadata names the resource and the issuer.
func TestMCP_I8_Metadata(t *testing.T) {
	srv := started(t)
	resp := srv.Do(t, http.MethodGet, "/.well-known/oauth-protected-resource/mcp", "", nil)
	var md struct {
		Resource             string   `json:"resource"`
		AuthorizationServers []string `json:"authorization_servers"`
	}
	resp.JSON(t, &md)
	if resp.Status != http.StatusOK || md.Resource != testserver.TestPublicBaseURL+"/mcp" ||
		len(md.AuthorizationServers) != 1 || md.AuthorizationServers[0] != env.IssuerURL {
		t.Fatalf("status = %d, metadata = %+v", resp.Status, md)
	}
}

// I9: the logs of the tool calls have no argument value, no email, no subject,
// and no token.
func TestMCP_I9_LogsHaveNoSecrets(t *testing.T) {
	logger, capture := testserver.NewLogCapture()
	srv := started(t, testserver.WithLogger(logger))
	agent := agentToken(t)
	viewer := viewerToken(t)
	narrow := scopedToken(t, ticketRead)
	secrets := []string{
		"Zelda Fitzgerald", "zelda.secret@example.com", "ZELDA.SECRET@EXAMPLE.COM", "+1-555-0100-ZZ", "Subject-SECRET-Zebra",
		"Zelda Updated-SECRET", "Zora Other", "bad-address-VALUE", "bad-lookup-VALUE", "agent-svc-secret", agent, viewer, narrow,
	}
	s := mcpConnect(t, srv, agent)
	var c customer
	mcpOK(t, mcpCall(t, s, "create_customer", map[string]any{"name": "Zelda Fitzgerald", "email": "zelda.secret@example.com", "phone": "+1-555-0100-ZZ"}), &c)
	var tk ticket
	mcpOK(t, mcpCall(t, s, "create_ticket", map[string]any{"customerId": c.ID, "subject": "Subject-SECRET-Zebra"}), &tk)
	mcpFail(t, mcpCall(t, s, "create_customer", map[string]any{"name": "Zora Other", "email": "ZELDA.SECRET@EXAMPLE.COM"}))
	mcpFail(t, mcpCall(t, s, "create_customer", map[string]any{"name": "Zora Other", "email": 5, "phone": "bad-address-VALUE"}))
	mcpFail(t, mcpCall(t, s, "update_ticket", map[string]any{"ticketId": unknownID, "subject": "Subject-SECRET-Zebra"}))
	mcpFail(t, mcpCall(t, s, "lookup_customer", map[string]any{"email": "bad-lookup-VALUE"}))
	mcpOK(t, mcpCall(t, s, "lookup_customer", map[string]any{"email": "ZELDA.SECRET@EXAMPLE.COM"}), new(customer))
	mcpOK(t, mcpCall(t, s, "update_customer", map[string]any{"customerId": c.ID, "name": "Zelda Updated-SECRET"}), new(customer))
	mcpOK(t, mcpCall(t, s, "list_tickets", map[string]any{"customerId": c.ID}), new(ticketPage))
	mcpOK(t, mcpCall(t, s, "get_ticket", map[string]any{"ticketId": tk.ID}), new(ticket))
	mcpRaw(t, srv, viewer, "create_customer", map[string]any{"name": "Zelda Fitzgerald", "email": "zelda.secret@example.com"})
	mcpRaw(t, srv, narrow, "lookup_customer", map[string]any{"email": "zelda.secret@example.com"})
	mcpRaw(t, srv, randomAPIToken(), "lookup_customer", map[string]any{"email": "zelda.secret@example.com"})
	// 61 refused calls go over the limit of the refused entries.
	for range 61 {
		mcpRaw(t, srv, viewer, "create_ticket", map[string]any{"customerId": c.ID, "subject": "Subject-SECRET-Zebra"})
	}

	text := capture.Text()
	if !strings.Contains(text, "executor") {
		t.Fatalf("the log capture has no record of the calls: %.500s", text)
	}
	for _, secret := range secrets {
		if strings.Contains(text, secret) {
			t.Errorf("the log has the secret %.12q", secret)
		}
	}
}

// I10: a bad value or a missing required property gives invalid_arguments with a
// JSON Pointer, no row change, and one invalid entry. The first entry has the
// target ID.
func TestMCP_I10_InvalidArguments(t *testing.T) {
	_, audits := readers(t)
	srv := started(t)
	agent := agentToken(t)
	c := mustCreate(t, srv, agent, "Ada", "ada@example.com")
	tk := mustTicket(t, srv, agent, c.ID, "Printer", nil)
	audits.WaitEvents(2)
	s := mcpConnect(t, srv, agent)

	e := mcpFail(t, mcpCall(t, s, "update_ticket", map[string]any{"ticketId": tk.ID, "status": "done"}))
	if e.Code != "invalid_arguments" || len(e.Fields) != 1 || e.Fields[0].Field != "/status" {
		t.Fatalf("error = %+v", e)
	}
	e = mcpFail(t, mcpCall(t, s, "create_customer", map[string]any{"name": "No email"}))
	if e.Code != "invalid_arguments" || len(e.Fields) != 1 || e.Fields[0].Field != "/email" {
		t.Fatalf("error = %+v", e)
	}
	var got ticket
	srvGet := srv.Do(t, http.MethodGet, "/v1/tickets/"+tk.ID, agent, nil)
	srvGet.JSON(t, &got)
	if got.Status != "open" || count(t, srv, `SELECT count(*) FROM customers`) != 1 {
		t.Fatalf("the data changed: ticket = %+v", got)
	}
	upd := auditsOf(t, audits, actionTicketUpdate, 1)[0]
	if upd.Entry.Result != "invalid" || upd.Entry.Details["channel"] != "mcp" || upd.Entry.Target == nil || upd.Entry.Target.ID != tk.ID {
		t.Fatalf("update entry = %+v", upd)
	}
	cre := auditsOf(t, audits, actionCreate, 2)
	last := cre[len(cre)-1]
	if last.Entry.Result != "invalid" || last.Entry.Details["channel"] != "mcp" || last.Entry.Target != nil {
		t.Fatalf("create entry = %+v", last)
	}
}

// I11: a domain refusal writes an invalid entry with the target ID.
func TestMCP_I11_DomainRefusals(t *testing.T) {
	_, audits := readers(t)
	srv := started(t)
	agent := agentToken(t)
	c := mustCreate(t, srv, agent, "Ada", "ada@example.com")
	audits.WaitEvents(1)
	s := mcpConnect(t, srv, agent)

	e := mcpFail(t, mcpCall(t, s, "update_ticket", map[string]any{"ticketId": unknownID, "status": "closed"}))
	if e.Code != "ticket_not_found" {
		t.Fatalf("error = %+v", e)
	}
	ent := auditsOf(t, audits, actionTicketUpdate, 1)[0]
	if ent.Entry.Result != "invalid" || ent.Entry.Target == nil || ent.Entry.Target.ID != unknownID || ent.Entry.Details["channel"] != "mcp" {
		t.Fatalf("entry = %+v", ent)
	}
	e = mcpFail(t, mcpCall(t, s, "update_customer", map[string]any{"customerId": c.ID}))
	if e.Code != "empty_update" {
		t.Fatalf("error = %+v", e)
	}
	ent = auditsOf(t, audits, actionUpdate, 1)[0]
	if ent.Entry.Result != "invalid" || ent.Entry.Details["code"] != "empty_update" || ent.Entry.Details["channel"] != "mcp" {
		t.Fatalf("entry = %+v", ent)
	}
	e = mcpFail(t, mcpCall(t, s, "get_customer", map[string]any{"customerId": unknownID}))
	if e.Code != "customer_not_found" {
		t.Fatalf("error = %+v", e)
	}
	e = mcpFail(t, mcpCall(t, s, "create_ticket", map[string]any{"customerId": unknownID, "subject": "x"}))
	if e.Code != "customer_unknown" {
		t.Fatalf("error = %+v", e)
	}
}

// I12: a token with no customer scope gets 403 for get_customer and no audit
// entry. viewer-svc gets 403 for update_ticket and one denied entry with the
// target ID. The identity fixture gives no token with a helpdesk scope to
// noroles-svc, so a token of agent-svc with fewer scopes is the caller with no
// customer scope.
func TestMCP_I12_ForbiddenCalls(t *testing.T) {
	_, audits := readers(t)
	srv := started(t)
	resp := mcpRaw(t, srv, scopedToken(t, ticketRead), "get_customer", map[string]any{"customerId": unknownID})
	if resp.Status != http.StatusForbidden {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	if got := audits.Settle(settle); len(got) != 0 {
		t.Fatalf("audit entries = %d, want 0", len(got))
	}
	resp = mcpRaw(t, srv, viewerToken(t), "update_ticket", map[string]any{"ticketId": unknownID, "status": "closed"})
	if resp.Status != http.StatusForbidden {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	e := testserver.Audit(t, audits.WaitEvents(1))[0]
	if e.Entry.Result != "denied" || e.Entry.Action != actionTicketUpdate || e.Entry.Target == nil || e.Entry.Target.ID != unknownID ||
		e.Entry.Details["channel"] != "mcp" {
		t.Fatalf("entry = %+v", e)
	}
	// A bad ID is not in the audit trail.
	mcpRaw(t, srv, viewerToken(t), "update_ticket", map[string]any{"ticketId": "not-an-id-VALUE"})
	e = testserver.Audit(t, audits.WaitEvents(2))[1]
	if e.Entry.Target != nil || strings.Contains(string(e.Data), "not-an-id-VALUE") {
		t.Fatalf("entry = %s", e.Data)
	}
}

// I13: 61 refused create_ticket calls of viewer-svc write 60 denied entries. All
// 61 calls get 403.
func TestMCP_I13_RefusedLimit(t *testing.T) {
	_, audits := readers(t)
	srv := started(t)
	viewer := viewerToken(t)
	for i := range 61 {
		resp := mcpRaw(t, srv, viewer, "create_ticket", map[string]any{"customerId": unknownID, "subject": "x"})
		if resp.Status != http.StatusForbidden {
			t.Fatalf("call %d: status = %d, want 403", i+1, resp.Status)
		}
	}
	entries := testserver.Audit(t, audits.WaitEvents(60))
	for _, e := range entries {
		if e.Entry.Result != "denied" || e.Entry.Action != actionTicketCreate {
			t.Fatalf("entry = %+v", e.Entry)
		}
	}
	if got := audits.Settle(settle); len(got) != 60 {
		t.Fatalf("audit entries = %d after the settle time, want 60", len(got))
	}
}

// I14: the schemas of tools/list have the enum, the maximum length, and the
// properties of the contract.
func TestMCP_I14_Schemas(t *testing.T) {
	srv := started(t)
	s := mcpConnect(t, srv, viewerToken(t))
	list, err := s.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	schemas := map[string]map[string]any{}
	for _, tool := range list.Tools {
		b, _ := json.Marshal(tool.InputSchema)
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		schemas[tool.Name] = m
	}
	prop := func(tool, name string) map[string]any {
		p, _ := schemas[tool]["properties"].(map[string]any)
		m, _ := p[name].(map[string]any)
		return m
	}
	status := prop("update_ticket", "status")
	if enum, _ := status["enum"].([]any); len(enum) != 4 {
		t.Errorf("status schema = %v", status)
	}
	if subject := prop("update_ticket", "subject"); subject["maxLength"] != float64(200) {
		t.Errorf("subject schema = %v", subject)
	}
	if email := prop("lookup_customer", "email"); email["maxLength"] != float64(254) || email["minLength"] != float64(1) {
		t.Errorf("email schema = %v", email)
	}
	if prop("list_customers", "email") != nil {
		t.Error("list_customers has an email property")
	}
}

// I15: the counter of the tool calls has the outcomes success, denied, and invalid.
func TestMCP_I15_Counter(t *testing.T) {
	srv := started(t)
	outcome := func(tool, o string) int64 {
		return counterValue(t, mcpCalls, attribute.String("tool", tool), attribute.String("outcome", o))
	}
	okBefore := outcome("list_customers", "success")
	deniedBefore := outcome("create_ticket", "denied")
	invalidBefore := outcome("create_customer", "invalid")

	s := mcpConnect(t, srv, agentToken(t))
	mcpOK(t, mcpCall(t, s, "list_customers", map[string]any{}), new(customerPage))
	mcpRaw(t, srv, viewerToken(t), "create_ticket", map[string]any{"customerId": unknownID, "subject": "x"})
	mcpFail(t, mcpCall(t, s, "create_customer", map[string]any{"name": "No email"}))

	if d := outcome("list_customers", "success") - okBefore; d != 1 {
		t.Errorf("success delta = %d", d)
	}
	if d := outcome("create_ticket", "denied") - deniedBefore; d != 1 {
		t.Errorf("denied delta = %d", d)
	}
	if d := outcome("create_customer", "invalid") - invalidBefore; d != 1 {
		t.Errorf("invalid delta = %d", d)
	}
}

// I16: lookup_customer finds a customer with the email as stored and in upper
// case, and gives customer_not_found for an unknown email. The calls write no
// event and no audit entry.
func TestMCP_I16_Lookup(t *testing.T) {
	events, audits := readers(t)
	srv := started(t)
	agent := agentToken(t)
	c := mustCreate(t, srv, agent, "Ada", "Ada.Lovelace@Example.com")
	events.WaitEvents(1)
	audits.WaitEvents(1)
	s := mcpConnect(t, srv, viewerToken(t))

	for _, email := range []string{"Ada.Lovelace@Example.com", "ADA.LOVELACE@EXAMPLE.COM"} {
		var got customer
		mcpOK(t, mcpCall(t, s, "lookup_customer", map[string]any{"email": email}), &got)
		rest := lookup(t, srv, viewerToken(t), email)
		var restCustomer customer
		rest.JSON(t, &restCustomer)
		if got.ID != c.ID || got.Email != "Ada.Lovelace@Example.com" || got.ID != restCustomer.ID || got.Name != restCustomer.Name ||
			!got.CreatedAt.Equal(restCustomer.CreatedAt) {
			t.Fatalf("lookup of %q = %+v, REST = %+v", email, got, restCustomer)
		}
	}
	e := mcpFail(t, mcpCall(t, s, "lookup_customer", map[string]any{"email": "nobody@example.com"}))
	if e.Code != "customer_not_found" {
		t.Fatalf("error = %+v", e)
	}
	if got := events.Settle(settle); len(got) != 1 {
		t.Fatalf("events = %d, want 1 (the create)", len(got))
	}
	if got := audits.Events(); len(got) != 1 {
		t.Fatalf("audit entries = %d, want 1 (the create)", len(got))
	}
}

// I17: a missing, an empty, a too long, and a bad email give invalid_arguments
// with a field error at /email. No result text has the value. No audit entry.
func TestMCP_I17_LookupBadInput(t *testing.T) {
	_, audits := readers(t)
	srv := started(t)
	s := mcpConnect(t, srv, agentToken(t))
	long := strings.Repeat("a", 255)
	cases := map[string]map[string]any{
		"no email":       {},
		"empty email":    {"email": ""},
		"email of 255":   {"email": long},
		"not an address": {"email": "not-an-address"},
		"display name":   {"email": `"A" <a@b.example>`},
	}
	for name, args := range cases {
		res := mcpCall(t, s, "lookup_customer", args)
		e := mcpFail(t, res)
		if e.Code != "invalid_arguments" || len(e.Fields) != 1 || e.Fields[0].Field != "/email" {
			t.Errorf("%s: error = %+v", name, e)
		}
		text := mcpText(t, res)
		for _, v := range []string{"not-an-address", "a@b.example", long} {
			if strings.Contains(text, v) {
				t.Errorf("%s: the result text has the value %.12q", name, v)
			}
		}
	}
	if got := audits.Settle(settle); len(got) != 0 {
		t.Fatalf("audit entries = %d, want 0", len(got))
	}
}

// I18: a token with no customer read scope gets 403 insufficient_scope for
// lookup_customer and no audit entry. The identity fixture gives noroles-svc no
// token with a helpdesk scope, so a token of agent-svc with fewer scopes is the
// caller.
func TestMCP_I18_LookupForbidden(t *testing.T) {
	_, audits := readers(t)
	srv := started(t)
	resp := mcpRaw(t, srv, scopedToken(t, ticketRead), "lookup_customer", map[string]any{"email": "ada@example.com"})
	var p problem
	resp.JSON(t, &p)
	if resp.Status != http.StatusForbidden || p.Code != "insufficient_scope" {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	if got := audits.Settle(settle); len(got) != 0 {
		t.Fatalf("audit entries = %d, want 0", len(got))
	}
}
