package update

import (
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
)

// applyAdoptStep is the gate file as an extension's hooks: line names it.
const applyAdoptStep = "steps/gate-validation.md"

// applyAdoptAnchor is the line that lets a gate load a check. It stands under the check's heading.
func applyAdoptAnchor(id string) string { return "<!-- CHECK_LOADED: " + id + " -->" }

// applyAdoptLine is a line and what ends it: "\n", "\r\n", "\r", or nothing at the end of the text.
type applyAdoptLine struct{ text, end string }

func applyAdoptLines(text string) []applyAdoptLine {
	var out []applyAdoptLine
	for text != "" {
		at := strings.IndexAny(text, "\r\n")
		if at < 0 {
			return append(out, applyAdoptLine{text, ""})
		}
		to := at + 1
		if strings.HasPrefix(text[at:], "\r\n") {
			to++
		}
		out = append(out, applyAdoptLine{text[:at], text[at:to]})
		text = text[to:]
	}
	return out
}

// applyAdoptField is the value of the first line that opens with key, and that line's index; -1 is no such line.
func applyAdoptField(lines []applyAdoptLine, key string) (value string, at int) {
	for i, l := range lines {
		if v, ok := strings.CutPrefix(l.text, key+":"); ok {
			return strings.TrimFunc(v, base.IsSpaceEither), i
		}
	}
	return "", -1
}

// applyAdoptNames is the files that the value of key names, in order. A section after "#" is left out.
func applyAdoptNames(text, key string) []string {
	v, _ := applyAdoptField(applyAdoptLines(text), key)
	var out []string
	// An escape is no escape here: each backslash is doubled, so the parts hold it as it is written.
	for _, p := range checks.LayerShadowParts(strings.ReplaceAll(checks.LayerUnquote(v), `\`, `\\`)) {
		out = append(out, strings.TrimFunc(p.File, base.IsSpaceEither))
	}
	return out
}

// applyAdoptFront is the index of the line that closes the frontmatter; 0 when there is none, or none that closes.
func applyAdoptFront(lines []applyAdoptLine) int {
	if len(lines) == 0 || lines[0].text != "---" {
		return 0
	}
	for i, l := range lines[1:] {
		if l.text == "---" {
			return i + 1
		}
	}
	return 0
}

// applyAdoptHeld is every anchor line of the texts.
func applyAdoptHeld(texts ...string) map[string]bool {
	held := map[string]bool{}
	for _, t := range texts {
		for _, l := range applyAdoptLines(t) {
			if strings.HasPrefix(l.text, "<!--") && strings.Contains(l.text, "CHECK_LOADED:") {
				held[l.text] = true
			}
		}
	}
	return held
}

// applyAdoptPlan is what one extension owes. With no IDs and no Code it owes nothing.
type applyAdoptPlan struct {
	IDs      []string // checks it defines by a heading that no gate loads
	Declared bool     // it has its gate_types: already
	Code     string   // set: it is not written, for the reason in Why
	Why      string
	lines    []applyAdoptLine
	hooks    int          // the index of its hooks: line
	heads    map[int]bool // the indexes of the headings of IDs
}

// The codes of an extension that is not written.
const (
	applyAdoptUndeclared = "adopt-checks-gate-types" // it has anchors and says no gate type
	applyAdoptUndecided  = "adopt-checks-decide"
)

// applyAdoptJudge reads one extension that hooks the gate file. held is the anchor lines of the gate file and of what
// replaces parts of it. respelled: its hooks: value leads to the gate file and is not the name every reader knows.
func applyAdoptJudge(text string, held map[string]bool, respelled bool) applyAdoptPlan {
	p := applyAdoptPlan{lines: applyAdoptLines(text), heads: map[int]bool{}}
	front, own := applyAdoptFront(p.lines), applyAdoptHeld(text)
	loads := func(id string) bool { return held[applyAdoptAnchor(id)] || own[applyAdoptAnchor(id)] }

	known, twice, inFront := map[string]bool{}, "", false
	for i, l := range p.lines {
		id, ok := checks.ManifestCheckHeadID(l.text)
		if !ok || loads(id) {
			continue
		}
		if known[id] {
			twice = id
		} else {
			p.IDs = append(p.IDs, id)
		}
		known[id], p.heads[i] = true, true
		inFront = inFront || i <= front && front > 0
	}
	// A reader that ends its lines elsewhere sees other headings.
	odd := ""
	for _, id := range applyAdoptOddHeads(text) {
		if !known[id] && !loads(id) {
			known[id], odd = true, id
			p.IDs = append(p.IDs, id)
		}
	}

	types, typesAt := applyAdoptField(p.lines, "gate_types")
	p.Declared = types != "" && typesAt < front
	if len(p.IDs) == 0 {
		if len(own) > 0 && !p.Declared {
			p.Code, p.Why = applyAdoptUndeclared, "it has anchors and no gate_types: in its frontmatter, so no gate loads its checks. Add the line gate_types: [<type>, ...] under its hooks: line"
		}
		return p
	}
	_, p.hooks = applyAdoptField(p.lines, "hooks")
	kind, kindAt := applyAdoptField(p.lines, "kind")
	if kindAt >= front {
		kind = ""
	}
	no := func(why string) applyAdoptPlan {
		p.Code, p.Why = applyAdoptUndecided, "it defines "+strings.Join(p.IDs, " ")+" as a check that no gate loads, and "+why
		return p
	}
	switch {
	case p.hooks < 0 || p.hooks >= front:
		return no("its hooks: line is not in a frontmatter that opens on the first line with --- and closes. Correct the frontmatter")
	case respelled:
		return no("its hooks: line does not name the gate file alone and as every reader knows it. Write hooks: " + applyAdoptStep)
	case kind != "check":
		if kind == "" {
			kind = "none"
		}
		return no("its kind: is " + base.ShownName(kind) + ". If it is a check, write kind: check; if it is not, reword the heading so that it does not read as one")
	case odd != "":
		return no("the heading of " + odd + " does not stand on a line of its own for every reader. Put it on one, with a plain line end before and after it")
	case inFront:
		return no("a heading of one stands in the frontmatter. Move it below")
	case twice != "":
		return no(twice + " stands in two headings. Give each check a number of its own")
	case typesAt >= 0 && !p.Declared:
		return no("its gate_types: line is empty or not in the frontmatter. Remove that line, or fill it in there")
	}
	return p
}

// applyAdoptOddHeads is the check ids of the lines of a reader that ends a line at "\n" alone, and of one that ends it
// at every character that can.
func applyAdoptOddHeads(text string) (ids []string) {
	lines := append(strings.Split(text, "\n"), strings.FieldsFunc(text, func(r rune) bool {
		return r >= '\n' && r <= '\r' || r >= 0x1C && r <= 0x1E || r == 0x85 || r == 0x2028 || r == 0x2029
	})...)
	for _, l := range lines {
		if id, ok := checks.ManifestCheckHeadID(l); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// applyAdoptText is the extension with an anchor under each heading and, when it has none, its gate_types: line. All
// else stays as it is, byte for byte.
func applyAdoptText(p applyAdoptPlan, types []string) string {
	var b strings.Builder
	usual := p.lines[p.hooks].end
	add := func(l applyAdoptLine, line string) {
		if l.end == "" { // the last line of the file
			b.WriteString(usual + line)
			return
		}
		b.WriteString(line + l.end)
	}
	for i, l := range p.lines {
		b.WriteString(l.text + l.end)
		if i == p.hooks && !p.Declared {
			add(l, "gate_types: ["+strings.Join(types, ", ")+"]")
		}
		if p.heads[i] {
			id, _ := checks.ManifestCheckHeadID(l.text)
			add(l, applyAdoptAnchor(id))
		}
	}
	return b.String()
}

// applyAdoptTypes reads a list of gate types, a comma or a space between them, each kept once. bad is those the
// manifest has no row for.
func applyAdoptTypes(list string, legal []string) (types, bad []string) {
	for _, t := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || base.IsSpaceEither(r) }) {
		if slices.Contains(types, t) {
			continue
		}
		types = append(types, t)
		if !slices.Contains(legal, t) {
			bad = append(bad, t)
		}
	}
	return types, bad
}

// applyAdoptLoads reads the gate manifest check's answer over an extension as it would be written: the gate types its
// checks load at, or why one of them would not load.
func applyAdoptLoads(values map[string]string, rel string, ids []string) (types []string, why string) {
	if slices.Contains(strings.Split(values["gate_types_refused"], "\n"), rel) {
		return nil, "a gate type it names has no row in the manifest"
	}
	rows := strings.Split(values["gate_types"], "\n")
	for _, id := range ids {
		at := slices.IndexFunc(rows, func(r string) bool { return strings.HasPrefix(r, id+"->") })
		if at < 0 {
			return nil, "no gate would load " + id + " even with its anchor"
		}
		for _, t := range strings.Split(strings.TrimPrefix(rows[at], id+"->"), "|") {
			if !slices.Contains(types, t) {
				types = append(types, t)
			}
		}
	}
	return types, ""
}

// applyAdoptArgs is the verb's arguments.
type applyAdoptArgs struct {
	Global  string // the types for the one extension that has no answer of its own
	Entries []applyAdoptAnswer
	Write   bool
}

type applyAdoptAnswer struct{ Entry, Types string }

// applyAdoptParse reads the arguments; fault says what is wrong with them.
func applyAdoptParse(args []string) (a applyAdoptArgs, fault string) {
	for i := 0; i < len(args); i++ {
		next := func() string {
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		switch args[i] {
		case "--write":
			a.Write = true
		case "--gate-types":
			if a.Global != "" {
				return a, "--gate-types is given twice for no one extension"
			}
			if a.Global = next(); a.Global == "" {
				return a, "--gate-types needs a list"
			}
		case "--entry":
			e := applyAdoptAnswer{Entry: next()}
			if e.Entry == "" {
				return a, "--entry needs a path"
			}
			if next() == "--gate-types" {
				e.Types = next()
			}
			if e.Types == "" {
				return a, "--entry <path> must be followed by --gate-types <list>"
			}
			a.Entries = append(a.Entries, e)
		default:
			return a, "not an argument: " + base.ShownName(args[i])
		}
	}
	if a.Write && a.Global == "" && len(a.Entries) == 0 {
		return a, "--write needs --gate-types. No gate type is taken by default: the widest one would run the checks at every gate"
	}
	return a, ""
}

// applyAdoptOwed is the row of an extension that can be written. types is empty until its gate types are known.
func applyAdoptOwed(rel string, p applyAdoptPlan, types, legal []string) ApplyRow {
	detail, list := "defines "+strings.Join(p.IDs, " ")+" as a check that no gate loads. ", strings.Join(types, ",")
	if list == "" {
		detail += "Choose the gates it runs at, from its own text, among: " + strings.Join(legal, " ") + ". Then run"
		list = "<list>"
	} else {
		detail += "Run"
	}
	return ApplyRow{Kind: ApplyWorklist, Code: "adopt-checks", Subject: base.ShownName(rel), Detail: detail + " `" +
		base.ShownName(NextStep(ApplyAdoptVerb, "--entry", rel, "--gate-types", list, "--write")) + "`"}
}
