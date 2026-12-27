package state

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

const sessionCheck = "check"

// SessionPreflight runs the checks a snapshot must pass before a session is resumed from it, in order, and
// stops at the first that fails: exit 1, one line on standard output that names the check, what it found
// and the replies that are open, and the check's number in Values. Check 2, the reading of the snapshot
// itself, is the lead's. It writes nothing. What cannot be read is exit 2 and never a failed check.
func SessionPreflight(w base.World, args []string) base.Result {
	const verb = SessionPreflightVerb
	root, today := "", ""
	for ; len(args) > 0; args = args[2:] {
		if len(args) == 1 || args[1] == "" {
			return base.Usage(w, verb)
		}
		switch args[0] {
		case "--root":
			root = args[1]
		case "--today":
			today = args[1]
		default:
			return base.Usage(w, verb)
		}
	}
	refuse := func(format string, a ...any) base.Result { return sessionCannot(w, verb+": "+format, a...) }

	at := w // the World whose project is looked at
	if root != "" {
		p, err := base.PhysicalPath(w.FS, w.Cwd, root)
		if err != nil {
			return refuse("--root %s: %v", root, err)
		}
		if st, err := w.FS.Stat(p); err != nil || !st.IsDir {
			return refuse("--root %s is not a directory", root)
		}
		at.Root = p
		at.Layout = base.LayoutOf(p, func(p string) (exists, isDir bool) {
			st, err := w.FS.Stat(p)
			return err == nil, err == nil && st.IsDir
		})
	}
	// The project's own branch is asked for below (check 5), and a GIT_DIR of another repository would answer for it.
	own, err := base.OwnGitWorld(at, at.Root)
	if err != nil {
		return refuse("%v", err)
	}
	snapshot := record.SnapshotPath(at)
	st, err := w.FS.Stat(snapshot)
	if err != nil || !st.IsRegular {
		return refuse("no readable snapshot at %s", snapshot)
	}
	text, err := w.FS.ReadFile(snapshot)
	if err != nil {
		return refuse("no readable snapshot at %s: %v", snapshot, err)
	}
	if today == "" {
		today = w.Now().UTC().Format("2006-01-02")
	}
	doc := record.SnapshotParse(text)

	fail := func(check, name, replies, format string, a ...any) base.Result {
		fmt.Fprintf(w.Stdout, "PREFLIGHT FAIL check %s %s: %s | replies: %s\n", check, name, fmt.Sprintf(format, storyShown(a)...), replies)
		return base.Result{Exit: 1, Values: map[string]string{sessionCheck: check}}
	}
	info := func(format string, a ...any) { fmt.Fprintf(w.Stdout, "PREFLIGHT INFO "+format+"\n", storyShown(a)...) }

	// 1: the snapshot is within its budget.
	var said, refused bytes.Buffer
	bw := at
	bw.Stdout, bw.Stderr = &said, &refused
	switch res := sessionArtifactBudget(bw, record.SnapshotName); {
	case res.Exit == 1:
		return fail("1", "snapshot-budget", "apply the trim remedy the verdict names yourself and run this again; if it still fails: archive, abort, or name what to move",
			"the artifact budget rule refuses: %s", sessionBudgetLines(res.Findings, refused.String()))
	case res.Exit != 0 || res.Status != "": // a SKIP measured nothing: the snapshot went away
		return refuse("check 1 could not run: %s", sessionLinesText(base.TrimSpaceC(refused.String())))
	default:
		for _, l := range sessionUnjudged(res.Values["unjudged"], refused.String()+said.String()) {
			info("check 1 snapshot-budget: %s", l)
		}
	}

	// 3: the sections are there.
	if missing := sessionMissing(doc.Lines); len(missing) > 0 {
		return fail("3", "sections", "archive, edit, abort", "snapshot is missing section(s): %s", strings.Join(missing, ", "))
	}

	// 4: the step file it stands in is one of ours.
	const stepReplies = "archive, override <correct-step-file>, abort"
	step := record.SnapshotStepFile(doc)
	if step.Ambiguous {
		return fail("4", "step-file", stepReplies, "the Pipeline Position names two different step files: %s", strings.Join(step.Names, " "))
	}
	if step.Name == "" && len(step.Names) > 0 {
		return refuse("the snapshot is not text (a NUL byte, or bytes that are not UTF-8), so its step file is not read")
	}
	dir, ok := record.OursPath(at, "core/skills/ai-dlc/steps")
	if !ok {
		return refuse("where the step files are is not known")
	}
	if step.Name == "" {
		return fail("4", "step-file", stepReplies, "the snapshot's Pipeline Position references no step file")
	}
	stepPath := dir + "/" + step.Name
	st, err = w.FS.Stat(stepPath)
	if err != nil && !base.NothingThere(err) {
		return refuse("%s cannot be looked at: %v", stepPath, err)
	}
	if err != nil || !st.IsRegular {
		return fail("4", "step-file", stepReplies, "the snapshot references the step file %s, but %s does not exist", step.Name, stepPath)
	}
	stored, err := base.PhysicalFile(w.FS, w.Cwd, stepPath)
	if err != nil {
		return refuse("%s cannot be resolved: %v", stepPath, err)
	}

	// 5: the branch it was finalized on is checked out.
	branch, recorded := record.SnapshotBranch(doc)
	if recorded || record.SnapshotBranchConflict(doc) {
		out := base.Git(own, at.Root, "branch", "--show-current")
		if out.Err != nil || out.Exit != 0 {
			return refuse("check 5 could not run: git did not say which branch is checked out: %s", base.TrimSpaceC(string(out.Stderr)))
		}
		current := strings.TrimRight(string(out.Stdout), "\n")
		shown, onto := current, current
		if current == "" {
			shown, onto = "<detached>", "<branch>"
		}
		if record.SnapshotBranchConflict(doc) {
			return fail("5", "branch", "edit (record the branch on one plain line), continue-here, abort",
				"the line that records the snapshot's branch reads differently under two locales; the current branch is %s", shown)
		}
		if current != branch {
			return fail("5", "branch", fmt.Sprintf("switch (git checkout %s and resume), continue-here (resume here and record it with %s --set branch %s '%s'), abort",
				base.ShownName(branch), sessionProgram+record.SnapshotUpdateVerb, onto, record.SnapshotSectionPosition),
				"snapshot was finalized on branch %s but the current branch is %s", branch, shown)
		}
	} else {
		info("check 5 branch: the snapshot records no branch; the check is skipped")
	}

	// 6: the last gate is recent.
	if d := sessionGateDate(doc.Lines); d == "" {
		info("check 6 recency: the snapshot records no last_gate_passed date; the check is skipped")
	} else {
		gate, ok := sessionDate(d)
		now, ok2 := sessionDate(today)
		if !ok || !ok2 {
			return refuse("cannot read a date (gate %s, today %s)", d, today)
		}
		if days := int(now.Sub(gate).Hours() / 24); days > sessionStaleDays {
			return fail("6", "recency", "proceed, archive, or provide additional context",
				"the snapshot's last gate was %d days ago; pipeline state may be stale relative to the code and external systems", days)
		}
	}

	// 7: not stranded in the last step of a sprint that is closed. Both have to hold.
	if step.Name == sessionStranded || strings.HasSuffix(stored, "/"+sessionStranded) {
		f, found, err := record.SprintRead(w, at.Root, record.SprintImplementation)
		if err != nil {
			return refuse("check 7 could not run: %v", err)
		}
		if found && (bytes.IndexByte(f.Raw, 0) >= 0 || !utf8.Valid(f.Raw)) {
			return refuse("check 7 could not run: the sprint status file is not text (a NUL byte, or bytes that are not UTF-8)")
		}
		if found && sessionClosed(sessionStatusLine(string(f.Raw))) {
			sprint := "?"
			if f.HasSprint {
				sprint = fmt.Sprint(f.Sprint)
			}
			return fail("7", "stranded", "archive, proceed, abort",
				"the snapshot stands in %s but the sprint status file records sprint %s as done; the sprint shipped and the snapshot was never advanced", sessionStranded, sprint)
		}
	}
	fmt.Fprintln(w.Stdout, "PREFLIGHT OK checks 1,3,4,5,6,7 passed")
	return base.Result{}
}
