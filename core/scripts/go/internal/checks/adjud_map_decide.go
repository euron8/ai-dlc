package checks

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// AdjudMap is the enforcement map: every row of the file, in file order.
type AdjudMap struct {
	Path                string // the file it was read from; empty for a map parsed from text
	Catalog             string
	EmptySubjectVerdict AdjudMapEmpty
	CarryExclude        []string
	Checks              []AdjudMapCheck
	NonCatalogUnits     []AdjudMapUnit
	Top                 map[string]AdjudMapNode // every top-level key
}

// AdjudMapEmpty is the words a run that examined nothing is reported with.
type AdjudMapEmpty struct {
	Token                      string
	Emitters, Readers, Retired []string
	Line                       int
}

// AdjudMapCheck is one row under `checks:`. The typed fields are a convenience: Fields holds every key of the
// row, and a key the row does not have is absent from it.
type AdjudMapCheck struct {
	ID, Title          string
	Line               int
	GateTypes          []string
	Adjudication       string
	AdjudicationByGate map[string]string
	Carry              string
	CarryByGate        []string
	HardBlock          bool
	Enforcer           []string
	CallSites          []AdjudMapNode
	CIWorkflow         string
	Fixtures           []string
	Fields             map[string]AdjudMapNode
}

// AdjudMapUnit is one row under `non_catalog_units:`. Checks is the ids of the unit's own checks.
type AdjudMapUnit struct {
	ID, Title    string
	Line         int
	Adjudication string
	Enforcer     []string
	CallSites    []AdjudMapNode
	CIWorkflow   string
	GateTypes    []string
	Checks       []string
	Fixtures     []string
	Fields       map[string]AdjudMapNode
}

// AdjudMapKind says what a node holds.
type AdjudMapKind int

const (
	AdjudMapNull   AdjudMapKind = iota // `~`
	AdjudMapScalar                     // text; true and false are the words
	AdjudMapList
	AdjudMapMap
)

func (k AdjudMapKind) String() string {
	return [...]string{"null", "scalar", "list", "map"}[k]
}

// AdjudMapNode is one value of the file. Line is the line its key or its list item is on. Keys is a map's keys
// in file order.
type AdjudMapNode struct {
	Kind   AdjudMapKind
	Line   int
	Scalar string
	List   []AdjudMapNode
	Map    map[string]AdjudMapNode
	Keys   []string
}

// ForGate is the checks a gate type selects, in file order: the rows that name it and the universal ones.
func (m AdjudMap) ForGate(gateType string) []AdjudMapCheck {
	var out []AdjudMapCheck
	for _, c := range m.Checks {
		if slices.Contains(c.GateTypes, gateType) || slices.Contains(c.GateTypes, "universal") {
			out = append(out, c)
		}
	}
	return out
}

// AdjudParseMap parses the enforcement map. It accepts the grammar that file is written in and nothing else:
// maps and lists by indentation; flow lists and flow maps on one line; `>-` folded text; plain and
// double-quoted text, continued on deeper lines; `~`, true and false; comments. Any other form, and a key
// repeated in one map, is an error naming the line. The gate types, the class, the carry lists, the read roots
// and the lines the sections open with have one form each, on one line.
func AdjudParseMap(text []byte) (AdjudMap, error) {
	if !utf8.Valid(text) {
		return AdjudMap{}, errors.New("it is not UTF-8 text")
	}
	p := &adjudMapReader{lines: strings.Split(string(text), "\n")}
	for i, l := range p.lines {
		for _, r := range l {
			if r < 0x20 || (r >= 0x7f && r < 0xa0) || r == 0x2028 || r == 0x2029 || r == 0xfeff {
				return AdjudMap{}, adjudMapErr(i+1, "a tab, a carriage return or another control character (%U)", r)
			}
		}
	}
	p.skip()
	if p.done() {
		return AdjudMap{}, errors.New("it holds nothing")
	}
	top, err := p.mapAt(0)
	if err != nil {
		return AdjudMap{}, err
	}
	return adjudMapDecode(top, strings.Split(string(text), "\n"))
}

func adjudMapErr(line int, format string, a ...any) error {
	return checksErrorf("line %d: %s", line, fmt.Sprintf(format, a...))
}

type adjudMapReader struct {
	lines []string
	pos   int
}

func (p *adjudMapReader) done() bool { return p.pos >= len(p.lines) }
func (p *adjudMapReader) line() int  { return p.pos + 1 }

// at is a line's indentation and what follows it.
func (p *adjudMapReader) at(i int) (indent int, text string) {
	text = strings.TrimLeft(p.lines[i], " ")
	return len(p.lines[i]) - len(text), text
}

// skip passes blank lines and comment lines.
func (p *adjudMapReader) skip() {
	for ; !p.done(); p.pos++ {
		if _, text := p.at(p.pos); text != "" && text[0] != '#' {
			return
		}
	}
}

func adjudMapItem(text string) bool { return text == "-" || strings.HasPrefix(text, "- ") }

// adjudMapKey splits `key: value`; the colon is followed by a space or ends the line.
func adjudMapKey(text string) (key, rest string, ok bool) {
	i := 0
	for i < len(text) && (text[i] >= 'a' && text[i] <= 'z' || text[i] >= 'A' && text[i] <= 'Z' ||
		text[i] >= '0' && text[i] <= '9' || text[i] == '_' || text[i] == '-' && i > 0) {
		i++
	}
	if i == 0 || i == len(text) || text[i] != ':' || (i+1 < len(text) && text[i+1] != ' ') {
		return "", "", false
	}
	return text[:i], strings.TrimLeft(text[i+1:], " "), true
}

func (p *adjudMapReader) mapAt(indent int) (AdjudMapNode, error) {
	n := AdjudMapNode{Kind: AdjudMapMap, Line: p.line(), Map: map[string]AdjudMapNode{}}
	for p.skip(); !p.done(); p.skip() {
		in, text := p.at(p.pos)
		if in < indent {
			break
		}
		if in > indent {
			return n, adjudMapErr(p.line(), "indented deeper than the lines it stands among")
		}
		key, rest, ok := adjudMapKey(text)
		if !ok {
			return n, adjudMapErr(p.line(), "not a `key: value` line")
		}
		if _, dup := n.Map[key]; dup {
			return n, adjudMapErr(p.line(), "the key %s is repeated in one map", key)
		}
		v, err := p.value(rest, indent)
		if err != nil {
			return n, err
		}
		n.Map[key], n.Keys = v, append(n.Keys, key)
	}
	return n, nil
}

func (p *adjudMapReader) listAt(indent int) (AdjudMapNode, error) {
	n := AdjudMapNode{Kind: AdjudMapList, Line: p.line()}
	for p.skip(); !p.done(); p.skip() {
		in, text := p.at(p.pos)
		if in < indent {
			break
		}
		if in > indent || !adjudMapItem(text) {
			return n, adjudMapErr(p.line(), "not an item of the list it stands in")
		}
		rest := strings.TrimPrefix(text, "- ")
		if text == "-" || rest == "" || rest[0] == ' ' || rest[0] == '#' || adjudMapItem(rest) {
			return n, adjudMapErr(p.line(), "a list item is `- ` and its value on the same line")
		}
		var v AdjudMapNode
		var err error
		if _, _, isMap := adjudMapKey(rest); isMap {
			// The item is a map whose first key stands where the text after the dash does.
			p.lines[p.pos] = strings.Repeat(" ", indent+2) + rest
			v, err = p.mapAt(indent + 2)
		} else {
			v, err = p.value(rest, indent)
		}
		if err != nil {
			return n, err
		}
		n.List = append(n.List, v)
	}
	return n, nil
}

// value reads what follows a key or a dash on the current line, and the lines that belong to it. parent is
// the indentation of the key or the dash.
func (p *adjudMapReader) value(rest string, parent int) (AdjudMapNode, error) {
	n := AdjudMapNode{Line: p.line()}
	if rest == "" || rest[0] == '#' {
		p.pos++
		p.skip()
		if !p.done() {
			if in, text := p.at(p.pos); in > parent {
				v, err := AdjudMapNode{}, error(nil)
				if adjudMapItem(text) {
					v, err = p.listAt(in)
				} else {
					v, err = p.mapAt(in)
				}
				v.Line = n.Line
				return v, err
			}
		}
		return n, adjudMapErr(n.Line, "a key with no value; no value is written `~`")
	}
	var err error
	switch rest[0] {
	case '>':
		n.Kind = AdjudMapScalar
		n.Scalar, err = p.folded(rest, parent)
	case '[', '{':
		n, err = adjudMapFlow(rest, n.Line)
		p.pos++
	case '"':
		n.Kind = AdjudMapScalar
		n.Scalar, err = p.quoted(rest, parent)
	default:
		n, err = p.plain(rest, parent)
	}
	return n, err
}

// folded reads the lines under `>-`: one indentation throughout, no blank line among them, joined by spaces.
func (p *adjudMapReader) folded(rest string, parent int) (string, error) {
	head := p.line()
	if strings.TrimRight(rest, " ") != ">-" {
		return "", adjudMapErr(head, "the only block text this file uses is `>-`, alone on the key's line")
	}
	var out []string
	indent := 0
	for p.pos++; !p.done(); p.pos++ {
		in, text := p.at(p.pos)
		if text == "" || in <= parent {
			break
		}
		if indent == 0 {
			indent = in
		}
		if in < indent && text[0] == '#' {
			break
		}
		if in != indent {
			return "", adjudMapErr(p.line(), "indented otherwise than the block text it stands in")
		}
		out = append(out, text)
	}
	if out == nil {
		return "", adjudMapErr(head, "`>-` with no text under it")
	}
	return strings.Join(out, " "), nil
}

// adjudMapQuoted reads double-quoted text up to its closing quote; `\"` is the only escape.
func adjudMapQuoted(s string) (text, tail string, closed bool, err error) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"':
			return b.String(), s[i+1:], true, nil
		case '\\':
			if i+1 == len(s) || s[i+1] != '"' {
				return "", "", false, errors.New("an escape other than `\\\"` in quoted text")
			}
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String(), "", false, nil
}

// adjudMapTail reports whether nothing but a comment follows a value that has ended.
func adjudMapTail(tail string) bool {
	t := strings.TrimLeft(tail, " ")
	return t == "" || (t[0] == '#' && t != tail)
}

func (p *adjudMapReader) quoted(rest string, parent int) (string, error) {
	head, out, seg := p.line(), "", rest[1:]
	for {
		text, tail, closed, err := adjudMapQuoted(seg)
		if err != nil {
			return "", adjudMapErr(p.line(), "%v", err)
		}
		if closed {
			if !adjudMapTail(tail) {
				return "", adjudMapErr(p.line(), "text after a closing quote")
			}
			p.pos++
			return out + text, nil
		}
		out += strings.TrimRight(text, " ") + " "
		p.pos++
		if p.done() {
			return "", adjudMapErr(head, "quoted text that is never closed")
		}
		in, next := p.at(p.pos)
		if next == "" || in <= parent {
			return "", adjudMapErr(head, "quoted text that is not closed before line %d", p.line())
		}
		seg = next
	}
}

// adjudMapPlain takes one line of plain text up to its comment and refuses what plain text may not hold.
func adjudMapPlain(s string) (text string, comment bool, why string) {
	text, _, comment = strings.Cut(s, " #")
	text = strings.TrimRight(text, " ")
	if strings.Contains(text, ": ") || strings.HasSuffix(text, ":") {
		return "", false, "a colon in plain text that reads as a key; quote the text"
	}
	return text, comment, ""
}

// adjudMapOpens says why plain text may not begin as s does; "" when it may.
func adjudMapOpens(s string) string {
	if s == "" {
		return "an empty value; no value is written `~`"
	}
	if strings.IndexByte("?:,[]{}#&*!|>'\"%@`", s[0]) >= 0 || adjudMapItem(s) || (s[0] == '~' && s != "~") {
		return fmt.Sprintf("a value that opens with %q, a form this file does not use; quote the text", s[:1])
	}
	return ""
}

// adjudMapWord is the node plain text stands for. The spellings of null, true and false that YAML readers do
// not agree on are refused.
func adjudMapWord(text string, line int) (AdjudMapNode, string) {
	switch text {
	case "~":
		return AdjudMapNode{Kind: AdjudMapNull, Line: line}, ""
	case "null", "Null", "NULL", "True", "TRUE", "False", "FALSE", "yes", "Yes", "YES", "no", "No", "NO", "on", "On", "ON", "off", "Off", "OFF":
		return AdjudMapNode{}, fmt.Sprintf("%s; this file writes ~, true and false", text)
	}
	return AdjudMapNode{Kind: AdjudMapScalar, Line: line, Scalar: text}, ""
}

func (p *adjudMapReader) plain(rest string, parent int) (AdjudMapNode, error) {
	head := p.line()
	if why := adjudMapOpens(strings.TrimRight(rest, " ")); why != "" {
		return AdjudMapNode{}, adjudMapErr(head, "%s", why)
	}
	out := ""
	for seg := rest; ; {
		text, comment, why := adjudMapPlain(seg)
		if why != "" {
			return AdjudMapNode{}, adjudMapErr(p.line(), "%s", why)
		}
		out += text
		p.pos++
		if comment || p.done() {
			break
		}
		in, next := p.at(p.pos)
		if next == "" || in <= parent || next[0] == '#' {
			break
		}
		if adjudMapItem(next) {
			return AdjudMapNode{}, adjudMapErr(p.line(), "a list item under a value that is text")
		}
		out += " "
		seg = next
	}
	n, why := adjudMapWord(out, head)
	if why != "" {
		return n, adjudMapErr(head, "%s", why)
	}
	return n, nil
}

// adjudMapFlow reads `[a, b]` or `{k: v}`, whole on one line, of text only.
func adjudMapFlow(s string, line int) (AdjudMapNode, error) {
	n, end := AdjudMapNode{Kind: AdjudMapList, Line: line}, byte(']')
	if s[0] == '{' {
		n.Kind, n.Map, end = AdjudMapMap, map[string]AdjudMapNode{}, '}'
	}
	fail := func(why string) (AdjudMapNode, error) { return AdjudMapNode{}, adjudMapErr(line, "%s", why) }
	s = strings.TrimLeft(s[1:], " ")
	if end == ']' && s != "" && s[0] == end {
		if !adjudMapTail(s[1:]) {
			return fail("text after a closing bracket")
		}
		return n, nil
	}
	for {
		key := ""
		if end == '}' {
			var ok bool
			if key, s, ok = adjudMapKey(s); !ok {
				return fail("not `key: value` in a map on one line")
			}
			if _, dup := n.Map[key]; dup {
				return fail("the key " + key + " is repeated in one map")
			}
		}
		var v AdjudMapNode
		if s != "" && s[0] == '"' {
			text, tail, closed, err := adjudMapQuoted(s[1:])
			if err != nil {
				return fail(err.Error())
			}
			if !closed {
				return fail("quoted text that is not closed on its line")
			}
			v, s = AdjudMapNode{Kind: AdjudMapScalar, Line: line, Scalar: text}, strings.TrimLeft(tail, " ")
		} else {
			cut := strings.IndexAny(s, ",[]{}")
			if cut < 0 {
				return fail("a list or a map that is not closed on its line")
			}
			item := strings.TrimRight(s[:cut], " ")
			why := adjudMapOpens(item)
			comment := false
			if why == "" {
				_, comment, why = adjudMapPlain(item)
			}
			if comment {
				why = "a comment inside a list or a map on one line"
			}
			if why == "" {
				v, why = adjudMapWord(item, line)
			}
			if why != "" {
				return fail(why)
			}
			s = s[cut:]
		}
		if end == '}' {
			n.Map[key], n.Keys = v, append(n.Keys, key)
		} else {
			n.List = append(n.List, v)
		}
		switch {
		case s != "" && s[0] == ',':
			s = strings.TrimLeft(s[1:], " ")
		case s != "" && s[0] == end:
			if !adjudMapTail(s[1:]) {
				return fail("text after a closing bracket")
			}
			return n, nil
		default:
			return fail("a list or a map that is not closed, or that holds another, on its line")
		}
	}
}

// adjudMapRow reads typed fields off one map and keeps the first thing wrong.
type adjudMapRow struct {
	fields map[string]AdjudMapNode
	err    error
}

func (r *adjudMapRow) wrong(n AdjudMapNode, key, want string) {
	if r.err == nil {
		r.err = adjudMapErr(n.Line, "%s is a %s, not %s", key, n.Kind, want)
	}
}

func (r *adjudMapRow) text(key string) string {
	n, ok := r.fields[key]
	if ok && n.Kind != AdjudMapScalar && n.Kind != AdjudMapNull {
		r.wrong(n, key, "text")
	}
	return n.Scalar
}

func (r *adjudMapRow) nodes(key string) []AdjudMapNode {
	n, ok := r.fields[key]
	if ok && n.Kind != AdjudMapList && n.Kind != AdjudMapNull {
		r.wrong(n, key, "a list")
	}
	return n.List
}

func (r *adjudMapRow) texts(key string) []string {
	var out []string
	for _, n := range r.nodes(key) {
		if n.Kind != AdjudMapScalar || n.Scalar == "" {
			r.wrong(n, "an item of "+key, "text")
		}
		out = append(out, n.Scalar)
	}
	return out
}

func (r *adjudMapRow) textMap(key string) map[string]string {
	n, ok := r.fields[key]
	if !ok || n.Kind == AdjudMapNull {
		return nil
	}
	if n.Kind != AdjudMapMap {
		r.wrong(n, key, "a map")
		return nil
	}
	out := map[string]string{}
	for _, k := range n.Keys {
		if n.Map[k].Kind != AdjudMapScalar {
			r.wrong(n.Map[k], key+"."+k, "text")
		}
		out[k] = n.Map[k].Scalar
	}
	return out
}

func (r *adjudMapRow) flag(key string) bool {
	n, ok := r.fields[key]
	if ok && (n.Kind != AdjudMapScalar || n.Scalar != "true" && n.Scalar != "false") {
		if r.err == nil {
			r.err = adjudMapErr(n.Line, "%s is neither true nor false", key)
		}
	}
	return n.Scalar == "true"
}

// adjudMapIDs is the id of every item of a list of rows; seen holds the ids already taken.
func adjudMapIDs(rows []AdjudMapNode, key string, seen map[string]int) ([]string, error) {
	var out []string
	for _, n := range rows {
		id := n.Map["id"]
		if n.Kind != AdjudMapMap || id.Kind != AdjudMapScalar || id.Scalar == "" {
			return nil, adjudMapErr(n.Line, "a row of %s with no id", key)
		}
		if adjudStrip(id.Scalar) != id.Scalar {
			return nil, adjudMapErr(n.Line, "the id %q in %s begins or ends with a blank", id.Scalar, key)
		}
		if first, dup := seen[id.Scalar]; dup {
			return nil, adjudMapErr(n.Line, "the id %s is on line %d too", id.Scalar, first)
		}
		seen[id.Scalar] = n.Line
		out = append(out, id.Scalar)
	}
	return out, nil
}

// adjudMapRowOpens says whether every row opens with a line that holds its id and nothing else, two spaces in. The
// map has readers that look for that line alone, and they do not agree on what any other one says.
func adjudMapRowOpens(rows []AdjudMapNode, ids, lines []string) error {
	for i, n := range rows {
		rest, ok := strings.CutPrefix(lines[n.Line-1], "  - id:")
		if rest = strings.Trim(rest, " "); !ok || rest != ids[i] && rest != `"`+ids[i]+`"` {
			return adjudMapErr(n.Line, "a row opens with `  - id: %s` and nothing after the id, a comment included", ids[i])
		}
	}
	return nil
}

func adjudMapDecode(top AdjudMapNode, lines []string) (AdjudMap, error) {
	t := &adjudMapRow{fields: top.Map}
	m := AdjudMap{Top: top.Map, Catalog: t.text("catalog"), CarryExclude: t.texts("carry_exclude")}
	if n, ok := top.Map["empty_subject_verdict"]; ok {
		if n.Kind != AdjudMapMap {
			t.wrong(n, "empty_subject_verdict", "a map")
		}
		e := &adjudMapRow{fields: n.Map}
		m.EmptySubjectVerdict = AdjudMapEmpty{Token: e.text("token"), Emitters: e.texts("emitters"),
			Readers: e.texts("readers"), Retired: e.texts("retired"), Line: n.Line}
		if t.err == nil {
			t.err = e.err
		}
	}
	checks, units := t.nodes("checks"), t.nodes("non_catalog_units")
	if t.err != nil {
		return AdjudMap{}, t.err
	}
	if len(checks) == 0 {
		return AdjudMap{}, errors.New("it lists no check")
	}
	seen := map[string]int{}
	ids, err := adjudMapIDs(checks, "checks", seen)
	if err == nil {
		err = adjudMapRowOpens(checks, ids, lines)
	}
	if err != nil {
		return AdjudMap{}, err
	}
	for i, n := range checks {
		r := &adjudMapRow{fields: n.Map}
		m.Checks = append(m.Checks, AdjudMapCheck{
			ID: ids[i], Title: r.text("title"), Line: n.Line, GateTypes: r.texts("gate_types"),
			Adjudication: r.text("adjudication"), AdjudicationByGate: r.textMap("adjudication_by_gate"),
			Carry: r.text("carry"), CarryByGate: r.texts("carry_by_gate"), HardBlock: r.flag("hard_block"),
			Enforcer: r.texts("enforcer"), CallSites: r.nodes("call_sites"), CIWorkflow: r.text("ci_workflow"),
			Fixtures: r.texts("fixtures"), Fields: n.Map})
		if r.err != nil {
			return AdjudMap{}, r.err
		}
	}
	if ids, err = adjudMapIDs(units, "non_catalog_units", seen); err == nil {
		err = adjudMapRowOpens(units, ids, lines)
	}
	if err == nil {
		err = adjudMapOwnLines(top, checks, lines)
	}
	if err != nil {
		return AdjudMap{}, err
	}
	for i, n := range units {
		r := &adjudMapRow{fields: n.Map}
		r.flag("hard_block")
		own, err := adjudMapIDs(r.nodes("checks"), "a unit's checks", map[string]int{})
		if err != nil {
			return AdjudMap{}, err
		}
		m.NonCatalogUnits = append(m.NonCatalogUnits, AdjudMapUnit{
			ID: ids[i], Title: r.text("title"), Line: n.Line, Adjudication: r.text("adjudication"),
			Enforcer: r.texts("enforcer"), CallSites: r.nodes("call_sites"), CIWorkflow: r.text("ci_workflow"),
			GateTypes: r.texts("gate_types"), Checks: own, Fixtures: r.texts("fixtures"), Fields: n.Map})
		if r.err != nil {
			return AdjudMap{}, r.err
		}
	}
	return m, nil
}
