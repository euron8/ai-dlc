package checks

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

const (
	closeCycleRule = "cycle-commits"
	closeCycleMin  = 3 // the fewest cycles a planning artifact has

	closeCycleNothing   = "nothing-measured"  // Values["outcome"]
	closeCycleNoCommits = "no-commits"        // Values["cause"]: the range holds no commit
	closeCycleNoSection = "no-sprint-section" // the log has no sprint section at all
	closeCycleNoRow     = "no-artifact-row"   // no artifact of the sprint under validation reached a verdict
)

const (
	closeCycleSp   = record.CloseCycleSpace
	closeCycleWord = `\p{L}\p{N}_`
)

// closeCycleAnyCase spells a word so that a pattern takes either case of each letter, the dotted and dotless
// i and the long s with them.
func closeCycleAnyCase(word string) string {
	var b strings.Builder
	for _, r := range word {
		switch {
		case r == 'i':
			b.WriteString(`[iI\x{130}\x{131}]`)
		case r == 's':
			b.WriteString(`[sS\x{17f}]`)
		case r >= 'a' && r <= 'z':
			b.WriteString("[" + string(r) + string(r-'a'+'A') + "]")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// closeCycleWhole is a pattern found only where no letter, digit or underscore touches it.
func closeCycleWhole(alts ...string) *regexp.Regexp {
	return regexp.MustCompile(`(?:^|[^` + closeCycleWord + `])(?:` + strings.Join(alts, "|") + `)(?:[^` + closeCycleWord + `]|$)`)
}

var (
	closeCycleSubject = regexp.MustCompile(`^[0-9a-f]+ Sprint (\p{Nd}+) (.+?): .+`)
	closeCycleDraft   = regexp.MustCompile(`[` + closeCycleSp + `]+draft$`)

	closeCycleParty = closeCycleWhole(
		closeCycleAnyCase("party")+`[- ]?`+closeCycleAnyCase("mode"),
		closeCycleAnyCase("pm"))
	closeCycleReview = closeCycleWhole(
		closeCycleAnyCase("adversarial")+`[- ]?`+closeCycleAnyCase("review"),
		closeCycleAnyCase("ar")+`[-`+closeCycleSp+`]+`+closeCycleAnyCase("pass")+`[`+closeCycleSp+`]*[0-9]+`)

	closeCycleRetroN  = regexp.MustCompile(`/retro/sprint-(\p{Nd}+)`)
	closeCycleSprintN = regexp.MustCompile(`sprint-(\p{Nd}+)`)
	closeCycleShortN  = regexp.MustCompile(`(?:^|[/_-])s(\p{Nd}+)(?:[/_.-]|$)`)
	closeCycleTopN    = regexp.MustCompile(`^[0-9]+`)
)

// closeCycleBranchArg is the one argument the verb takes; "" is the branch checked out. No branch's name
// starts with a dash.
func closeCycleBranchArg(args []string) (branch string, ok bool) {
	if len(args) == 0 {
		return "", true
	}
	return args[0], len(args) == 1 && !strings.HasPrefix(args[0], "-")
}

// closeCycleNoName reports whether a trunk's name starts with a dash: no range can start from it.
func closeCycleNoName(trunk string) bool { return strings.HasPrefix(trunk, "-") }

// closeCycleRange is what git said about the commits on the branch that the trunk does not have.
type closeCycleRange struct {
	SHAs    []string // each commit's full name
	Commits []string // each commit as "<sha> <subject>", split again wherever the subject holds a line boundary
}

// closeCycleReadRange reads one line per commit, "<sha> <subject>". ok is false for bytes that are not text.
func closeCycleReadRange(out []byte) (r closeCycleRange, ok bool) {
	if !record.CloseTextValid(out) {
		return r, false
	}
	for _, ln := range bytes.Split(out, []byte("\n")) {
		if sha, _, cut := strings.Cut(string(ln), " "); cut {
			r.SHAs = append(r.SHAs, sha)
		}
	}
	for _, ln := range record.CloseTextSplitLines(record.CloseTextStrip(record.CloseTextUniversal(string(out)))) {
		if ln != "" {
			r.Commits = append(r.Commits, ln)
		}
	}
	return r, true
}

// closeCycleSprint is the sprint under validation and where its number came from.
type closeCycleSprint struct{ N, From string }

// closeCycleBranchSprint is the sprint a branch's name states: a retro branch's, then sprint-N anywhere,
// then sN as a whole part of the name.
func closeCycleBranchSprint(branch string) (closeCycleSprint, bool) {
	if m := closeCycleRetroN.FindStringSubmatch(branch); m != nil {
		return closeCycleSprint{m[1], "the retro branch name"}, true
	}
	for _, re := range []*regexp.Regexp{closeCycleSprintN, closeCycleShortN} {
		if m := re.FindStringSubmatch(branch); m != nil {
			return closeCycleSprint{m[1], "the branch name"}, true
		}
	}
	return closeCycleSprint{}, false
}

// closeCycleStatusSprint is the sprint one status file states. found is false when it has no sprint line; bad
// is why a file that has one gives no answer.
func closeCycleStatusSprint(f record.SprintFile, there bool, rel string) (s closeCycleSprint, found bool, bad string) {
	if !there {
		return s, false, ""
	}
	if !record.CloseTextValid(f.Raw) {
		return s, false, rel + " is not UTF-8 text"
	}
	top, has := f.Top["sprint"]
	if !has && !f.HasSprint {
		return s, false, ""
	}
	n := fmt.Sprint(f.Sprint)
	first, _ := record.CloseCycleNumber(closeCycleTopN.FindString(top))
	if !f.HasSprint || first != n {
		return s, false, fmt.Sprintf("%s: its sprint line, %q, does not state one sprint number", rel, top)
	}
	return closeCycleSprint{n, rel}, true, ""
}

// closeCycleDigitsMax is the longest sprint number a log may be judged by when nothing else names the sprint.
const closeCycleDigitsMax = 4300

// closeCycleNewest is the highest sprint the log names; ok is false when any section's number is too long.
func closeCycleNewest(log record.CloseCycleLog) (n string, ok bool) {
	for _, s := range log.Sections {
		if len([]rune(s.Sprint)) > closeCycleDigitsMax {
			return "", false
		}
	}
	return closeCycleSpan(log)[1], true
}

// closeCycleSpan is the lowest and the highest sprint the log names.
func closeCycleSpan(log record.CloseCycleLog) [2]string {
	var lo, hi string
	for i, s := range log.Sections {
		n, _ := record.CloseCycleNumber(s.Sprint)
		if i == 0 || record.CloseCycleNumberLess(n, lo) {
			lo = n
		}
		if i == 0 || record.CloseCycleNumberLess(hi, n) {
			hi = n
		}
	}
	return [2]string{lo, hi}
}

// closeCycleFacts is everything the verdict is taken from.
type closeCycleFacts struct {
	Branch, Trunk string
	Log           record.CloseCycleLog
	LogPath       string // as the messages name it
	Range         closeCycleRange
	Sprint        closeCycleSprint
}

// closeCycleSteps are the step names a commit subject may carry in place of an artifact's own name, and the
// artifacts, by the start of their label, that such a commit counts for: the sprint's first of each.
var closeCycleSteps = []struct {
	Step string
	For  []string
}{
	{"discovery", []string{"brief"}},
	{"research-requirements", []string{"prd"}},
	{"requirements", []string{"brief", "prd"}},
	{"stories-test-strategy", []string{"stories"}},
	{"test-strategy", []string{"test-strategy"}},
	{"test strategy", []string{"test-strategy"}},
}

// closeCycleSubjects is, for each section, the subjects of the commits that count for it.
func closeCycleSubjects(log record.CloseCycleLog, commits []string) map[string][]string {
	has := map[string]bool{}
	first := map[string]string{} // sprint and the start of a label -> the first such section
	for _, s := range log.Sections {
		has[s.Key()] = true
		for _, kind := range []string{"brief", "prd", "stories", "test-strategy"} {
			k := s.Sprint + ":" + kind
			if _, dup := first[k]; !dup && strings.HasPrefix(base.LowerASCII(s.Label), kind) {
				first[k] = s.Key()
			}
		}
	}
	out := map[string][]string{}
	for _, c := range commits {
		m := closeCycleSubject.FindStringSubmatch(c)
		if m == nil {
			continue
		}
		_, subject, _ := strings.Cut(c, " ")
		artifact := closeCycleDraft.ReplaceAllString(record.CloseTextStrip(m[2]), "")
		if kinds, step := closeCycleStep(artifact); step {
			for _, kind := range kinds {
				if key, ok := first[m[1]+":"+kind]; ok {
					out[key] = append(out[key], subject)
				}
			}
			continue
		}
		if key := m[1] + ":" + artifact; has[key] {
			out[key] = append(out[key], subject)
		}
	}
	return out
}

// closeCycleStep is what a step's name counts for: the name alone, or the name, a space and more.
func closeCycleStep(artifact string) (kinds []string, step bool) {
	low := base.LowerASCII(artifact)
	for _, s := range closeCycleSteps {
		if low == s.Step || strings.HasPrefix(low, s.Step+" ") {
			return s.For, true
		}
	}
	return nil, false
}

// closeCycleRetro is what the branch's name says about a retro: whether it is a retro's branch, and the
// sprint it names, as written.
func closeCycleRetro(branch string) (retro bool, sprint string) {
	if m := closeCycleRetroN.FindStringSubmatch(branch); m != nil {
		sprint = m[1]
	}
	return strings.Contains(branch, "/retro/sprint-") || strings.HasSuffix(branch, "/retro"), sprint
}

// closeCycleByName is the exemption a section has from its label and the branch alone, "" for none.
func closeCycleByName(s record.CloseCycleSection, branch string) string {
	if s.Label == "test-strategy" {
		return closeCycleExempt
	}
	if retro, n := closeCycleRetro(branch); retro && n == s.Sprint && s.Label != "retro" {
		return closeCycleSquashed
	}
	return ""
}

// The words of the MATCH column that are not a verdict.
const (
	closeCycleExempt       = "EXEMPT (Rule 8 carve-out: convergence series, Check 24)"
	closeCycleSquashed     = "SQUASHED (pre-retro)"
	closeCycleMerged       = "MERGED (prior sprint)"
	closeCycleUnverifiable = "UNVERIFIABLE (history rewritten)"
)

// closeCycleElsewhere reports whether a section's cycles may have been merged with an earlier change: no
// commit on this branch, enough rows, and rows that cite commits.
func closeCycleElsewhere(s record.CloseCycleSection, cycles int) bool {
	return cycles == 0 && s.Rows >= closeCycleMin && len(s.SHAs) > 0
}

// closeCycleToLook lists, one group per section, the cited commits whose existence the verdict turns on. The
// first one of a group that is not there settles the group.
func closeCycleToLook(f closeCycleFacts) [][]string {
	subjects := closeCycleSubjects(f.Log, f.Range.Commits)
	var out [][]string
	for _, s := range f.Log.Sections {
		if closeCycleByName(s, f.Branch) == "" && closeCycleElsewhere(s, len(subjects[s.Key()])) {
			out = append(out, s.SHAs)
		}
	}
	return out
}

// closeCycleAnswer is the verb's answer: what it prints, and how it ends.
type closeCycleAnswer struct {
	Out, Err []string
	Findings []base.Finding
	Cause    string // set when nothing was measured and nothing failed
	Exit     int
}

func (a *closeCycleAnswer) say(format string, v ...any) {
	a.Out = append(a.Out, fmt.Sprintf(format, v...))
}

// nothing ends an answer that measured nothing: an exit of its own word, never a pass.
func (a *closeCycleAnswer) nothing(cause string) closeCycleAnswer {
	a.say("RESULT: NOTHING MEASURED -- not a pass. See above.")
	a.Cause, a.Exit = cause, 1
	return *a
}

// closeCycleNoLog is the answer when the log is not there.
func closeCycleNoLog(logPath string) closeCycleAnswer {
	return closeCycleAnswer{
		Err:      []string{"ERROR: validation log file missing: " + base.ShownName(logPath)},
		Findings: []base.Finding{{Rule: closeCycleRule, Path: logPath, Line: 1, Text: "the validation cycle log is missing"}},
		Exit:     1,
	}
}

// closeCycleEmptyRange is the answer when the range holds no commit. total is how many commits the branch
// itself holds, "" when that name leads to none; noTrunk says the trunk's name leads to none.
func closeCycleEmptyRange(branch, trunk, total string, noTrunk bool) closeCycleAnswer {
	var a closeCycleAnswer
	switch {
	case total == "":
		a.say("NOTHING MEASURED: '%s' names no commit in this repository, so no cycle commit could be counted for any artifact.", base.ShownName(branch))
	case noTrunk:
		a.say("NOTHING MEASURED: the trunk '%s' names no commit in this repository, so no cycle commit could be counted for any artifact (control: %s itself holds %s commit(s)).", base.ShownName(trunk), base.ShownName(branch), total)
	default:
		a.say("NOTHING MEASURED: the range %s..%s holds no commits, so no cycle commit could be counted for any artifact (control: %s itself holds %s commit(s), so the branch resolves and the enumeration ran).", base.ShownName(trunk), base.ShownName(branch), base.ShownName(branch), total)
	}
	a.say("        Either this branch has not been worked on yet, or '%s' is not this project's trunk -- set AI_DLC_TRUNK.", base.ShownName(trunk))
	return a.nothing(closeCycleNoCommits)
}

// closeCycleNoSections is the answer when the log has no sprint section at all.
func closeCycleNoSections(logPath string, lines int) closeCycleAnswer {
	var a closeCycleAnswer
	a.say("NOTHING MEASURED: %s exists and carries no '## Sprint N -- <artifact>' section at all, so there is no artifact for this run to count cycles for (control: the file is %d line(s) long, so it was read).", base.ShownName(logPath), lines)
	a.say("        A file with no sections and a file with no findings are different facts. Write the sections, or retire the log -- Check 2 SKIPs on its absence.")
	return a.nothing(closeCycleNoSection)
}

// closeCycleVerdict judges a section no exemption took: "" is a pass, otherwise what is missing.
func closeCycleVerdict(rows int, subjects []string) string {
	n := len(subjects)
	switch {
	case rows < closeCycleMin:
		return fmt.Sprintf("<%d log rows", closeCycleMin)
	case n < closeCycleMin:
		return fmt.Sprintf("<%d commits", closeCycleMin)
	case n-rows > 1 || rows-n > 1:
		return "mismatch >1"
	case !closeCycleAnyMatch(closeCycleParty, subjects):
		return "missing cycle type: party-mode"
	case !closeCycleAnyMatch(closeCycleReview, subjects):
		return "missing cycle type: adversarial-review"
	}
	return ""
}

func closeCycleAnyMatch(re *regexp.Regexp, in []string) bool {
	for _, s := range in {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

// closeCycleOnBranch counts the cited commits that are on the branch.
func closeCycleOnBranch(cited, branch []string) int {
	n := 0
	for _, s := range cited {
		for _, b := range branch {
			if strings.HasPrefix(b, s) || len(b) >= 7 && strings.HasPrefix(s, b[:7]) {
				n++
				break
			}
		}
	}
	return n
}

// closeCycleJudge is the table and the verdict. exists says which of the commits closeCycleToLook listed are
// in the repository; one it does not name is not.
func closeCycleJudge(f closeCycleFacts, exists map[string]bool) closeCycleAnswer {
	var a closeCycleAnswer
	subjects := closeCycleSubjects(f.Log, f.Range.Commits)
	current, _ := record.CloseCycleNumber(f.Sprint.N)
	isCurrent := func(s record.CloseCycleSection) bool {
		n, _ := record.CloseCycleNumber(s.Sprint)
		return n == current
	}
	sections := append([]record.CloseCycleSection(nil), f.Log.Sections...)
	sort.Slice(sections, func(i, j int) bool { return sections[i].Key() < sections[j].Key() })

	measured, ofCurrent := 0, 0
	var exempt, unverifiable []string
	a.say("")
	a.say("%-42s | %7s | %8s | %10s | MATCH", "ARTIFACT", "COMMITS", "LOG ROWS", "SHA CHECK")
	a.say("%s", strings.Repeat("-", 90))
	for _, s := range sections {
		name := "Sprint " + s.Sprint + " " + s.Label
		mine := subjects[s.Key()]
		match := closeCycleByName(s, f.Branch)
		if match == "" && closeCycleElsewhere(s, len(mine)) {
			there := true
			for _, sha := range s.SHAs {
				there = there && exists[sha]
			}
			switch {
			case there:
				match = closeCycleMerged
			case !isCurrent(s):
				match = closeCycleUnverifiable
				unverifiable = append(unverifiable, name)
			}
		}
		if isCurrent(s) {
			ofCurrent++
			switch match {
			case "":
				measured++
			case closeCycleExempt:
				exempt = append(exempt, name+" [Rule 8 carve-out]")
			case closeCycleSquashed:
				exempt = append(exempt, name+" [SQUASHED]")
			case closeCycleMerged:
				exempt = append(exempt, name+" [MERGED]")
			}
		}
		if match == "" {
			match = "PASS"
			if why := closeCycleVerdict(s.Rows, mine); why != "" {
				match = "FAIL (" + why + ")"
				a.Findings = append(a.Findings, base.Finding{Rule: closeCycleRule, Path: f.LogPath, Line: s.Line,
					Text: fmt.Sprintf("%s: %s (%d cycle commit(s), %d log row(s))", name, why, len(mine), s.Rows)})
			}
		}
		a.say("%-42s | %7d | %8d | %10s | %s", name, len(mine), s.Rows,
			fmt.Sprintf("%d/%d", closeCycleOnBranch(s.SHAs, f.Range.SHAs), len(s.SHAs)), match)
	}
	a.say("")
	if len(unverifiable) > 0 {
		a.say("NOTE: %d prior-sprint section(s) UNVERIFIABLE (row SHAs no longer in this repo; their cycle integrity is locked in by merged trunk history, and re-verification here is what was lost): %s", len(unverifiable), strings.Join(unverifiable, ", "))
		a.say("      Sprint %s is under validation (%s) and is never exempted THIS way -- see the subject-set line below for what it was exempted by.", f.Sprint.N, f.Sprint.From)
	}
	if measured == 0 {
		span := closeCycleSpan(f.Log)
		seen := span[1]
		if span[0] != span[1] {
			seen = span[0] + "-" + span[1]
		}
		a.say("NOTHING MEASURED: no section of %s concerning Sprint %s reached a verdict, so this run counted zero cycles for the sprint under validation and asserted nothing about it.", base.ShownName(f.LogPath), f.Sprint.N)
		a.say("      Control: the log parsed %d section(s) across sprint(s) %s, and the range %s..%s holds %d commit(s), so the parse and the enumeration both ran. Sprint %s is under validation, derived from %s.", len(sections), seen, base.ShownName(f.Trunk), base.ShownName(f.Branch), len(f.Range.Commits), f.Sprint.N, f.Sprint.From)
		if ofCurrent == 0 {
			a.say("      That sprint has NO section in the log at all. The newest section is sprint %s; either the writer that appends here has stopped, or this project has moved to the per-artifact-changelog model.", span[1])
		} else {
			a.say("      Its %d section(s) were all removed by a carve-out: %s. Each carve-out is correct on its own terms and none of them is a measurement.", ofCurrent, strings.Join(exempt, ", "))
		}
		a.say("      RESTORE THE WRITER OR RETIRE THE LOG. mandatory-rules Check 2 is enabled by this file's PRESENCE and SKIPs, saying so, when it is absent, so a project on the changelog model has a one-step answer that is not a backfill.")
	}
	if len(a.Findings) > 0 {
		a.Err = append(a.Err, fmt.Sprintf("RESULT: FAIL -- one or more artifacts have <%d cycles or mismatch.", closeCycleMin))
		a.Exit = 1
		return a
	}
	if measured == 0 {
		return a.nothing(closeCycleNoRow)
	}
	a.say("RESULT: PASS -- all artifacts have >=%d cycles with matching log rows.", closeCycleMin)
	return a
}
