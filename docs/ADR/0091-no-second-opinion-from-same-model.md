# ADR-0091: No "second opinion" from the same model

Status: accepted (owner, 2026-12-09)

## Context
The worker's cascade asks the fast tier first and escalates to standard when the answer is not usable (ADR-0016); the verifier
escalates on every unmet verdict. On a deployment where one local model serves every tier (server 4: Qwen3.6-35B-A3B for fast,
standard and deep), the escalation asks the same model the same question: in the third eval run a subagent spent 4 of its 10
allowed calls (and about 36 s of GPU) on such repeats and ended BUDGET_EXCEEDED.

## Decision
- The Core adds `next_tier_same` to every llm.complete result: true when the next tier up is configured with exactly the same
  routes (provider and route id, in order).
- The cascade keeps a valid answer when `next_tier_same` is true instead of escalating. An invalid answer (schema failure, no route)
  still escalates: a new sample can fix a malformed answer, while a well-formed verdict repeated adds nothing.
- Deployments with different models per tier behave exactly as before.

## Consequences
Fewer calls and less GPU time per task on single-model deployments; iteration budgets are spent on work. The verifier loses a
resampled opinion on the same model, which the eval showed changed nothing material.
