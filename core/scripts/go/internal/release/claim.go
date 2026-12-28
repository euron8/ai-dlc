package release

import (
	"fmt"
	"io"
	"maps"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The two push rules of this unit: the version claim over a range of commits, and the pushed tree.

// The names of the two verbs.
const (
	ClaimVerb           = "check release-version"
	ClaimPushedTreeVerb = "check pushed-tree"
)

// claimOutside is the outcome of a verb of this unit run anywhere but in this repository.
const claimOutside = "not-distribution"

func init() {
	base.Register(base.Verb{Name: ClaimVerb, Usage: "[--range A..B] [--commit SHA]", Run: ClaimCheck, Group: base.GroupReleasePush})
	base.Register(base.Verb{Name: ClaimPushedTreeVerb, Usage: "", Run: ClaimPushedTree, Group: base.GroupReleasePush})
}

// claimCannot answers exit 2 with a reason.
func claimCannot(w base.World, verb, outcome, format string, a ...any) base.Result {
	r := backlogCannot(w, verb, "%s", fmt.Sprintf(format, a...))
	if outcome != "" {
		r.Values = map[string]string{"outcome": outcome}
	}
	return r
}

// The states of an arm, as the values name them.
const (
	claimRan     = "ran"
	claimNotRun  = "not-evaluated"
	claimOnMain  = "on-main"
	claimScoped  = "scoped-out"
	claimGiven   = "given"
	claimDefault = "default"
	claimHead    = "head-only"
	claimNone    = "none"
	claimNoNames = "no-members"
	claimJudged  = "compared"
)

// claimSubjectOf is what one run judges.
type claimSubjectOf struct {
	Commits  []string // the commits, each judged alone; no merge among those of a range
	Tip      string
	Base     string // the range's base, "" when it has none
	WhyNone  string // why it has none
	Range    string // claimGiven, claimDefault or claimHead
	Explicit bool   // the caller named it
}

// ClaimCheck judges the commits a push adds, or those --range or --commit names: that subject, version file
// and changelog heading name one version (A, B), that the range carries one release and takes no heading
// away (C), that the branch carries nothing of local main that origin has not (D), that no tracked file
// holds a committed conflict (E), that a not-discharged citation is spelled exactly (F), that a bundle's
// ledgers are its members' (G) and that no subject is over its ceiling (H). It never reads standard input.
//
// Values: "outcome" ("" when it passes, "refused" when it does not), "checked", "range", "arm_c", "arm_d",
// "arm_g". An arm that did not run is named there and in the line printed.
func ClaimCheck(w base.World, args []string) base.Result {
	if w.Layout != base.Distribution {
		return claimCannot(w, ClaimVerb, claimOutside, "this rule judges the AI/DLC repository only; nothing was read")
	}
	var given [2]string // the range, the commit
	for i := 0; i < len(args); i += 2 {
		x := -1
		switch args[i] {
		case "--range":
			x = 0
		case "--commit":
			x = 1
		default:
			return claimCannot(w, ClaimVerb, "", "unknown argument %s", args[i])
		}
		if i+1 >= len(args) || args[i+1] == "" || args[i+1][0] == '-' {
			return claimCannot(w, ClaimVerb, "", "%s needs a value", args[i])
		}
		if given[x] != "" {
			return claimCannot(w, ClaimVerb, "", "%s is given twice", args[i])
		}
		given[x] = args[i+1]
	}
	if given[0] != "" && given[1] != "" {
		return claimCannot(w, ClaimVerb, "", "give --range or --commit, not both")
	}
	r := leadRepo{w, w.Root}
	if err := r.top(); err != nil {
		return claimCannot(w, ClaimVerb, "", "%v", err)
	}
	res, err := claimRun(r, given[0], given[1])
	if err != nil {
		return claimCannot(w, ClaimVerb, "", "%v", err)
	}
	return res
}

// claimSelect works out what a run judges.
func claimSelect(r leadRepo, rng, one string) (s claimSubjectOf, err error) {
	resolve := func(rev string) (string, error) {
		sha, ok, err := r.commit(rev)
		if err == nil && !ok {
			err = fmt.Errorf("%s names no commit here", rev)
		}
		return sha, err
	}
	first := func(sha, why string) error {
		ps, err := r.parents(sha)
		if err != nil {
			return err
		}
		if len(ps) == 0 {
			s.WhyNone = why
		} else {
			s.Base = ps[0]
		}
		return nil
	}
	if one != "" {
		s.Range, s.Explicit = claimGiven, true
		if s.Tip, err = resolve(one); err != nil {
			return s, err
		}
		s.Commits = []string{s.Tip}
		return s, first(s.Tip, "the commit has no parent")
	}
	if rng != "" {
		s.Range, s.Explicit = claimGiven, true
		from, to, ok := strings.Cut(rng, "..")
		if !ok || from == "" || to == "" || to[0] == '.' || strings.Contains(to, "..") {
			return s, fmt.Errorf("--range %s is not A..B", rng)
		}
		if from, err = resolve(from); err != nil {
			return s, err
		}
		if s.Tip, err = resolve(to); err != nil {
			return s, err
		}
		if s.Base, err = r.mergeBase(from, s.Tip); err != nil {
			return s, err
		}
		if s.Base == "" {
			s.WhyNone = "the two ends of the range share no history"
		}
		s.Commits, err = r.lines("rev-list", "--no-merges", from+".."+s.Tip)
		return s, err
	}
	s.Range = claimDefault
	if s.Tip, err = resolve("HEAD"); err != nil {
		return s, err
	}
	main, err := r.ref(claimOriginMain)
	if err != nil {
		return s, err
	}
	if main == "" {
		s.Range, s.Commits = claimHead, []string{s.Tip}
		return s, first(s.Tip, "there is no origin/main and HEAD has no parent")
	}
	if s.Commits, err = r.lines("rev-list", "--no-merges", main+".."+s.Tip); err != nil {
		return s, err
	}
	if len(s.Commits) == 0 {
		s.Range, s.Commits = claimHead, []string{s.Tip}
	}
	if s.Base, err = r.mergeBase(main, s.Tip); err != nil {
		return s, err
	}
	if s.Base == "" {
		s.WhyNone = "HEAD and origin/main share no history"
	}
	return s, nil
}

const (
	claimOriginMain = "refs/remotes/" + backlogPushBase
	claimLocalMain  = "refs/heads/main"
)

// claimCommits reads the names, subjects and messages of commits, in order.
func claimCommits(r leadRepo, shas []string) ([]claimCommit, error) {
	if len(shas) == 0 {
		return nil, nil
	}
	b, err := r.wantIn([]byte(strings.Join(shas, "\n")+"\n"), "-c", "log.showSignature=false", "log", "-z", "--no-walk=unsorted", "--no-color", "--no-notes",
		"--encoding=UTF-8", "--format=%H%n%h%n%s%n%B", "--no-patch", "--stdin")
	if err != nil {
		return nil, err
	}
	recs := strings.Split(strings.TrimSuffix(string(b), "\x00"), "\x00")
	if len(recs) != len(shas) {
		return nil, fmt.Errorf("git answered %d of %d commits", len(recs), len(shas))
	}
	out := make([]claimCommit, len(recs))
	for i, rec := range recs {
		f := strings.SplitN(rec, "\n", 4)
		if len(f) != 4 || f[0] != shas[i] {
			return nil, fmt.Errorf("git's record %d does not name commit %s", i+1, shas[i])
		}
		out[i] = claimCommit{SHA: f[0], Short: f[1], Subject: f[2], Message: f[3]}
	}
	return out, nil
}

// claimFiles reads files of commits for one claim. What a commit holds at a path does not change, so while it is held it
// is answered from here; a read that failed is not kept. The bytes are shared: nobody writes in them.
type claimFiles struct {
	leadRepo
	held map[string]map[string]claimFile // by the commit's full name, then by path
}

type claimFile struct {
	data  []byte
	there bool
}

// at is leadRepo.at. sha is a full name: a branch or HEAD can move.
func (f *claimFiles) at(sha, path string) (data []byte, ok bool, err error) {
	if h, done := f.held[sha][path]; done {
		return h.data, h.there, nil
	}
	if data, ok, err = f.leadRepo.at(sha, path); err != nil {
		return nil, false, err
	}
	if f.held == nil {
		f.held = map[string]map[string]claimFile{}
	}
	if f.held[sha] == nil {
		f.held[sha] = map[string]claimFile{}
	}
	f.held[sha][path] = claimFile{data, ok}
	return data, ok, nil
}

// text is leadRepo.text over at.
func (f *claimFiles) text(sha, path string) (data []byte, ok bool, err error) {
	if data, ok, err = f.at(sha, path); err == nil {
		err = leadTextJudge(data, sha, path)
	}
	if err != nil {
		return nil, false, err
	}
	return data, ok, nil
}

// claimRun judges a range.
func claimRun(r leadRepo, rng, one string) (base.Result, error) {
	w := r.W
	files := &claimFiles{leadRepo: r}
	s, err := claimSelect(r, rng, one)
	if err != nil {
		return base.Result{}, err
	}
	commits, err := claimCommits(r, s.Commits)
	if err != nil {
		return base.Result{}, err
	}
	var finds []base.Finding
	tip, err := r.line("rev-parse", "--short", s.Tip)
	if err != nil {
		return base.Result{}, err
	}
	armC, fs, err := claimArmC(files, s, tip)
	if err != nil {
		return base.Result{}, err
	}
	finds = append(finds, fs...)
	armD, fs, err := claimArmD(r, s, tip)
	if err != nil {
		return base.Result{}, err
	}
	finds = append(finds, fs...)
	if fs, err = claimArmE(r); err != nil {
		return base.Result{}, err
	}
	finds = append(finds, fs...)
	for _, c := range commits {
		finds = append(finds, claimCitations(c.Short, c.Message)...)
	}
	armG, fs, err := claimArmG(files, commits)
	if err != nil {
		return base.Result{}, err
	}
	finds = append(finds, fs...)
	if fs, err = claimArmNames(files, commits); err != nil {
		return base.Result{}, err
	}
	finds = append(finds, fs...)
	res := base.Result{Findings: finds, Values: map[string]string{"outcome": "", "checked": strconv.Itoa(len(commits)),
		"range": s.Range, "arm_c": armC, "arm_d": armD, "arm_g": armG}}
	word := "PASS"
	if len(finds) > 0 {
		res.Exit, res.Values["outcome"], word = 1, "refused", "REFUSED"
	}
	where := ""
	if s.Range == claimHead {
		where = " (no commit of this branch's own was found; this is HEAD, " + tip + ")"
	}
	fmt.Fprintf(w.Stdout, "%s: %s: %d commit(s) judged%s, %d finding(s); subject, version, conflict and citation arms ran; one-release arm %s; branch-base arm %s; bundle arm %s\n",
		ClaimVerb, word, len(commits), where, len(finds), armC, armD, armG)
	return res, nil
}

// claimArmNames judges what each commit of the range names. It is the last reader of a commit's files and lets them go:
// a long range must not hold them all.
func claimArmNames(r *claimFiles, commits []claimCommit) (finds []base.Finding, err error) {
	for _, c := range commits {
		if c.Version, c.HasVersion, err = r.text(c.SHA, leadVersionPath); err != nil {
			return nil, err
		}
		if c.Changelog, _, err = r.text(c.SHA, leadChangelogPath); err != nil {
			return nil, err
		}
		finds = append(finds, claimNames(c)...)
		delete(r.held, c.SHA)
	}
	return finds, nil
}

// claimArmC judges the range's release headings.
func claimArmC(r *claimFiles, s claimSubjectOf, tip string) (string, []base.Finding, error) {
	if s.Base == "" {
		fmt.Fprintf(r.W.Stdout, "%s: note: the one-release arm did not run: %s\n", ClaimVerb, s.WhyNone)
		return claimNotRun, nil, nil
	}
	was, _, err := r.text(s.Base, leadChangelogPath)
	if err != nil {
		return "", nil, err
	}
	is, _, err := r.text(s.Tip, leadChangelogPath)
	if err != nil {
		return "", nil, err
	}
	gone, added := claimRange(was, is)
	var finds []base.Finding
	if len(gone) > 0 {
		finds = append(finds, base.Finding{Rule: claimRule("C"), Path: tip, Text: fmt.Sprintf(
			"the range takes away release heading(s) its base has: %s; put each back above its own text and this release's heading above that", strings.Join(gone, " "))})
	}
	if len(added) > 1 {
		// An old heading put back is no new release. It is looked for in the base's own history, never from
		// the tip, whose history holds the commit that wrote it.
		top := claimTopHeading(was)
		var fresh, back []string
		for _, v := range added {
			if claimMayBeRestored(v, top) {
				b, err := r.want("log", "-1", "--format=%H", "--no-color", "--no-textconv", "-S## ["+v+"]", s.Base, "--", leadChangelogPath)
				if err != nil {
					return "", nil, err
				}
				if len(b) > 0 {
					back = append(back, v)
					continue
				}
			}
			fresh = append(fresh, v)
		}
		if len(back) > 0 {
			fmt.Fprintf(r.W.Stdout, "%s: note: old release heading(s) put back, not counted: %s\n", ClaimVerb, strings.Join(back, " "))
		}
		if len(fresh) > 1 {
			finds = append(finds, base.Finding{Rule: claimRule("C"), Path: tip, Text: fmt.Sprintf(
				"the range adds %d release headings: %s; put each release on a branch of its own off origin/main", len(fresh), strings.Join(fresh, " "))})
		}
	}
	return claimRan, finds, nil
}

// claimArmD judges what the branch carries of local main.
func claimArmD(r leadRepo, s claimSubjectOf, tip string) (string, []base.Finding, error) {
	if s.Explicit {
		return claimScoped, nil, nil
	}
	out := r.git("symbolic-ref", "-q", "HEAD")
	if out.Err != nil || out.Exit > 1 {
		return "", nil, fmt.Errorf("git symbolic-ref in %s: %s", r.Dir, leadWhy(out))
	}
	if strings.TrimSuffix(string(out.Stdout), "\n") == claimLocalMain {
		return claimOnMain, nil, nil // a push of main is how its commits reach origin
	}
	origin, err := r.ref(claimOriginMain)
	if err != nil {
		return "", nil, err
	}
	local, err := r.ref(claimLocalMain)
	if err != nil {
		return "", nil, err
	}
	if origin == "" || local == "" {
		fmt.Fprintf(r.W.Stdout, "%s: note: the branch-base arm did not run: there is no origin/main or no local main\n", ClaimVerb)
		return claimNotRun, nil, nil
	}
	mine, err := r.lines("rev-list", origin+".."+s.Tip)
	if err != nil {
		return "", nil, err
	}
	theirs, err := r.lines("rev-list", origin+".."+local)
	if err != nil {
		return "", nil, err
	}
	if n := len(claimShared(mine, theirs)); n > 0 {
		return claimRan, []base.Finding{{Rule: claimRule("D"), Path: tip, Text: fmt.Sprintf(
			"the branch carries %d commit(s) of local main that origin/main has not; push main first, then rebase the branch onto origin/main", n)}}, nil
	}
	return claimRan, nil, nil
}

// claimArmE judges the files of HEAD.
func claimArmE(r leadRepo) ([]base.Finding, error) {
	holding := func(mark string) ([]string, error) {
		out := r.git("grep", "-l", "-z", "-G", "--no-color", "--no-recurse-submodules", "-e", "^"+strings.Repeat(mark, 7)+" ", "HEAD", "--")
		if out.Err != nil || out.Exit > 1 || (out.Exit == 1 && len(out.Stdout)+len(out.Stderr) > 0) {
			return nil, fmt.Errorf("git grep in %s: %s", r.Dir, leadWhy(out))
		}
		return claimListed(out.Stdout), nil
	}
	open, err := holding("<")
	if err != nil {
		return nil, err
	}
	shut, err := holding(">")
	if err != nil {
		return nil, err
	}
	var finds []base.Finding
	for _, f := range claimBoth("HEAD:", open, shut) {
		finds = append(finds, base.Finding{Rule: claimRule("E"), Path: f, Text: "the file holds a merge conflict that was committed; settle it and take the marker lines out"})
	}
	return finds, nil
}

// claimArmG judges the bundles among the commits: those whose own change adds two or more `### ` lines to
// the changelog.
func claimArmG(r *claimFiles, commits []claimCommit) (string, []base.Finding, error) {
	if len(commits) == 0 {
		return claimNone, nil, nil
	}
	shas := make([]string, len(commits))
	for i, c := range commits {
		shas[i] = c.SHA
	}
	log, err := r.wantIn([]byte(strings.Join(shas, "\n")+"\n"), "-c", "log.showSignature=false", "-c", "log.showRoot=true", "log", "--no-walk=unsorted", "--format=REL %H",
		"-p", "-U0", "--text", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", "--no-notes", "--stdin", "--", leadChangelogPath)
	if err != nil {
		return "", nil, err
	}
	added := claimSectionsAdded(string(log))
	keep := map[string]bool{} // what the range and the rules before this one read
	for sha := range r.held {
		keep[sha] = true
	}
	for _, sha := range shas {
		keep[sha] = true
	}
	state := claimNone
	var finds []base.Finding
	for _, c := range commits {
		if added[c.SHA] < 2 {
			continue
		}
		say := func(format string, a ...any) {
			finds = append(finds, base.Finding{Rule: claimRule("G"), Path: c.Short, Text: fmt.Sprintf(format, a...)})
		}
		names := claimMembers(c.Message)
		if len(names) == 0 {
			state = claimNoNames
			if claimIsBundle(strings.SplitN(c.Message, "\n", 2)[0]) {
				say("the subject names a bundle and no Members paragraph names a member commit")
			} else {
				fmt.Fprintf(r.W.Stdout, "%s: note: %s adds %d changelog sections and names no member, so no member was compared\n", ClaimVerb, c.Short, added[c.SHA])
			}
			continue
		}
		b, bad, err := claimBundleRead(r, c, names)
		if err != nil {
			return "", nil, err
		}
		if len(bad) > 0 {
			for _, t := range bad {
				say("%s", t)
			}
		} else {
			bads, notes, n, err := claimBundleJudge(b)
			if err != nil {
				return "", nil, err
			}
			for _, t := range bads {
				say("%s", t)
			}
			for _, t := range notes {
				fmt.Fprintf(r.W.Stdout, "%s: note: %s: %s\n", ClaimVerb, c.Short, base.ShownName(t))
			}
			fmt.Fprintf(r.W.Stdout, "%s: %s: %d member(s); sections compared: %d with one member, %d with several, %d with the base, %d release block; %d filed by the release\n",
				ClaimVerb, c.Short, len(b.Members), n.Member, n.Multi, n.Base, n.Block, n.Filed)
		}
		maps.DeleteFunc(r.held, func(sha string, _ map[string]claimFile) bool { return !keep[sha] }) // what this bundle alone read
		if state == claimNone {
			state = claimJudged
		}
	}
	return state, finds, nil
}

// claimLedgersAt reads a commit's three texts.
func claimLedgersAt(r *claimFiles, sha string) (l claimLedgers, err error) {
	for _, f := range []struct {
		to   *[]byte
		path string
	}{{&l.Backlog, leadBacklogPath}, {&l.Archive, leadArchivePath}, {&l.Changelog, leadChangelogPath}} {
		if *f.to, _, err = r.text(sha, f.path); err != nil {
			return l, err
		}
	}
	return l, nil
}

// claimBundleRead reads what a bundle is compared with. bad says why it names no comparable members.
func claimBundleRead(r *claimFiles, c claimCommit, names []string) (b claimBundle, bad []string, err error) {
	shas := make([]string, len(names))
	at := map[string]int{}
	for i, n := range names {
		sha, ok, err := r.commit(n)
		if err != nil {
			return b, nil, err
		}
		if !ok || !strings.HasPrefix(sha, n) {
			bad = append(bad, fmt.Sprintf("member %s, named in the Members paragraph, names no commit here", n))
			continue
		}
		if _, twice := at[sha]; twice {
			bad = append(bad, fmt.Sprintf("member %s is named twice in the Members paragraph", n))
			continue
		}
		shas[i], at[sha] = sha, i
	}
	ps, err := r.parents(c.SHA)
	if err != nil {
		return b, nil, err
	}
	if len(ps) == 0 {
		bad = append(bad, "the release commit has no parent to compare with")
	}
	if len(bad) > 0 {
		return b, bad, nil
	}
	version, _, err := r.text(c.SHA, leadVersionPath)
	if err != nil {
		return b, nil, err
	}
	b.Version = claimVersionText(version)
	if b.Release, err = claimLedgersAt(r, c.SHA); err != nil {
		return b, nil, err
	}
	if b.Base, err = claimLedgersAt(r, ps[0]); err != nil {
		return b, nil, err
	}
	for i, sha := range shas {
		m := claimMember{Short: names[i], Parent: -1}
		mp, err := r.parents(sha)
		if err != nil {
			return b, nil, err
		}
		if len(mp) == 0 {
			bad = append(bad, fmt.Sprintf("member %s has no parent to compare with", names[i]))
			continue
		}
		if x, ok := at[mp[0]]; ok {
			m.Parent = x
		}
		if m.Its, err = claimLedgersAt(r, sha); err != nil {
			return b, nil, err
		}
		if m.Base, err = claimLedgersAt(r, mp[0]); err != nil {
			return b, nil, err
		}
		b.Members = append(b.Members, m)
	}
	b.Resolves = claimResolver(r, c.SHA)
	return b, bad, nil
}

// claimResolver answers from one commit's files whether a citation's lines hold its phrase. The changelog
// and the live backlog move with every release, so a line number into either holds nothing.
func claimResolver(r *claimFiles, sha string) func(c BacklogCite) (bool, error) {
	var tracked []string
	files := map[string][]string{}
	return func(c BacklogCite) (bool, error) {
		if tracked == nil {
			names, err := r.names("ls-tree", "-r", "-z", "--full-tree", "--name-only", sha)
			if err != nil {
				return false, err
			}
			tracked = names
		}
		path := BacklogCiteResolve(tracked, c.Path)
		if path == BacklogCiteConsumer || path == BacklogCiteNoFile || path == leadChangelogPath || path == leadBacklogPath {
			return false, nil
		}
		lines, ok := files[path]
		if !ok {
			b, there, err := r.at(sha, path)
			if err != nil {
				return false, err
			}
			if !there {
				return false, fmt.Errorf("%s is listed in commit %s and cannot be read", path, sha)
			}
			if backlogText(b) { // a file that is no text holds no phrase
				lines = record.LedgerSplit(b)
			}
			files[path] = lines
		}
		return backlogTextCiteHeld(lines, c) == "", nil
	}
}

// ClaimPushedTree judges what a push delivers against what the push's checks read: every commit pushed has
// the tree of HEAD, and the work tree has no change. It reads git's lines on standard input; with none, or
// with deletions alone, there is nothing to judge. An input that base.InputHeld names is refused unread.
func ClaimPushedTree(w base.World, args []string) base.Result {
	if w.Layout != base.Distribution {
		return claimCannot(w, ClaimPushedTreeVerb, claimOutside, "this rule judges the AI/DLC repository only; nothing was read")
	}
	if len(args) != 0 {
		return claimCannot(w, ClaimPushedTreeVerb, "", "it takes no argument")
	}
	if base.InputHeld(w) {
		return claimCannot(w, ClaimPushedTreeVerb, "", "standard input is a terminal or a socket and was not read: git's lines for the push come from a file or a pipe")
	}
	var in []byte
	var err error
	if w.Stdin != nil {
		in, err = io.ReadAll(w.Stdin)
	}
	if err != nil {
		return claimCannot(w, ClaimPushedTreeVerb, "", "standard input cannot be read: %v", err)
	}
	refs, err := claimPushRefs(in)
	if err != nil {
		return claimCannot(w, ClaimPushedTreeVerb, "", "%v", err)
	}
	var pushed []claimPushRef
	for _, p := range refs {
		if !claimZeroSHA(p.LocalSHA) {
			pushed = append(pushed, p)
		}
	}
	if len(pushed) == 0 {
		return base.Result{Status: "SKIP", Reason: "empty"}
	}
	r := leadRepo{w, w.Root}
	if err := r.top(); err != nil {
		return claimCannot(w, ClaimPushedTreeVerb, "", "%v", err)
	}
	head, err := r.line("rev-parse", "--verify", "HEAD^{tree}")
	if err != nil {
		return claimCannot(w, ClaimPushedTreeVerb, "", "%v", err)
	}
	refuse := func(outcome, path, format string, a ...any) base.Result {
		return base.Result{Exit: 1, Values: map[string]string{"outcome": outcome}, Findings: []base.Finding{{Rule: outcome, Path: path, Text: fmt.Sprintf(format, a...)}}}
	}
	for _, p := range pushed {
		tree, err := r.line("rev-parse", "--verify", p.LocalSHA+"^{tree}")
		if err != nil {
			return claimCannot(w, ClaimPushedTreeVerb, "", "the tree of %s cannot be read: %v", p.LocalSHA, err)
		}
		if tree != head {
			return refuse("pushed-tree", p.RemoteRef, "%s delivers another tree than this work tree's HEAD, which is what the checks read; push from a clean worktree detached at that commit", p.LocalSHA)
		}
	}
	st, err := r.want("--no-optional-locks", "status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		return claimCannot(w, ClaimPushedTreeVerb, "", "%v", err)
	}
	if len(st) > 0 {
		return refuse("dirty-tree", backlogFirst(strings.SplitN(string(st), "\n", 2)[0], 120), "the work tree has a change that is not in the commit pushed; push from a clean worktree")
	}
	fmt.Fprintf(w.Stdout, "%s: PASS: %d ref(s) deliver this work tree's own tree\n", ClaimPushedTreeVerb, len(pushed))
	return base.Result{Values: map[string]string{"outcome": ""}}
}
