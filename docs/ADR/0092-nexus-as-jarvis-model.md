# ADR-0092: NEXUS is the model JARVIS talks to, through AURA

Status: accepted (owner, 2026-12-09: "Nexus menjadi modelnya yang menjawab pertanyaan dari Jarvis, menggunakan otaknya sendiri, tapi jika
dia tidak paham, dia belajar dulu dari Qwen"; path chosen: JARVIS → AURA → NEXUS; the teacher may see private data because it is local)

## Context
On server 4 JARVIS called the local Qwen directly and NEXUS's "brain" was that same Qwen: NEXUS answered nothing with a model of its own
and its Teacher Gate (learning from a bigger model) had nothing to learn from. The owner's rule is that NEXUS answers with its own model
(NEXUS-1, trained from scratch on this server) and learns from Qwen when it does not understand.

## Decision
- AURA's model gateway (ADR-0083) gets an internal upstream `nexus` (http://nexus-otak:8090/v1, aura-net only, NEXUS's own service token
  from AURA's vault `connector.nexus_otak`). JARVIS's providers route through it like any other: JARVIS → AURA → NEXUS.
- `X-Caller` (which part of JARVIS asks) is forwarded to NEXUS only, never to an outside provider: it decides which of NEXUS-1's skills
  may answer.
- NEXUS answers a call with NEXUS-1 only when that skill passed its exam and NEXUS is sure; otherwise the call goes to the teacher (Qwen),
  streamed through unchanged, and the teacher's decision is kept as a lesson. Every answer names who gave it (X-Nexus-Keputusan).
- Plain http is allowed for this upstream only because the host is private (config.PrivateHTTP); outside providers stay https.

## Consequences
JARVIS's calls are recorded by AURA as provider `nexus`. Until NEXUS-1 passes an exam, every answer still comes from the teacher, through
NEXUS: two internal hops (milliseconds). NEXUS-1's skills, exams and lessons live in the NEXUS repository (otak/).
