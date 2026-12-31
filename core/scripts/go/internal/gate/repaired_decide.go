package gate

// A check that was repaired after its suppression ran out. Check 2t stays red while the newest metrics row of
// the check is a failure, and only a close writes metrics, so the gate that is to record the repair names the
// check: the expired lifetime is set aside at arms, row 2t waits, and close answers it once the adjudicator has
// passed the check.

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// checkSuppressions is the core check on suppression lifetimes.
const checkSuppressions = "2t"

// armsRepairedFlag names a repaired check to a gate's first half.
const armsRepairedFlag = "--repaired"

// closeSkipped opens the evidence of a check the adjudicator did not judge.
const closeSkipped = "SKIPPED:"

// armsRepairedWrong is why a gate cannot take these repaired checks, "" when it can: each is a core row the
// adjudicator judges at this gate, and the gate has check 2t. Gate 3 has no row 2t: it takes them from the
// transition alone, which byTransition says, and which has held its story to the ones each check is held for.
func armsRepairedWrong(g GateRows, repaired []string, byTransition bool) string {
	if len(repaired) == 0 {
		return ""
	}
	switch {
	case g.ID == GateImplementation3 && !byTransition:
		return armsRepairedFlag + " is not taken at " + GateImplementation3 + " from this verb: a repair there is of one story, and the transition holds it to the stories the check is held for: " +
			Command(TransitionVerb, "<story>", "3", armsRepairedFlag, "<id>", "-C", "<worktree>", "--base", "<sha>", "--sprint", "<N>", "--story-file", "<path>", "--transcript-dir", "<dir>")
	case g.ID != GateImplementation3 && !slices.ContainsFunc(g.Rows, func(r Row) bool { return r.ID == checkSuppressions }):
		return fmt.Sprintf("%s is not taken at %s, which has no check %s", armsRepairedFlag, g.ID, checkSuppressions)
	}
	return armsRepairedRows(g, repaired)
}

// armsRepairedRows is why these are not all core rows an adjudicator judges at the gate, "" when they are.
func armsRepairedRows(g GateRows, repaired []string) string {
	for _, id := range repaired {
		if !slices.ContainsFunc(g.Rows, func(r Row) bool { return r.ID == id && r.Kind == KindJudgment }) {
			return fmt.Sprintf("%s %s: it is no core check that an adjudicator judges at %s, and no other can be recorded as repaired", armsRepairedFlag, base.ShownName(id), g.ID)
		}
	}
	return ""
}

// armsStoryless is the named checks whose newest failing row names no story: a story's PASS would clear that row
// too, so no story's repair of such a check is taken.
func armsStoryless(repaired []string, aside []checks.SuppressAside) (out []string) {
	for _, id := range repaired {
		if slices.ContainsFunc(aside, func(a checks.SuppressAside) bool { return a.Check == id && a.Story == "" }) {
			out = append(out, id)
		}
	}
	return out
}

// armsNotHeld is the named checks whose expired suppression is not held by this story of this sprint: a gate 3
// records a repair of its own story alone.
func armsNotHeld(repaired []string, aside []checks.SuppressAside, sprint int, story string) (out []string) {
	for _, id := range repaired {
		if story == "" || !slices.ContainsFunc(aside, func(a checks.SuppressAside) bool {
			return a.Check == id && record.StoryKey(a.Story) == record.StoryKey(story) && a.Sprint == sprint
		}) {
			out = append(out, id)
		}
	}
	return out
}

// armsRepairedNotes is a line for each check whose expired suppression was set aside: the failing row behind it,
// beside the stories this gate judges.
func armsRepairedNotes(aside []checks.SuppressAside, stories []string, root string) (notes []string) {
	var named []string
	for _, s := range stories {
		named = append(named, armsRoot(s, root))
	}
	judged := strings.Join(named, " ")
	if judged == "" {
		judged = "none"
	}
	for _, a := range aside {
		of := ""
		if a.Story != "" {
			of = " of story " + base.ShownName(a.Story)
		}
		note := oneLine(fmt.Sprintf("NOTE check %s: its expired suppression is set aside on %s. Its failing row%s was recorded at %s by a %s gate; this gate judges the stories: %s",
			a.Check, armsRepairedFlag, of, a.At, a.Gate, judged))
		if !slices.Contains(notes, note) {
			notes = append(notes, note)
		}
	}
	return notes
}

// armsNoExpiry is the named checks that have no expired suppression to set aside.
func armsNoExpiry(repaired []string, aside []checks.SuppressAside) (out []string) {
	for _, id := range repaired {
		if !slices.ContainsFunc(aside, func(a checks.SuppressAside) bool { return a.Check == id }) {
			out = append(out, id)
		}
	}
	return out
}

// repairedWords is the words that name these repaired checks to a gate's first half.
func repairedWords(repaired []string) (words []string) {
	for _, id := range repaired {
		words = append(words, armsRepairedFlag, ShellWord(id))
	}
	return words
}

// closeRepairedRecordWrong is why a run record's repaired checks are not ones a gate's first half leaves, "" when
// they are. judged is the record's judgment rows.
func closeRepairedRecordWrong(r record.GateRun, judged []string) string {
	if len(r.Repaired) == 0 {
		return ""
	}
	if r.Gate != GateImplementation3 && !slices.ContainsFunc(r.Rows, func(row record.GateRunRow) bool { return row.ID == checkSuppressions }) {
		return "it names repaired checks and has no row " + checkSuppressions
	}
	for _, id := range r.Repaired {
		if !contains(judged, id) || slices.ContainsFunc(r.Ext, func(e record.GateRunExt) bool { return e.ID == id }) {
			return fmt.Sprintf("it names %q as repaired, which is no core judgment row of it", id)
		}
	}
	return ""
}

// closeUnrepaired is why the verdict does not show the repaired checks as repaired, "" when it does: each reads
// exactly PASS, and was judged, not skipped.
func closeUnrepaired(repaired []string, v record.AdjudVerdict) string {
	var wrong []string
	for _, id := range repaired {
		found := false
		for _, r := range v.Verdicts {
			if r.CheckID.Text != id {
				continue
			}
			found = true
			own := strings.TrimLeftFunc(checks.AdjudEvidenceOwn(strings.TrimLeftFunc(r.Evidence.Text, base.IsSpaceEither)), base.IsSpaceEither)
			switch {
			case !r.Verdict.Is(resPass):
				wrong = append(wrong, fmt.Sprintf("check %s reads %s", id, r.Verdict.Text))
			case strings.HasPrefix(own, closeSkipped):
				wrong = append(wrong, fmt.Sprintf("check %s was skipped: its evidence opens with %s", id, closeSkipped))
			}
		}
		if !found {
			wrong = append(wrong, "check "+id+" has no row")
		}
	}
	if wrong == nil {
		return ""
	}
	return "a repaired check is recorded only by the verdict PASS on evidence of a judgement: " + strings.Join(wrong, "; ")
}

// closeLacks is the flags the rows of the gate ask for and a close does not know, each with a slot named for it.
// Which of them a gate needs is read from its rows; flags is the words the close has.
func closeLacks(g GateRows, flags []string) (words []string) {
	for _, f := range [][2]string{{"SERIES", "series"}, {"TRANSCRIPT", "transcript"}, {"TRANSCRIPT_DIR", "transcript-dir"},
		{"BASE", "base"}, {"SHA", "sha"}, {"WORKTREE", "worktree"}, {"REVIEW", "review"}} {
		asks := slices.ContainsFunc(g.Rows, func(row Row) bool { return row.Kind == KindScript && asksFor(row.Args, f[0]) })
		if asks && !slices.Contains(flags, "--"+f[1]) {
			words = append(words, "--"+f[1], "<"+f[1]+">")
		}
	}
	return words
}

// closeUnrepairedFix is what to do then. The verdict of a nonce is fixed, so the gate is opened again: with the
// same checks named after they are repaired, or on fresh authority without them. flags is what the close knows of
// the first run's own words; what the gate's rows ask for beyond them is printed as a slot.
func closeUnrepairedFix(g GateRows, run record.GateRun, flags []string) string {
	words := []string{"--gate", ShellWord(run.Gate), "--sprint", ShellWord(run.Sprint), "--step", ShellWord(run.Step)}
	words = append(words, flags...)
	lacks := closeLacks(g, flags)
	words = append(words, lacks...)
	fill := ""
	if len(lacks) > 0 {
		fill = "Fill each <name> in either command. "
	}
	if slices.Contains(lacks, "--series") {
		fill += "Write --series once for EVERY series of the first run, each with its own value: a series left out is not judged. "
	}
	with := Command(ArmsVerb, append(slices.Clone(words), repairedWords(run.Repaired)...)...)
	without := Command(ArmsVerb, words...)
	return "the verdict of this nonce is fixed, so the same close cannot pass. " + fill + "Repeat any other flag of the gate's first run in either command. " +
		"Repair the check and open the gate again: " + with + " ; " +
		"or file a fresh SUPPRESSED entry in " + pendingFile + " on fresh operator authorization and open it without the flag: " + without
}

// closeUnrepairedThree is closeUnrepairedFix at gate 3, which the transition opens again. story is the story
// file from the project's root, transcripts the directory the close was given, index and pass those of the plan
// at this nonce; "" leaves a slot for any of them.
func closeUnrepairedThree(run record.GateRun, story, transcripts, index, pass string) string {
	if index == "" {
		index = run.Story
	}
	words := []string{"<story>", "3", "--pass", "<pass>"}
	if pass != "" {
		words[3] = ShellWord(pass)
	}
	if index != "" {
		words[0] = ShellWord(index)
	}
	file := "<path>"
	if story != "" {
		file = ShellWord(story)
	}
	dir := "<dir>"
	if transcripts != "" {
		dir = ShellWord(transcripts)
	}
	words = append(words, "-C", "<worktree>", "--base", "<sha>", "--sprint", ShellWord(run.Sprint), "--story-file", file, "--transcript-dir", dir)
	with := Command(TransitionVerb, append(slices.Clone(words), repairedWords(run.Repaired)...)...)
	return "the verdict of this nonce is fixed, so the same close cannot pass. Fill each <name> in either command. " +
		"Repair the check, commit, pin gate 2 again and run: " + with + " ; " +
		"or file a fresh SUPPRESSED entry in " + pendingFile + " on fresh operator authorization and run it without the flag: " + Command(TransitionVerb, words...)
}
