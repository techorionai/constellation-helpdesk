package domain

import (
	"strings"
	"time"
	"unicode/utf8"
)

// Limits of a team. They are the limits of the contract.
const (
	MaxTeamNameLength        = 100
	MaxTeamDescriptionLength = 500
	// MaxTeamMembers is the largest number of members of a team.
	MaxTeamMembers = 200
)

// Names of the fields of a team. They are the values of changedFields in the
// details of the audit entry of a team update.
const (
	FieldTeamName        = "name"
	FieldTeamDescription = "description"
)

// TeamPrincipalType is the type of the principal of a team member. A principal
// has the same type in all teams.
type TeamPrincipalType string

// The types of a team member. The service writes these values only.
const (
	PrincipalUser  TeamPrincipalType = "user"
	PrincipalAgent TeamPrincipalType = "agent"
)

// Valid tells whether t is a type that the service accepts for a new member. The
// service reads a stored value with no check.
func (t TeamPrincipalType) Valid() bool {
	return t == PrincipalUser || t == PrincipalAgent
}

// Team is a team of the helpdesk.
type Team struct {
	ID   string
	Name string
	// Description is nil when the team has no description.
	Description *string
	// MemberCount is the number of members of the team.
	MemberCount int
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// TeamMember is a member of a team.
type TeamMember struct {
	TeamID        string
	PrincipalID   string
	PrincipalType TeamPrincipalType
	AddedAt       time.Time
}

// TeamInput is the input to create a team.
type TeamInput struct {
	Name        string
	Description *string
}

// Validate checks the input of a create. The name has 1 to 100 characters after
// the trim. It returns one error for each incorrect field.
func (in TeamInput) Validate() []FieldError {
	errs := checkTeamName("/name", in.Name)
	if in.Description != nil {
		errs = append(errs, checkTeamDescription("/description", *in.Description)...)
	}
	return errs
}

// TeamUpdateInput is the input to change a team. A nil field does not change.
// The client cannot clear the description.
type TeamUpdateInput struct {
	Name        *string
	Description *string
}

// Empty tells whether the input has no field.
func (u TeamUpdateInput) Empty() bool { return u.Name == nil && u.Description == nil }

// Validate checks the fields of an update that are set.
func (u TeamUpdateInput) Validate() []FieldError {
	var errs []FieldError
	if u.Name != nil {
		errs = append(errs, checkTeamName("/name", *u.Name)...)
	}
	if u.Description != nil {
		errs = append(errs, checkTeamDescription("/description", *u.Description)...)
	}
	return errs
}

// ChangedFields compares a team with an update. The name compare uses the name
// after the trim. It returns the names of the changed fields in the order name,
// description.
func (t Team) ChangedFields(u TeamUpdateInput) []string {
	var out []string
	if u.Name != nil && strings.TrimSpace(*u.Name) != t.Name {
		out = append(out, FieldTeamName)
	}
	if u.Description != nil && (t.Description == nil || *u.Description != *t.Description) {
		out = append(out, FieldTeamDescription)
	}
	return out
}

// Apply returns the team with the fields of the update and the new time.
func (t Team) Apply(u TeamUpdateInput, now time.Time) Team {
	if u.Name != nil {
		t.Name = strings.TrimSpace(*u.Name)
	}
	if u.Description != nil {
		d := *u.Description
		t.Description = &d
	}
	t.UpdatedAt = now
	return t
}

func checkTeamName(ptr, v string) []FieldError {
	trimmed := strings.TrimSpace(v)
	if trimmed == "" {
		return []FieldError{{Field: ptr, Code: CodeRequired, Message: "The name must have at least one character that is not a space."}}
	}
	if utf8.RuneCountInString(trimmed) > MaxTeamNameLength {
		return []FieldError{{Field: ptr, Code: CodeTooLong, Message: "The name has a maximum of 100 characters."}}
	}
	if !safeText(trimmed) {
		return []FieldError{{Field: ptr, Code: CodeInvalidValue, Message: "The name must be valid text with no control characters."}}
	}
	return nil
}

func checkTeamDescription(ptr, v string) []FieldError {
	if v == "" {
		return []FieldError{{Field: ptr, Code: CodeRequired, Message: "The description must have at least one character."}}
	}
	if utf8.RuneCountInString(v) > MaxTeamDescriptionLength {
		return []FieldError{{Field: ptr, Code: CodeTooLong, Message: "The description has a maximum of 500 characters."}}
	}
	if !safeMultilineText(v) {
		return []FieldError{{Field: ptr, Code: CodeInvalidValue, Message: "The description must be valid text with no control characters except line breaks and tabs."}}
	}
	return nil
}

// Assignment is the team and the assignee of a ticket. A ticket has no
// assignment when this value is nil.
type Assignment struct {
	// TeamID is empty when the ticket has no team.
	TeamID string
	// AssigneeID and AssigneeType are empty when the ticket has no assignee. They
	// are always both set or both empty.
	AssigneeID   string
	AssigneeType TeamPrincipalType
	// AssignedAt is the time when the team or the assignee changed last.
	AssignedAt time.Time
}

// Empty tells whether the assignment has no team and no assignee.
func (a Assignment) Empty() bool { return a.TeamID == "" && a.AssigneeID == "" }

// AssignmentInput is the input of the operation Tickets_assign. The input
// replaces the full assignment. An empty field clears the value.
type AssignmentInput struct {
	// TeamID is a UUID in lower case text form, or empty.
	TeamID string
	// AssigneeID is a UUID in lower case text form, the text "me", or empty.
	AssigneeID string
}

// AssigneeMe is the value of AssigneeID for the principal of the token.
const AssigneeMe = "me"

// Validate checks the input. It returns one error for each incorrect field.
func (in AssignmentInput) Validate() []FieldError {
	var errs []FieldError
	if in.TeamID != "" && !IsUUID(in.TeamID) {
		errs = append(errs, FieldError{Field: "/teamId", Code: CodeInvalidValue, Message: "The teamId must be a UUID."})
	}
	if in.AssigneeID != "" && in.AssigneeID != AssigneeMe && !IsUUID(in.AssigneeID) {
		errs = append(errs, FieldError{Field: "/assigneeId", Code: CodeInvalidValue, Message: "The assigneeId must be a UUID or me."})
	}
	return errs
}

// IsUUID tells whether s is a UUID in lower case text form.
func IsUUID(s string) bool {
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
