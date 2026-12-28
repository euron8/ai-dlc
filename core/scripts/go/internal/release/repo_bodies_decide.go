package release

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
)

const (
	repoProcFile  = repoStepsDir + "/_gate-procedures" + repoMD
	repoBodiesDir = repoSkillDir + "/rule-bodies"
	repoRule8File = repoBodiesDir + "/rule-8" + repoMD
	repoMapFile   = repoSkillDir + "/enforcement-map.yaml"
)

// repoBodyPara is a run of lines with no blank one among them, as one line with single spaces, and where it starts.
type repoBodyPara struct {
	Line int
	Flat string
}

func repoBodyParas(text string) (out []repoBodyPara) {
	open := false
	for i, l := range repoLines(text) {
		flat := strings.Join(strings.FieldsFunc(l, base.IsSpaceEither), " ")
		switch {
		case flat == "":
			open = false
		case open:
			out[len(out)-1].Flat += " " + flat
		default:
			open = true
			out = append(out, repoBodyPara{Line: i + 1, Flat: flat})
		}
	}
	return out
}

// repoFlow is a text as one line with single spaces, and the line of the text that a place in it comes from.
func repoFlow(text string) (flat string, line func(at int) int) {
	var b strings.Builder
	var ends []int
	for _, l := range repoLines(text) {
		for _, w := range strings.FieldsFunc(l, base.IsSpaceEither) {
			b.WriteString(w + " ")
		}
		ends = append(ends, b.Len())
	}
	return b.String(), func(at int) int {
		return 1 + slices.IndexFunc(ends, func(end int) bool { return at < end })
	}
}

// repoSetLess is the words of a that b does not hold, sorted, each once.
func repoSetLess(a, b []string) (out []string) {
	for _, w := range a {
		if !slices.Contains(b, w) {
			out = append(out, w)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// repoCiteGap is how many spaces and marks may stand between the file's name and a phrase that cites a heading.
// A name past more of them must still be right, and makes no heading cited.
const repoCiteGap = 6

// A citation is an emphasised phrase that stands directly after the procedure file's name, or before it as
// `<phrase> sub-routine (<file>`.
var repoCitations = func() []*regexp.Regexp {
	const phrase = `(?:\\?"([^"\\]{3,60})\\?"|\*\*([^*]{3,60})\*\*|\*([^*]{3,60})\*)`
	const file = `_gate-procedures\.md`
	return []*regexp.Regexp{
		regexp.MustCompile(file + "`?" + `([\s,.—\-§]*)` + phrase),
		regexp.MustCompile(`()` + phrase + ` sub-routines? ?\(` + "`?" + file),
	}
}()

// repoProcedures joins the citations of a gate procedure to the headings of the procedure file, both ways. A
// heading answers a citation when it contains the cited phrase.
func repoProcedures(procedures string, files []repoFile) (out []base.Finding, err error) {
	type heading struct {
		line  int
		words string
		cited bool
	}
	var heads []heading
	for i, l := range repoLines(procedures) {
		if n, words := repoHeading(l); n == 2 {
			heads = append(heads, heading{line: i + 1, words: words})
		}
	}
	if len(heads) == 0 {
		return nil, fmt.Errorf("%s has no procedure heading", repoProcFile)
	}
	for _, f := range files {
		flat, line := repoFlow(f.Text)
		for _, re := range repoCitations {
			for _, at := range re.FindAllStringSubmatchIndex(flat, -1) {
				name, found := "", false
				for i := 4; i < len(at); i += 2 {
					if at[i] >= 0 {
						name = base.TrimSpaceC(flat[at[i]:at[i+1]])
					}
				}
				for i := range heads {
					if strings.Contains(heads[i].words, name) {
						found = true
						heads[i].cited = heads[i].cited || utf8.RuneCountInString(flat[at[2]:at[3]]) <= repoCiteGap
					}
				}
				if !found {
					out = append(out, repoFind("I89", f.Path, line(at[0]), "cites the gate procedure %q, and no `## ` heading of %s holds that name", name, repoProcFile))
				}
			}
		}
	}
	for _, h := range heads {
		if !h.cited {
			out = append(out, repoFind("I89", repoProcFile, h.line, "no step, skill or role file cites the procedure %q by name", h.words))
		}
	}
	return out, nil
}

// repoBodyPointers holds each rule body to exactly one pointer sentence of the skill.
func repoBodyPointers(skill string, bodies []repoFile) (out []base.Finding) {
	named := checks.RepoRuleBodyPointers([]byte(skill))
	for _, b := range bodies {
		n := 0
		for _, p := range named {
			if repoBodiesDir+"/"+p == b.Path {
				n++
			}
		}
		if n != 1 {
			out = append(out, repoFind("I130", b.Path, 0, "%d READ AND FOLLOW pointers of %s name this rule body, not exactly one", n, repoSkillFile))
		}
	}
	return out
}

const repoIntensityHead = "| Intensity | Trigger"

// repoIntensityRow says whether a line is a table row whose first cell opens with one of the names in backticks.
func repoIntensityRow(l string, names []string) bool {
	return slices.ContainsFunc(names, func(n string) bool { return strings.HasPrefix(l, "| `"+n+"`") })
}

// repoIntensityTable is the first intensity table of a text, and the line of anything after it that opens a
// second one or is a row of one; 0 for none.
func repoIntensityTable(text string, names []string) (table []string, extra int) {
	in := false
	for i, l := range repoLines(text) {
		if in && strings.HasPrefix(l, "|") {
			table = append(table, l)
			continue
		}
		in = false
		head := strings.HasPrefix(l, repoIntensityHead)
		if head && table == nil {
			in, table = true, []string{l}
		} else if extra == 0 && (head || repoIntensityRow(l, names)) {
			extra = i + 1
		}
	}
	return table, extra
}

var (
	repoIntensityRun    = regexp.MustCompile("`?[a-z-]+`?(?: ?\\| ?`?[a-z-]+`?)+")
	repoIntensityBullet = regexp.MustCompile("- `([a-z-]+)`")
	repoIntensityTo     = regexp.MustCompile("\\bto `([a-z-]+)`")
	repoEvaluations     = []string{"Party Mode", "Advanced Elicitation", "Adversarial Review"}
)

// repoRevisers is the files that carry the sentence on revising an intensity upward.
func repoRevisers() []string {
	return []string{repoRule8File, repoStepsDir + "/route-fresh-start" + repoMD, repoStepsDir + "/stories-test-strategy" + repoMD}
}

// repoIntensities holds the skill, the rule bodies and the steps to the one intensity table of the skill: its
// copy in Rule 8's body, every enumeration of the set, and no other statement of what an intensity requires.
func repoIntensities(skill, rule8 string, others []repoFile) (out []base.Finding) {
	names := renderOnce(slices.Sorted(slices.Values(renderIntensities(skill))))
	if len(names) < 2 {
		return []base.Finding{repoFind("I80", repoSkillFile, 0, "holds no intensity table with two names or more, so there is no set to hold a reader to")}
	}
	owner, extra := repoIntensityTable(skill, names)
	if extra > 0 {
		out = append(out, repoFind("I131", repoSkillFile, extra, "a second intensity table, or a row of one, stands after the first"))
	}
	own, extra := repoIntensityTable(rule8, names)
	switch {
	case !slices.Equal(owner, own):
		out = append(out, repoFind("I131", repoRule8File, 0, "its intensity table is not byte-identical to the one in %s", repoSkillFile))
	case extra > 0:
		out = append(out, repoFind("I131", repoRule8File, extra, "a second intensity table, or a row of one, stands after the first"))
	}
	carries := map[string]bool{}
	for _, f := range append([]repoFile{{repoSkillFile, skill}, {repoRule8File, rule8}}, others...) {
		out = append(out, repoMinimums(f, names)...)
		for _, p := range repoBodyParas(f.Text) {
			if !strings.HasPrefix(p.Flat, "|") {
				out = append(out, repoEnumeration(f.Path, p, names)...)
			}
			if !strings.Contains(p.Flat, "revised upward: to") {
				continue
			}
			for _, m := range repoIntensityTo.FindAllStringSubmatch(p.Flat, -1) {
				carries[f.Path] = true
				if !slices.Contains(names, m[1]) {
					out = append(out, repoFind("I80", f.Path, p.Line, "revises an intensity to `%s`, which is no row of the table", m[1]))
				}
			}
		}
	}
	for _, p := range repoRevisers() {
		if !carries[p] {
			out = append(out, repoFind("I80", p, 0, "does not carry the sentence that says to what an intensity is `revised upward: to`"))
		}
	}
	return out
}

// repoMinimums finds a line that says again what an intensity requires. The rows of the two tables that I131
// binds are its own.
func repoMinimums(f repoFile, names []string) (out []base.Finding) {
	bound := f.Path == repoSkillFile || f.Path == repoRule8File
	for i, l := range repoLines(f.Text) {
		if bound && strings.HasPrefix(l, "|") {
			continue
		}
		says := repoIntensityRow(l, names)
		for _, cell := range strings.Split(l, "|") {
			for _, n := range names {
				_, after, _ := strings.Cut(cell, "`"+n+"`")
				says = says || slices.ContainsFunc(repoEvaluations, func(e string) bool { return strings.Contains(after, e) })
			}
		}
		if says {
			out = append(out, repoFind("I19", f.Path, i+1, "states what an intensity requires; the table in %s is the only statement", repoSkillFile))
		}
	}
	return out
}

// repoEnumeration holds a paragraph that lists two intensities or more, joined by bars or as bullets, to the
// whole set. A list joined by bars holds nothing else either.
func repoEnumeration(path string, p repoBodyPara, names []string) (out []base.Finding) {
	var run, bullets []string
	for _, r := range repoIntensityRun.FindAllString(p.Flat, -1) {
		words := strings.FieldsFunc(r, func(c rune) bool { return c == ' ' || c == '|' || c == '`' })
		if len(names)-len(repoSetLess(names, words)) >= 2 {
			run = append(run, words...)
		}
	}
	for _, m := range repoIntensityBullet.FindAllStringSubmatch(p.Flat, -1) {
		bullets = append(bullets, m[1])
	}
	missing, extra := repoSetLess(names, run), repoSetLess(run, names)
	if len(run) > 0 && len(missing)+len(extra) > 0 {
		out = append(out, repoFind("I80", path, p.Line, "lists the intensities without %v and with %v beside them", missing, extra))
	}
	if missing := repoSetLess(names, bullets); len(names)-len(missing) >= 2 && len(missing) > 0 {
		out = append(out, repoFind("I80", path, p.Line, "lists the intensities as bullets without %v", missing))
	}
	return out
}

const repoCarrierMark = "**Carrier:**"

// repoSkillRule is a rule of the skill: its number, the line of its heading, its lines without the carrier line, and
// what its carrier lines say.
type repoSkillRule struct {
	Number   string
	Line     int
	Body     []string
	Carriers []string
	Fenced   int  // carrier lines inside a code fence
	Twice    bool // an earlier rule has the same number
}

// repoRulesBelow is the rules whose heading line does not end at or before the cut, in bytes. A rule ends at the
// next rule, or at a `## ` heading outside a code fence.
func repoRulesBelow(skill string, cut int) (out []repoSkillRule, err error) {
	off, resident, open, fence := 0, 0, false, false
	seen := map[string]bool{}
	for i, l := range repoLines(skill) {
		off += len(l) + 1
		if rest, ok := strings.CutPrefix(l, "### Rule "); ok && rest != "" && base.IsDigitC(rest[0]) {
			number, _, _ := strings.Cut(rest, " ")
			open, fence = off > cut, false
			if open {
				out = append(out, repoSkillRule{Number: number, Line: i + 1, Twice: seen[number]})
			} else {
				resident++
			}
			seen[number] = true
			continue
		}
		switch {
		case strings.HasPrefix(l, "```"):
			fence = !fence
		case !fence && strings.HasPrefix(l, "## "):
			open = false
		}
		if !open {
			continue
		}
		r := &out[len(out)-1]
		says, ok := strings.CutPrefix(l, repoCarrierMark)
		if ok && !fence {
			r.Carriers = append(r.Carriers, strings.TrimFunc(says, base.IsSpaceEither))
			continue
		}
		if ok {
			r.Fenced++
		}
		r.Body = append(r.Body, l)
	}
	if resident == 0 || len(out) == 0 {
		return nil, fmt.Errorf("%s has %d rules above the re-attach cut of %d bytes and %d below it: there is nothing to judge", repoSkillFile, resident, cut, len(out))
	}
	return out, nil
}

// repoCarried is a rule whose carrier is a file of ours, by that file's path from the root.
type repoCarried struct {
	Rule repoSkillRule
	Path string
}

// repoCarriers holds each rule to one carrier line that names a check of the map, a file of ours by its installed
// path, or `none -- <why>`. In backticks one of our Go programs may stand before the words of a verb, which are not
// judged here. installed is the files of ours, by installed path.
func repoCarriers(rules []repoSkillRule, mapText string, installed map[string]string) (files []repoCarried, out []base.Finding) {
	ids := repoLines(mapText)
	for _, r := range rules {
		bad := func(format string, a ...any) {
			out = append(out, repoFind("I79", repoSkillFile, r.Line, "Rule %s is below the re-attach cut and %s", r.Number, fmt.Sprintf(format, a...)))
		}
		if r.Twice {
			bad("has the number of an earlier rule")
		}
		if len(r.Carriers) != 1 || r.Fenced > 0 {
			bad("has %d `%s` lines and %d more in a code fence, not one and none", len(r.Carriers), repoCarrierMark, r.Fenced)
			continue
		}
		says := r.Carriers[0]
		if why, ok := strings.CutPrefix(says, "none"); ok {
			why, ok = strings.CutPrefix(strings.TrimLeftFunc(why, base.IsSpaceEither), "--")
			if !ok || strings.TrimFunc(why, base.IsSpaceEither) == "" {
				bad("says it has no carrier and not why: write `none -- <why>`")
			}
			continue
		}
		target, _, _ := strings.Cut(strings.TrimPrefix(says, "`"), "`")
		if id, ok := strings.CutPrefix(target, "Check "); ok {
			if !slices.Contains(ids, "  - id: "+id) && !slices.Contains(ids, `  - id: "`+id+`"`) {
				bad("names the carrier %q, which is no id of %s", target, repoMapFile)
			}
			continue
		}
		file := target
		if strings.Count(says, "`") > 1 && says[0] == '`' && strings.HasPrefix(target, "scripts/ai-dlc/go/ai-dlc") {
			file, _, _ = strings.Cut(target, " ")
		}
		if path, ok := installed[file]; ok {
			files = append(files, repoCarried{r, path})
		} else {
			bad("names the carrier %q, which is neither `Check <id>` nor the installed path of a file under core/", target)
		}
	}
	return files, out
}

// repoStamp is a rule's text and the text of the rule file that carries it, each as its sha256, as they stood
// when a reader last held one against the other.
type repoStamp struct{ Body, Carrier string }

// repoStamps is that record, by rule. The carrier says the rule again in fewer words, so when either moves the
// two are read again and the finding's new values are written here.
var repoStamps = map[string]repoStamp{
	"23": {"1b511dc62a6376d4ab9b55168bcfca03351328b15396e9b07361766e2ed1cf20", "feb23031cbb755541f275a5c24662adacb4406ce485bcdc57b168736ecb42c5c"},
}

// repoRuleText is the bytes of a rule that its stamp is taken over: its lines in the skill without the heading and
// the carrier line, then its rule body, each without the line ends after its last line, and one line end.
func repoRuleText(r repoSkillRule, body string) string {
	s := strings.TrimRight(strings.Join(r.Body, "\n"), "\n")
	if body != "" {
		s += "\n" + strings.TrimRight(body, "\n")
	}
	return s + "\n"
}

// repoStamped is a rule that a rule file carries, with the live stamp of the two.
type repoStamped struct {
	repoCarried
	Live repoStamp
}

func repoStampOf(r repoSkillRule, body string, carrier []byte) repoStamp {
	return repoStamp{fmt.Sprintf("%x", sha256.Sum256([]byte(repoRuleText(r, body)))), fmt.Sprintf("%x", sha256.Sum256(carrier))}
}

// repoStampFindings holds the rules that a rule file carries to the record, both ways.
func repoStampFindings(rules []repoStamped, record map[string]repoStamp) (out []base.Finding) {
	carried := map[string]bool{}
	for _, r := range rules {
		n := r.Rule.Number
		carried[n] = true
		was, ok := record[n]
		moved := ""
		switch {
		case !ok:
			moved = "no recorded stamp binds the two"
		case was.Body != r.Live.Body && was.Carrier != r.Live.Carrier:
			moved = "the rule's text and the carrier have both moved since they were recorded"
		case was.Body != r.Live.Body:
			moved = "the rule's text has moved since it was recorded, and the carrier has not"
		case was.Carrier != r.Live.Carrier:
			moved = "the carrier has moved since it was recorded, and the rule's text has not"
		default:
			continue
		}
		out = append(out, repoFind("I79", repoSkillFile, r.Rule.Line, "Rule %s is carried by %s, and %s: read one against the other, then record %q: {%q, %q}",
			n, r.Path, moved, n, r.Live.Body, r.Live.Carrier))
	}
	var stale []string
	for n := range record {
		if !carried[n] {
			stale = append(stale, n)
		}
	}
	slices.Sort(stale)
	for _, n := range stale {
		out = append(out, repoFind("I79", repoSkillFile, 0, "a stamp is recorded for Rule %s, which is no rule below the cut that a core/rules/ file carries", n))
	}
	return out
}
