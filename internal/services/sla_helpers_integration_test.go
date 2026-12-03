//go:build integration

package services_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/techorionai/constellation-helpdesk/internal/config"
	"github.com/techorionai/constellation-helpdesk/resources/test/testserver"
)

// The helpers of the integration tests of the SLA timers (plan 012, issue 23).
// The tests use the containers of the test environment and a clock that a test
// moves.

// slaTarget and slaState are the models SlaTarget and TicketSla of the contract.
type slaTarget struct {
	DueAt       time.Time  `json:"dueAt"`
	CompletedAt *time.Time `json:"completedAt"`
	StoppedAt   *time.Time `json:"stoppedAt"`
	Breached    bool       `json:"breached"`
	Paused      bool       `json:"paused"`
	PausedAt    *time.Time `json:"pausedAt"`
}

type slaState struct {
	FirstResponse *slaTarget `json:"firstResponse"`
	Resolution    *slaTarget `json:"resolution"`
}

// slaPolicy is the model SlaPolicy of the contract.
type slaPolicy struct {
	Priority             string `json:"priority"`
	FirstResponseMinutes *int   `json:"firstResponseMinutes"`
	ResolutionMinutes    *int   `json:"resolutionMinutes"`
}

type slaPolicyList struct {
	Items []slaPolicy `json:"items"`
}

// Names of the events, the audit action, and the metrics of the SLA data.
const (
	eventSlaBreached      = "helpdesk.sla.breached"
	eventSlaPolicyUpdated = "helpdesk.sla_policy.updated"
	actionSlaPolicy       = "helpdesk:sla_policy:update"
	metricSlaBreaches     = "constellation.helpdesk.sla.breaches"
	metricFirstResponse   = "constellation.helpdesk.tickets.first_response_time"
	metricResolution      = "constellation.helpdesk.tickets.resolution_time"
	metricRepliesCreated  = "constellation.helpdesk.replies.created"
)

// testClock is a clock that a test moves.
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func newTestClock() *testClock {
	return &testClock{now: time.Now().UTC().Truncate(time.Microsecond)}
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// pollOf sets the poll interval of the SLA worker.
func pollOf(d time.Duration) testserver.Option {
	return testserver.WithConfigure(func(c *config.Config) { c.SLA.PollInterval = d })
}

var (
	// fastPoll lets the worker run each 5 seconds.
	fastPoll = pollOf(config.MinSLAPoll)
	// slowPoll keeps the worker idle after its first run.
	slowPoll = pollOf(config.MaxSLAPoll)
	// tickWait is a time that has at least 2 runs of a fast worker.
	tickWait = 2*config.MinSLAPoll + 2*time.Second
)

// slaFixture is a service with a test clock and the readers of the two streams.
type slaFixture struct {
	srv    *testserver.Server
	clock  *testClock
	agent  string
	admin  string
	events *testserver.StreamReader
	audits *testserver.StreamReader
}

func newSLAFixture(t *testing.T, opts ...testserver.Option) slaFixture {
	t.Helper()
	events, audits := readers(t)
	clock := newTestClock()
	all := append([]testserver.Option{testserver.WithClock(clock.Now)}, opts...)
	srv := started(t, all...)
	return slaFixture{srv: srv, clock: clock, agent: agentToken(t), admin: adminToken(t), events: events, audits: audits}
}

// ticket makes a customer and a ticket with the priority.
func (f slaFixture) ticket(t *testing.T, priority string) ticket {
	t.Helper()
	c := mustCreate(t, f.srv, f.agent, "Customer", fmt.Sprintf("sla-%s@customer.test", uuid.NewString()[:8]))
	return mustTicket(t, f.srv, f.agent, c.ID, "Printer "+uuid.NewString()[:8], map[string]any{"priority": priority})
}

func (f slaFixture) get(t *testing.T, id string) ticket {
	t.Helper()
	resp := f.srv.Do(t, http.MethodGet, "/v1/tickets/"+id, f.agent, nil)
	if resp.Status != http.StatusOK {
		t.Fatalf("get ticket: status = %d, body = %s", resp.Status, resp.Body)
	}
	var tk ticket
	resp.JSON(t, &tk)
	return tk
}

func (f slaFixture) putPolicy(t *testing.T, token, priority string, body map[string]any) testserver.Response {
	t.Helper()
	return f.srv.Do(t, http.MethodPut, "/v1/sla-policies/"+priority, token, jsonBody(t, body))
}

// breachData is the data of the event helpdesk.sla.breached.
type breachData struct {
	TicketID string    `json:"ticketId"`
	Number   int64     `json:"number"`
	Target   string    `json:"target"`
	Priority string    `json:"priority"`
	DueAt    time.Time `json:"dueAt"`
}

// breaches returns the breach events of a ticket in the stream.
func breaches(t *testing.T, r *testserver.StreamReader, ticketID string) []breachData {
	t.Helper()
	var out []breachData
	for _, ev := range r.Events() {
		if ev.Type != eventSlaBreached || ev.Subject != "tickets/"+ticketID {
			continue
		}
		var d breachData
		if err := json.Unmarshal(ev.Data, &d); err != nil {
			t.Fatalf("breach data %s: %v", ev.Data, err)
		}
		out = append(out, d)
	}
	return out
}

// waitBreaches waits until the stream has n breach events of the ticket.
func waitBreaches(t *testing.T, r *testserver.StreamReader, ticketID string, n int) []breachData {
	t.Helper()
	deadline := time.Now().Add(45 * time.Second)
	for {
		if got := breaches(t, r, ticketID); len(got) >= n {
			return got
		}
		if time.Now().After(deadline) {
			t.Fatalf("the stream has %d breach events of %s after 45 seconds, want %d", len(breaches(t, r, ticketID)), ticketID, n)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// targetsOf returns the target names of the breach events.
func targetsOf(b []breachData) []string {
	out := make([]string, 0, len(b))
	for _, d := range b {
		out = append(out, d.Target)
	}
	return out
}

// histogramCount returns the number of values of a float histogram with the
// attributes.
func histogramCount(t *testing.T, name string, attrs ...attribute.KeyValue) uint64 {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := metricReader.Collect(context.Background(), &rm); err != nil {
		t.Fatal(err)
	}
	want := attribute.NewSet(attrs...)
	var total uint64
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			h, ok := m.Data.(metricdata.Histogram[float64])
			if m.Name != name || !ok {
				continue
			}
			for _, dp := range h.DataPoints {
				if dp.Attributes.Equals(&want) {
					total += dp.Count
				}
			}
		}
	}
	return total
}

// wantDue checks a target that has the due time of the policy and no other state.
func wantDue(t *testing.T, label string, got *slaTarget, created time.Time, minutes int) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s: no target", label)
	}
	if want := created.Add(time.Duration(minutes) * time.Minute); !got.DueAt.Equal(want) {
		t.Fatalf("%s: dueAt = %s, want %s", label, got.DueAt, want)
	}
	if got.Breached || got.Paused || got.CompletedAt != nil || got.StoppedAt != nil {
		t.Fatalf("%s: target = %+v", label, got)
	}
}
