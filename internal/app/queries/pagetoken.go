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
)

// Operations that a page token can belong to. They are the operation IDs of the
// contract. A token of one operation does not work for another operation.
const (
	OpCustomersList = "Customers_list"
	OpTicketsList   = "Tickets_list"
)

// checkBytes is the length of the check value at the end of a token.
const checkBytes = 6

var errPageToken = errors.New("the page token is not valid")

// pageTokenBody is the content of a page token: the operation, the filters of
// the operation, and the position after the last item. A customer list has no
// filter.
type pageTokenBody struct {
	Op      string `json:"op"`
	Created string `json:"c"`
	ID      string `json:"i"`
}

// EncodePageToken makes an opaque token. The token ends with a short check
// value, so that a changed token is easy to find. The value is no protection
// against a caller that makes a token of its own: such a token only moves the
// position in the list that the caller can read.
func EncodePageToken(op string, c customers.Cursor) string {
	body, err := json.Marshal(pageTokenBody{Op: op, Created: c.CreatedAt.UTC().Format(time.RFC3339Nano), ID: c.ID})
	if err != nil {
		// The body has strings only.
		panic(err)
	}
	sum := sha256.Sum256(body)
	return base64.RawURLEncoding.EncodeToString(append(body, sum[:checkBytes]...))
}

// decodePageToken reads a token of the operation. It returns an error for a
// token that is not valid, that has another operation, or that was changed.
func decodePageToken(op, token string) (customers.Cursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) <= checkBytes {
		return customers.Cursor{}, errPageToken
	}
	body, check := raw[:len(raw)-checkBytes], raw[len(raw)-checkBytes:]
	sum := sha256.Sum256(body)
	if subtle.ConstantTimeCompare(sum[:checkBytes], check) != 1 {
		return customers.Cursor{}, errPageToken
	}
	var b pageTokenBody
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&b); err != nil || b.Op != op {
		return customers.Cursor{}, errPageToken
	}
	created, err := time.Parse(time.RFC3339Nano, b.Created)
	if err != nil || !validUUID(b.ID) {
		return customers.Cursor{}, errPageToken
	}
	return customers.Cursor{CreatedAt: created, ID: b.ID}, nil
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
