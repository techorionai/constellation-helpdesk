package domain_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
)

const ticketID = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e10"

func sp(s string) *string { return &s }

// U1: the check of the ticket input.
func TestU1_TicketCheck(t *testing.T) {
	valid := []domain.NewTicketInput{
		{Subject: "S", CustomerID: customerID},
		{Subject: strings.Repeat("a", 200), CustomerID: customerID},
		{Subject: "S", Description: sp("D"), CustomerID: customerID},
		{Subject: "S", Description: sp(strings.Repeat("é", 10000)), CustomerID: customerID},
		{Subject: "S", Description: sp("line 1\nline 2\ttab"), CustomerID: customerID},
		{Subject: "S", Description: sp("   "), CustomerID: customerID},
	}
	for i, in := range valid {
		if errs := in.Validate(); len(errs) != 0 {
			t.Errorf("valid case %d has errors: %+v", i, errs)
		}
	}
	critical, done := domain.TicketPriority("critical"), domain.TicketStatus("done")
	bad := []struct {
		name  string
		input domain.NewTicketInput
		field string
		code  string
	}{
		{"empty subject", domain.NewTicketInput{Subject: ""}, "/subject", domain.CodeRequired},
		{"space subject", domain.NewTicketInput{Subject: "   "}, "/subject", domain.CodeRequired},
		{"long subject", domain.NewTicketInput{Subject: strings.Repeat("a", 201)}, "/subject", domain.CodeTooLong},
		{"control in subject", domain.NewTicketInput{Subject: "a\nb"}, "/subject", domain.CodeInvalidValue},
		{"empty description", domain.NewTicketInput{Subject: "S", Description: sp("")}, "/description", domain.CodeRequired},
		{"long description", domain.NewTicketInput{Subject: "S", Description: sp(strings.Repeat("a", 10001))}, "/description", domain.CodeTooLong},
		{"control in description", domain.NewTicketInput{Subject: "S", Description: sp("a\x00b")}, "/description", domain.CodeInvalidValue},
		{"bad priority", domain.NewTicketInput{Subject: "S", Priority: &critical}, "/priority", domain.CodeInvalidValue},
	}
	for _, tc := range bad {
		errs := tc.input.Validate()
		if len(errs) != 1 || errs[0].Field != tc.field || errs[0].Code != tc.code {
			t.Errorf("%s: errors = %+v, want one error %s %s", tc.name, errs, tc.field, tc.code)
			continue
		}
		if strings.Contains(errs[0].Message, "critical") || strings.Contains(errs[0].Message, "aaaa") {
			t.Errorf("%s: the message has a value of the request: %q", tc.name, errs[0].Message)
		}
	}
	errs := domain.UpdateTicketInput{Status: &done}.Validate()
	if len(errs) != 1 || errs[0].Field != "/status" {
		t.Errorf("bad status: errors = %+v", errs)
	}
	// An update has the same field checks.
	errs = domain.UpdateTicketInput{Subject: sp(""), Description: sp(""), Priority: &critical}.Validate()
	if len(errs) != 3 {
		t.Errorf("bad update: errors = %+v, want 3", errs)
	}
}

// U2: the changes of an update.
func TestU2_TicketChanges(t *testing.T) {
	current := domain.Ticket{
		ID: ticketID, Number: 7, Subject: "S", Description: sp("D"),
		Status: domain.StatusOpen, Priority: domain.PriorityNormal,
	}
	open, pending, resolved := domain.StatusOpen, domain.StatusPending, domain.StatusResolved
	high, normal := domain.PriorityHigh, domain.PriorityNormal
	tests := []struct {
		name       string
		input      domain.UpdateTicketInput
		wantFields []string
		wantStatus bool
		wantAll    []string
		wantFrom   domain.TicketStatus
		wantTo     domain.TicketStatus
	}{
		{name: "status only", input: domain.UpdateTicketInput{Status: &pending}, wantStatus: true,
			wantAll: []string{"status"}, wantFrom: domain.StatusOpen, wantTo: domain.StatusPending},
		{name: "priority only", input: domain.UpdateTicketInput{Priority: &high}, wantFields: []string{"priority"},
			wantAll: []string{"priority"}},
		{name: "status and subject", input: domain.UpdateTicketInput{Status: &resolved, Subject: sp("T")},
			wantFields: []string{"subject"}, wantStatus: true, wantAll: []string{"subject", "status"},
			wantFrom: domain.StatusOpen, wantTo: domain.StatusResolved},
		{name: "all fields", input: domain.UpdateTicketInput{Subject: sp("T"), Description: sp("E"), Priority: &high, Status: &pending},
			wantFields: []string{"subject", "description", "priority"}, wantStatus: true,
			wantAll:  []string{"subject", "description", "priority", "status"},
			wantFrom: domain.StatusOpen, wantTo: domain.StatusPending},
		{name: "same values", input: domain.UpdateTicketInput{Subject: sp("S"), Description: sp("D"), Priority: &normal, Status: &open}},
	}
	for _, tc := range tests {
		got := domain.ChangesOf(current, tc.input)
		if !reflect.DeepEqual(got.Fields, tc.wantFields) || got.StatusChanged != tc.wantStatus ||
			!reflect.DeepEqual(got.AllFields(), tc.wantAll) || got.From != tc.wantFrom || got.To != tc.wantTo {
			t.Errorf("%s: changes = %+v", tc.name, got)
		}
		if got.None() != (tc.wantFields == nil && !tc.wantStatus) {
			t.Errorf("%s: None() = %v", tc.name, got.None())
		}
	}
	// A ticket with no description gets a description: a change.
	noDesc := current
	noDesc.Description = nil
	if got := domain.ChangesOf(noDesc, domain.UpdateTicketInput{Description: sp("D")}); !reflect.DeepEqual(got.Fields, []string{"description"}) {
		t.Errorf("new description: changes = %+v", got)
	}
	// Apply gives the new values and keeps the rest.
	applied := current.Apply(domain.UpdateTicketInput{Status: &resolved, Subject: sp("T")})
	if applied.Subject != "T" || applied.Status != domain.StatusResolved || applied.Priority != domain.PriorityNormal ||
		*applied.Description != "D" || applied.Number != 7 {
		t.Errorf("applied = %+v", applied)
	}
}

// U3: the event data of the 3 ticket events against the dataSchema of the
// registration file.
func TestU3_TicketEventData(t *testing.T) {
	createdSchema := dataSchema(t, domain.EventTicketCreated)
	updatedSchema := dataSchema(t, domain.EventTicketUpdated)
	statusSchema := dataSchema(t, domain.EventTicketStatusChanged)

	valid := []struct {
		schema   validator
		value    any
		wantText string
	}{
		{createdSchema, domain.TicketCreatedData{TicketID: ticketID, Number: 1, Status: domain.StatusOpen, Priority: domain.PriorityNormal, CustomerID: customerID},
			`{"ticketId":"` + ticketID + `","number":1,"status":"open","priority":"normal","customerId":"` + customerID + `"}`},
		{updatedSchema, domain.TicketUpdatedData{TicketID: ticketID, Number: 2, ChangedFields: []string{"subject", "description", "priority"}},
			`{"ticketId":"` + ticketID + `","number":2,"changedFields":["subject","description","priority"]}`},
		{statusSchema, domain.TicketStatusChangedData{TicketID: ticketID, Number: 3, From: domain.StatusOpen, To: domain.StatusClosed},
			`{"ticketId":"` + ticketID + `","number":3,"from":"open","to":"closed"}`},
	}
	for i, tc := range valid {
		raw, err := json.Marshal(tc.value)
		if err != nil {
			t.Fatal(err)
		}
		if string(raw) != tc.wantText {
			t.Errorf("valid value %d: data = %s", i, raw)
		}
		if err := tc.schema.Validate(instance(t, tc.value)); err != nil {
			t.Errorf("valid value %d is invalid: %v", i, err)
		}
		for _, word := range []string{"subject\":", "description\":"} {
			if strings.Contains(string(raw), word) {
				t.Errorf("valid value %d has the key %s", i, word)
			}
		}
	}
	if got := domain.TicketSubject(ticketID); got != "tickets/"+ticketID {
		t.Errorf("subject = %q", got)
	}

	base := func(extra map[string]any) map[string]any {
		m := map[string]any{"ticketId": ticketID, "number": 1}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	invalid := []struct {
		name   string
		schema validator
		value  map[string]any
	}{
		{"empty changedFields", updatedSchema, base(map[string]any{"changedFields": []string{}})},
		{"duplicate item", updatedSchema, base(map[string]any{"changedFields": []string{"subject", "subject"}})},
		{"status in changedFields", updatedSchema, base(map[string]any{"changedFields": []string{"status"}})},
		{"unknown property subject", updatedSchema, base(map[string]any{"changedFields": []string{"priority"}, "subject": "S"})},
		{"status done in from", statusSchema, base(map[string]any{"from": "done", "to": "open"})},
		{"status done in to", statusSchema, base(map[string]any{"from": "open", "to": "done"})},
		{"number 0", createdSchema, base(map[string]any{"number": 0, "status": "open", "priority": "normal", "customerId": customerID})},
		{"unknown property description", createdSchema, base(map[string]any{"status": "open", "priority": "normal", "customerId": customerID, "description": "D"})},
		{"priority not in the contract", createdSchema, base(map[string]any{"status": "open", "priority": "critical", "customerId": customerID})},
	}
	for _, tc := range invalid {
		if err := tc.schema.Validate(instance(t, tc.value)); err == nil {
			t.Errorf("%s: the value is valid, want invalid", tc.name)
		}
	}
}

// validator is the part of a compiled schema that the tests use.
type validator interface{ Validate(v any) error }

// U4: the default values of a create with no priority.
func TestU4_TicketDefaults(t *testing.T) {
	now := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	got := domain.NewTicket(ticketID, domain.NewTicketInput{Subject: "S", CustomerID: customerID}, now)
	if got.Status != domain.StatusOpen || got.Priority != domain.PriorityNormal || got.Description != nil ||
		!got.CreatedAt.Equal(now) || !got.UpdatedAt.Equal(now) || got.CustomerID != customerID {
		t.Fatalf("ticket = %+v", got)
	}
	urgent := domain.PriorityUrgent
	got = domain.NewTicket(ticketID, domain.NewTicketInput{Subject: "S", Priority: &urgent, CustomerID: customerID}, now)
	if got.Priority != domain.PriorityUrgent || got.Status != domain.StatusOpen {
		t.Fatalf("ticket = %+v", got)
	}
}
