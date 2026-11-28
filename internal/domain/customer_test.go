package domain_test

import (
	"strings"
	"testing"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
)

func ptr(s string) *string { return &s }

// U1: customer check. A valid input passes. Each bad value gives one field
// error for the field.
func TestU1_CustomerCheck(t *testing.T) {
	valid := domain.NewCustomerInput{Name: "Ada Lovelace", Email: "ada@example.com", Phone: ptr("+44 20 7946 0000")}
	if errs := valid.Validate(); len(errs) != 0 {
		t.Fatalf("a valid input has errors: %v", errs)
	}
	if errs := (domain.NewCustomerInput{Name: "A", Email: "a@b"}).Validate(); len(errs) != 0 {
		t.Fatalf("an address with no dot in the domain is valid: %v", errs)
	}

	long := func(n int) string { return strings.Repeat("a", n) }
	cases := []struct {
		name  string
		input domain.NewCustomerInput
		field string
		code  string
	}{
		{"name of 201 characters", domain.NewCustomerInput{Name: long(201), Email: "a@b.example"}, "/name", domain.CodeTooLong},
		{"name with spaces only", domain.NewCustomerInput{Name: "   ", Email: "a@b.example"}, "/name", domain.CodeRequired},
		{"name with NUL", domain.NewCustomerInput{Name: "A\x00B", Email: "a@b.example"}, "/name", domain.CodeInvalidValue},
		{"email with a display name", domain.NewCustomerInput{Name: "A", Email: `"A" <a@b.example>`}, "/email", domain.CodeInvalidValue},
		{"email with a display name, plain form", domain.NewCustomerInput{Name: "A", Email: "A <a@b.example>"}, "/email", domain.CodeInvalidValue},
		{"email with spaces around", domain.NewCustomerInput{Name: "A", Email: " a@b.example "}, "/email", domain.CodeInvalidValue},
		{"email with no domain", domain.NewCustomerInput{Name: "A", Email: "a"}, "/email", domain.CodeInvalidValue},
		{"empty email", domain.NewCustomerInput{Name: "A", Email: ""}, "/email", domain.CodeRequired},
		{"email of 255 characters", domain.NewCustomerInput{Name: "A", Email: long(243) + "@example.com"}, "/email", domain.CodeTooLong},
		{"phone of 33 characters", domain.NewCustomerInput{Name: "A", Email: "a@b.example", Phone: ptr(long(33))}, "/phone", domain.CodeTooLong},
		{"empty phone", domain.NewCustomerInput{Name: "A", Email: "a@b.example", Phone: ptr("")}, "/phone", domain.CodeRequired},
	}
	for _, tc := range cases {
		errs := tc.input.Validate()
		if len(errs) != 1 || errs[0].Field != tc.field || errs[0].Code != tc.code {
			t.Errorf("%s: errors = %v, want one %s %s", tc.name, errs, tc.field, tc.code)
		}
	}

	// The limits are inclusive.
	edge := domain.NewCustomerInput{Name: long(200), Email: long(242) + "@example.com", Phone: ptr(long(32))}
	if len(edge.Email) != 254 {
		t.Fatalf("the test email has %d characters", len(edge.Email))
	}
	if errs := edge.Validate(); len(errs) != 0 {
		t.Fatalf("the limits are inclusive: %v", errs)
	}

	// All bad fields give one error each.
	if errs := (domain.NewCustomerInput{Name: "", Email: "x", Phone: ptr("")}).Validate(); len(errs) != 3 {
		t.Fatalf("errors = %v, want 3", errs)
	}
}

func TestUpdateCheckAndEmpty(t *testing.T) {
	if !(domain.UpdateCustomerInput{}).Empty() {
		t.Fatal("an update with no field is empty")
	}
	if (domain.UpdateCustomerInput{Phone: ptr("1")}).Empty() {
		t.Fatal("an update with a field is not empty")
	}
	errs := domain.UpdateCustomerInput{Name: ptr(""), Email: ptr("bad")}.Validate()
	if len(errs) != 2 {
		t.Fatalf("errors = %v, want 2", errs)
	}
	if errs := (domain.UpdateCustomerInput{Phone: ptr("123")}).Validate(); len(errs) != 0 {
		t.Fatalf("errors = %v", errs)
	}
}

// U2: the changed fields of an update.
func TestU2_ChangedFields(t *testing.T) {
	current := domain.Customer{ID: "x", Name: "Ada", Email: "ada@example.com", Phone: ptr("1")}
	cases := []struct {
		name  string
		input domain.UpdateCustomerInput
		want  []string
	}{
		{"same values", domain.UpdateCustomerInput{Name: ptr("Ada"), Email: ptr("ada@example.com"), Phone: ptr("1")}, nil},
		{"new email in other case only", domain.UpdateCustomerInput{Email: ptr("Ada@Example.com")}, []string{domain.FieldEmail}},
		{"new phone", domain.UpdateCustomerInput{Phone: ptr("2")}, []string{domain.FieldPhone}},
		{"all fields, in the order of the contract", domain.UpdateCustomerInput{Phone: ptr("2"), Email: ptr("b@example.com"), Name: ptr("B")},
			[]string{domain.FieldName, domain.FieldEmail, domain.FieldPhone}},
		{"field not set", domain.UpdateCustomerInput{}, nil},
	}
	for _, tc := range cases {
		got := domain.ChangedFields(current, tc.input)
		if strings.Join(got, ",") != strings.Join(tc.want, ",") {
			t.Errorf("%s: changed = %v, want %v", tc.name, got, tc.want)
		}
	}
	// A customer with no phone gets a phone.
	noPhone := domain.Customer{Name: "Ada", Email: "ada@example.com"}
	if got := domain.ChangedFields(noPhone, domain.UpdateCustomerInput{Phone: ptr("1")}); len(got) != 1 || got[0] != domain.FieldPhone {
		t.Fatalf("changed = %v", got)
	}
}

func TestApply(t *testing.T) {
	current := domain.Customer{Name: "Ada", Email: "ada@example.com"}
	got := current.Apply(domain.UpdateCustomerInput{Phone: ptr("5")})
	if got.Phone == nil || *got.Phone != "5" || got.Name != "Ada" || current.Phone != nil {
		t.Fatalf("apply = %+v, current = %+v", got, current)
	}
}

func TestEmailKeyAndLookup(t *testing.T) {
	if domain.EmailKey("Ada@Example.COM") != "ada@example.com" {
		t.Fatal("the key is the email in lower case")
	}
	for email, want := range map[string]bool{
		"a@b.example": true, "no address at all": true, "": false, strings.Repeat("a", 255): false, "a\x00b": false,
	} {
		if got := domain.ValidLookupEmail(email); got != want {
			t.Errorf("ValidLookupEmail(%q) = %v, want %v", email, got, want)
		}
	}
}
