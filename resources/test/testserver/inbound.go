package testserver

import (
	"bytes"
	"context"
	_ "embed" // The copies of the contract files of the email service.
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/techorionai/constellation-platform-go/auth/jwt"
	"github.com/techorionai/constellation-platform-go/clients/email"
	streamsvalkey "github.com/techorionai/constellation-platform-go/streams/valkey"
	"gopkg.in/yaml.v3"
)

// The copies of the files of constellation-contracts (the tag in the file
// emailcontract/CONTRACTS_VERSION) that the tests use to check the answers of
// the local email server and the events that the tests write.
var (
	//go:embed emailcontract/Constellation.Email.openapi.yaml
	emailOpenAPI []byte
	//go:embed emailcontract/email.event-types.json
	emailEventTypes []byte
)

// Names of the email contract.
const (
	// InboundReadScope is the scope of the read of an inbound message.
	InboundReadScope = "email:inbound:read"
	// EmailStream is the key of the event stream of the email service.
	EmailStream = "events.stream:email"
	// InboundEventType is the type of the event of an inbound message.
	InboundEventType = "email.inbound.received"
)

// InboundMessage is the inbound message of the email contract.
type InboundMessage = email.InboundMessage

// NewInboundMessage makes a message with a new ID. It has one sender, one
// recipient, a text part, no attachment, and the verdict pass for each check. A
// test changes the fields that it needs.
func NewInboundMessage(from, to, subject, text string) InboundMessage {
	name := "Customer"
	return InboundMessage{
		Id:          uuid.New(),
		ReceivedAt:  time.Now().UTC().Truncate(time.Millisecond),
		Recipients:  []string{to},
		From:        []email.InboundAddress{{Address: from, Name: &name}},
		Subject:     &subject,
		Text:        &text,
		SizeBytes:   int64(len(text)) + 200,
		Attachments: []email.InboundAttachment{},
		Verdicts: email.InboundVerdicts{
			Spam: "pass", Virus: "pass", Spf: "pass", Dkim: "pass", Dmarc: "pass",
		},
	}
}

func compile(raw []byte, fragment string) (*jsonschema.Schema, error) {
	parsed, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	if err := c.AddResource("mem:///schema.json", parsed); err != nil {
		return nil, err
	}
	return c.Compile("mem:///schema.json" + fragment)
}

// openAPISchema compiles one schema of the components of the email OpenAPI
// file.
func openAPISchema(name string) (*jsonschema.Schema, error) {
	var doc any
	if err := yaml.Unmarshal(emailOpenAPI, &doc); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return compile(raw, "#/components/schemas/"+name)
}

// eventDataSchema compiles the dataSchema of an event type of the email event
// type file.
func eventDataSchema(typ string) (*jsonschema.Schema, error) {
	var file struct {
		EventTypes []struct {
			Type       string          `json:"type"`
			DataSchema json.RawMessage `json:"dataSchema"`
		} `json:"eventTypes"`
	}
	if err := json.Unmarshal(emailEventTypes, &file); err != nil {
		return nil, err
	}
	for _, et := range file.EventTypes {
		if et.Type == typ {
			return compile(et.DataSchema, "")
		}
	}
	return nil, fmt.Errorf("the email event type file has no type %q", typ)
}

// InboundServer is a local HTTP server for the operation InboundMessages_get of
// the email service (plan 033 D17). The email service makes an inbound message
// only from an SNS notice with a certificate URL on a host of AWS, so no
// container can make one. The server checks the bearer token of each request
// with the real issuer, checks each answer against the schema of the email
// OpenAPI file, and forwards each other path to the email service container.
type InboundServer struct {
	// URL is the base URL of the server. Set the email URL of the service to it.
	URL string

	t        testing.TB
	srv      *httptest.Server
	verifier *jwt.Verifier
	schema   *jsonschema.Schema

	mu       sync.Mutex
	messages map[string][]byte
	failures map[string][]int
	reads    map[string]int
	denied   map[string]int
}

// NewInboundServer starts the server. The cleanup of the test stops it.
func (e *Env) NewInboundServer(t testing.TB) *InboundServer {
	t.Helper()
	schema, err := openAPISchema("InboundMessage")
	if err != nil {
		t.Fatalf("testserver: compile the schema InboundMessage: %v", err)
	}
	verifier, err := jwt.New(jwt.Config{
		Issuer: e.IssuerURL, Audience: "email", RefreshInterval: time.Minute, MinRefetchInterval: time.Second,
		HTTPTimeout: 5 * time.Second, AllowInsecureHTTP: true,
	})
	if err != nil {
		t.Fatalf("testserver: make the token verifier: %v", err)
	}
	verifier.Start(context.Background())
	target, err := url.Parse(e.EmailURL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) { r.SetURL(target) }}
	s := &InboundServer{
		t: t, verifier: verifier, schema: schema,
		messages: map[string][]byte{}, failures: map[string][]int{}, reads: map[string]int{}, denied: map[string]int{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/inbound-messages/{id}", s.get)
	mux.Handle("/", proxy)
	s.srv = httptest.NewServer(mux)
	s.URL = s.srv.URL
	t.Cleanup(func() {
		s.srv.Close()
		verifier.Close()
	})
	return s
}

// Add stores a message, so that the server can return it. It checks the message
// against the schema of the contract and returns the ID.
func (s *InboundServer) Add(m InboundMessage) string {
	s.t.Helper()
	raw, err := json.Marshal(m)
	if err != nil {
		s.t.Fatalf("testserver: encode the inbound message: %v", err)
	}
	s.checkSchema(raw)
	id := m.Id.String()
	s.mu.Lock()
	s.messages[id] = raw
	s.mu.Unlock()
	return id
}

// FailNext makes the next reads of the message answer with the statuses, one
// status for each read, before the server answers with the message. The status
// 404 gives a problem with the code inbound_message_not_found.
func (s *InboundServer) FailNext(id string, statuses ...int) {
	s.mu.Lock()
	s.failures[id] = append(s.failures[id], statuses...)
	s.mu.Unlock()
}

// Reads returns the number of reads of a message that came with a valid token
// with the scope email:inbound:read.
func (s *InboundServer) Reads(id string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reads[id]
}

// Denied returns the number of reads of a message that the token check refused.
func (s *InboundServer) Denied(id string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.denied[id]
}

func (s *InboundServer) checkSchema(raw []byte) {
	s.t.Helper()
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		s.t.Errorf("testserver: the inbound message is not JSON: %v", err)
		return
	}
	if err := s.schema.Validate(doc); err != nil {
		s.t.Errorf("testserver: the inbound message does not match the email contract: %v", err)
	}
}

func problem(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"type": "about:blank", "title": http.StatusText(status), "status": status, "code": code})
}

func (s *InboundServer) get(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		s.deny(id)
		problem(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	p, err := s.verifier.Verify(r.Context(), token)
	if err != nil {
		s.deny(id)
		problem(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !slices.Contains(p.Scopes, InboundReadScope) {
		s.deny(id)
		problem(w, http.StatusForbidden, "forbidden")
		return
	}
	s.mu.Lock()
	s.reads[id]++
	var status int
	if f := s.failures[id]; len(f) > 0 {
		status, s.failures[id] = f[0], f[1:]
	}
	raw, found := s.messages[id]
	s.mu.Unlock()
	switch {
	case status == http.StatusNotFound || (status == 0 && !found):
		problem(w, http.StatusNotFound, "inbound_message_not_found")
		return
	case status != 0:
		problem(w, status, "unavailable")
		return
	}
	s.checkSchema(raw)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	_, _ = w.Write(raw)
}

func (s *InboundServer) deny(id string) {
	s.mu.Lock()
	s.denied[id]++
	s.mu.Unlock()
}

// InboundEventData returns the data of the event email.inbound.received for a
// message.
func InboundEventData(m InboundMessage) map[string]any {
	isReply := m.InReplyTo != nil || (m.References != nil && len(*m.References) > 0)
	return map[string]any{
		"inboundMessageId": m.Id.String(),
		"recipientCount":   len(m.Recipients),
		"sizeBytes":        m.SizeBytes,
		"attachmentCount":  len(m.Attachments),
		"hasText":          m.Text != nil,
		"hasHtml":          m.Html != nil,
		"isReply":          isReply,
		"autoSubmitted":    m.AutoSubmitted,
		"verdicts": map[string]any{
			"spam": m.Verdicts.Spam, "virus": m.Verdicts.Virus, "spf": m.Verdicts.Spf,
			"dkim": m.Verdicts.Dkim, "dmarc": m.Verdicts.Dmarc,
		},
	}
}

// PublishInbound writes the event email.inbound.received for a message to the
// stream of the email service, as the Valkey admin user. The data agrees with
// the dataSchema of the event type file. It returns the ID of the CloudEvent.
func (e *Env) PublishInbound(t testing.TB, m InboundMessage) string {
	t.Helper()
	data := InboundEventData(m)
	schema, err := eventDataSchema(InboundEventType)
	if err != nil {
		t.Fatalf("testserver: %v", err)
	}
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(doc); err != nil {
		t.Fatalf("testserver: the event data does not match the email contract: %v", err)
	}
	return e.PublishEmailEvent(t, InboundEventType, "/email", data)
}

// PublishEmailEvent writes a CloudEvent to the stream of the email service. It
// returns the ID of the event.
func (e *Env) PublishEmailEvent(t testing.TB, typ, source string, data any) string {
	t.Helper()
	id := uuid.NewString()
	ev, err := json.Marshal(map[string]any{
		"specversion": "1.0", "id": id, "source": source, "type": typ,
		"time": time.Now().UTC().Format(time.RFC3339Nano), "datacontenttype": "application/json", "data": data,
	})
	if err != nil {
		t.Fatal(err)
	}
	e.PublishRaw(t, ev)
	return id
}

// PublishRaw writes the bytes of a CloudEvent to the stream of the email
// service.
func (e *Env) PublishRaw(t testing.TB, event []byte) {
	t.Helper()
	c := e.ValkeyAdmin(t)
	err := c.Do(context.Background(), c.B().Xadd().Key(EmailStream).Id("*").FieldValue().FieldValue("event", string(event)).Build()).Error()
	if err != nil {
		t.Fatalf("testserver: write to the stream of the email service: %v", err)
	}
}

// ConsumerGroups returns the consumer groups of the stream of the email
// service.
func (e *Env) ConsumerGroups(t testing.TB) []string {
	t.Helper()
	groups, err := streamsvalkey.Groups(context.Background(), e.ValkeyAdmin(t), "email")
	if err != nil {
		t.Fatalf("testserver: list the consumer groups: %v", err)
	}
	return groups
}

// WaitConsumerGroup waits until the stream of the email service has the group.
func (e *Env) WaitConsumerGroup(t testing.TB, group string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		if slices.Contains(e.ConsumerGroups(t), group) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("testserver: the stream of the email service has no group %q after 30 seconds", group)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// newInboundGroup returns the name of a consumer group that no other server of
// the tests uses.
func (e *Env) newInboundGroup() string {
	e.mu.Lock()
	e.dbSeq++
	n := e.dbSeq
	e.mu.Unlock()
	return fmt.Sprintf("helpdesk.t%d_%d", time.Now().Unix(), n)
}
