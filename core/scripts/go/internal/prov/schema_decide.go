package prov

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// SchemaFile is the schema's file name. In the distribution it sits under core/schemas, in a project
// under .claude/schemas.
const SchemaFile = "provenance-block.json"

// Schema is the provenance block's schema as loaded. Nothing in this package holds a copy of any value in
// it: a reader that cannot load the file gives no verdict.
type Schema struct {
	Path string // where it was read from; "" for one parsed from bytes

	Open, Close, Marker string // the envelope: the whole opening text, the whole closing text, the marker inside the opening
	RegionSlug          string // names the generated regions the taught examples are rendered into

	Patterns    map[string]*regexp.Regexp // by name, each anchored at the start of the value
	KnownSkills []string
	Superseded  map[string]string // old skill name -> the name it runs under now
	LensPins    map[string]string // current skill name -> the lens a pin on it needs

	Stray StrayScan

	Fields     []Field
	Profiles   map[string]Profile
	VerdictWhy string // the sentence a verdict stamped without its counts is answered with

	block *regexp.Regexp
}

// StrayScan is the schema's part for the tree-wide scan.
type StrayScan struct {
	Skills      []string // the party-mode skill names
	Homes       []string // "<dir>/**" or an exact file path, from the root
	ExcludeDirs []string // directory names never entered, at any depth
}

// Field is one field of a block.
type Field struct {
	Name           string
	Required       bool
	ForVerdict     bool // must be there when a verdict is
	ForEvaluation  bool // must be there when the skill is a known one
	Enum           []string
	Pattern        string // a name in Schema.Patterns, or ""
	Sentinel       string // a literal that needs no shape, or ""
	Forbidden      []string
	ForbiddenFold  bool // forbidden values match as a prefix, case ignored; otherwise exactly
	ForbiddenWhy   string
	Placeholder    string
	hasSentinel    bool
	enumIsSkills   bool
	forbiddenMatch string
}

// Profile is one named selection of fields. Only a stamp profile has BatchInvariant and PerStory.
type Profile struct {
	Fields         []string // nil for the profile that takes every field
	PinSkill       string
	PerStory       []string
	BatchInvariant []string
	Stamp          bool // carries both lists: a story can be stamped under it
}

// Field returns the field of that name.
func (s Schema) Field(name string) (Field, bool) {
	for _, f := range s.Fields {
		if f.Name == name {
			return f, true
		}
	}
	return Field{}, false
}

// StampProfiles is the names of the profiles a story can be stamped under, sorted.
func (s Schema) StampProfiles() []string {
	var out []string
	for name, p := range s.Profiles {
		if p.Stamp {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func (s Schema) knows(skill string) bool {
	for _, k := range s.KnownSkills {
		if k == skill {
			return true
		}
	}
	return false
}

type rawField struct {
	Name           string   `json:"name"`
	Required       bool     `json:"required"`
	ForVerdict     bool     `json:"required_for_verdict"`
	ForEvaluation  bool     `json:"required_for_evaluation"`
	Enum           []string `json:"enum"`
	EnumRef        string   `json:"enum_ref"`
	PatternRef     string   `json:"pattern_ref"`
	Sentinel       *string  `json:"sentinel"`
	Forbidden      []string `json:"forbidden"`
	ForbiddenMatch string   `json:"forbidden_match"`
	ForbiddenWhy   string   `json:"forbidden_reason"`
	Placeholder    string   `json:"placeholder"`
}

type rawSchema struct {
	Envelope struct {
		Open   string `json:"open"`
		Close  string `json:"close"`
		Marker string `json:"marker"`
	} `json:"envelope"`
	RegionSlug  string                     `json:"region_slug"`
	Patterns    map[string]json.RawMessage `json:"patterns"`
	KnownSkills []string                   `json:"known_skills"`
	Superseded  map[string]json.RawMessage `json:"superseded_skills"`
	LensPins    map[string]json.RawMessage `json:"lens_pins"`
	Stray       *struct {
		Skills      []string `json:"party_mode_skills"`
		Homes       []string `json:"homes"`
		ExcludeDirs []string `json:"scan_exclude_dirs"`
	} `json:"stray_scan"`
	Fields   []rawField                 `json:"fields"`
	Profiles map[string]json.RawMessage `json:"profiles"`
	Rules    struct {
		VerdictCounts struct {
			Why string `json:"why"`
		} `json:"verdict_requires_counts"`
	} `json:"rules"`
}

// stringsOf reads a map whose values are text; a key that opens with "$" is a note and is left out.
func stringsOf(what string, m map[string]json.RawMessage) (map[string]string, error) {
	out := map[string]string{}
	for k, raw := range m {
		if strings.HasPrefix(k, "$") {
			continue
		}
		var v string
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, fmt.Errorf("%s.%s is not text", what, k)
		}
		out[k] = v
	}
	return out, nil
}

// ParseSchema reads a schema from its bytes and refuses one a reader could not judge by: an envelope with
// an empty part, no field, a pattern Go cannot compile, a field that names a pattern or a list the schema
// does not have, a way of matching forbidden values this package does not know.
func ParseSchema(data []byte) (Schema, error) {
	var raw rawSchema
	if !utf8.Valid(data) {
		return Schema{}, fmt.Errorf("not parseable: the file is not UTF-8 text")
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return Schema{}, fmt.Errorf("not parseable JSON: %v", err)
	}
	s := Schema{
		Open: raw.Envelope.Open, Close: raw.Envelope.Close, Marker: raw.Envelope.Marker,
		RegionSlug:  raw.RegionSlug,
		KnownSkills: raw.KnownSkills,
		VerdictWhy:  raw.Rules.VerdictCounts.Why,
		Patterns:    map[string]*regexp.Regexp{},
		Profiles:    map[string]Profile{},
	}
	if s.Open == "" || s.Close == "" || s.Marker == "" {
		return Schema{}, fmt.Errorf("envelope.open, envelope.close or envelope.marker is empty")
	}
	if !strings.Contains(s.Open, s.Marker) {
		return Schema{}, fmt.Errorf("envelope.open does not hold envelope.marker")
	}
	if len(base.FieldsAwk(s.Close)) == 0 {
		return Schema{}, fmt.Errorf("envelope.close holds no word")
	}
	if len(raw.KnownSkills) == 0 {
		return Schema{}, fmt.Errorf("known_skills is missing or empty")
	}
	for name, rawPat := range raw.Patterns {
		if strings.HasPrefix(name, "$") {
			continue
		}
		var text string
		if err := json.Unmarshal(rawPat, &text); err != nil {
			return Schema{}, fmt.Errorf("patterns.%s is not text", name)
		}
		re, err := regexp.Compile(`^(?:` + widenSpace(text) + `)`)
		if err != nil {
			return Schema{}, fmt.Errorf("patterns.%s does not compile: %v", name, err)
		}
		s.Patterns[name] = re
	}
	var err error
	if s.Superseded, err = stringsOf("superseded_skills", raw.Superseded); err != nil {
		return Schema{}, err
	}
	if s.LensPins, err = stringsOf("lens_pins", raw.LensPins); err != nil {
		return Schema{}, err
	}
	if raw.Stray != nil {
		s.Stray = StrayScan{Skills: raw.Stray.Skills, Homes: raw.Stray.Homes, ExcludeDirs: raw.Stray.ExcludeDirs}
	}
	if len(raw.Fields) == 0 {
		return Schema{}, fmt.Errorf("fields is empty")
	}
	seen := map[string]bool{}
	for _, rf := range raw.Fields {
		if rf.Name == "" || seen[rf.Name] {
			return Schema{}, fmt.Errorf("fields: a field with no name, or the name %q twice", rf.Name)
		}
		seen[rf.Name] = true
		f := Field{
			Name: rf.Name, Required: rf.Required, ForVerdict: rf.ForVerdict, ForEvaluation: rf.ForEvaluation,
			Enum: rf.Enum, Pattern: rf.PatternRef, Forbidden: rf.Forbidden, ForbiddenWhy: rf.ForbiddenWhy,
			Placeholder: rf.Placeholder, forbiddenMatch: rf.ForbiddenMatch,
		}
		if rf.Sentinel != nil {
			f.Sentinel, f.hasSentinel = *rf.Sentinel, true
		}
		if rf.Enum == nil && rf.EnumRef != "" {
			if rf.EnumRef != "known_skills" {
				return Schema{}, fmt.Errorf("field %s: enum_ref %q names no list this reader loads", rf.Name, rf.EnumRef)
			}
			f.Enum = raw.KnownSkills
			f.enumIsSkills = true
		}
		if rf.PatternRef != "" && s.Patterns[rf.PatternRef] == nil {
			return Schema{}, fmt.Errorf("field %s: pattern_ref %q names no pattern", rf.Name, rf.PatternRef)
		}
		switch rf.ForbiddenMatch {
		case "", "exact":
		case "prefix_ci":
			f.ForbiddenFold = true
		default:
			return Schema{}, fmt.Errorf("field %s: forbidden_match %q is not one of exact, prefix_ci", rf.Name, rf.ForbiddenMatch)
		}
		s.Fields = append(s.Fields, f)
	}
	for name, rawProf := range raw.Profiles {
		if strings.HasPrefix(name, "$") {
			continue
		}
		var rp struct {
			Fields json.RawMessage `json:"fields"`
			Pin    struct {
				Skill string `json:"skill"`
			} `json:"pin"`
			PerStory       []string `json:"per_story"`
			BatchInvariant []string `json:"batch_invariant"`
		}
		if err := json.Unmarshal(rawProf, &rp); err != nil {
			return Schema{}, fmt.Errorf("profiles.%s: %v", name, err)
		}
		p := Profile{PinSkill: rp.Pin.Skill, PerStory: rp.PerStory, BatchInvariant: rp.BatchInvariant}
		p.Stamp = rp.PerStory != nil && rp.BatchInvariant != nil
		if err := json.Unmarshal(rp.Fields, &p.Fields); err != nil {
			var all string
			if json.Unmarshal(rp.Fields, &all) != nil || all != "*" {
				return Schema{}, fmt.Errorf("profiles.%s.fields is neither a list of names nor \"*\"", name)
			}
			p.Fields = nil
		}
		if p.Stamp && (p.Fields == nil || p.PinSkill == "") {
			return Schema{}, fmt.Errorf("profiles.%s: a stamp profile lists its fields and pins a skill", name)
		}
		s.Profiles[name] = p
	}
	s.block, err = regexp.Compile(regexp.QuoteMeta(s.Open) + spaceClass + `*\n((?s:.*?))\n` + spaceClass + `*` + regexp.QuoteMeta(s.Close))
	if err != nil {
		return Schema{}, fmt.Errorf("the envelope does not make a pattern: %v", err)
	}
	return s, nil
}

// widenSpace rewrites a schema pattern's whitespace escape, backslash-s, to this package's whitespace set,
// outside a bracket class and inside one. The schema's patterns were written for a matcher whose
// whitespace is that set; Go's own escape is the six ASCII characters only, and would let a value with a
// no-break space in it through a pattern that forbids whitespace.
func widenSpace(pattern string) string {
	inner := spaceClass[1 : len(spaceClass)-1]
	var b strings.Builder
	inClass := false
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		switch {
		case c == '\\' && i+1 < len(pattern):
			i++
			if pattern[i] == 's' {
				if inClass {
					b.WriteString(inner)
				} else {
					b.WriteString(spaceClass)
				}
			} else {
				b.WriteByte('\\')
				b.WriteByte(pattern[i])
			}
		case c == '[' && !inClass:
			inClass = true
			b.WriteByte(c)
			if i+1 < len(pattern) && pattern[i+1] == '^' {
				i++
				b.WriteByte('^')
			}
			if i+1 < len(pattern) && pattern[i+1] == ']' {
				i++
				b.WriteByte(']') // a bracket that opens the class is a member of it
			}
		case c == ']' && inClass:
			inClass = false
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// withSkills returns the schema with more known skills, each once, the schema's own first.
func (s Schema) withSkills(extra []string) Schema {
	all := append([]string(nil), s.KnownSkills...)
	for _, e := range extra {
		if !s.knows(e) && !contains(all, e) {
			all = append(all, e)
		}
	}
	s.KnownSkills = all
	fields := append([]Field(nil), s.Fields...)
	for i := range fields {
		if fields[i].enumIsSkills {
			fields[i].Enum = all
		}
	}
	s.Fields = fields
	return s
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// AcceptedSkills is every skill name a block may cite to meet a pin on name: the name itself, the name it
// was renamed to, and every name that was renamed to it. Sorted.
func AcceptedSkills(s Schema, name string) []string {
	set := map[string]bool{name: true}
	for old, cur := range s.Superseded {
		if old == name {
			set[cur] = true
		}
		if cur == name {
			set[old] = true
		}
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// AcceptsAtPair reports whether the schema's artifact_sha pattern takes a list of "<stem>@<sha>" pairs.
func AcceptsAtPair(s Schema) bool {
	re := s.Patterns["artifact_sha"]
	if re == nil {
		return false
	}
	h := strings.Repeat("0", 64)
	return matchWhole(re, "a@"+h+" b@"+h)
}

// matchWhole applies a schema pattern the way the schema's author wrote it: from the start of the value,
// to wherever the pattern itself says it ends.
func matchWhole(re *regexp.Regexp, value string) bool { return re.MatchString(value) }

// extSkills reads the known-skills extension file for the check: a list of names, or an object with a
// known_skills list. Anything else is an error, never an empty list.
func extSkills(data []byte) ([]string, error) {
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("is not UTF-8 text")
	}
	var any json.RawMessage
	if err := json.Unmarshal(data, &any); err != nil {
		return nil, fmt.Errorf("not parseable JSON (%v)", err)
	}
	var list []string
	var obj map[string]json.RawMessage
	if json.Unmarshal(any, &obj) == nil && obj != nil {
		raw, ok := obj["known_skills"]
		if !ok || json.Unmarshal(raw, &list) != nil || list == nil {
			return nil, fmt.Errorf("an object needs a known_skills list of non-empty names")
		}
	} else if json.Unmarshal(any, &list) != nil || list == nil {
		return nil, fmt.Errorf("must be a list of non-empty names, or an object with a known_skills list")
	}
	for _, x := range list {
		if x == "" {
			return nil, fmt.Errorf("holds an empty name")
		}
	}
	return list, nil
}

// extHomes reads the same file for the stray scan: an object's party_mode_homes, a list of path patterns.
// A file that is not an object, or has no such key, adds no home.
func extHomes(data []byte) ([]string, error) {
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("is not UTF-8 text")
	}
	var any json.RawMessage
	if err := json.Unmarshal(data, &any); err != nil {
		return nil, fmt.Errorf("not parseable JSON (%v)", err)
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(any, &obj) != nil || obj == nil {
		return nil, nil
	}
	raw, ok := obj["party_mode_homes"]
	if !ok || string(raw) == "null" {
		return nil, nil
	}
	var homes []string
	if json.Unmarshal(raw, &homes) != nil {
		return nil, fmt.Errorf("party_mode_homes must be a list of non-empty path patterns")
	}
	for _, h := range homes {
		if trim(h) == "" {
			return nil, fmt.Errorf("party_mode_homes must be a list of non-empty path patterns")
		}
	}
	return homes, nil
}
