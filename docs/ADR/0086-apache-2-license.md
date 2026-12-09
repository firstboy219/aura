# ADR-0086: AURA is open source under Apache-2.0

Status: accepted (owner, 2026-12-09)

## Context
Blueprint v1.3 chose a proprietary, closed-source commercial model. The repository has since been made public, and the owner
positions AURA as an open alternative to Hermes Agent (MIT) and OpenClaw. A public repository without a license is not open source:
nobody may legally use, modify or redistribute it.

## Decision
AURA is licensed under the **Apache License 2.0** (LICENSE, NOTICE at the repository root). Apache-2.0 over MIT: it is equally
permissive for users and businesses, and adds an explicit patent grant and patent-retaliation clause, which matters for an agent
runtime that companies embed.

## Consequences
- Supersedes the closed-source statements of Blueprint v1.3 (§1, §3.3) and AGENTS.md rule 14. The commercial model moves to
  services around the open runtime (hosted/managed workspaces, enterprise support); the Commercial Control Plane (§5.2) may stay
  a separate, non-public product.
- Security still never relies on secrecy (Blueprint §3.3) — now also a practical necessity.
- Secrets, credentials, owner data and deployment-specific configuration must never be committed (unchanged).
- The dependency license policy (Blueprint §16.11) is unchanged and is compatible: all current dependencies are permissive.
- Contributions are accepted under Apache-2.0 (inbound = outbound, §5 of the license); no CLA.
