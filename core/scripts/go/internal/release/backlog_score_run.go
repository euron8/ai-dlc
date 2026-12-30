package release

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// Running the receipts of the push rules: one after another, each in a checkout as the commit holds it.

// errBacklogScoreBase is the answer of a rule that needs the base when there is none.
var errBacklogScoreBase = errors.New("the base ref names no commit that shares history with HEAD, so what this branch changed cannot be told; nothing was judged")

// backlogScoreMemo is a cache the update engine leaves in the environment; a receipt must not read it.
const backlogScoreMemo = "AI_DLC_RECONCILE_MEMO"

// backlogScorer runs receipts for one group of rules.
type backlogScorer struct {
	r      *backlogRun
	base   string // the base ref's commit
	before string // the caller's checkout as it was
	first  string // the first file of the pushed commit, as git prints its name
}

// backlogScoreStart resolves the base and records what the caller's checkout looks like.
func backlogScoreStart(r *backlogRun) (*backlogScorer, error) {
	if r.BaseID == "" {
		return nil, fmt.Errorf("the base ref %s names no commit; nothing was judged", r.Base)
	}
	s := &backlogScorer{r: r, base: r.BaseID}
	ls := backlogGit(r.W, r.L.Top, "ls-tree", "-r", "--name-only", r.Head)
	if ls.Err != nil || ls.Exit != 0 {
		return nil, fmt.Errorf("git did not list the files of the commit %s%s; nothing was judged", r.Head, base.GitSaid(ls))
	}
	if s.first, _, _ = strings.Cut(string(ls.Stdout), "\n"); s.first == "" {
		return nil, fmt.Errorf("the commit %s holds no file, so no checkout of it can be shown to be whole; nothing was judged", r.Head)
	}
	var err error
	s.before, err = s.caller()
	return s, err
}

// caller is what a receipt must leave as it was: the caller's checkout and its repository. Git lists the settings,
// so what is compared is what git acts on; backlogConfigHeld says which of them another session may write meanwhile.
func (s *backlogScorer) caller() (string, error) {
	r := s.r
	head := backlogGit(r.W, r.L.Top, "rev-parse", "HEAD")
	status := backlogGit(r.W, r.L.Top, "--no-optional-locks", "status", "--porcelain")
	if head.Err != nil || head.Exit != 0 || status.Err != nil || status.Exit != 0 {
		return "", fmt.Errorf("the state of the checkout %s cannot be read", r.L.Top)
	}
	on := backlogGit(r.W, r.L.Top, "symbolic-ref", "--quiet", "HEAD") // exit 1: on no branch
	if on.Err != nil || on.Exit > 1 {
		return "", fmt.Errorf("the branch of the checkout %s cannot be read", r.L.Top)
	}
	conf := backlogGit(r.W, r.L.Top, "config", "--file", filepath.Join(r.Common, "config"), "--list", "--null")
	if conf.Err != nil || conf.Exit != 0 {
		return "", fmt.Errorf("the repository's configuration cannot be read: %s", strings.TrimRight(string(conf.Stderr), "\n"))
	}
	branch := strings.TrimPrefix(strings.TrimRight(string(on.Stdout), "\n"), "refs/heads/")
	return string(head.Stdout) + "\x00" + string(status.Stdout) + "\x00" + backlogConfigHeld(string(conf.Stdout), branch), nil
}

// done says whether the caller's checkout is as it was when the runs began.
func (s *backlogScorer) done() error {
	now, err := s.caller()
	if err != nil {
		return err
	}
	if now != s.before {
		return fmt.Errorf("the caller's checkout, its commit or the repository's configuration changed while receipts ran; every reading of this run is dropped: look at %s and at its git configuration", s.r.L.Top)
	}
	return nil
}

// tree gives a checkout of the commit being pushed: the one used last when it is shown to be as it was made, else a
// new one, checked to be whole.
func (s *backlogScorer) tree() (string, error) {
	if c := s.r.tree; c != nil && c.free {
		if c.clean(s.r.W, s.r.Head) {
			c.free = false
			return c.dir, nil
		}
		s.r.tree = nil
		s.remove(c.dir)
	}
	dir, err := s.r.backlogCheckout(s.r.Head)
	if err != nil {
		return "", err
	}
	out := backlogGit(s.r.W, dir, "--no-optional-locks", "status", "--porcelain")
	if out.Err != nil || out.Exit != 0 || len(out.Stdout) != 0 {
		s.remove(dir)
		return "", fmt.Errorf("the checkout %s of %s is not whole, so no receipt was run in it", dir, s.r.Head)
	}
	if info, err := s.r.W.FS.Stat(dir + "/" + s.first); err != nil || info.Size == 0 {
		s.remove(dir)
		return "", fmt.Errorf("the checkout %s of %s does not hold %s with content, so it cannot be shown to be whole and no receipt was run in it", dir, s.r.Head, s.first)
	}
	s.r.tree = backlogTreeNew(s.r.W, dir)
	return dir, nil
}

// drop gives a checkout back; tree decides whether it serves again.
func (s *backlogScorer) drop(dir string) {
	if c := s.r.tree; c != nil && c.dir == dir {
		if !c.spent {
			c.free = true
			return
		}
		s.r.tree = nil
	}
	s.remove(dir)
}

// remove removes a checkout; one it cannot remove goes with the scratch directory.
func (s *backlogScorer) remove(dir string) {
	backlogGit(s.r.W, s.r.L.Top, "worktree", "remove", "--force", dir)
}

// parses says whether a one-liner is a whole command.
func (s *backlogScorer) parses(label, text string) (bool, error) {
	out := s.r.W.Run(base.Cmd{Dir: s.r.L.Top, Argv: []string{"bash", "-n", "-c", backlogShellWrap(text)}, Unset: backlogGitUnset})
	if out.Err != nil {
		return false, fmt.Errorf("the shell could not be started for %s: %v", label, out.Err)
	}
	return out.Exit == 0, nil
}

// run runs a one-liner in a checkout.
func (s *backlogScorer) run(label, dir, text string) (base.Out, error) {
	return s.start(label, dir, text)
}

// start runs a one-liner in a checkout with env added, and notes whether it left a process running there.
func (s *backlogScorer) start(label, dir, text string, env ...string) (base.Out, error) {
	work, err := s.r.backlogWork()
	if err != nil {
		return base.Out{}, err
	}
	pidFile := filepath.Join(work, "pid-"+strconv.FormatInt(backlogWorkSeq.Add(1), 10))
	c := s.r.backlogReceiptCmd(dir, text, pidFile)
	c.Env = append(append([]string(nil), c.Env...), env...)
	c.Unset = append(append([]string(nil), c.Unset...), backlogScoreMemo)
	c.Stdout = io.Discard
	out := s.r.W.Run(c)
	s.left(dir, pidFile)
	if out.Err != nil {
		return out, fmt.Errorf("the receipt of %s could not be run: %v", label, out.Err)
	}
	return out, nil
}

// backlogScoreBlob is a path as one commit holds it.
type backlogScoreBlob struct {
	Mode, Type, Sha string
}

// backlogScoreAt looks a path up in a commit; had is false when the commit does not hold it.
func backlogScoreAt(w base.World, dir, rev, path string) (b backlogScoreBlob, had bool, err error) {
	out := backlogGit(w, dir, "--literal-pathspecs", "ls-tree", "-z", "--full-tree", rev, "--", path)
	if out.Err != nil || out.Exit != 0 {
		return b, false, fmt.Errorf("the tree of %s cannot be read: %s", rev, strings.TrimRight(string(out.Stderr), "\n"))
	}
	for _, rec := range strings.Split(string(out.Stdout), "\x00") {
		meta, name, ok := strings.Cut(rec, "\t")
		if f := strings.Split(meta, " "); ok && name == path && len(f) == 3 {
			return backlogScoreBlob{Mode: f[0], Type: f[1], Sha: f[2]}, true, nil
		}
	}
	return b, false, nil
}

// The answers of backlogScoreReason about a script that is not there.
const (
	backlogScoreRemoved    = "driver-absent/DRIVER-REMOVED"
	backlogScoreNoBase     = "driver-absent/DRIVER-ABSENT-UNRESOLVED-BASE"
	backlogScoreNeverBuilt = "EXCLUDED-DRIVER-ABSENT-AT-BASE"
)

// backlogScoreReason says why a receipt that ran in tree measured nothing, or "" when it measured: "exit-<n>",
// "own-shell", or one of the three answers above about a script the receipt was to run and that is not in tree.
// l3base is the commit asked whether it holds that script, "" for none. The error is a git that did not say.
func backlogScoreReason(w base.World, exit int, stderr []byte, tree, receipt, l3base string) (string, error) {
	if m := backlogScoreNoAnswer(exit, stderr); m != "" {
		return m, nil
	}
	if exit != 1 && exit != 127 {
		return "", nil
	}
	for _, op := range backlogScoreDriverOps(receipt) {
		if exit == 1 && !op.Opt {
			continue
		}
		if _, err := w.FS.Stat(tree + "/" + op.Path); err == nil || !backlogScoreMissing(op.Path, stderr) {
			continue
		}
		if l3base == "" {
			return backlogScoreNoBase, nil
		}
		p, ok := backlogScoreTreePath(op.Path)
		if !ok {
			return backlogScoreRemoved, nil
		}
		_, had, err := backlogScoreAt(w, tree, l3base, p)
		switch {
		case err != nil:
			return "", err
		case had:
			return backlogScoreRemoved, nil
		}
		return backlogScoreNeverBuilt, nil
	}
	return "", nil
}

// noAnswer is backlogScoreReason against both the base ref's commit and the merge-base: a script either of
// them holds is not one that was never built. why is the reason in words, "" when the run measured.
func (s *backlogScorer) noAnswer(dir, text string, out base.Out) (member, why string, err error) {
	for _, rev := range []string{s.base, s.r.MergeBase} {
		if member, err = backlogScoreReason(s.r.W, out.Exit, out.Stderr, dir, text, rev); err != nil {
			return "", "", err
		}
		if member != backlogScoreNeverBuilt {
			break
		}
	}
	return member, backlogScoreSay(member, out.Exit, out.Stderr), nil
}

// files returns the paths a one-liner names that are files in a checkout.
func (s *backlogScorer) files(dir, text string) []string {
	var out []string
	for _, p := range backlogScorePaths(text) {
		if info, err := s.r.W.FS.Stat(dir + "/" + p); err == nil && info.IsRegular {
			out = append(out, p)
		}
	}
	return out
}

// place resolves a path a one-liner names inside a fresh checkout. why is not empty when the checkout does not
// hold the file, or when the path leads out of the checkout or to its git file.
func (s *backlogScorer) place(dir, p string) (file, why string) {
	info, err := s.r.W.FS.Stat(dir + "/" + p)
	if err != nil || !info.IsRegular {
		return "", p + " is a file only after the receipt has run"
	}
	file, asked, err := base.PhysicalPathAsked(s.r.W.FS, dir, dir+"/"+p)
	if err != nil {
		return "", p + " cannot be resolved: " + err.Error()
	}
	if !strings.HasPrefix(file, dir+"/") || !strings.HasPrefix(asked, dir+"/") || file == dir+"/.git" || asked == dir+"/.git" {
		return "", p + " leads out of the checkout"
	}
	return file, ""
}

// seeded takes a clean checkout and adds one line to each path. class is not empty when a path could not be
// added to: the row's class then, and why.
func (s *backlogScorer) seeded(paths []string, line string) (dir, class, why string, err error) {
	if dir, err = s.tree(); err != nil {
		return "", "", "", err
	}
	for _, p := range paths {
		file, why := s.place(dir, p)
		if why != "" {
			return dir, backlogScoreUnseedable, why, nil
		}
		s.edits(dir, file[len(dir)+1:])
		if err := s.r.W.FS.Append(file, []byte(line+"\n"), 0o644); err != nil {
			return dir, backlogScoreUnseeded, p + " cannot be added to", nil
		}
	}
	return dir, "", "", nil
}

// tracked says whether the pushed commit holds every script as a file.
func (s *backlogScorer) tracked(scripts []string) (bool, error) {
	for _, p := range scripts {
		name, ok := backlogScoreTreePath(p)
		if !ok {
			return false, nil
		}
		b, had, err := backlogScoreAt(s.r.W, s.r.L.Top, s.r.Head, name)
		if err != nil {
			return false, err
		}
		if !had || b.Type != "blob" {
			return false, nil
		}
	}
	return true, nil
}

// score reads one open entry's shell receipt.
func (s *backlogScorer) score(e backlogEntry) (backlogScoreRow, error) {
	row := func(class, format string, a ...any) backlogScoreRow {
		return backlogScoreRow{Class: class, Label: e.Label, Line: e.Start + 1, Detail: fmt.Sprintf(format, a...)}
	}
	fail := func(err error) (backlogScoreRow, error) { return backlogScoreRow{}, err }
	text := backlogReceiptRead(e).Text
	if text == "" {
		return row(backlogScoreUnscorable, "the one-liner is empty"), nil
	}
	whole, err := s.parses(e.Label, text)
	if err != nil {
		return fail(err)
	}
	if !whole {
		return row(backlogScoreUnscorable, "the one-liner does not parse, so it was not run"), nil
	}

	first, err := s.tree()
	if err != nil {
		return fail(err)
	}
	one, err := s.run(e.Label, first, text)
	if err != nil {
		return fail(err)
	}
	member, why, err := s.noAnswer(first, text, one)
	if err != nil {
		return fail(err)
	}
	paths := s.files(first, text)
	s.drop(first)

	// The second run is no retry: two exits at one commit are the finding.
	second, err := s.tree()
	if err != nil {
		return fail(err)
	}
	lost := ""
	for _, p := range paths {
		if _, why := s.place(second, p); why != "" && lost == "" {
			lost = why
		}
	}
	two, err := s.run(e.Label, second, text)
	if err != nil {
		return fail(err)
	}
	s.drop(second)
	if one.Exit != two.Exit {
		return row(backlogScoreUnstable, "exit %d, then exit %d", one.Exit, two.Exit), nil
	}
	switch {
	case member != "":
		out := row(backlogScoreOutside, "exit %d: %s", one.Exit, why)
		if member != backlogScoreNeverBuilt {
			out.Cannot = member
		}
		return out, nil
	case one.Exit != 0 && one.Exit != 1:
		return row(backlogScoreOutside, "exit %d", one.Exit), nil
	}

	if scripts := backlogScoreScripts(text); scripts != nil {
		ok, err := s.tracked(scripts)
		if err != nil {
			return fail(err)
		}
		if ok {
			return row(backlogScoreScript, "exit %d, runs %s", one.Exit, strings.Join(scripts, " ")), nil
		}
	}
	tokens := backlogScoreTokens(text)
	if len(tokens) == 0 || len(paths) == 0 {
		return row(backlogScoreUnscorable, "exit %d, %d search word(s), %d file(s) named", one.Exit, len(tokens), len(paths)), nil
	}
	if lost != "" {
		return row(backlogScoreUnseedable, "%s", lost), nil
	}
	if one.Exit == 0 {
		return row(backlogScorePassing, "exit 0 as the tree stands"), nil
	}

	// flips answers whether the receipt goes green once line is added to every file it names.
	flips := func(line string) (bool, *backlogScoreRow, error) {
		dir, class, why, err := s.seeded(paths, line)
		if err != nil {
			return false, nil, err
		}
		defer s.drop(dir)
		if class != "" {
			r := row(class, "%s", why)
			return false, &r, nil
		}
		out, err := s.run(e.Label, dir, text)
		return out.Exit == 0, nil, err
	}
	green, bad, err := flips("# " + strings.Join(tokens, " "))
	if err != nil {
		return fail(err)
	}
	if bad != nil {
		return *bad, nil
	}
	named := strings.Join(paths, " ")
	if !green {
		return row(backlogScoreBound, "stays red with its search words in a comment of %s", named), nil
	}
	for _, p := range paths {
		if !backlogScoreStructured(p) {
			continue
		}
		// A line with no search word in it tells a format that broke from words that matched.
		green, bad, err := flips("# probe")
		if err != nil {
			return fail(err)
		}
		if bad != nil {
			return *bad, nil
		}
		if green {
			return row(backlogScoreFormat, "goes green on any line added to %s", named), nil
		}
		break
	}
	return row(backlogScoreProse, "goes green with its search words in a comment of %s", named), nil
}

// backlogScoreRules judges the receipts of the open entries: R2, R3, R4, R6 and R7.
func backlogScoreRules(r *backlogRun) backlogVerdict {
	if r.Reentered {
		return backlogVerdict{Notes: []string{"open receipts: not run and not judged: this run was started from inside a receipt of the same ledger"}}
	}
	if r.MergeBase == "" {
		return backlogVerdict{Err: errBacklogScoreBase}
	}
	open := backlogScoreSort(r.L.Path, r.L.Doc, BacklogDeclaredEmpty(r.L.Raw))
	var rows []backlogScoreRow
	if len(open.Shell) > 0 {
		s, err := backlogScoreStart(r)
		if err != nil {
			return backlogVerdict{Err: err}
		}
		for _, e := range open.Shell {
			row, err := s.score(e)
			if err != nil {
				return backlogVerdict{Err: err}
			}
			rows = append(rows, row)
		}
		if err := s.done(); err != nil {
			return backlogVerdict{Err: err}
		}
	}
	var v backlogVerdict
	v.Findings, v.Notes = backlogScoreJudge(r.L.Path, open, rows, r.Limits)
	return v
}

// backlogScoreDocAt reads a ledger as one commit holds it; had is false when the commit has no such file.
func backlogScoreDocAt(r *backlogRun, rev, path string) (d backlogDoc, had bool, err error) {
	data, had, err := r.filesOf().at(rev, path)
	if err != nil || !had {
		return d, false, err
	}
	if !backlogText(data) {
		return d, false, fmt.Errorf("%s in %s holds bytes that are not UTF-8 text", path, rev)
	}
	return backlogParse(data, r.L.Version), true, nil
}

// backlogClosedRules judges R8: every entry this branch closed, in the ledger, by moving it to the archive, or
// both, has a receipt that passes at the pushed commit.
func backlogClosedRules(r *backlogRun) backlogVerdict {
	if r.Reentered {
		return backlogVerdict{Notes: []string{"closed receipts: not run and not judged: this run was started from inside a receipt of the same ledger"}}
	}
	if r.MergeBase == "" {
		return backlogVerdict{Err: errBacklogScoreBase}
	}
	if !strings.HasPrefix(r.L.Path, r.L.Top+"/") {
		return backlogVerdict{Err: fmt.Errorf("the ledger %s is not under %s, so its history cannot be read", r.L.Path, r.L.Top)}
	}
	rel := r.L.Path[len(r.L.Top)+1:]
	arel := rel[:strings.LastIndex(rel, "/")+1] + "backlog.archive" + backlogMD
	var docs [4]backlogDoc
	for i, at := range []struct{ rev, path string }{{r.Head, rel}, {r.MergeBase, rel}, {r.Head, arel}, {r.MergeBase, arel}} {
		d, had, err := backlogScoreDocAt(r, at.rev, at.path)
		if err != nil {
			return backlogVerdict{Err: err}
		}
		if i == 0 && !had {
			return backlogVerdict{Err: fmt.Errorf("the ledger %s is not in the commit being pushed, so what this branch closed cannot be told", rel)}
		}
		docs[i] = d
	}
	members := backlogScoreMembers(docs[0], docs[1], docs[2], docs[3], r.L.Path, r.L.Top+"/"+arel)
	since := r.MergeBase
	if len(since) > 9 {
		since = since[:9]
	}
	if len(members) == 0 {
		return backlogVerdict{Notes: []string{"closed receipts: this branch closed no entry since " + since + ", so no receipt was run"}}
	}
	s, err := backlogScoreStart(r)
	if err != nil {
		return backlogVerdict{Err: err}
	}
	var v backlogVerdict
	ran, manual := 0, 0
	for _, m := range members {
		why, kind, err := s.confirm(m.Entry)
		if err != nil {
			return backlogVerdict{Err: err}
		}
		switch kind {
		case backlogScoreRan:
			ran++
		case backlogScoreByHand:
			manual++
			v.Notes = append(v.Notes, "closed receipt "+m.Entry.Label+": declared manual, so nothing was run")
		}
		if why != "" {
			v.Findings = append(v.Findings, base.Finding{Rule: "R8", Path: m.Path, Line: m.Entry.Start + 1,
				Text: m.Entry.Label + ": " + m.Kind + ", and " + why + "; fix the receipt or the close"})
		}
	}
	if err := s.done(); err != nil {
		return backlogVerdict{Err: err}
	}
	v.Notes = append(v.Notes, fmt.Sprintf("closed receipts: %d entr(y|ies) closed since %s, %d receipt(s) run, %d manual, %d not confirmed", len(members), since, ran, manual, len(v.Findings)))
	return v
}

// How a closed entry's receipt was answered for.
const (
	backlogScoreRan    = "ran"
	backlogScoreByHand = "manual"
	backlogScoreUnread = "unread"
)

// confirm says why a closed entry's receipt does not confirm the close, or "" when it does.
func (s *backlogScorer) confirm(e backlogEntry) (why, kind string, err error) {
	plan := backlogReceiptRead(e)
	if plan.Kind == backlogReceiptDone {
		if plan.Row.Class == BacklogHandReview {
			return "", backlogScoreByHand, nil
		}
		return "its receipt cannot confirm it (" + plan.Row.Detail + ")", backlogScoreUnread, nil
	}
	if plan.Kind == backlogReceiptShell {
		whole, err := s.parses(e.Label, plan.Text)
		if err != nil {
			return "", "", err
		}
		if !whole {
			return "its receipt does not parse, so it was not run", backlogScoreUnread, nil
		}
	}
	dir, err := s.tree()
	if err != nil {
		return "", "", err
	}
	defer s.drop(dir)
	if plan.Kind != backlogReceiptShell {
		row, err := backlogRunReceipt(s.r.W, dir, e)
		if err != nil {
			return "", "", err
		}
		if row.Class != BacklogCloseCandidate {
			return "its receipt does not confirm it at the pushed commit (" + row.Detail + ")", backlogScoreRan, nil
		}
		return "", backlogScoreRan, nil
	}
	out, err := s.run(e.Label, dir, plan.Text)
	if err != nil {
		return "", "", err
	}
	if out.Exit == 0 {
		return "", backlogScoreRan, nil
	}
	member, said, err := s.noAnswer(dir, plan.Text, out)
	if err != nil {
		return "", "", err
	}
	if member == "" {
		return fmt.Sprintf("its receipt exits %d at the pushed commit, where a close needs 0", out.Exit), backlogScoreRan, nil
	}
	return fmt.Sprintf("its receipt cannot measure its subject at the pushed commit (exit %d: %s)", out.Exit, said), backlogScoreRan, nil
}
