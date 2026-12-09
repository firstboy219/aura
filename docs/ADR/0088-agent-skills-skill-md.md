# ADR-0088: SKILL.md (Agent Skills) import and export, governed

Status: accepted (owner, 2026-12-09)

## Context
Hermes Agent, Claude and a growing number of agents share skills in the open Agent Skills format (agentskills.io): a `SKILL.md`
with a YAML front matter (`name`, `description`, optional `license`, `allowed-tools`, `metadata`) and Markdown instructions,
sometimes with bundled scripts. AURA's guidance-skill import (ADR-0059) took a 2000-character note with a home-made front matter.
Without the common format AURA cannot use that ecosystem, and its own learned skills cannot leave it.

## Decision
- `POST /api/v1/skills/import-skill-md` (owner) and `aura skill import --stdin` parse a SKILL.md in the Core: name in the Agent Skills
  form (lowercase, hyphens, ≤ 64), description ≤ 1024, instructions ≤ 16 000 characters, the whole file ≤ 64 KiB.
- Governance, which a plain skill loader lacks:
  - `allowed-tools` is recorded as a request and reported back; it is never a grant. Policy, capability tokens and approvals decide.
  - Bundled scripts are never executed; only the SKILL.md text is accepted. Code enters AURA only as an L2 tool through the sandbox.
  - The protected-topic screen applies; each import is a new, reversible skill version (disable / rollback as before).
- Progressive disclosure: planning still receives at most three matching skills, but a long one contributes only its description
  and the Markdown sections that share words with the task (`skillExcerpt`, 2 500 characters, a note says what was left out).
  This keeps AURA's small prompts on local models.
- `GET /api/v1/skills/{id}/skill-md` and `aura skill export <id>` write any skill — learned or imported — as a valid SKILL.md
  (round-trip tested), with `metadata.source: aura`, so AURA's learned skills can be shared.

## Consequences
- Skills that mention words of the protected-topic screen (e.g. "API key", "permission", "secret") are refused, as every learned
  skill is; such a skill must be reworded by the owner. This is deliberate and is the main practical limit of the import.
- The old JSON endpoint `POST /api/v1/skills/import` stays for existing callers.
