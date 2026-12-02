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
	"github.com/techorionai/constellation-helpdesk/internal/ports/messages"
	"github.com/techorionai/constellation-helpdesk/internal/ports/tickets"
	"github.com/techorionai/constellation-helpdesk/resources/test/mock"
)

const (
	someTicket  = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e10"
	otherTicket = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e11"
)

func makeMessages(n int) []domain.TicketMessage {
	base := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	out := make([]domain.TicketMessage, 0, n)
	for i := range n {
		out = append(out, domain.TicketMessage{
			ID: fmt.Sprintf("0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d%04x", i), TicketID: someTicket, Kind: domain.KindAgentReply,
			Body: "x", CreatedAt: base.Add(time.Duration(i) * time.Second),
		})
	}
	return out
}

func messageFixture(t *testing.T, all []domain.TicketMessage) (*queries.ListTicketMessagesHandler, *int) {
	t.Helper()
	limitSeen := new(int)
	tk := &mock.Tickets{GetFunc: func(_ context.Context, id string) (domain.Ticket, error) {
		if id != someTicket && id != otherTicket {
			return domain.Ticket{}, tickets.ErrNotFound
		}
		return domain.Ticket{ID: id}, nil
	}}
	ms := &mock.Messages{ListFunc: func(_ context.Context, _ string, after *messages.Cursor, limit int) ([]domain.TicketMessage, error) {
		*limitSeen = limit
		start := 0
		if after != nil {
			for i, m := range all {
				if m.ID == after.ID {
					start = i + 1
				}
			}
		}
		return all[start:min(start+limit, len(all))], nil
	}}
	return queries.NewListTicketMessages(tk, ms), limitSeen
}

// The page limits of the contract: a default of 20 and a maximum of 50.
func TestListTicketMessagesPageSize(t *testing.T) {
	h, limit := messageFixture(t, makeMessages(100))
	res, err := h.Execute(context.Background(), queries.ListTicketMessages{TicketID: someTicket})
	if err != nil || len(res.Items) != 20 || *limit != 21 || res.NextPageToken == "" {
		t.Fatalf("default page: %d items, limit %d, error %v", len(res.Items), *limit, err)
	}
	res, err = h.Execute(context.Background(), queries.ListTicketMessages{TicketID: someTicket, PageSize: ptr(50)})
	if err != nil || len(res.Items) != 50 {
		t.Fatalf("page of 50: %d items, error %v", len(res.Items), err)
	}
	for _, size := range []int{0, 51, -1} {
		_, err = h.Execute(context.Background(), queries.ListTicketMessages{TicketID: someTicket, PageSize: ptr(size)})
		if pe, ok := apperrors.AsProblem(err); !ok || pe.Status != http.StatusBadRequest || pe.Code != queries.CodeInvalidParameter {
			t.Errorf("page size %d: error = %v", size, err)
		}
	}
}

// I3: 3 pages, the order, and a token of another ticket.
func TestListTicketMessagesPages(t *testing.T) {
	all := makeMessages(5)
	h, _ := messageFixture(t, all)
	var got []string
	token := ""
	for pages := 0; ; pages++ {
		res, err := h.Execute(context.Background(), queries.ListTicketMessages{TicketID: someTicket, PageSize: ptr(2), PageToken: token})
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range res.Items {
			got = append(got, m.ID)
		}
		if res.NextPageToken == "" {
			if pages != 2 {
				t.Fatalf("pages = %d, want 3", pages+1)
			}
			break
		}
		token = res.NextPageToken
		// The token of another ticket and the token of another operation are refused.
		_, err = h.Execute(context.Background(), queries.ListTicketMessages{TicketID: otherTicket, PageToken: token})
		if pe, ok := apperrors.AsProblem(err); !ok || pe.Code != queries.CodeInvalidPageToken {
			t.Fatalf("token of another ticket: error = %v", err)
		}
	}
	if len(got) != 5 {
		t.Fatalf("items = %v", got)
	}
	for i, m := range all {
		if got[i] != m.ID {
			t.Fatalf("item %d = %s, want %s", i, got[i], m.ID)
		}
	}
	_, err := h.Execute(context.Background(), queries.ListTicketMessages{
		TicketID: someTicket, PageToken: queries.EncodePageToken(queries.OpTicketsList, customers.Cursor{CreatedAt: time.Now(), ID: someTicket}),
	})
	if pe, ok := apperrors.AsProblem(err); !ok || pe.Code != queries.CodeInvalidPageToken {
		t.Fatalf("token of another operation: error = %v", err)
	}
}

func TestListTicketMessagesUnknownTicket(t *testing.T) {
	h, _ := messageFixture(t, nil)
	_, err := h.Execute(context.Background(), queries.ListTicketMessages{TicketID: "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9eee"})
	if pe, ok := apperrors.AsProblem(err); !ok || pe.Status != http.StatusNotFound || pe.Code != "ticket_not_found" {
		t.Fatalf("error = %v", err)
	}
}
