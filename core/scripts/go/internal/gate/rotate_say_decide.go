package gate

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// rotateNoSprint stands for a sprint the caller must pick; --sprint refuses it.
const rotateNoSprint = "s<N>"

// rotateRange is a sprint's archive and the stamps of its oldest and newest verdict.
type rotateRange struct {
	Name     string // the directory's: s<N>
	N        int
	Min, Max string
}

// rotateHint is the one sprint a series can belong to and why, or "" and why none can be named. oldest is
// the series' oldest stamp, ranges the archives by number, closing the sprint the command was run for. An
// archive is taken to be whole, so a stamp after it belongs to a later sprint.
func rotateHint(id, oldest string, ranges []rotateRange, closing string) (sprint, why string) {
	var own []string
	for _, f := range strings.Split(id, "-") {
		if _, ok := rotateNumber(f); ok && !contains(own, f) {
			own = append(own, f)
		}
	}
	switch {
	case len(own) == 1:
		return own[0], "the id itself carries the token '" + own[0] + "'"
	case len(own) > 1:
		return "", "(" + strings.Join(own, ", ") + "): the id carries each of these tokens"
	case len(ranges) == 0:
		return "", "(.." + closing + "): there is no sprint archive yet, so any sprint up to " + closing + " is possible"
	case oldest == "":
		return "", "(no stamp): the name of a verdict of this series carries none"
	}
	last, holds := -1, []string(nil)
	for i, r := range ranges {
		if r.Min <= oldest {
			last = i
			if oldest <= r.Max {
				holds = append(holds, r.Name)
			}
		}
	}
	if last < 0 {
		return "", "(below " + ranges[0].Name + "): stamp " + oldest + " is older than every sprint archive"
	}
	below := ranges[last]
	switch {
	case len(holds) == 1 && holds[0] == below.Name:
		return below.Name, "stamp " + oldest + " falls inside " + below.Name + "'s archived range"
	case len(holds) > 0:
		return "", "(" + strings.Join(holds, ", ") + "): stamp " + oldest + " falls inside an archived range that another archive overlaps"
	}
	lo, top := below.N+1, 0
	where := "stamp " + oldest + " is "
	if last+1 < len(ranges) {
		above := ranges[last+1]
		top = above.N - 1
		where += "between " + below.Name + "'s archive and " + above.Name + "'s"
		if top < lo {
			return "", "(" + below.Name + ".." + above.Name + "): " + where + ", and no sprint lies between them"
		}
	} else {
		top, _ = rotateNumber(closing)
		where += "newer than " + below.Name + "'s archive, the newest, closing " + closing
		if top < lo {
			return "", fmt.Sprintf("(backfill below s%d): %s, which is not above it", lo, where)
		}
	}
	if top == lo {
		return fmt.Sprintf("s%d", lo), fmt.Sprintf("%s, and s%d is the only sprint in that window", where, lo)
	}
	return "", fmt.Sprintf("(s%d..s%d): %s", lo, top, where)
}

// rotateCommand is a rotation as a command to run; it names the state directory when this run was given one.
func rotateCommand(ask rotateAsk, words ...string) string {
	if ask.StateDir != "" {
		words = append(words, "--state-dir", ShellWord(ask.StateDir))
	}
	return Command(RotateVerb, words...)
}

// rotateSteps is one command for each series, in the order given, each with its hint.
func rotateSteps(ask rotateAsk, series []rotateSeries, ranges []rotateRange) (out []string) {
	for _, s := range series {
		sprint, why := rotateHint(s.ID, s.Oldest, ranges, ask.Sprint)
		if ask.Unread != "" {
			if sprint, why = rotateHint(s.ID, s.Oldest, nil, ask.Sprint); sprint == "" {
				why = "(the sprint archives cannot be read: " + ask.Unread + ")"
			}
		}
		note := "sprint is a HINT, not a finding: " + why
		if sprint == "" {
			sprint, note = rotateNoSprint, "NO HINT "+why+" -- pick the sprint"
		}
		out = append(out, "    "+rotateCommand(ask, "--sprint", sprint, "--series", quoteShell(s.ID)), "        "+note)
	}
	return out
}

// rotatePaths is the files of the series, one indented line each.
func rotatePaths(dir string, series []rotateSeries) (out []string) {
	for _, s := range series {
		for _, f := range s.Files {
			out = append(out, "    "+base.ShownName(dir+"/"+f))
		}
	}
	return out
}

// rotateWarnText names the series that stay live though this run goes on.
func rotateWarnText(ask rotateAsk, dir string, series []rotateSeries, ranges []rotateRange) []string {
	files := rotatePaths(dir, series)
	out := append([]string{fmt.Sprintf("WARN -- %d verdict(s) carry a gate_series_id no --sprint selects and stay live:", len(files))}, files...)
	out = append(out, "  This run still proceeds. To move them, run each command below (a dry run), confirm",
		"  its sprint, then add --apply, in the order printed:")
	return append(out, rotateSteps(ask, series, ranges)...)
}

// rotateFailText refuses a sprint that selects nothing while a series no --sprint selects fails.
func rotateFailText(ask rotateAsk, dir string, series []rotateSeries, ranges []rotateRange) []string {
	files := rotatePaths(dir, series)
	out := append([]string{fmt.Sprintf("REFUSED -- no verdict names %s, and %d verdict(s) carry a gate_series_id no --sprint", ask.Sprint, len(files)),
		"  selects, in a series whose newest member fails, so this sprint's verdicts may be among them:"}, files...)
	out = append(out, "  Nothing written.", "",
		"  THE REMEDY IS ONE --series MOVE PER ID. Run each command below as printed (a dry run), confirm its",
		"  sprint, then add --apply, in the order printed. A line marked NO HINT names no sprint: ask the",
		"  operator which sprint it belongs to, with the sprint you recommend badged (Recommended) and the",
		"  verdict path printed above cited as the premise:")
	out = append(out, rotateSteps(ask, series, ranges)...)
	return append(out, "  Then re-run this command. Report the writer that stamped these ids: it will keep producing",
		"  verdicts no --sprint can move.")
}

// rotateStrandText refuses a rotation that leaves a stranded verdict as the live pass.
func rotateStrandText(ask rotateAsk, dir string, left rotateVerdict, how rotateStrand) []string {
	why := "it carries no gate_series_id"
	if left.Series != "" {
		why = "its gate_series_id '" + left.Series + "' matches no --sprint selector"
	}
	out := []string{"REFUSED -- this rotation would strand a FAILing verdict no --sprint can move.",
		"  Newest verdict left in '" + base.ShownName(dir) + "' after this move:",
		"    " + base.ShownName(left.Stem) + " -- " + why + "; FAILed check(s): " + strings.Join(left.Fails, " "),
		"  It is or would become the live pass and deny artifact edits, and no later rotation of a sprint",
		"  would clear it. Nothing written.", ""}
	stamped := "'<gate_type>-s<N>-" + left.Stamp + "'"
	switch {
	case how == rotateTied:
		out = append(out, "  A verdict this run would move fails too and has the same stamp, so neither can leave before the",
			"  other. THE REMEDY IS TO RE-STAMP the verdict named above: set its gate_series_id to",
			"  "+stamped+" with the sprint it belongs to, then re-run this command.")
	case left.Series == "":
		out = append(out, "  THE REMEDY IS TO ROTATE THE PRE-SERIES VERDICTS OUT, then re-run this command:",
			"    "+rotateCommand(ask, "--legacy-through", left.Stamp, "--apply"))
	default:
		out = append(out, "  THE REMEDY IS TO MOVE THAT SERIES BY ITS EXACT ID into the sprint it belongs to, then re-run this",
			"  command:",
			"    "+rotateCommand(ask, "--sprint", rotateNoSprint, "--series", quoteShell(left.Series), "--apply"),
			"  Or re-stamp that verdict's gate_series_id as "+stamped+". Either way, report the writer that",
			"  stamped it: it will keep producing verdicts no --sprint can move.")
	}
	return append(out, "", "  A sidecar does not lift this: a repair or authorization record beside the verdict is not read here.")
}
