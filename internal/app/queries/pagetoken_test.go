package queries

import (
	"testing"
	"time"

	"github.com/techorionai/constellation-helpdesk/internal/ports/customers"
)

// A token of one operation does not work for another operation. A token with
// a bad position, or with an unknown member, is not valid.
func TestPageTokenOperationAndShape(t *testing.T) {
	cursor := customers.Cursor{
		CreatedAt: time.Date(2026, 11, 28, 10, 0, 0, 123456000, time.UTC),
		ID:        "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f",
	}
	token := encodePageToken(opListCustomers, cursor)
	got, err := decodePageToken(opListCustomers, token)
	if err != nil || !got.CreatedAt.Equal(cursor.CreatedAt) || got.ID != cursor.ID {
		t.Fatalf("cursor = %+v, error = %v", got, err)
	}
	if _, err := decodePageToken("tickets.list", token); err == nil {
		t.Fatal("a token of another operation must not be valid")
	}
	for name, bad := range map[string]string{
		"bad ID":   encodePageToken(opListCustomers, customers.Cursor{CreatedAt: cursor.CreatedAt, ID: "not-a-uuid"}),
		"upper ID": encodePageToken(opListCustomers, customers.Cursor{CreatedAt: cursor.CreatedAt, ID: "0192F2C4-7B1E-7C3A-9D4E-5A6B7C8D9E0F"}),
		"empty":    "",
	} {
		if _, err := decodePageToken(opListCustomers, bad); err == nil {
			t.Errorf("%s: the token must not be valid", name)
		}
	}
}
