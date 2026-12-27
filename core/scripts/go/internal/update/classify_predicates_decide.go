package update

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// The statuses of ClassifyPredicate.
const (
	ClassifyPredicateStable       = "PREDICATE-STABLE"
	ClassifyPredicateReclassifies = "PREDICATE-RECLASSIFIES"
	ClassifyPredicateUndecidable  = "PREDICATE-UNDECIDABLE"
)

// classifyRule is one rule that judges records a project keeps, and which records those are.
type classifyRule struct {
	verb   string
	root   string         // the directory of the project the records are under
	name   string         // the glob a record's file name matches
	only   *regexp.Regexp // nil, or what a record's path must match too; the match is cut off to name a series
	dirs   bool           // a series is the directory a record is in
	flag   string         // the flag the series follows, "" for none
	sprint bool           // the rule takes --sprint
	inside bool           // the rule reads the record below the root it is given, so that root is the project
	clock  bool           // the rule's answer moves with the clock
	texts  bool           // the rule has one word for every defect, so the findings' texts are compared too
}

var classifyRules = []classifyRule{
	{verb: "round converge", root: "_bmad-output", name: "*adversarial*p*.md", only: regexp.MustCompile(`(pass|p)[0-9]+\.md$`), flag: "--series"},
	{verb: "provenance check", root: "_bmad-output", name: "*adversarial*p*.md"},
	{verb: "check adjudication series", root: "_bmad-output", name: "*.verdict.json", dirs: true, sprint: true, texts: true},
	{verb: "check snapshot-conservation", root: "_bmad-output", name: "pipeline-snapshot.md", flag: "--snapshot", inside: true},
	{verb: "check suppressions", root: "docs/escalations", name: "pending.md", flag: "--escalations", clock: true},
}

const classifyGateMetrics = "_bmad-output/implementation-artifacts/gate-metrics.jsonl"

func (u classifyRule) population() string {
	each := "file"
	if u.dirs {
		each = "directory"
	} else if u.only != nil {
		each = "series of passes"
	}
	return fmt.Sprintf("files named %s under %s, one run for each %s", u.name, u.root, each)
}

// records is which of the files are this rule's to judge again: sprint is the current one, 0 when it is not known.
// One of a sprint before it is closed and stays as it was judged.
func (u classifyRule) records(files []string, sprint int) (judged []string, historical int) {
	for _, f := range files {
		if is, _ := path.Match(u.name, path.Base(f)); !is || u.only != nil && !u.only.MatchString(f) {
			continue
		}
		if classifyClosed(strings.TrimPrefix(f, u.root+"/"), sprint) {
			historical++
			continue
		}
		judged = append(judged, f)
	}
	return judged, historical
}

var classifySprintDirRE = regexp.MustCompile(`^s([0-9]+)$`)

// classifyClosed goes by the first directory below the root whose name is a sprint's.
func classifyClosed(below string, sprint int) bool {
	dirs := strings.Split(below, "/")
	for _, d := range dirs[:len(dirs)-1] {
		if m := classifySprintDirRE.FindStringSubmatch(d); m != nil {
			n, err := strconv.Atoi(m[1])
			return err == nil && sprint > 1 && n < sprint
		}
	}
	return false
}

func (u classifyRule) series(records []string) []string {
	var out []string
	for _, r := range records {
		switch {
		case u.dirs:
			r = path.Dir(r)
		case u.only != nil:
			r = r[:u.only.FindStringIndex(r)[0]]
		}
		out = append(out, r)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// args is the call for one series. metrics says the project has a gate metrics file: naming one that is not there
// is refused.
func (u classifyRule) args(series string, sprint int, metrics bool) []string {
	args := strings.Split(u.verb, " ")
	if u.sprint && sprint > 1 {
		args = append(args, "--sprint", strconv.Itoa(sprint))
	}
	if u.flag != "" {
		args = append(args, u.flag)
	}
	if args = append(args, series); u.clock && metrics {
		args = append(args, "--gate-metrics", classifyGateMetrics)
	}
	return args
}

// The kinds of classifySaid.
const (
	classifySaidNot  = iota // no answer: it could not run, refused, or left with a finding exit and named none
	classifySaidPass        // judged, nothing wrong
	classifySaidFail
	classifySaidSkip // it said there was nothing to judge
)

// classifySaid is what one release's program said of one series.
type classifySaid struct {
	kind  int
	words string // the rule words, each once, in order; for a skip its reason
}

func (s classifySaid) String() string {
	word := [...]string{"no answer", "pass", "fail", "nothing to judge"}[s.kind]
	if s.words != "" {
		word += " (" + s.words + ")"
	}
	return word
}

func (s classifySaid) judged() bool { return s.kind == classifySaidPass || s.kind == classifySaidFail }

var classifyFindingRE = regexp.MustCompile(`^([^\s:]+): .*?:[0-9]+: (.*)$`)

// classifySaidOf reads base.FindingLine's lines and the exit.
func classifySaidOf(out base.Out, texts bool) classifySaid {
	if out.Err != nil || out.Exit != 0 && out.Exit != 1 {
		return classifySaid{}
	}
	var words []string
	skip, reason := false, ""
	for _, line := range strings.Split(string(out.Stdout), "\n") {
		if m := classifyFindingRE.FindStringSubmatch(line); m != nil {
			if texts {
				m[1] += " " + classifyGist(m[2])
			}
			words = append(words, m[1])
		} else if r, is := strings.CutPrefix(line, "SKIP "); is {
			skip, reason = true, r
		}
	}
	slices.Sort(words)
	said := classifySaid{words: strings.Join(slices.Compact(words), ", ")}
	switch {
	case out.Exit == 1 && len(words) > 0:
		said.kind = classifySaidFail
	case out.Exit == 1:
	case skip:
		said = classifySaid{classifySaidSkip, reason}
	default:
		said.kind = classifySaidPass
	}
	return said
}

// classifyGist is a finding's text without what differs from record to record: a path and a number. The name of a
// check, which may be a number, stays, and so does what stands in quotes.
func classifyGist(text string) string {
	words := strings.Split(text, " ")
	quoted := false
	for i, word := range words {
		was := quoted
		if strings.Count(word, `"`)%2 == 1 {
			quoted = !quoted
		}
		bare := strings.Trim(word, "(),;:.")
		switch {
		case was || strings.Contains(word, `"`):
		case strings.Contains(word, "/"):
			words[i] = "PATH"
		case bare != "" && strings.Trim(bare, "0123456789") == "" && (i == 0 || words[i-1] != "check"):
			words[i] = strings.Replace(word, bare, "N", 1)
		}
	}
	return strings.Join(words, " ")
}

// classifyJudged is one series and what each release said of it.
type classifyJudged struct {
	series     string
	from, into classifySaid
}

func (j classifyJudged) answered() bool {
	return j.from.kind != classifySaidNot && j.into.kind != classifySaidNot
}
func (j classifyJudged) changed() bool { return j.answered() && j.from != j.into }

// decide is the rows of a rule whose records both releases were asked about. moved says the records changed while
// they were being judged.
func (u classifyRule) decide(all []classifyJudged, records, historical int, moved bool) []ClassifyPredicate {
	var changed, silent, from, into, skipped int
	first := ""
	for _, j := range all {
		if !j.answered() {
			if silent++; first == "" {
				first = j.series
			}
			continue
		}
		if j.changed() {
			changed++
		}
		if j.from.judged() {
			from++
		}
		if j.into.judged() {
			into++
		}
		if j.from.kind == classifySaidSkip && j.into.kind == classifySaidSkip {
			skipped++
		}
	}
	counts := fmt.Sprintf("records=%d series=%d changed=%d unanswered=%d nothing-to-judge=%d historical=%d", records, len(all), changed, silent, skipped, historical)
	row := func(status, detail string) ClassifyPredicate {
		return ClassifyPredicate{Status: status, Subject: u.verb, Population: u.population(), Counts: counts, Detail: detail}
	}
	if moved {
		return []ClassifyPredicate{row(ClassifyPredicateUndecidable, "the project's records changed while they were being judged, so nothing can be said of them. Ask again when no pipeline is running in the project")}
	}
	var rows []ClassifyPredicate
	if silent > 0 {
		rows = append(rows, row(ClassifyPredicateUndecidable, "one release or both gave no verdict on a series; the first is "+base.ShownName(first)+". What was not judged is not the same as unchanged"))
	}
	if (from == 0) != (into == 0) {
		side := "the incoming release"
		if from == 0 {
			side = "the base release"
		}
		return append(rows, row(ClassifyPredicateUndecidable, side+" found nothing to judge in any series, and the other release judged at least one: that is no change of a verdict, and no proof of none"))
	}
	if changed > 0 {
		rows = append(rows, row(ClassifyPredicateReclassifies, "the two releases judge records of this project differently. The records did not change, the rule did. Look at each series named below before the pull is accepted; the row does not stop it. Only the two ends of the pull are compared: a release between them that changed a verdict and one that changed it back do not show"))
		for _, j := range all {
			if j.changed() {
				rows = append(rows, ClassifyPredicate{Status: ClassifyPredicateReclassifies, Subject: j.series, Population: u.population(),
					Detail: u.verb + ": " + j.from.String() + " -> " + j.into.String()})
			}
		}
	}
	if len(rows) == 0 {
		rows = append(rows, row(ClassifyPredicateStable, "both releases give the same verdict on every series. Only the two ends of the pull are compared: a release between them that changed a verdict and one that changed it back do not show"))
	}
	return rows
}
