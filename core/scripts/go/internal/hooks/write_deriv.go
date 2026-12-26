package hooks

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/derive"
	"ai-dlc/internal/record"
)

// writeDerivSpare is what is left of the row's time when the check stops: an overrun is then said by this
// row, with what it reached, and not by the frame as a row that could not run.
const writeDerivSpare = 10 * time.Second

// writeDerivLane is round's lane test (unit D3), which is not wired here yet: whether a part directory belongs to a
// lane whose first round's section copies are kept, and where those copies are ("" for no). Until landed is
// true no pair of such a part is judged, and the row says so.
var writeDerivLane = func(w base.World, dir string) (sections string, landed bool) { return "", false }

// writeDeriv re-runs the derivations a file tool has just written: the commands of the pairs whose command
// line or output the call's own text holds, and no other. It never refuses a call. When it could not check a
// pair it says so, with why, each time.
func writeDeriv(w base.World, p Payload) Answer {
	file := writeDerivClean(writeString(p, "file_path"))
	if !writeInstalled(w) || !strings.HasSuffix(file, ".md") {
		return Answer{}
	}
	rel, ok := writeDerivRel(w.Root, file)
	if !ok {
		rel = file
	}
	unchecked := func(why string) Answer { return Answer{Feedback: writeDerivUnchecked(rel, why)} }
	st, err := w.FS.Stat(file)
	if err == nil && !st.IsRegular {
		return Answer{}
	}
	var raw []byte
	if err == nil {
		raw, err = w.FS.ReadFile(file)
	}
	if err != nil {
		if err = writeUnless(err); err != nil {
			return unchecked(err.Error())
		}
		return Answer{} // it is gone: there is no pair to check
	}
	text := string(raw)
	if strings.IndexByte(text, 0) >= 0 && strings.Contains(strings.ReplaceAll(text, "\x00", ""), writeDerivFence+"derived") {
		return unchecked("the file holds a NUL byte, so it cannot be told where its derived blocks begin and end, or which of them this edit wrote")
	}
	edits, _ := writeField(p, "edits")
	set := writeDerivSetOf(writeDerivWritten(writeString(p, "content"), writeString(p, "new_string"), edits))
	blocks := writeDerivTouched(text, set)
	if len(blocks) == 0 {
		return Answer{}
	}
	split, landed, err := writeDerivSplitOf(w, file)
	if err != nil {
		return unchecked(err.Error())
	}
	if !landed {
		return Answer{Feedback: writeDerivUnlanded(rel)}
	}
	var limit time.Time
	if !p.Deadline.IsZero() {
		limit = p.Deadline.Add(-writeDerivSpare)
	}
	root, why := writeDerivRoot(w, file, limit)
	if why != "" {
		return unchecked(why)
	}
	if len(split.Sections) > 0 {
		if hits := split.doomed(w, root, blocks); len(hits) > 0 {
			sections, doc := split.Sections[0], split.Doc
			if r, ok := writeDerivBelowRoot(w, sections, false); ok {
				sections = r
			}
			if r, ok := writeDerivBelowRoot(w, doc, false); ok {
				doc = r
			}
			return Answer{Feedback: writeDerivDoomed(rel, sections, doc, split.Lane, hits)}
		}
	}
	if split.Exempts {
		split.exempt(w, root, blocks)
	}
	masked := writeDerivMaskOf(text, blocks)
	if masked == "" {
		return Answer{}
	}
	mask, done, why := writeDerivMask(w, root, masked)
	defer done()
	if why != "" {
		return unchecked(why)
	}
	rep := derive.Run(w, derive.Options{Targets: []string{mask}, Root: root, SupersedeFrom: file, Deadline: limit})
	return Answer{Feedback: writeDerivAnswer(rep, mask, rel)}
}

// A writeDerivRepair is what the split round a file means for the pairs written in it.
type writeDerivRepair struct {
	Doc      string   // the document that was cut; "" when the split does not say
	Exempts  bool     // a pair over Doc cannot reproduce here yet
	Lane     bool     // the part is a section lane's: a pair must read Doc, not only name it
	Sections []string // the directories of section copies a part's pair may not read
}

// writeDerivSplitOf reads the split a file belongs to, by its path as given and as the system resolves it, to the
// names the disk holds and to those asked for.
// Only the path as given can exempt a pair; each can refuse one. landed is false when only the lane test
// could answer and it is not there. err is what could not be read: the split is then not known.
func writeDerivSplitOf(w base.World, file string) (s writeDerivRepair, landed bool, err error) {
	paths := []string{file}
	stored, asked, err := base.PhysicalPathAsked(w.FS, w.Cwd, file)
	if err != nil {
		return s, true, err
	}
	for _, p := range []string{stored, asked} {
		if !slices.Contains(paths, p) {
			paths = append(paths, p)
		}
	}
	for i, path := range paths {
		pl, ok := writeDerivPlaceOf(path)
		if !ok {
			continue
		}
		given, sections := i == 0, pl.Dir+"/sections"
		doc, listed, there, assembled, err := writeDerivManifest(w, sections, pl.Ordinal)
		if err != nil {
			return s, true, err
		}
		switch {
		case pl.Copy:
			if given && listed && doc != "" {
				s.Doc, s.Exempts = doc, true
			}
			continue
		case there && assembled:
			continue
		case !there:
			lane, known := writeDerivLane(w, pl.Dir)
			if !known {
				return s, false, nil
			}
			if lane == "" {
				continue
			}
			sections, s.Lane, listed = lane, true, true
			if doc, _, _, _, err = writeDerivManifest(w, lane, ""); err != nil {
				return s, true, err
			}
		}
		s.Sections = append(s.Sections, sections)
		if s.Doc == "" {
			s.Doc = doc
		}
		if given && listed && doc != "" {
			s.Exempts = true
		}
	}
	return s, true, nil
}

// writeDerivManifest reads the manifest beside a split's section copies: the document, when the file is
// whole and names exactly one by its full path; whether it lists the ordinal, spelled as it is; whether the
// file is there; and whether the document was put together again. unread is set when it could not be read.
func writeDerivManifest(w base.World, sections, ordinal string) (doc string, listed, there, assembled bool, unread error) {
	path := sections + "/.manifest"
	if st, err := w.FS.Stat(path); err != nil || !st.IsRegular {
		return "", false, false, false, writeUnless(err)
	}
	data, err := w.FS.ReadFile(path)
	if err != nil {
		return "", false, true, false, err
	}
	assembled = writeDerivRows(data, "assembled") > 0
	m, err := record.PartSectionManifestParse(data)
	if _, name := writeDerivName(m.Document); err != nil || name == "" ||
		!strings.HasPrefix(m.Document, "/") || writeDerivRows(data, "document") != 1 {
		return "", false, true, assembled, nil
	}
	for _, r := range m.Parts() {
		listed = listed || r.Ordinal == ordinal
	}
	return m.Document, listed, true, assembled, nil
}

// writeDerivBelowRoot is a path as named from the project directory, that directory resolved or as given. It is
// resolved to its names as they are stored or, with asked, for a name that is to exempt a pair, as asked for.
func writeDerivBelowRoot(w base.World, path string, asked bool) (string, bool) {
	if real, as, err := base.PhysicalPathAsked(w.FS, w.Cwd, w.Root); err == nil {
		if asked {
			real = as
		}
		if rel, ok := writeDerivRel(real, path); ok {
			return rel, true
		}
	}
	return writeDerivRel(w.Root, path)
}

// doomed is every touched pair that reads a section copy, by any spelling of its directory or through a
// link: assembly removes the copies.
func (s writeDerivRepair) doomed(w base.World, root string, blocks []writeDerivBlock) []writeDerivHit {
	bases := []string{w.Root}
	if root != w.Root {
		bases = append(bases, root)
	}
	var names []string
	for _, d := range s.Sections {
		spellings := []string{d}
		if stored, asked, err := base.PhysicalPathAsked(w.FS, w.Cwd, d); err == nil {
			spellings = append(spellings, stored, asked)
		}
		for _, sp := range spellings {
			names = append(names, sp)
			for _, asked := range []bool{false, true} {
				if rel, ok := writeDerivBelowRoot(w, sp, asked); ok {
					names = append(names, rel, strings.TrimRight(w.Root, "/")+"/"+rel)
				}
			}
			if rel, ok := writeDerivRel(root, sp); ok {
				names = append(names, rel)
			}
		}
	}
	reads := func(command string) bool {
		for _, n := range names {
			if writeDerivUnder(command, n) {
				return true
			}
		}
		for _, t := range writeDerivTokens(command) {
			for _, b := range bases {
				path := writeDerivFrom(b, t)
				dir, _ := writeDerivName(path)
				for _, d := range s.Sections {
					if writeDerivBelow(w, path, d) || writeDerivBelow(w, dir, d) {
						return true
					}
				}
			}
		}
		return false
	}
	var hits []writeDerivHit
	for _, b := range blocks {
		for _, p := range b.All {
			if p.Touched && reads(p.Command) {
				hits = append(hits, writeDerivHit{p.Line, p.Command})
			}
		}
	}
	return hits
}

// exempt marks the touched pairs over the document that was cut. A name relative to the project is the
// document only where the commands run in the project directory itself.
func (s writeDerivRepair) exempt(w base.World, root string, blocks []writeDerivBlock) {
	names := []string{s.Doc}
	if rel, ok := writeDerivBelowRoot(w, s.Doc, true); ok {
		names = append(names, strings.TrimRight(w.Root, "/")+"/"+rel)
		if root == w.Root {
			names = append(names, rel)
		}
	}
	docDir, docName := writeDerivName(s.Doc)
	// One directory under two spellings that no link accounts for (other letters, on a disk that takes them for
	// the same) exempts nothing: the names are compared as they were asked for.
	sameName := func(dir string) bool {
		_, a, errA := base.PhysicalPathAsked(w.FS, w.Cwd, dir)
		_, b, errB := base.PhysicalPathAsked(w.FS, w.Cwd, docDir)
		return errA == nil && errB == nil && a == b
	}
	for _, b := range blocks {
		for i := range b.All {
			p := &b.All[i]
			if !p.Touched {
				continue
			}
			all := append([]string(nil), names...)
			for _, t := range writeDerivWords(p.Command) {
				if _, name := writeDerivName(t); name != docName || (root != w.Root && !strings.HasPrefix(t, "/")) {
					continue
				}
				dir, _ := writeDerivName(writeDerivFrom(w.Root, t))
				if same, err := w.FS.SameFile(dir, docDir); err == nil && same && sameName(dir) && !writeDerivClimbs(w, dir) {
					all = append(all, t)
				}
			}
			if s.Lane {
				p.Exempt = writeDerivReads(p.Command, all)
				continue
			}
			for _, n := range all {
				p.Exempt = p.Exempt || writeDerivNames(p.Command, n)
			}
		}
	}
}

// writeDerivFrom is a path taken from a directory, unless it is a full one.
func writeDerivFrom(dir, path string) string {
	if strings.HasPrefix(path, "/") {
		return path
	}
	return strings.TrimRight(dir, "/") + "/" + path
}

// writeDerivClimbs says whether a path takes a ".." from a link: what it names is then not what it reads
// like, and it exempts nothing.
func writeDerivClimbs(w base.World, path string) bool {
	at := ""
	for _, n := range strings.Split(path, "/") {
		switch n {
		case "", ".":
			continue
		case "..":
			if st, err := w.FS.Lstat(at + "/."); err != nil || !st.IsDir {
				return true
			}
			if st, err := w.FS.Lstat(at); at != "" && (err != nil || st.IsLink) {
				return true
			}
		}
		at += "/" + n
	}
	return false
}

// writeDerivBelow says whether a path is a directory or something below it, links followed. A word the system
// does not resolve is not below it: a command that names it opens nothing by it.
func writeDerivBelow(w base.World, path, dir string) bool {
	at, err := base.PhysicalPath(w.FS, w.Cwd, path)
	if err != nil {
		return false
	}
	for {
		if same, err := w.FS.SameFile(at, dir); err == nil && same {
			return true
		}
		if at == "/" || at == "." {
			return false
		}
		at, _ = writeDerivName(at)
	}
}

// writeDerivRoot is where the commands of a file run: the project directory, or, for a file in another
// checkout of the same repository, that checkout's copy of the project directory. git answers from the
// directories alone: the variables that would name it a repository are taken out. why is set when
// it cannot be told which checkout a file is in: a git did not finish, one failed where a .git stands, or a
// directory could not be read. A git that fails where no .git stands says that there is no checkout.
func writeDerivRoot(w base.World, file string, limit time.Time) (root, why string) {
	failed := ""
	git := func(dir string, args ...string) string {
		c := base.Cmd{
			Argv:  append([]string{"git", "-C", dir, "rev-parse"}, args...),
			Unset: []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR"},
		}
		if !limit.IsZero() {
			if c.Timeout = limit.Sub(w.Now()); c.Timeout <= 0 {
				return ""
			}
		}
		out := w.Run(c)
		if out.Err != nil {
			why = writeGitWhy("rev-parse", out)
		}
		if out.Err != nil || out.Exit != 0 {
			failed = writeGitWhy("rev-parse", out)
			return ""
		}
		return writeDerivClean(string(out.Stdout))
	}
	dir, _ := writeDerivName(file)
	fileTop, top := git(dir, "--show-toplevel"), git(w.Root, "--show-toplevel")
	if why == "" && failed != "" {
		// A failure means "no checkout" only where no .git stands; one checkout for both needs no answer.
		holds, err := writeGitAbove(w, dir)
		if err != nil {
			return w.Root, err.Error()
		}
		project, err := writeGitAbove(w, w.Root)
		if err != nil {
			return w.Root, err.Error()
		}
		if holds != "" && holds != project && (fileTop == "" || project != "") {
			return w.Root, failed
		}
	}
	if fileTop == "" || top == "" || fileTop == top {
		return w.Root, why
	}
	failed = ""
	common := []string{"--path-format=absolute", "--git-common-dir"}
	if c := git(dir, common...); c == "" || c != git(w.Root, common...) {
		if why == "" {
			why = failed
		}
		return w.Root, why
	}
	real, err := base.PhysicalPath(w.FS, w.Cwd, w.Root)
	if err != nil {
		return w.Root, err.Error()
	}
	below, ok := strings.CutPrefix(real, top)
	if !ok || (below != "" && below[0] != '/') {
		return w.Root, why
	}
	if st, err := w.FS.Stat(fileTop + below); err != nil || !st.IsDir {
		if err = writeUnless(err); err != nil {
			why = err.Error()
		}
		return w.Root, why
	}
	return fileTop + below, why
}

// A writeDerivTemp is the mask's own directory. The exit function and the row share it: once closed, nothing
// is written.
type writeDerivTemp struct {
	mu     sync.Mutex
	dir    string
	made   bool
	closed bool
}

func (t *writeDerivTemp) file() string { return t.dir + "/mask.md" }

// write makes the directory and the mask in it, or leaves nothing.
func (t *writeDerivTemp) write(fsys base.FS, text string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return false
	}
	t.made = true
	return fsys.Mkdir(t.dir, 0o700) == nil && fsys.WriteFile(t.file(), []byte(text), 0o600) == nil
}

func (t *writeDerivTemp) close(fsys base.FS) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.closed = true
	if t.made {
		_ = fsys.Remove(t.file())
		_ = fsys.Remove(t.dir)
	}
}

// writeDerivMask writes the mask into a directory of its own under the temporary one. That one is taken from
// outside the tree the commands run in, so that none of them counts the mask. done removes it, as the end of
// the process does. why is set when there is no mask.
func writeDerivMask(w base.World, root, text string) (path string, done func(), why string) {
	none := func() {}
	tmp := w.Env("TMPDIR")
	if tmp == "" || (writeDerivBelow(w, tmp, root) && !writeDerivBelow(w, "/tmp", root)) {
		tmp = "/tmp"
	}
	if st, err := w.FS.Stat(tmp); err != nil {
		return "", none, "the temporary directory: " + err.Error()
	} else if !st.IsDir {
		return "", none, "the temporary directory " + tmp + " is not a directory"
	}
	t := &writeDerivTemp{}
	for i := 0; ; i++ {
		t.dir = fmt.Sprintf("%s/ai-dlc-derivcap.%d.%d.%d", strings.TrimRight(tmp, "/"), w.Pid, w.Now().UnixNano(), i)
		if _, err := w.FS.Lstat(t.dir); errors.Is(err, fs.ErrNotExist) {
			break
		} else if err != nil || i == 9 {
			return "", none, "no name is free for a working copy under " + tmp
		}
	}
	w.AtExit(func(ew base.World) { t.close(ew.FS) })
	if !t.write(w.FS, text) {
		why = "a working copy could not be written under " + tmp
	}
	return t.file(), func() { t.close(w.FS) }, why
}
