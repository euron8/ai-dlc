package checks

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

// HeldStoriesVerb says whether every story the sprint owes is in flight, done or held by a sound hold.
const HeldStoriesVerb = "check held-stories"

// heldMaxHours is how old a hold may be when the environment sets no other age.
const heldMaxHours = 4

func init() {
	base.Register(base.Verb{Name: HeldStoriesVerb, Usage: "[--snapshot <path>]", Run: HeldStories})
}

// heldArgs reads the one argument both verbs take: the snapshot, the project's own without it.
func heldArgs(w base.World, args []string) (snapshot string, ok bool) {
	if len(args) == 0 {
		return record.SnapshotPath(w), true
	}
	if len(args) == 2 && args[0] == "--snapshot" && args[1] != "" {
		return args[1], true
	}
	return "", false
}

// heldOnSnapshot is the option that makes a printed snapshot command act on the file that was judged, "" where the
// command does so without one. It names the file with no link in its path: the snapshot verb puts a new file in the
// place of the last name it is given, and a link there would no longer lead to the snapshot.
func heldOnSnapshot(w base.World, path string) (string, error) {
	file, err := base.PhysicalPath(w.FS, w.Cwd, path)
	if err != nil {
		return "", fmt.Errorf("the path of the snapshot %s: %w", base.ShownName(path), err)
	}
	if own, err := base.PhysicalFile(w.FS, w.Cwd, record.SnapshotPath(w)); err == nil && own == file {
		return "", nil
	}
	return " --snapshot " + heldWord(file), nil
}

// heldFile reads a file that has to be there.
func heldFile(w base.World, path, what string) ([]byte, error) {
	st, err := w.FS.Stat(path)
	switch {
	case err != nil && base.NothingThere(err), err == nil && !st.IsRegular:
		return nil, fmt.Errorf("no %s at %s", what, base.ShownName(path))
	case err != nil:
		return nil, err
	}
	return w.FS.ReadFile(path)
}

// heldLoad reads what both verbs start from: the snapshot and the stories of the sprint.
func heldLoad(w base.World, path string) (snap heldSnapshot, stories []heldStory, err error) {
	data, err := heldFile(w, path, "snapshot")
	if err != nil {
		return snap, nil, err
	}
	list, err := record.SprintStories(w, w.Root, false)
	if err != nil {
		return snap, nil, fmt.Errorf("the stories of the sprint cannot be listed: %w", err)
	}
	place, err := record.StoriesDeclared(w)
	if err != nil {
		return snap, nil, fmt.Errorf("where the stories lie cannot be told: %w", err)
	}
	for _, s := range list {
		stories = append(stories, heldStoryOf(s, place))
	}
	lines, err := heldLines(data)
	if err != nil {
		return snap, nil, fmt.Errorf("%w in %s", err, base.ShownName(path))
	}
	fenced, open := round.MergeReviewFenceLines(heldJoin(lines))
	if snap, err = heldRead(lines, fenced, open); err != nil {
		return snap, nil, fmt.Errorf("%w in %s", err, base.ShownName(path))
	}
	snap.Raw = data
	return snap, stories, nil
}

// heldAge is the age limit in hours. A value that is not a plain whole number is an error; so is one written with
// a leading zero, which a shell reads in another base.
func heldAge(set string) (int64, error) {
	if set == "" {
		return heldMaxHours, nil
	}
	n, err := strconv.ParseInt(set, 10, 64)
	if err != nil || strings.Trim(set, "0123456789") != "" || (len(set) > 1 && set[0] == '0') || n > 1<<40 {
		return 0, fmt.Errorf("AI_DLC_HOLD_MAX_HOURS '%s' is not a whole number of hours", set)
	}
	return n, nil
}

// heldStoryReadable says why the story file of an entry cannot be read. A file that is not there is no error.
func heldStoryReadable(w base.World, s record.SprintStory) error {
	under := func(p string) string {
		if strings.HasPrefix(p, "/") {
			return p
		}
		return w.Root + "/" + p
	}
	if s.Resolved != "" {
		_, err := base.ReadPlain(w.FS, under(s.Resolved))
		return err
	}
	if s.File != "" {
		if _, err := w.FS.Stat(under(s.File)); err != nil && !base.NothingThere(err) {
			return err
		}
	}
	return nil
}

// heldEdges is the declared edges. refused is why they cannot be taken as declared. A story file that is there and
// cannot be read is an error: its edges are not known.
func heldEdges(w base.World) (edges []record.SprintEdge, refused string, err error) {
	var se *record.SprintError
	refusal := func(err error) bool { return errors.As(err, &se) && se.Exit == 1 }
	list, err := record.SprintStories(w, w.Root, true)
	if err != nil && !refusal(err) {
		return nil, "", err
	}
	for _, s := range list {
		if err := heldStoryReadable(w, s); err != nil {
			return nil, "", fmt.Errorf("the story file of %s cannot be read: %w", s.Key, err)
		}
	}
	edges, err = record.SprintEdges(w, w.Root)
	if err != nil && refusal(err) {
		return nil, se.Msg, nil
	}
	return edges, "", err
}

// HeldStories is the verb. Its lines are on standard output, for Exit 0 and Exit 1 alike. When something it needs
// cannot be read or run it answers Exit 2 with the reason on standard error and prints no line.
func HeldStories(w base.World, args []string) base.Result {
	path, ok := heldArgs(w, args)
	if !ok {
		return base.Usage(w, HeldStoriesVerb)
	}
	r := heldRun{w: heldWorldOf(w)}
	if err := r.judge(path); err != nil {
		return base.Refuse(w, "held-stories: UNEVALUABLE -- %s", artifactBudgetOneLine(err.Error()))
	}
	fmt.Fprint(w.Stdout, r.out.String())
	if r.found {
		return base.Result{Exit: 1}
	}
	return base.Result{}
}

// heldRun is one evaluation: the lines so far and whether one of them is a finding.
type heldRun struct {
	w       base.World
	out     strings.Builder
	found   bool
	noGit   bool // the project root holds no git checkout
	stories []heldStory
	// Where the lead records lie, as record.MergeLeadAsk gave it; leadSaid is "" until git has answered. It holds for the
	// whole call, which starts only git commands that read.
	leadAt, leadSaid string
}

func (r *heldRun) finding(format string, a ...any) {
	r.found = true
	r.print(format, a...)
}

func (r *heldRun) print(format string, a ...any) { fmt.Fprintf(&r.out, format+"\n", a...) }

func (r *heldRun) judge(path string) error {
	hours, err := heldAge(r.w.Env("AI_DLC_HOLD_MAX_HOURS"))
	if err != nil {
		return err
	}
	snap, stories, err := heldLoad(r.w, path)
	if err != nil {
		return err
	}
	if snap.Step != nil {
		return fmt.Errorf("%w in %s", snap.Step, base.ShownName(path))
	}
	for _, s := range stories {
		if heldNearly(s.Status, heldReady) || heldNearly(s.Status, heldDraft) {
			return fmt.Errorf("the status %q of story %s holds a character outside ASCII", s.Status, s.Key)
		}
	}
	r.stories = stories
	edges, refused, err := heldEdges(r.w)
	if err != nil {
		return err
	}
	if _, err := r.w.FS.Stat(r.w.Root + "/.git"); err != nil {
		if !base.NothingThere(err) {
			return err
		}
		r.noGit = true
	}
	on, err := heldOnSnapshot(r.w, path)
	if err != nil {
		return err
	}
	now := r.w.Now().Unix()
	acc := heldDecide(heldInput{Stories: stories, Snap: snap, Edges: edges, Now: now, MaxHours: hours, On: on})
	for _, l := range acc.Lines {
		r.finding("%s", l)
	}
	for _, k := range acc.NoRow {
		_, there, err := r.lead(stories[k].record())
		if err != nil {
			return err
		}
		if !there {
			r.finding("UNACCOUNTED %s", stories[k].label())
		}
	}
	for _, m := range acc.Missing {
		_, there, err := r.lead(stories[m.Story].record())
		if err != nil {
			return err
		}
		if !there {
			r.finding("MISSING-HOLD %s %s", base.ShownName(m.Edge.Key), base.ShownName(m.Edge.Pred))
			r.print("  run: %s", strings.Replace(record.HeldEdgeCommand(m.Edge, now), record.SnapshotUpdateVerb, record.SnapshotUpdateVerb+on, 1))
		}
	}
	if err := r.content(acc); err != nil {
		return err
	}
	switch {
	case refused != "":
		r.finding("EDGE-INVALID %s", base.ShownName(refused))
	case len(edges) == 0:
		r.print("edges: PENDING -- no story declares needs_tip")
	}
	if r.found {
		r.print("held-stories: FAIL -- see the findings above; dispatch or hold each UNACCOUNTED story, close each STALE-HOLD, act on or re-stamp each AGED-HOLD, rewrite each MALFORMED-HOLD as `%s`, run the printed commands of each UNBLOCKED, act on each HOLD-UNEVALUABLE as its line names, merge the branches of each NEEDS-MERGE, run the printed command of each MISSING-HOLD, close each UNDECLARED-HOLD or declare its edge, fix each EDGE-INVALID", HeldGrammar)
	} else {
		r.print("held-stories: OK -- %d stories, every story the account owes held or in flight", len(stories))
	}
	return nil
}

// lead finds a lead record by its name. A project with no git checkout has none, and "" names none.
func (r *heldRun) lead(name string) (path string, there bool, err error) {
	if r.noGit || name == "" {
		return "", false, nil
	}
	if r.leadSaid == "" {
		if r.leadAt, r.leadSaid, err = record.MergeLeadAsk(r.w, r.w.Root); err != nil {
			return "", false, fmt.Errorf("the lead record of %s: %w", name, err)
		}
	}
	if path, err = record.MergeLeadPathFrom(r.w, r.leadAt, r.leadSaid, name); err != nil {
		return "", false, fmt.Errorf("the lead record of %s: %w", name, err)
	}
	st, err := r.w.FS.Stat(path)
	if err != nil {
		if base.NothingThere(err) {
			return path, false, nil
		}
		return path, false, err
	}
	return path, st.IsRegular, nil
}

// The answers for one branch of a content hold.
type heldMet int

const (
	heldMetYes     heldMet = iota
	heldMetNot             // the predecessor is still at work: nothing is printed
	heldMetPending         // met but for the commit of its report
	heldMetUnknown         // the record or the tree does not say
)

// heldBranch is the answer for one branch; Tip is "" for a branch that is gone.
type heldBranch struct {
	Met heldMet
	Why string
	Tip string
}

// met decides one branch: a live one is met when it carries a commit past the dispatch, no worktree on it has a
// tracked change, and its report is committed at its tip; one that is gone, when the report is in the project's
// own HEAD.
func (r *heldRun) met(branch string, trees []heldWorktree) (heldBranch, error) {
	unknown := func(format string, a ...any) (heldBranch, error) {
		return heldBranch{Met: heldMetUnknown, Why: fmt.Sprintf(format, a...)}, nil
	}
	path, there, err := r.lead(heldBranchRecord(branch))
	if err != nil {
		return heldBranch{}, err
	}
	if !there {
		return unknown("no dispatch record at %s", base.ShownName(path))
	}
	var lead heldLead
	for key, at := range map[string]*string{"dispatch": &lead.Dispatch, "worktree": &lead.Worktree, "deliverable": &lead.Deliverable} {
		if *at, _, err = record.MergeLeadGet(r.w, path, key); err != nil {
			return heldBranch{}, fmt.Errorf("the lead record %s: %w", base.ShownName(path), err)
		}
	}
	rel, why := heldDeliverable(path, lead)
	if why != "" {
		return unknown("%s", why)
	}
	tip, other, err := heldBranchTip(r.w, branch)
	if err != nil {
		return heldBranch{}, err
	}
	if other {
		return unknown("the branch is stored under a name of other letter case")
	}
	if tip == "" {
		got, err := heldLook(r.w, "HEAD:"+rel)
		if err != nil {
			return heldBranch{}, err
		}
		if got.There && got.Type == "blob" {
			return heldBranch{}, nil
		}
		if got.There {
			return unknown("the branch is gone and %s is no file in the lead checkout HEAD, so it is no report", base.ShownName(rel))
		}
		return unknown("the branch is gone and %s is not in the lead checkout HEAD", base.ShownName(rel))
	}
	if lead.Dispatch == "" {
		return unknown("the dispatch record %s carries no dispatch: line", base.ShownName(path))
	}
	from := heldObject{}
	if heldCommitRE.MatchString(lead.Dispatch) {
		if from, err = heldLook(r.w, lead.Dispatch+"^{commit}"); err != nil {
			return heldBranch{}, err
		}
	}
	if !from.There {
		return unknown("the dispatch record %s dispatch: line (%s) names no commit here", base.ShownName(path), base.ShownName(lead.Dispatch))
	}
	past, _, err := heldGit(r.w, r.w.Root, "", nil, "rev-list", "--max-count=1", from.ID+".."+tip)
	if err != nil {
		return heldBranch{}, err
	}
	if past == "" {
		return heldBranch{Met: heldMetNot}, nil
	}
	present := false
	for _, dir := range heldOn(trees, branch) {
		st, err := r.w.FS.Stat(dir)
		if err != nil && !base.NothingThere(err) {
			return heldBranch{}, err
		}
		if err != nil || !st.IsDir {
			continue
		}
		present = true
		changed, _, err := heldGit(r.w, dir, "", nil, "--no-optional-locks", "status", "--porcelain", "--untracked-files=no")
		if err != nil {
			return heldBranch{}, err
		}
		if changed != "" {
			return heldBranch{Met: heldMetNot}, nil
		}
	}
	got, err := heldLook(r.w, tip+":"+rel)
	if err != nil {
		return heldBranch{}, err
	}
	if got.There && got.Type != "blob" {
		return unknown("%s is no file at the branch tip, so it is no report", base.ShownName(rel))
	}
	if !got.There || got.Empty {
		return heldBranch{Met: heldMetPending, Why: heldNotCommitted(rel, present)}, nil
	}
	return heldBranch{Tip: tip}, nil
}

// content judges the stories whose every hold is a content hold.
func (r *heldRun) content(acc heldAccount) error {
	if len(acc.Content) == 0 {
		return nil
	}
	var trees []heldWorktree
	if !r.noGit {
		list, _, err := heldGit(r.w, r.w.Root, "", nil, "worktree", "list", "--porcelain", "-z")
		if err == nil {
			trees, err = heldWorktrees(list)
		}
		if err != nil {
			return err
		}
	}
	for _, c := range acc.Content {
		label := r.stories[c.Story].label()
		met := true
		var live, tips []string
		for _, b := range c.Branches {
			if r.noGit {
				met = false
				r.finding("HOLD-UNEVALUABLE %s %s %s is not a git checkout", label, b, base.ShownName(r.w.Root))
				continue
			}
			if acc.Awaiting[b] {
				_, there, err := r.lead(heldBranchRecord(b))
				if err != nil {
					return err
				}
				if !there {
					met = false
					continue
				}
			}
			got, err := r.met(b, trees)
			if err != nil {
				return err
			}
			met = met && got.Met == heldMetYes
			switch got.Met {
			case heldMetPending:
				r.print("PENDING %s %s %s", label, b, got.Why)
			case heldMetUnknown:
				r.finding("HOLD-UNEVALUABLE %s %s %s", label, b, got.Why)
			}
			if got.Tip != "" {
				live, tips = append(live, b), append(tips, got.Tip)
			}
		}
		if !met {
			continue
		}
		from, err := r.baseOf(live, tips)
		if err != nil {
			return err
		}
		if from == "" {
			r.finding("NEEDS-MERGE %s %s", label, strings.Join(c.Branches, ","))
			continue
		}
		r.finding("UNBLOCKED %s %s", label, strings.Join(c.Branches, ","))
		if c.Name == "" {
			continue // no dispatch can be named, and a close without one would lose the hold
		}
		r.print("  run: %s %s %s %s", HeldProgram, HeldDispatchVerb, c.Name, heldWord(from))
		for _, l := range c.Closes {
			r.print("%s", l)
		}
	}
	return nil
}

// baseOf is the branch to dispatch from: the live branch whose tip holds every other, or where the project's own
// checkout stands when every branch is gone. "" when no tip holds the others.
func (r *heldRun) baseOf(live, tips []string) (string, error) {
	if len(live) == 0 {
		return heldHere(r.w)
	}
	for i := range live {
		all := true
		for j := range live {
			if i == j {
				continue
			}
			_, exit, err := heldGit(r.w, r.w.Root, "", []int{1}, "merge-base", "--is-ancestor", tips[j], tips[i])
			if err != nil {
				return "", err
			}
			if exit == 1 {
				all = false
				break
			}
		}
		if all {
			return live[i], nil
		}
	}
	return "", nil
}
