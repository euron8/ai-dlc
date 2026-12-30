package checks

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The layer contract, read here alone. A line that is not in the form below is an error that names it: it is never
// a clause or a key less.

// LayerClause is a clause of the layer contract. A value is as written; whether it is a right one is the caller's.
type LayerClause struct {
	ID, Level, Code, Enforcer, ProseHome string
	Since                                int // the contract version that brought it
}

// layerSpan is a key at the start of a line, and the lines below it that belong to it.
type layerSpan struct {
	Key, Value string
	Line       int
	Block      []layerLine
}

type layerLine struct {
	N    int
	Text string
}

var (
	layerTopKey  = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_-]*):(.*)$`)
	layerBlock   = regexp.MustCompile(`^ +(?:-|[A-Za-z_][A-Za-z0-9_-]*:)(?: |$)`) // how the first line below a key begins, and each at its depth
	layerOwnKey  = regexp.MustCompile(`^    ([A-Za-z_][A-Za-z0-9_-]*):(.*)$`)
	layerWordish = regexp.MustCompile(`^[A-Za-z0-9_./]`) // how a plain word begins: not as a quote, a list or a block does
)

// layerOneWord is the value after a key's colon: one plain word, or "" for none. A note may follow, set off by "#".
func layerOneWord(line int, rest string) (string, error) {
	words := base.FieldsBlank(rest)
	if i := slices.IndexFunc(words, func(w string) bool { return w[0] == '#' }); i >= 0 {
		words = words[:i]
	}
	switch {
	case rest != "" && rest[0] != ' ' && rest[0] != '\t':
		return "", checksErrorf("line %d has no blank after its colon", line)
	case len(words) == 0:
		return "", nil
	case len(words) > 1:
		return "", checksErrorf("line %d has more than one word as its value", line)
	case !layerWordish.MatchString(words[0]) || strings.ContainsFunc(words[0], func(r rune) bool { return r < ' ' || r == 0x7f || manifestSpace(r) }):
		return "", checksErrorf("line %d has a value that is no plain word: %s", line, words[0])
	}
	return words[0], nil
}

// layerSpans cuts the contract at its keys.
func layerSpans(text string) ([]layerSpan, error) {
	if !utf8.ValidString(text) || strings.Contains(text, "\x00") {
		return nil, errors.New("it is not text: it has a zero byte or is not UTF-8")
	}
	var out []layerSpan
	lines := map[string]int{}
	for i, l := range strings.Split(text, "\n") {
		n, bare := i+1, strings.TrimLeft(l, " ")
		if strings.ContainsAny(l, "\r\u0085\u2028\u2029") {
			return nil, checksErrorf("line %d holds a line end of another kind", n)
		}
		if bare == "" || bare[0] == '#' {
			continue
		}
		if len(bare) < len(l) && len(out) > 0 {
			out[len(out)-1].Block = append(out[len(out)-1].Block, layerLine{n, l})
			continue
		}
		m := layerTopKey.FindStringSubmatch(l)
		if m == nil {
			return nil, checksErrorf("line %d is no `key: value` and belongs to no key", n)
		}
		if at := lines[m[1]]; at > 0 {
			return nil, checksErrorf("line %d has the key %s of line %d again", n, m[1], at)
		}
		lines[m[1]] = n
		v, err := layerOneWord(n, m[2])
		if err != nil {
			return nil, err
		}
		out = append(out, layerSpan{Key: m[1], Value: v, Line: n})
	}
	for _, s := range out {
		if (s.Value == "") == (len(s.Block) == 0) {
			return nil, checksErrorf("line %d: %s has to have one word as its value, or lines below it, and not both", s.Line, s.Key)
		}
		first := -1
		for _, l := range s.Block {
			in := len(l.Text) - len(strings.TrimLeft(l.Text, " "))
			if first < 0 {
				first = in
			}
			if in < first || in == first && !layerBlock.MatchString(l.Text) {
				return nil, checksErrorf("line %d stands below %s and is no item or key of what begins there", l.N, s.Key)
			}
		}
	}
	return out, nil
}

// LayerTopLevel is the contract's own values: every key at the start of a line that has one plain word as its value.
// A key with lines below it is left out, and so is one that is not there: whether it has to be is the caller's.
func LayerTopLevel(text string) (map[string]string, error) {
	spans, err := layerSpans(text)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, s := range spans {
		if s.Value != "" {
			out[s.Key] = s.Value
		}
	}
	if len(out) == 0 {
		return nil, errors.New("it has no key with a value")
	}
	return out, nil
}

// LayerClauses is every clause of the contract, in order. Each has each of the six fields once, on a line of its
// own; its other keys are passed over.
func LayerClauses(text string) ([]LayerClause, error) {
	spans, err := layerSpans(text)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(spans, func(s layerSpan) bool { return s.Key == "clauses" && s.Value == "" })
	if i < 0 {
		return nil, errors.New("it has no clauses")
	}
	var out []LayerClause
	var has map[string]string // the fields of the clause being read
	first, ids := 0, map[string]int{}
	closed := func() error {
		if has == nil {
			return nil
		}
		for _, k := range layerClauseKeys {
			if has[k] == "" {
				return checksErrorf("the clause of line %d has no %s", first, k)
			}
		}
		c := LayerClause{has["id"], has["level"], has["code"], has["enforcer"], has["prose_home"], layerVersion(has["since"])}
		if c.Since == 0 || has["since"][0] == '0' { // a number with a 0 before it is read in more than one way
			return checksErrorf("the clause of line %d has the since %s, which is no contract version", first, has["since"])
		}
		if at := ids[c.ID]; at > 0 {
			return checksErrorf("the clause of line %d has the id %s of line %d again", first, c.ID, at)
		}
		ids[c.ID] = first
		out = append(out, c)
		return nil
	}
	key := ""
	for _, l := range spans[i].Block {
		rest, opens := strings.CutPrefix(l.Text, "  - id:")
		if opens {
			if err := closed(); err != nil {
				return nil, err
			}
			first, has, key = l.N, map[string]string{}, "id"
		} else if m := layerOwnKey.FindStringSubmatch(l.Text); m != nil && has != nil {
			key, rest = m[1], m[2]
		} else if has != nil && strings.HasPrefix(l.Text, "     ") && !slices.Contains(layerClauseKeys, key) {
			continue // more of a value that is passed over
		} else {
			return nil, checksErrorf("line %d is no line of a clause", l.N)
		}
		if !slices.Contains(layerClauseKeys, key) {
			continue
		}
		v, err := layerOneWord(l.N, rest)
		if err != nil {
			return nil, err
		}
		if v == "" {
			return nil, checksErrorf("line %d gives %s no value", l.N, key)
		}
		if has[key] != "" {
			return nil, checksErrorf("line %d gives %s a second value in the clause of line %d", l.N, key, first)
		}
		has[key] = v
	}
	return out, closed()
}

var layerClauseKeys = []string{"id", "level", "code", "enforcer", "prose_home", "since"}
