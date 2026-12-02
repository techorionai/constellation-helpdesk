package inbound_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/techorionai/constellation-platform-go/executor"
	"github.com/techorionai/constellation-platform-go/streams"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/techorionai/constellation-helpdesk/internal/app/commands"
	"github.com/techorionai/constellation-helpdesk/internal/handlers/worker/inbound"
	"github.com/techorionai/constellation-helpdesk/internal/ports/inboundmail"
)

const msgID = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e40"

var reader = sdkmetric.NewManualReader()

func init() { otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))) }

func readErrors(t *testing.T, kind string) int64 {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatal(err)
	}
	want := attribute.NewSet(attribute.String("kind", kind))
	var total int64
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			sum, ok := m.Data.(metricdata.Sum[int64])
			if m.Name != "constellation.helpdesk.inbound.read_errors" || !ok {
				continue
			}
			for _, dp := range sum.DataPoints {
				if dp.Attributes.Equals(&want) {
					total += dp.Value
				}
			}
		}
	}
	return total
}

type setup struct {
	calls []commands.ReceiveInboundEmail
	err   error
	log   *bytes.Buffer
	h     *inbound.Handler
}

func newSetup(t *testing.T) *setup {
	t.Helper()
	s := &setup{log: &bytes.Buffer{}}
	cmd := executor.FuncWithReturn[commands.ReceiveInboundEmail, string](func(_ context.Context, c commands.ReceiveInboundEmail) (string, error) {
		s.calls = append(s.calls, c)
		return "ticket_created", s.err
	})
	h, err := inbound.New(cmd, slog.New(slog.NewTextHandler(s.log, nil)))
	if err != nil {
		t.Fatal(err)
	}
	s.h = h
	return s
}

func event(typ, data string) streams.Message {
	return streams.Message{ID: "1-0", Event: []byte(fmt.Sprintf(
		`{"specversion":"1.0","id":"e1","source":"/email","type":%q,"data":%s}`, typ, data))}
}

func goodData() string {
	return `{"inboundMessageId":"` + msgID + `","recipientCount":1,"sizeBytes":10,"attachmentCount":0,"hasText":true,"hasHtml":false,` +
		`"isReply":false,"autoSubmitted":false,"verdicts":{"spam":"pass","virus":"pass","spf":"pass","dkim":"pass","dmarc":"pass"}}`
}

// InboundU14: an event of another type, and data that does not match the
// schema, call no command. The first gives nil. The second gives nil with an
// error log record.
func TestInboundU14_Handler(t *testing.T) {
	s := newSetup(t)
	ctx := context.Background()
	if err := s.h.Handle(ctx, event("email.message.sent", `{"x":1}`)); err != nil || len(s.calls) != 0 || s.log.Len() != 0 {
		t.Fatalf("other type: error = %v, calls = %d, log = %q", err, len(s.calls), s.log)
	}
	bad := map[string]string{
		"not an object":    `"text"`,
		"no ID":            strings.Replace(goodData(), `"inboundMessageId":"`+msgID+`",`, "", 1),
		"ID not a UUID":    strings.Replace(goodData(), msgID, "ABC", 1),
		"upper case ID":    strings.Replace(goodData(), msgID, strings.ToUpper(msgID), 1),
		"no verdicts":      strings.Replace(goodData(), `"verdicts":{"spam":"pass","virus":"pass","spf":"pass","dkim":"pass","dmarc":"pass"}`, `"x":1`, 1),
		"unknown verdict":  strings.Replace(goodData(), `"spam":"pass"`, `"spam":"maybe"`, 1),
		"recipient count":  strings.Replace(goodData(), `"recipientCount":1`, `"recipientCount":0`, 1),
		"attachment count": strings.Replace(goodData(), `"attachmentCount":0`, `"attachmentCount":201`, 1),
		"text type":        strings.Replace(goodData(), `"hasText":true`, `"hasText":"yes"`, 1),
	}
	for name, data := range bad {
		before := len(s.calls)
		s.log.Reset()
		if err := s.h.Handle(ctx, event("email.inbound.received", data)); err != nil {
			t.Errorf("%s: error = %v, want nil", name, err)
		}
		if len(s.calls) != before {
			t.Errorf("%s: the command ran", name)
		}
		if !strings.Contains(s.log.String(), "level=ERROR") || strings.Contains(s.log.String(), msgID) {
			t.Errorf("%s: log = %q, want an error record with no event data", name, s.log)
		}
	}
	for name, raw := range map[string]string{"not JSON": "{", "no ID": `{"type":"email.inbound.received"}`, "empty": `{}`} {
		s.log.Reset()
		if err := s.h.Handle(ctx, streams.Message{ID: "2-0", Event: []byte(raw)}); err != nil || !strings.Contains(s.log.String(), "level=ERROR") {
			t.Errorf("%s: error = %v, log = %q", name, err, s.log)
		}
	}
	// Data of a later version with a field that this version does not know is
	// not dropped.
	s.log.Reset()
	extra := strings.Replace(goodData(), `"hasText":true`, `"hasText":true,"newField":1`, 1)
	if err := s.h.Handle(ctx, event("email.inbound.received", extra)); err != nil || len(s.calls) != 1 {
		t.Fatalf("data with a new field: error = %v, calls = %d", err, len(s.calls))
	}
	if s.calls[0].InboundMessageID != msgID || s.calls[0].EventID != "e1" {
		t.Fatalf("command = %+v", s.calls[0])
	}
}

// InboundU13: the handler maps the errors of the read. A retry error gives an
// error with no error record. A config error gives an error, an error record,
// and the metric. A cancel gives an error with no record.
func TestInboundU13_Errors(t *testing.T) {
	ctx := context.Background()
	retry := []error{
		fmt.Errorf("read: %w", inboundmail.ErrUnavailable),
		errors.New("receive inbound email: database"),
		fmt.Errorf("receive: %w", context.Canceled),
	}
	for _, e := range retry {
		s := newSetup(t)
		s.err = e
		if err := s.h.Handle(ctx, event("email.inbound.received", goodData())); !errors.Is(err, e) {
			t.Errorf("%v: error = %v, want the same error", e, err)
		}
		if strings.Contains(s.log.String(), "level=ERROR") {
			t.Errorf("%v: log = %q, want no error record", e, s.log)
		}
	}
	kinds := map[string]error{
		"denied": inboundmail.ErrDenied, "rejected": inboundmail.ErrRejected,
		"invalid": inboundmail.ErrInvalid, "conflict": inboundmail.ErrConflict,
	}
	for kind, e := range kinds {
		s := newSetup(t)
		s.err = fmt.Errorf("read the inbound message: %w: status 403", e)
		before := readErrors(t, kind)
		if err := s.h.Handle(ctx, event("email.inbound.received", goodData())); !errors.Is(err, e) {
			t.Errorf("%s: error = %v", kind, err)
		}
		if !strings.Contains(s.log.String(), "level=ERROR") || !strings.Contains(s.log.String(), "kind="+kind) ||
			strings.Contains(s.log.String(), msgID) {
			t.Errorf("%s: log = %q", kind, s.log)
		}
		if got := readErrors(t, kind) - before; got != 1 {
			t.Errorf("%s: read_errors changed by %d, want 1", kind, got)
		}
	}
	// Not found is a result of the command (expired), not an error: the handler
	// returns nil.
	s := newSetup(t)
	if err := s.h.Handle(ctx, event("email.inbound.received", goodData())); err != nil {
		t.Fatalf("a result with no error: %v", err)
	}
}
