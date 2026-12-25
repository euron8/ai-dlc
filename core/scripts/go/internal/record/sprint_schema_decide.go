package record

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// SprintSchema is the sprint status file's grammar, as the schema file states it. Every pattern is the
// schema's own, compiled for Go; this package holds no copy of any of them.
type SprintSchema struct {
	SprintRE, StatusRE, HouseRE         *regexp.Regexp // over the whole text, line by line
	StoriesRE, StoryKeyRE, StoryFieldRE *regexp.Regexp // over one line
	DeferredIDRE                        *regexp.Regexp // over one id
	StoriesDirT, SprintSlot             string         // the stories directory with a slot for the sprint
	FMStatusRE, HdrStatusRE             *regexp.Regexp // over a story file's text, line by line
	HdrCutRE                            *regexp.Regexp // where a body header's value ends
	StatusFloor                         []string       // the story fields the schema requires, in its order
}

// sprintPySpace is what `\s` means in the language the schema's patterns were written for.
const sprintPySpace = `\t\n\v\f\r \x{1c}-\x{1f}\x{85}\p{Z}`

// sprintGoPattern rewrites one of the schema's patterns into the same pattern for Go's regexp. Go has no
// `\uXXXX`, and its `\s` leaves out characters the schema's language counts as space. An escape whose meaning
// cannot be kept (`\d`, `\w`, `\b` and their negations, `\S` inside a class) is an error, never a guess.
func sprintGoPattern(p string) (string, error) {
	var b strings.Builder
	inClass := false
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch {
		case c == '\\':
			if i+1 >= len(p) {
				return "", errors.New("the pattern ends in a backslash")
			}
			i++
			n := p[i]
			switch n {
			case 'u':
				if i+4 >= len(p) || !sprintHex(p[i+1:i+5]) {
					return "", errors.New(`\u is not followed by four hex digits`)
				}
				b.WriteString(`\x{` + p[i+1:i+5] + `}`)
				i += 4
			case 's':
				if inClass {
					b.WriteString(sprintPySpace)
				} else {
					b.WriteString("[" + sprintPySpace + "]")
				}
			case 'S':
				if inClass {
					return "", errors.New(`\S inside a class cannot be written for Go`)
				}
				b.WriteString("[^" + sprintPySpace + "]")
			case 'd', 'D', 'w', 'W', 'b', 'B':
				return "", fmt.Errorf(`\%c means something else in Go`, n)
			default:
				b.WriteByte('\\')
				b.WriteByte(n)
			}
		case c == '[' && !inClass:
			inClass = true
			b.WriteByte(c)
			// A `]` right after the opening, or after `[^`, is a member and does not close the class.
			if i+1 < len(p) && p[i+1] == '^' {
				i++
				b.WriteByte('^')
			}
			if i+1 < len(p) && p[i+1] == ']' {
				i++
				b.WriteString(`\]`)
			}
		case c == ']' && inClass:
			inClass = false
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), nil
}

func sprintHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return len(s) > 0
}

// sprintCompile compiles one schema pattern; lines says whether `^` and `$` are every line's.
func sprintCompile(key, pattern string, lines bool) (*regexp.Regexp, error) {
	if pattern == "" {
		return nil, fmt.Errorf("the schema carries no %s", key)
	}
	g, err := sprintGoPattern(pattern)
	if err != nil {
		return nil, fmt.Errorf("the schema's %s: %v", key, err)
	}
	if lines {
		g = "(?m)" + g
	}
	re, err := regexp.Compile(g)
	if err != nil {
		return nil, fmt.Errorf("the schema's %s does not compile: %v", key, err)
	}
	return re, nil
}

// sprintParseSchema reads the schema file's bytes. Every key this package uses must be there: a missing one
// is an error, never a pattern of our own.
func sprintParseSchema(data []byte) (*SprintSchema, error) {
	var doc struct {
		Keys      map[string]any  `json:"keys"`
		StoryFile map[string]any  `json:"story_file"`
		Entry     json.RawMessage `json:"story_entry_fields"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("the schema is not readable JSON: %v", err)
	}
	s := &SprintSchema{}
	var err error
	for _, c := range []struct {
		to    **regexp.Regexp
		from  map[string]any
		group string
		key   string
		lines bool
	}{
		{&s.SprintRE, doc.Keys, "keys", "sprint_re", true},
		{&s.StatusRE, doc.Keys, "keys", "status_re", true},
		{&s.HouseRE, doc.Keys, "keys", "housekeeping_re", true},
		{&s.StoriesRE, doc.Keys, "keys", "stories_re", false},
		{&s.StoryKeyRE, doc.Keys, "keys", "story_key_re", false},
		{&s.StoryFieldRE, doc.Keys, "keys", "story_field_re", false},
		{&s.DeferredIDRE, doc.Keys, "keys", "deferred_ac_id_re", false},
		{&s.FMStatusRE, doc.StoryFile, "story_file", "frontmatter_status_re", true},
		{&s.HdrStatusRE, doc.StoryFile, "story_file", "header_status_re", true},
		{&s.HdrCutRE, doc.StoryFile, "story_file", "header_value_cut", false},
	} {
		if *c.to, err = sprintCompile(c.group+"."+c.key, sprintStr(c.from, c.key), c.lines); err != nil {
			return nil, err
		}
	}
	s.StoriesDirT = sprintStr(doc.StoryFile, "stories_dir")
	s.SprintSlot = sprintStr(doc.StoryFile, "stories_dir_sprint_placeholder")
	if s.StoriesDirT == "" || s.SprintSlot == "" || !strings.Contains(s.StoriesDirT, s.SprintSlot) {
		return nil, errors.New("the schema's story_file names no stories directory with a sprint slot")
	}
	if s.StatusFloor, err = sprintRequired(doc.Entry); err != nil {
		return nil, err
	}
	return s, nil
}

// sprintStr is a string value of a schema object; "" when the key is absent or holds anything else.
func sprintStr(m map[string]any, key string) string {
	v, _ := m[key].(string)
	return v
}

// sprintRequired lists the story fields the schema marks required, in the order the schema writes them.
func sprintRequired(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	bad := errors.New("the schema's story_entry_fields is not an object of objects")
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, bad
	}
	var out []string
	for dec.More() {
		k, err := dec.Token()
		name, ok := k.(string)
		if err != nil || !ok {
			return nil, bad
		}
		var v struct {
			Required bool `json:"required"`
		}
		if err := dec.Decode(&v); err != nil {
			return nil, bad
		}
		if v.Required {
			out = append(out, name)
		}
	}
	return out, nil
}

// StoriesDir is the stories directory of one sprint, from the root of the tree.
func (s *SprintSchema) StoriesDir(sprint int) string {
	return strings.ReplaceAll(s.StoriesDirT, s.SprintSlot, fmt.Sprint(sprint))
}
