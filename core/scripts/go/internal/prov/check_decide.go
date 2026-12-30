package prov

import (
	"fmt"
	"sort"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The rule word of every finding this package reports. A caller in Go reads Result.Findings[i].Rule.
const (
	RuleMalformed  = "provenance-malformed"   // a marker no reader can parse, or a line in a block that is no field
	RuleAbsent     = "provenance-absent"      // no block where one is owed; no artifact
	RuleField      = "provenance-field"       // a field missing, empty, or with a value the schema refuses
	RulePin        = "provenance-pin"         // no block cites the required skill
	RuleLens       = "provenance-lens"        // the required skill is cited without the lens the pin needs
	RuleRetiredPin = "provenance-retired-pin" // the one-shot skill pinned where the native review ran
	RuleRetro      = "provenance-retro"       // a retro without its party-mode block or that block's transcript
	RuleStray      = "provenance-stray"       // a party-mode block in a file that is no home for one
	RuleDrift      = "provenance-drift"       // a story whose block is not the one the pass gives
	RuleStamp      = "provenance-stamp"       // a pass that cannot be stamped from, or a story it does not bind
)

// The skill names the rules below key on. Every other name comes from the schema.
const (
	skillPartyMode  = "bmad-party-mode"
	skillOneShot    = "bmad-review"
	skillOneShotWas = "bmad-review-adversarial-general"
	skillNative     = "ai-dlc-adversary-review"
	lensOneShot     = "adversarial"
	residuePrefix   = "fold-architecture-"
)

// A digit is any decimal digit of Unicode and one line end may follow the name, as the program this stands beside
// reads the path: a narrower pattern would leave such a retro without its requirements.
var retroPath = regexp.MustCompile(`(^|/)` + "docs" + `/retro/s\p{Nd}+/retro\.md\n?$`)

// IsRetroPath reports whether a path from the project root names a sprint's retro document.
func IsRetroPath(fromRoot string) bool { return retroPath.MatchString(fromRoot) }

// isResidueName reports whether a file name is a fold architecture residue's.
func isResidueName(name string) bool { return strings.HasPrefix(name, residuePrefix) }

// checkInput is everything the check decides from.
type checkInput struct {
	Schema       Schema // with any extension skills already added
	Path         string // the artifact as the caller named it, for the findings
	Text         string
	Retro        bool // the artifact is a sprint's retro document
	Residue      bool // the artifact is a fold architecture residue
	RequireSkill string
	AllowMissing bool
}

// checkAnswer: Exit 0 with Note, Exit 1 with Findings, or Exit 2 with Note saying why there is no verdict.
type checkAnswer struct {
	Exit       int
	Findings   []base.Finding
	Note       string
	Blocks     int
	PartyBlock int
}

// decideCheck judges one artifact's blocks.
func decideCheck(in checkInput) checkAnswer {
	s := in.Schema
	find := func(rule string, line int, format string, a ...any) base.Finding {
		return base.Finding{Rule: rule, Path: in.Path, Line: line, Text: fmt.Sprintf(format, a...)}
	}
	// The lens rule is data: a schema edit can switch it off with no code changing. So it is asked of the
	// loaded schema first, both ways, and a schema it does not hold on gives no verdict.
	if in.RequireSkill == skillOneShot || in.RequireSkill == skillOneShotWas {
		if s.LensPins[skillOneShot] != lensOneShot {
			return checkAnswer{Exit: 2, Note: fmt.Sprintf("a pin on %s needs the schema's lens_pins to map %s to %s, and %s does not; the lens rule cannot fire, so there is no verdict", in.RequireSkill, skillOneShot, lensOneShot, s.Path)}
		}
	}
	if why := lensRuleBroken(s); why != "" {
		return checkAnswer{Exit: 2, Note: "the lens rule does not hold on the schema " + s.Path + ": " + why + "; there is no verdict"}
	}

	blocks := Blocks(s, in.Text)
	if len(blocks) == 0 {
		switch {
		case HasMarker(s, in.Text):
			return checkAnswer{Exit: 1, Findings: []base.Finding{find(RuleMalformed, lineOf(in.Text, strings.Index(in.Text, s.Marker)),
				"a %s marker is here that cannot be parsed: the block is MALFORMED, not absent. A block opens with the literal '%s' and closes with the literal '%s'; a code fence is not a block. Re-wrap the existing block in those delimiters; do not delete it or restate its fields",
				s.Marker, s.Open, s.Close)}}
		case in.Retro:
			return checkAnswer{Exit: 1, Findings: []base.Finding{find(RuleRetro, 0, "no %s block; a retro document cites at least one %s invocation", s.Marker, skillPartyMode)}}
		case in.RequireSkill != "":
			return checkAnswer{Exit: 1, Findings: []base.Finding{find(RuleAbsent, 0, "no %s block, and --require-skill %s was given", s.Marker, in.RequireSkill)}}
		case in.AllowMissing:
			return checkAnswer{Note: fmt.Sprintf("OK: %s carries no provenance block, and --allow-missing declared that acceptable", base.ShownName(in.Path))}
		}
		return checkAnswer{Exit: 1, Findings: []base.Finding{find(RuleAbsent, 0,
			"no %s block, and no requirement was stated for it. Pass --require-skill <skill> if this artifact must cite an invocation, or --allow-missing if this call site has decided it may carry none", s.Marker)}}
	}

	var out []base.Finding
	var parsed []FieldSet
	party := 0
	for i, b := range blocks {
		idx := i + 1
		f, bad, ok := Fields(s, b.Body)
		if !ok {
			parsed = append(parsed, FieldSet{})
			out = append(out, find(RuleMalformed, b.Line, "block #%d: malformed line: %q; a block is flat `key: value` lines, and a continuation or list item is indented under its key", idx, bad))
			continue
		}
		parsed = append(parsed, f)
		for _, c := range Clashes(s, b.Body) {
			out = append(out, find(RuleField, b.Line, "block #%d: %s. Give the key once", idx, c))
		}
		for _, spec := range s.Fields {
			if !spec.Required {
				continue
			}
			if !f.Has(spec.Name) {
				out = append(out, find(RuleField, b.Line, "block #%d: missing required field '%s'", idx, spec.Name))
			} else if f.Get(spec.Name) == "" {
				out = append(out, find(RuleField, b.Line, "block #%d: required field '%s' is present but EMPTY", idx, spec.Name))
			}
		}
		for _, key := range f.Keys {
			if v := f.Get(key); v != "" {
				if why := valueTrouble(s, key, v); why != "" {
					out = append(out, find(RuleField, b.Line, "block #%d: %s", idx, why))
				}
			}
		}
		if v := f.Get("verdict"); v != "" {
			for _, spec := range s.Fields {
				if spec.ForVerdict && f.Get(spec.Name) == "" {
					out = append(out, find(RuleField, b.Line, "block #%d: verdict '%s' is stamped without '%s'. %s", idx, v, spec.Name, s.VerdictWhy))
				}
			}
		}
		if skill := f.Get("skill"); s.knows(skill) {
			var missing []string
			for _, spec := range s.Fields {
				if spec.ForEvaluation && f.Get(spec.Name) == "" {
					missing = append(missing, "'"+spec.Name+"'")
				}
			}
			if len(missing) > 0 {
				out = append(out, find(RuleField, b.Line, "block #%d: skill '%s' is missing %s. Every known evaluation records its counts, with a verdict or without; `verdict` stays optional", idx, skill, strings.Join(missing, ", ")))
			}
		}
		if f.Get("skill") == skillPartyMode {
			party++
			if in.Retro && f.Get("transcript_path") == "" {
				tp, _ := s.Field("transcript_path")
				out = append(out, find(RuleRetro, b.Line, "block #%d: retro party-mode requires transcript_path (%s)", idx, tp.Placeholder))
			}
		}
	}

	if req := in.RequireSkill; req != "" {
		cited := map[string]bool{}
		for _, f := range parsed {
			cited[f.Get("skill")] = true
		}
		met := false
		for _, a := range AcceptedSkills(s, req) {
			met = met || cited[a]
		}
		if !met {
			var names []string
			for c := range cited {
				if c != "" {
					names = append(names, c)
				}
			}
			sort.Strings(names)
			out = append(out, find(RulePin, 0, "--require-skill %s was given, but no block cites it (blocks cite: %s)", req, strings.Join(names, ", ")))
		} else if why := lensUnmet(s, req, parsed); why != "" {
			out = append(out, find(RuleLens, 0, "%s", why))
		}
		if (req == skillOneShot || req == skillOneShotWas) && cited[skillNative] {
			if in.Residue {
				out = append(out, find(RuleRetiredPin, 0, "--require-skill %s is CORRECT for a fold architecture residue, and the RESIDUE is wrong: it cites %s. The fold architect runs the one-shot skill on the fix story, so its block cites skill: %s with lens: %s. Do not repoint the pin", req, skillNative, skillOneShot, lensOneShot))
			} else {
				out = append(out, find(RuleRetiredPin, 0, "--require-skill %s is a RETIRED PIN. This artifact correctly cites %s (the native convergence review). Repoint the pin: an override or a step file still names the one-shot skill (%s, lens %s) where the convergence review runs", req, skillNative, skillOneShot, lensOneShot))
			}
		}
	}
	if in.Retro && party == 0 {
		out = append(out, find(RuleRetro, 0, "a retro document that cites no %s invocation", skillPartyMode))
	}
	if len(out) > 0 {
		return checkAnswer{Exit: 1, Findings: out, Blocks: len(blocks), PartyBlock: party}
	}
	return checkAnswer{Blocks: len(blocks), PartyBlock: party,
		Note: fmt.Sprintf("PASS (%s, %d block(s), %d party-mode)", base.ShownName(in.Path), len(blocks), party)}
}

// valueTrouble holds one non-empty value to its field's enum, pattern and forbidden values, and to being
// filled in. "" is no trouble; a field the schema does not know has none.
func valueTrouble(s Schema, name, value string) string {
	spec, known := s.Field(name)
	if !known {
		return ""
	}
	if spec.hasSentinel && value == spec.Sentinel {
		return ""
	}
	if len(spec.Enum) > 0 && !contains(spec.Enum, value) {
		enum := append([]string(nil), spec.Enum...)
		sort.Strings(enum)
		return fmt.Sprintf("%s '%s' is not one of [%s]", name, value, strings.Join(enum, ", "))
	}
	if spec.Pattern != "" && !matchWhole(s.Patterns[spec.Pattern], value) {
		return fmt.Sprintf("%s '%s' does not match the schema's %s pattern", name, value, spec.Pattern)
	}
	if isForbidden(spec, value) {
		msg := fmt.Sprintf("%s: %s is forbidden", name, value)
		if spec.ForbiddenWhy != "" {
			msg += ": " + spec.ForbiddenWhy
		}
		return msg
	}
	if Unfilled(value) {
		return fmt.Sprintf("%s '%s' is the taught placeholder, not filled in; write the value the evaluation ran with", name, value)
	}
	return ""
}

// isForbidden reports whether a value is one the field's schema entry names as never legitimate.
func isForbidden(spec Field, value string) bool {
	for _, f := range spec.Forbidden {
		if spec.ForbiddenFold {
			if strings.HasPrefix(strings.ToLower(value), strings.ToLower(f)) {
				return true
			}
		} else if value == f {
			return true
		}
	}
	return false
}

// lensUnmet is the lens rule. A pin on a skill the schema gives a lens (or on an old name for it) is met by
// a block citing an old name, which implies the lens, or by a block citing the current name with exactly
// that lens. "" when the pin needs no lens, a block meets it, or no block cites the current name at all
// (the pin rule owns that case).
func lensUnmet(s Schema, req string, blocks []FieldSet) string {
	cur := req
	if _, pinned := s.LensPins[cur]; !pinned {
		cur = s.Superseded[req]
	}
	want, pinned := s.LensPins[cur]
	if !pinned {
		return ""
	}
	var olds []string
	for old, to := range s.Superseded {
		if to == cur {
			olds = append(olds, old)
		}
	}
	sort.Strings(olds)
	citesCur := false
	for _, f := range blocks {
		skill := f.Get("skill")
		if contains(olds, skill) {
			return ""
		}
		if skill == cur {
			citesCur = true
			if f.Get("lens") == want {
				return ""
			}
		}
	}
	if !citesCur {
		return ""
	}
	return fmt.Sprintf("--require-skill %s is met only by a block citing %s with lens: %s (or one citing %s, which implies it), and every %s block here is missing lens: %s. Add `lens: %s` to the block the %s lens wrote",
		req, cur, want, strings.Join(olds, ", "), cur, want, want, want)
}

// lensRuleBroken asks the lens rule of the loaded schema, both ways, on blocks made here. "" when it
// holds or the schema pins no lens.
func lensRuleBroken(s Schema) string {
	if len(s.LensPins) == 0 {
		return ""
	}
	var curs []string
	for c := range s.LensPins {
		curs = append(curs, c)
	}
	sort.Strings(curs)
	cur := curs[0]
	want := s.LensPins[cur]
	one := func(skill, lens string) []FieldSet {
		v := map[string]string{"skill": skill}
		if lens != "" {
			v["lens"] = lens
		}
		return []FieldSet{{Values: v}}
	}
	var bad []string
	if lensUnmet(s, cur, one(cur, "")) == "" {
		bad = append(bad, "a "+cur+" block with no lens met the pin")
	}
	if other := capitalise(want); lensUnmet(s, cur, one(cur, other)) == "" {
		bad = append(bad, "lens: "+other+" met the pin")
	}
	if lensUnmet(s, cur, one(cur, want)) != "" {
		bad = append(bad, "a "+cur+" block with lens: "+want+" was refused")
	}
	var olds []string
	for old, to := range s.Superseded {
		if to == cur {
			olds = append(olds, old)
		}
	}
	sort.Strings(olds)
	for _, o := range olds {
		if lensUnmet(s, cur, one(o, "")) != "" || lensUnmet(s, o, one(o, "")) != "" {
			bad = append(bad, "an old-name "+o+" block with no lens was refused")
		}
		if lensUnmet(s, o, one(cur, "")) == "" {
			bad = append(bad, "a pin on "+o+" took a "+cur+" block with no lens")
		}
	}
	return strings.Join(bad, "; ")
}

// capitalise is the word with its first letter in upper case and the rest in lower: another spelling of a
// lens, which must not meet the pin.
func capitalise(s string) string {
	if s == "" {
		return s
	}
	return base.UpperASCII(s[:1]) + base.LowerASCII(s[1:])
}
