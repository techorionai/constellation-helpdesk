package commands_test

import (
	"context"
	"io"
	"log/slog"
	"reflect"
	"testing"
	"time"

	"github.com/techorionai/constellation-platform-go/audit"
	platformmock "github.com/techorionai/constellation-platform-go/resources/test/mock"

	"github.com/techorionai/constellation-helpdesk/internal/app/commands"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/customers"
)

// withoutChannel returns the entry with no channel in the details.
func withoutChannel(e audit.Entry) audit.Entry {
	d := map[string]any{}
	for k, v := range e.Details {
		if k != "channel" {
			d[k] = v
		}
	}
	if len(d) == 0 {
		d = nil
	}
	e.Details = d
	return e
}

// U6: the audit entry of a create, of an invalid update with an unknown ID, and
// of a denied update is equal for a call with the channel mcp and a call with no
// channel, except for the value details.channel.
func TestU6_ChannelInAuditDetails(t *testing.T) {
	mcp := commands.WithChannel(context.Background(), commands.ChannelMCP)
	rest := context.Background()

	t.Run("create", func(t *testing.T) {
		var got [2]audit.Entry
		for i, ctx := range []context.Context{mcp, rest} {
			f := newFixture(t)
			if _, err := f.create.Execute(ctx, commands.CreateCustomer{Input: goodInput(), Principal: agent}); err != nil {
				t.Fatal(err)
			}
			got[i] = f.audit.Entries()[0]
		}
		if got[0].Details["channel"] != "mcp" {
			t.Fatalf("details = %v, want channel mcp", got[0].Details)
		}
		if _, has := got[1].Details["channel"]; has {
			t.Fatalf("a call with no channel has details %v", got[1].Details)
		}
		if !reflect.DeepEqual(withoutChannel(got[0]), withoutChannel(got[1])) {
			t.Fatalf("entries differ: %+v and %+v", got[0], got[1])
		}
	})

	t.Run("invalid update with an unknown ID", func(t *testing.T) {
		var got [2]audit.Entry
		for i, ctx := range []context.Context{mcp, rest} {
			f := newFixture(t)
			f.repo.GetForUpdateFunc = func(context.Context, string) (domain.Customer, error) {
				return domain.Customer{}, customers.ErrNotFound
			}
			_, err := f.update.Execute(ctx, commands.UpdateCustomer{
				ID: customerID, Input: domain.UpdateCustomerInput{Name: ptr("Grace")}, Principal: agent,
			})
			if err == nil {
				t.Fatal("want an error")
			}
			got[i] = f.audit.Entries()[0]
		}
		if got[0].Result != audit.Invalid || got[0].Details["channel"] != "mcp" || got[0].Details["code"] != "customer_not_found" {
			t.Fatalf("entry = %+v", got[0])
		}
		if !reflect.DeepEqual(withoutChannel(got[0]), withoutChannel(got[1])) {
			t.Fatalf("entries differ: %+v and %+v", got[0], got[1])
		}
	})

	t.Run("denied update", func(t *testing.T) {
		var got [2]audit.Entry
		for i, ctx := range []context.Context{mcp, rest} {
			w := &platformmock.AuditWriter{}
			refusals, err := commands.NewRefusals(commands.RefusalsDeps{
				Tx: &platformmock.Transactor{}, Writer: w, Limiter: commands.NewRefusedLimiter(60, nil),
				Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
				Now: func() time.Time { return time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC) },
			})
			if err != nil {
				t.Fatal(err)
			}
			refusals.Write(ctx, agent, commands.Refused{
				Action: commands.ActionCustomerUpdate, Result: audit.Denied, TargetType: commands.TargetCustomer,
				TargetID: customerID, Code: commands.CodeForbidden, Summary: "Request denied",
			})
			got[i] = w.Entries()[0]
		}
		if got[0].Result != audit.Denied || got[0].Details["channel"] != "mcp" {
			t.Fatalf("entry = %+v", got[0])
		}
		if !reflect.DeepEqual(withoutChannel(got[0]), withoutChannel(got[1])) {
			t.Fatalf("entries differ: %+v and %+v", got[0], got[1])
		}
	})
}
