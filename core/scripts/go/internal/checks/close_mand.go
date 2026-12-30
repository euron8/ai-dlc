package checks

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// closeMandStatusName is the sprint status file's name, as a message says it.
const closeMandStatusName = "sprint-status.yaml"

// closeMandFetchLimit bounds the one command that uses the network. git's own low-speed bound gives up on a
// stalled transfer long before it.
const closeMandFetchLimit = 2 * time.Minute

// closeMandOwn is the verbs of this unit that the checks ask.
type closeMandOwn struct {
	evidence, cycle, prior func(w base.World, args []string) base.Result
}

// CloseMandatoryRules runs the eight retro checks for a sprint and prints one line and one verdict for each.
// Values: `examined`, how many checks were printed; `skipped`, the numbers of the skipped ones.
func CloseMandatoryRules(w base.World, args []string) base.Result {
	return closeMandRun(w, args, closeMandOwn{evidence: CloseRetroEvidence, cycle: CloseCycleCommits, prior: ClosePriorAnchor})
}

func closeMandRun(w base.World, args []string, own closeMandOwn) base.Result {
	n, ok := closeMandSprint(args)
	if !ok {
		return base.Usage(w, CloseMandatoryRulesVerb)
	}
	sprint := strconv.Itoa(n)
	branch := "ai-dlc/retro/sprint-" + sprint
	fmt.Fprintf(w.Stdout, "%s: Sprint %s\n  retro branch: %s\n\n", CloseMandatoryRulesVerb, sprint, branch)

	var checks []closeMandCheck
	var findings []base.Finding
	for _, run := range []func() closeMandCheck{
		func() closeMandCheck {
			return closeMandEvidence(branch, closeMandAsk(w, own.evidence, branch, sprint))
		},
		func() closeMandCheck { return closeMandReadCycles(w, own, branch) },
		func() closeMandCheck { return closeMandEnvelope(n, closeMandReadStatus(w)) },
		func() closeMandCheck { return closeMandReadPrereq(w, sprint) },
		func() closeMandCheck { return closeMandVisual(closeMandReadWeb(w, own, n)) },
		func() closeMandCheck { return closeMandRecords(closeMandReadCorpus(w, n)) },
		func() closeMandCheck { return closeMandFresh(closeMandReadRef(w)) },
		func() closeMandCheck { return closeMandPosition(closeMandRead(w, record.SnapshotPath(w))) },
	} {
		c := run()
		for _, l := range closeMandLines(c) {
			fmt.Fprintln(w.Stdout, l)
		}
		checks = append(checks, c)
		for _, y := range c.Whys {
			findings = append(findings, base.Finding{Rule: c.Rule, Path: y.Path, Line: y.Line, Text: y.Text})
		}
	}
	sum := closeMandTotal(sprint, checks)
	fmt.Fprintln(w.Stdout)
	for _, l := range sum.Lines {
		fmt.Fprintln(w.Stdout, l)
	}
	return base.Result{Exit: sum.Exit, Findings: findings, Values: map[string]string{"examined": sum.Examined, "skipped": sum.Skipped}}
}

// closeMandRel is a path of the project as a message names it.
func closeMandRel(w base.World, p string) string {
	return base.ShownName(strings.TrimPrefix(p, w.Root+"/"))
}

// closeMandLook says what a path is, links followed, without reading it.
func closeMandLook(w base.World, p string) closeMandText {
	t := closeMandText{Path: closeMandRel(w, p)}
	st, err := w.FS.Stat(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		t.Kind, t.Err = closeMandUnreadable, err.Error()
	case st.IsRegular:
		t.Kind = closeMandFile
	}
	return t
}

// closeMandRead is a file with its text.
func closeMandRead(w base.World, p string) closeMandText {
	t := closeMandLook(w, p)
	if t.Kind != closeMandFile {
		return t
	}
	data, err := w.FS.ReadFile(p)
	if err != nil {
		t.Kind, t.Err = closeMandUnreadable, err.Error()
		return t
	}
	t.Data = string(data)
	return t
}

// closeMandAsk calls one of this unit's own verbs and keeps what it answered.
func closeMandAsk(w base.World, run func(base.World, []string) base.Result, args ...string) closeMandCallee {
	res := closeCallOwn(w, run, args...)
	var found []string
	for _, f := range res.Findings {
		found = append(found, base.FindingLine(f))
	}
	out := append(record.CloseTextLines(string(res.Printed)), record.CloseTextLines(string(res.PrintedErr))...)
	return closeMandCallee{Exit: res.Exit, Status: res.Status, Outcome: res.Values["outcome"], Sha: res.Values["sha"], Found: found, Out: out}
}

func closeMandReadCycles(w base.World, own closeMandOwn, branch string) closeMandCheck {
	log := closeMandLook(w, record.OutputPath(w, "validation-"+"cycle-log.md"))
	var got closeMandCallee
	if log.Kind == closeMandFile {
		got = closeMandAsk(w, own.cycle, branch)
	}
	return closeMandCycles(log, branch, got)
}

// closeMandReadStatus reads the first view of the sprint status that is there, the implementation's first.
func closeMandReadStatus(w base.World) closeMandStatus {
	for _, view := range record.SprintViews {
		at := closeMandLook(w, record.SprintViewPath(w.Root, view))
		switch at.Kind {
		case closeMandAbsent:
			continue
		case closeMandUnreadable:
			return closeMandStatus{Path: at.Path, Err: at.Err}
		}
		f, found, err := record.SprintRead(w, w.Root, view)
		if err != nil {
			why := err.Error()
			var answers *record.SprintError
			if errors.As(err, &answers) && answers.Unanswered != nil {
				why = answers.Unanswered.Error() // the error itself names the path again
			}
			return closeMandStatus{Path: at.Path, Err: why}
		}
		return closeMandStatus{Path: at.Path, Found: found, File: f}
	}
	return closeMandStatus{Path: closeMandRel(w, record.SprintViewPath(w.Root, record.SprintImplementation))}
}

// closeMandReadPrereq starts the project's own check, where there is one: the file itself, one argument, in
// the root, with nothing on its standard input. What a process it leaves prints late is its answer too,
// and both its streams are read as one, in the order written.
func closeMandReadPrereq(w base.World, sprint string) closeMandCheck {
	p := w.Root + "/scripts/ai-dlc/" + "validate-retro-prereq" + closeShell
	file := closeMandLook(w, p)
	var got closeMandCallee
	if file.Kind == closeMandFile {
		var said bytes.Buffer
		out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{p, sprint}, Stdin: []byte{}, Unset: closeGitUnset,
			ToOutputEnd: true, Stdout: &said, Stderr: &said, Group: base.GroupSharedINT})
		got = closeMandCallee{Exit: out.Exit, Out: record.CloseTextLines(said.String())}
		if out.Err != nil {
			got.Err = out.Err.Error()
		}
	}
	return closeMandPrereq(file, got)
}

func closeMandReadWeb(w base.World, own closeMandOwn, n int) closeMandWeb {
	in := closeMandWeb{Sprint: n}
	p := record.OutputPath(w, "audit-"+"anchors.md")
	anchors := closeMandLook(w, p)
	var got closeMandCallee
	if anchors.Kind != closeMandAbsent {
		got = closeMandAsk(w, own.prior, p, strconv.Itoa(n))
	}
	in.Base, in.NoBase = closeMandBase(anchors, got)
	if in.BaseDark = got.Exit > 1; in.Base == "" {
		return in
	}
	// Renames are listed as a deletion and an addition: a component renamed to a test's name is still a
	// component that is gone. The bare web/** is what reaches a file at the top of web/.
	out := closeGit(w, w.Root, "diff", "--name-only", "--no-renames", "-z", in.Base+"..HEAD", "--", "web/**", "web/src/**", "web/tests/**")
	if in.DiffErr = closeMandGitErr(out); in.DiffErr != "" {
		return in
	}
	if in.Files = closeMandNames(out.Stdout); len(in.Files) == 0 {
		return in
	}
	in.Log = closeMandLook(w, record.GatelogPath(w))
	if in.Log.Kind == closeMandFile {
		data, _, err := record.GatelogRead(w)
		if err != nil {
			in.Log.Kind, in.Log.Err = closeMandUnreadable, err.Error()
		}
		in.NotText, in.Unclear = !closeBmadPlain(data), closeMandUnclearHeader(string(data), n)
		in.Section = record.GatelogSprintLines(data, n)
	}
	return in
}

// closeMandGitErr is why a git that had to answer did not; "" when it did.
func closeMandGitErr(out base.Out) string {
	switch {
	case out.Err != nil:
		return out.Err.Error()
	case out.Exit != 0:
		return "git exited " + strconv.Itoa(out.Exit) + " " + strings.Join(closeMandHead(record.CloseTextLines(string(out.Stderr)), 3), " | ")
	}
	return ""
}

func closeMandReadCorpus(w base.World, n int) closeMandCorpus {
	in := closeMandCorpus{Sprint: n}
	s, err := record.SprintLoadSchema(w)
	if err != nil {
		in.Unresolved = err.Error()
		return in
	}
	var ok bool
	if in.Place, ok = closeMandPlaceOf(s.StoriesDirT, s.SprintSlot, n); !ok {
		in.Unresolved = "its stories directory '" + s.StoriesDirT + "' has no directory above the slot '" + s.SprintSlot + "'"
		return in
	}
	stop := func(p string, err error) closeMandCorpus {
		in.ReadPath, in.ReadErr = closeMandRel(w, p), err.Error()
		return in
	}
	dir := w.Root + "/" + in.Place.Dir
	names, err := w.FS.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return stop(dir, err)
	}
	for _, name := range names {
		if !closeMandIsStory(name) {
			continue
		}
		t := closeMandRead(w, dir+"/"+name)
		switch t.Kind {
		case closeMandUnreadable:
			return stop(dir+"/"+name, errors.New(t.Err))
		case closeMandFile:
			in.Stories = append(in.Stories, closeMandStory{Path: t.Path, Name: name, Text: t.Data})
		}
	}
	if len(in.Stories) == 0 {
		if at, err := closeMandFlat(w, in.Place, w.Root+"/"+in.Place.Area, "", &in.Flat); err != nil {
			return stop(at, err)
		}
		return in
	}
	in.Pending = closeMandRead(w, w.Root+"/"+"docs"+"/"+"escalations"+"/"+"pending.md")
	if in.Pending.Kind == closeMandFile && !closeBmadPlain([]byte(in.Pending.Data)) {
		in.Pending.Kind, in.Pending.Err = closeMandUnreadable, "it is not text"
	}
	return in
}

// closeMandFlat counts the story files under dir that stand in a stories directory and in no sprint's slot.
// name is dir's own, "" for the area itself. A link below the area is not followed.
func closeMandFlat(w base.World, place closeMandPlace, dir, name string, count *int) (at string, err error) {
	names, err := w.FS.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return dir, err
	}
	for _, sub := range names {
		p := dir + "/" + sub
		st, err := w.FS.Lstat(p)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return p, err
		case st.IsDir && !place.isSlot(sub):
			if at, err := closeMandFlat(w, place, p, sub, count); err != nil {
				return at, err
			}
		case st.IsRegular && name == "stories" && strings.HasSuffix(sub, ".md"):
			*count++
		}
	}
	return "", nil
}

// closeMandFetch refreshes this checkout's name for the remote's trunk. It never asks for a password, and it
// is bounded. The trunk is written to that name whatever the remote's own fetch lines say: a fetch that
// succeeds and leaves the name where it was would pass a branch that is behind.
func closeMandFetch(w base.World, trunk string) bool {
	out := w.Run(base.Cmd{
		Dir: w.Root,
		Argv: []string{"git", "-c", "http.lowSpeedLimit=1000", "-c", "http.lowSpeedTime=20",
			"fetch", "-q", "--no-tags", "origin", "+refs/heads/" + trunk + ":" + closeMandRemoteRef(trunk)},
		Unset:   closeGitUnset,
		Env:     []string{"GIT_TERMINAL_PROMPT=0"},
		Timeout: closeMandFetchLimit,
	})
	return out.Err == nil && out.Exit == 0
}

func closeMandRemoteRef(trunk string) string { return "refs/remotes/origin/" + trunk }

func closeMandReadRef(w base.World) closeMandRef {
	in := closeMandRef{Trunk: closeTrunk(w)}
	ref := closeMandRemoteRef(in.Trunk)
	out := closeGit(w, w.Root, "remote", "get-url", "origin")
	switch {
	case out.Err == nil && out.Exit == 0:
		in.HasRemote, in.Fetched = true, closeMandFetch(w, in.Trunk)
	case out.Err != nil || out.Exit != 2: // 2 is a remote that is not there
		in.RefErr = closeMandGitErr(out)
		return in
	}
	out = closeGit(w, w.Root, "rev-parse", "-q", "--verify", ref+"^{commit}")
	switch {
	case out.Err == nil && out.Exit == 1:
		in.RefGone = true
		return in
	case out.Err != nil || out.Exit != 0:
		in.RefErr = closeMandGitErr(out)
		return in
	}
	out = closeGit(w, w.Root, "rev-list", "--count", "HEAD.."+ref)
	in.BehindErr = closeMandGitErr(out)
	in.Behind = strings.TrimSuffix(string(out.Stdout), "\n")
	return in
}
