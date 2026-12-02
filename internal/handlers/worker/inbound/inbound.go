// Package inbound is the consumer of the event stream of the email service. It
// is a primary adapter. It reads a CloudEvent of the type
// email.inbound.received and calls the application layer.
package inbound

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"

	"github.com/techorionai/constellation-platform-go/executor"
	"github.com/techorionai/constellation-platform-go/streams"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/techorionai/constellation-helpdesk/internal/app/commands"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/inboundmail"
)

// EventType is the only event type that the handler uses.
const EventType = "email.inbound.received"

// Kinds of a failed read. They are the values of the attribute kind of the
// metric constellation.helpdesk.inbound.read_errors.
const (
	KindDenied   = "denied"
	KindRejected = "rejected"
	KindInvalid  = "invalid"
	KindConflict = "conflict"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// cloudEvent is the part of the CloudEvent that the handler reads.
type cloudEvent struct {
	ID     string          `json:"id"`
	Source string          `json:"source"`
	Type   string          `json:"type"`
	Data   json.RawMessage `json:"data"`
}

// eventData is the data of the event email.inbound.received. A pointer field
// shows a field that is missing.
type eventData struct {
	InboundMessageID *string `json:"inboundMessageId"`
	RecipientCount   *int    `json:"recipientCount"`
	SizeBytes        *int64  `json:"sizeBytes"`
	AttachmentCount  *int    `json:"attachmentCount"`
	HasText          *bool   `json:"hasText"`
	HasHTML          *bool   `json:"hasHtml"`
	IsReply          *bool   `json:"isReply"`
	AutoSubmitted    *bool   `json:"autoSubmitted"`
	Verdicts         *struct {
		Spam  *domain.InboundVerdict `json:"spam"`
		Virus *domain.InboundVerdict `json:"virus"`
		SPF   *domain.InboundVerdict `json:"spf"`
		DKIM  *domain.InboundVerdict `json:"dkim"`
		DMARC *domain.InboundVerdict `json:"dmarc"`
	} `json:"verdicts"`
}

// valid checks the data against the dataSchema of the event type: each field
// is present and in its range. A field that the schema does not know does not
// make the data invalid, so a later field of the email service does not make
// the helpdesk drop its events.
func (d eventData) valid() bool {
	if d.InboundMessageID == nil || !uuidPattern.MatchString(*d.InboundMessageID) {
		return false
	}
	if d.RecipientCount == nil || *d.RecipientCount < 1 || *d.RecipientCount > 100 ||
		d.SizeBytes == nil || *d.SizeBytes < 0 ||
		d.AttachmentCount == nil || *d.AttachmentCount < 0 || *d.AttachmentCount > 200 ||
		d.HasText == nil || d.HasHTML == nil || d.IsReply == nil || d.AutoSubmitted == nil || d.Verdicts == nil {
		return false
	}
	for _, v := range []*domain.InboundVerdict{
		d.Verdicts.Spam, d.Verdicts.Virus, d.Verdicts.SPF, d.Verdicts.DKIM, d.Verdicts.DMARC,
	} {
		if v == nil || !v.Valid() {
			return false
		}
	}
	return true
}

// Handler is the handler of the stream consumer.
type Handler struct {
	cmd        executor.ExecutorWithReturn[commands.ReceiveInboundEmail, string]
	log        *slog.Logger
	readErrors metric.Int64Counter
}

// New makes the handler.
func New(cmd executor.ExecutorWithReturn[commands.ReceiveInboundEmail, string], log *slog.Logger) (*Handler, error) {
	if cmd == nil {
		return nil, errors.New("make the inbound handler: the command is required")
	}
	if log == nil {
		log = slog.Default()
	}
	c, err := otel.Meter("helpdesk").Int64Counter("constellation.helpdesk.inbound.read_errors",
		metric.WithUnit("{error}"),
		metric.WithDescription("Reads of an inbound message that failed with an error that a retry does not fix, by kind."))
	if err != nil {
		return nil, fmt.Errorf("make the read error counter: %w", err)
	}
	return &Handler{cmd: cmd, log: log, readErrors: c}, nil
}

// Handle handles one message of the stream. It acknowledges (returns nil) an
// event of another type, an event that is not valid, and a processed event. An
// error leaves the message pending, so a later claim delivers it again (the
// consumer uses NeverDrop). The log records have the stream ID and no event
// data.
func (h *Handler) Handle(ctx context.Context, m streams.Message) error {
	var ev cloudEvent
	if err := json.Unmarshal(m.Event, &ev); err != nil || ev.ID == "" || ev.Type == "" {
		h.log.ErrorContext(ctx, "the helpdesk dropped an email event that is not valid", "stream_id", m.ID)
		return nil
	}
	if ev.Type != EventType {
		return nil
	}
	var data eventData
	if err := json.Unmarshal(ev.Data, &data); err != nil || !data.valid() {
		h.log.ErrorContext(ctx, "the helpdesk dropped an email event with data that is not valid", "stream_id", m.ID, "type", ev.Type)
		return nil
	}
	_, err := h.cmd.Execute(ctx, commands.ReceiveInboundEmail{InboundMessageID: *data.InboundMessageID, EventID: ev.ID})
	if err == nil {
		return nil
	}
	// A stop of the service is not a failure.
	if errors.Is(err, context.Canceled) {
		return err
	}
	if kind := readErrorKind(err); kind != "" {
		h.readErrors.Add(context.WithoutCancel(ctx), 1, metric.WithAttributes(attribute.String("kind", kind)))
		h.log.ErrorContext(ctx, "the helpdesk cannot read an inbound message, and an operator must fix the cause",
			"stream_id", m.ID, "kind", kind)
	}
	return fmt.Errorf("handle the inbound email event: %w", err)
}

// readErrorKind returns the kind of a read error that an operator must fix, or
// an empty text for each other error.
func readErrorKind(err error) string {
	switch {
	case errors.Is(err, inboundmail.ErrDenied):
		return KindDenied
	case errors.Is(err, inboundmail.ErrRejected):
		return KindRejected
	case errors.Is(err, inboundmail.ErrInvalid):
		return KindInvalid
	case errors.Is(err, inboundmail.ErrConflict):
		return KindConflict
	}
	return ""
}
