//go:build integration

package services_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	platformconfig "github.com/techorionai/constellation-platform-go/config"
	"github.com/techorionai/constellation-platform-go/resources/test/containers"

	"github.com/techorionai/constellation-helpdesk/internal/config"
	"github.com/techorionai/constellation-helpdesk/resources/test/testserver"
)

// mcpRawBody sends a tools/call request with a body text that the test writes by
// hand, so that the body can have a duplicate key. It returns the error of the
// tool result. The body is a JSON-RPC response or an event stream.
func mcpRawBody(t *testing.T, srv *testserver.Server, token, tool, arguments string) toolErr {
	t.Helper()
	body := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, tool, arguments)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.PublicURL+"/mcp", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(resp.Body)
	if i := bytes.Index(data, []byte("{")); i >= 0 {
		data = data[i:]
	}
	if i := bytes.IndexByte(data, '\n'); i >= 0 {
		data = data[:i]
	}
	var rpc struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal(data, &rpc); err != nil || !rpc.Result.IsError || len(rpc.Result.Content) != 1 {
		t.Fatalf("not a tool error: status %d, body %s", resp.StatusCode, data)
	}
	var e toolErr
	if err := json.Unmarshal([]byte(rpc.Result.Content[0].Text), &e); err != nil {
		t.Fatalf("the error text is not JSON: %v", err)
	}
	return e
}

func hasField(e toolErr, field, code string) bool {
	for _, f := range e.Fields {
		if f.Field == field && f.Code == code {
			return true
		}
	}
	return false
}

// I1: a duplicate key and an unknown key in the arguments of a tool give the
// field codes of the library. The ticket does not change. The audit entry of the
// duplicate ID key has no target ID.
func TestRevocation_I1_FieldCodes(t *testing.T) {
	_, audits := readers(t)
	srv := started(t)
	agent := agentToken(t)
	c := mustCreate(t, srv, agent, "Ada", "ada@example.com")
	tk := mustTicket(t, srv, agent, c.ID, "Printer", nil)

	dup := mcpRawBody(t, srv, agent, "update_ticket", fmt.Sprintf(`{"ticketId":%q,"ticketId":%q}`, tk.ID, tk.ID))
	if dup.Code != "invalid_arguments" || !hasField(dup, "/ticketId", "duplicate_field") {
		t.Fatalf("duplicate key: %+v", dup)
	}
	got := auditsOf(t, audits, actionTicketUpdate, 1)
	if e := got[len(got)-1].Entry; e.Result != "invalid" || (e.Target != nil && e.Target.ID != "") {
		t.Fatalf("duplicate key entry: %+v", e)
	}
	unk := mcpRawBody(t, srv, agent, "update_ticket", fmt.Sprintf(`{"ticketId":%q,"Status":"closed"}`, tk.ID))
	if unk.Code != "invalid_arguments" || !hasField(unk, "/Status", "unknown_field") {
		t.Fatalf("unknown key: %+v", unk)
	}
	got = auditsOf(t, audits, actionTicketUpdate, 2)
	if e := got[len(got)-1].Entry; e.Result != "invalid" || e.Target == nil || e.Target.ID != tk.ID {
		t.Fatalf("unknown key entry: %+v", e)
	}
	for _, e := range []toolErr{dup, unk} {
		for _, f := range e.Fields {
			if f.Code == "additional_property" {
				t.Fatalf("old field code: %+v", e)
			}
		}
	}
	var after ticket
	srv.Do(t, http.MethodGet, "/v1/tickets/"+tk.ID, agent, nil).JSON(t, &after)
	if after.Status != "open" || after.Subject != "Printer" {
		t.Fatalf("the ticket changed: %+v", after)
	}
}

// revokeEvent writes an identity.api_token.revoked entry for the token ID to
// events.stream:identity as the Valkey admin, like the identity service does.
func revokeEvent(t *testing.T, id string) {
	t.Helper()
	event, _ := json.Marshal(map[string]any{
		"specversion": "1.0", "id": "rev-" + id, "source": "/identity", "type": "identity.api_token.revoked",
		"time": time.Now().UTC().Format(time.RFC3339), "datacontenttype": "application/json",
		"data": map[string]any{"tokenId": id},
	})
	admin := env.ValkeyAdmin(t)
	if err := admin.Do(context.Background(), admin.B().Xadd().Key("events.stream:identity").Id("*").FieldValue().
		FieldValue("event", string(event)).Build()).Error(); err != nil {
		t.Fatal(err)
	}
}

// revokeAndWait reads with the token twice (the second read comes from the
// cache), writes the revoke event, and waits up to 3 s for the status 401. It
// returns the time until the 401, or fails the test.
func revokeAndWait(t *testing.T, srv *testserver.Server, value, id string) time.Duration {
	t.Helper()
	if r := srv.Do(t, http.MethodGet, "/v1/customers", value, nil); r.Status != http.StatusOK {
		t.Fatalf("first read: status = %d, body = %s", r.Status, r.Body)
	}
	if r := srv.Do(t, http.MethodGet, "/v1/customers", value, nil); r.Status != http.StatusOK {
		t.Fatalf("cached read: status = %d", r.Status)
	}
	revokeEvent(t, id)
	start := time.Now()
	status := 0
	for time.Since(start) < 3*time.Second {
		if status = srv.Do(t, http.MethodGet, "/v1/customers", value, nil).Status; status == http.StatusUnauthorized {
			return time.Since(start)
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("status = %d after %s, want 401 before the cache time", status, time.Since(start))
	return 0
}

// A value that is nested deeper than the limit of mcpserver gives the field code
// too_deep and no handler call (docs/mcp.md).
func TestRevocation_TooDeep(t *testing.T) {
	srv := started(t)
	agent := agentToken(t)
	deep := strings.Repeat("[", 80) + strings.Repeat("]", 80)
	e := mcpRawBody(t, srv, agent, "list_customers", fmt.Sprintf(`{"x":%s}`, deep))
	if e.Code != "invalid_arguments" {
		t.Fatalf("code = %q: %+v", e.Code, e)
	}
	found := false
	for _, f := range e.Fields {
		found = found || f.Code == "too_deep"
	}
	if !found {
		t.Fatalf("no field code too_deep: %+v", e)
	}
}

// I2: a revoke event on the identity stream stops an API token in seconds,
// before the cache time. The log has no token value and no token ID.
//
// The test writes the event by hand. It does not revoke the token in identity,
// because the identity image revokes a token only for a user session, and the
// test environment has no user login. So the test checks the path from the
// stream to the deny set of the verifier, not the revoke call of identity.
func TestRevocation_I2_RevokeEvent(t *testing.T) {
	logger, capture := testserver.NewLogCapture()
	srv := started(t, testserver.WithLogger(logger))
	value, id := env.APIToken(t, "helpdesk:support_agent")
	revokeAndWait(t, srv, value, id)
	text := capture.Text()
	if strings.Contains(text, value) || strings.Contains(text, id) {
		t.Fatalf("the log has the token value or the token ID")
	}
}

// I3: the service with the listener and the helpdesk ACL of Valkey is ready, and
// the listener reads the identity stream: a revoke event stops a token. The log
// has no NOPERM error. The default test user has the helpdesk ACL.
func TestRevocation_I3_ACL(t *testing.T) {
	logger, capture := testserver.NewLogCapture()
	srv := started(t, testserver.WithLogger(logger))
	value, id := env.APIToken(t, "helpdesk:support_agent")
	revokeAndWait(t, srv, value, id)
	if text := capture.Text(); strings.Contains(text, "NOPERM") || strings.Contains(text, "cannot read the identity stream") {
		t.Fatalf("the log has a read error of the listener: %s", text)
	}
	if got := srv.Ready(); got != http.StatusOK {
		t.Fatalf("/readyz = %d", got)
	}
}

// I4: the service is ready and answers a client credentials JWT when the Valkey
// user cannot read the identity stream. The listener logs a warning.
func TestRevocation_I4_ListenerCannotRead(t *testing.T) {
	logger, capture := testserver.NewLogCapture()
	admin := env.ValkeyAdmin(t)
	user, password := "helpdesk_noread_"+fmt.Sprint(time.Now().UnixNano()), fmt.Sprint("pw", time.Now().UnixNano())
	args := []string{"SETUSER", user, "on", ">" + password, "~helpdesk:*"}
	args = append(args, strings.Fields(containers.ACLRule)...)
	// Give each selector of the helpdesk ACL except the read selector, which
	// has XRANGE and XINFO STREAM on events.stream:*.
	granted := 0
	for _, sel := range testserver.ACLSelectors() {
		if !strings.Contains(sel, "+xrange") {
			args = append(args, sel)
			granted++
		}
	}
	if granted != 2 { // The own stream and the audit producer.
		t.Fatalf("selectors without the read selector = %d, want 2", granted)
	}
	if err := admin.Do(context.Background(), admin.B().Arbitrary("ACL").Args(args...).Build()).Error(); err != nil {
		t.Fatal(err)
	}
	containers.RegisterAuditApps(t, admin, "helpdesk")
	srv := started(t, testserver.WithDefaultValkeyUser(), testserver.WithLogger(logger),
		testserver.WithConfigure(func(c *config.Config) {
			c.Valkey.Username, c.Valkey.Password = user, platformconfig.Secret(password)
		}))
	srv.WaitReady(t)
	if r := srv.Do(t, http.MethodGet, "/v1/customers", agentToken(t), nil); r.Status != http.StatusOK {
		t.Fatalf("read: status = %d, body = %s", r.Status, r.Body)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(capture.Text(), "cannot read the identity stream") {
		if time.Now().After(deadline) {
			t.Fatalf("no warning of the listener in the log")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if got := srv.Ready(); got != http.StatusOK {
		t.Fatalf("/readyz = %d", got)
	}
}
