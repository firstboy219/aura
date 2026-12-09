# ADR-0089: The Core decides file criteria it already knows

Status: accepted (owner, 2026-12-09)

## Context
The first eval run on the local model (Qwen3.6-35B-A3B through NEXUS, 2026-12-09) failed most tasks whose work was correct. The traces
show two causes, both in the Core's evidence check, not in the work:
- For "reports/x.md exists in the workspace" the model quoted the evidence label `source="file:reports/x.md"`. The label is written by
  the Core, but quoteFound compares quotes with evidence *content*, so the criterion failed. The existence pattern (ADR-0016 path)
  did not match the phrase "… exists in the workspace".
- "No other files are written/modified" was answered "not met" without evidence; the model cannot see the absence of writes.
Each failure triggered replans that rewrote the same file, then a failed task.

## Decision
- The existence pattern also accepts "is written/saved/present", "was created/written/saved" and a trailing "in the workspace".
- "No other files (are|were) written/created/modified…" is decided by the Core: met when every file the task wrote is named in the
  objective or the criteria.
- A quote that is only a source label (`source="file:P"` / `source="observation:U"`) counts as evidence when an evidence item with that
  kind and source exists AND the criterion names that same source. It proves a file was written or a page was read, never what is in
  it: content claims still need a content quote.

## Consequences
Fewer model calls and replans on simple tasks; no criterion becomes easier to pass by assertion, since every new rule is checked
against what the Core recorded. Tests: TestExistenceCriterion, TestNoOtherFilesCriterion, TestSourceLabelFound.

## Addendum (2026-12-09, third eval run)
- A source label may carry its own attributes (`source="file:P" trust="untrusted"`); any other text after it is not a label.
- Existence phrasing also covers "is/was/has been successfully written … to/into the workspace".
- A one-word quote also counts when it is a whole line of an evidence item (lists with one item per line, e.g. RFC 2606 names);
  a word that is not a whole line still never matches on its own.
- A source label also proves a criterion about the file's name ("named example.md") or folder ("saved in the published
  directory"); "is located/stored in the workspace (root)" is an existence criterion. Criteria about asking the owner are process
  criteria and are dropped by the worker (ADR-0090).
