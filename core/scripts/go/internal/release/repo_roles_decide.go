package release

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

const (
	repoReviewerFile = repoRolesDir + "/code-reviewer" + repoMD
	repoQAFile       = repoRolesDir + "/qa" + repoMD
	repoRouteFile    = "core/scripts/go/internal/shard/part_diff_route_decide.go"
	repoProvSchema   = "core/schemas/provenance-block.json"
)

// repoPassage is a passage that role files carry word for word. It starts at the line that opens with Opener, has
// a blank line above it and stands in no code fence. It ends before the next blank line; where Last is set, at
// that line; for a section, before the next `## ` heading.
type repoPassage struct {
	Rule, What, Opener, Last string
	Section                  bool
	Roles                    []string // the roles that carry it; nil for every role
	After                    string   // what the paragraph directly above opens with
	First, Final             string   // its whole first line, where that is more than Opener, and its whole last one
}

// The openers are written in parts, so that this file is no copy of one.
const (
	repoAdvisorOpener  = "**Consult the `advisor` tool " + "when it is available.**"
	repoReadOnlyOpener = "**Verify with one read-only command " + "per Bash call.**"
)

const repoSeatWords = "As a party" + " seat"

func repoPassages() []repoPassage {
	return []repoPassage{
		{Rule: "I108", What: "the derived-fence passage", Opener: "**Write it in a `derived` fence, " + "which is what makes it checkable:**",
			Last: "in the sentence beside " + "the block.", Roles: []string{"analyst", "architect", "pm", "sm", "tea"}},
		{Rule: "I121", What: "the paragraph on one read-only command", Opener: repoReadOnlyOpener,
			First: repoReadOnlyOpener + " A check that reads the tree to confirm a",
			Final: "no command-prefix allow rule and can stop an unattended sprint until a human approves it."},
		{Rule: "I122", What: "the advisor paragraph", Opener: repoAdvisorOpener,
			First: repoAdvisorOpener + " If an `advisor` tool is available to you,",
			Final: "switching silently. If the tool is absent or returns an error, continue without it."},
		{Rule: "I123", What: "the paragraph on writing in chunks", Opener: "**Write your deliverable in chunks and iteratively, " + "never in one write at the end.**",
			After: repoAdvisorOpener},
		{Rule: "I124", What: "the party-seat section", Opener: "## " + repoSeatWords + " — write early, close with one marker", Section: true,
			Roles: []string{"architect", "dev", "pm", "tea"}},
	}
}

// in says whether a line holds the passage's opener: anywhere in it, or for a section as a heading of any level.
func (p repoPassage) in(l string) bool {
	if !p.Section {
		return strings.Contains(l, p.Opener)
	}
	words := strings.TrimLeft(l, "#")
	return words != l && strings.HasPrefix(base.TrimSpaceC(words), repoSeatWords)
}

// repoFenced says for each line whether it stands in a code fence. A fence line is up to three spaces and three
// backticks or tildes.
func repoFenced(lines []string) []bool {
	out, in := make([]bool, len(lines)), false
	for i, l := range lines {
		mark := strings.TrimLeft(l, " ")
		if len(l)-len(mark) <= 3 && (strings.HasPrefix(mark, "```") || strings.HasPrefix(mark, "~~~")) {
			in = !in
		}
		out[i] = in
	}
	return out
}

// cut is the passage as a file carries it, and its line. why says what keeps it from being carried once and whole.
func (p repoPassage) cut(text string) (block string, line int, why string) {
	lines := repoLines(text)
	fenced := repoFenced(lines)
	at := -1
	for i, l := range lines {
		if !p.in(l) {
			continue
		}
		if at >= 0 {
			return "", i + 1, "carries it, or its opening words, a second time"
		}
		at = i
	}
	switch {
	case at < 0:
		return "", 0, "does not carry it"
	case !strings.HasPrefix(lines[at], p.Opener) || at > 0 && lines[at-1] != "":
		return "", at + 1, "does not open it as a paragraph of its own"
	case fenced[at]:
		return "", at + 1, "carries it inside a code fence"
	}
	first := p.First
	if p.Last != "" || p.Section {
		first = p.Opener
	}
	if first != "" && lines[at] != first {
		return "", at + 1, fmt.Sprintf("does not open it with the line %q", first)
	}
	if p.After != "" {
		top := at - 1
		for top > 0 && lines[top-1] != "" {
			top--
		}
		if top < 0 || !strings.HasPrefix(lines[top], p.After) {
			return "", at + 1, "does not carry it directly after the advisor paragraph"
		}
	}
	end := at + 1
	for end < len(lines) {
		if p.Section && strings.HasPrefix(lines[end], "## ") && !fenced[end] || !p.Section && p.Last == "" && lines[end] == "" {
			break
		}
		end++
		if p.Last != "" && lines[end-1] == p.Last {
			return strings.Join(lines[at:end], "\n"), at + 1, ""
		}
	}
	switch {
	case p.Last != "":
		return "", at + 1, "does not carry its last line"
	case p.Final != "" && lines[end-1] != p.Final:
		return "", end, fmt.Sprintf("does not end it with the line %q", p.Final)
	}
	return strings.Join(lines[at:end], "\n"), at + 1, ""
}

// repoCarriedAlike holds the role files to one copy each of a passage, byte for byte the one most of them carry.
// With no most, it is the copy of the first of them.
func repoCarriedAlike(p repoPassage, roles []repoFile) (out []base.Finding) {
	type copied struct {
		path, block string
		line        int
	}
	var copies []copied
	count, most := map[string]int{}, ""
	for _, f := range roles {
		if p.Roles != nil && !slices.Contains(p.Roles, repoRoleName(f.Path)) {
			continue
		}
		block, line, why := p.cut(f.Text)
		if why != "" {
			out = append(out, repoFind(p.Rule, f.Path, line, "%s: the file %s", p.What, why))
			continue
		}
		copies = append(copies, copied{f.Path, block, line})
		count[block]++
	}
	for _, c := range copies {
		if count[c.block] > count[most] {
			most = c.block
		}
	}
	for _, c := range copies {
		if c.block != most {
			out = append(out, repoFind(p.Rule, c.path, c.line, "%s differs from the copy that %d other role files carry", p.What, count[most]))
		}
	}
	for _, r := range p.Roles {
		if !slices.ContainsFunc(roles, func(f repoFile) bool { return repoRoleName(f.Path) == r }) {
			out = append(out, repoFind(p.Rule, repoRolesDir+"/"+r+repoMD, 0, "%s: the role file that carries it is not there", p.What))
		}
	}
	return out
}

func repoRoleName(path string) string {
	return strings.TrimSuffix(strings.TrimPrefix(path, repoRolesDir+"/"), repoMD)
}

// repoIsRole says whether a path is a role file: one that stands directly in the role directory.
func repoIsRole(path string) bool {
	name, ok := strings.CutPrefix(path, repoRolesDir+"/")
	return ok && strings.HasSuffix(name, repoMD) && !strings.Contains(name, "/")
}

// repoCopied finds a passage's opening words in a file that does not carry the passage. data is any bytes.
func repoCopied(p repoPassage, path string, data []byte) (out []base.Finding) {
	if repoIsRole(path) && (p.Roles == nil || slices.Contains(p.Roles, repoRoleName(path))) {
		return nil
	}
	for i, l := range strings.Split(string(data), "\n") {
		if p.in(l) {
			out = append(out, repoFind(p.Rule, path, i+1, "a copy of %s, which stands in its role files and nowhere else", p.What))
		}
	}
	return out
}

// repoCheckSpan is the lines of one numbered check of the gate file, from its heading to the next one of its
// level, and the line of the heading; 0 when there is no such check.
func repoCheckSpan(gate, number string) (lines []string, first int) {
	for i, l := range repoLines(gate) {
		switch n, words := repoHeading(l); {
		case first > 0 && n == 3:
			return lines, first
		case first > 0:
			lines = append(lines, l)
		case n == 3 && strings.HasPrefix(words, number+". "):
			first = i + 1
		}
	}
	return lines, first
}

// A word of capitals in two parts or more, as a verdict or a stamped state is written.
var repoCompound = regexp.MustCompile(`\b[A-Z]+(?:[-_][A-Z]+)+\b`)

// repoVerdictJoin holds Check 1's two verdict bullets to the sets that the code-review and QA role files give,
// each to its own, and its other text to words that one of the sets or an enum of a schema holds.
func repoVerdictJoin(gate, reviewer, qa string, enums []string) (out []base.Finding) {
	span, first := repoCheckSpan(gate, "1")
	if first == 0 {
		return []base.Finding{repoFind("I112", repoGateFile, 0, "has no `### 1. ` heading, so no line says which verdicts pass")}
	}
	known := slices.Clone(enums)
	for _, o := range []struct{ path, bullet, text string }{
		{repoReviewerFile, "- **Code-review verdict values (", reviewer},
		{repoQAFile, "- **QA verdict values (", qa},
	} {
		own := repoVerdicts(o.text)
		if len(own) == 0 {
			out = append(out, repoFind("I112", o.path, 0, "gives no set of verdicts under `## Verdict`"))
			continue
		}
		known = append(known, own...)
		var said []string
		line := 0
		for i, l := range span {
			if !strings.HasPrefix(l, o.bullet) {
				continue
			}
			if line > 0 {
				out = append(out, repoFind("I112", repoGateFile, first+1+i, "a second bullet opens with `%s`", o.bullet))
				continue
			}
			line = first + 1 + i
			for j, w := range strings.Split(l, "`") {
				if j%2 == 1 && renderWord(w, "_", true) {
					said = append(said, w)
				}
			}
		}
		if line == 0 {
			line = first
		}
		if d := repoSetLess(own, said); len(d) > 0 {
			out = append(out, repoFind("I112", repoGateFile, line, "Check 1's bullet `%s` does not name %v, which %s gives", o.bullet, d, o.path))
		}
		if d := repoSetLess(said, own); len(d) > 0 {
			out = append(out, repoFind("I112", repoGateFile, line, "Check 1's bullet `%s` names %v, which %s does not give", o.bullet, d, o.path))
		}
	}
	for i, l := range span {
		if strings.HasPrefix(base.TrimSpaceC(l), "<!--") {
			continue
		}
		for _, w := range repoSetLess(repoCompound.FindAllString(l, -1), known) {
			out = append(out, repoFind("I112", repoGateFile, first+1+i, "Check 1 writes %s, which is no verdict and no member of a schema's enum", w))
		}
	}
	return out
}

// repoClassJoin holds the QA role's finding classes, and the classes a record-only re-review closes, to the
// classes of the code-review role.
func repoClassJoin(reviewer, qa string, route []string) (out []base.Finding) {
	own, theirs := repoClasses(reviewer), repoClasses(qa)
	if len(own) == 0 {
		return []base.Finding{repoFind("I129", repoReviewerFile, 0, "gives no set of finding classes on a `Class: ` line")}
	}
	if missing, extra := repoSetLess(own, theirs), repoSetLess(theirs, own); len(missing)+len(extra) > 0 {
		out = append(out, repoFind("I129", repoQAFile, 0, "its finding classes lack %v and add %v beside those of %s", missing, extra, repoReviewerFile))
	}
	if d := repoSetLess(route, own); len(d) > 0 || len(route) == 0 {
		out = append(out, repoFind("I129", repoRouteFile, 0, "a record-only re-review closes the classes %v; %v is no class that %s gives", route, d, repoReviewerFile))
	}
	return out
}

var repoTicked = regexp.MustCompile("`([a-z-]+)`")

// repoStepName is a step file's name without its directory and its ending.
func repoStepName(path string) string {
	return strings.TrimSuffix(strings.TrimPrefix(path, repoStepsDir+"/"), repoMD)
}

// repoCycleScope holds three sets to one: the steps that dispatch an adversarial review, those of them that name
// the repair dispatch, and the steps that Check 24's scope names. A file whose name opens with `_` is no step.
func repoCycleScope(gate string, steps []repoFile, intensities []string) (out []base.Finding, err error) {
	const phrase = "Adversarial %s dispatch"
	var names, review []string
	repair := map[string]bool{}
	path := map[string]string{}
	for _, f := range steps {
		n := repoStepName(f.Path)
		if strings.HasPrefix(n, "_") {
			continue
		}
		names, path[n] = append(names, n), f.Path
		for _, p := range repoBodyParas(f.Text) {
			if strings.Contains(p.Flat, fmt.Sprintf(phrase, "review")) && !slices.Contains(review, n) {
				review = append(review, n)
			}
			repair[n] = repair[n] || strings.Contains(p.Flat, fmt.Sprintf(phrase, "repair"))
		}
	}
	if len(review) == 0 {
		return nil, fmt.Errorf("no file under %s dispatches an adversarial review: there is nothing to hold Check 24 to", repoStepsDir)
	}
	span, first := repoCheckSpan(gate, "24")
	var scope []string
	line := first
	for _, p := range repoBodyParas(strings.Join(span, "\n")) {
		if _, list, ok := strings.Cut(p.Flat, "Those steps are:"); ok {
			line = first + p.Line
			for _, m := range repoTicked.FindAllStringSubmatch(list, -1) {
				if !slices.Contains(intensities, m[1]) {
					scope = append(scope, m[1])
				}
			}
			break
		}
	}
	for _, n := range repoSetLess(review, scope) {
		out = append(out, repoFind("I11", path[n], 0, "dispatches an adversarial review, and Check 24's scope does not name it: no gate reads its verdict"))
	}
	for _, n := range repoSetLess(scope, review) {
		out = append(out, repoFind("I11", repoGateFile, line, "Check 24's scope names %s, which is no step that dispatches an adversarial review", n))
	}
	for _, n := range review {
		if !repair[n] {
			out = append(out, repoFind("I11", path[n], 0, "dispatches an adversarial review and never names the adversarial repair dispatch"))
		}
	}
	return out, nil
}

var (
	repoSkillPin = regexp.MustCompile("--require-skill `?([A-Za-z0-9._-]*[A-Za-z0-9])")
	repoArmHint  = regexp.MustCompile(`^- \*\*[^(]*\(([^)]*)\)`)
)

// repoSkillPins holds each `bmad-` skill that an arm of Check 17 requires to the step the arm names in brackets:
// the step's file names that skill, or another name of the same evaluation. renamed is the old name of each pair
// and the new one.
func repoSkillPins(gate string, steps []repoFile, renamed map[string]string) (out []base.Finding, err error) {
	span, first := repoCheckSpan(gate, "17")
	type arm struct {
		line int
		text string
	}
	var arms []arm
	for i, l := range span {
		if strings.HasPrefix(l, "- **") {
			arms = append(arms, arm{first + 1 + i, l})
		} else if len(arms) > 0 {
			arms[len(arms)-1].text += "\n" + l
		}
	}
	pins := 0
	for _, a := range arms {
		flat := strings.Join(strings.FieldsFunc(a.text, base.IsSpaceEither), " ")
		hint := ""
		if m := repoArmHint.FindStringSubmatch(flat); m != nil {
			hint = m[1]
		}
		var step repoFile
		for _, f := range steps {
			if strings.Contains(hint, repoStepName(f.Path)) && len(f.Path) > len(step.Path) {
				step = f
			}
		}
		var wanted []string
		for _, m := range repoSkillPin.FindAllStringSubmatch(flat, -1) {
			if strings.HasPrefix(m[1], "bmad-") {
				wanted = append(wanted, m[1])
			}
		}
		pins += len(wanted)
		for _, skill := range repoSetLess(wanted, nil) {
			named := repoNames(step.Text, skill)
			for old, now := range renamed {
				named = named || old == skill && repoNames(step.Text, now) || now == skill && repoNames(step.Text, old)
			}
			if !named {
				out = append(out, repoFind("I32", repoGateFile, a.line, "an arm of Check 17 requires %s, and the step file that its brackets (%s) name, %q, never names it", skill, hint, step.Path))
			}
		}
	}
	if pins == 0 {
		return nil, fmt.Errorf("Check 17 of %s requires no `bmad-` skill: there is nothing to judge", repoGateFile)
	}
	return out, nil
}

// repoRenamed is the renamed evaluations of the provenance schema: old name to new.
func repoRenamed(schema string) (map[string]string, error) {
	doc, err := renderJSON(schema)
	if err != nil {
		return nil, fmt.Errorf("%s cannot be read: %w", repoProvSchema, err)
	}
	table, _ := doc.get("superseded_skills")
	out := map[string]string{}
	for i, k := range table.Keys {
		if v := table.Vals[i]; v.Kind == 's' {
			out[k] = v.Text
		}
	}
	return out, nil
}
