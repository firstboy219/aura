package engine

import (
	"context"
	"database/sql"
	"testing"

	"aura.local/core/internal/ids"
)

// ADR-0090: time spent in finished waits (an event, a subagent, the owner's answer) does not count against max_wall_seconds.
func TestWaitedMsExcludesFinishedWaitsOnly(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	ctx := context.Background()
	tk := h.submit("Write reports/x.md saying hi.", nil)
	now := ids.NowMs()
	exec := func(q string, args ...any) {
		if err := h.st.Write(ctx, func(tx *sql.Tx) error { _, err := tx.ExecContext(ctx, q, args...); return err }); err != nil {
			t.Fatal(err)
		}
	}
	exec("insert into task_waits(id, task_id, kind, key, created_at, satisfied_at) values(?,?,?,?,?,?)", ids.New(), tk.ID, "event", "a", now-900_000, now-300_000)                                   // 10 min
	exec("insert into task_waits(id, task_id, kind, key, created_at) values(?,?,?,?,?)", ids.New(), tk.ID, "event", "b", now-60_000)                                                                 // still open
	exec("insert into task_inputs(id, task_id, question, answer, status, created_at, answered_at) values(?,?,?,?,?,?,?)", ids.New(), tk.ID, "which page?", "x", "answered", now-200_000, now-80_000) // 2 min
	if got := h.eng.waitedMs(ctx, tk.ID); got != 600_000+120_000 {
		t.Fatalf("waitedMs = %d, want %d", got, 720_000)
	}
	s := &session{t: tk, waitedMs: 720_000}
	start := now
	tk.StartedAt = &start
	if dl, _ := deadlineOf(s); dl != now+720_000+int64(tk.Budget.MaxWallSeconds)*1000 {
		t.Fatalf("deadline does not add the waited time: %d", dl-now)
	}
}
