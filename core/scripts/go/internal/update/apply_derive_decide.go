package update

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/derive"
	"ai-dlc/internal/record"
)

const (
	applyDeriveSubject = record.OutputName + "/"
	applyDeriveDir     = applyDeriveSubject + "ai-dlc-update/"

	applyDeriveMoved       = "artifact-derivations"
	applyDeriveOwed        = "artifact-derivations-owed"
	applyDeriveDiffers     = "artifact-derivations-differential"
	applyDerivePlaceholder = "derivation-placeholder-ignored"

	// applyDeriveUnfilled is the detail of a role file's example, whose command nobody has filled in.
	applyDeriveUnfilled = "base=ALLOWLIST consumer=ALLOWLIST  $ <the exact command>"
)

// applyDeriveAsk is what the comparison was asked. Dist is an absolute path, Root the project's.
type applyDeriveAsk struct {
	Dist, Root, Base, Theirs, Log string
	Carried                       bool // as of applyForms
}

// applyDeriveSaid is what the comparison left. Failed is why it did not start or was stopped, "" when it ended.
type applyDeriveSaid struct {
	Failed         string
	Exit           int
	Stdout, Stderr []byte
}

// applyDeriveLine is one row the comparison printed. A tab inside Detail is a blank.
type applyDeriveLine struct{ Class, Key, Detail string }

var (
	applyDeriveClasses = []string{"INFO", "NOTE", "UNASSESSABLE", "VERDICT", "NEWLY-FAILING", "REFUSED"}
	applyDeriveLogName = regexp.MustCompile(`^reconcile-log-[0-9]{8}T[0-9]{4,6}Z\.md$`)
	applyDeriveKey     = regexp.MustCompile(`^(.+):[0-9]+$`)
)

// applyDeriveLog is the log name an earlier run of this same pull recorded, "" when there is none.
func applyDeriveLog(rows []record.OwedRow, pull string) string {
	for _, r := range rows {
		if (r.Kind == record.OwedKindOwed || r.Kind == record.OwedKindShifted) && r.Range == pull && applyDeriveLogName.MatchString(r.Log) {
			return r.Log
		}
	}
	return ""
}

// applyDeriveLines is the rows in the comparison's output; a line of any other kind is passed over. fault is why
// the output cannot be read, and then there are no rows.
func applyDeriveLines(out []byte) (lines []applyDeriveLine, fault string) {
	if !utf8.Valid(out) || slices.Contains(out, 0) {
		return nil, "its output is not UTF-8 text"
	}
	for _, l := range strings.Split(string(out), "\n") {
		f := strings.SplitN(l, "\t", 3)
		if len(f) == 1 || !slices.Contains(applyDeriveClasses, f[0]) {
			continue
		}
		if len(f) != 3 {
			return nil, "it printed a " + f[0] + " row that is cut short"
		}
		lines = append(lines, applyDeriveLine{f[0], f[1], strings.ReplaceAll(f[2], "\t", " ")})
	}
	return lines, ""
}

// applyDeriveUnfilledFile is the file of a row that is exactly a role file's unfilled example, "" for any other.
func applyDeriveUnfilledFile(l applyDeriveLine) string {
	if m := applyDeriveKey.FindStringSubmatch(l.Key); m != nil && l.Class == "UNASSESSABLE" && l.Detail == applyDeriveUnfilled {
		return m[1]
	}
	return ""
}

// applyDeriveJudge turns the comparison's answer into rows. ignored holds, for each file of an unfilled example that
// the project's git ignores and does not track, the digest of its bytes.
func applyDeriveJudge(ask applyDeriveAsk, joined ClassifyJoined, said applyDeriveSaid, ignored map[string]string) (rows []ApplyRow, decisions []ApplyDecision) {
	say := func(kind, code, subject, format string, args ...any) {
		rows = append(rows, applyRowOf(kind, code, subject, format, args...))
	}
	again := "`" + base.ShownName(applyDeriveCommand(ask)) + "`"
	held := applyDeriveJoined(say, ask, joined, again)
	say(ApplyNote, "reconcile-log-name", applyDeriveDir+ask.Log,
		"write this pull's reconcile log at exactly this path: a row this run adds to the record of owed derivations names it")

	lines, fault := applyDeriveLines(said.Stdout)
	var broken, unmeasured []string
	shifts := 0
	for _, l := range lines {
		switch l.Class {
		case "INFO":
			if l.Key == "summary" {
				say(ApplyNote, "derivation-summary", applyDeriveSubject, "%s", l.Detail)
				continue
			}
			say(ApplyNote, "derivation-info-"+base.ShownName(l.Key), applyDeriveSubject, "%s", l.Detail)
		case "NOTE":
			if strings.HasPrefix(l.Detail, "line-shift: ") {
				shifts++
				continue
			}
			say(ApplyNote, "derivation-note", l.Key, "%s", l.Detail)
		case "NEWLY-FAILING":
			broken = append(broken, applyDeriveNamed(l.Key))
		case "UNASSESSABLE":
			if applyDeriveOfMoved(ask.Root, joined, l) {
				unmeasured = append(unmeasured, applyDeriveNamed(l.Key))
			}
			code := "derivation-unassessable"
			if digest := ignored[applyDeriveUnfilledFile(l)]; digest != "" {
				code = applyDerivePlaceholder
				decisions = append(decisions, ApplyDecision{Kind: code, Path: base.ShownName(l.Key), Digest: digest, Decider: "script", Verdict: "noop",
					Evidence: "git ignores the file and does not track it, and its command is the role files' unfilled example, which is refused before and after the pull"})
			}
			say(ApplyNote, code, l.Key, "%s", l.Detail)
		}
	}
	if shifts > 0 {
		say(ApplyNote, "derivation-line-shift", applyDeriveSubject,
			"%d derivation(s): only the line numbers moved; recorded as SHIFTED in %s; not owed", shifts, applyDeriveRecord())
	}

	why, cause := applyDeriveUnmeasured(said, lines, fault, joined)
	switch {
	case why == "" && len(broken) > 0:
		names := strings.Join(broken, ", ")
		closing := fmt.Sprintf("Point each at the place core has now, at %s, and append the line %s to %s; or record it again in place where the sentence it supports still holds. While a row is open whose file is of the current sprint or a living document, every planning gate refuses; it closes when the recorded derivation, or the one it was pointed at, reproduces (`%s`). All rows: %s",
			ask.Theirs, "`REPOINTED<TAB><old file:line><TAB><new file:line><TAB>$ <new command>`", applyDeriveRecord(), applyDeriveOwedCheck(), again)
		if held != "" { // one cause, one row
			say(ApplyWorklist, applyDeriveMoved, applyDeriveSubject, "%s THIS RUN FOUND the derivation(s) this pull broke: %s. They are recorded OWED under the reconcile log %s. %s", held, names, ask.Log, closing)
			return rows, decisions
		}
		say(ApplyWorklist, applyDeriveOwed, applyDeriveSubject, "this pull broke recorded derivation(s): %s. Each held before the pull and fails after it, and is recorded OWED under the reconcile log %s. %s", names, ask.Log, closing)
		return rows, decisions
	case why != "" && (cause != "scope" || joined.Unscoped == ""): // the row for the unknown scope is that cause's
		hand := again
		if cause == "base-root" {
			hand = "`" + base.ShownName(applyDeriveCommand(ask, "--base-root", "<dir>")) + "`, where <dir> is a checkout of the commit this pull started from, the one below any commit that updated the tool alone"
		}
		say(ApplyDecide, applyDeriveDiffers, applyDeriveSubject,
			"this pull's derivations were NOT measured: %s. Nothing may be taken from it about what the pull broke, and the stamp is held while this row is open. Put right what it names, then run %s", why, hand)
	}
	switch {
	case held == "":
	case len(unmeasured) > 0:
		say(ApplyWorklist, applyDeriveMoved, applyDeriveSubject, "%s THIS RUN COULD NOT MEASURE these derivation(s), whose commands were refused: %s. Judge each by hand", held, strings.Join(unmeasured, ", "))
	case why == "":
		say(ApplyNote, "artifact-derivations-measured", applyDeriveSubject,
			"%d recorded derivation(s) in %d file(s) name a core path this pull changed between %s and %s. Every one was run before and after: none that held before fails now for a changed result, so there is nothing to repair. Those of which only the line numbers moved are counted in the derivation-line-shift row",
			joined.Hits, len(joined.Files), ask.Base, ask.Theirs)
	default:
		say(ApplyWorklist, applyDeriveMoved, applyDeriveSubject, "%s", held)
	}
	return rows, decisions
}

// applyDeriveJoined prints what stopped the search for derivations that name a changed path. held is the text of the
// row those derivations owe, "" when they owe none: it waits for the comparison's answer.
func applyDeriveJoined(say func(kind, code, subject, format string, args ...any), ask applyDeriveAsk, joined ClassifyJoined, again string) (held string) {
	apply := applyForms{Base: ask.Base, Theirs: ask.Theirs, Carried: ask.Carried}.next(applyNextApply)
	switch {
	case joined.Unscoped != "":
		say(ApplyDecide, "artifact-derivations-unscoped", applyDeriveSubject,
			"%d recorded derivation(s) name a core path this pull changed (%d of %d markdown file(s) read), and whether any is of the current sprint or a living document is UNKNOWN: %s. Only those are this pull's to repair, so none is listed. Put right the current sprint's status file until `%s %s` answers, then run %s",
			joined.Hits, joined.Read, joined.Listed, joined.Unscoped, applyDeriveProgram, record.SprintIDVerb, apply)
	case joined.Unreadable != "" || len(joined.Moved) > 0 && joined.Read < joined.Listed:
		why := ""
		if joined.Unreadable != "" {
			why = ": " + joined.Unreadable
		}
		say(ApplyDecide, "artifact-derivations-unreadable", applyDeriveSubject,
			"%d of %d markdown file(s) of the current sprint and the living documents were read%s, so whether this pull stranded a recorded derivation is UNKNOWN. Make every markdown file under %s readable, then run %s",
			joined.Read, joined.Listed, why, applyDeriveSubject, apply)
	case len(joined.Moved) > 0 && joined.Hits > 0:
		return fmt.Sprintf("%d recorded derivation(s) in %d file(s) name a core path this pull CHANGED between %s and %s. Where the text moved, such a command goes on measuring whatever stands at the old path. Point each one the pull broke at the place core has now, at %s. The check compares each derivation before and after the pull: %s; exit 0 clears this row, exit 1 names each one the pull broke, exit 2 could not tell. One that failed before the pull is not this row's. One whose command is refused is listed and never cleared: judge it by hand.",
			joined.Hits, len(joined.Files), ask.Base, ask.Theirs, ask.Theirs, again)
	}
	return ""
}

// applyDeriveUnmeasured is why the comparison is no measurement, "" when it is one. cause is the word of a refusal.
// Only an exit that its rows bear out is an answer.
func applyDeriveUnmeasured(said applyDeriveSaid, lines []applyDeriveLine, fault string, joined ClassifyJoined) (why, cause string) {
	has := func(class string) bool {
		return slices.ContainsFunc(lines, func(l applyDeriveLine) bool { return l.Class == class })
	}
	ended := fmt.Sprintf("the comparison ended with %d", said.Exit)
	switch {
	case said.Failed != "":
		return "the comparison did not run to its end: " + said.Failed, ""
	case fault != "":
		return ended + ", and " + fault + applyDeriveFirst(said.Stderr), ""
	case has("REFUSED"):
		l := lines[slices.IndexFunc(lines, func(l applyDeriveLine) bool { return l.Class == "REFUSED" })]
		if said.Exit == 2 {
			cause = l.Key
		}
		return ended + " and refused: " + applyDeriveNamed(l.Key) + ": " + base.ShownName(l.Detail), cause
	case said.Exit == 0 && has("NEWLY-FAILING"):
		return ended + ", which says nothing is broken, and named a derivation that is", ""
	case said.Exit == 0 && !applyDeriveMeasured(lines, joined):
		return ended + " and did not say what it measured" + applyDeriveFirst(said.Stderr), ""
	case said.Exit == 0, said.Exit == 1 && has("NEWLY-FAILING") && applyDeriveVerdict(lines) == ClassifyDiffBroken:
		return "", ""
	case said.Exit == 1:
		return ended + ", which says something is broken, and its rows do not bear that out" + applyDeriveFirst(said.Stderr, said.Stdout), ""
	}
	return ended + " and gave no reason" + applyDeriveFirst(said.Stderr, said.Stdout), ""
}

// applyDeriveVerdict is the word of the row that closes a comparison, "" when it is not there once and last.
func applyDeriveVerdict(lines []applyDeriveLine) string {
	at := slices.IndexFunc(lines, func(l applyDeriveLine) bool { return l.Class == "VERDICT" })
	if at < 0 || at != len(lines)-1 {
		return ""
	}
	return lines[at].Key
}

// applyDeriveMeasured says whether the rows of an exit 0 bear it out: they close with that verdict. That no file holds
// a derivation is no measurement when the search found some.
func applyDeriveMeasured(lines []applyDeriveLine, joined ClassifyJoined) bool {
	return applyDeriveVerdict(lines) == ClassifyDiffNone &&
		(joined.Hits == 0 || !slices.ContainsFunc(lines, func(l applyDeriveLine) bool { return l.Class == "INFO" && l.Key == "join" }))
}

// applyDeriveFirst is the first three lines of what a program printed, to end a sentence with.
func applyDeriveFirst(texts ...[]byte) string {
	var first []string
	for _, t := range texts {
		for _, l := range strings.Split(string(t), "\n") {
			if l = base.TrimSpaceC(l); l != "" && len(first) < 3 {
				first = append(first, base.ShownName(l))
			}
		}
	}
	if len(first) == 0 {
		return ""
	}
	return ": " + strings.Join(first, " ")
}

// applyDeriveOfMoved says whether a refused derivation is one the search counted: its file is, and its command names
// a changed path, or is not shown.
func applyDeriveOfMoved(root string, joined ClassifyJoined, l applyDeriveLine) bool {
	file := l.Key
	if i := strings.LastIndexByte(file, ':'); i >= 0 {
		file = file[:i]
	}
	if !slices.Contains(joined.Files, file) && !slices.Contains(joined.Files, root+"/"+file) {
		return false
	}
	_, command, shown := strings.Cut(l.Detail, "  $ ")
	return !shown || slices.ContainsFunc(joined.Moved, func(p string) bool { return p != "" && strings.Contains(command, p) })
}

// applyDeriveNamed is a row's key in a list of keys.
func applyDeriveNamed(key string) string {
	if key == "" {
		return "(a row without a name)"
	}
	return base.ShownName(key)
}

const applyDeriveProgram = applyGoTreeRel + "/ai-dlc"

func applyDeriveOwedCheck() string { return applyDeriveProgram + " " + derive.OwedVerb }

func applyDeriveRecord() string { return applyDeriveDir + "owed-derivations.tsv" }

// applyDeriveWords is the comparison's arguments.
func applyDeriveWords(ask applyDeriveAsk) []string {
	return []string{"--dist", ask.Dist, "--base", ask.Base, "--theirs", ask.Theirs, "--record-owed", "--log-name", ask.Log}
}

// applyDeriveCommand is the comparison as a person runs it.
func applyDeriveCommand(ask applyDeriveAsk, more ...string) string {
	return NextStep(ClassifyDiffVerb, append(applyDeriveWords(ask), more...)...)
}
