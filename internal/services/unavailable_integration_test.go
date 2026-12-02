//go:build integration

package services_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/techorionai/constellation-helpdesk/resources/test/testserver"
)

// I6: PostgreSQL is not available during a create. The answer is 503 with
// Retry-After. After the database returns, the request has no event and no
// audit entry.
func TestI6_DatabaseUnavailable(t *testing.T) {
	events, audits := readers(t)
	db := env.NewDB(t)
	proxy, proxied := env.NewProxy(t, db)
	srv := started(t, testserver.WithDB(proxied))
	agent := agentToken(t)
	mustCreate(t, srv, agent, "First", "first@example.com")
	events.WaitEvents(1)
	audits.WaitEvents(1)
	// Wait until the relay commits the publication of the first entries.
	// If the proxy stops before the commit, the relay publishes the entries
	// again (at-least-once delivery) and the test sees 2 entries.
	// db.URL is the direct database URL. It does not go through the proxy.
	direct, err := pgxpool.New(context.Background(), string(db.URL))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(direct.Close)
	for _, table := range []string{"platform_outbox", "platform_audit_outbox"} {
		waitNoUnpublished(t, direct, table)
	}

	proxy.Stop()
	resp := createCustomer(t, srv, agent, "Second", "second@example.com")
	if resp.Status != http.StatusServiceUnavailable || problemOf(t, resp).Code != "unavailable" {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	if got := resp.Header.Get("Retry-After"); got != "5" {
		t.Fatalf("Retry-After = %q, want 5", got)
	}
	if resp = srv.Do(t, http.MethodGet, "/v1/customers", agent, nil); resp.Status != http.StatusServiceUnavailable {
		t.Fatalf("list: status = %d", resp.Status)
	}
	if got := srv.Ready(); got != http.StatusServiceUnavailable {
		t.Fatalf("/readyz with no database = %d, want 503", got)
	}

	if err := proxy.Start(); err != nil {
		t.Fatal(err)
	}
	waitCount(t, srv, 1, `SELECT count(*) FROM customers`)
	// The failed request left no row, no event, and no audit entry.
	if n := count(t, srv, `SELECT count(*) FROM customers WHERE email = 'second@example.com'`); n != 0 {
		t.Fatalf("the failed create left %d rows", n)
	}
	time.Sleep(settle)
	if got := events.Events(); len(got) != 1 {
		t.Fatalf("events = %d, want 1", len(got))
	}
	if got := audits.Events(); len(got) != 1 {
		t.Fatalf("audit entries = %d, want 1", len(got))
	}
	// The service serves again.
	deadline := time.Now().Add(30 * time.Second)
	for {
		resp = srv.Do(t, http.MethodGet, "/v1/customers", agent, nil)
		if resp.Status == http.StatusOK {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the service does not recover: status = %d", resp.Status)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// waitNoUnpublished waits until the table has no row with published_at NULL.
func waitNoUnpublished(t *testing.T, pool *pgxpool.Pool, table string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		var n int
		err := pool.QueryRow(context.Background(),
			`SELECT count(*) FROM `+table+` WHERE published_at IS NULL`).Scan(&n)
		if err == nil && n == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: unpublished rows = %d, err = %v", table, n, err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
