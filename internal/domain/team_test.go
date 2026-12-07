package domain_test

import (
	"strings"
	"testing"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
)

func fieldCodes(errs []domain.FieldError) []string {
	out := make([]string, 0, len(errs))
	for _, e := range errs {
		out = append(out, e.Field+":"+e.Code)
	}
	return out
}

// U3: the name of a team has 1 to 100 characters after the trim.
func TestU3_TeamInputValidate(t *testing.T) {
	for name, tc := range map[string]struct {
		in   domain.TeamInput
		want []string
	}{
		"1 character":      {domain.TeamInput{Name: "a"}, nil},
		"100 characters":   {domain.TeamInput{Name: strings.Repeat("a", 100)}, nil},
		"empty":            {domain.TeamInput{Name: ""}, []string{"/name:required"}},
		"101 characters":   {domain.TeamInput{Name: strings.Repeat("a", 101)}, []string{"/name:too_long"}},
		"spaces only":      {domain.TeamInput{Name: "   "}, []string{"/name:required"}},
		"100 and spaces":   {domain.TeamInput{Name: "  " + strings.Repeat("a", 100) + " "}, nil},
		"control":          {domain.TeamInput{Name: "a\x00b"}, []string{"/name:invalid_value"}},
		"empty descr":      {domain.TeamInput{Name: "a", Description: ptr("")}, []string{"/description:required"}},
		"501 descr":        {domain.TeamInput{Name: "a", Description: ptr(strings.Repeat("d", 501))}, []string{"/description:too_long"}},
		"500 descr":        {domain.TeamInput{Name: "a", Description: ptr(strings.Repeat("d", 500))}, nil},
		"line break descr": {domain.TeamInput{Name: "a", Description: ptr("a\nb")}, nil},
	} {
		got := fieldCodes(tc.in.Validate())
		if strings.Join(got, ",") != strings.Join(tc.want, ",") {
			t.Errorf("%s: errors = %v, want %v", name, got, tc.want)
		}
	}
}

// U4: me and a UUID pass. Another text fails.
func TestU4_AssignmentInputValidate(t *testing.T) {
	uuid := "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f"
	for name, tc := range map[string]struct {
		in   domain.AssignmentInput
		want []string
	}{
		"me":         {domain.AssignmentInput{AssigneeID: "me"}, nil},
		"uuid":       {domain.AssignmentInput{AssigneeID: uuid, TeamID: uuid}, nil},
		"empty":      {domain.AssignmentInput{}, nil},
		"bob":        {domain.AssignmentInput{AssigneeID: "bob"}, []string{"/assigneeId:invalid_value"}},
		"upper uuid": {domain.AssignmentInput{AssigneeID: strings.ToUpper(uuid)}, []string{"/assigneeId:invalid_value"}},
		"bad team":   {domain.AssignmentInput{TeamID: "me"}, []string{"/teamId:invalid_value"}},
	} {
		got := fieldCodes(tc.in.Validate())
		if strings.Join(got, ",") != strings.Join(tc.want, ",") {
			t.Errorf("%s: errors = %v, want %v", name, got, tc.want)
		}
	}
}

// U17: an update with no field is empty. The description has 1 to 500 characters.
func TestU17_TeamUpdateInputValidate(t *testing.T) {
	if !(domain.TeamUpdateInput{}).Empty() {
		t.Fatal("{} is not empty")
	}
	if (domain.TeamUpdateInput{Name: ptr("a")}).Empty() {
		t.Fatal("a name is empty")
	}
	for name, tc := range map[string]struct {
		in   domain.TeamUpdateInput
		want []string
	}{
		"description 0":   {domain.TeamUpdateInput{Description: ptr("")}, []string{"/description:required"}},
		"description 1":   {domain.TeamUpdateInput{Description: ptr("d")}, nil},
		"description 500": {domain.TeamUpdateInput{Description: ptr(strings.Repeat("d", 500))}, nil},
		"description 501": {domain.TeamUpdateInput{Description: ptr(strings.Repeat("d", 501))}, []string{"/description:too_long"}},
		"empty name":      {domain.TeamUpdateInput{Name: ptr(" ")}, []string{"/name:required"}},
	} {
		got := fieldCodes(tc.in.Validate())
		if strings.Join(got, ",") != strings.Join(tc.want, ",") {
			t.Errorf("%s: errors = %v, want %v", name, got, tc.want)
		}
	}
	team := domain.Team{ID: "x", Name: "Billing", Description: ptr("d")}
	if got := team.ChangedFields(domain.TeamUpdateInput{Name: ptr(" Billing "), Description: ptr("d")}); len(got) != 0 {
		t.Errorf("same values: changed = %v", got)
	}
	if got := team.ChangedFields(domain.TeamUpdateInput{Name: ptr("billing"), Description: ptr("e")}); strings.Join(got, ",") != "name,description" {
		t.Errorf("changed = %v", got)
	}
}

// U18: user and agent are valid. Another type is not.
func TestU18_TeamPrincipalTypeValid(t *testing.T) {
	for typ, want := range map[domain.TeamPrincipalType]bool{"user": true, "agent": true, "workflow": false, "": false, "User": false} {
		if typ.Valid() != want {
			t.Errorf("%q: valid = %v, want %v", typ, typ.Valid(), want)
		}
	}
}

// U5: the data of the event helpdesk.ticket.assigned agrees with the registered
// schema, with all fields and with no assignee.
func TestU5_TicketAssignedData(t *testing.T) {
	schema := dataSchema(t, domain.EventTicketAssigned)
	for name, data := range map[string]domain.TicketAssignedData{
		"all fields": {
			TicketID: customerID, Number: 7, TeamID: customerID, AssigneeID: customerID, AssigneeType: domain.PrincipalAgent,
			PreviousTeamID: customerID, PreviousAssigneeID: customerID,
		},
		"cleared":   {TicketID: customerID, Number: 7, PreviousTeamID: customerID, PreviousAssigneeID: customerID},
		"team only": {TicketID: customerID, Number: 7, TeamID: customerID},
	} {
		if err := schema.Validate(instance(t, data)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
