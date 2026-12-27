package update

import (
	"bytes"
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

// The outcomes of ClassifyRegister. A dry run says ClassifyWouldRegister where a write says ClassifyRegisterDone.
const (
	ClassifyWouldRegister    = "would-register"
	ClassifyRegisterDone     = "registered"
	ClassifyNoDifference     = "no-difference"
	ClassifyNoLayerGrain     = "no-layer-grain"
	ClassifyNotConserved     = "not-conserved"
	ClassifyLayerExists      = "layer-exists"
	ClassifyRegisterNotThere = "absent"
)

// classifyRegisterPaths is where the edits of one core file go.
type classifyRegisterPaths struct {
	core                string // the distribution's path
	target              string // the same file as a layer file names it
	override, extension string // from the project's root
	kind, id            string // of the extension
}

// classifyRegisterPlaces is not ok for a core file no layer file can stand over: layers replace and add sections of the
// files of the ai-dlc skill and of the roles.
func classifyRegisterPlaces(core string) (p classifyRegisterPaths, ok bool) {
	const layers = ".claude/skills/ai-dlc/"
	rel := strings.TrimPrefix(core, "core/")
	p.core = core
	dir := ""
	switch {
	case strings.HasPrefix(rel, "skills/ai-dlc/"):
		p.target, p.kind, dir = strings.TrimPrefix(rel, "skills/ai-dlc/"), "step-domain", "steps-domain"
	case strings.HasPrefix(rel, "team-roles/"):
		p.target, p.kind, dir = rel, "role", "roles"
	default:
		return p, false
	}
	name := strings.TrimSuffix(p.target, ".md")
	p.id = name[strings.LastIndex(name, "/")+1:] + "-consumer"
	p.override = layers + "overrides/" + strings.ReplaceAll(name, "/", "__") + "__consumer-drift.md"
	p.extension = layers + "extensions/" + dir + "/" + p.id + ".md"
	return p, true
}

// classifyRegisterPlan is what registering one file would write. Extension is nil when the project added no section.
type classifyRegisterPlan struct {
	outcome             string
	override, extension []byte
	lines               []string
}

// classifySpan is a run of lines, both ends counted from 1 and included.
type classifySpan struct{ first, last int }

func (s classifySpan) holds(n int) bool { return s.first <= n && n <= s.last }

func classifySpanOf(text []byte, heading string) classifySpan {
	first, last, ok := SectSpan(text, heading)
	if !ok {
		return classifySpan{}
	}
	return classifySpan{first, last}
}

// classifyRegisterHead is the words of a heading a layer file may name, "## x" or "### x"; "" for every other line.
func classifyRegisterHead(line string) string {
	for _, mark := range []string{"## ", "### "} {
		if words, is := strings.CutPrefix(line, mark); is {
			return words
		}
	}
	return ""
}

// classifyRegisterFilled says whether the places hold setup's values and no line of the project's beside them. Core
// drift lets such a line pass and tells the person to refile it; here it is what there is to refile. An empty line says
// nothing and is no line of the project's. In a setup site every line is setup's: ranges are core's sites, and above is
// how many of its lines stand before the text the blocks are of.
func classifyRegisterFilled(blocks []ClassifyBlock, ranges [][2]int, above int) bool {
	said := func(lines []string) []string {
		return slices.DeleteFunc(slices.Clone(lines), func(l string) bool { return l == "" || l == "\r" })
	}
	return classifyTokenExempt(blocks) && !slices.ContainsFunc(blocks, func(b ClassifyBlock) bool {
		b.AFirst += above
		if classifySitedBlock(b, ranges) {
			return false
		}
		b.A, b.B = said(b.A), said(b.B)
		return classifyUnexplained([]ClassifyBlock{b}, nil) != ""
	})
}

// classifyRegisterRead sorts the project's edits of one core file into what an override replaces and what an extension
// adds, and answers with the two files. It registers only when every edit is carried by them: a line of either text it
// cannot place is a refusal that names the line.
func classifyRegisterRead(p classifyRegisterPaths, commit string, core, project []byte, compare func(a, b []byte) ([]ClassifyBlock, error)) (classifyRegisterPlan, error) {
	no := func(outcome, format string, args ...any) (classifyRegisterPlan, error) {
		return classifyRegisterPlan{outcome: outcome, lines: []string{fmt.Sprintf(format, args...)}}, nil
	}
	if bytes.Equal(core, project) {
		return no(ClassifyNoDifference, "the project's copy is the release's")
	}
	for _, t := range [][]byte{core, project} {
		if bytes.IndexByte(t, 0) >= 0 || !utf8.Valid(t) {
			return no(ClassifyNotConserved, "one of the two copies is not text (a NUL, or bytes that are not UTF-8), so its lines cannot be told")
		}
	}
	whole, err := compare(core, project)
	if err != nil {
		return classifyRegisterPlan{}, err
	}
	ranges, _ := classifySiteRanges(p.core, core)
	if classifyRegisterFilled(whole, ranges, 0) {
		return no(ClassifyNoDifference, "the project's copy differs only where setup filled values in")
	}

	var plan classifyRegisterPlan
	var changed, added, filled, unnamed []string
	for _, line := range classifySiteText(project) {
		h := classifyRegisterHead(line)
		if h == "" {
			continue
		}
		mine, ok := SectText(project, h)
		if !ok {
			unnamed = append(unnamed, h)
			continue
		}
		theirs, ok := SectText(core, h)
		if !ok {
			added = append(added, h)
			continue
		}
		// The empty lines that end a section are not part of what it says.
		mine, theirs = append(bytes.TrimRight(mine, "\n"), '\n'), append(bytes.TrimRight(theirs, "\n"), '\n')
		if bytes.Equal(mine, theirs) {
			continue
		}
		blocks, err := compare(theirs, mine)
		if err != nil {
			return classifyRegisterPlan{}, err
		}
		if classifyRegisterFilled(blocks, ranges, classifySpanOf(core, h).first-1) {
			filled = append(filled, h)
		} else {
			changed = append(changed, h)
		}
	}
	for _, say := range []struct {
		what  string
		names []string
	}{
		{"only filled-in setup values, left out", filled},
		{"headings no layer file can name", unnamed},
		{"sections only the project has, for the extension", added},
		{"sections the project changed, for the override", changed},
	} {
		if len(say.names) > 0 {
			plan.lines = append(plan.lines, say.what+": "+base.ShownName(strings.ReplaceAll(strings.Join(say.names, "; "), "\r", "")))
		}
	}
	if len(changed) == 0 {
		plan.outcome = ClassifyNotConserved
		plan.lines = append(plan.lines, "no ## or ### section of the release's is changed, so there is nothing an override can name: put the edit under a heading of the release's, put an added section in an extension, or take it upstream")
		return plan, nil
	}

	anchors, lost := classifyRegisterAnchors(p.target, changed, core)
	plan.override = classifyRegisterOverride(p, commit, anchors, changed, project)
	if len(added) > 0 {
		plan.extension = classifyRegisterExtension(p, added, project)
	}
	if lost == "" {
		lost = classifyRegisterLost(core, project, changed, whole, ranges, string(plan.override)+string(plan.extension))
	}
	if lost != "" {
		return classifyRegisterPlan{outcome: ClassifyNotConserved, lines: append(plan.lines, lost)}, nil
	}
	plan.outcome = ClassifyWouldRegister
	return plan, nil
}

func classifyRegisterShadows(target string, anchors []string) string {
	return target + "#" + strings.Join(anchors, ", "+target+"#")
}

func classifyRegisterOverride(p classifyRegisterPaths, commit string, anchors, changed []string, project []byte) []byte {
	var body []byte
	for _, h := range changed {
		body = append(body, classifyRegisterSection(project, h)...)
	}
	return fmt.Appendf(nil, "---\nshadows: %s\nbase_sha: %s\nreason: TODO — one line: why this consumer changes the core rule. Registered by ai-dlc-update; "+
		"this text was carried as an UNREGISTERED in-place edit of %s (no override entry, no base_sha, and destroyed by the next apply). "+
		"Content is unchanged from what the consumer was already running; only its registration is new.\n---\n\n%s\n",
		classifyRegisterShadows(p.target, anchors), commit, p.core, bytes.TrimRight(body, "\n"))
}

func classifyRegisterExtension(p classifyRegisterPaths, added []string, project []byte) []byte {
	out := fmt.Appendf(nil, "---\nkind: %s\nhooks: %s\nid: %s\nreason: TODO — one line: why this consumer ADDS these sections. Written by ai-dlc-update; "+
		"core defines no heading for them, so they are additive and cannot be an override (an override anchors to a core heading; "+
		"one that resolves to nothing is drift detection that is silently dead).\n---\n\n", p.kind, p.target, p.id)
	for _, h := range added {
		out = append(out, classifyRegisterSection(project, h)...)
	}
	return out
}

// classifyRegisterSection is a section and an empty line.
func classifyRegisterSection(text []byte, heading string) []byte {
	s, _ := SectText(text, heading)
	return append(append(bytes.TrimSuffix(slices.Clone(s), []byte("\n")), '\n'), '\n')
}

// classifyRegisterAnchors is the name each section is written under: its heading, or, as a comma ends an anchor, the
// words before the first one. The written names are read back as the layer readers do; each must name this file and
// lead to the section it was made for. lost is why one does not.
func classifyRegisterAnchors(target string, changed []string, core []byte) (anchors []string, lost string) {
	for _, h := range changed {
		words, _, _ := strings.Cut(h, ",")
		anchors = append(anchors, words)
	}
	parts := classifyLayerParts(classifyRegisterShadows(target, anchors))
	for i, h := range changed {
		if len(parts) != len(changed) || parts[i].File != target || strings.Contains(anchors[i], "\t") ||
			classifySpanOf(core, classifyLayerSought(parts[i].Anchor)) != classifySpanOf(core, h) {
			return anchors, fmt.Sprintf("the heading %q cannot be written as an anchor: a comma or a tab ends an anchor, a backslash takes the character after it along, and the words before it do not lead to this section. Give the section a plain heading, or take the edit upstream.", h)
		}
	}
	return anchors, ""
}

// classifyRegisterLost is the first line of an edit that neither written text carries, in words, or "". The release's
// copy comes back over the project's, so every line of the project's that differs must stand in what was written, and
// every line of the release's the project took away must stand in a section the override replaces. A line of such a
// section the project kept must be carried too: the override's text stands for the whole section.
func classifyRegisterLost(core, project []byte, changed []string, blocks []ClassifyBlock, ranges [][2]int, written string) string {
	const way = "Move the edit into a ## or ### section whose heading no other holds, or take it upstream."
	theirs, mine := classifySiteText(core), classifySiteText(project)
	var replaced []classifySpan
	for _, h := range changed {
		replaced = append(replaced, classifySpanOf(core, h))
	}
	carried := classifyRegisterCarried(mine, written)
	in := func(spans []classifySpan, n int) bool {
		return slices.ContainsFunc(spans, func(s classifySpan) bool { return s.holds(n) })
	}
	blank := func(l string) bool { return l == "" || l == "\r" }

	kept := func(from, to, shift int) string {
		for n := from; n < to; n++ {
			if in(replaced, n) && !in(carried, n+shift) && !blank(theirs[n-1]) {
				return fmt.Sprintf("line %d of the release's (%s) lies in a section the override would replace, and the project's copy of it is carried by nothing that would be written. %s",
					n, classifySiteShort(theirs[n-1]), way)
			}
		}
		return ""
	}
	at, shift := 1, 0
	for _, b := range blocks {
		first, next := b.AFirst, b.AFirst+len(b.A)
		if len(b.A) == 0 {
			first, next = first+1, first+1
		}
		if lost := kept(at, first, shift); lost != "" {
			return lost
		}
		if len(b.B) == 0 {
			shift = b.BFirst + 1 - next
		} else {
			shift = b.BFirst + len(b.B) - next
		}
		at = next
		held := slices.ContainsFunc(replaced, func(s classifySpan) bool { return s.first < next && first <= s.last })
		if classifyRegisterFilled([]ClassifyBlock{b}, ranges, 0) && !held {
			continue
		}
		for i, line := range b.A {
			if n := first + i; !in(replaced, n) {
				if level, _ := sectHeading(line); level > 0 {
					return fmt.Sprintf("the project took away the heading %q (line %d of the release's). An override can only replace a heading it names. "+
						"Keep the heading with a text that says it is retired here and why.", line, n)
				}
				return fmt.Sprintf("line %d of the release's (%s) was changed or taken away, and no section the override would replace holds it. %s", n, classifySiteShort(line), way)
			}
		}
		for i, line := range b.B {
			if n := b.BFirst + i; !blank(line) && !in(carried, n) {
				return fmt.Sprintf("line %d of the project's (%s) is carried by nothing that would be written. %s", n, classifySiteShort(line), way)
			}
		}
	}
	return kept(at, len(theirs)+1, shift)
}

// classifyRegisterCarried is the sections of the project's copy, by their place, whose whole text stands in what was
// written, line for line.
func classifyRegisterCarried(mine []string, written string) (spans []classifySpan) {
	levels := make([]int, len(mine))
	for i, l := range mine {
		levels[i], _ = sectHeading(l)
	}
	for i, l := range mine {
		if classifyRegisterHead(l) == "" {
			continue
		}
		last := i + 1
		for last < len(mine) && (levels[last] == 0 || levels[last] > levels[i]) {
			last++
		}
		end := last
		for end > i+1 && (mine[end-1] == "" || mine[end-1] == "\r") {
			end--
		}
		if strings.Contains("\n"+written, "\n"+strings.Join(mine[i:end], "\n")+"\n") {
			spans = append(spans, classifySpan{i + 1, last})
		}
	}
	slices.SortFunc(spans, func(a, b classifySpan) int { return cmp.Compare(a.first, b.first) })
	return spans
}
