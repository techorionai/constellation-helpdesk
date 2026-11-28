package commands_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/techorionai/constellation-platform-go/audit"
	"github.com/techorionai/constellation-platform-go/auth"
	platformmock "github.com/techorionai/constellation-platform-go/resources/test/mock"

	"github.com/techorionai/constellation-helpdesk/internal/app/commands"
)

// U7: the audit entry of a request of an agent for a user. The actor is the
// user. The act is the agent and the acttype is agent. The entry of a refused
// request has the same actor.
func TestU7_AuditActorWithAct(t *testing.T) {
	inserter := &platformmock.AuditInserter{}
	w, err := audit.New(inserter, audit.Config{App: "helpdesk", ClientID: "helpdesk"})
	if err != nil {
		t.Fatal(err)
	}
	p := auth.Principal{
		ID: "user-7", Type: auth.PrincipalUser, Act: &auth.Actor{ID: "agent-9", Type: auth.PrincipalAgent},
	}
	ctx := auth.ContextWithPrincipal(context.Background(), p)
	if err := w.Write(ctx, audit.Entry{
		Action: commands.ActionCustomerCreate, Result: audit.Success,
		Target: &audit.Target{Type: commands.TargetCustomer, ID: customerID}, Summary: "Customer created",
	}); err != nil {
		t.Fatal(err)
	}
	rows := inserter.Rows()
	if len(rows) != 1 {
		t.Fatalf("rows = %d", len(rows))
	}
	var ce map[string]any
	if err := json.Unmarshal(rows[0].Payload, &ce); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"actor": "user-7", "actortype": "user", "act": "agent-9", "acttype": "agent", "source": "/helpdesk"}
	for k, v := range want {
		if ce[k] != v {
			t.Errorf("%s = %v, want %s", k, ce[k], v)
		}
	}
}
