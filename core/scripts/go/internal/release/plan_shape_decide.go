package release

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// Where the plans and the texts beside them are, from the root.
const (
	planDir     = "docs" + "/plans"
	planArchDir = planDir + "/archive/"
	planRollDoc = "docs" + "/" + "roll-call.md"
	planRulebk  = "CLAUDE.md"
)

const planDefaultCeiling = 150000

// planSubject is one document a rule judges. Arg is its path as given, Rel its real path from the root, ""
// when it is outside the root.
type planSubject struct {
	Arg, Rel string
	Doc      []byte
}

func (s planSubject) name() string { return strings.TrimPrefix(s.Arg, "./") }

// planFact is what the tree says about one cited path.
type planFact struct {
	Top   bool // its first directory is in the root (for a root file: the root lists that very name)
	File  bool // it is a file
	Lines int  // how many whole lines it holds
}

var (
	planStartRE    = regexp.MustCompile(`^#{1,3}` + planBlank + `+Start here` + planBlank + `*$`)
	planFirstRE    = regexp.MustCompile(`^` + planBlank + `*1\.` + planBlank + `+`)
	planBoundRE    = regexp.MustCompile(`never (write|edit) it|read it, never write|do not (write|edit)`)
	planPingRE     = regexp.MustCompile(`(ping|notify|report (back )?to|surface (it |them )?to|check in with)[^.]{0,40}(the )?operator|operator[^.]{0,40}(ping|notified|informed)`)
	planStateRE    = regexp.MustCompile(`^#{1,3}` + planWide + `+(Status|Where things stand|Current state)` + planWide + `*$`)
	planOldRE      = regexp.MustCompile(`supersed|out of date|no longer current|see .*(resume|start here)`)
	planDeriveRE   = regexp.MustCompile(`(re-?deriv|re-?check|refresh|re-?run|update)[^.]{0,120}(resume|status record|derive block|this (file|plan)|own state|numbered action)|(after|following)[^.]{0,40}merge[^.]{0,120}(re-?deriv|re-?check|resume|stale|resumab)`)
	planFreshRE    = regexp.MustCompile(`(fresh (checkout|worktree|clone|session)|origin/main)[^.]{0,200}(resum|stranger)|(resum|stranger)[^.]{0,200}(fresh (checkout|worktree|clone|session)|origin/main)`)
	planSendRE     = regexp.MustCompile(`sendmessage.{0,120}read and follow|read and follow.{0,120}sendmessage`)
	planOptOutRE   = regexp.MustCompile(`^` + planWide + `*#.*(->|→).*([Ss]top|[Ss]kip|do not|don.t|nothing to (do|rotate)|no [A-Za-z-]+ (target|subject))`)
	planOwnerRE    = regexp.MustCompile(`^` + planWide + `*\*\*Release owner rules`)
	planCloudRE    = regexp.MustCompile("isolation[^a-z]{0,4}[\"'`]?" + "remote|[\"'`]" + "remote[\"'`]")
	planDoneRE     = regexp.MustCompile(`^r([0-9]+)[^0-9a-z_].{0,79}(shipped|merged)`)
	planTodoRE     = regexp.MustCompile(`^r([0-9]+)[^0-9a-z_].{0,79}(not started|not yet started|todo)`)
	planStateEndRE = regexp.MustCompile(`(shipped|merged|not started|not yet started|todo)$`)
)

const (
	planLeadMark  = "DESIGNATE THE LEAD"
	planBlockMark = "**The owner-rules block.**"
	planBlockHead = "**Release owner rules"
)

// planLeadNeeds is what the action that designates the lead must hold: exact texts, and patterns read with the
// letters lowered.
var planLeadNeeds = []struct {
	name string
	re   *regexp.Regexp // nil: name itself, exactly
}{
	{"ListAgents", nil},
	{"never builds", regexp.MustCompile(`never` + planBlank + `+builds`)},
	{"through hands", regexp.MustCompile(`through` + planBlank + `+hands`)},
	{"no edits", regexp.MustCompile(`no` + planBlank + `+edits`)},
	{"ai-dlc-hand-writer", nil},
	{"ai-dlc-hand-reader", nil},
	{"RELEASES BEFORE MEASUREMENTS", nil},
	{"SHORTEST GATE FIRST", nil},
	{"NO IDLE SESSIONS", nil},
	{"NO TIMING RUNS", nil},
	{"RELEASE TEXT IS PREPARED IN ADVANCE", nil},
	{"BUNDLE ONLY TO CUT WALL CLOCK", nil},
}

// planAnyLine says whether a line, as read, matches.
func planAnyLine(lines []string, read func(string) string, re *regexp.Regexp) bool {
	for _, l := range lines {
		if read != nil {
			l = read(l)
		}
		if re.MatchString(l) {
			return true
		}
	}
	return false
}

func planBase(p string) string { return p[strings.LastIndex(p, "/")+1:] }

// planJudge applies every rule that reads one plan. warns are lines for the caller that fail nothing.
func planJudge(s planSubject, facts map[string]planFact, ceiling int64) (out []base.Finding, warns []string) {
	name := s.name()
	add := func(rule string, line int, format string, a ...any) {
		out = append(out, base.Finding{Rule: rule, Path: name, Line: line, Text: fmt.Sprintf(format, a...)})
	}
	if n := int64(len(s.Doc)); n > ceiling {
		add("P8", 1, "is %d bytes, over the ceiling of %d: move its old records to the archive with `plan rotate-apply`; raising the ceiling is the operator's decision", n, ceiling)
	}
	if !planIsText(s.Doc) {
		add("P0", 1, "is not UTF-8 text, or holds a NUL byte, so its rules cannot be judged")
		return out, nil
	}
	lines := planLines(s.Doc)
	if !planAnyLine(lines, nil, planStartRE) {
		add("P1", 1, "has no '## Start here' section: a resuming session acts on whichever section it reads first")
	}
	if !planAnyLine(lines, nil, planFirstRE) {
		add("P2", 1, "has no numbered action (no line starting '1. '): it can be read and not followed")
	}
	if !planAnyLine(lines, planBytes, planBoundRE) {
		warns = append(warns, name+": P3: states no read/write boundary; if the plan touches a tree it must not write, say so")
	}
	if !planAnyLine(lines, planBytes, planPingRE) {
		add("P3b", 1, "never tells its session to report to the operator on a question, a decision and completion")
	}

	live := !PlanClosed(s.Doc)
	if live {
		cites, resolved := planJudgeCites(name, s.Doc, facts)
		out = append(out, cites...)
		if !resolved {
			add("P9", 1, "is a live plan with no resolving path:line cite: cite the evidence, or mark the plan closed in its first %d lines", planHeadLines)
		}
	}
	if both := planTwoStates(lines); len(both) > 0 {
		add("P5", 1, "describes %s as both shipped and not started", strings.Join(both, " "))
	}
	if n, unmarked, at := planStatuses(lines); unmarked > 1 {
		add("P6", at, "has %d status sections and %d of them claim to be current", n, unmarked)
	}

	wins, odd := planWindows(s.Doc)
	if live {
		if !planResumes(s.Doc, planBase(s.Arg)) {
			add("P10", 1, "is a live plan whose first %d lines carry no 'READ and FOLLOW' line naming this file", planHeadLines)
		}
		if !planAnyLine(lines, planBytes, planDeriveRE) {
			add("P11", 1, "is a live plan that never tells its session to re-derive its own resume text after the merge")
		}
		if !planAnyLine(lines, planBytes, planFreshRE) {
			add("P12", 1, "is a live plan that never tells its session to check a resume from a fresh checkout of origin/main")
		}
		handsOn := false
		for _, w := range wins {
			handsOn = handsOn || planSendRE.MatchString(planBytes(w.Win)) && strings.Contains(w.Win, "ListAgents")
		}
		if !handsOn {
			add("P13", 1, "is a live plan with no action that finds a local session with ListAgents and sends it the 'READ and FOLLOW' line with SendMessage")
		}
		if line, text := planJudgeLead(wins); text != "" {
			add("P14", line, "%s", text)
		}
		if odd > 0 {
			add("P14", odd, "names its next-actions section in letters outside ASCII, so which action comes first cannot be told")
		}
	}
	for i, l := range lines {
		if planOwnerRE.MatchString(l) {
			if !planNamesBlock(wins, s) {
				add("P16", i+1, "carries a '%s' block, and its lead action's '%s' bullet does not tell each owner to read it: this plan's path, the heading, the Read tool, before its first edit", planBlockHead, planBlockMark)
			}
			break
		}
	}
	for i, l := range lines {
		if planOptOutRE.MatchString(l) {
			warns = append(warns, fmt.Sprintf("%s: P7: line %d is a comment that maps an outcome to not doing the work: put the condition in the numbered actions", name, i+1))
		}
	}
	return out, warns
}

// planJudgeCites judges the cites of a live plan. resolved: at least one that counts leads to a line.
func planJudgeCites(name string, doc []byte, facts map[string]planFact) (out []base.Finding, resolved bool) {
	said := map[string]bool{}
	for _, c := range planCites(doc) {
		f := facts[c.Path]
		if !f.Top || c.Root && !f.File {
			continue
		}
		text := ""
		n, err := strconv.Atoi(c.Num)
		switch {
		case !f.File:
			text = fmt.Sprintf("cites %s:%s and there is no such file", c.Path, c.Num)
		case err != nil || n < 1 || n > f.Lines:
			text = fmt.Sprintf("cites %s:%s and that file has %d lines", c.Path, c.Num, f.Lines)
		default:
			resolved = resolved || c.Counts
		}
		if text != "" && !said[text] {
			said[text] = true
			out = append(out, base.Finding{Rule: "P4", Path: name, Line: c.At, Text: text})
		}
	}
	return out, resolved
}

// planTwoStates returns the R<n> names a document describes as shipped or merged and, elsewhere or in the same
// place, as not started. Every such name on a line is judged by the 80 characters after it; one written right
// after such a word, with no space, is a name too.
func planTwoStates(lines []string) []string {
	done, todo := map[string]bool{}, map[string]bool{}
	var order []string
	for _, l := range lines {
		folded := planFold(l)
		for i := 0; i < len(l); i++ {
			if l[i] != 'R' || i > 0 && planWordByte(l[i-1]) && !planStateEndRE.MatchString(folded[:i]) {
				continue
			}
			for _, k := range []struct {
				re  *regexp.Regexp
				set map[string]bool
			}{{planDoneRE, done}, {planTodoRE, todo}} {
				if m := k.re.FindStringSubmatch(folded[i:]); m != nil {
					id := "R" + m[1]
					if !done[id] && !todo[id] {
						order = append(order, id)
					}
					k.set[id] = true
				}
			}
		}
	}
	var both []string
	for _, id := range order {
		if done[id] && todo[id] {
			both = append(both, id)
		}
	}
	return both
}

// planStatuses counts the status sections and those whose own text, to the next heading, does not say that
// another one replaced them. at is the line of the last unmarked one.
func planStatuses(lines []string) (n, unmarked, at int) {
	for i, l := range lines {
		if !planStateRE.MatchString(l) {
			continue
		}
		n++
		end := i + 1
		for end < len(lines) && !strings.HasPrefix(lines[end], "#") {
			end++
		}
		if !planAnyLine(lines[i:end], planBytes, planOldRE) {
			unmarked++
			at = i + 1
		}
	}
	return n, unmarked, at
}

// planJudgeLead: the first action designates the lead, and says all that goes with it. text is "" for yes.
func planJudgeLead(wins []planWindow) (line int, text string) {
	for i, w := range wins {
		if !strings.Contains(w.Head, planLeadMark) {
			continue
		}
		if i > 0 {
			return w.At, fmt.Sprintf("designates the lead after %d other action(s): '%s' must be the first action", i, planLeadMark)
		}
		var missing []string
		for _, need := range planLeadNeeds {
			if need.re == nil && !strings.Contains(w.Win, need.name) || need.re != nil && !need.re.MatchString(planBytes(w.Win)) {
				missing = append(missing, "'"+need.name+"'")
			}
		}
		if len(missing) > 0 {
			return w.At, "has a '" + planLeadMark + "' action that does not say " + strings.Join(missing, ", ")
		}
		return 0, ""
	}
	return 1, "is a live plan with no next action that says '" + planLeadMark + "' on its own line"
}

// planNamesBlock: the lead action's bullet about the owner rules, up to the first fence, names the plan's own
// path and tells the owner to read the block first.
func planNamesBlock(wins []planWindow, s planSubject) bool {
	for _, w := range wins {
		if !strings.Contains(w.Head, planLeadMark) {
			continue
		}
		_, seg, ok := strings.Cut(w.Win, planBlockMark)
		if !ok {
			continue
		}
		seg, _, _ = strings.Cut(seg, "```")
		if strings.Contains(seg, s.name()) && strings.Contains(seg, s.Rel) && strings.Contains(seg, planBlockHead) &&
			strings.Contains(seg, "Read tool") && strings.Contains(seg, "before its first edit") {
			return true
		}
	}
	return false
}

// planArchived: a plan's archive, where rules P14b and P15 do not look. The path as given and the real one
// must both say so.
func planArchived(s planSubject) bool {
	return strings.HasPrefix(s.name(), planArchDir) && strings.HasPrefix(s.Rel, planArchDir)
}

// planJudgeCloud: no line tells a hand to run in the cloud (P15).
func planJudgeCloud(s planSubject) []base.Finding {
	var out []base.Finding
	for i, l := range planLines(s.Doc) {
		if planCloudRE.MatchString(planFold(l)) {
			out = append(out, base.Finding{Rule: "P15", Path: s.name(), Line: i + 1,
				Text: "tells a hand to run in the cloud: a writing hand gets a worktree on this machine, a reading hand no isolation"})
		}
	}
	return out
}

var (
	planEveryMinRE = regexp.MustCompile(`[0-9]+[ -]?min`)
	planRollRE     = regexp.MustCompile(`roll[ -]?call`)
	planOftenRE    = regexp.MustCompile(`every` + planWide + `+[0-9]|[0-9][ -]?(min|hour)`)
	planHowRE      = regexp.MustCompile(`re-?read|in chunks|offset and limit|arms? the next|cron|one-shot|exempt|paused|closable`)
	planBreakRE    = regexp.MustCompile(`^` + planBlank + `*$|^#|^` + planBlank + `*([-*]|[0-9]+[a-z]?[.)])` + planBlank)
	planPeriodRE   = regexp.MustCompile("[.][*)`]*([ \\t]|$)")
	planEmptyRE    = regexp.MustCompile(`^` + planBlank + `*$`)
)

// planInterval is the first "<N> min" figure of the roll-call document, its digits; "" when it states none.
func planInterval(doc []byte) string {
	for _, l := range planLines(doc) {
		if m := planEveryMinRE.FindString(planFold(l)); m != "" {
			return strings.TrimRight(m, " -min")
		}
	}
	return ""
}

// planJudgeRoll: the roll call is defined in one document. No sentence elsewhere that names it states how
// often or how it is done, and no line states its current interval (P14b). A sentence runs over wrapped lines
// to a period before white space or a line's end, a blank line, a heading or a list item.
func planJudgeRoll(s planSubject, interval string) []base.Finding {
	var out []base.Finding
	add := func(line int, text string) {
		out = append(out, base.Finding{Rule: "P14b", Path: s.name(), Line: line, Text: text + ": only " + planRollDoc + " says that"})
	}
	check := func(sentence string, line int) {
		l := planFoldWide(sentence)
		switch {
		case !planRollRE.MatchString(l):
		case planOftenRE.MatchString(l):
			add(line, "says how often the roll call is made")
		case planHowRE.MatchString(l):
			add(line, "says how the roll call is made")
		}
	}
	var current *regexp.Regexp
	if interval != "" {
		current = regexp.MustCompile(`(^|[^0-9])` + interval + `[ -]?min`)
	}
	buf, start := "", 0
	for i, l := range planLines(s.Doc) {
		if planBreakRE.MatchString(l) {
			if buf != "" {
				check(buf, start)
			}
			buf = ""
		}
		if current != nil && current.MatchString(planFoldWide(l)) {
			add(i+1, "states the roll call's current interval")
		}
		if buf == "" {
			start, buf = i+1, l
		} else {
			buf += " " + l
		}
		for {
			m := planPeriodRE.FindStringIndex(buf)
			if m == nil {
				break
			}
			check(buf[:m[0]+1], start)
			if buf = buf[m[1]:]; planEmptyRE.MatchString(buf) {
				buf = ""
			}
			start = i + 1
		}
	}
	if buf != "" {
		check(buf, start)
	}
	return out
}
