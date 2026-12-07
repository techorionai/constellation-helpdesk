//go:build integration

package services_test

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/techorionai/constellation-helpdesk/internal/config"
	"github.com/techorionai/constellation-helpdesk/resources/test/testserver"
)

// I1: startup. /readyz is 503 while the events service is not available, and
// 200 after the manifest and the event types are published.
func TestI1_Startup(t *testing.T) {
	// A proxy that is stopped makes the events service not available.
	proxy := env.NewTCPProxy(t, env.EventsAddr)
	proxy.Stop()
	srv := env.Start(t, testserver.WithConfigure(func(c *config.Config) { c.Events.URL = "http://" + proxy.Addr() }))
	if got := srv.Ready(); got != http.StatusServiceUnavailable {
		t.Fatalf("/readyz before the registration = %d, want 503", got)
	}
	// The public server runs, but the checks of the readiness fail. A token
	// for the audience helpdesk exists only after the manifest is published.
	if resp, err := http.Get(srv.AdminURL + "/livez"); err != nil || resp.StatusCode != http.StatusOK { //nolint:gosec,noctx // A test.
		t.Fatalf("/livez: %v", err)
	} else {
		_ = resp.Body.Close()
	}

	if err := proxy.Start(); err != nil {
		t.Fatal(err)
	}
	srv.WaitReady(t)

	// Identity knows the manifest: a token for the audience helpdesk with the
	// scopes of the roles exists.
	if tok := agentToken(t); tok == "" {
		t.Fatal("no token")
	}
	// The events catalog has the 10 types of the helpdesk.
	resp := srv.Do(t, http.MethodGet, "/v1/customers", agentToken(t), nil)
	if resp.Status != http.StatusOK {
		t.Fatalf("the API answers %d after the start", resp.Status)
	}
	catalog := env.DoEvents(t, "/v1/event-types?app=helpdesk")
	var page struct {
		Items []struct {
			Type   string `json:"type"`
			App    string `json:"app"`
			Source string `json:"source"`
		} `json:"items"`
	}
	catalog.JSON(t, &page)
	want := map[string]bool{
		"helpdesk.ticket.created": true, "helpdesk.ticket.updated": true, "helpdesk.ticket.status_changed": true,
		"helpdesk.customer.created": true, "helpdesk.customer.updated": true,
		"helpdesk.reply.created": true, "helpdesk.message.received": true,
		"helpdesk.sla.breached": true, "helpdesk.sla_policy.updated": true, "helpdesk.ticket.assigned": true,
	}
	if len(page.Items) != len(want) {
		t.Fatalf("catalog = %+v, want 10 types", page.Items)
	}
	for _, it := range page.Items {
		if !want[it.Type] || it.App != "helpdesk" || it.Source != "/helpdesk" {
			t.Errorf("unexpected catalog item %+v", it)
		}
	}
}

// I9: two instances start at the same time on one database. Each set of
// migrations runs one time. Both are ready.
func TestI9_ConcurrentStart(t *testing.T) {
	db := env.NewDB(t)
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []error
		srvs []*testserver.Server
	)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			srv, err := env.StartE(t, testserver.WithDB(db))
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs = append(errs, err)
				return
			}
			srvs = append(srvs, srv)
		}()
	}
	wg.Wait()
	for _, srv := range srvs {
		t.Cleanup(srv.Stop)
	}
	if len(errs) > 0 || len(srvs) != 2 {
		t.Fatalf("start errors: %v", errs)
	}
	for _, srv := range srvs {
		srv.WaitReady(t)
	}
	pool := db.Pool(t)
	for _, table := range []string{"platform_outbox_schema_migrations", "platform_audit_outbox_schema_migrations", "schema_migrations"} {
		assertOneMigration(t, pool, table)
	}
	// Both instances serve the API.
	token := agentToken(t)
	for _, srv := range srvs {
		if resp := srv.Do(t, http.MethodGet, "/v1/customers", token, nil); resp.Status != http.StatusOK {
			t.Fatalf("status = %d", resp.Status)
		}
	}
}

// assertOneMigration checks that the migrations table has one row for the
// current version, and that the version is not dirty.
func assertOneMigration(t *testing.T, pool *pgxpool.Pool, table string) {
	t.Helper()
	var n int
	var dirty bool
	err := pool.QueryRow(context.Background(), `SELECT count(*), coalesce(bool_or(dirty), false) FROM `+table).Scan(&n, &dirty)
	if err != nil {
		t.Fatalf("read %s: %v", table, err)
	}
	if n != 1 || dirty {
		t.Fatalf("%s has %d rows, dirty = %v", table, n, dirty)
	}
}

// I11: the retention jobs delete the published rows of the outbox and of the
// audit outbox. The customer rows stay.
func TestI11_Retention(t *testing.T) {
	events, audits := readers(t)
	first := started(t)
	token := agentToken(t)
	mustCreate(t, first, token, "One", "one@example.com")
	mustCreate(t, first, token, "Two", "two@example.com")
	events.WaitEvents(2)
	audits.WaitEvents(2)
	waitCount(t, first, 2, `SELECT count(*) FROM platform_outbox WHERE published_at IS NOT NULL`)
	waitCount(t, first, 2, `SELECT count(*) FROM platform_audit_outbox WHERE published_at IS NOT NULL`)
	first.Stop()

	// The second instance has a period of 1 second for the two outbox jobs. The
	// first tick runs a few seconds after the start.
	second := env.Start(t, testserver.WithDB(first.DB), testserver.WithConfigure(func(c *config.Config) {
		// The interval has the smallest value of 1 minute. The first tick runs
		// after a random wait of 1/10 of the interval.
		c.Retention.Outbox.Period, c.Retention.Outbox.Interval = time.Second, time.Minute
		c.Retention.AuditOutbox.Period, c.Retention.AuditOutbox.Interval = time.Second, time.Minute
	}))
	second.WaitReady(t)
	waitCount(t, second, 0, `SELECT count(*) FROM platform_outbox`)
	waitCount(t, second, 0, `SELECT count(*) FROM platform_audit_outbox`)
	if n := count(t, second, `SELECT count(*) FROM customers`); n != 2 {
		t.Fatalf("customer rows = %d, want 2", n)
	}
}

// waitCount waits until a query gives the number want.
func waitCount(t *testing.T, srv *testserver.Server, want int, query string, args ...any) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for {
		got := count(t, srv, query, args...)
		if got == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s gives %d after 60 seconds, want %d", query, got, want)
		}
		time.Sleep(250 * time.Millisecond)
	}
}
