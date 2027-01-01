package shard

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// PartDirVerb opens or resumes the directory a review pass's shards are written in.
const PartDirVerb = "part dir"

func init() {
	base.Register(base.Verb{Name: PartDirVerb, Usage: "[--existing] <artifact> <M> [--sprint <N>]", Run: partDirRun})
}

func partDirRun(w base.World, args []string) base.Result {
	p := partDocParse(args, 2, map[string]string{"--existing": "", "--sprint": "a value?"})
	if p.bad == "" && (len(p.words) < 2 || p.words[0] == "" || p.words[1] == "") {
		p.bad = PartDirVerb + " [--existing] <artifact path> <pass> [--sprint <N>]"
	}
	if p.bad != "" {
		return partDocEnd(w, partDocUsage("%s", p.bad))
	}
	dir, err := PartDir(w, p.words[0], p.words[1], p.flags["--sprint"], p.has("--existing"))
	if err != nil {
		return partDocEnd(w, err)
	}
	fmt.Fprintln(w.Stdout, dir)
	return base.Result{}
}

// PartDir makes the directory of a pass over an artifact and returns its path with no link in it. The
// directory lies under the state directory the write ledger is in, whatever checkout the caller stands in. A
// pass that was used is refused, and so is one opened over a round not yet committed. The pass that opens a
// cycle gets the era token, and every pass the map record of the artifact as it is now. With existing the
// directory must be there, and nothing is written. sprint is "" when the path names it.
func PartDir(w base.World, artifact, pass, sprint string, existing bool) (string, error) {
	a, bad := partDirRead(artifact, pass, sprint, w.Cwd)
	if bad != nil {
		return "", bad
	}
	state, bad := partDirState(w, a)
	if bad != nil {
		return "", bad
	}
	s := partDirSeries{said: state, sprint: a.sprint, name: a.name}
	// From here on every file call takes the state directory's and the artifact's paths with no link above
	// their last name; what is not there yet is placed under what is.
	if s.state, bad = partDirPlace(w, state); bad != nil {
		return "", bad
	}
	if a.at, bad = partDirPlace(w, a.path); bad != nil {
		a.at = a.path // an artifact that cannot be reached is no refusal: its map record says so
	}
	dir := s.dir(a.pass)
	if existing {
		is, err := partDocIsDir(w, dir)
		if err != nil {
			return "", partDocCannot("cannot tell whether %s is there", s.as(dir))
		}
		if !is {
			return "", partDocState("pass %d has no shard dir at %s; --existing resumes a dispatched pass and creates nothing", a.pass, s.as(dir))
		}
	} else {
		// A pass that could not be resolved once made is refused before anything is made.
		if !partDirResolves(w, dir) {
			return "", partDocCannot("cannot resolve %s", s.as(dir))
		}
		if bad := partDirOpen(w, a, s); bad != nil {
			return "", bad
		}
	}
	got, err := partDocPhysicalDir(w, dir)
	if err != nil {
		return "", partDocCannot("cannot resolve %s", s.as(dir))
	}
	return got, nil
}

// partDirResolves says whether a directory made at dir could be resolved afterwards: the deepest directory
// above it that is there resolves, and can be listed. dir is absolute.
func partDirResolves(w base.World, dir string) bool {
	up := strings.TrimRight(dir, "/")
	for up != "" {
		is, err := partDocIsDir(w, up)
		if err != nil {
			return false
		}
		if is {
			break
		}
		up, _ = partDocDirBase(up)
		up = strings.TrimRight(up, "/")
	}
	if up == "" {
		return true
	}
	if _, err := base.PhysicalPath(w.FS, w.Cwd, up); err != nil {
		return false
	}
	_, err := w.FS.ReadDir(up)
	return err == nil
}

// partDirPlace is an absolute path with no link above its last name, which stays as it is spelled. A last
// name of dots is no name: the whole path is placed.
func partDirPlace(w base.World, p string) (string, *PartDocRefusal) {
	up, name := partDocDirBase(p)
	if name == "." || name == ".." {
		up, name = p, ""
	}
	at, err := partDocPlace(w, up)
	if err != nil {
		return "", partDocCannot("cannot resolve the directory of %s", p)
	}
	if name == "" {
		return at, nil
	}
	return strings.TrimSuffix(at, "/") + "/" + name, nil
}

// partDirState finds the state directory: the one the artifact's path names, which must be the repository's
// own, or the one beside the repository's common git directory, where the write ledger is kept.
func partDirState(w base.World, a partDirAsk) (string, *PartDocRefusal) {
	near, _ := partDocDirBase(a.path)
	held := "" // the deepest directory that cannot be resolved, for a reason other than not being there
	for {
		p, err := partDocPhysicalDir(w, near)
		if err == nil || near == "/" {
			near = p
			break
		}
		if base.NothingThere(err) {
			held = "" // nothing is there, or a file: no directory lies below it
		} else if held == "" {
			held = near
		}
		near, _ = partDocDirBase(near)
	}
	if held != "" {
		return "", partDocCannot("cannot resolve %s", held)
	}
	top, bad := partDirTop(w, near)
	if bad != nil {
		return "", bad
	}
	if top == "" && partDirUnderGit(w, near) {
		return "", partDocCannot("git cannot name the repository that holds %s", near)
	}
	if a.state != "" {
		if top == "" {
			return a.state, nil
		}
		parent, _ := partDocDirBase(a.state)
		// The parent is taken as the repository's only when it was asked for by its stored names: one
		// asked for by other names stays as given, and is no checkout's own.
		p, held, err := base.PhysicalPathHeld(w.FS, w.Cwd, parent)
		is := false
		if err == nil {
			is, err = partDocIsDir(w, p)
		}
		if err != nil && !base.NothingThere(err) {
			return "", partDocCannot("cannot resolve %s", parent)
		}
		if is && held {
			parent = p
		}
		return a.state, a.owned(parent, top)
	}
	if top == "" {
		return "", partDocCannot("cannot find a git repository above '%s'; give a path under planning-artifacts/s<N>/", a.artifact)
	}
	if bad := partDirTwin(w, a, near, top); bad != nil {
		return "", bad
	}
	return strings.TrimSuffix(top, "/") + "/" + record.OutputName, nil
}

// partDirTop is the directory that holds the repository's common git directory: the main checkout, also for a
// linked worktree. "" when there is no repository; one whose directory cannot be resolved is refused.
func partDirTop(w base.World, near string) (string, *PartDocRefusal) {
	common, _ := partDocGitLine(w, near, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if !strings.HasPrefix(common, "/") { // a git too old for the option answers from near
		got, ok := partDocGitLine(w, near, "rev-parse", "--git-common-dir")
		if !ok || got == "" {
			return "", nil
		}
		if common = got; !strings.HasPrefix(got, "/") {
			common = near + "/" + got
		}
	}
	_, err := partDocPhysicalDir(w, common)
	if base.NothingThere(err) {
		return "", nil
	}
	if err != nil {
		return "", partDocCannot("cannot resolve %s", common)
	}
	// git may answer by another name than the stored one (the text of a .git file): the directory is then
	// known by the names it was asked for, so that it is no state directory's parent by its stored name.
	_, asked, err := base.PhysicalPathAsked(w.FS, w.Cwd, common)
	if err != nil {
		return "", partDocCannot("cannot resolve %s", common)
	}
	top, _ := partDocDirBase(asked)
	return top, nil
}

// partDirTwin refuses an artifact in a linked worktree that is not the main checkout's copy byte for byte:
// the merge reads that one.
func partDirTwin(w base.World, a partDirAsk, near, top string) *PartDocRefusal {
	path, is, err := partDocFileAt(w, a.path)
	if err != nil {
		return partDocCannot("cannot look at %s", a.path)
	}
	if !is {
		return nil
	}
	tree, ok := partDocGitLine(w, near, "rev-parse", "--show-toplevel")
	if !ok || tree == "" { // git has named the repository, so this is a failure and not "no work tree"
		return partDocCannot("git cannot name the work tree that holds %s", a.path)
	}
	if tree == top {
		return nil
	}
	// path holds the stored names, and git may name the tree by others.
	at, err := partDocPhysicalDir(w, tree)
	if err != nil {
		return partDocCannot("cannot resolve %s", tree)
	}
	rel, in := strings.CutPrefix(path, strings.TrimSuffix(at, "/")+"/")
	if !in {
		return nil
	}
	twin := top + "/" + rel
	mine, e1 := w.FS.ReadFile(path)
	theirs, e2 := w.FS.ReadFile(twin)
	for _, e := range []error{e1, e2} {
		if e != nil && !base.NothingThere(e) {
			return partDocCannot("cannot compare %s with the lead checkout's copy %s: %v", path, twin, e)
		}
	}
	if e1 != nil || e2 != nil || !bytes.Equal(mine, theirs) {
		return partDocState("'%s' is in the linked worktree %s and differs from, or has no counterpart at, the lead checkout's copy %s; pass the lead checkout's copy so the document partitioned and the document merged are one file", path, tree, twin)
	}
	return nil
}

// partDirOpen makes a pass's directory, if the pass is free and the round before it is committed.
func partDirOpen(w base.World, a partDirAsk, s partDirSeries) *PartDocRefusal {
	paths, bad := partDirLedger(w, s)
	if bad != nil {
		return bad
	}
	facts, bad := partDirLook(w, s, paths, a.pass)
	if bad != nil {
		return bad
	}
	if s.spent(a.pass, facts) != "" {
		next, bad := partDirFree(w, s, paths, a.pass+1)
		if bad != nil {
			return bad
		}
		return s.refuse(a.pass, facts, next)
	}
	if a.pass > 1 {
		if bad := partDirRound(w, a, s); bad != nil {
			return bad
		}
	}
	opens, bad := partDirOpensCycle(w, s, a.pass)
	if bad != nil {
		return bad
	}
	dir := s.dir(a.pass)
	if err := w.FS.Mkdir(dir, 0o755); err != nil {
		return partDocCannot("cannot create %s", s.as(dir))
	}
	if opens {
		if err := w.FS.WriteFile(dir+"/.era", partDirEra(base.EraToken, base.EraRestart, a.pass), 0o644); err != nil {
			return partDocCannot("cannot write the era token into %s", s.as(dir))
		}
	}
	// Several files have no one map. Only the disk says that the path is a directory: a slash at the end of a
	// file's path, or of one that is not there, does not.
	if _, err := partDocPhysicalDir(w, a.path); err == nil {
		w.FS.Remove(dir + "/" + record.PartMapName)
		return nil
	}
	if err := record.PartMapWrite(w, dir, partDirMap(w, a, s)); err != nil {
		return partDocCannot("cannot write the map record into %s", s.as(dir))
	}
	return nil
}

// partDirFree is the first pass from a number on that is not spent, partDirLast+1 when none is.
func partDirFree(w base.World, s partDirSeries, paths []string, from int) (int, *PartDocRefusal) {
	for ; from <= partDirLast; from++ {
		facts, bad := partDirLook(w, s, paths, from)
		if bad != nil {
			return 0, bad
		}
		if s.spent(from, facts) == "" {
			break
		}
	}
	return from, nil
}

// PartDirNext is the first pass above a given one that PartDirVerb opens over an artifact. The verb refuses a spent
// pass, so one with a merged record, a ledger row or content in its directory (partDirHolds) is passed over. A
// directory that holds no more than an opening writes is free: Mkdir of osFS is os.MkdirAll and takes one that is
// there.
// artifact is absolute, and dir, with no link in it, the directory of the series' pass files and the one of the sprint
// that PartDirAt answers for. An error is a record that could not be read.
func PartDirNext(w base.World, artifact, dir string, after int) (int, error) {
	name, _, bad := PartDirName(artifact)
	if bad != nil {
		return 0, bad
	}
	state, sprint := partDirOwnSprint(dir + "/.")
	s := partDirSeries{state: state, sprint: sprint, name: name}
	paths, bad := partDirLedger(w, s)
	if bad != nil {
		return 0, bad
	}
	next, bad := partDirFree(w, s, paths, after+1)
	if bad != nil {
		return 0, bad
	}
	return next, nil
}

// partDirLedger is the path of every row of the write ledger beside the state directory. A ledger that cannot
// be read whole refuses: the row that is missing may be the pass's.
func partDirLedger(w base.World, s partDirSeries) (paths []string, bad *PartDocRefusal) {
	file := s.plan() + "/.artifact-writes.jsonl"
	data, err := w.FS.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, partDocCannot("cannot read the write ledger %s (%v)", s.as(file), err)
	}
	rows, skipped, answer := record.ArtifactParse(data)
	if answer != record.ArtifactOK {
		return nil, partDocState("cannot read the write ledger %s (lines that are not a JSON object: %d)", s.as(file), skipped)
	}
	for _, r := range rows {
		paths = append(paths, r.Path())
	}
	return paths, nil
}

// partDirLook gathers what is on record of a pass. A record that cannot be looked at, or a directory that cannot
// be listed, is refused: the pass may have been used.
func partDirLook(w base.World, s partDirSeries, paths []string, pass int) (f partDirFacts, bad *PartDocRefusal) {
	f.written = s.written(paths, pass)
	file, dir := s.file("adversarial", pass), s.dir(pass)
	var err error
	if f.merged, err = partDocThere(w, file); err != nil {
		return f, partDocCannot("cannot tell whether pass %d of %s was used: %s cannot be looked at", pass, s.name, s.as(file))
	}
	is, err := partDocIsDir(w, dir)
	if err != nil {
		return f, partDocCannot("cannot tell whether pass %d of %s was used: %s cannot be looked at", pass, s.name, s.as(dir))
	}
	if is {
		names, err := w.FS.ReadDir(dir)
		if err != nil {
			return f, partDocCannot("cannot tell whether pass %d of %s was used: %s cannot be listed", pass, s.name, s.as(dir))
		}
		f.holds = partDirHolds(names)
	}
	return f, nil
}

// partDirRound refuses a pass while the repair the pass before it accepted is not committed. Only a series
// opened under the present rules owes the commit.
func partDirRound(w base.World, a partDirAsk, s partDirSeries) *PartDocRefusal {
	prev := s.file("repair", a.pass-1)
	is, err := partDocIsFile(w, prev)
	if err != nil {
		return partDocCannot("cannot tell whether pass %d of %s left a repair: %s cannot be looked at", a.pass-1, s.name, s.as(prev))
	}
	if !is {
		return nil
	}
	_, owed, err := base.EraOpenRead(w, s.sprintDir(), s.name, strconv.Itoa(a.pass-1))
	if err != nil {
		return partDocCannot("cannot tell whether pass %d of %s owes its commit: %v", a.pass-1, s.name, err)
	}
	if !owed {
		fmt.Fprintf(w.Stderr, "%s: ROUND-COMMIT: SKIP pre-era %s\n", partDocProgram, base.ShownName(s.name))
		return nil
	}
	dirty, bad := partDirDirty(w, s, prev, a.at)
	if bad != nil {
		return bad
	}
	if dirty == "" {
		return nil
	}
	return partDocState("pass %d of %s in s%s cannot open: pass %d's accepted repair is uncommitted (%s); commit the round (one commit per round) first",
		a.pass, s.name, s.sprint, a.pass-1, strings.ReplaceAll(dirty, "\n", "; "))
}

// partDirDirty is what git says of the two paths, "" when both are committed. When git cannot answer for them
// together (one lies outside the other's checkout) each is asked for from its own directory. A tree with no
// repository is not judged; a repository that cannot answer is refused, as that is not "committed".
func partDirDirty(w base.World, s partDirSeries, paths ...string) (string, *PartDocRefusal) {
	ask := []string{"status", "--porcelain", "--untracked-files=all", "--"}
	if got, ok := partDocGitLine(w, s.sprintDir(), append(ask, paths...)...); ok {
		return got, nil
	}
	var dirty []string
	for _, p := range paths {
		dir, _ := partDocDirBase(p)
		got, ok := partDocGitLine(w, dir, append(ask, p)...)
		if ok {
			if got != "" {
				dirty = append(dirty, got)
			}
			continue
		}
		top, bad := partDirTop(w, dir)
		if bad != nil {
			return "", bad
		}
		if top != "" || partDirUnderGit(w, dir) {
			return "", partDocCannot("git cannot say whether %s is committed", s.as(p))
		}
	}
	return strings.Join(dirty, "\n"), nil
}

// partDirUnderGit says whether a .git stands in a directory or above it, or cannot be looked for: git that
// answers nothing there has not said that there is no repository.
func partDirUnderGit(w base.World, dir string) bool {
	at, err := partDocPhysicalDir(w, dir)
	for err == nil {
		if _, err := w.FS.Lstat(strings.TrimSuffix(at, "/") + "/.git"); !base.NothingThere(err) {
			return true
		}
		if at == "/" {
			return false
		}
		at, _ = partDocDirBase(at)
	}
	return !base.NothingThere(err)
}

// partDirOpensCycle: pass 1, or a pass below which no record of an earlier one stands in the sprint
// directory, as a restarted cycle leaves it.
func partDirOpensCycle(w base.World, s partDirSeries, pass int) (bool, *PartDocRefusal) {
	for k := 1; k < pass; k++ {
		for _, kind := range []string{"adversarial", "repair", "serial-repair"} {
			there, err := partDocThere(w, s.file(kind, k))
			if err != nil {
				return false, partDocCannot("cannot tell whether pass %d of %s opens a cycle: %s cannot be looked at", pass, s.name, s.as(s.file(kind, k)))
			}
			if there {
				return false, nil
			}
		}
	}
	return true, nil
}

// partDirMap makes the map record of the artifact as it is now. What cannot be read or mapped is recorded as
// that; it never refuses the pass.
func partDirMap(w base.World, a partDirAsk, s partDirSeries) record.PartMapRecord {
	r := record.PartMapRecord{Kind: record.PartMapDocument, Sprint: s.sprint, Pass: a.pass}
	if a.subject {
		return partDirSubjectMap(w, s, r)
	}
	_, data, bad := partDocLoad(w, a.path)
	if bad != nil {
		r.Files = []record.PartMapFile{{Path: a.at}}
		r.Answer, r.Reason = record.PartMapUnread, bad.Reason
		return r
	}
	r.Files = []record.PartMapFile{{Path: a.at, SHA256: partDocSHA(data)}}
	m := partDocPartition(data, nil)
	var rows []string
	for _, row := range m.Rows {
		rows = append(rows, row.Line())
	}
	return partDirAnswer(r, m.Serial, rows)
}

// partDirSubjectMap is the subject's map with the base its manifest holds. With no manifest there is none
// yet, and none is made: the subject's first map chooses the base.
func partDirSubjectMap(w base.World, s partDirSeries, r record.PartMapRecord) record.PartMapRecord {
	r.Kind = record.PartMapSubject
	if _, err := w.FS.Lstat(s.sprintDir() + "/" + partSubjManifestName); errors.Is(err, fs.ErrNotExist) {
		r.Answer = record.PartMapUnmapped
		return r
	}
	at := w
	at.Root, _ = partDocDirBase(s.state)
	at.Stderr = io.Discard
	m, bad := partSubjMap(at, PartSubjectAsk{Sprint: s.sprint, ReadOnly: true})
	r.Base = m.Base
	for _, f := range m.Files {
		file := record.PartMapFile{Stem: f.Stem, Path: f.Path}
		if data, ok := m.bytes[f.Stem]; ok {
			file.SHA256 = partDocSHA(data)
		}
		r.Files = append(r.Files, file)
	}
	if bad != nil {
		r.Answer, r.Reason = record.PartMapUnread, bad.Reason
		return r
	}
	var rows []string
	for _, row := range m.Rows {
		rows = append(rows, row.Line())
	}
	return partDirAnswer(r, m.Serial, rows)
}

// partDirAnswer fills in a map that was made.
func partDirAnswer(r record.PartMapRecord, serial string, rows []string) record.PartMapRecord {
	if serial != "" {
		r.Answer, r.Reason = record.PartMapSerial, serial
		return r
	}
	r.Answer, r.Rows = record.PartMapMapped, rows
	for _, g := range partCrossGroups(len(rows)) {
		r.Cross = append(r.Cross, g.Line())
	}
	return r
}
