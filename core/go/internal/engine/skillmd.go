package engine

// SKILL.md interoperability (ADR-0088): AURA reads and writes the open Agent Skills format (agentskills.io) used by Hermes Agent,
// Claude and other agents, so a skill written for them works here, and a skill AURA learned can be shared back.
//
// What AURA does differently from a plain skill loader, by design:
//   - allowed-tools in the front matter is recorded as a REQUEST, never granted: permissions stay with AURA's policy and approvals.
//   - bundled scripts are never executed on import (only the SKILL.md text is accepted); code enters AURA only as an L2 tool through
//     the sandbox and its approval (Blueprint §8A.1).
//   - the text passes the same protected-topic screen as every learned skill, and every import is a new, reversible version.
//   - a long skill does not flood the prompt: planning receives its description plus the sections most relevant to the task
//     (progressive disclosure, skillExcerpt), keeping AURA's small-prompt property on local models.

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	skillMDMaxBytes   = 64 << 10 // a whole SKILL.md
	skillMDMaxBody    = 16000    // characters of guidance kept
	skillExcerptChars = 2500     // what one long skill may add to a planning prompt
)

var reAgentSkillName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// SkillMD is a parsed SKILL.md.
type SkillMD struct {
	Name          string         `json:"name"`
	Description   string         `json:"description"`
	License       string         `json:"license,omitempty"`
	AllowedTools  []string       `json:"allowed_tools,omitempty"`
	Metadata      map[string]any `json:"metadata,omitempty"`
	Body          string         `json:"body"`
	IgnoredFields []string       `json:"ignored_fields,omitempty"`
}

// ParseSkillMD reads the Agent Skills format: YAML front matter between "---" lines (name and description required), then Markdown.
func ParseSkillMD(doc string) (*SkillMD, error) {
	if len(doc) > skillMDMaxBytes {
		return nil, fmt.Errorf("%w: SKILL.md is larger than %d KiB", ErrInvalid, skillMDMaxBytes>>10)
	}
	doc = strings.TrimPrefix(strings.ReplaceAll(doc, "\r\n", "\n"), "\ufeff")
	if !strings.HasPrefix(doc, "---\n") {
		return nil, fmt.Errorf("%w: SKILL.md must start with a --- front matter", ErrInvalid)
	}
	end := strings.Index(doc[4:], "\n---")
	if end < 0 {
		return nil, fmt.Errorf("%w: SKILL.md front matter is not closed with ---", ErrInvalid)
	}
	front, body := doc[4:4+end], doc[4+end+4:]
	body = strings.TrimSpace(strings.TrimPrefix(body, "-"))
	var raw map[string]any
	if err := yaml.Unmarshal([]byte(front), &raw); err != nil {
		return nil, fmt.Errorf("%w: SKILL.md front matter: %v", ErrInvalid, err)
	}
	s := &SkillMD{Body: body}
	s.Name, _ = raw["name"].(string)
	s.Description, _ = raw["description"].(string)
	s.License, _ = raw["license"].(string)
	switch v := raw["allowed-tools"].(type) {
	case string:
		s.AllowedTools = strings.Fields(strings.ReplaceAll(v, ",", " "))
	case []any:
		for _, t := range v {
			if ts, ok := t.(string); ok {
				s.AllowedTools = append(s.AllowedTools, ts)
			}
		}
	}
	if m, ok := raw["metadata"].(map[string]any); ok {
		s.Metadata = m
	}
	for k := range raw {
		switch k {
		case "name", "description", "license", "allowed-tools", "metadata", "compatibility", "version":
		default:
			s.IgnoredFields = append(s.IgnoredFields, k)
		}
	}
	sort.Strings(s.IgnoredFields)
	s.Name = strings.TrimSpace(s.Name)
	s.Description = strings.TrimSpace(s.Description)
	if !reAgentSkillName.MatchString(s.Name) || len(s.Name) > 64 {
		return nil, fmt.Errorf("%w: name must be 1..64 lowercase letters, digits and single hyphens (Agent Skills format)", ErrInvalid)
	}
	if s.Description == "" || len(s.Description) > 1024 {
		return nil, fmt.Errorf("%w: description is required (1..1024 characters)", ErrInvalid)
	}
	if body == "" {
		return nil, fmt.Errorf("%w: SKILL.md has no instructions after the front matter", ErrInvalid)
	}
	if len([]rune(body)) > skillMDMaxBody {
		return nil, fmt.Errorf("%w: SKILL.md instructions exceed %d characters; move detail to references the agent can fetch", ErrInvalid, skillMDMaxBody)
	}
	return s, nil
}

// SkillMDImport is the result of an import: the stored skill and what AURA did not take over.
type SkillMDImport struct {
	Skill          *Skill   `json:"skill"`
	RequestedTools []string `json:"requested_tools,omitempty"`
	Notice         []string `json:"notice"`
}

// ImportSkillMD stores a SKILL.md as a guidance skill (a new version when the name exists).
func (e *Engine) ImportSkillMD(ctx context.Context, doc string) (*SkillMDImport, error) {
	s, err := ParseSkillMD(doc)
	if err != nil {
		return nil, err
	}
	if protectedTopic(s.Name + " " + s.Description + " " + s.Body) {
		return nil, ErrProtected
	}
	notes := s.Description + "\n\n" + s.Body
	trig := truncate(s.Description, 500)
	sk, err := e.writeSkillVersion(ctx, s.Name, trig, "[]", notes, nil)
	if err != nil {
		return nil, err
	}
	out := &SkillMDImport{Skill: sk, RequestedTools: s.AllowedTools,
		Notice: []string{"Imported as guidance: it shapes planning, it grants no permission."}}
	if len(s.AllowedTools) > 0 {
		out.Notice = append(out.Notice, "allowed-tools recorded as a request only; AURA's policy and approvals decide what may run.")
	}
	if len(s.IgnoredFields) > 0 {
		out.Notice = append(out.Notice, "front matter fields not used: "+strings.Join(s.IgnoredFields, ", "))
	}
	if strings.Contains(s.Body, "scripts/") {
		out.Notice = append(out.Notice, "bundled scripts are not executed; build them as an L2 tool through the sandbox if needed.")
	}
	return out, nil
}

// ExportSkillMD writes a skill (learned or imported) in the Agent Skills format, so it can be shared with other agents.
func (e *Engine) ExportSkillMD(ctx context.Context, id string) (string, error) {
	sk, err := e.GetSkill(ctx, id)
	if err != nil {
		return "", err
	}
	name := strings.Trim(regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(sk.Name), "-"), "-")
	if name == "" {
		name = "aura-skill"
	}
	desc, body := sk.Triggers, sk.Notes
	if i := strings.Index(sk.Notes, "\n\n"); i > 0 && strings.HasPrefix(sk.Notes, sk.Triggers) {
		desc, body = sk.Notes[:i], strings.TrimSpace(sk.Notes[i+2:])
	}
	if strings.TrimSpace(desc) == "" {
		desc = "Skill " + sk.Name + " learned by AURA."
	}
	var steps []plannedStep
	_ = json.Unmarshal(sk.Template, &steps)
	fm, _ := yaml.Marshal(map[string]any{"name": truncate(name, 64), "description": truncate(desc, 1024),
		"metadata": map[string]any{"source": "aura", "aura_skill_id": sk.ID, "aura_version": sk.CurrentVersion}})
	var b strings.Builder
	b.WriteString("---\n")
	b.Write(fm)
	b.WriteString("---\n\n# " + sk.Name + "\n\n")
	if body != "" {
		b.WriteString(body + "\n")
	}
	if len(steps) > 0 {
		b.WriteString("\n## Steps that worked\n\n")
		for i, st := range steps {
			line := strings.TrimSpace(st.Description)
			if st.ToolID != nil && *st.ToolID != "" {
				line += " (`" + *st.ToolID + "`)"
			}
			fmt.Fprintf(&b, "%d. %s\n", i+1, line)
		}
	}
	return b.String(), nil
}

// skillExcerpt keeps a long skill small in a planning prompt: the first paragraph (its description) and then the Markdown sections
// that share the most words with the task, in their original order, within max characters.
func skillExcerpt(notes, objective string, max int) string {
	if len(notes) <= max {
		return notes
	}
	parts := splitSections(notes)
	want := map[string]bool{}
	for _, w := range strings.Fields(strings.ReplaceAll(strings.ReplaceAll(ftsQuery(objective), `"`, ""), " OR ", " ")) {
		want[stem(w)] = true
	}
	type sc struct{ i, score int }
	var ranked []sc
	for i, p := range parts[1:] {
		n := 0
		for _, w := range strings.FieldsFunc(strings.ToLower(p), func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 127) }) {
			if want[stem(w)] {
				n++
			}
		}
		ranked = append(ranked, sc{i + 1, n})
	}
	sort.SliceStable(ranked, func(a, b int) bool { return ranked[a].score > ranked[b].score })
	keep := map[int]bool{0: true}
	used := len(parts[0])
	for _, r := range ranked {
		if r.score == 0 || used+len(parts[r.i]) > max-80 { // a section sharing no word with the task stays out
			continue
		}
		keep[r.i] = true
		used += len(parts[r.i])
	}
	var b strings.Builder
	skipped := 0
	for i, p := range parts {
		if keep[i] {
			b.WriteString(p)
		} else {
			skipped++
		}
	}
	out := b.String()
	if len(out) > max {
		out = truncate(out, max-80)
	}
	if skipped > 0 {
		out += fmt.Sprintf("\n[%d less relevant section(s) of this skill omitted]", skipped)
	}
	return out
}

// splitSections cuts Markdown before each heading line; the first part is the text before the first heading.
func splitSections(s string) []string {
	var out []string
	cur := strings.Builder{}
	for _, line := range strings.SplitAfter(s, "\n") {
		if strings.HasPrefix(line, "#") && cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
		cur.WriteString(line)
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	if len(out) == 0 {
		out = []string{""}
	}
	return out
}

// stem is a deliberately crude, language-neutral word key: the first five letters, so "summarise"/"summarising",
// "paper"/"papers" and "pencarian"/"pencari" meet.
func stem(w string) string {
	r := []rune(w)
	if len(r) > 5 {
		return string(r[:5])
	}
	return w
}
