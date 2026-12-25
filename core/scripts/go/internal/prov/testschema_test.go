package prov

import (
	"encoding/json"
	"strings"
	"testing"
)

// The tests run on a schema written here, with the marker built from parts: the stray scan reads this
// tree, and a Go file holding the marker whole would make it a carrier.
const (
	tWord   = "SKILL_INVOCATION" + "_PROVENANCE"
	tMarker = tWord + " v1"
	tOpen   = "<!-- " + tMarker
	tClose  = tWord + "_END -->"
	tSha    = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	tID     = "toolu_abcdef123456"
	tWhen   = "2030-01-02T03:04:05Z"
)

type obj = map[string]any

// schemaDoc is the test schema as a document a test can edit before it is parsed.
func schemaDoc() obj {
	story := []string{"skill", "invoked_at", "tool_use_id", "mode", "lead_role", "artifact", "artifact_sha",
		"findings_critical", "findings_major", "findings_minor", "verdict"}
	bug := []string{"skill", "lens", "invoked_at", "tool_use_id", "mode", "lead_role", "artifact", "artifact_sha",
		"findings_critical", "findings_major", "findings_minor"}
	return obj{
		"envelope":    obj{"open": tOpen, "close": tClose, "marker": tMarker},
		"region_slug": "provenance-block",
		"patterns": obj{
			"iso8601_utc":         `^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$`,
			"tool_use_id":         `^toolu_[A-Za-z0-9_-]{6,}$`,
			"transcript_citation": `^[^\s@]+@[a-f0-9]{7,40}$`,
			"artifact_sha":        `^([a-f0-9]{64}|[^\s=@]+[=@][a-f0-9]{64}( [^\s=@]+[=@][a-f0-9]{64})+)$`,
			"integer":             `^\d+$`,
		},
		"known_skills": []string{"bmad-party-mode", "bmad-review-adversarial-general", "bmad-review",
			"bmad-validate-prd", "bmad-prd", "ai-dlc-adversary-review"},
		"superseded_skills": obj{"$comment": []string{"a note"},
			"bmad-validate-prd": "bmad-prd", "bmad-review-adversarial-general": "bmad-review"},
		"lens_pins": obj{"$comment": []string{"a note"}, "bmad-review": "adversarial"},
		"stray_scan": obj{
			"party_mode_skills": []string{"bmad-party-mode"},
			"scan_exclude_dirs": []string{".git", "node_modules", "worktrees"},
			"homes":             []string{"out/**", "notes/retro/**", "notes/design.md", "core/fixtures/**"},
		},
		"fields": []obj{
			{"name": "skill", "required": true, "enum_ref": "known_skills"},
			{"name": "lens"},
			{"name": "invoked_at", "required": true, "pattern_ref": "iso8601_utc"},
			{"name": "tool_use_id", "required": true, "pattern_ref": "tool_use_id", "sentinel": "NOT_ACCESSIBLE",
				"forbidden_match": "prefix_ci", "forbidden": []string{"toolu_placeholder", "toolu_example"},
				"forbidden_reason": "a placeholder is not an id"},
			{"name": "mode", "required": true, "enum": []string{"solo", "subagent"}, "forbidden": []string{"solo"}},
			{"name": "lead_role", "required": true},
			{"name": "transcript_path", "pattern_ref": "transcript_citation", "placeholder": "<file>@<sha>"},
			{"name": "artifact"},
			{"name": "artifact_sha", "pattern_ref": "artifact_sha"},
			{"name": "findings_critical", "required_for_verdict": true, "required_for_evaluation": true, "pattern_ref": "integer"},
			{"name": "findings_major", "required_for_verdict": true, "required_for_evaluation": true, "pattern_ref": "integer"},
			{"name": "findings_minor", "required_for_verdict": true, "required_for_evaluation": true, "pattern_ref": "integer"},
			{"name": "verdict", "enum": []string{"EXIT_CONDITION_MET", "CONTINUE", "HARD_BLOCK"}},
		},
		"profiles": obj{
			"$comment":         "a note",
			"full":             obj{"fields": "*"},
			"retro-party-mode": obj{"pin": obj{"skill": "bmad-party-mode"}, "fields": []string{"skill", "transcript_path"}},
			"story-provenance": obj{"pin": obj{"skill": "ai-dlc-adversary-review"}, "per_story": []string{"artifact", "artifact_sha"},
				"batch_invariant": []string{"skill", "invoked_at", "tool_use_id", "mode", "lead_role",
					"findings_critical", "findings_major", "findings_minor", "verdict"},
				"fields": story},
			"bug-story-provenance": obj{"pin": obj{"skill": "bmad-review"}, "per_story": []string{"artifact", "artifact_sha"},
				"batch_invariant": []string{"skill", "lens", "invoked_at", "tool_use_id", "mode", "lead_role",
					"findings_critical", "findings_major", "findings_minor"},
				"fields": bug},
		},
		"rules": obj{"verdict_requires_counts": obj{"why": "Counts make the verdict checkable."}},
	}
}

func schemaBytes(t *testing.T, edit func(obj)) []byte {
	t.Helper()
	doc := schemaDoc()
	if edit != nil {
		edit(doc)
	}
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// tSchema parses the test schema, after an edit when one is given.
func tSchema(t *testing.T, edit func(obj)) Schema {
	t.Helper()
	s, err := ParseSchema(schemaBytes(t, edit))
	if err != nil {
		t.Fatalf("the test schema does not parse: %v", err)
	}
	s.Path = "schema.json"
	return s
}

// kv is a block's lines as name, value pairs in order.
type kv []string

func (p kv) with(name, value string) kv {
	out := append(kv(nil), p...)
	for i := 0; i < len(out); i += 2 {
		if out[i] == name {
			out[i+1] = value
			return out
		}
	}
	return append(out, name, value)
}

func (p kv) without(name string) kv {
	var out kv
	for i := 0; i < len(p); i += 2 {
		if p[i] != name {
			out = append(out, p[i], p[i+1])
		}
	}
	return out
}

// block is the envelope around the pairs.
func (p kv) block() string {
	var b strings.Builder
	b.WriteString(tOpen + "\n")
	for i := 0; i < len(p); i += 2 {
		b.WriteString(p[i] + ": " + p[i+1] + "\n")
	}
	b.WriteString(tClose)
	return b.String()
}

// native is a well-formed block of the convergence review, converged.
func native() kv {
	return kv{"skill", "ai-dlc-adversary-review", "invoked_at", tWhen, "tool_use_id", tID, "mode", "subagent",
		"lead_role", "steps/x.md", "findings_critical", "0", "findings_major", "0", "findings_minor", "1",
		"verdict", "EXIT_CONDITION_MET"}
}

func skillBlock(skill string) kv { return native().without("verdict").with("skill", skill) }

func doc(parts ...string) string { return "# Title\n\nBody.\n\n" + strings.Join(parts, "\n\n") + "\n" }
