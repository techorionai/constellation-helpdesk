package postgres

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/techorionai/constellation-helpdesk/internal/ports/teams"
)

// U6: a violation of the unique index teams_name_lower_key gives ErrNameTaken. A
// violation of the foreign key tickets_assignee_team_id_fkey gives the error that
// AssignTicket maps to 422 team_unknown. A violation of another constraint is
// neither.
func TestU6_ErrorMapping(t *testing.T) {
	if !nameTaken(&pgconn.PgError{Code: "23505", ConstraintName: "teams_name_lower_key"}) {
		t.Error("23505 on teams_name_lower_key is not a taken name")
	}
	if nameTaken(&pgconn.PgError{Code: "23505", ConstraintName: "customers_email_lower_key"}) ||
		nameTaken(&pgconn.PgError{Code: "23503", ConstraintName: "teams_name_lower_key"}) || nameTaken(errors.New("x")) {
		t.Error("another violation is a taken name")
	}
	if !teamUnknown(&pgconn.PgError{Code: "23503", ConstraintName: "tickets_assignee_team_id_fkey"}) {
		t.Error("23503 on tickets_assignee_team_id_fkey is not an unknown team")
	}
	if teamUnknown(&pgconn.PgError{Code: "23503", ConstraintName: "tickets_customer_id_fkey"}) ||
		teamUnknown(&pgconn.PgError{Code: "23505", ConstraintName: "tickets_assignee_team_id_fkey"}) {
		t.Error("another violation is an unknown team")
	}
	// An unavailable store gives the port error.
	if err := wrapTeam("op", &pgconn.PgError{Code: "08006"}); !errors.Is(err, teams.ErrUnavailable) {
		t.Errorf("08006: %v", err)
	}
	if err := wrapTeam("op", &pgconn.PgError{Code: "23505"}); errors.Is(err, teams.ErrUnavailable) || err == nil {
		t.Errorf("23505: %v", err)
	}
}
