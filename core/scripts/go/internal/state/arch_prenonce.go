package state

import (
	"bytes"
	"errors"
	"fmt"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// ArchPrenonceVerb checks the records' form before the architecture gate opens.
const ArchPrenonceVerb = "architecture prenonce"

func init() {
	base.Register(base.Verb{Name: ArchPrenonceVerb, Usage: "--sprint <N> [--pending P] [--root D]", Run: ArchPrenonce})
}

// ArchPrenonce runs three arms and prints one line for each. One that could not be judged is PENDING:
// the verb then answers 2 when the arm's rule refused what it was given and no arm failed, and holds nothing when
// this verb found the arm's input absent or not to be opened. One with nothing to judge is NOT-APPLICABLE.
func ArchPrenonce(w base.World, args []string) base.Result {
	given, ok := archArgs(args, []string{"--sprint", "--pending", "--root"}, nil)
	if !ok || !retroSprintOK(given["--sprint"]) {
		return base.Usage(w, ArchPrenonceVerb)
	}
	asked := w
	w = retroWorld(w)
	project := w // whose status set judges the escalation file, also when --root names another tree
	if d := given["--root"]; d != "" {
		at := retroAbs(w, d)
		if is, err := retroIsDir(w, at); err != nil || !is {
			return base.Refuse(w, "%s: %s is not a directory", ArchPrenonceVerb, base.ShownName(d))
		}
		at, err := base.PhysicalPath(w.FS, w.Cwd, at)
		if err != nil {
			return retroCannot(w, ArchPrenonceVerb, err)
		}
		w.Root = at
		w.Layout = base.LayoutOf(at, func(p string) (exists, dir bool) {
			st, err := w.FS.Stat(p)
			return err == nil, err == nil && st.IsDir
		})
		w = retroWorld(w)
	}
	// The arm on the snapshot asks git. It says itself that the tree has no repository, unless the caller's GIT_DIR names
	// one: that is another project's.
	asked.Root = w.Root
	_, err := retroGit(w, "rev-parse", "--git-dir")
	repo := err == nil // nothing below writes, so the arm on the snapshot does not ask again
	if repo {
		if _, no := retroOwn(asked, ArchPrenonceVerb); no != nil {
			return *no
		}
	} else if out := asked.Run(base.Cmd{Dir: w.Root, Argv: []string{"git", "rev-parse", "--absolute-git-dir"}, Unset: base.GitVars()[1:]}); out.Err == nil && out.Exit == 0 {
		return retroCannot(w, ArchPrenonceVerb, fmt.Errorf("the environment's GIT_DIR names a git repository, and %s is in none", base.ShownName(w.Root)))
	}
	n, pending := given["--sprint"], retroAt(w, "docs/escalations/pending"+".md")
	if p := given["--pending"]; p != "" {
		pending = retroAbs(w, p)
	}
	judged, failed, refused := false, false, false
	say := func(arm, verdict, rest string) {
		fmt.Fprintf(w.Stdout, "%s %s: %s\n", arm, verdict, rest)
		judged = judged || verdict == "PASS" || verdict == "FAIL"
		failed = failed || verdict == "FAIL"
	}
	text, found, err := retroRead(w, pending)
	switch {
	case err != nil:
		say("E1", "PENDING", retroSaid(err))
		say("E2", "PENDING", "the file could not be read")
	case !found:
		say("E1", "NOT-APPLICABLE", "no "+base.ShownName(pending))
		say("E2", "NOT-APPLICABLE", "no "+base.ShownName(pending))
	default:
		if examined, bad := archPrenonceScan(string(text), n); examined == 0 {
			say("E1", "NOT-APPLICABLE", "examined 0 entries carrying S"+n)
		} else if len(bad) > 0 {
			say("E1", "FAIL", fmt.Sprintf("%d of %d S%s entries without exactly one **Status:** line", len(bad), examined, n))
			archShow(w, bad, 20)
		} else {
			say("E1", "PASS", fmt.Sprintf("examined %d S%s entries", examined, n))
		}
		if lacks := archStatusLacks(project); lacks != "" {
			say("E2", "PENDING", lacks)
		} else if archArm(project, say, "E2", checks.EscStatus, []string{pending}, func(r base.Result, said []string) string {
			if len(said) == 0 {
				return ""
			}
			return retroCut(said[len(said)-1], 120)
		}) {
			refused = true
		}
	}
	if lacks := archSnapshotLacks(w, repo); lacks != "" {
		say("E3", "PENDING", lacks)
	} else if archArm(w, say, "E3", checks.Conserve, nil, func(r base.Result, _ []string) string {
		text := "lines_removed " + r.Values["lines_removed"]
		if n, ok := r.Values["lines_destroyed"]; ok {
			text += " lines_destroyed " + n
		}
		return text
	}) {
		refused = true
	}
	switch {
	case failed:
		return retroAnswer(1, "failed")
	case refused: // the input is there and its rule would not judge it
		return base.Refuse(w, "%s: a rule refused its input; repair the file the PENDING line names, or remove the directory that stands in its place, then run it again", ArchPrenonceVerb)
	case !judged:
		return base.Result{Status: "SKIP", Reason: "empty", Values: map[string]string{"outcome": "none"}}
	}
	return retroAnswer(0, "passed")
}

// archStatusLacks says why no status set can be had, "" when a rules file is there to read.
func archStatusLacks(w base.World) string {
	const rules = "core/skills/ai-dlc/" + "escalations" + ".md"
	for _, layout := range []base.Layout{base.Distribution, base.Installed} {
		p, ok := base.InLayout(layout, rules)
		if !ok {
			continue
		}
		if _, err := w.FS.Lstat(retroAt(w, p)); base.NothingThere(err) {
			continue
		}
		if st, err := w.FS.Stat(retroAt(w, p)); err == nil && st.IsRegular {
			if _, err := w.FS.ReadFile(retroAt(w, p)); err != nil {
				return retroSaid(err)
			}
		}
		return "" // the rule says what it holds
	}
	if w.Env("AI_DLC_ESCALATIONS_MD") != "" {
		return "" // a set was named elsewhere: the rule reads none from there and refuses
	}
	return "the project has no escalation rules file, which gives the status set"
}

// archSnapshotLacks says what the snapshot's rule has nothing to measure with, "" when it can be asked. An input
// that is there and is no plain file is the rule's to refuse. repo says that git has named w's
// repository; without it git is asked.
func archSnapshotLacks(w base.World, repo bool) string {
	if !repo {
		if _, err := retroGit(w, "rev-parse", "--git-dir"); err != nil {
			return "there is no git repository: " + retroSaid(err)
		}
	}
	unread := func(path string) (data []byte, there bool, why string) {
		if st, err := w.FS.Stat(path); err != nil || !st.IsRegular {
			return nil, false, ""
		}
		data, err := w.FS.ReadFile(path)
		if err != nil {
			return nil, true, retroSaid(err)
		}
		return data, true, ""
	}
	_, there, why := unread(record.OutputPath(w, record.SnapshotName))
	if !there || why != "" {
		return why
	}
	metrics, there, why := unread(record.GatelogMetricsPath(w))
	if !there || why != "" {
		return why
	}
	if !bytes.Contains(metrics, []byte(`"sha"`)) {
		return "the gate metrics name no commit"
	}
	if _, err := retroGit(w, "rev-parse", "--verify", "-q", "HEAD^{commit}"); err != nil {
		return "the repository has no commit yet"
	}
	return ""
}

func archShow(w base.World, lines []string, most int) {
	for i, l := range lines {
		if i == most {
			fmt.Fprintf(w.Stdout, "  … and %d more\n", len(lines)-most)
			return
		}
		fmt.Fprintln(w.Stdout, l)
	}
}

// archArm asks one rule and says its answer. refused is true when the rule could not judge what it was given.
func archArm(w base.World, say func(arm, verdict, rest string), arm string, rule func(base.World, []string) base.Result, args []string, passed func(base.Result, []string) string) (refused bool) {
	r := retroCall(w, rule, args...)
	said := retroLines(string(r.Printed) + string(r.PrintedErr))
	for _, f := range r.Findings {
		said = append(said, base.FindingLine(f))
	}
	switch {
	case r.Exit == 0 && r.Status == "SKIP":
		say(arm, "NOT-APPLICABLE", r.Reason)
	case r.Exit == 0:
		say(arm, "PASS", passed(r, said))
	case r.Exit == 1:
		say(arm, "FAIL", "")
		archShow(w, said, 16)
	default:
		why := errors.New("it could not be evaluated")
		if len(said) > 0 {
			why = fmt.Errorf("it could not be evaluated: %s", base.TrimSpaceC(said[0])) // whole: it names the file
		}
		say(arm, "PENDING", base.ShownName(why.Error()))
		return true
	}
	return false
}
