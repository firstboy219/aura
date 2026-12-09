# ADR-0090: Budgets measure work; criteria must be provable

Status: accepted (owner, 2026-12-09: "silahkan dilanjutkan terutama enhance aura")

## Context
Eval suite v1 on the local model scored 12/17 after ADR-0087..0089. The five failures were traced to the runtime, not the model:
- E10: the task finished its work, but 14 minutes of waiting for the owner's event counted against max_wall_seconds (900 s).
- E11: the parent waited for its two subagents (queued behind other tasks) and ran out of wall time the same way.
- E17: with max_iterations 1 the task called the model again: NEXUS calls cost nothing, never reserve, and so were never counted
  against max_iterations. A budget the owner sets must bind whichever route serves the call.
- E07/E08: the planner wrote criteria nothing can prove ("The plan consists of sequential steps using only allowed tools",
  "No other content is included in the file"); correct work failed verification and was replanned until the task failed. In E08
  the replanner, not told which URL had failed, fetched the known 404 again.

## Decision
- Wall budget = work time. Time in finished waits (task_waits: event, time, subagent tasks; answered task_inputs) is added to the
  start of the wall clock, in the driver's deadline and in the worker's deadline alike. An open wait is not counted (the task is
  not driven then). Queue time was already excluded (started_at).
- The NEXUS route checks max_iterations before each call with the same rule as the budget governor (logical calls; rejected and
  empty outputs excluded) and returns budget.ErrIterations, which ends the task as BUDGET_EXCEEDED.
- Criteria: the planner is told that criteria must be provable from files written or pages read, never about the plan, steps or
  tools, never absolute negatives; the worker drops such criteria deterministically (checkable_criteria) on plan, replan and
  workflow plans. A reference to something never named ("the page I mean") is ambiguous even when one domain is allowed.
- The replanner receives each step's URL, and a new plan that fetches a URL that already failed in the task is sent back for
  repair ("work with what is available, state it as unavailable").

## Consequences
A long wait no longer kills a task that is doing its job; owner limits on calls hold on every route. Criteria about process are no
longer checked by the verifier at all, which is correct: tool use and order are enforced by policy before any step runs.
Tests: TestWaitedMsExcludesFinishedWaitsOnly, TestNexusPathEnforcesMaxIterations, test_checkable_criteria.py.
