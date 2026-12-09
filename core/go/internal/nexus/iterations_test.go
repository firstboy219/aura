package nexus

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"aura.local/core/internal/budget"
	"aura.local/core/internal/gateway"
	"aura.local/core/internal/task"
)

// ADR-0090: max_iterations bounds NEXUS calls as it bounds the gateway's own (eval E17 called the model past max_iterations 1).
func TestNexusPathEnforcesMaxIterations(t *testing.T) {
	r := newRig(t, nil)
	ctx := context.Background()
	tk := &task.Task{Objective: "x", Budget: task.Budget{MaxCostUSD: 1, MaxIterations: 1, MaxWallSeconds: 60}, ConfigHash: "h"}
	if err := r.st.Write(ctx, func(tx *sql.Tx) error { return task.Insert(ctx, tx, tk) }); err != nil {
		t.Fatal(err)
	}
	call := func() (*gateway.Result, error) {
		return r.svc.Router.Complete(ctx, gateway.Budget{TaskID: tk.ID, TaskLimitUSD: 1, MaxCalls: 1}, gateway.Request{Tier: "standard", Purpose: "plan",
			DataClass: "private", Messages: []gateway.Message{{Role: "user", Content: "hi"}}}, r.legacyFn)
	}
	if res, err := call(); err != nil || res.Content != "from nexus" {
		t.Fatalf("first call within the budget: %v %+v", err, res)
	}
	if _, err := call(); !errors.Is(err, budget.ErrIterations) {
		t.Fatalf("second call must be refused with ErrIterations, got %v", err)
	}
}
