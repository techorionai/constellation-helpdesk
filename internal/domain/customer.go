// Package domain holds the rules of the helpdesk. It imports the standard
// library only.
package domain

import (
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Limits of the customer fields. They are the limits of the contract.
const (
	MaxNameLength  = 200
	MaxEmailLength = 254
	MaxPhoneLength = 32
)

// Codes of the field errors and of the Problem of a customer check.
const (
	CodeValidationFailed = "validation_failed"
	CodeRequired         = "required"
	CodeTooLong          = "too_long"
	CodeInvalidValue     = "invalid_value"
)

// Names of the fields of a customer. They are also the values of
// changedFields in the event data.
const (
	FieldName  = "name"
	FieldEmail = "email"
	FieldPhone = "phone"
)

// Customer is a customer of the helpdesk.
type Customer struct {
	ID    string
	Name  string
	Email string
	// Phone is nil when the customer has no phone number.
	Phone     *string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// FieldError is one incorrect field of a customer. Field is a JSON Pointer.
type FieldError struct {
	Field   string
	Code    string
	Message string
}

// NewCustomerInput is the input to create a customer.
type NewCustomerInput struct {
	Name  string
	Email string
	Phone *string
}

// UpdateCustomerInput is the input to change a customer. A nil field does not
// change.
type UpdateCustomerInput struct {
	Name  *string
	Email *string
	Phone *string
}

// Empty tells whether the input has no field.
func (u UpdateCustomerInput) Empty() bool {
	return u.Name == nil && u.Email == nil && u.Phone == nil
}

// EmailKey returns the key of the unique index: the email in lower case.
func EmailKey(email string) string { return strings.ToLower(email) }

// Validate checks the input of a create. It returns one error for each
// incorrect field.
func (in NewCustomerInput) Validate() []FieldError {
	var errs []FieldError
	errs = append(errs, checkName("/name", in.Name)...)
	errs = append(errs, checkEmail("/email", in.Email)...)
	if in.Phone != nil {
		errs = append(errs, checkPhone("/phone", *in.Phone)...)
	}
	return errs
}

// Validate checks the fields of an update that are set.
func (u UpdateCustomerInput) Validate() []FieldError {
	var errs []FieldError
	if u.Name != nil {
		errs = append(errs, checkName("/name", *u.Name)...)
	}
	if u.Email != nil {
		errs = append(errs, checkEmail("/email", *u.Email)...)
	}
	if u.Phone != nil {
		errs = append(errs, checkPhone("/phone", *u.Phone)...)
	}
	return errs
}

// ChangedFields returns the names of the fields that the update changes, in
// the order name, email, phone. A value is equal when the text is equal, so a
// new email that differs in case only is a change.
func ChangedFields(current Customer, u UpdateCustomerInput) []string {
	var out []string
	if u.Name != nil && *u.Name != current.Name {
		out = append(out, FieldName)
	}
	if u.Email != nil && *u.Email != current.Email {
		out = append(out, FieldEmail)
	}
	if u.Phone != nil && (current.Phone == nil || *u.Phone != *current.Phone) {
		out = append(out, FieldPhone)
	}
	return out
}

// Apply returns the customer with the changed fields. It does not change the
// time of the customer.
func (c Customer) Apply(u UpdateCustomerInput) Customer {
	if u.Name != nil {
		c.Name = *u.Name
	}
	if u.Email != nil {
		c.Email = *u.Email
	}
	if u.Phone != nil {
		p := *u.Phone
		c.Phone = &p
	}
	return c
}

// LookupKey checks the email of a lookup with the rules of the email of a
// customer, and returns the key to compare with the column email_lower. An
// address that these rules refuse cannot match a stored customer, so the check
// gives a clear error early. The errors have no value of the request. The key
// keeps the spaces of the value, and a value with a space at the start or at the
// end is not valid.
func LookupKey(email string) (string, []FieldError) {
	if errs := checkEmail("/email", email); len(errs) > 0 {
		return "", errs
	}
	return EmailKey(email), nil
}

func checkName(ptr, v string) []FieldError {
	if strings.TrimSpace(v) == "" {
		return []FieldError{{Field: ptr, Code: CodeRequired, Message: "The name must have at least one character that is not a space."}}
	}
	if utf8.RuneCountInString(v) > MaxNameLength {
		return []FieldError{{Field: ptr, Code: CodeTooLong, Message: "The name has a maximum of 200 characters."}}
	}
	if !safeText(v) {
		return []FieldError{{Field: ptr, Code: CodeInvalidValue, Message: "The name must be valid text with no control characters."}}
	}
	return nil
}

func checkPhone(ptr, v string) []FieldError {
	if strings.TrimSpace(v) == "" {
		return []FieldError{{Field: ptr, Code: CodeRequired, Message: "The phone number must have at least one character that is not a space."}}
	}
	if utf8.RuneCountInString(v) > MaxPhoneLength {
		return []FieldError{{Field: ptr, Code: CodeTooLong, Message: "The phone number has a maximum of 32 characters."}}
	}
	if !safeText(v) {
		return []FieldError{{Field: ptr, Code: CodeInvalidValue, Message: "The phone number must be valid text with no control characters."}}
	}
	return nil
}

func checkEmail(ptr, v string) []FieldError {
	if v == "" {
		return []FieldError{{Field: ptr, Code: CodeRequired, Message: "The email address is required."}}
	}
	if utf8.RuneCountInString(v) > MaxEmailLength {
		return []FieldError{{Field: ptr, Code: CodeTooLong, Message: "The email address has a maximum of 254 characters."}}
	}
	// The value must be the plain address. A display name, a comment, or a
	// quoted part changes the text that ParseAddress returns.
	addr, err := mail.ParseAddress(v)
	if !safeText(v) || err != nil || addr.Name != "" || addr.Address != v {
		return []FieldError{{Field: ptr, Code: CodeInvalidValue, Message: "The email address must be one address with no display name."}}
	}
	return nil
}

// safeText tells whether v is valid UTF-8 with no control character. The
// database cannot keep U+0000.
func safeText(v string) bool {
	if !utf8.ValidString(v) {
		return false
	}
	for _, r := range v {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
