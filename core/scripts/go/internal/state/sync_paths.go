package state

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"sync"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// SyncArtifactPathsVerb plans, or performs and verifies, the renames that put a project's artifacts onto the
// path grammar: `<area>/s<N>/...`, with no sprint anywhere else in the path.
const SyncArtifactPathsVerb = record.SyncArtifactPathsName

const (
	syncPathsEvery = 1000 // progress is said once in this many files
	syncPathsBatch = 256  // moves staged by one index update
	syncPathsAgain = ". Settle that, then run again"
)

// SyncArtifactPaths is the verb. Without --apply it changes nothing. Every file it will not move is a
// finding. Values: outcome (planned, applied, refused, failed), planned, refused (named while the plan was
// made); a dry run also sources and destinations, one a line in the same order; an apply also moved.
func SyncArtifactPaths(w base.World, args []string) base.Result {
	a, ok := syncPathsParseArgs(args)
	if !ok {
		return base.Usage(w, SyncArtifactPathsVerb)
	}
	w, err := base.OwnGitWorld(w, w.Root)
	if err != nil {
		return base.Refuse(w, "%s: %v; nothing was moved", SyncArtifactPathsVerb, base.ShownName(err.Error()))
	}
	in := base.Git(w, w.Root, "rev-parse", "--is-inside-work-tree", "--show-prefix")
	prefix, ok := syncPathsPrefix(in.Stdout)
	if in.Err != nil || in.Exit != 0 || !ok {
		return base.Refuse(w, "%s: %s is not a git work tree; without git a bad run could not be undone", SyncArtifactPathsVerb, base.ShownName(w.Root))
	}
	r, grammar, err := SyncPathsDeclared(w, a.Grammar)
	if err != nil {
		return base.Refuse(w, "%s: %v", SyncArtifactPathsVerb, base.ShownName(err.Error()))
	}
	if a.Apply {
		st := base.Git(w, w.Root, "status", "--porcelain")
		if st.Err != nil || st.Exit != 0 {
			return base.Refuse(w, "%s: git status did not run, so whether the work tree is clean is unknown", SyncArtifactPathsVerb)
		}
		if len(st.Stdout) > 0 {
			return base.Refuse(w, "%s: the work tree is dirty; commit first, so that a stopped run can be undone", SyncArtifactPathsVerb)
		}
	}
	ls := base.Git(w, w.Root, append([]string{"ls-files", "-z", "--"}, r.Asked...)...)
	if ls.Err != nil || ls.Exit != 0 {
		return base.Refuse(w, "%s: git ls-files over the scan roots did not run, so no artifact was listed", SyncArtifactPathsVerb)
	}

	p, err := syncPathsMakePlan(w, r, syncPathsRecords(ls.Stdout))
	if err != nil {
		return base.Refuse(w, "%s: %v", SyncArtifactPathsVerb, base.ShownName(err.Error()))
	}
	res := base.Result{Findings: p.refused, Values: map[string]string{
		"planned": strconv.Itoa(len(p.moves)), "refused": strconv.Itoa(len(p.refused))}}
	if a.Apply {
		res.Values["moved"] = "0"
	} else {
		var from, to []string
		for _, m := range p.moves {
			from, to = append(from, m.Src), append(to, m.Dest)
		}
		res.Values["sources"], res.Values["destinations"] = strings.Join(from, "\n"), strings.Join(to, "\n")
	}
	end := func(exit int, outcome, format string, v ...any) base.Result {
		res.Exit, res.Values["outcome"] = exit, outcome
		fmt.Fprintf(w.Stdout, "VERDICT: "+format+"\n", v...)
		return res
	}
	syncPathsPrintPlan(w, r, grammar, a, p)

	if len(p.moves) == 0 {
		if len(p.refused) > 0 {
			return end(1, "refused", "nothing can be moved, %d file(s) refused. Resolve them and run again.", len(p.refused))
		}
		fmt.Fprintf(w.Stdout, "VERDICT: already conforming; %d tracked file(s) were read and none carries a sprint outside its sprint directory.\n", p.scanned)
		res.Status, res.Reason = "SKIP", "empty"
		return res
	}
	if !a.Apply {
		return end(0, "planned", "%d move(s) planned, %d file(s) refused. Nothing was written; run again with --apply to perform them.", len(p.moves), len(p.refused))
	}

	run := &syncPathsApply{prefix: prefix}
	w.AtExit(func(xw base.World) { run.undo(xw, true) })
	moved, stay, err := run.apply(w, p.moves)
	res.Values["moved"] = strconv.Itoa(moved)
	res.Findings = append(res.Findings, stay...)
	if errors.Is(err, errSyncPathsStopped) {
		res.Exit, res.Values["outcome"] = 1, "failed" // the exit function has put back and said what is owed
		return res
	}
	if err != nil {
		fmt.Fprintf(w.Stderr, "%s: %s\n", SyncArtifactPathsVerb, base.ShownName(err.Error()))
		return end(1, "failed", "stopped after %d of %d planned move(s), which are staged: %v", moved, len(p.moves), base.ShownName(err.Error()))
	}
	if len(stay) > 0 {
		return end(1, "failed", "%d of %d planned move(s) applied, each verified; %d could not be made and are named, with nothing of them changed. What was moved is staged.", moved, len(p.moves), len(stay))
	}
	return end(0, "applied", "%d of %d planned move(s) applied, each verified, %d file(s) refused. Nothing was deleted and no content changed; review with git status, then commit.",
		moved, len(p.moves), len(p.refused))
}

// SyncPathsDeclared asks package base what the grammar and the project declare. given is a grammar file, "" for the
// tree's own. With an error, no Roots means that they are not known; Roots beside an error are right, and it is the
// areas or the ids that could not be read. What of them could be read is set.
func SyncPathsDeclared(w base.World, given string) (r SyncPathsRules, grammar string, err error) {
	if grammar, err = base.ArtifactGrammarFile(w, w.Root, given); err != nil {
		return r, "", err
	}
	lines, err := base.ArtifactScanRoots(w, w.Root, given)
	if err != nil {
		return r, "", err
	}
	if r.Roots = syncPathsWords(lines); len(r.Roots) == 0 {
		return r, "", fmt.Errorf("%s declares only blank scan roots", base.ShownName(grammar))
	}
	r.Asked = append(append(r.Asked, lines...), r.Roots...)
	var unread error
	r.Areas, err = base.ArtifactAreas(w, w.Root, given)
	if r.NotSprint, unread = base.ArtifactNotSprintIDs(w, w.Root); err == nil {
		err = unread
	}
	return r, grammar, err
}

// syncPathsPlan is what a run would do, and what it says about it.
type syncPathsPlan struct {
	scanned, stories int
	moves            []SyncPathsMove
	refused          []base.Finding // one a file
	recovered        []string       // printed rows
	inferred         map[string]int // area -> files
}

func syncPathsMakePlan(w base.World, r SyncPathsRules, files []string) (p syncPathsPlan, err error) {
	p.inferred = map[string]int{}
	if len(files) >= syncPathsEvery {
		fmt.Fprintf(w.Stderr, "%s: %d tracked file(s) to read\n", SyncArtifactPathsVerb, len(files))
	}
	for _, src := range files {
		if p.scanned++; p.scanned%syncPathsEvery == 0 {
			fmt.Fprintf(w.Stderr, "%s: read %d of %d\n", SyncArtifactPathsVerb, p.scanned, len(files))
		}
		var h SyncPathsHeader
		if checks.ArtpathLegacyStory(src) {
			p.stories++
			h = SyncPathsHeaderOf(w, src)
		}
		a := SyncPathsDecide(r, src, h)
		if a.Rule != "" {
			p.refused = append(p.refused, base.Finding{Rule: a.Rule, Path: base.ShownName(src), Text: a.Text + syncPathsAgain})
			continue
		}
		if a.Dest == "" {
			continue
		}
		p.moves = append(p.moves, SyncPathsMove{Src: src, Dest: a.Dest})
		if a.Channel != "" {
			p.recovered = append(p.recovered, fmt.Sprintf("s%-6s %-11s %s", a.Sprint, a.Channel, base.ShownName(src)))
		}
		if a.Inferred {
			p.inferred[a.Area]++
		}
	}
	moves, refused := syncPathsCollide(p.moves, syncPathsFolds(w, p.moves))
	for _, f := range refused {
		f.Text += syncPathsAgain
		p.refused = append(p.refused, f)
	}
	p.moves = nil
	tracked, listed, err := syncPathsListed(w, len(moves) > 0)
	if err != nil {
		return p, err
	}
	for _, m := range moves {
		_, err := syncPathsFree(w, m, tracked)
		if up := syncPathsListedAbove(listed, m.Dest); up != "" {
			err = fmt.Errorf("its destination %s is not made: %s is itself in the index (a file, a link or a submodule), and a directory of that name, in any letter case, is not put beside it", base.ShownName(m.Dest), base.ShownName(up))
		}
		if err != nil {
			p.refused = append(p.refused, base.Finding{Rule: syncPathsDestExists, Path: base.ShownName(m.Src), Text: base.ShownName(err.Error()) + "; resolve which of them is the artifact and run again"})
			continue
		}
		if st, err := w.FS.Lstat(w.Root + "/" + m.Src); err != nil || !st.IsRegular {
			p.refused = append(p.refused, base.Finding{Rule: syncPathsNoFile, Path: base.ShownName(m.Src), Text: syncPathsNotAFile(m.Dest)})
			continue
		}
		p.moves = append(p.moves, m)
	}
	// A path listed twice (a merge conflict) is one file refused.
	sort.SliceStable(p.refused, func(i, j int) bool { return p.refused[i].Path < p.refused[j].Path })
	once := p.refused[:0]
	for i, f := range p.refused {
		if i == 0 || f.Path != once[len(once)-1].Path {
			once = append(once, f)
		}
	}
	p.refused = once
	return p, nil
}

// syncPathsListed is what the index holds, inside the scan roots or not, because an area may lie outside them all:
// tracked is every path and every directory above one, listed is every path by its name in small letters. Git is
// asked only when a file is to move.
func syncPathsListed(w base.World, asked bool) (tracked map[string]bool, listed map[string]string, err error) {
	if !asked {
		return nil, nil, nil
	}
	ls := base.Git(w, w.Root, "ls-files", "-z")
	if ls.Err != nil || ls.Exit != 0 {
		return nil, nil, errors.New("git ls-files did not run, so what the index holds where files would go is unknown")
	}
	tracked, listed = map[string]bool{}, map[string]string{}
	for _, f := range syncPathsRecords(ls.Stdout) {
		listed[base.LowerASCII(f)] = f
		for ; f != "" && !tracked[f]; f = syncPathsParent(f) {
			tracked[f] = true
		}
	}
	return tracked, listed, nil
}

// SyncPathsHeaderOf reads the header of a story that is on the disk. Anything but a regular file, a link to one included, is not opened.
func SyncPathsHeaderOf(w base.World, src string) SyncPathsHeader {
	at := w.Root + "/" + src
	if st, err := w.FS.Lstat(at); err != nil || !st.IsRegular {
		return SyncPathsHeader{Unread: true}
	}
	data, err := w.FS.ReadFile(at)
	if err != nil {
		return SyncPathsHeader{Unread: true}
	}
	return SyncPathsReadHeader(data)
}

// SyncPathsBlocked is why each move that no command may be printed for cannot be made, by its source: another of them
// needs its destination; something is there; or the source is no regular file. It asks the disk, not the index: a tracked
// path that is gone from the disk is free. Letter case is compared from A to Z alone, as in the migration, which looks at
// the disk again before each move; a command that is printed has to do the same.
func SyncPathsBlocked(w base.World, moves []SyncPathsMove) map[string]string {
	kept, refused := syncPathsCollide(moves, syncPathsFolds(w, moves))
	blocked := map[string]string{}
	for _, m := range moves {
		// Both lists hold the moves in their order.
		if len(kept) == 0 || kept[0] != m {
			blocked[m.Src], refused = refused[0].Text, refused[1:]
			continue
		}
		kept = kept[1:]
		if _, err := syncPathsFree(w, m, nil); err != nil {
			blocked[m.Src] = err.Error()
		} else if st, err := w.FS.Lstat(w.Root + "/" + m.Src); err != nil || !st.IsRegular {
			blocked[m.Src] = syncPathsNotAFile(m.Dest)
		}
	}
	return blocked
}

// syncPathsFolds: the volume takes two names that differ in letter case as one, asked of the first planned
// source that is there.
func syncPathsFolds(w base.World, moves []SyncPathsMove) bool {
	for _, m := range moves {
		if _, err := w.FS.Stat(w.Root + "/" + m.Src); err != nil {
			continue
		}
		same, err := w.FS.SameFile(w.Root+"/"+m.Src, w.Root+"/"+syncPathsFlip(m.Src))
		return err == nil && same
	}
	return false
}

// syncPathsListedAbove is the listed path that stands where a directory above dest has to be, "" when none does.
// Git drops the entry of such a path to make room for dest, and says nothing. Letter case is passed over,
// because a disk that folds it takes the two as one.
func syncPathsListedAbove(listed map[string]string, dest string) string {
	for up := syncPathsParent(dest); up != ""; up = syncPathsParent(up) {
		if f := listed[base.LowerASCII(up)]; f != "" {
			return f
		}
	}
	return ""
}

// syncPathsFree says whether a destination can be made: nothing is there, and what is above it is a real
// directory or nothing. caseOnly: what is there is the source itself, listed under the source's spelling.
func syncPathsFree(w base.World, m SyncPathsMove, tracked map[string]bool) (caseOnly bool, err error) {
	if tracked[m.Dest] {
		return false, fmt.Errorf("its destination %s is a tracked path already and is never overwritten", base.ShownName(m.Dest))
	}
	parts := strings.Split(m.Dest, "/")
	for i := 1; i < len(parts); i++ {
		up := strings.Join(parts[:i], "/")
		st, err := w.FS.Lstat(w.Root + "/" + up)
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("its destination %s cannot be made: %w", base.ShownName(m.Dest), err)
		}
		if st.IsLink || !st.IsDir {
			return false, fmt.Errorf("its destination %s cannot be made: %s is there and is no directory (a file or a link), and is never replaced", base.ShownName(m.Dest), base.ShownName(up))
		}
	}
	_, err = w.FS.Lstat(w.Root + "/" + m.Dest)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("its destination %s cannot be looked at: %w", base.ShownName(m.Dest), err)
	}
	if same, err := w.FS.SameFile(w.Root+"/"+m.Src, w.Root+"/"+m.Dest); err == nil && same && syncPathsOnDisk(w, m.Dest) == m.Src {
		return true, nil
	}
	return false, fmt.Errorf("its destination %s exists already and is never overwritten", base.ShownName(m.Dest))
}

// syncPathsOnDisk is a path as the directories list it, name by name; "" when a name is not listed, or two
// listed names differ from it in letter case alone.
func syncPathsOnDisk(w base.World, p string) string {
	at := ""
	for _, c := range strings.Split(p, "/") {
		names, err := w.FS.ReadDir(w.Root + at)
		if err != nil {
			return ""
		}
		n, ok := syncPathsSpelled(names, c)
		if !ok {
			return ""
		}
		at += "/" + n
	}
	return strings.TrimPrefix(at, "/")
}

func syncPathsPrintPlan(w base.World, r SyncPathsRules, grammar string, a syncPathsArgs, p syncPathsPlan) {
	say := func(format string, v ...any) { fmt.Fprintf(w.Stdout, format+"\n", v...) }
	say("%s: root %s", SyncArtifactPathsVerb, base.ShownName(w.Root))
	say("  grammar:               %s", base.ShownName(grammar))
	say("  scan roots:            %s", strings.Join(r.Roots, " "))
	say("  tracked files read:    %d", p.scanned)
	say("  moves planned:         %d", len(p.moves))
	say("  refused:               %d", len(p.refused))
	if p.stories > 0 {
		say("\n%d story file(s) sit under no sprint directory. The sprint is the one the file's own `**Sprint:**` line names, else the one its name gives.", p.stories)
	}
	if len(p.recovered) > 0 {
		say("\nSprint read from the file's header or from a bare number in its name; look these over:")
		sort.Strings(p.recovered)
		for _, l := range p.recovered {
			say("  %s", l)
		}
	}
	if len(p.inferred) > 0 {
		say("\nAreas nothing declares, taken from the scan root:")
		var areas []string
		for d := range p.inferred {
			areas = append(areas, d)
		}
		sort.Strings(areas)
		for _, d := range areas {
			say("  %5d %s", p.inferred[d], base.ShownName(d))
		}
		if file, err := base.ArtifactConsumerFile(w, w.Root); err == nil {
			say("  Declare them under `areas:` in the project's own file, %s.", base.ShownName(file))
		}
		if lines, err := base.ArtifactConsumerSyntax(w, w.Root, a.Grammar); err == nil {
			for _, l := range lines {
				say("  %s", l)
			}
		}
	}
	if !a.Apply && len(p.moves) > 0 {
		say("\nPlanned moves:")
		for _, m := range p.moves {
			say("    %s\n      -> %s", base.ShownName(m.Src), base.ShownName(m.Dest))
		}
	}
	say("")
}

// errSyncPathsStopped: the exit function has taken over and nothing more may be moved.
var errSyncPathsStopped = errors.New("stopped")

// syncPathsApply performs the moves. mu is held across each rename and its noting, so that the exit
// function, which runs beside the verb when a signal comes, sees every file that was moved; once it has set
// stop, the verb renames nothing.
type syncPathsApply struct {
	prefix string

	mu    sync.Mutex
	stop  bool
	moved []syncPathsMoved // renamed, and not yet read back from the index
	made  []string         // directories made for them, the upper one first
	owed  []syncPathsMoved // put back on disk, and the index no longer holds the source
}

// guarded runs f under mu; the verb's side does nothing once stop is set.
func (a *syncPathsApply) guarded(exiting bool, f func() error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.stop && !exiting {
		return errSyncPathsStopped
	}
	return f()
}

// syncPathsStays is the failure of one file's move before anything of it was changed: the others go on.
type syncPathsStays struct{ error }

// apply performs every move, a batch at a time, and returns how many are staged and which files stay. On an
// error the moves that are not staged were put back, or are named on Stderr.
func (a *syncPathsApply) apply(w base.World, moves []SyncPathsMove) (staged int, stay []base.Finding, err error) {
	if len(moves) >= syncPathsEvery {
		fmt.Fprintf(w.Stderr, "%s: %d move(s) to apply\n", SyncArtifactPathsVerb, len(moves))
	}
	for at := 0; at < len(moves); {
		batch := moves[at:]
		if len(batch) > syncPathsBatch {
			batch = batch[:syncPathsBatch]
		}
		left, err := a.batch(w, batch)
		stay = append(stay, left...)
		if err != nil {
			staged += a.undo(w, false)
			if a.guarded(false, func() error { return nil }) != nil {
				return staged, stay, errSyncPathsStopped
			}
			return staged, stay, err
		}
		staged += len(batch) - len(left)
		for range batch {
			if at++; at%syncPathsEvery == 0 {
				fmt.Fprintf(w.Stderr, "%s: %d of %d done\n", SyncArtifactPathsVerb, at, len(moves))
			}
		}
	}
	return staged, stay, nil
}

func (a *syncPathsApply) batch(w base.World, moves []SyncPathsMove) (stay []base.Finding, err error) {
	index, err := syncPathsIndex(w, moves)
	if err != nil {
		return nil, err
	}
	// Asked again for each batch: the batch before it wrote the index, and another process can have since the plan.
	tracked, listed, err := syncPathsListed(w, true)
	if err != nil {
		return nil, err
	}
	var done []syncPathsMoved
	for _, m := range moves {
		entry, ok := index[m.Src]
		if !ok {
			return stay, fmt.Errorf("%s has no single entry in the index, so it was not moved", base.ShownName(m.Src))
		}
		if tracked[m.Dest] || syncPathsListedAbove(listed, m.Dest) != "" {
			stay = append(stay, base.Finding{Rule: syncPathsNotMoved, Path: base.ShownName(m.Src),
				Text: "it was not moved: its destination " + base.ShownName(m.Dest) + ", or a file where a directory above it has to be, has come to be in the index, and is never overwritten; put that right and run again"})
			continue
		}
		one, err := a.move(w, syncPathsMoved{SyncPathsMove: m, Entry: entry})
		var stays syncPathsStays
		if errors.As(err, &stays) {
			stay = append(stay, base.Finding{Rule: syncPathsNotMoved, Path: base.ShownName(m.Src), Text: base.ShownName(err.Error()) + "; put that right and run again"})
			continue
		}
		if err != nil {
			return stay, err
		}
		done = append(done, one)
	}
	if len(done) == 0 {
		return stay, nil
	}
	up := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"git", "update-index", "-z", "--index-info"}, Stdin: syncPathsIndexInfo(a.prefix, done)})
	if up.Err != nil || up.Exit != 0 {
		return stay, fmt.Errorf("git update-index did not stage the renames from %s on: %s", moves[0].Src, strings.TrimSuffix(string(up.Stderr), "\n"))
	}
	if index, err = syncPathsIndex(w, moves); err != nil {
		return stay, err
	}
	for _, m := range done {
		if !syncPathsStaged(index, m) {
			return stay, fmt.Errorf("the index does not hold %s as the rename of %s", base.ShownName(m.Dest), base.ShownName(m.Src))
		}
	}
	return stay, a.guarded(false, func() error {
		a.moved, a.made = nil, nil
		return nil
	})
}

// move renames one file and verifies it: the source gone, the destination readable, its bytes the source's.
// An error of syncPathsStays left the file and the tree as they were.
func (a *syncPathsApply) move(w base.World, m syncPathsMoved) (syncPathsMoved, error) {
	src, dest := w.Root+"/"+m.Src, w.Root+"/"+m.Dest
	data, err := w.FS.ReadFile(src)
	if err != nil {
		return m, syncPathsStays{fmt.Errorf("it cannot be read, so it was not moved: %w", err)}
	}
	before := sha256.Sum256(data)
	err = a.guarded(false, func() error {
		had := len(a.made)
		stays := func(err error) error {
			for len(a.made) > had {
				a.unmake(w)
			}
			return syncPathsStays{fmt.Errorf("it was not moved: %w", err)}
		}
		// The batch has looked at the index; what is on disk is asked again.
		var err error
		if m.CaseOnly, err = syncPathsFree(w, m.SyncPathsMove, nil); err != nil {
			return stays(err)
		}
		if err := a.mkdir(w, syncPathsParent(m.Dest)); err != nil {
			return stays(err)
		}
		if err := w.FS.Rename(src, dest); err != nil {
			return stays(err)
		}
		a.moved = append(a.moved, m)
		return nil
	})
	if err != nil {
		return m, err
	}
	if !syncPathsGone(w, src, dest, m.CaseOnly) {
		return m, fmt.Errorf("verification failed for %s -> %s: the source is still there", base.ShownName(m.Src), base.ShownName(m.Dest))
	}
	if data, err = w.FS.ReadFile(dest); err != nil {
		return m, fmt.Errorf("verification failed for %s -> %s: the destination cannot be read: %w", base.ShownName(m.Src), base.ShownName(m.Dest), err)
	}
	if after := sha256.Sum256(data); after != before {
		return m, fmt.Errorf("verification failed for %s -> %s: sha256 %x before, %x after", base.ShownName(m.Src), base.ShownName(m.Dest), before, after)
	}
	return m, nil
}

// syncPathsGone: nothing is at from, or, for a move that changed letter case alone, only the moved file.
func syncPathsGone(w base.World, from, to string, caseOnly bool) bool {
	if _, err := w.FS.Lstat(from); err != nil {
		return errors.Is(err, fs.ErrNotExist)
	}
	if !caseOnly {
		return false
	}
	same, err := w.FS.SameFile(from, to)
	return err == nil && same
}

// mkdir makes a directory and what is missing above it, noting each. The caller holds mu.
func (a *syncPathsApply) mkdir(w base.World, dir string) error {
	parts := strings.Split(dir, "/")
	for i := 1; i <= len(parts); i++ {
		d := strings.Join(parts[:i], "/")
		if _, err := w.FS.Lstat(w.Root + "/" + d); err == nil {
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := w.FS.Mkdir(w.Root+"/"+d, 0o777); err != nil {
			return err
		}
		a.made = append(a.made, d)
	}
	return nil
}

// unmake removes the last directory made, where it is one still and is empty. The caller holds mu.
func (a *syncPathsApply) unmake(w base.World) {
	d := w.Root + "/" + a.made[len(a.made)-1]
	a.made = a.made[:len(a.made)-1]
	// Looked at first: a file that took the directory's place is not this run's to remove.
	if st, err := w.FS.Lstat(d); err != nil || !st.IsDir {
		return
	}
	if names, err := w.FS.ReadDir(d); err == nil && len(names) == 0 {
		w.FS.Remove(d)
	}
}

// undo puts back every file that was moved and that the index does not hold as moved, the last first, never
// onto a path that is there, then removes the directories made for them that are empty. What the index
// holds is read from the index. A file it cannot put back is named on Stderr. exiting: it is the exit
// function, and from here on the verb moves nothing; otherwise the verb calls it, and it leaves the rest to
// the exit function as soon as that has begun.
func (a *syncPathsApply) undo(w base.World, exiting bool) (kept int) {
	var moves []SyncPathsMove
	a.mu.Lock()
	if exiting {
		a.stop = true
	}
	for _, m := range a.moved {
		moves = append(moves, m.SyncPathsMove)
	}
	dirs := len(a.made)
	owed := len(a.owed)
	a.mu.Unlock()
	if len(moves) == 0 && dirs == 0 && owed == 0 {
		return
	}
	var index map[string]syncPathsEntry
	var unread error
	if len(moves) > 0 {
		index, unread = syncPathsIndex(w, moves)
	}
	back := 0
	// An index update can take a batch's sources out and stop before a destination goes in. Each file
	// put back gets its own entry back, so that the index names it where it is again.
	defer a.restore(w, exiting)
	for more := true; more; {
		err := a.guarded(exiting, func() error {
			if more = len(a.moved) > 0; !more {
				return nil
			}
			m := a.moved[len(a.moved)-1]
			a.moved = a.moved[:len(a.moved)-1]
			why := unread
			if why == nil {
				if syncPathsStaged(index, m) {
					kept++
					return nil
				}
				why = syncPathsPutBack(w, m)
			}
			if why != nil {
				fmt.Fprintf(w.Stderr, "%s: %s was not moved back to %s, and is not known to be staged: %v\n", SyncArtifactPathsVerb, base.ShownName(m.Dest), base.ShownName(m.Src), base.ShownName(why.Error()))
				return nil
			}
			back++
			if _, held := index[m.Src]; !held {
				a.owed = append(a.owed, m)
			}
			return nil
		})
		if err != nil {
			return
		}
	}
	for more := true; more; {
		err := a.guarded(exiting, func() error {
			if more = len(a.made) > 0; more {
				a.unmake(w)
			}
			return nil
		})
		if err != nil {
			return
		}
	}
	if len(moves) > 0 {
		fmt.Fprintf(w.Stderr, "%s: of the last %d file(s) moved, %d moved back, %d staged and left moved\n", SyncArtifactPathsVerb, len(moves), back, kept)
	}
	return kept
}

// restore gives every file of owed its index entry back and reads the index again. A file the index then
// holds as it was leaves owed; one it does not is named on Stderr and leaves owed too. The list stays on a
// until the reading, so that the exit function, when it begins while the verb is here, does it again
// through the World it is handed; the verb's side says nothing once the exit function has begun.
func (a *syncPathsApply) restore(w base.World, exiting bool) {
	var owed []syncPathsMoved
	if a.guarded(exiting, func() error { owed = append(owed, a.owed...); return nil }) != nil || len(owed) == 0 {
		return
	}
	var b strings.Builder
	var moves []SyncPathsMove
	for _, m := range owed {
		fmt.Fprintf(&b, "%s %s 0\t%s%s\x00", m.Entry.Mode, m.Entry.Blob, a.prefix, m.Src)
		moves = append(moves, m.SyncPathsMove)
	}
	// Asked again: git wrote and other processes ran since. The entries carry the root's place in its work tree, and in a
	// root whose repository is gone git would write the index of the one above it.
	in := base.Git(w, w.Root, "rev-parse", "--is-inside-work-tree", "--show-prefix")
	up := in
	if prefix, ok := syncPathsPrefix(in.Stdout); in.Err == nil && in.Exit == 0 && (!ok || prefix != a.prefix) {
		up.Exit = 1
	}
	if up.Err == nil && up.Exit == 0 {
		up = w.Run(base.Cmd{Dir: w.Root, Argv: []string{"git", "update-index", "-z", "--index-info"}, Stdin: []byte(b.String())})
	}
	after, err := syncPathsIndex(w, moves)
	a.guarded(exiting, func() error {
		done := map[string]bool{}
		for _, m := range owed {
			done[m.Src] = true
			if at, held := after[m.Src]; up.Err != nil || up.Exit != 0 || err != nil || !held || at != m.Entry {
				fmt.Fprintf(w.Stderr, "%s: %s was moved back, and the index does not hold it again; restore its entry with git reset, naming that path\n", SyncArtifactPathsVerb, base.ShownName(m.Src))
			}
		}
		var left []syncPathsMoved
		for _, m := range a.owed {
			if !done[m.Src] {
				left = append(left, m)
			}
		}
		a.owed = left
		return nil
	})
}

// syncPathsPutBack renames one file back to its source. The caller holds mu.
func syncPathsPutBack(w base.World, m syncPathsMoved) error {
	src, dest := w.Root+"/"+m.Src, w.Root+"/"+m.Dest
	if _, err := w.FS.Lstat(dest); err != nil {
		return err
	}
	if !syncPathsGone(w, src, dest, m.CaseOnly) {
		return errors.New("a file is at that path again, and is never overwritten")
	}
	return w.FS.Rename(dest, src)
}

// syncPathsIndex is what the index holds for the sources and destinations of some moves.
func syncPathsIndex(w base.World, moves []SyncPathsMove) (map[string]syncPathsEntry, error) {
	argv := []string{"--literal-pathspecs", "ls-files", "-s", "-z", "--"}
	for _, m := range moves {
		argv = append(argv, m.Src, m.Dest)
	}
	out := base.Git(w, w.Root, argv...)
	if out.Err != nil || out.Exit != 0 {
		return nil, errors.New("git ls-files did not run, so what the index holds is unknown")
	}
	return syncPathsEntries(out.Stdout)
}

func init() {
	base.Register(base.Verb{Name: SyncArtifactPathsVerb, Usage: "[--apply] [--grammar <file>]", Run: SyncArtifactPaths})
}
