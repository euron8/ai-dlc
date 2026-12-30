package shard

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"sync"
	"sync/atomic"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The verbs that map and split one document.
const (
	PartMapVerb   = "part map"
	PartSplitVerb = "part split"
)

func init() {
	base.Register(base.Verb{Name: PartMapVerb, Usage: "<doc> [--scope-ref <sha>]", Run: partDocMapRun})
	base.Register(base.Verb{Name: PartSplitVerb, Usage: "<doc> <dir> [--expect-sha <sha256>] [--scope-ref <sha>]", Run: partDocSplitRun})
}

// partDocEnd prints a refusal, each of its chain on one line, and gives the verb's exit.
func partDocEnd(w base.World, err error) base.Result {
	var r *PartDocRefusal
	if errors.As(err, &r) {
		for _, l := range r.lines() {
			fmt.Fprintln(w.Stderr, base.ShownName(l))
		}
		return base.Result{Exit: r.Exit}
	}
	fmt.Fprintln(w.Stderr, base.ShownName(err.Error()))
	return base.Result{Exit: 2}
}

// partDocSerial is the answer of a verb whose subject is one part: the line, and the reason for a caller.
func partDocSerial(w base.World, reason string) base.Result {
	fmt.Fprint(w.Stdout, partDocSerialLine(reason))
	return base.Result{Values: map[string]string{"serial": reason}}
}

func partDocMapRun(w base.World, args []string) base.Result {
	p := partDocParse(args, 1, map[string]string{"--scope-ref": "a value"})
	if p.bad == "" && (len(p.words) == 0 || p.words[0] == "") {
		p.bad = "usage: " + PartMapVerb + " <doc> [--scope-ref <sha>]"
	}
	if p.bad != "" {
		return partDocEnd(w, partDocCannot("%s", p.bad))
	}
	if err := partDocOwn(w, p.words[0], p.flags["--scope-ref"]); err != nil {
		return partDocEnd(w, err)
	}
	m, err := PartSections(w, p.words[0], p.flags["--scope-ref"])
	if err != nil {
		return partDocEnd(w, err)
	}
	if m.Serial != "" {
		return partDocSerial(w, m.Serial)
	}
	fmt.Fprint(w.Stdout, m.Text())
	return base.Result{}
}

func partDocSplitRun(w base.World, args []string) base.Result {
	p := partDocParse(args, 2, map[string]string{"--expect-sha": "a value?", "--scope-ref": "a value"})
	if p.bad == "" && (len(p.words) < 2 || p.words[0] == "" || p.words[1] == "") {
		p.bad = "usage: " + PartSplitVerb + " <doc> <dir> [--expect-sha <sha256>] [--scope-ref <sha>]"
	}
	if p.bad != "" {
		return partDocEnd(w, partDocCannot("%s", p.bad))
	}
	if err := partDocOwn(w, p.words[0], p.flags["--scope-ref"]); err != nil {
		return partDocEnd(w, err)
	}
	s, err := PartSplit(w, p.words[0], p.words[1], p.flags["--expect-sha"], p.flags["--scope-ref"])
	if err != nil {
		return partDocEnd(w, err)
	}
	if s.Serial != "" {
		return partDocSerial(w, s.Serial)
	}
	fmt.Fprintf(w.Stdout, "SPLIT: %d parts of %s into %s\n", len(s.Manifest.Parts()), base.ShownName(s.Manifest.Document), base.ShownName(s.Sections))
	return base.Result{}
}

// partDocGit runs git on the repository that holds dir, whatever repository a hook that started us names in
// its environment.
func partDocGit(w base.World, dir string, args ...string) base.Out {
	return w.Run(base.Cmd{Dir: dir, Argv: append([]string{"git"}, args...),
		Unset: base.GitVars()})
}

// partDocOwn refuses a scoped map or split of doc when the caller's GIT_DIR is not that of the repository doc lies in.
// A doc that cannot be found is left to the reader of it.
func partDocOwn(w base.World, doc, scopeRef string) error {
	at, file, err := partDocFileAt(w, doc)
	if scopeRef == "" || err != nil || !file {
		return nil
	}
	dir, _ := partDocDirBase(at)
	if _, err := base.OwnGitDir(w, dir); err != nil {
		return partDocCannot("--scope-ref has nothing to diff against: %v", err)
	}
	return nil
}

// partDocGitLine is git's one-line answer; ok is false when it failed.
func partDocGitLine(w base.World, dir string, args ...string) (string, bool) {
	out := partDocGit(w, dir, args...)
	return strings.TrimRight(string(out.Stdout), "\n"), out.Err == nil && out.Exit == 0
}

// partDocLook is what a path leads to, links followed; there is false when nothing is there. The error is a path
// that could not be looked at, which is not "nothing there".
func partDocLook(w base.World, p string) (st base.Info, there bool, err error) {
	st, err = w.FS.Stat(p)
	if err != nil && base.NothingThere(err) {
		return st, false, nil
	}
	return st, err == nil, err
}

func partDocIsFile(w base.World, p string) (bool, error) {
	st, there, err := partDocLook(w, p)
	return there && !st.IsDir, err
}

func partDocIsDir(w base.World, p string) (bool, error) {
	st, there, err := partDocLook(w, p)
	return there && st.IsDir, err
}

func partDocThere(w base.World, p string) (bool, error) {
	_, there, err := partDocLook(w, p)
	return there, err
}

// partDocFileAt is a file's path as partDocAbs gives it. ok is false when no file is there; the error is a path
// that could not be looked at.
func partDocFileAt(w base.World, p string) (at string, ok bool, err error) {
	if at, err = partDocAbs(w, p); err == nil {
		ok, err = partDocIsFile(w, at)
	}
	if err != nil && base.NothingThere(err) {
		err = nil
	}
	return at, ok, err
}

// partDocAgain reads a file a second time. moved says that it is gone or holds other bytes than before; the
// error is a read that failed, which says neither.
func partDocAgain(w base.World, p string, before []byte) (moved bool, err error) {
	now, err := w.FS.ReadFile(p)
	if err != nil {
		if base.NothingThere(err) {
			return true, nil
		}
		return false, err
	}
	return !bytes.Equal(now, before), nil
}

// partDocHeld says whether a commit holds a path, which is taken from dir. git answers a missing path and a
// failure alike when it is asked for the object, so the tree is asked: a listing that ran and is empty is "no",
// and an entry whose object cannot be had, or a listing that failed, is no answer (ok false).
func partDocHeld(w base.World, dir, commit, path string) (held, ok bool) {
	if _, there := partDocGitLine(w, dir, "cat-file", "-e", commit+":./"+path); there {
		return true, true
	}
	out := partDocGit(w, dir, "--literal-pathspecs", "ls-tree", "-z", commit, "--", "./"+path)
	return false, out.Err == nil && out.Exit == 0 && len(out.Stdout) == 0
}

// partDocLoad reads the document a verb is asked about. at is the path every later file call on it uses: the
// World's file calls take ".." out of a path as text, while the system takes it from where a link leads.
func partDocLoad(w base.World, doc string) (at string, data []byte, bad *PartDocRefusal) {
	at, file, err := partDocFileAt(w, doc)
	if err != nil {
		return "", nil, partDocCannot("no document at %s can be reached: %v", doc, err)
	}
	if !file {
		return "", nil, partDocCannot("no document at %s", doc)
	}
	if data, err = w.FS.ReadFile(at); err != nil {
		return "", nil, partDocCannot("cannot read %s", doc)
	}
	return at, data, nil
}

// partDocAbs is a file's absolute path with no link in its directory; the file keeps its own name even when
// it is a link itself.
func partDocAbs(w base.World, p string) (string, error) {
	dir, name := partDocDirBase(p)
	d, err := partDocPhysicalDir(w, dir)
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(d, "/") + "/" + name, nil
}

// partDocPhysicalDir is an existing directory's path with no link in it. The base resolver takes a "." or
// ".." only out of a directory that may be searched, as the system does.
func partDocPhysicalDir(w base.World, dir string) (string, error) {
	p, err := base.PhysicalPath(w.FS, w.Cwd, dir)
	if err != nil {
		return p, err
	}
	is, err := partDocIsDir(w, p)
	if err == nil && !is {
		err = fmt.Errorf("%s: %w", dir, fs.ErrNotExist)
	}
	return p, err
}

// partDocPlace is where a directory is, or would be made: the deepest directory above it that exists, with
// no link in its path, and the rest as given. A name in that rest may itself be a link (after a ".." that
// was taken as text): it leads where the system's own walk of the path given would lead.
func partDocPlace(w base.World, dir string) (string, error) {
	p, err := partDocPhysicalDir(w, dir)
	if err == nil || dir == "." || dir == "/" {
		return p, err
	}
	if !base.NothingThere(err) {
		return "", err // it may be there, and lead elsewhere
	}
	up, name := partDocDirBase(strings.TrimRight(dir, "/"))
	at, uperr := partDocPlace(w, up)
	if uperr != nil {
		return "", uperr
	}
	at = strings.TrimSuffix(at, "/")
	if name == "." || name == ".." {
		// The dots may have climbed back to a directory that exists: from there on links count again.
		p, perr := partDocPhysicalDir(w, at+"/"+name)
		if perr == nil || !base.NothingThere(perr) {
			return p, perr
		}
		if _, gone := w.FS.Lstat(at); !base.NothingThere(gone) {
			return "", fmt.Errorf("%s: %w", at, fs.ErrInvalid) // a file, a link that leads nowhere, or what cannot be looked at
		}
		// Nothing is there yet, so no link can be: the dots are taken as text, as making the path would.
		if name == ".." {
			if at, _ = partDocDirBase(at); at == "" {
				at = "/"
			}
		}
		return at, nil
	}
	return at + "/" + name, nil
}

// PartSections maps a document. With a scopeRef it maps the parts of it that differ from the file in that
// commit; a file the commit does not have is all in scope.
func PartSections(w base.World, doc, scopeRef string) (PartDocMap, error) {
	at, data, bad := partDocLoad(w, doc)
	if bad != nil {
		return PartDocMap{}, bad
	}
	m, _, bad := partDocMapBytes(w, doc, at, data, scopeRef, nil)
	if bad != nil {
		return PartDocMap{}, bad
	}
	return m, nil
}

// partDocMapBytes maps bytes read from doc, which lies at at. commit is the scope's, "" with none. read is what an
// earlier step of this command read of the base, nil with none.
func partDocMapBytes(w base.World, doc, at string, data []byte, scopeRef string, read *partDocBase) (m PartDocMap, commit string, bad *PartDocRefusal) {
	if scopeRef == "" {
		return partDocPartition(data, nil), "", nil
	}
	var old partDocBase
	if read != nil && read.of(at, scopeRef) {
		old = *read
	} else {
		old, bad = partDocBaseOf(w, doc, at, scopeRef, nil, nil)
	}
	if bad == nil {
		m, bad = partDocMapBase(w, doc, at, data, old)
	}
	if bad != nil {
		return PartDocMap{}, "", bad
	}
	return m, old.commit, nil
}

// of says whether this was read for the file at at in a commit. A base named by anything but its full id is asked again.
func (b partDocBase) of(at, commit string) bool { return b.at == at && b.commit == commit }

// partDocMapBase is partDocMapBytes against a file of a commit that was read before.
func partDocMapBase(w base.World, doc, at string, data []byte, old partDocBase) (PartDocMap, *PartDocRefusal) {
	scope, bad := partDocReadScope(w, doc, at, data, old)
	if bad != nil {
		return PartDocMap{}, bad
	}
	return partDocPartition(data, &scope), nil
}

// partDocBase is the file a commit holds in the place of a document: what git says of a commit named in full, which
// does not change while a command runs. Nothing of the document on disk is in it.
type partDocBase struct {
	at     string // the document's path the question was asked for
	commit string // in full
	name   string // the document from the top of its work tree
	held   bool   // the commit holds the file
	data   []byte // its bytes there
}

// partDocSpot is where a directory stands in its work tree. An empty prefix is an answer: the directory is the top.
type partDocSpot struct {
	top, prefix string
	git         string // its git directory; "" when git's answer cannot be told apart from the prefix
}

// partDocKnown is a file that a commit holds, as it was read from root: a directory with no link in its path, in a work tree.
type partDocKnown struct {
	root, path, commit string // the path from root; the commit in full
	git                string // the git directory of root's repository, "" when it is not known
	data               []byte
}

// is says whether that is the file at at, the name in a directory that stands at spot, in a commit. No link may lie between
// root and the file, and both must be of one repository: one nested in root's can name a work tree above itself, and then has
// other paths and other objects. Each name must be spelled as the disk has it: git was asked by those names, and another
// spelling can be another file of the commit.
func (k *partDocKnown) is(at, commit, name string, spot partDocSpot) bool {
	if k == nil || k.git == "" || k.git != spot.git || k.commit != commit || at != k.root+"/"+k.path {
		return false
	}
	top := strings.TrimSuffix(spot.top, "/") + "/"
	return strings.HasPrefix(k.root+"/", top) && top+spot.prefix+name == at
}

// partDocBaseOf asks git for the file in the ref's tree: not the index, not another commit. The ref is resolved first,
// so that one that names nothing is never read as "the file is not there". spots holds where the directories asked
// about before stand, by their path, while nothing is written there; with nil, git is asked. known is what the caller
// has read of a commit, or nil.
func partDocBaseOf(w base.World, doc, at, ref string, spots map[string]partDocSpot, known *partDocKnown) (old partDocBase, bad *PartDocRefusal) {
	dir, name := partDocDirBase(at)
	spot, asked := spots[dir]
	if !asked {
		out := partDocGit(w, dir, "rev-parse", "--show-toplevel")
		if out.Err != nil {
			return old, partDocCannot("--scope-ref needs git on PATH")
		}
		spot.top = strings.TrimRight(string(out.Stdout), "\n")
		if out.Exit != 0 || spot.top == "" {
			return old, partDocCannot("%s is not inside a git work tree; --scope-ref has nothing to diff against", doc)
		}
	}
	commit, ok := partDocGitLine(w, dir, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if !ok {
		return old, partDocCannot("--scope-ref %s does not name a commit in %s", ref, spot.top)
	}
	if !asked {
		both, ok := partDocGitLine(w, dir, "rev-parse", "--show-prefix", "--absolute-git-dir")
		if spot.prefix, spot.git, _ = strings.Cut(both, "\n"); ok && strings.Contains(spot.git, "\n") { // a name holds a line end
			spot.git = ""
			spot.prefix, ok = partDocGitLine(w, dir, "rev-parse", "--show-prefix")
		}
		if !ok {
			return old, partDocCannot("cannot locate %s inside %s", doc, spot.top)
		}
		if spots != nil {
			spots[dir] = spot
		}
	}
	if known.is(at, commit, name, spot) {
		return partDocBase{at: at, commit: commit, name: spot.prefix + name, held: true, data: known.data}, nil
	}
	blob := commit + ":./" + name
	held, ok := partDocHeld(w, dir, commit, name)
	if !ok {
		return old, partDocCannot("git cannot say whether %s holds %s", commit, spot.prefix+name)
	}
	old = partDocBase{at: at, commit: commit, name: spot.prefix + name, held: held}
	if !held {
		return old, nil
	}
	out := partDocGit(w, dir, "cat-file", "blob", blob)
	if out.Err != nil || out.Exit != 0 {
		return old, partDocCannot("cannot read %s at %s", old.name, commit)
	}
	old.data = out.Stdout
	return old, nil
}

// partDocReadScope asks git which lines of the file on disk differ from the file in a commit's tree.
func partDocReadScope(w base.World, doc, at string, data []byte, old partDocBase) (partDocScope, *PartDocRefusal) {
	if !old.held {
		return partDocEvery(partDocCount(data)), nil
	}
	diff, err := partDocDiff(w, doc, at, old.data)
	if err != nil {
		return nil, partDocCannot("cannot stage the scope list")
	}
	if diff.Err != nil || diff.Exit > 1 || diff.Exit < 0 {
		return nil, partDocCannot("git diff of %s against %s failed (rc=%d)", old.name, old.commit, diff.Exit)
	}
	return partDocHunks(diff.Stdout), nil
}

// partDocDiff is git's diff of some bytes against the document on disk. The bytes go through a file, in the
// directory for temporary files: git converts a file it reads (line endings, a clean filter) and does not
// convert standard input, so only two files are compared alike. Git gets the document's path as it was given,
// because the attributes that apply depend on how it is spelled. The algorithm is named so that a configured
// one cannot move a hunk.
func partDocDiff(w base.World, doc, at string, old []byte) (base.Out, error) {
	dir := w.Env("TMPDIR")
	if dir == "" {
		dir = "/tmp"
	}
	dir, err := partDocPhysicalDir(w, dir)
	if err != nil {
		return base.Out{}, err
	}
	name, err := partDocTempName(w, dir, at, old)
	if err != nil {
		return base.Out{}, err
	}
	tmp := &partDocTemp{path: name}
	if w.AtExit != nil {
		w.AtExit(func(x base.World) { tmp.end(x.FS) })
		w.Sleep(0) // does not return when a signal came before the function was added
	}
	defer tmp.end(w.FS)
	if err := tmp.write(w.FS, old); err != nil {
		return base.Out{}, err
	}
	return partDocGit(w, "", "--no-pager", "diff", "--no-index", "--no-color", "--no-ext-diff", "--no-renames",
		"--diff-algorithm=myers", "-U0", "--", tmp.path, doc), nil
}

// partDocTemps counts the temporary names this process made.
var partDocTemps atomic.Int64

// partDocTempName is a name nothing in dir has. This process's id and the count tell it from every other
// running call's, the hash from one with the same id on another system.
func partDocTempName(w base.World, dir, at string, old []byte) (string, error) {
	sum := partDocSHA(append([]byte(at+"\x00"), old...))[:16]
	for {
		p := fmt.Sprintf("%s/partition-document-scope.%s.%d.%d.base", dir, sum, w.Pid, partDocTemps.Add(1))
		if _, err := w.FS.Lstat(p); err != nil {
			if !base.NothingThere(err) {
				return "", err
			}
			return p, nil
		}
	}
}

// partDocTemp is one temporary file. Once ended it is not written any more, so a signal between the two
// leaves none.
type partDocTemp struct {
	path        string
	mu          sync.Mutex
	made, ended bool
}

func (t *partDocTemp) write(fsys base.FS, data []byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ended {
		return errors.New("the process is ending")
	}
	err := fsys.WriteFile(t.path, data, 0o600)
	t.made = err == nil
	return err
}

func (t *partDocTemp) end(fsys base.FS) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ended = true; t.made && fsys.Remove(t.path) == nil {
		t.made = false
	}
}

// PartDocSplit is what a split left: Serial, with nothing written, or the manifest and the physical path of
// the sections directory.
type PartDocSplit struct {
	Serial   string
	Manifest record.PartSectionManifest
	Sections string
}

// PartSplit writes a copy of each part of doc into dir/sections, the document as split beside them, and the
// manifest last. A refusal leaves none of them. A sections directory that exists is never touched.
func PartSplit(w base.World, doc, dir, expectSHA, scopeRef string) (PartDocSplit, error) {
	return partDocSplitFrom(w, doc, dir, expectSHA, scopeRef, nil)
}

// partDocSplitFrom is PartSplit for a caller that may have read the base already.
func partDocSplitFrom(w base.World, doc, dir, expectSHA, scopeRef string, read *partDocBase) (PartDocSplit, error) {
	abs, data, bad := partDocLoad(w, doc)
	if bad != nil {
		return PartDocSplit{}, bad
	}
	st, err := w.FS.Stat(abs)
	if err != nil {
		return PartDocSplit{}, partDocCannot("cannot read %s", doc)
	}
	sha := partDocSHA(data)
	if expectSHA != "" && expectSHA != sha {
		return PartDocSplit{}, partDocState("%s is not the reviewed bytes: sha256 %s, expected %s", abs, sha, expectSHA)
	}
	sections := dir + "/sections"
	place, noPlace := partDocPlace(w, dir)
	if noPlace == nil {
		taken, err := partDocThere(w, place+"/sections")
		if err != nil {
			return PartDocSplit{}, partDocCannot("cannot tell whether %s already exists", sections)
		}
		if taken {
			return PartDocSplit{}, partDocState("%s already exists; a split never overwrites", sections)
		}
	}
	m, commit, bad := partDocMapBytes(w, doc, abs, data, scopeRef, read)
	switch {
	case bad != nil:
		return PartDocSplit{}, bad
	case m.Serial != "":
		return PartDocSplit{Serial: m.Serial}, nil
	case len(m.Rows) == 0:
		return PartDocSplit{}, partDocState("nothing in %s differs from %s; there is no part to split", abs, commit)
	}
	man := record.PartSectionManifest{Document: abs, SHA256: sha, Tiles: partDocTiles(data, m.Rows)}
	if noPlace != nil || w.FS.Mkdir(place+"/sections", 0o755) != nil {
		return PartDocSplit{}, partDocCannot("cannot create %s", sections)
	}
	sec, err := partDocPhysicalDir(w, place+"/sections")
	if err != nil {
		w.FS.Remove(place + "/sections")
		return PartDocSplit{}, partDocCannot("cannot resolve %s", sections)
	}
	if bad := partDocWriteSplit(w, abs, sec, data, st.Mode, man); bad != nil {
		partDocUnsplit(w, sec, man)
		return PartDocSplit{}, bad
	}
	return PartDocSplit{Manifest: man, Sections: sec}, nil
}

// partDocWriteSplit writes a split's files, reads the sections back, and records the split only when they and
// the gaps make the document as it now is.
func partDocWriteSplit(w base.World, abs, sec string, data []byte, mode uint32, man record.PartSectionManifest) *PartDocRefusal {
	if err := w.FS.WriteFile(sec+"/.before", data, mode); err != nil {
		return partDocCannot("cannot keep the pre-repair copy %s/.before", sec)
	}
	var whole []byte
	for _, t := range man.Tiles {
		part := partDocSlice(data, t.First, t.Last)
		if !t.Gap {
			path := sec + "/" + t.Ordinal + ".md"
			if err := w.FS.WriteFile(path, part, 0o644); err != nil {
				return partDocCannot("cannot write section %s into %s", t.Ordinal, sec)
			}
			got, err := w.FS.ReadFile(path)
			if err != nil {
				return partDocCannot("cannot stage the split check")
			}
			part = got
		}
		whole = append(whole, part...)
	}
	moved, err := partDocAgain(w, abs, data)
	if err != nil {
		return partDocCannot("cannot read %s again to check the split; nothing kept", abs)
	}
	if moved || !bytes.Equal(whole, data) {
		return partDocState("the sections of %s do not concatenate to its bytes (sha256 %s); the document moved during the split or the slicer is wrong -- nothing kept", abs, man.SHA256)
	}
	if err := w.FS.WriteFile(sec+"/.manifest", record.PartSectionManifestEncode(man), 0o644); err != nil {
		return partDocCannot("cannot write %s/.manifest", sec)
	}
	return nil
}

// partDocUnsplit takes away what a split wrote. A directory that holds anything else stays.
func partDocUnsplit(w base.World, sec string, man record.PartSectionManifest) {
	w.FS.Remove(sec + "/.manifest")
	for _, p := range man.Parts() {
		w.FS.Remove(sec + "/" + p.Ordinal + ".md")
	}
	w.FS.Remove(sec + "/.before")
	w.FS.Remove(sec)
}

// PartDigests hashes each part of a document as a split would write it. It refuses a document that is not
// expectSHA ("" for any), or that moved while it was hashed.
func PartDigests(w base.World, doc, expectSHA string) (PartDocDigests, error) {
	at, data, bad := partDocLoad(w, doc)
	if bad != nil {
		return PartDocDigests{}, bad
	}
	sha := partDocSHA(data)
	if expectSHA != "" && expectSHA != sha {
		return PartDocDigests{}, partDocState("%s is not the expected bytes: sha256 %s, expected %s", doc, sha, expectSHA)
	}
	m := partDocPartition(data, nil)
	if m.Serial != "" {
		return PartDocDigests{Serial: m.Serial}, nil
	}
	var d PartDocDigests
	for _, r := range m.Rows {
		d.Parts = append(d.Parts, PartDocDigest{r.Ordinal, partDocSHA(partDocSlice(data, r.First, r.Last))})
	}
	for _, r := range m.Runs {
		d.Runs = append(d.Runs, partDocRunLine(r))
	}
	moved, err := partDocAgain(w, at, data)
	if err != nil {
		return PartDocDigests{}, partDocCannot("cannot read %s again after its parts were hashed", doc)
	}
	if moved {
		return PartDocDigests{}, partDocState("%s moved while its parts were hashed", doc)
	}
	return d, nil
}

// PartDigestRows hashes the line ranges a subject's map names, a relative file taken under its root. With a base it
// also gives the cut tables, asked of each file's own scoped map. The files are read again here; what git told the map
// of the base commit is not asked again.
func PartDigestRows(w base.World, m PartSubjectMapped) (PartDocDigests, error) {
	root, rows := m.Root, m.Rows
	var d PartDocDigests
	if _, err := partDocPhysicalDir(w, root); err != nil {
		return d, partDocCannot("no directory at %s to take the rows' files under", root)
	}
	if m.Base != "" {
		if _, err := base.OwnGitDir(w, root); err != nil {
			return d, partDocCannot("the rows' scoped maps have nothing to diff against: %v", err)
		}
	}
	under := func(f string) string {
		if strings.HasPrefix(f, "/") {
			return f
		}
		return root + "/" + f
	}
	read := map[string][]byte{}
	for _, r := range rows {
		if bad := partDocCheckRow(r); bad != "" {
			return d, partDocCannot("%s", bad)
		}
		p := under(r.File)
		data, done := read[r.File]
		if !done {
			at, file, err := partDocFileAt(w, p)
			if err != nil || !file {
				return d, partDocCannot("row %s: no file at %s", r.Ordinal, p)
			}
			got, err := w.FS.ReadFile(at)
			if err != nil {
				return d, partDocCannot("cannot slice lines %d-%d of %s", r.First, r.Last, p)
			}
			data, read[r.File] = got, got
			if m.Base != "" {
				old, asked := m.bases[r.File]
				var bad *PartDocRefusal
				if !asked || !old.of(at, m.Base) {
					if old, bad = partDocBaseOf(w, p, at, m.Base, m.spots, nil); bad != nil {
						return PartDocDigests{}, bad
					}
				}
				dm, bad := partDocMapBase(w, p, at, data, old)
				if bad != nil {
					return PartDocDigests{}, bad
				}
				d.Runs = append(d.Runs, partDocJoinRuns(dm, r.File, rows)...)
			}
		}
		d.Parts = append(d.Parts, PartDocDigest{r.Ordinal, partDocSHA(partDocSlice(data, r.First, r.Last))})
	}
	if len(d.Parts) == 0 {
		return d, partDocCannot("no part to hash")
	}
	return d, nil
}
