package extract

import (
	"regexp"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/hooks"
)

// The names the pipeline's programs had before they were Go. This file and oldnames_decide_test.go are the only places
// that know them. Both are deleted after the last sprint that used them has been read again: BL-1578, work item 6.

var (
	oldSaysOpened = regexp.MustCompile(`gate-checkpoint: (?:re-)?opened ([A-Za-z0-9_-]+)`)
	oldSaysClosed = regexp.MustCompile(`gate-checkpoint: closed ([A-Za-z0-9_-]+)`)
	oldSaysCommit = regexp.MustCompile(`(?m)^\[[^\]\n]+ [0-9a-f]{7,}\]`)
	// Before 0.1348.0 the program said no more of a gate 3 than where its plan is; the nonce is in the plan.
	oldSaysPlan = regexp.MustCompile(`(?m)^\S*/gate-transition/[^/\s]+-g3-p[0-9]+\.plan$(?:\nlead rows owed at ([A-Za-z0-9_-]+):)?|^lead rows owed at ([A-Za-z0-9_-]+):`)
	oldPrograms = `(?:snapshot-update|story-transition|gate-checkpoint|gate-run|gate-transition|merge-review-shards|deploy-validate-run|retro-close)\.sh`
	oldCloseRE  = regexp.MustCompile(`^[^\n]*[Ss]print ([0-9]+) closed`)
)

// gateThreePlan gives a gate 3 the lines of the old program.
func gateThreePlan(deeds []deed) []deed {
	for i := range deeds {
		deeds[i].Says = oldSaysPlan
	}
	return deeds
}

// oldDeeds reads one simple command that is not the Go program.
func oldDeeds(s hooks.FrameShellSeg) []deed {
	if len(s.Words) < 2 {
		return nil
	}
	var args []string
	has := map[string]bool{}
	for _, w := range s.Words[1:] {
		args = append(args, w.Text)
		has[w.Text] = true
	}
	old := func(all ...deed) []deed {
		for i := range all {
			all[i].Old = true
		}
		return all
	}
	paused := deed{Kind: factPause, Says: saysPaused, Maybe: true}
	switch s.Prog() {
	case "snapshot-update.sh":
		return old(append(stepDeeds(args), maybeStep(s.Words[1:])...)...)
	case "story-transition.sh":
		return old(stepDeeds(args)...)
	case "gate-checkpoint.sh":
		if has["close"] {
			return old(deed{Kind: factClose, Nonce: option(args, "--nonce"), Says: oldSaysClosed})
		}
		if has["open"] {
			return old(deed{Kind: factOpen, Nonce: option(args, "--nonce"), Says: oldSaysOpened})
		}
	case "gate-run.sh":
		d := deed{Gate: option(args, "--gate"), Step: stepName(option(args, "--step"))}
		switch args[0] {
		case "arms":
			d.Kind, d.Says = factOpen, saysArms
			return old(d)
		case "close":
			d.Kind, d.Nonce, d.Says = factClose, option(args, "--nonce"), saysClose
			return old(d)
		}
	case "gate-transition.sh":
		return old(gateThreePlan(gateThreeOf(args))...)
	case "merge-review-shards.sh": // given the transcripts, it starts the gate 3 of a story that is ready
		if !has["--check-shard"] && args[0] != "--record-run" && mayTranscripts(args) { // these two start none
			return old(gateThreePlan([]deed{gateThree(true)})...)
		}
	case "deploy-validate-run.sh":
		switch args[0] {
		case "enter":
			return old(deed{Kind: factStep, Step: "deploy-validate", Says: saysPosition})
		case "route", unread: // no other verb of it writes a step
			return old(deed{Kind: factStep, Says: saysPosition, Maybe: true})
		}
	case "retro-close.sh":
		switch args[0] {
		case "finish":
			n := 0
			if len(args) > 1 {
				n = sprintNumber(args[1])
			}
			return old(deed{Kind: factEnd, Sprint: n, Says: saysFinished}, deed{Kind: factStep, Step: retroStep, Says: saysFinished}, paused)
		case "blocked":
			return old(paused)
		}
	case "handoff-run.sh":
		switch args[0] {
		case "finish":
			return old(deed{Kind: factPause, Says: saysPaused})
		case "blocked":
			return old(paused)
		case "clear-pause":
			return old(deed{Kind: factUnpause, Says: saysCleared})
		}
	case "git":
		// The close of a sprint was a commit the lead typed. Only its subject counts. Another commit says the same line.
		sub, _, rest, ok := hooks.FrameShellGit(s)
		if !ok || sub != "commit" {
			return nil
		}
		other := old(deed{Kind: factNone, Says: oldSaysCommit})
		for i, w := range rest {
			subject := ""
			switch {
			case i > 0 && len(rest[i-1].Text) > 1 && rest[i-1].Text[0] == '-' && rest[i-1].Text[1] != '-' && rest[i-1].Text[len(rest[i-1].Text)-1] == 'm':
				subject = w.Text
			case i > 0 && rest[i-1].Text == "--message":
				subject = w.Text
			default:
				continue
			}
			if m := oldCloseRE.FindStringSubmatch(base.TrimLeftSpaceC(subject)); m != nil {
				first, _, _ := strings.Cut(subject, "\n")
				return old(deed{Kind: factEnd, Sprint: sprintNumber(m[1]), Says: oldSaysCommit, Subject: first})
			}
			return other
		}
		return other
	}
	return nil
}

// commitShown is what shows that a close commit was made when only the last line of what git printed is seen, and a log
// follows at once: the end of a commit's summary, which git prints for a commit that it made, and below it the log's newest
// line with this subject. nil when something else in the command may have printed such an end.
func commitShown(segs []hooks.FrameShellSeg, f files, d deed) *regexp.Regexp {
	i := d.Run
	if d.Subject == "" || !strings.HasPrefix(segs[i].Raw, "git commit ") || i+2 >= len(segs) || !strings.HasPrefix(segs[i].After, "|") || segs[i].After == "||" || !lastRE.MatchString(segs[i+1].Raw) || !logRE.MatchString(segs[i+2].Raw) {
		return nil
	}
	quietGit := func(s hooks.FrameShellSeg) bool {
		sub, _, _, ok := hooks.FrameShellGit(s)
		return ok && sub != "commit" && gitSilent[sub]
	}
	for j, p := range f.parts {
		if f.showsOwn(j) {
			continue
		}
		if s := p.seg; (j < i || j > i+2) && p.out == "" && !silent[s.Prog()] && !quietGit(s) && (s.Prog() != "" || inShell(s)) {
			return nil
		}
	}
	return regexp.MustCompile(`(?m)^ ?(?:[0-9]+ files? changed[^\n]*|(?:create|delete) mode [0-7]{6} [^\n]*)\n[0-9a-f]{7,40} (?:\([^)\n]*\) )?` +
		regexp.QuoteMeta(d.Subject) + `$`)
}

var (
	// lastRE is a tail of one line.
	lastRE = regexp.MustCompile(`^tail (?:-n ?|-|--lines=)1$`)
	// logRE is a log that begins with the newest commit, a line for each: nothing in it picks some of them.
	logRE = regexp.MustCompile(`^git log(?: (?:--oneline|-n ?[0-9]+|-[0-9]+|--format=['"]%h %s['"]))+$`)
)

// showsOwn says whether the part i only shows files that the line itself wrote before it: each with a plain command that
// surely ran, is given no file by `<`, is not known to print other files and is not git, and with nothing between the two
// that could write.
func (f files) showsOwn(i int) bool {
	p := f.parts[i]
	if !showers[p.seg.Prog()] || len(p.shows) == 0 {
		return false
	}
	return !slices.ContainsFunc(p.shows, func(n string) bool {
		wrote := false
		for j, o := range f.parts[:i] {
			if o.seg.Bg { // it can still write
				return true
			}
			to, from := false, false
			for _, r := range o.seg.Redirs {
				to, from = to || strings.Contains(r.Op, ">"), from || strings.HasPrefix(r.Op, "<") || r.Op == ">>" && r.Fd != "2" || r.Op == "&>>"
			}
			switch prog := o.seg.Prog(); {
			case o.into == n:
				sure := !isGroup(f.parts, j) && (o.seg.Before == "" || o.seg.Before == ";" || o.seg.Before == "\n")
				wrote = sure && !from && !reads(o.seg) && namedRE.MatchString(prog) && !gitRE.MatchString(o.seg.Raw)
			case to || !showers[prog] && !still[prog]:
				wrote = false
			}
		}
		return !wrote || n == unread
	})
}

var (
	// showers print nothing but lines of the files that they name: grep can name a pattern so, awk print a text of its own.
	showers = map[string]bool{"head": true, "tail": true, "cat": true}
	// still is programs that write no file but by a redirection; an assignment alone has no name.
	still = map[string]bool{"": true, "echo": true, "printf": true, "test": true, "[": true, "cd": true, "true": true, ":": true}
	// namedRE is a program that the line names, not a variable.
	namedRE = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
	// gitRE is git as a word of its own, also one that another program starts.
	gitRE = regexp.MustCompile(`(?:^|[^A-Za-z0-9_.-])git(?:[^A-Za-z0-9_./-]|$)`)
)

// oldWaits says whether the program only waits for the files that it is given: a mark it writes into them.
func oldWaits(s hooks.FrameShellSeg) bool {
	return s.Prog() == "wait-for-deliverable.sh" && !slices.ContainsFunc(s.Words, func(w hooks.FrameShellWord) bool {
		return strings.HasPrefix(w.Text, "--mark") || strings.Contains(w.Text, unread)
	})
}

// mergeTakes is how many values stand behind an option of the old review program.
var mergeTakes = map[string]int{"--gate": 1, "--out": 1, "--check-serial": 1, "--check-shard": 1, "--read-verdict": 1, "--next-gate3": 1, "--findings": 1,
	"--story": 1, "--sprint-dispatched": 1, "--range": 2, "--lead-range": 2, "--freeze-check": 2, "--record-dispatch": 2, "--freeze-story": 3}

// mayTranscripts says whether the old review program is given the transcripts, or may be by a word that the line does not
// tell. Such a word is no option where an option's value stands.
func mayTranscripts(args []string) bool {
	values := 0
	for _, a := range args {
		switch {
		case a == "--transcript-dir":
			return true
		case strings.HasPrefix(a, "--"): // also where a value is missing: one unquoted word can have held two
			values = mergeTakes[a]
		case values > 0:
			values--
		case a == unread:
			return true
		}
	}
	return false
}
