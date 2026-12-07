package queries

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"github.com/techorionai/constellation-helpdesk/internal/ports/customers"
	"github.com/techorionai/constellation-helpdesk/internal/ports/messages"
	"github.com/techorionai/constellation-helpdesk/internal/ports/teams"
	"github.com/techorionai/constellation-helpdesk/internal/ports/tickets"
)

// Operations that a page token can belong to. They are the operation IDs of the
// contract. A token of one operation does not work for another operation.
const (
	OpCustomersList = "Customers_list"
	OpTicketsList   = "Tickets_list"
	// OpTicketMessagesList is the operation of the list of the messages of a ticket.
	OpTicketMessagesList = "TicketMessages_list"
	// OpTeamsList is the operation of the list of the teams.
	OpTeamsList = "Teams_list"
)

// checkBytes is the length of the check value at the end of a token.
const checkBytes = 6

var errPageToken = errors.New("the page token is not valid")

// pageTokenBody is the content of a page token: the operation, the filters of
// the operation, and the position after the last item. A customer list has no
// filter, and a filter that the request does not use is not in the token.
type pageTokenBody struct {
	Op       string `json:"op"`
	Created  string `json:"c"`
	ID       string `json:"i"`
	Status   string `json:"s,omitempty"`
	Priority string `json:"p,omitempty"`
	Customer string `json:"u,omitempty"`
	// Sla is the filter slaBreached of a list of tickets: "true" or "false". It is
	// empty if the request has no filter.
	Sla string `json:"b,omitempty"`
	// Ticket is the ticket of a list of messages. A token works for this ticket only.
	Ticket string `json:"t,omitempty"`
	// Assignee is the filter assigneeId of a list of tickets as the request sent
	// it, for example me. The token of one caller never gives the tickets of
	// another caller.
	Assignee string `json:"a,omitempty"`
	// Team is the filter teamId of a list of tickets.
	Team string `json:"m,omitempty"`
	// Name is the name of the last team of a list of teams.
	Name string `json:"n,omitempty"`
}

// EncodePageToken makes an opaque token for the list of customers. The token
// ends with a short check value, so that a changed token is easy to find. The
// value is no protection against a caller that makes a token of its own: such a
// token only moves the position in the list that the caller can read.
func EncodePageToken(op string, c customers.Cursor) string {
	return encodeToken(pageTokenBody{Op: op, Created: c.CreatedAt.UTC().Format(time.RFC3339Nano), ID: c.ID})
}

// encodeTicketPageToken makes the token for the list of tickets. The token has
// the filters of the request.
func encodeTicketPageToken(f tickets.Filter, assignee string, c tickets.Cursor) string {
	return encodeToken(pageTokenBody{
		Op: OpTicketsList, Created: c.CreatedAt.UTC().Format(time.RFC3339Nano), ID: c.ID,
		Status: string(f.Status), Priority: string(f.Priority), Customer: f.CustomerID, Sla: slaFilterText(f.SlaBreached),
		Assignee: assignee, Team: f.TeamID,
	})
}

// slaFilterText returns the value of the filter slaBreached for a token.
func slaFilterText(v *bool) string {
	switch {
	case v == nil:
		return ""
	case *v:
		return "true"
	default:
		return "false"
	}
}

func encodeToken(b pageTokenBody) string {
	body, err := json.Marshal(b)
	if err != nil {
		// The body has strings only.
		panic(err)
	}
	sum := sha256.Sum256(body)
	return base64.RawURLEncoding.EncodeToString(append(body, sum[:checkBytes]...))
}

// decodePageToken reads a token of the list of customers. It returns an error
// for a token that is not valid, that has another operation, or that was
// changed.
func decodePageToken(op, token string) (customers.Cursor, error) {
	b, err := decodeToken(op, token)
	if err != nil || b.Status != "" || b.Priority != "" || b.Customer != "" || b.Ticket != "" || b.Sla != "" ||
		b.Assignee != "" || b.Team != "" || b.Name != "" {
		return customers.Cursor{}, errPageToken
	}
	created, err := time.Parse(time.RFC3339Nano, b.Created)
	if err != nil || !validUUID(b.ID) {
		return customers.Cursor{}, errPageToken
	}
	return customers.Cursor{CreatedAt: created, ID: b.ID}, nil
}

// decodeTicketPageToken reads a token of the list of tickets. It returns an
// error for a token that is not valid, that has another operation, that has
// other filters than f, or that was changed.
func decodeTicketPageToken(f tickets.Filter, assignee, token string) (tickets.Cursor, error) {
	b, err := decodeToken(OpTicketsList, token)
	if err != nil || b.Status != string(f.Status) || b.Priority != string(f.Priority) || b.Customer != f.CustomerID || b.Ticket != "" ||
		b.Sla != slaFilterText(f.SlaBreached) || b.Assignee != assignee || b.Team != f.TeamID || b.Name != "" {
		return tickets.Cursor{}, errPageToken
	}
	created, err := time.Parse(time.RFC3339Nano, b.Created)
	if err != nil || !validUUID(b.ID) {
		return tickets.Cursor{}, errPageToken
	}
	return tickets.Cursor{CreatedAt: created, ID: b.ID}, nil
}

// encodeMessagePageToken makes the token for the list of the messages of a
// ticket. The token has the ticket ID.
func encodeMessagePageToken(ticketID string, c messages.Cursor) string {
	return encodeToken(pageTokenBody{
		Op: OpTicketMessagesList, Created: c.CreatedAt.UTC().Format(time.RFC3339Nano), ID: c.ID, Ticket: ticketID,
	})
}

// decodeMessagePageToken reads a token of the list of the messages of a ticket.
// It returns an error for a token that is not valid, that is for another
// operation or another ticket, or that was changed.
func decodeMessagePageToken(ticketID, token string) (messages.Cursor, error) {
	b, err := decodeToken(OpTicketMessagesList, token)
	if err != nil || b.Ticket != ticketID || b.Status != "" || b.Priority != "" || b.Customer != "" || b.Sla != "" ||
		b.Assignee != "" || b.Team != "" || b.Name != "" {
		return messages.Cursor{}, errPageToken
	}
	created, err := time.Parse(time.RFC3339Nano, b.Created)
	if err != nil || !validUUID(b.ID) {
		return messages.Cursor{}, errPageToken
	}
	return messages.Cursor{CreatedAt: created, ID: b.ID}, nil
}

// encodeTeamPageToken makes the token for the list of teams. The token has the
// name of the last team.
func encodeTeamPageToken(c teams.Cursor) string {
	return encodeToken(pageTokenBody{Op: OpTeamsList, ID: c.ID, Name: c.Name})
}

// decodeTeamPageToken reads a token of the list of teams. It returns an error for
// a token that is not valid, that is for another operation, or that was changed.
func decodeTeamPageToken(token string) (teams.Cursor, error) {
	b, err := decodeToken(OpTeamsList, token)
	if err != nil || b.Created != "" || b.Status != "" || b.Priority != "" || b.Customer != "" || b.Ticket != "" || b.Sla != "" ||
		b.Assignee != "" || b.Team != "" || b.Name == "" || !validUUID(b.ID) {
		return teams.Cursor{}, errPageToken
	}
	return teams.Cursor{Name: b.Name, ID: b.ID}, nil
}

func decodeToken(op, token string) (pageTokenBody, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) <= checkBytes {
		return pageTokenBody{}, errPageToken
	}
	body, check := raw[:len(raw)-checkBytes], raw[len(raw)-checkBytes:]
	sum := sha256.Sum256(body)
	if subtle.ConstantTimeCompare(sum[:checkBytes], check) != 1 {
		return pageTokenBody{}, errPageToken
	}
	var b pageTokenBody
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&b); err != nil || b.Op != op {
		return pageTokenBody{}, errPageToken
	}
	return b, nil
}

// validUUID tells whether s is a UUID in lower case text form.
func validUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
				return false
			}
		}
	}
	return true
}
