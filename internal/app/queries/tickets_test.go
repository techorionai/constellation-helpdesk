package queries_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/techorionai/constellation-helpdesk/internal/app/queries"
	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/customers"
	"github.com/techorionai/constellation-helpdesk/internal/ports/tickets"
	"github.com/techorionai/constellation-helpdesk/resources/test/mock"
)

const someCustomer = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f"

func make3Tickets() []domain.Ticket {
	base := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	out := make([]domain.Ticket, 0, 3)
	for i := 3; i >= 1; i-- {
		out = append(out, domain.Ticket{
			ID: fmt.Sprintf("0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e1%d", i), Number: int64(i), Subject: "s",
			Status: domain.StatusOpen, Priority: domain.PriorityNormal, CustomerID: someCustomer,
			CreatedAt: base.Add(time.Duration(i) * time.Second), UpdatedAt: base,
		})
	}
	return out
}

func TestListTicketsPaginationAndFilters(t *testing.T) {
	all := make3Tickets()
	var seen []tickets.Filter
	repo := &mock.Tickets{ListFunc: func(_ context.Context, f tickets.Filter, after *tickets.Cursor, limit int) ([]domain.Ticket, error) {
		seen = append(seen, f)
		start := 0
		if after != nil {
			for i, tk := range all {
				if tk.ID == after.ID {
					start = i + 1
				}
			}
		}
		end := min(start+limit, len(all))
		return all[start:end], nil
	}}
	h := queries.NewListTickets(repo)
	status, customer := "open", someCustomer
	page1, err := h.Execute(context.Background(), queries.ListTickets{PageSize: ptr(2), Status: &status, CustomerID: &customer})
	if err != nil || len(page1.Items) != 2 || page1.NextPageToken == "" {
		t.Fatalf("page 1 = %+v, error = %v", page1, err)
	}
	if seen[0].Status != domain.StatusOpen || seen[0].CustomerID != someCustomer || seen[0].Priority != "" {
		t.Fatalf("filter = %+v", seen[0])
	}
	page2, err := h.Execute(context.Background(), queries.ListTickets{
		PageSize: ptr(2), PageToken: page1.NextPageToken, Status: &status, CustomerID: &customer,
	})
	if err != nil || len(page2.Items) != 1 || page2.NextPageToken != "" || page2.Items[0].ID != all[2].ID {
		t.Fatalf("page 2 = %+v, error = %v", page2, err)
	}
	// The token has the filters. Other filters, or no filter, give 400.
	priority := "high"
	for name, q := range map[string]queries.ListTickets{
		"other status":    {PageToken: page1.NextPageToken, Status: ptr("closed"), CustomerID: &customer},
		"no customer":     {PageToken: page1.NextPageToken, Status: &status},
		"added priority":  {PageToken: page1.NextPageToken, Status: &status, CustomerID: &customer, Priority: &priority},
		"no filter":       {PageToken: page1.NextPageToken},
		"customers token": {PageToken: queries.EncodePageToken(queries.OpCustomersList, customers.Cursor{CreatedAt: time.Now(), ID: someCustomer})},
	} {
		_, err := h.Execute(context.Background(), q)
		wantProblem(t, err, http.StatusBadRequest, "invalid_page_token")
		_ = name
	}
	// A ticket token does not work for the customer list.
	if _, err := queries.NewListCustomers(&mock.Customers{}).Execute(context.Background(), queries.ListCustomers{PageToken: page1.NextPageToken}); err == nil {
		t.Fatal("a ticket token works for the customer list")
	}
}

func TestListTicketsParameters(t *testing.T) {
	h := queries.NewListTickets(&mock.Tickets{})
	for name, q := range map[string]queries.ListTickets{
		"bad status":      {Status: ptr("done")},
		"bad priority":    {Priority: ptr("critical")},
		"bad customer":    {CustomerID: ptr("abc")},
		"upper customer":  {CustomerID: ptr("0192F2C4-7B1E-7C3A-9D4E-5A6B7C8D9E0F")},
		"size 0":          {PageSize: ptr(0)},
		"size 201":        {PageSize: ptr(201)},
		"empty status":    {Status: ptr("")},
		"mixed-case open": {Status: ptr("Open")},
	} {
		_, err := h.Execute(context.Background(), q)
		if pe, ok := apperrors.AsProblem(err); !ok || pe.Status != http.StatusBadRequest || pe.Code != "invalid_parameter" {
			t.Errorf("%s: error = %v", name, err)
		}
	}
	for _, size := range []int{1, 200} {
		if _, err := h.Execute(context.Background(), queries.ListTickets{PageSize: ptr(size)}); err != nil {
			t.Errorf("size %d: %v", size, err)
		}
	}
}

func TestGetTicket(t *testing.T) {
	want := make3Tickets()[0]
	h := queries.NewGetTicket(&mock.Tickets{GetFunc: func(_ context.Context, id string) (domain.Ticket, error) {
		if id == want.ID {
			return want, nil
		}
		return domain.Ticket{}, tickets.ErrNotFound
	}})
	got, err := h.Execute(context.Background(), queries.GetTicket{ID: want.ID})
	if err != nil || got.ID != want.ID {
		t.Fatalf("ticket = %+v, error = %v", got, err)
	}
	_, err = h.Execute(context.Background(), queries.GetTicket{ID: someCustomer})
	wantProblem(t, err, http.StatusNotFound, "ticket_not_found")

	down := queries.NewGetTicket(&mock.Tickets{GetFunc: func(context.Context, string) (domain.Ticket, error) {
		return domain.Ticket{}, tickets.ErrUnavailable
	}})
	_, err = down.Execute(context.Background(), queries.GetTicket{ID: want.ID})
	wantProblem(t, err, http.StatusServiceUnavailable, "unavailable")
}

// I9 (unit part): the filter slaBreached goes to the store, and the page token
// has the filter. A token of another filter value is not valid.
func TestListTicketsSlaBreached(t *testing.T) {
	yes, no := true, false
	var seen []*bool
	repo := &mock.Tickets{ListFunc: func(_ context.Context, f tickets.Filter, _ *tickets.Cursor, limit int) ([]domain.Ticket, error) {
		seen = append(seen, f.SlaBreached)
		out := make([]domain.Ticket, 0, limit)
		for i := range limit {
			out = append(out, domain.Ticket{ID: fmt.Sprintf("0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e%02d", i), CreatedAt: time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC).Add(-time.Duration(i) * time.Minute)})
		}
		return out, nil
	}}
	h := queries.NewListTickets(repo)
	size := 1
	page, err := h.Execute(context.Background(), queries.ListTickets{PageSize: &size, SlaBreached: &no})
	if err != nil || page.NextPageToken == "" {
		t.Fatalf("page = %+v, error = %v", page, err)
	}
	if len(seen) != 1 || seen[0] == nil || *seen[0] {
		t.Fatalf("filter = %v", seen)
	}
	for _, f := range []*bool{&yes, nil} {
		_, err := h.Execute(context.Background(), queries.ListTickets{PageSize: &size, SlaBreached: f, PageToken: page.NextPageToken})
		pe, ok := apperrors.AsProblem(err)
		if !ok || pe.Code != "invalid_page_token" {
			t.Fatalf("error = %v", err)
		}
	}
	if _, err := h.Execute(context.Background(), queries.ListTickets{PageSize: &size, SlaBreached: &no, PageToken: page.NextPageToken}); err != nil {
		t.Fatalf("the same filter: %v", err)
	}
}
