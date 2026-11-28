//go:build integration

package services_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/techorionai/constellation-helpdesk/resources/test/testserver"
)

// I2: agent-svc creates a customer. One row, one event, and one audit entry.
func TestI2_CreateCustomer(t *testing.T) {
	events, audits := readers(t)
	srv := started(t)
	token := agentToken(t)

	resp := srv.Do(t, http.MethodPost, "/v1/customers", token,
		jsonBody(t, map[string]string{"name": "Ada Lovelace", "email": "Ada@Example.com", "phone": "+44 20 7946 0000"}))
	if resp.Status != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	var c customer
	resp.JSON(t, &c)
	if c.ID == "" || c.Name != "Ada Lovelace" || c.Email != "Ada@Example.com" || c.Phone == nil || *c.Phone != "+44 20 7946 0000" {
		t.Fatalf("customer = %+v", c)
	}
	if c.CreatedAt.IsZero() || !c.CreatedAt.Equal(c.UpdatedAt) {
		t.Fatalf("times = %v and %v", c.CreatedAt, c.UpdatedAt)
	}
	if n := count(t, srv, `SELECT count(*) FROM customers WHERE id = $1`, c.ID); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}

	evs := events.WaitEvents(1)
	if len(evs) != 1 || evs[0].Type != "helpdesk.customer.created" || evs[0].Subject != "customers/"+c.ID ||
		evs[0].Source != "/helpdesk" || evs[0].Actor != "agent-svc" || evs[0].ActorType != "service" {
		t.Fatalf("events = %+v", evs)
	}
	assertJSON(t, evs[0].Data, `{"customerId":"`+c.ID+`"}`)
	entries := testserver.Audit(t, audits.WaitEvents(1))
	if len(entries) != 1 {
		t.Fatalf("audit entries = %d", len(entries))
	}
	e := entries[0]
	if e.Actor != "agent-svc" || e.Entry.Action != actionCreate || e.Entry.Result != "success" ||
		e.Entry.Target == nil || e.Entry.Target.Type != "customer" || e.Entry.Target.ID != c.ID {
		t.Fatalf("audit entry = %+v", e)
	}
	// The audit entry has no personal data.
	if text := string(e.Data); strings.Contains(text, "Ada") || strings.Contains(text, "example.com") || strings.Contains(text, "7946") {
		t.Fatalf("the audit data has personal data: %s", text)
	}
}

// I3: a create with an email that differs only in case from an existing email.
func TestI3_EmailTaken(t *testing.T) {
	events, audits := readers(t)
	srv := started(t)
	token := agentToken(t)
	mustCreate(t, srv, token, "Ada", "Ada@Example.com")

	resp := createCustomer(t, srv, token, "Other", "ada@EXAMPLE.com")
	if resp.Status != http.StatusConflict || problemOf(t, resp).Code != "customer_email_taken" {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	if n := count(t, srv, `SELECT count(*) FROM customers`); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
	entries := testserver.Audit(t, audits.WaitEvents(2))
	if got := joined(onlyActions(entries)); got != actionCreate+"=success,"+actionCreate+"=invalid" {
		t.Fatalf("audit = %s", got)
	}
	if entries[1].Entry.Target != nil {
		t.Fatalf("a create that is refused has no target: %+v", entries[1].Entry.Target)
	}
	if evs := events.Settle(settle); len(evs) != 1 {
		t.Fatalf("events = %d, want 1", len(evs))
	}
}

// I4: an update of the phone writes one event. An update with the same values
// writes none.
func TestI4_Update(t *testing.T) {
	events, audits := readers(t)
	srv := started(t)
	token := agentToken(t)
	c := mustCreate(t, srv, token, "Ada", "ada@example.com")

	resp := patchCustomer(t, srv, token, c.ID, map[string]any{"phone": "555-0100"})
	if resp.Status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	var updated customer
	resp.JSON(t, &updated)
	if updated.Phone == nil || *updated.Phone != "555-0100" || !updated.UpdatedAt.After(c.UpdatedAt) {
		t.Fatalf("updated = %+v", updated)
	}
	evs := events.WaitEvents(2)
	if evs[1].Type != "helpdesk.customer.updated" || evs[1].Subject != "customers/"+c.ID {
		t.Fatalf("events = %+v", evs)
	}
	assertJSON(t, evs[1].Data, `{"customerId":"`+c.ID+`","changedFields":["phone"]}`)
	entries := testserver.Audit(t, audits.WaitEvents(2))
	if entries[1].Entry.Action != actionUpdate || entries[1].Entry.Result != "success" ||
		entries[1].Entry.Target == nil || entries[1].Entry.Target.ID != c.ID {
		t.Fatalf("audit entry = %+v", entries[1])
	}
	fields, _ := entries[1].Entry.Details["changedFields"].([]any)
	if len(fields) != 1 || fields[0] != "phone" {
		t.Fatalf("details = %v", entries[1].Entry.Details)
	}

	// The same values again: 200 and no new event and no new entry.
	resp = patchCustomer(t, srv, token, c.ID, map[string]any{"phone": "555-0100", "name": "Ada"})
	if resp.Status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	var again customer
	resp.JSON(t, &again)
	if !again.UpdatedAt.Equal(updated.UpdatedAt) {
		t.Fatalf("an update with no change must not change updatedAt: %v and %v", again.UpdatedAt, updated.UpdatedAt)
	}
	if got := events.Settle(settle); len(got) != 2 {
		t.Fatalf("events = %d, want 2", len(got))
	}
	if got := audits.Events(); len(got) != 2 {
		t.Fatalf("audit entries = %d, want 2", len(got))
	}
}

// I5: a list with 3 customers and pageSize 2, then the next page. The lookup
// by email finds a customer with no case.
func TestI5_ListAndLookup(t *testing.T) {
	srv := started(t)
	token := agentToken(t)
	var created []customer
	for _, name := range []string{"One", "Two", "Three"} {
		created = append(created, mustCreate(t, srv, token, name, strings.ToLower(name)+"@example.com"))
	}

	resp := srv.Do(t, http.MethodGet, "/v1/customers?pageSize=2", token, nil)
	if resp.Status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	var page1 customerPage
	resp.JSON(t, &page1)
	if len(page1.Items) != 2 || page1.NextPageToken == "" || page1.Items[0].ID != created[2].ID || page1.Items[1].ID != created[1].ID {
		t.Fatalf("page 1 = %+v", page1)
	}
	resp = srv.Do(t, http.MethodGet, "/v1/customers?pageSize=2&pageToken="+page1.NextPageToken, token, nil)
	var page2 customerPage
	resp.JSON(t, &page2)
	if resp.Status != http.StatusOK || len(page2.Items) != 1 || page2.Items[0].ID != created[0].ID || page2.NextPageToken != "" {
		t.Fatalf("page 2 = %+v, status = %d", page2, resp.Status)
	}
	// The default page has all customers.
	resp = srv.Do(t, http.MethodGet, "/v1/customers", token, nil)
	var all customerPage
	resp.JSON(t, &all)
	if len(all.Items) != 3 || all.NextPageToken != "" {
		t.Fatalf("all = %+v", all)
	}

	// The lookup uses the email in the body, with no case.
	resp = srv.Do(t, http.MethodPost, "/v1/customers:lookup", token, jsonBody(t, map[string]string{"email": "TWO@EXAMPLE.COM"}))
	var found customer
	resp.JSON(t, &found)
	if resp.Status != http.StatusOK || found.ID != created[1].ID {
		t.Fatalf("lookup: status = %d, customer = %+v", resp.Status, found)
	}
	resp = srv.Do(t, http.MethodPost, "/v1/customers:lookup", token, jsonBody(t, map[string]string{"email": "nobody@example.com"}))
	if resp.Status != http.StatusNotFound || problemOf(t, resp).Code != "customer_not_found" {
		t.Fatalf("lookup of an unknown address: status = %d, body = %s", resp.Status, resp.Body)
	}
}

// I14: an update of the email to the email of another customer, in other case.
func TestI14_UpdateEmailTaken(t *testing.T) {
	events, audits := readers(t)
	srv := started(t)
	token := agentToken(t)
	a := mustCreate(t, srv, token, "A", "a@example.com")
	b := mustCreate(t, srv, token, "B", "b@example.com")

	resp := patchCustomer(t, srv, token, b.ID, map[string]any{"email": "A@Example.com"})
	if resp.Status != http.StatusConflict || problemOf(t, resp).Code != "customer_email_taken" {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	resp = srv.Do(t, http.MethodGet, "/v1/customers/"+b.ID, token, nil)
	var got customer
	resp.JSON(t, &got)
	if got.Email != "b@example.com" || !got.UpdatedAt.Equal(b.UpdatedAt) {
		t.Fatalf("the row changed: %+v", got)
	}
	entries := testserver.Audit(t, audits.WaitEvents(3))
	last := entries[2]
	if last.Entry.Action != actionUpdate || last.Entry.Result != "invalid" || last.Entry.Target == nil || last.Entry.Target.ID != b.ID {
		t.Fatalf("audit entry = %+v", last)
	}
	if code := last.Entry.Details["code"]; code != "customer_email_taken" {
		t.Fatalf("details = %v", last.Entry.Details)
	}
	if evs := events.Settle(settle); len(evs) != 2 {
		t.Fatalf("events = %d, want 2 (the two creates for %s and %s)", len(evs), a.ID, b.ID)
	}
	// A new email in other case for the same customer is a change.
	resp = patchCustomer(t, srv, token, b.ID, map[string]any{"email": "B@Example.com"})
	if resp.Status != http.StatusOK {
		t.Fatalf("the case change of an own email: status = %d, body = %s", resp.Status, resp.Body)
	}
}

// I15: get, update, and create errors, and the audit entries of the refused
// writes.
func TestI15_Errors(t *testing.T) {
	_, audits := readers(t)
	srv := started(t)
	token := agentToken(t)
	c := mustCreate(t, srv, token, "Ada", "ada@example.com")
	const unknown = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f"

	if resp := srv.Do(t, http.MethodGet, "/v1/customers/"+c.ID, token, nil); resp.Status != http.StatusOK {
		t.Fatalf("get: status = %d", resp.Status)
	}
	resp := srv.Do(t, http.MethodGet, "/v1/customers/"+unknown, token, nil)
	if resp.Status != http.StatusNotFound || problemOf(t, resp).Code != "customer_not_found" {
		t.Fatalf("get of an unknown ID: status = %d, body = %s", resp.Status, resp.Body)
	}
	resp = patchCustomer(t, srv, token, unknown, map[string]any{"name": "X"})
	if resp.Status != http.StatusNotFound || problemOf(t, resp).Code != "customer_not_found" {
		t.Fatalf("update of an unknown ID: status = %d, body = %s", resp.Status, resp.Body)
	}
	resp = createCustomer(t, srv, token, "Bad", "no-at-sign")
	p := problemOf(t, resp)
	if resp.Status != http.StatusUnprocessableEntity || p.Code != "validation_failed" || len(p.Errors) != 1 || p.Errors[0].Field != "/email" {
		t.Fatalf("create with a bad email: status = %d, body = %s", resp.Status, resp.Body)
	}
	resp = patchCustomer(t, srv, token, c.ID, map[string]any{})
	if resp.Status != http.StatusBadRequest || problemOf(t, resp).Code != "empty_update" {
		t.Fatalf("update with an empty body: status = %d, body = %s", resp.Status, resp.Body)
	}
	resp = patchCustomer(t, srv, token, c.ID, map[string]any{"phone": ""})
	if resp.Status != http.StatusUnprocessableEntity {
		t.Fatalf("update with an empty phone: status = %d, body = %s", resp.Status, resp.Body)
	}
	resp = srv.Do(t, http.MethodPost, "/v1/customers", token, []byte(`{"name":`))
	if resp.Status != http.StatusBadRequest || problemOf(t, resp).Code != "invalid_request" {
		t.Fatalf("create with bad JSON: status = %d, body = %s", resp.Status, resp.Body)
	}

	// The success entry of the first create, then 4 invalid entries: the update
	// of the unknown ID, the bad email, the empty body, and the empty phone.
	entries := testserver.Audit(t, audits.WaitEvents(5))
	want := []struct {
		action, result, code, target string
	}{
		{actionCreate, "success", "", c.ID},
		{actionUpdate, "invalid", "customer_not_found", unknown},
		{actionCreate, "invalid", "validation_failed", ""},
		{actionUpdate, "invalid", "empty_update", c.ID},
		{actionUpdate, "invalid", "validation_failed", c.ID},
	}
	for i, w := range want {
		e := entries[i].Entry
		code, _ := e.Details["code"].(string)
		target := ""
		if e.Target != nil {
			target = e.Target.ID
		}
		if e.Action != w.action || e.Result != w.result || code != w.code || target != w.target {
			t.Errorf("entry %d = %s %s %q %q, want %+v", i, e.Action, e.Result, code, target, w)
		}
		if strings.Contains(string(entries[i].Data), "no-at-sign") {
			t.Errorf("entry %d has the value of the request: %s", i, entries[i].Data)
		}
	}
	// The bad JSON body is not a change attempt, so it writes no entry.
	if got := audits.Settle(settle); len(got) != 5 {
		t.Fatalf("audit entries = %d, want 5", len(got))
	}
}

// I16: the page token, the page size, and the lookup body.
func TestI16_PagingAndParameters(t *testing.T) {
	srv := started(t)
	token := agentToken(t)
	for _, name := range []string{"one", "two", "three"} {
		mustCreate(t, srv, token, name, name+"@example.com")
	}
	resp := srv.Do(t, http.MethodGet, "/v1/customers?pageSize=1", token, nil)
	var page customerPage
	resp.JSON(t, &page)
	if page.NextPageToken == "" {
		t.Fatalf("page = %+v", page)
	}
	changed := []byte(page.NextPageToken)
	if changed[10] == 'a' {
		changed[10] = 'b'
	} else {
		changed[10] = 'a'
	}
	for name, tok := range map[string]string{
		"a changed token": string(changed),
		"a bad token":     "not-a-token",
		"a long token":    strings.Repeat("a", 1025),
	} {
		resp := srv.Do(t, http.MethodGet, "/v1/customers?pageToken="+tok, token, nil)
		if resp.Status != http.StatusBadRequest || problemOf(t, resp).Code != "invalid_page_token" {
			t.Errorf("%s: status = %d, body = %s", name, resp.Status, resp.Body)
		}
	}
	for size, want := range map[string]int{"1": 200, "200": 200, "201": 400, "0": 400, "-1": 400} {
		resp := srv.Do(t, http.MethodGet, "/v1/customers?pageSize="+size, token, nil)
		if resp.Status != want {
			t.Errorf("pageSize %s: status = %d, want %d (%s)", size, resp.Status, want, resp.Body)
		}
		if want == 400 && problemOf(t, resp).Code != "invalid_parameter" {
			t.Errorf("pageSize %s: code = %s", size, problemOf(t, resp).Code)
		}
	}
	// A lookup with no valid email.
	for _, email := range []string{"", strings.Repeat("a", 255)} {
		resp := srv.Do(t, http.MethodPost, "/v1/customers:lookup", token, jsonBody(t, map[string]string{"email": email}))
		if resp.Status != http.StatusBadRequest || problemOf(t, resp).Code != "invalid_parameter" {
			t.Errorf("lookup of %d characters: status = %d, body = %s", len(email), resp.Status, resp.Body)
		}
	}
	// The contract has no email filter. An unknown query parameter does not
	// filter the list.
	resp = srv.Do(t, http.MethodGet, "/v1/customers?email=one@example.com", token, nil)
	var all customerPage
	resp.JSON(t, &all)
	if resp.Status != http.StatusOK || len(all.Items) != 3 {
		t.Fatalf("status = %d, items = %d", resp.Status, len(all.Items))
	}
}
