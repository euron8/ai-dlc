package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
)

const (
	classifyLayerContractRel = "core/skills/ai-dlc/layer-contract.yaml"
	classifyLayerSchemaRel   = "core/schemas/layer-adjudication-register.json"
)

// classifyLayerRecord is one line of the project's register of verdicts.
type classifyLayerRecord struct {
	Clause, Entry, Digest, Verdict, Supersedes, Reason string
	Read                                               bool // it says what was read: the two lines
	EntryLine, CoreLine                                string
}

// classifyLayerRegister reads the register, one object a line. A line that is none is an error: no record after
// it could be trusted to be all there is.
func classifyLayerRegister(text string) ([]classifyLayerRecord, error) {
	var out []classifyLayerRecord
	for i, l := range strings.Split(text, "\n") {
		if base.TrimSpaceC(l) == "" {
			continue
		}
		var m map[string]any // a struct would take "Verdict" for "verdict"
		if err := json.Unmarshal([]byte(l), &m); err != nil || m == nil {
			return nil, fmt.Errorf("line %d is no JSON object", i+1)
		}
		text := func(key string) string {
			switch v := m[key].(type) {
			case nil:
				return ""
			case string:
				return v
			case bool:
				if !v {
					return ""
				}
			}
			b, _ := json.Marshal(m[key])
			return string(b)
		}
		r := classifyLayerRecord{Clause: text("clause"), Entry: text("entry"), Digest: text("subject_digest"),
			Verdict: text("verdict"), Supersedes: text("supersedes"), Reason: text("reason")}
		if read, is := m["read"].(map[string]any); is {
			r.Read = true
			r.EntryLine, _ = read["entry_line"].(string)
			r.CoreLine, _ = read["core_line"].(string)
		}
		out = append(out, r)
	}
	return out, nil
}

// classifyLayerVerdicts is the verdicts the register's schema allows.
func classifyLayerVerdicts(schema []byte) ([]string, error) {
	var s struct {
		Properties map[string]struct {
			Enum []string `json:"enum"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(schema, &s); err != nil {
		return nil, errors.New("it is no JSON schema")
	}
	words := s.Properties["verdict"].Enum
	if !slices.Contains(words, ClassifyKeepVerdict) {
		return nil, fmt.Errorf("its verdicts are %q, and %s is not one of them: no recorded verdict could be told apart", words, ClassifyKeepVerdict)
	}
	return words, nil
}

// classifyLayerSuper is one declaration that core now does what an override was written for. Env is the settings
// that take its place, if it needs any.
type classifyLayerSuper struct {
	Shadows, Since string
	Env            []string
}

var (
	classifyLayerSuperKey  = regexp.MustCompile(`^[a-z_]+:`)
	classifyLayerSuperOpen = regexp.MustCompile(`^[ \t]*-[ \t]*shadows:[ \t]*(.*)$`)
	classifyLayerSuperOne  = regexp.MustCompile(`^[ \t]*(since_core_version|settings_env_key|settings_env_keys):[ \t]*(.*)$`)
	classifyLayerSuperItem = regexp.MustCompile(`^[ \t]*-[ \t]*([A-Z][A-Z0-9_]*)[ \t]*$`)
)

// classifyLayerSupers reads the override_supersessions block of the contract. A block that holds lines and gives
// no declaration is an error.
func classifyLayerSupers(contract string) ([]classifyLayerSuper, error) {
	var out []classifyLayerSuper
	in, any, items := false, false, false
	for _, l := range strings.Split(contract, "\n") {
		if classifyLayerSuperKey.MatchString(l) {
			in = strings.HasPrefix(l, "override_supersessions:")
			continue
		}
		if bare := base.TrimSpaceC(l); !in || bare == "" || bare[0] == '#' {
			continue
		}
		any = true
		if m := classifyLayerSuperOpen.FindStringSubmatch(l); m != nil {
			out, items = append(out, classifyLayerSuper{Shadows: m[1]}), false
			continue
		}
		if len(out) == 0 {
			continue
		}
		now := &out[len(out)-1]
		if m := classifyLayerSuperOne.FindStringSubmatch(l); m != nil {
			v := base.TrimSpaceC(m[2])
			items = m[1] == "settings_env_keys" && v == ""
			switch {
			case m[1] == "since_core_version":
				now.Since = strings.ReplaceAll(v, `"`, "")
			case m[1] == "settings_env_key" && v != "":
				now.Env = []string{v}
			}
			continue
		}
		m := classifyLayerSuperItem.FindStringSubmatch(l)
		if items = items && m != nil; items {
			now.Env = append(now.Env, m[1])
		}
	}
	if any && len(out) == 0 {
		return nil, errors.New("its override_supersessions: block has lines and declares nothing")
	}
	return slices.DeleteFunc(out, func(s classifyLayerSuper) bool { return s.Shadows == "" }), nil
}

// classifyLayerKnown is what theirs says about the statuses of this detector: its clauses and its supersessions.
type classifyLayerKnown struct {
	Clauses []checks.LayerClause
	Supers  []classifyLayerSuper
}

// clause is the clause that has a status as its code, "" when none has: an id is never guessed.
func (k classifyLayerKnown) clause(status string) string {
	for _, c := range k.Clauses {
		if c.Code == status {
			return c.ID
		}
	}
	return ""
}

func (k classifyLayerKnown) level(status, level string) bool {
	return slices.ContainsFunc(k.Clauses, func(c checks.LayerClause) bool { return c.Code == status && c.Level == level })
}

// adjudicates says whether theirs asks for a recorded verdict at all.
func (k classifyLayerKnown) adjudicates() bool {
	return slices.ContainsFunc(k.Clauses, func(c checks.LayerClause) bool { return c.Level == classifyLayerAsked })
}

const classifyLayerAsked = "ADJUDICATED"
