package update

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/derive"
	"ai-dlc/internal/record"
)

const (
	classifyDeriveLimit = 10 * time.Minute // everything a side runs
	classifyOwedWait    = time.Minute
	classifyLogUnnamed  = "reconcile-log-unnamed"
)

// ClassifyJoin finds the project's records that name a file the pull changes: those of the current sprint and the
// living ones. Unscoped is why the records could not be told apart by sprint; every record is read then.
func ClassifyJoin(w base.World, r ClassifyRefs) (ClassifyJoined, error) {
	return classifyJoin(classifyWorld(w, r), r, false)
}

// classifyJoin with all finds every one that holds a derivation.
func classifyJoin(w base.World, r ClassifyRefs, all bool) (j ClassifyJoined, err error) {
	changes, err := r.Dist.Changes(r.Base, r.Theirs, "core")
	if err != nil {
		return j, err
	}
	for _, c := range changes {
		if at, placed := base.MapToInstalled(c.Path); placed {
			j.Moved = append(j.Moved, at)
		}
	}
	slices.Sort(j.Moved)
	j.Moved = slices.Compact(j.Moved)
	files, _, err := r.Proj.Walk(record.OutputName)
	if err != nil {
		return j, err
	}
	files = slices.DeleteFunc(files, func(f string) bool { return !strings.HasSuffix(f, ".md") })
	if len(j.Moved) == 0 && !all {
		j.Listed = len(files)
		return j, nil
	}
	if scopes, err := derive.Scope(w, r.Proj.Root(), files); err != nil {
		j.Unscoped = err.Error()
	} else {
		kept := files[:0:0]
		for i, f := range files {
			switch scopes[i] {
			case "PAST":
				j.Past++
			case "HISTORY":
				j.History++
			default:
				kept = append(kept, f)
			}
		}
		files = kept
	}
	j.Listed = len(files)
	for _, f := range files {
		text, there, err := r.Proj.Read(f)
		if err != nil || !there {
			if j.Unreadable == "" {
				j.Unreadable = f
			}
			continue
		}
		j.Read++
		hits := 0
		for _, b := range derive.Blocks(text) {
			if all && (b.CRLF || b.Close == 0) {
				hits++ // what it holds cannot be judged, and that is a row
			}
			for _, p := range b.Pairs {
				if all || slices.ContainsFunc(j.Moved, func(m string) bool { return strings.Contains(p.Command, m) }) {
					hits++
				}
			}
		}
		if j.Hits += hits; hits > 0 {
			j.Files = append(j.Files, f)
		}
	}
	if j.Hits == 0 && j.Read == j.Listed {
		j.Unscoped = "" // no record of any sprint matters
	}
	return j, nil
}

// classifyDiffer is one comparison of a project's derivations before and after a pull.
type classifyDiffer struct {
	w        base.World // stands in the project
	r        ClassifyRefs
	o        ClassifyDiffOptions
	join     ClassifyJoined
	before   Proj          // the tree the pull started from
	bw       base.World    // stands in it
	own      bool          // it is this comparison's own worktree
	tmp      *classifyTemp // what holds it, where it is
	deadline time.Time
	notes    []ClassifyDiffNote
	ranges   map[string]string // fullRange
	unasked  error
}

// classifyStop is a refusal: its cause is one word.
type classifyStop struct{ cause, text string }

func (s *classifyStop) Error() string { return s.text }

func classifyStopf(cause, format string, a ...any) error {
	return &classifyStop{cause, fmt.Sprintf(format, a...)}
}

func (c *classifyDiffer) note(reason, subject, format string, a ...any) {
	c.notes = append(c.notes, ClassifyDiffNote{reason, subject, fmt.Sprintf(format, a...)})
}

// ClassifyDifferential runs the project's recorded derivations before and after the pull. After a write the
// incoming release answers this, through its own verb: the running program is the old one.
func ClassifyDifferential(w base.World, r ClassifyRefs, o ClassifyDiffOptions) (ClassifyDiffReport, error) {
	c := &classifyDiffer{w: classifyWorld(w, r), r: r, o: o}
	rep, err := c.run()
	var stop *classifyStop
	if errors.As(err, &stop) {
		return ClassifyDiffReport{Outcome: ClassifyDiffRefused, Cause: stop.cause, Text: stop.text, OutOfScope: c.join.Past + c.join.History}, err
	}
	if err != nil {
		return ClassifyDiffReport{Outcome: ClassifyDiffRefused, Cause: "unreadable", Text: err.Error()}, err
	}
	rep.Notes, rep.OutOfScope = c.notes, c.join.Past+c.join.History
	return rep, nil
}

var classifyLogRE = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func (c *classifyDiffer) run() (rep ClassifyDiffReport, err error) {
	if c.o.LogName == "" {
		c.o.LogName = classifyLogUnnamed
	}
	if !classifyLogRE.MatchString(c.o.LogName) {
		return rep, classifyStopf("usage", "the log's name must be letters, digits, dots, underscores and hyphens, not %q", c.o.LogName)
	}
	root := c.r.Proj.Root()
	if out := c.r.Proj.Git(nil, "rev-parse", "--verify", "-q", "HEAD"); out.Err != nil || out.Exit != 0 {
		return rep, classifyStopf("consumer", "the project is no git work tree with a commit, so the tree this pull started from cannot be found")
	}
	if is, there, err := c.r.Proj.Lstat(record.OutputName); err != nil {
		return rep, err
	} else if is.IsLink {
		return rep, classifyStopf("corpus", "%s is a link: the records behind it were not looked at. Put the directory itself there", record.OutputName)
	} else if !there || !is.IsDir {
		return rep, classifyStopf("corpus", "the project has no %s, so there is no record to look at", record.OutputName)
	}
	if c.join, err = classifyJoin(c.w, c.r, c.o.Record); err != nil {
		return rep, err
	}
	switch j := c.join; {
	case j.Unscoped != "":
		return rep, classifyStopf("scope", "which records belong to the current sprint is not known: %s", j.Unscoped)
	case j.Unreadable != "":
		return rep, classifyStopf("join", "%s could not be read, so which records hold a derivation is not known", base.ShownName(j.Unreadable))
	case !c.o.Record && len(j.Moved) == 0:
		return rep, classifyStopf("join", "the pull changes no core file, so no derivation can be of its doing. Look at --base and --theirs")
	case !c.o.Record && len(j.Files) == 0:
		return rep, classifyStopf("join", "no derivation names a file this pull changes")
	}
	if n := c.join.Past + c.join.History; n > 0 {
		c.note("out-of-scope", "", "%d records of finished sprints and %d archived ones were not opened: they are not this pull's to repair", c.join.Past, c.join.History)
	}
	if len(c.join.Files) == 0 {
		c.note("join", "", "no record of the current sprint and no living one holds a derivation, so nothing was run and nothing is owed")
		return c.finish(rep, nil)
	}

	commit := ""
	if c.o.BaseRoot != "" {
		if err := c.given(); err != nil {
			return rep, err
		}
	} else {
		if commit, err = c.started(); err != nil {
			return rep, err
		}
		if c.o.Record {
			moved, err := c.treeMoved(commit)
			if err != nil {
				return rep, err
			}
			if !moved {
				c.note("unmoved", "", "the project holds exactly the tree of %s, the one this pull started from, so no derivation can have broken and none was run", commit)
				return c.finish(rep, nil)
			}
		}
		end, err := c.worktree(commit)
		if err != nil {
			return rep, err
		}
		defer end()
	}
	if err := c.control(); err != nil {
		return rep, err
	}

	c.deadline = c.w.Now().Add(classifyDeriveLimit)
	targets := make([]string, len(c.join.Files))
	for i, f := range c.join.Files {
		targets[i] = root + "/" + f
	}
	from, into := c.both(targets)
	if err := c.late(); err != nil {
		return rep, err
	}
	for _, s := range []struct{ side, why string }{{"the tree before the pull", from.Refused}, {"the project", into.Refused}} {
		if s.why != "" {
			return rep, classifyStopf("validator", "the derivations could not be run in %s: %s", s.side, s.why)
		}
	}
	all, why := classifyDerivedJoin(root, from, into)
	if why != "" {
		return rep, classifyStopf("validator", "%s. Run it again when nothing else writes there", why)
	}
	rep.Compared = len(all)
	pass, now, superseded, unrun := classifyDerivedCounts(all)
	switch {
	case len(all) == 0 && len(into.Grammar) == 0:
		return rep, classifyStopf("validator", "the records that hold a derivation gave none to run")
	case unrun != nil:
		return rep, classifyStopf("unrun", "%s did not run to a verdict on both sides (before: %s; now: %s), so whether the pull broke it is not known: %s", base.ShownName(unrun.key()),
			classifyDerivedWord(unrun.from.Kind), classifyDerivedWord(unrun.into.Kind), cmp.Or(unrun.from.Why, unrun.into.Why))
	case pass == 0 && now > 0:
		return rep, classifyStopf("base-root", "no derivation reproduces in the tree before the pull and %d do in the project: that is not the tree this pull started from", now)
	}
	c.note("superseded", "", "%d of %d derivations are replaced by a later copy in the same record; only the later one is run and counted", superseded, len(all))
	if err := c.shifts(all); err != nil {
		return rep, err
	}
	if err := c.operands(all); err != nil {
		return rep, err
	}
	if err := c.overlay(all); err != nil {
		return rep, err
	}
	var count map[string]int
	rep.Rows, count = classifyDerivedRows(root, all, into.Grammar)

	var owed, shifted []record.OwedRow
	for _, d := range all {
		switch d.status() {
		case ClassifyDerivedFailing:
			owed = append(owed, record.OwedRow{Kind: record.OwedKindOwed, Key: d.key(), Command: d.into.Command, Recorded: d.into.Recorded, Actual: d.into.Actual})
		case ClassifyDerivedShifted:
			shifted = append(shifted, *d.shifted)
			c.note("line-shift", d.key(), "only the line numbers moved; the text it cites is the same before and after the pull, so it is not owed")
		}
	}
	if err := c.others(); err != nil {
		return rep, err
	}
	c.note("summary", "", "%d derivations in %d files: %d %s, %d %s, %d %s, %d %s, %d %s, %d reproduce on both sides", len(all), len(targets),
		count[ClassifyDerivedFailing], ClassifyDerivedFailing, count[ClassifyDerivedShifted], ClassifyDerivedShifted, count[ClassifyDerivedPassing], ClassifyDerivedPassing,
		count[ClassifyDerivedStale], ClassifyDerivedStale, count[ClassifyDerivedUnassessable], ClassifyDerivedUnassessable, count[""])
	return c.finish(rep, append(owed, shifted...))
}

// late refuses once the time for running derivations is over: nothing it left can be told from a broken one.
func (c *classifyDiffer) late() error {
	if c.w.Now().Before(c.deadline) {
		return nil
	}
	return classifyStopf("time-limit", "the derivations did not finish in %s, so nothing is said of them and nothing was recorded. Run it again", classifyDeriveLimit)
}

// both runs the derivations in the two trees at once.
func (c *classifyDiffer) both(targets []string) (from, into derive.Report) {
	var wait sync.WaitGroup
	wait.Add(1)
	go func() {
		defer wait.Done()
		from = c.side(c.bw, c.before, targets, true)
	}()
	into = c.side(c.w, c.r.Proj, targets, true)
	wait.Wait()
	return from, into
}

func (c *classifyDiffer) side(w base.World, at Proj, targets []string, shifts bool) derive.Report {
	o := derive.Options{Targets: targets, Root: at.Root(), Deadline: c.deadline, KeepOutput: c.own}
	if shifts {
		o.ShiftRecord, o.ShiftRoot = record.OwedPath(c.w), c.r.Proj.Root()
	}
	return derive.Run(w, o)
}

// given takes the caller's tree for the one the pull started from, when its stamp says so.
func (c *classifyDiffer) given() error {
	p, err := ProjOpen(c.w, c.o.BaseRoot)
	if err != nil {
		return classifyStopf("base-root", "--base-root cannot be opened: %v", err)
	}
	if out := p.Git(nil, "rev-parse", "--verify", "-q", "HEAD"); out.Err != nil || out.Exit != 0 {
		return classifyStopf("base-root", "--base-root is no git work tree with a commit; derivations run git")
	}
	text, _, err := p.Read(StampRel)
	if err != nil {
		return classifyStopf("base-root", "the stamp of --base-root cannot be read: %v", err)
	}
	if !c.isBase(text) {
		return classifyStopf("base-root", "the stamp of --base-root does not say that both the rulebook and the update tool are at %s or, the tool, before it. Give a checkout of the commit this pull started from, the one before the update tool updated itself", c.r.Base)
	}
	c.stand(p)
	return nil
}

func (c *classifyDiffer) stand(p Proj) {
	c.before, c.bw = p, classifyWorld(c.w, ClassifyRefs{Proj: p})
}

// isBase says a stamp names the base release, with an update tool no newer.
func (c *classifyDiffer) isBase(text []byte) bool {
	s, err := StampParse(text)
	if err != nil {
		return false
	}
	at, err := c.r.Dist.Commit(s.Commit.Value)
	if err != nil || at != c.r.Base {
		return false
	}
	tool, err := s.Machinery()
	if err != nil {
		return false
	}
	if tool, err = c.r.Dist.Commit(tool); err != nil {
		return false
	}
	old, err := c.r.Dist.IsAncestor(tool, c.r.Base)
	return err == nil && (old || tool == c.r.Base)
}

// started is the newest commit of the project's own line whose stamp names the base release.
func (c *classifyDiffer) started() (string, error) {
	out := c.r.Proj.Git(nil, "rev-list", "--first-parent", "HEAD")
	if out.Err != nil || out.Exit != 0 {
		return "", classifyStopf("base-root", "the project's history cannot be read%s", distSaid(out))
	}
	commits := strings.Split(strings.TrimSuffix(string(out.Stdout), "\n"), "\n")
	var ask strings.Builder
	for _, id := range commits {
		ask.WriteString(id + ":" + StampRel + "\n")
	}
	out = c.r.Proj.Git([]byte(ask.String()), "cat-file", "--batch-check=%(objectname)")
	stamps := strings.Split(strings.TrimSuffix(string(out.Stdout), "\n"), "\n")
	if out.Err != nil || out.Exit != 0 || len(stamps) != len(commits) {
		return "", classifyStopf("base-root", "the stamps in the project's history cannot be read%s", distSaid(out))
	}
	asked := map[string]bool{}
	for i, id := range stamps {
		if !distIsID(id) || asked[id] { // not an id: that commit has no stamp
			continue
		}
		asked[id] = true
		text := c.r.Proj.Git(nil, "cat-file", "blob", id)
		if text.Err != nil || text.Exit != 0 {
			return "", classifyStopf("base-root", "a stamp in the project's history cannot be read%s", distSaid(text))
		}
		if c.isBase(text.Stdout) {
			return commits[i], nil
		}
	}
	return "", classifyStopf("base-root", "no commit of the project's own line has a stamp that names %s with an update tool no newer, so the tree this pull started from cannot be found. Name a checkout of it with --base-root: the commit before the one in which the update tool updated itself", c.r.Base)
}

// treeMoved says whether the project differs from a commit of its own anywhere, a file git ignores included. The
// marker of a running pull and the record this writes do not count.
func (c *classifyDiffer) treeMoved(commit string) (bool, error) {
	for _, args := range [][]string{{"diff", "--no-ext-diff", "--name-only", "-z", commit, "--"}, {"ls-files", "--others", "-z"}} {
		out := c.r.Proj.Git(nil, args...)
		if out.Err != nil || out.Exit != 0 {
			return false, classifyStopf("base-root", "the project cannot be compared with %s%s", commit, distSaid(out))
		}
		for _, p := range strings.Split(string(out.Stdout), "\x00") {
			if p != "" && p != KeyApplyingRel && p != c.owedRel() {
				return true, nil
			}
		}
	}
	return false, nil
}

// fullRange is a pull's range with whole commit ids, or the range as it stands when the release clone does not hold both.
// unasked keeps why git could not tell.
func (c *classifyDiffer) fullRange(text string) string {
	if full, is := c.ranges[text]; is {
		return full
	}
	full := text
	if a, b, is := strings.Cut(text, ".."); is {
		var ids []string
		for _, ref := range []string{a, b} {
			id, held, err := classifyHeld(c.r.Dist, ref)
			if err == nil {
				ids = append(ids, id)
			} else if held {
				c.unasked = err
			}
		}
		if len(ids) == 2 {
			full = ids[0] + ".." + ids[1]
		}
	}
	if c.ranges == nil {
		c.ranges = map[string]string{}
	}
	c.ranges[text] = full
	return full
}

func (c *classifyDiffer) owedRel() string {
	return strings.TrimPrefix(record.OwedPath(c.w), c.r.Proj.Root()+"/")
}

// worktree checks a commit of the project out into a temporary directory. end takes it away, and so does the end of
// the process.
func (c *classifyDiffer) worktree(commit string) (end func(), err error) {
	tmp, err := classifyTempNew(c.w)
	if err != nil {
		return nil, classifyStopf("tmp", "no place for temporary files: %v", err)
	}
	at := tmp.dir + "/" + path.Base(tmp.dir) // no other run has the name: neither the path nor git's own directory, named after it, is another's
	var done atomic.Bool
	var kept atomic.Value // where git keeps the worktree's own files
	// Nothing is held over the command: after a signal the call that waits for it never returns.
	remove := func(w base.World) {
		if done.Load() {
			return
		}
		if link, err := tmp.fsys.ReadFile(at + "/.git"); err == nil { // before git can be stopped with this file gone
			if dir := classifyKeptAt(string(link), path.Base(at)); dir != "" {
				// Git may give it from the worktree. A link in its place would lead to a directory of another name.
				if dir, err = base.PhysicalPath(tmp.fsys, at, dir); err == nil && classifyKeptAt("gitdir: "+dir, path.Base(at)) != "" {
					kept.Store(dir)
				}
			}
		}
		cmd := base.Cmd{Dir: c.r.Proj.Root(), Argv: []string{"git", "worktree", "remove", "--force", "--force", at}, Unset: DistGitVars()} // twice: also one git was still making
		if out := w.Run(cmd); out.Err != nil || out.Exit != 0 {
			// Git refuses a tree whose .git file it had removed when it was stopped, and takes a tree that is gone. The verb and the
			// exit function delete one after the other: a directory that the other takes away meanwhile ends a deletion.
			_ = tmp.do(func() error { return classifyRemoveAll(tmp.fsys, at) })
			if out := w.Run(cmd); out.Err != nil || out.Exit != 0 {
				// Stopped later still, git knows the worktree no more and leaves the rest of its files.
				_ = tmp.do(func() error {
					dir, _ := kept.Load().(string)
					if dir == "" {
						return nil
					}
					if _, err := tmp.fsys.Lstat(dir + "/gitdir"); !base.NothingThere(err) {
						return err // with that file git still lists it
					}
					return classifyRemoveAll(tmp.fsys, dir)
				})
			}
		}
		done.Store(true)
	}
	if c.w.AtExit != nil {
		c.w.AtExit(remove) // runs before the directory's own
	}
	end = func() { remove(c.w); _ = tmp.end() }
	if out := c.r.Proj.Git(nil, "-c", "core.hooksPath=/dev/null", "worktree", "add", "--detach", at, commit); out.Err != nil || out.Exit != 0 {
		// Git that ended by itself, with no worktree of ours here, has taken away what it made: an entry of this name is another run's, and
		// is not asked for. A hook that failed leaves the worktree whole, and git that was killed may leave any part of it.
		_, err := c.w.FS.Lstat(at + "/.git")
		done.Store(out.Err == nil && out.Exit <= 128 && base.NothingThere(err))
		end()
		return nil, classifyStopf("base-root", "a worktree of %s could not be made%s", commit, distSaid(out))
	}
	p, err := ProjOpen(c.w, at)
	if err != nil {
		end()
		return nil, err
	}
	c.stand(p)
	c.own, c.tmp = true, tmp
	return end, nil
}

// classifyKeptAt is the directory a worktree's .git file names, where it is one that git made for a worktree of that name; else "".
func classifyKeptAt(link, name string) string {
	dir, is := strings.CutPrefix(strings.TrimSuffix(link, "\n"), "gitdir: ")
	more, ours := strings.CutPrefix(path.Base(dir), name) // git adds a number where the name was taken
	if !is || !ours || strings.Trim(more, "0123456789") != "" || path.Base(path.Dir(dir)) != "worktrees" {
		return ""
	}
	return dir
}

// control says how many of the files the pull changes differ between the two trees. None is no comparison, unless
// the whole trees were already found to differ.
func (c *classifyDiffer) control() error {
	differ := 0
	for _, f := range c.join.Moved {
		a, err := classifyOursAt(c.before, f)
		if err != nil {
			return err
		}
		b, err := classifyOursAt(c.r.Proj, f)
		if err != nil {
			return err
		}
		if a.Blob != b.Blob { // what a derivation reads; a mode or a link to the same bytes changes no answer
			differ++
		}
	}
	if differ == 0 && (!c.o.Record || c.o.BaseRoot != "") {
		return classifyStopf("control", "none of the %d files this pull changes differs between the tree before it and the project, so both sides would run in the same tree. Either nothing was applied, or that is not the tree the pull started from", len(c.join.Moved))
	}
	c.note("control", "", "%d of the %d files this pull changes differ between the tree before it and the project", differ, len(c.join.Moved))
	return nil
}

// shifts finds those of the broken derivations whose line numbers alone moved.
func (c *classifyDiffer) shifts(all []classifyDerived) error {
	var at []int
	var commands []string
	for i, d := range all {
		// One the base side passed only by a recorded shift cites lines that moved once already.
		if d.status() == ClassifyDerivedFailing && d.from.Kind != derive.KindLineShift {
			at, commands = append(at, i), append(commands, d.into.Command)
		}
	}
	if len(at) == 0 {
		return nil
	}
	var from, into []derive.ShiftDigest
	var wait sync.WaitGroup
	wait.Add(1)
	go func() {
		defer wait.Done()
		from = derive.ShiftText(c.bw, derive.ShiftOptions{Root: c.before.Root(), Base: c.before.Root(), Deadline: c.deadline}, commands)
	}()
	into = derive.ShiftText(c.w, derive.ShiftOptions{Root: c.r.Proj.Root(), Base: c.before.Root(), Deadline: c.deadline}, commands)
	wait.Wait()
	if err := c.late(); err != nil {
		return err
	}
	for n, i := range at {
		if from[n].Eligible && into[n].Eligible && from[n].Text == into[n].Text {
			all[i].shifted = &record.OwedRow{Kind: record.OwedKindShifted, Key: all[i].key(), Command: commands[n], Recorded: from[n].Whole, Actual: from[n].Text}
		}
	}
	return nil
}

// operands counts the derivations that fail before the pull and name a file only the project has.
func (c *classifyDiffer) operands(all []classifyDerived) error {
	n := 0
	for _, d := range all {
		if d.superseded() || classifyDerivedWord(d.from.Kind) == classifyDerivedPass {
			continue
		}
		for _, word := range classifyOperands(d.into.Command) {
			if !strings.Contains(word, "/") {
				continue
			}
			if _, here, err := c.r.Proj.Stat(word); err != nil || !here || c.inside(word) == "" {
				continue
			}
			if _, there, err := c.before.Stat(word); err == nil && !there {
				n++
				break
			}
		}
	}
	if n > 0 {
		c.note("operands", "", "%d derivations that already failed before the pull name a file only the project holds, one git does not track; they are not this pull's doing", n)
	}
	return nil
}

// inside is where in the project a word leads, every link followed; "" for the root itself, a place outside it, or one
// that cannot be told.
func (c *classifyDiffer) inside(word string) string {
	root := c.r.Proj.Root()
	at, err := base.PhysicalPath(c.w.FS, root, word)
	if err != nil {
		return ""
	}
	if rel, is := strings.CutPrefix(at, root+"/"); is {
		return rel
	}
	return ""
}

// others names what else can move a derivation: files changed in the project that are not this pull's, and
// worktrees of other comparisons whose process does not run here.
func (c *classifyDiffer) others() error {
	out := c.r.Proj.Git(nil, "status", "--porcelain", "-z", "--no-renames")
	if out.Err != nil || out.Exit != 0 {
		return classifyStopf("consumer", "the state of the project's files cannot be read%s", distSaid(out))
	}
	for _, e := range strings.Split(string(out.Stdout), "\x00") {
		if len(e) < 4 {
			continue
		}
		p := e[3:]
		if strings.HasSuffix(p, "/") && strings.HasPrefix(c.owedRel(), p) { // git names a new directory, not the files in it
			in := c.r.Proj.Git(nil, "ls-files", "--others", "--exclude-standard", "-z", "--", p)
			if in.Err == nil && in.Exit == 0 && string(in.Stdout) == c.owedRel()+"\x00" {
				continue
			}
		}
		if _, ours := slices.BinarySearch(c.join.Moved, p); ours || p == KeyApplyingRel || p == c.owedRel() {
			continue
		}
		c.note("uncommitted", p, "changed in the project, not committed, and not one this pull changes: a derivation that reads it can move for a reason the pull does not own")
	}
	if out = c.r.Proj.Git(nil, "worktree", "list", "--porcelain"); out.Err != nil || out.Exit != 0 {
		return nil // only a hint
	}
	for _, line := range strings.Split(string(out.Stdout), "\n") {
		at, is := strings.CutPrefix(line, "worktree ")
		if !is {
			continue
		}
		parts := strings.Split(path.Base(path.Dir(at)), ".")
		if len(parts) != 3 || parts[0] != "ai-dlc-classify" {
			continue
		}
		pid, err := strconv.Atoi(parts[1])
		if _, alive := c.w.Alive(pid); err != nil || alive || pid == c.w.Pid {
			continue
		}
		// A process number says nothing about another container, so no command to take it away is given: it would take a live one's.
		c.note("worktree", at, "a worktree of another comparison, which is running in another container or was killed. Leave it: nothing here depends on it.")
	}
	return nil
}

// finish writes the record, the last thing done, and says how the comparison ended.
func (c *classifyDiffer) finish(rep ClassifyDiffReport, owed []record.OwedRow) (ClassifyDiffReport, error) {
	if c.o.Record {
		if err := c.write(owed); err != nil {
			return rep, err
		}
	}
	rep.Outcome = ClassifyDiffNone
	rep.Text = "this pull broke no recorded derivation. " + ClassifyDerivedStale + " rows were broken before it; an " + ClassifyDerivedUnassessable + " row is not cleared by this and wants a person"
	if n := len(slices.DeleteFunc(slices.Clone(rep.Rows), func(r ClassifyDerivation) bool { return r.Status != ClassifyDerivedFailing })); n > 0 {
		rep.Outcome = ClassifyDiffBroken
		rep.Text = fmt.Sprintf("%d derivations reproduced before this pull and fail after it. Point each at the place core holds the thing now, then run this again", n)
	}
	return rep, nil
}

func (c *classifyDiffer) write(owed []record.OwedRow) error {
	refuse := func(format string, a ...any) error {
		return classifyStopf("record", format+"; nothing was recorded", a...)
	}
	var files []string
	for i := range owed {
		owed[i].Range, owed[i].Log = c.r.Base+".."+c.r.Theirs, c.o.LogName
		if parsed, err := record.OwedParse(owed[i].Text()); err != nil || len(parsed) != 1 || parsed[0].Key != owed[i].Key {
			return refuse("%s cannot be written as a row of the record of owed derivations", base.ShownName(owed[i].Key))
		}
		files = append(files, owed[i].Key[:strings.LastIndexByte(owed[i].Key, ':')])
	}
	scopes, err := derive.Scope(c.w, c.r.Proj.Root(), files)
	if err != nil {
		return refuse("which records belong to the current sprint is no longer known: %v", err)
	}
	for i, s := range scopes {
		if s == "PAST" || s == "HISTORY" {
			return refuse("%s was the current sprint's or a living record when this began and is not now. Run it again", base.ShownName(files[i]))
		}
	}
	dir, err := c.r.Proj.gitPath("--absolute-git-dir") // anew: see GitDir
	if err == nil {
		err = c.w.FS.Mkdir(dir+"/ai-dlc-pull", 0o755)
	}
	if err != nil {
		return refuse("the lock of the record of owed derivations has no place: %v", err)
	}
	unlock, err := c.w.Lock(base.LockSpec{Dir: dir + "/ai-dlc-pull/owed.lock", Wait: classifyOwedWait})
	if err != nil {
		return refuse("the record of owed derivations is held by another run: %v", shownErr(err))
	}
	defer unlock()
	at := record.OwedPath(c.w)
	have, err := record.OwedText(c.w, at)
	absent := errors.Is(err, record.ErrOwedAbsent)
	if err != nil && !absent {
		return refuse("%v", shownErr(err))
	}
	text, already := classifyOwedNew(have, owed, c.fullRange)
	if c.unasked != nil {
		return refuse("whether the release clone holds a pull the record names could not be told: %v", c.unasked)
	}
	if already > 0 {
		c.note("recorded", "", "%d of the rows stand in the record of owed derivations already, for this same pull, and were not written again", already)
	}
	if text == "" && !absent {
		return nil
	}
	if err = c.w.FS.Mkdir(path.Dir(at), 0o755); err == nil {
		err = c.w.FS.Append(at, []byte(text), 0o644) // empty too: a record with no row says "measured, nothing owed"
	}
	if err != nil {
		return refuse("the record of owed derivations cannot be written: %v", err)
	}
	return nil
}

// classifyOverlayMost is how many ignored files are laid into the tree before the pull for one derivation.
const classifyOverlayMost = 4096

// overlay looks at the derivations still counted as broken. The tree before the pull is a checkout and holds none of
// the files the project's git ignores; a derivation that reads one differs for that reason alone. So those files,
// where the pull writes nothing, are laid into the checkout and the derivation is run there again: when it prints what
// it prints in the project, it was stale before the pull too.
func (c *classifyDiffer) overlay(all []classifyDerived) error {
	kept := []string(nil)
	laid := map[string]bool{}
	var tried []int
	for i, d := range all {
		if d.status() != ClassifyDerivedFailing {
			continue
		}
		if !c.own {
			c.note("overlay", d.key(), "the project's ignored files were not laid into the tree given with --base-root, which is not written to; the row stands")
			continue
		}
		if kept == nil {
			var core [][]string
			for _, ref := range []string{c.r.Base, c.r.Theirs} {
				files, err := c.r.Dist.Files(ref)
				if err != nil {
					return err
				}
				names := make([]string, len(files))
				for n, f := range files {
					names[n] = f.Path
				}
				core = append(core, names)
			}
			kept = classifyKeptPlaces(core...)
		}
		n, why := c.lay(d.into.Command, kept, laid)
		if why != "" {
			c.note("overlay", d.key(), "the project's ignored files could not be tried as the cause: %s; the row stands", why)
		} else if n > 0 {
			tried = append(tried, i)
		}
	}
	if len(tried) == 0 {
		return nil
	}
	var targets []string
	for _, i := range tried {
		targets = append(targets, all[i].from.Path)
	}
	again := c.side(c.bw, c.before, slices.Compact(targets), false)
	if err := c.late(); err != nil {
		return err
	}
	type place struct {
		path string
		line int
	}
	now := map[place]derive.Derivation{}
	for _, d := range again.Derivations {
		now[place{d.Path, d.Line}] = d
	}
	for _, i := range tried {
		d := &all[i]
		if b := now[place{d.from.Path, d.from.Line}]; b.Compared && d.into.Compared && b.Command == d.into.Command && slices.Equal(b.Output, d.into.Output) {
			d.ignored = true
			c.note("overlay", d.key(), "with the project's ignored files laid into the tree before the pull it prints the same there as in the project, so those files are the difference and the pull is not. It is not owed; it stays stale until they or the record change")
		} else {
			c.note("overlay", d.key(), "with the project's ignored files laid into the tree before the pull it still prints something else there, so more than those files moved it; the row stands")
		}
	}
	return nil
}

// lay puts the ignored files under a command's operands into the tree before the pull and says how many there are.
func (c *classifyDiffer) lay(command string, kept []string, laid map[string]bool) (n int, why string) {
	var operands []string
	for _, word := range classifyOperands(command) {
		if _, there, err := c.r.Proj.Lstat(word); err != nil || !there {
			continue
		}
		at := c.inside(word)
		if at == "" {
			return 0, "it names the project's root or a place outside it"
		}
		operands = append(operands, at)
	}
	if len(operands) == 0 {
		return 0, "no word of its command is a path in the project"
	}
	args := append([]string{"--literal-pathspecs", "status", "--porcelain", "-z", "--ignored", "-uall", "--no-renames", "--"}, operands...)
	out := c.r.Proj.Git(nil, args...)
	if out.Err != nil || out.Exit != 0 {
		return 0, "git does not say which files under its operands are ignored"
	}
	files, why := classifyIgnored(string(out.Stdout), kept)
	switch {
	case why != "":
		return 0, why
	case len(files) > classifyOverlayMost:
		return 0, fmt.Sprintf("%d ignored files lie under its operands, more than the %d that are tried", len(files), classifyOverlayMost)
	}
	for _, f := range files {
		if laid[f] {
			continue
		}
		if why := c.layOne(f); why != "" {
			return 0, why
		}
		laid[f] = true
	}
	return len(files), ""
}

func (c *classifyDiffer) layOne(f string) (why string) {
	shown := base.ShownName(f)
	info, there, err := c.r.Proj.Lstat(f)
	if err != nil || !there || !info.IsRegular {
		return shown + " is no plain file"
	}
	if _, there, err = c.before.Lstat(f); err != nil || there {
		return "the tree before the pull holds " + shown + " itself"
	}
	for dir := path.Dir(f); dir != "."; dir = path.Dir(dir) {
		at, there, err := c.before.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) || err == nil && !there {
			continue
		}
		if err != nil || !at.IsDir { // a link would lead the write out of the checkout
			return base.ShownName(dir) + " is no directory in the tree before the pull"
		}
	}
	text, _, err := c.r.Proj.Read(f)
	if err == nil {
		at := c.before.Root() + "/" + f
		err = c.tmp.do(func() error { // both or neither: the exit function takes the tree away for good
			if err := c.w.FS.Mkdir(path.Dir(at), 0o755); err != nil {
				return err
			}
			return c.w.FS.WriteFile(at, text, info.Mode&0o777)
		})
	}
	if err != nil {
		return shown + " could not be copied"
	}
	return ""
}
