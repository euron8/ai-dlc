package state

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// sessionRemedy is the one push failure a handoff mends itself: the artifact-path gate's, whose own printed
// remedy is to move the files. The marker holds the sha the push record names from before anything of it is
// changed until the end; the log holds the moves, written before the first one is made. A run that is
// stopped in between is undone by the next one, from those two files alone.
type sessionRemedy struct {
	w           base.World
	head        string         // the sha the push record names
	prefix      string         // the project's place in its repository, "" at the top
	marker, log string         // paths
	adopted     *sessionRemedy // this work tree's own, when the marker was another's
	text        strings.Builder
	legs        []string // one line for each leg, for the reader
	restored    string   // what a recovery put back, "" when it had nothing to
	kept        bool     // a marker stands that this run must not touch
	rewound     bool     // HEAD went back to the marker's sha
	touched     bool     // a restore began to change the tree
	wrote       bool     // a git command wrote since prefix, marker and log were found: a hook of the project may have moved them
	committed   bool     // this run committed the state directory's changes on top of head
	failed      string   // the leg that failed
}

// sessionRemedies is the remedy of this work tree and, for each marker of another one, the remedy that marker names.
func sessionRemedies(w base.World, a record.PrepushAnswer) (mine *sessionRemedy, others []*sessionRemedy, err error) {
	prefix, own, err := sessionPlace(w, "--absolute-git-dir")
	if err != nil {
		return nil, nil, err
	}
	shared := filepath.Dir(a.Record)
	in := func(tree string) *sessionRemedy {
		marker, log := sessionRemedyNames(tree)
		return &sessionRemedy{w: w, head: a.Head, prefix: prefix, marker: shared + "/" + marker, log: shared + "/" + log}
	}
	tree := filepath.Base(own)
	if same, err := w.FS.SameFile(own, shared); err != nil {
		return nil, nil, err
	} else if same {
		tree = ""
	}
	names, err := w.FS.ReadDir(shared)
	if err != nil {
		return nil, nil, err
	}
	for _, t := range sessionRemedyMarkers(names) {
		if t != tree {
			others = append(others, in(t))
		}
	}
	return in(tree), others, nil
}

// sessionPlace is the project's place in its repository, "" at the top, and the directory of it that ask names: both in
// one question. No prefix opens with a slash and the directory does.
func sessionPlace(w base.World, ask string) (prefix, dir string, err error) {
	said, err := sessionGit(w, "rev-parse", "--path-format=absolute", "--show-prefix", ask)
	if err != nil {
		return "", "", err
	}
	prefix, dir, ok := strings.Cut(said, "\n/")
	if !ok {
		return "", "", errors.New("git rev-parse " + ask + " named no directory")
	}
	return prefix, "/" + dir, nil
}

// place finds the project's place, the marker and the log again when git wrote since they were found.
func (r *sessionRemedy) place() error {
	if !r.wrote {
		return nil
	}
	prefix, shared, err := sessionPlace(r.w, "--git-common-dir")
	if err != nil {
		return err
	}
	r.prefix, r.wrote = prefix, false
	r.marker, r.log = shared+"/"+filepath.Base(r.marker), shared+"/"+filepath.Base(r.log)
	return nil
}

// sessionRemedyFor is the remedy a run of this work tree recovers or makes: its own, or else one that stands for
// what this tree stands on, whichever work tree it is of: the shell has one marker for all of them.
func sessionRemedyFor(w base.World, a record.PrepushAnswer) (*sessionRemedy, error) {
	mine, others, err := sessionRemedies(w, a)
	if err != nil {
		return nil, err
	}
	if _, mode, err := mine.standing(); err != nil || mode != sessionMarkerStale {
		return mine, nil // the caller meets an error again
	}
	for _, r := range others {
		_, mode, err := r.standing()
		if err != nil || mode != sessionMarkerSame && mode != sessionMarkerCommit && mode != sessionMarkerLanded {
			continue
		}
		r.adopted = mine
		return r, nil
	}
	return mine, nil
}

// write runs a git command that writes a ref, the index or the tree. A hook of the project can run in it, so the project's
// place, the marker and the log are found again before one of them is next read, written or removed.
func (r *sessionRemedy) write(args ...string) (string, error) {
	r.wrote = true
	return sessionGit(r.w, args...)
}

// status is every path that differs from HEAD, untracked files one by one, ignored ones left out.
func (r *sessionRemedy) status() ([]string, error) {
	if err := r.place(); err != nil {
		return nil, err
	}
	out := base.Git(r.w, r.w.Root, "status", "--porcelain", "-z", "--no-renames", "--untracked-files=all")
	if out.Err != nil || out.Exit != 0 {
		return nil, errors.New("git status did not answer: " + base.ShownName(base.TrimSpaceC(string(out.Stderr))))
	}
	paths, ok := sessionStatusPaths(out.Stdout, r.prefix)
	if !ok {
		return nil, errors.New("git status answered in a form that is not known")
	}
	return paths, nil
}

// inHead is the blob HEAD holds at each path; a path it does not hold is not in the answer.
func (r *sessionRemedy) inHead(paths []string) (map[string]string, error) {
	if err := r.place(); err != nil {
		return nil, err
	}
	var ask bytes.Buffer
	for _, p := range paths {
		ask.WriteString("HEAD:" + r.prefix + p + "\n")
	}
	out := r.w.Run(base.Cmd{Dir: r.w.Root, Argv: []string{"git", "cat-file", "--batch-check=%(objecttype) %(objectname)"}, Stdin: ask.Bytes()})
	lines := sessionLines(out.Stdout)
	if out.Err != nil || out.Exit != 0 || len(lines) != len(paths) {
		return nil, errors.New("git cat-file did not say what HEAD holds: " + base.ShownName(base.TrimSpaceC(string(out.Stderr))))
	}
	held := map[string]string{}
	for i, p := range paths {
		id, blob := strings.CutPrefix(lines[i], "blob ")
		switch {
		case blob:
			held[p] = id
		case !strings.HasSuffix(lines[i], " missing"):
			return nil, fmt.Errorf("HEAD holds %s, and it is no file (%s)", p, lines[i])
		}
	}
	return held, nil
}

// paths runs a git command that takes its paths, each by its exact name, on standard input. Each such
// command writes, and that ends what is known of the project's place.
func (r *sessionRemedy) paths(paths []string, args ...string) error {
	argv := append([]string{"git", "--literal-pathspecs"}, args...)
	argv = append(argv, "--pathspec-from-file=-", "--pathspec-file-nul", "HEAD")
	r.wrote = true
	out := r.w.Run(base.Cmd{Dir: r.w.Root, Argv: argv, Stdin: []byte(strings.Join(paths, "\x00") + "\x00")})
	if out.Err != nil || out.Exit != 0 {
		return fmt.Errorf("git %s: exit %d: %s", args[0], out.Exit, base.ShownName(base.TrimSpaceC(string(out.Stderr))))
	}
	return nil
}

// sessionEnds is the sources, the destinations, and both, of some moves.
func sessionEnds(pairs []sessionPair) (src, dest, both []string) {
	for _, p := range pairs {
		src, dest = append(src, p.Src), append(dest, p.Dest)
	}
	return src, dest, append(append([]string{}, src...), dest...)
}

// sessionLeftAlone is why a restore was not begun: nothing was changed.
type sessionLeftAlone struct{ why string }

func (e sessionLeftAlone) Error() string { return e.why + ", so nothing was put back" }

// edited is the ends of the moves at which something stands that HEAD holds at none of them: text written
// there since, which a restore would destroy. A moved file is read under the attributes git has for either end
// of its move, since HEAD's text was written under the one and the file may now stand at the other.
func (r *sessionRemedy) edited(pairs []sessionPair, held map[string]string) ([]string, error) {
	known := map[string]bool{}
	for _, id := range held {
		known[id] = true
	}
	var out []string
	for _, end := range append(append([]sessionPair{}, pairs...), sessionSwapped(pairs)...) {
		p, other := end.Src, end.Dest
		at := r.w.Root + "/" + p
		st, err := r.w.FS.Lstat(at)
		if err != nil {
			if base.NothingThere(err) {
				continue
			}
			return nil, err
		}
		read := []base.Cmd{
			{Dir: r.w.Root, Argv: []string{"git", "hash-object", "--path=" + p, "--", p}},
			{Dir: r.w.Root, Argv: []string{"git", "hash-object", "--path=" + other, "--", p}},
		}
		if st.IsLink {
			to, err := r.w.FS.Readlink(at)
			if err != nil {
				return nil, err
			}
			read = []base.Cmd{{Dir: r.w.Root, Argv: []string{"git", "hash-object", "--stdin"}, Stdin: []byte(to)}}
		} else if !st.IsRegular {
			out = append(out, p)
			continue
		}
		same := false
		for _, cmd := range read {
			id := r.w.Run(cmd)
			if id.Err != nil || id.Exit != 0 {
				return nil, fmt.Errorf("git did not read %s: %s", base.ShownName(p), base.ShownName(base.TrimSpaceC(string(id.Stderr))))
			}
			same = same || known[strings.TrimRight(string(id.Stdout), "\n")]
		}
		if !same {
			out = append(out, p)
		}
	}
	return out, nil
}

// restore puts the ends of the listed moves, and nothing else, back to what HEAD holds, and removes the
// directories above the destinations that are then empty. Every source has to be in HEAD, and whatever stands
// at an end has to be text HEAD holds there, or nothing is changed. Afterwards nothing outside the state
// directory may differ from HEAD.
func (r *sessionRemedy) restore(pairs []sessionPair) error {
	src, dest, both := sessionEnds(pairs)
	parents := sessionParents(pairs)
	if len(pairs) > 0 {
		held, err := r.inHead(both)
		if err != nil {
			return err
		}
		for _, s := range src {
			if held[s] == "" {
				return sessionLeftAlone{"HEAD does not hold " + s}
			}
		}
		for _, d := range append(sessionParents(sessionSwapped(pairs)), parents...) {
			if st, err := r.w.FS.Lstat(r.w.Root + "/" + d); err == nil && !st.IsDir {
				return sessionLeftAlone{d + " is no directory now"}
			} else if err != nil && !base.NothingThere(err) {
				return err
			}
		}
		edited, err := r.edited(pairs, held)
		if err != nil {
			return err
		}
		if len(edited) > 0 {
			return sessionLeftAlone{"work was written at " + strings.Join(edited, ", ")}
		}
		r.touched = true
		if err := r.paths(both, "reset", "-q"); err != nil {
			return err
		}
		// The destinations go before the sources come back: a move that changed letter case alone has both
		// ends at one file.
		for _, d := range dest {
			if held[d] != "" {
				continue
			}
			at := r.w.Root + "/" + d
			st, err := r.w.FS.Lstat(at)
			if err != nil {
				if base.NothingThere(err) {
					continue
				}
				return err
			}
			if !st.IsDir {
				if err := r.w.FS.Remove(at); err != nil {
					return err
				}
			}
		}
		if err := r.paths(src, "checkout", "-q"); err != nil {
			return err
		}
		for _, d := range parents {
			at := r.w.Root + "/" + d
			if st, err := r.w.FS.Lstat(at); err != nil || !st.IsDir {
				continue
			}
			if names, err := r.w.FS.ReadDir(at); err == nil && len(names) == 0 {
				r.w.FS.Remove(at) // an empty directory left behind changes nothing git holds
			}
		}
	}
	left, err := r.status()
	if err != nil {
		return err
	}
	if others := sessionOthers(left, nil); len(others) > 0 {
		return fmt.Errorf("these paths still differ from HEAD: %s", strings.Join(others, ", "))
	}
	return nil
}

func (r *sessionRemedy) say(format string, a ...any) {
	sessionSay(r.w, SessionHandoffBlockedVerb, format, a...)
}

// keep leaves a marker that cannot be recovered safely as it is, and everything else with it.
func (r *sessionRemedy) keep(format string, a ...any) error {
	r.kept = true
	r.say("the remedy marker %s stays and nothing was restored: %s\nPut that right by hand, or put the tree in order and remove the marker, then run %s again.",
		r.marker, sessionLinesText(fmt.Sprintf(format, storyShown(a)...)), sessionProgram+SessionHandoffBlockedVerb)
	return nil
}

// sessionMarkerUnread is a marker that is there and could not be read.
type sessionMarkerUnread struct{ error }

// logged is what the remedy's log holds, and the moves it lists under sha.
func (r *sessionRemedy) logged(sha string) (string, []sessionPair, error) {
	log, err := base.ReadPlain(r.w.FS, r.log)
	if err != nil && !base.NothingThere(err) {
		return "", nil, err
	}
	return string(log), sessionPairsRead(string(log), sha), nil
}

// standing is the sha the marker names and how HEAD stands to it; no marker is a stale one.
func (r *sessionRemedy) standing() (string, sessionMarkerMode, error) {
	data, err := base.ReadPlain(r.w.FS, r.marker)
	if err != nil {
		if base.NothingThere(err) {
			return "", sessionMarkerStale, nil
		}
		return "", sessionMarkerStale, sessionMarkerUnread{err}
	}
	sha, _, _ := strings.Cut(string(data), "\n")
	var parents []string
	subject := ""
	if sha != r.head {
		if parents, subject, err = sessionHeadSaid(r.w); err != nil {
			return "", sessionMarkerStale, err
		}
	}
	mode := sessionMarkerJudge(sha, r.head, parents, subject)
	if mode == sessionMarkerCommit {
		// The same subject is on every handoff's commit: one that holds other work is not the remedy's.
		out := base.Git(r.w, r.w.Root, "diff-tree", "--no-commit-id", "--name-only", "--no-renames", "-r", "-z", "HEAD")
		if out.Err != nil || out.Exit != 0 {
			return "", sessionMarkerStale, errors.New("git diff-tree did not say what HEAD changes: " + base.ShownName(base.TrimSpaceC(string(out.Stderr))))
		}
		if !sessionStateOnly(out.Stdout, r.prefix) {
			return sha, sessionMarkerStale, nil
		}
		// The plan is made over the remedy's own commit, so that one holds every file listed. A log that
		// cannot be read settles nothing here, and the caller meets it again.
		if _, pairs, err := r.logged(sha); err == nil && len(pairs) > 0 {
			src, _, _ := sessionEnds(pairs)
			held, err := r.inHead(src)
			if err != nil {
				return "", sessionMarkerStale, err
			}
			if len(held) < len(src) {
				return sha, sessionMarkerPassed, nil
			}
		}
		// A commit that a remote has is no longer the remedy's to take back.
		landed, err := sessionGit(r.w, "for-each-ref", "--count=1", "--contains", "HEAD", "refs/remotes")
		if err != nil {
			return "", sessionMarkerStale, err
		}
		if landed != "" {
			return sha, sessionMarkerLanded, nil
		}
	}
	return sha, mode, nil
}

// sessionRefusedBelow is the push hook's answer for the commit below HEAD, when that is the answer HEAD goes by. why
// says so and what ends it; it is "" when HEAD goes by its own answer, which is hook. There are two such cases:
//   - HEAD is a handoff commit of the state directory alone on top of the commit a remedy's marker names, whichever
//     work tree the marker is of and whatever the record says of HEAD;
//   - HEAD is any other handoff commit on top of a refused one, the hook has not let HEAD through, and HEAD does not
//     hold the moves a remedy planned for the refused one.
func sessionRefusedBelow(w base.World, hook record.PrepushAnswer) (below record.PrepushAnswer, why string, err error) {
	mine, others, err := sessionRemedies(w, hook)
	if err != nil {
		return below, "", err
	}
	for _, r := range append([]*sessionRemedy{mine}, others...) {
		sha, mode, err := r.standing()
		if err != nil {
			return below, "", err
		}
		if mode != sessionMarkerCommit && mode != sessionMarkerLanded {
			continue
		}
		if below = record.PrepushStateOf(w, hook.Record, sha); below.Unreadable() {
			return below, "", errors.New("the pre-push refusal record has no answer for " + sha)
		}
		return below, sessionBelowText(sha, r.marker), nil
	}
	if hook.State == record.PrepushGreen {
		return below, "", nil
	}
	parents, subject, err := sessionHeadSaid(w)
	if err != nil {
		return below, "", err
	}
	if len(parents) == 0 || sessionMarkerJudge(parents[0], hook.Head, parents, subject) != sessionMarkerCommit {
		return below, "", nil
	}
	a := record.PrepushStateOf(w, hook.Record, parents[0])
	if a.Unreadable() {
		return below, "", errors.New("the pre-push refusal record has no answer for " + parents[0])
	}
	if !a.Refused() {
		return below, "", nil
	}
	// A remedy that went through left its log and no marker, and the work tree that made it need not be this one.
	shared := filepath.Dir(hook.Record)
	names, err := w.FS.ReadDir(shared)
	if err != nil {
		return below, "", err
	}
	var unread error
	for _, log := range sessionRemedyLogs(names) {
		held, err := (&sessionRemedy{w: w, prefix: mine.prefix, log: shared + "/" + log}).holdsMoves(a.Head)
		if held {
			return below, "", nil
		}
		if err != nil {
			unread = err
		}
	}
	if unread != nil {
		return below, "", unread
	}
	return a, sessionBelowUnmendedText(a.Head), nil
}

// sessionHeadSaid is the parents of HEAD and its subject.
func sessionHeadSaid(w base.World) (parents []string, subject string, err error) {
	said, err := sessionGit(w, "-c", "log.showSignature=false", "log", "-1", "--format=%P%n%s", "HEAD")
	if err != nil {
		return nil, "", err
	}
	first, rest, _ := strings.Cut(said, "\n")
	return base.FieldsBlank(first), rest, nil
}

// holdsMoves says whether HEAD holds every move the remedy's log lists under sha: each source gone and each
// destination there. A log that lists none, or lists them under another sha, shows no repair. Nor does one planned over
// the remedy's own commit on top of sha: that commit may have dropped a file that sha holds misplaced.
func (r *sessionRemedy) holdsMoves(sha string) (bool, error) {
	log, pairs, err := r.logged(sha)
	if err != nil || len(pairs) == 0 || strings.Contains(log, "\n"+sessionLogOver) {
		return false, err
	}
	_, _, both := sessionEnds(pairs)
	held, err := r.inHead(both)
	if err != nil {
		return false, err
	}
	return sessionMovesHeld(pairs, held), nil
}

// sessionBelowText says why the refusal of sha is HEAD's too, and what ends it.
func sessionBelowText(sha, marker string) string {
	return fmt.Sprintf("HEAD is a handoff commit on top of %s, which the pre-push hook refused and the marker %s names, so that refusal stands. A push that lands or a new commit on top of HEAD ends it",
		sha, base.ShownName(marker))
}

// sessionBelowUnmendedText is the same for a handoff commit that no marker speaks of.
func sessionBelowUnmendedText(sha string) string {
	return fmt.Sprintf("HEAD is a handoff commit on top of %s, which the pre-push hook refused, and it does not hold the moves of the artifact-path remedy for that commit, so that refusal stands. A push of HEAD that the hook lets through ends it", sha)
}

// back moves HEAD to sha, the commit below the remedy's own, and nothing else: no file and nothing staged
// changes. The refusal the push hook recorded for sha can then be seen again.
func (r *sessionRemedy) back(sha string) error {
	if _, err := r.write("reset", "-q", "--soft", sha); err != nil {
		return err
	}
	r.rewound = true
	r.restored = "HEAD is back at " + sha + ", the sha the refusal record names, with the changes of the commit on top of it staged"
	r.say("%s.", r.restored)
	return nil
}

// recover undoes a remedy that was stopped. An error is a restore that did not go through: the marker stays.
func (r *sessionRemedy) recover() error {
	sha, mode, err := r.standing()
	var unread sessionMarkerUnread
	if errors.As(err, &unread) {
		return r.keep("it cannot be read (%v)", unread.error)
	}
	if err != nil {
		return err
	}
	if mode == sessionMarkerStale {
		return nil
	}
	if mode == sessionMarkerPassed {
		return r.dropMarker()
	}
	log, pairs, logErr := r.logged(sha)
	// A marker that stays does not keep the remedy's own commit: the refusal is of the commit below it.
	keep := func(format string, a ...any) error {
		r.keep(format, a...)
		if mode == sessionMarkerCommit {
			return r.back(sha)
		}
		return nil
	}
	dirty, err := r.status()
	if err != nil {
		return err
	}
	if len(dirty) == 0 && mode == sessionMarkerLanded {
		r.kept = true
		return nil
	}
	if len(dirty) == 0 && mode == sessionMarkerSame {
		return r.dropMarker()
	}
	if logErr != nil {
		return keep("%s, which lists its moves, cannot be read (%v)", r.log, logErr)
	}
	if others := sessionOthers(dirty, pairs); len(others) > 0 {
		return keep("it names %s, over a tree dirty outside the moves listed in %s. Paths:\n%s", sha, r.log, sessionShownLines(others))
	}
	if len(pairs) == 0 && !sessionNoMoves(log, sha) {
		return keep("it names %s, and %s does not say which files were moved", sha, r.log)
	}
	if err := r.restore(pairs); err != nil {
		var alone sessionLeftAlone
		if errors.As(err, &alone) {
			return keep("it names %s: %v", sha, alone)
		}
		return err
	}
	var did []string
	if mode == sessionMarkerLanded {
		did = append(did, "HEAD stays, because a remote has it")
	}
	if len(pairs) > 0 {
		moves := "the moves its dry run listed were restored to HEAD"
		if r.adopted != nil {
			moves += " in this work tree alone (the one that began them may still hold moved files)"
		}
		did = append(did, moves)
	}
	if mode == sessionMarkerCommit {
		r.touched = true
		if _, err := r.write("reset", "-q", "--mixed", sha); err != nil {
			return err
		}
		r.rewound = true
		did = append(did, "HEAD is back at "+sha+", the sha the refusal record names, with the pipeline root's changes unstaged")
	}
	if mode == sessionMarkerLanded {
		r.kept = true // while HEAD stands on it, the refusal of the commit below stands
	} else if err := r.dropMarker(); err != nil {
		return err
	}
	if r.restored = strings.Join(did, ", then "); r.restored != "" {
		r.say("the remedy marker %s names %s (an earlier run stopped mid-remedy): %s; nothing else was touched.", r.marker, sha, r.restored)
	}
	return nil
}

// leg runs one rule of the remedy with what it prints kept for the log.
func (r *sessionRemedy) leg(name string, run func(w base.World) base.Result) (base.Result, string) {
	var out bytes.Buffer
	w := r.w
	w.Stdout, w.Stderr = &out, &out
	res := run(w)
	fmt.Fprintf(&r.text, "== %s\n", name)
	for _, f := range res.Findings {
		fmt.Fprintln(&r.text, base.FindingLine(f))
	}
	fmt.Fprintf(&r.text, "%sexit %d %s\n", out.String(), res.Exit, res.Values[sessionOutcome])
	r.legs = append(r.legs, fmt.Sprintf("artifact-path remedy: %s: exit %d", name, res.Exit))
	return res, base.TrimSpaceC(out.String())
}

func (r *sessionRemedy) writeLog() error {
	if err := r.place(); err != nil {
		return err
	}
	return r.w.FS.WriteFile(r.log, []byte(r.text.String()), 0o644)
}

func (r *sessionRemedy) writeMarker() error {
	if err := r.place(); err != nil {
		return err
	}
	return r.w.FS.WriteFile(r.marker, []byte(r.head+"\n"), 0o644)
}

// dropMarker removes the marker, where it was last when git does not say where it is now: one left behind would have a
// later run undo a commit that is not the remedy's.
func (r *sessionRemedy) dropMarker() error {
	if err := r.place(); err != nil {
		if r.w.FS.Remove(r.marker) == nil {
			return nil
		}
		return err
	}
	return r.w.FS.Remove(r.marker)
}

// What a run of the remedy came to.
type sessionRemedyEnd int

const (
	sessionRemedyNone     sessionRemedyEnd = iota // it does not apply: HEAD, the index and the work tree are as they were
	sessionRemedyApplied                          // the files are moved and staged, and the rule passes
	sessionRemedyRestored                         // a leg failed and everything is as it was
	sessionRemedyStuck                            // a leg failed and so did the way back: the marker stays
)

func (r *sessionRemedy) skip(format string, a ...any) sessionRemedyEnd {
	fmt.Fprintf(r.w.Stderr, SessionHandoffBlockedVerb+": the artifact-path remedy was not tried: "+format+"\n", storyShown(a)...)
	return sessionRemedyNone
}

// run applies the remedy when the artifact-path rule is what blocks HEAD and a dry run plans exactly the
// moves it counts. It runs over a tree with no work outside the state directory; what is dirty inside it is
// committed first, and that commit is taken back on every end but the applied one.
func (r *sessionRemedy) run() sessionRemedyEnd {
	if r.w.Layout != base.Installed || r.kept {
		return sessionRemedyNone
	}
	if r.adopted != nil {
		// By name alone: the recovery may have found the directory of both anew.
		shared := filepath.Dir(r.marker)
		r.marker, r.log = shared+"/"+filepath.Base(r.adopted.marker), shared+"/"+filepath.Base(r.adopted.log)
	}
	dirty, err := r.status()
	if err != nil {
		return r.skip("%v", err)
	}
	if len(sessionOthers(dirty, nil)) > 0 {
		return sessionRemedyNone
	}
	r.text.WriteString(sessionLogOpen + r.head + "\n")
	const check = "check artifact-paths"
	first, said := r.leg(check, sessionArtifactPaths)
	if first.Exit == 2 {
		return r.skip("%s", sessionLinesText(said))
	}
	if first.Exit != 1 {
		return sessionRemedyNone
	}
	// The log is emptied of an earlier remedy's moves before a marker stands beside it.
	if err := r.writeLog(); err != nil {
		return r.skip("%v", err)
	}
	if len(dirty) > 0 {
		if err := r.writeMarker(); err != nil {
			return r.skip("%v", err)
		}
		if err := r.commitRoot(); err != nil {
			r.write("reset", "-q", "--", record.OutputName)
			if err := r.dropMarker(); err != nil {
				r.say("the remedy marker %s could not be removed: %v", r.marker, err)
			}
			return r.skip("the pipeline root's changes could not be committed: %v", err)
		}
		r.committed = true
		r.text.WriteString(sessionLogOver)
		first, said = r.leg(check, sessionArtifactPaths)
	}
	end, why := r.apply(first)
	if end == sessionRemedyApplied || end == sessionRemedyStuck {
		return end
	}
	if r.committed {
		if _, err := r.write("reset", "-q", "--mixed", r.head); err != nil {
			r.failed = "the return to that commit"
			r.say("the remedy did not apply, and returning HEAD to %s, the sha the refusal record names, failed: %v", r.head, err)
			return sessionRemedyStuck
		}
		r.say("the remedy did not apply, so HEAD is back at %s, the sha the refusal record names; the pipeline root's changes are back in the working tree, unstaged.", r.head)
	}
	if err := r.dropMarker(); err != nil {
		r.failed = "the removal of its marker"
		r.say("the remedy marker %s could not be removed: %v", r.marker, err)
		return sessionRemedyStuck
	}
	if first.Exit > 1 {
		return r.skip("after the commit the rule could not judge: %s", sessionLinesText(said))
	}
	if why != "" {
		return r.skip("%s", why)
	}
	return end
}

func (r *sessionRemedy) commitRoot() error {
	if _, err := r.write("add", "-A", "--", record.OutputName); err != nil {
		return err
	}
	if _, err := r.write("commit", "-q", "-m", SessionHandoffSubject); err != nil {
		return err
	}
	r.say("committed the pipeline root's changes first: %s", SessionHandoffSubject)
	return nil
}

// apply plans, notes and makes the moves over a clean tree. why is said when it stops before the first one.
func (r *sessionRemedy) apply(check base.Result) (end sessionRemedyEnd, why string) {
	if check.Exit != 1 {
		return sessionRemedyNone, "after the commit the rule no longer refuses"
	}
	plan, _ := r.leg(SyncArtifactPathsVerb+" (dry run)", func(w base.World) base.Result { return SyncArtifactPaths(w, nil) })
	pairs, ok := sessionPlannedPairs(plan.Exit, plan.Status, plan.Values, check.Values["blocking"])
	if !ok {
		return sessionRemedyNone, fmt.Sprintf("the rule counts %q blocking and the dry run plans %q", check.Values["blocking"], plan.Values["planned"])
	}
	r.text.WriteString(sessionPairsText(r.head, pairs))
	if err := r.writeLog(); err != nil {
		return sessionRemedyNone, err.Error()
	}
	if err := r.writeMarker(); err != nil {
		return sessionRemedyNone, err.Error()
	}
	if left, err := r.status(); err != nil || len(left) > 0 {
		return sessionRemedyNone, fmt.Sprintf("the tree is not clean any more (%d path(s), %v)", len(left), err)
	}
	r.failed = SyncArtifactPathsVerb + " --apply"
	done, _ := r.leg(r.failed, func(w base.World) base.Result { return SyncArtifactPaths(w, []string{"--apply"}) })
	r.wrote = true // the moves ended what was known of the project's place
	if done.Exit == 0 && done.Values[sessionOutcome] == "applied" {
		r.failed = "check artifact-paths after the apply"
		if after, _ := r.leg(r.failed, sessionArtifactPaths); after.Exit == 0 && after.Status == "" {
			if err := r.finish(); err != nil {
				return sessionRemedyStuck, ""
			}
			return sessionRemedyApplied, ""
		}
	}
	if err := r.writeLog(); err != nil {
		r.say("the remedy's log could not be written: %v", err)
	}
	if err := r.restore(pairs); err != nil {
		r.say("the restore to HEAD failed: %v", err)
		var alone sessionLeftAlone
		if errors.As(err, &alone) && r.committed {
			if err := r.back(r.head); err != nil {
				r.say("returning HEAD to %s, the sha the refusal record names, failed: %v", r.head, err)
			}
		}
		return sessionRemedyStuck, ""
	}
	return sessionRemedyRestored, ""
}

// finish ends an applied remedy: a marker left behind would have the next run undo it.
func (r *sessionRemedy) finish() error {
	if err := r.writeLog(); err != nil {
		r.say("the remedy's log could not be written: %v", err)
	}
	// After a signal this never returns, so a run that is being ended leaves its marker for the next one.
	r.w.Sleep(0)
	if err := r.dropMarker(); err != nil {
		r.failed = "the removal of its marker"
		return err
	}
	return nil
}
