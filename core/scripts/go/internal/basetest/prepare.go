package basetest

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"ai-dlc/internal/base"
)

// Prepared is a state made once in a test process, by git where it must be, and kept in memory: its files, modes, links and times. Every
// test that begins from it takes a copy, the first one too (docs/go-unit-standards.md 5.10, degree 3).
type Prepared struct {
	made func() (*preparation, error)
}

// Making is what a preparation works with. Everything it makes stands in a place: the project, or one asked for by name.
type Making struct {
	World   base.World // over the project, with a HOME and a TMPDIR that go when the preparation is done
	Control *Control
	dir     string
	places  Places
	borrows bool
}

// Places are the paths of what a preparation made, by name. Project is the project's own.
type Places map[string]string

// Project is the name of the place that holds the project.
const Project = "project"

// awayName is the directory of a preparation that no copy holds.
const awayName = ".away"

// Place is the path of a further place: a second repository, a clone, a linked worktree. Nothing is there yet. The name is one path element.
func (m *Making) Place(name string) string {
	m.places[name] = filepath.Join(m.dir, name)
	return m.places[name]
}

// ReadOnly gives the places of a shared repository. What is made here may name them: they stay where they are in every copy.
func (m *Making) ReadOnly(s *Shared) (Places, error) {
	laid, err := s.laid()
	m.borrows = true
	return maps.Clone(laid.places), err
}

// Prepare keeps build for the first test that asks. build returns an error, which every test that asks then reports; it is given no test. The
// options are the project's own: Installed and Named. A copy holds no path of the place it was made in, so build must leave
// none where it cannot be replaced: in a project's file, in a name, or in anything git has stored. That fails the preparation, and so does a
// repository that git cannot read: a test damages its copy. A state that one test alone begins from is no preparation, unless it is a shape (a clone, a linked worktree, a second
// repository): that test changes a World or a copy, degree 4.
func Prepare(build func(m *Making) error, opts ...Option) *Prepared {
	return &Prepared{made: sync.OnceValues(func() (*preparation, error) {
		p, err := prepare(build, configOf(opts))
		if err != nil {
			return nil, fmt.Errorf("the preparation failed: %w", err)
		}
		return p, nil
	})}
}

// preparation holds bytes and names only: no World, and nothing a test could change.
type preparation struct {
	token   string // the name of the directory it was made in, which nothing else holds
	dir     string
	cfg     config
	files   []keptFile
	places  map[string]string // the first path element of each place, by its name
	borrows bool              // it names a read-only repository
}

type keptFile struct {
	path string // from the directory of the preparation
	mode fs.FileMode
	time time.Time
	text []byte
	link string
	kind fileKind
}

type fileKind int

const (
	ofProject fileKind = iota
	ofGit              // text that git owns
	ofIndex
	ofStore // an object or a pack
)

func prepare(build func(m *Making) error, cfg config) (p *preparation, err error) {
	if cfg.ppid != 0 || cfg.subdir != "" || cfg.at != nil {
		return nil, errors.New("Ppid, In and At belong to the copy")
	}
	parent, err := filepath.EvalSymlinks(processTemp)
	if err != nil {
		return nil, err
	}
	p = &preparation{token: "made" + base.LowerASCII(rand.Text()), cfg: cfg, places: map[string]string{}}
	p.dir = filepath.Join(parent, p.token)
	root := filepath.Join(p.dir, Project)
	if cfg.named != "" {
		root = filepath.Join(p.dir, cfg.named)
	}
	away := filepath.Join(p.dir, awayName)
	if err := errors.Join(os.Mkdir(p.dir, 0o755), os.Mkdir(root, 0o755), os.Mkdir(away, 0o755)); err != nil {
		return nil, err
	}
	defer func(dir string) { err = errors.Join(err, os.RemoveAll(dir)) }(p.dir)
	if err := layRoot(root, cfg); err != nil {
		return nil, err
	}
	exits := base.NewExits()
	m := &Making{dir: p.dir, places: Places{Project: root}}
	free := func(run func(base.Cmd) base.Out) func(base.Cmd) base.Out { return run }
	if m.World, m.Control, err = worldOver(root, away, cfg, exits, free, p.dir); err != nil {
		return nil, err
	}
	defer m.Control.out()
	err = built(build, m)
	for _, said := range exits.Run() {
		err = errors.Join(err, errors.New("panic at exit: "+said))
	}
	if err != nil {
		return nil, err
	}
	if m.places[Project] != root {
		return nil, fmt.Errorf("the place %q is the project's own", Project)
	}
	for name, at := range m.places {
		child, below := strings.CutPrefix(at, p.dir+"/")
		if !below || child == awayName || strings.Contains(child, "/") {
			return nil, fmt.Errorf("the place %q is no name of one path element", name)
		}
		if slices.Contains(p.children(), child) {
			return nil, fmt.Errorf("two places stand at %q", child)
		}
		p.places[name] = child
	}
	p.borrows = m.borrows
	if err := packStores(p.dir); err != nil {
		return nil, err
	}
	if p.files, err = readKept(p.dir); err != nil {
		return nil, err
	}
	for _, f := range p.files {
		if child, _, _ := strings.Cut(f.path, "/"); !slices.Contains(p.children(), child) {
			return nil, fmt.Errorf("%s stands in no place: ask for one with Place", child)
		}
	}
	return p, p.search()
}

func built(build func(m *Making) error, m *Making) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return build(m)
}

// packStores puts the loose objects of each store into one pack, those no ref reaches too: a copy then writes and removes three files for
// them, and not one and a directory for each.
func packStores(dir string) error {
	files, err := readKept(dir)
	if err != nil {
		return err
	}
	for _, g := range gitDirs(files) {
		if slices.ContainsFunc(files, func(f keptFile) bool {
			return f.kind == ofStore && !f.mode.IsDir() && strings.HasPrefix(f.path, g+"/objects/") && !strings.HasPrefix(f.path, g+"/objects/pack/")
		}) {
			if _, err := kitGit(dir, "--git-dir="+filepath.Join(dir, g), "repack", "-a", "-d", "-k", "-l", "-n", "-q"); err != nil {
				return err
			}
		}
	}
	return nil
}

// kitGit is a start of git that belongs to no test and no program: the kit's own.
func kitGit(dir string, args ...string) ([]byte, error) {
	git := exec.Command("git", args...)
	git.Dir, git.Env = dir, CleanEnv()
	var said bytes.Buffer
	git.Stderr = &said
	out, err := git.Output()
	if err != nil {
		return nil, fmt.Errorf("git %q: %w: %s", args, err, said.Bytes())
	}
	return out, nil
}

// readKept reads all that stands below dir, but what no copy holds and git's sample hooks. A parent stands before what is in it.
func readKept(dir string) ([]keptFile, error) {
	var files []keptFile
	err := filepath.WalkDir(dir, func(at string, d fs.DirEntry, err error) error {
		if err != nil || at == dir {
			return err
		}
		rel := strings.TrimPrefix(at, dir+"/")
		if rel == awayName {
			return fs.SkipDir
		}
		st, err := os.Lstat(at)
		if err != nil {
			return err
		}
		f := keptFile{path: rel, mode: st.Mode(), time: st.ModTime()}
		switch {
		case st.IsDir():
		case st.Mode()&fs.ModeSymlink != 0:
			f.link, err = os.Readlink(at)
		case st.Mode().IsRegular():
			f.text, err = os.ReadFile(at)
		default:
			err = fmt.Errorf("%s is no file, directory or link", rel)
		}
		files = append(files, f)
		return err
	})
	if err != nil {
		return nil, err
	}
	dirs, heads := gitDirs(files), map[string]bool{}
	for _, f := range files {
		if path.Base(f.path) == "HEAD" {
			heads[path.Dir(f.path)] = true
		}
	}
	kept := files[:0]
	for _, f := range files {
		f.kind = kindOf(f, dirs, heads)
		if f.kind == ofGit && path.Base(path.Dir(f.path)) == "hooks" && strings.HasSuffix(f.path, ".sample") {
			continue
		}
		kept = append(kept, f)
	}
	return kept, nil
}

// gitDirs is every directory that holds a repository of its own, a submodule's among them: what git itself asks for is there.
func gitDirs(files []keptFile) (dirs []string) {
	has := map[string]bool{}
	for _, f := range files {
		has[f.path] = true
	}
	for _, f := range files {
		if f.mode.IsDir() && has[f.path+"/HEAD"] && has[f.path+"/objects"] && has[f.path+"/refs"] {
			dirs = append(dirs, f.path)
		}
	}
	return dirs
}

func kindOf(f keptFile, dirs []string, heads map[string]bool) fileKind {
	name, in := path.Base(f.path), ""
	for _, d := range dirs {
		if (f.path == d || strings.HasPrefix(f.path, d+"/")) && len(d) > len(in) {
			in = d
		}
	}
	switch {
	case in == "" && name == ".git" && f.mode.IsRegular():
		return ofGit
	case in == "":
		return ofProject
	case strings.HasPrefix(f.path, in+"/objects/") && !strings.HasPrefix(f.path, in+"/objects/info/"):
		return ofStore
	case name == "index" && heads[path.Dir(f.path)] || strings.HasPrefix(name, "sharedindex."):
		return ofIndex
	}
	return ofGit
}

// search fails when a copy would still hold the name of the directory the state was made in. It looks for that name and not for the
// paths: git writes a path without its .git into FETCH_HEAD and into the subject of a merge, and a program may write its slashes
// as something else. It cannot find a digest of a path.
func (p *preparation) search() error {
	var wrong []string
	bad := func(what, at string) { wrong = append(wrong, what+" "+at) }
	for _, f := range p.files {
		text, link := f.text, f.link
		if f.kind == ofGit {
			if bytes.Contains(text, []byte(p.dir+"/"+awayName)) {
				bad("the preparation's own HOME or TMPDIR is named in", f.path)
			}
			text, link = p.moved(text, "/", nil), string(p.moved([]byte(link), "/", nil))
		}
		if foundIn(string(text), p.token) || foundIn(link, p.token) || foundIn(f.path, p.token) {
			bad("the place it was made in is named in", f.path)
		}
	}
	for _, g := range gitDirs(p.files) {
		out, err := kitGit(p.dir, "--git-dir="+filepath.Join(p.dir, g), "cat-file", "--batch", "--batch-all-objects", "--buffer")
		if err != nil {
			return err
		}
		if foundIn(string(out), p.token) {
			bad("the place it was made in is named in an object (give a merge or a commit a message of your own) of", g)
		}
	}
	if len(wrong) > 0 {
		return errors.New("no copy can be made: " + strings.Join(wrong, "; "))
	}
	return nil
}

// moved is text with the directory of the preparation replaced by dir, and that of each place in at by its own path.
func (p *preparation) moved(text []byte, dir string, at map[string]string) []byte {
	old := []byte(p.dir)
	if !bytes.Contains(text, old) {
		return text
	}
	var out []byte
	for {
		i := bytes.Index(text, old)
		if i < 0 {
			return append(out, text...)
		}
		out, text = append(out, text[:i]...), text[i+len(old):]
		to := dir
		child, rest, short := p.placeIn(text)
		if elsewhere, ok := at[child]; ok {
			to, text = elsewhere, rest
			if short {
				to = strings.TrimSuffix(to, ".git")
			}
		}
		out = append(out, to...)
	}
}

// placeIn is the place whose name follows the directory of the preparation, where text begins, and what stands after it. git writes origin.git as
// origin in some texts, so a place is known without its .git too (short), unless another has that name. The longest name counts.
func (p *preparation) placeIn(text []byte) (child string, rest []byte, short bool) {
	for _, name := range p.children() {
		for _, spelled := range []string{name, strings.TrimSuffix(name, ".git")} {
			after, ok := bytes.CutPrefix(text, []byte("/"+spelled))
			if ok && spelled != "" && endsName(after) && (child == "" || len(after) < len(rest) || short && len(after) == len(rest) && spelled == name) {
				child, rest, short = name, after, spelled != name
			}
		}
	}
	return child, rest, short
}

// names says whether text names the place child.
func (p *preparation) names(text []byte, child string) bool {
	for {
		_, rest, found := bytes.Cut(text, []byte(p.dir))
		if !found {
			return false
		}
		if named, _, _ := p.placeIn(rest); named == child {
			return true
		}
		text = rest
	}
}

// endsName says whether a path element ends where rest begins: a place whose name goes on is another place.
func endsName(rest []byte) bool {
	if len(rest) == 0 {
		return true
	}
	c := rest[0]
	return !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80 || strings.IndexByte("._-+@~", c) >= 0)
}

// At puts one place of a copy at path, which is absolute and not there yet; without it a place stands beside the project. It is refused where
// git could not read the path back, and where another place refers to this one by a relative path.
func At(place, path string) Option {
	return func(c *config) {
		if c.at == nil {
			c.at = map[string]string{}
		}
		c.at[place] = path
	}
}

// Copy writes the state out for this test alone and gives a World over its project: degree 3. No repository is made by git, and git
// is started once for each working tree, to make its index fit the new files. The options are Ppid, In and At.
func (k *Prepared) Copy(t *testing.T, opts ...Option) (base.World, *Control, Places) {
	t.Helper()
	p, err := k.made()
	if err != nil {
		t.Fatalf("basetest: %v", err)
	}
	cfg, err := p.forCopy(configOf(opts))
	if err != nil {
		t.Fatalf("basetest: %v", err)
	}
	dir, err := os.MkdirTemp(processTemp, "copy") // never t.TempDir: it takes a # from the name of a repeated row, which ends a value in a config
	if err != nil {
		t.Fatalf("basetest: %v", err)
	}
	t.Cleanup(func() {
		if err := removeLocked(dir); err != nil {
			t.Errorf("basetest: a copy stays behind: %v", err)
		}
	})
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		t.Fatalf("basetest: %v", err)
	}
	places, err := p.write(dir, cfg.at, false)
	if err != nil {
		t.Fatalf("basetest: a copy: %v", err)
	}
	if cfg.subdir != "" {
		if err := os.MkdirAll(filepath.Join(places[Project], cfg.subdir), 0o755); err != nil {
			t.Fatalf("basetest: %v", err)
		}
	}
	above := []string{dir}
	for name := range cfg.at {
		above = append(above, places[name])
	}
	w, c := worldOf(t, places[Project], cfg, above...)
	return w, c, places
}

// CopyToChange is Copy for a test that then changes the repository with git itself: degree 4.
func (k *Prepared) CopyToChange(t *testing.T, why WhyChange, opts ...Option) (base.World, *Control, Places) {
	t.Helper()
	owes(t, why.word, why.says)
	w, c, places := k.Copy(t, opts...)
	sayOver(t, w)
	return w, c, places
}

// forCopy is the settings of a copy: the reader's, with the layout the preparation has.
func (p *preparation) forCopy(cfg config) (config, error) {
	if p.borrows && !sharedRun.Load() {
		return cfg, errNoSharedRun
	}
	if cfg.installed || cfg.named != "" {
		return cfg, errors.New("Installed and Named belong to the preparation")
	}
	for name, at := range cfg.at {
		if _, ok := p.places[name]; !ok {
			return cfg, fmt.Errorf("the preparation has no place %q", name)
		}
		if !filepath.IsAbs(at) {
			return cfg, fmt.Errorf("the place %q goes to %q, which is not absolute", name, at)
		}
	}
	cfg.installed = p.cfg.installed
	return cfg, nil
}

// write lays a copy down in dir, with the places of at where it says. The files of a locked one cannot be written. They lose that
// before the index is refreshed: a change of a mode after it makes git take the file for a changed one.
func (p *preparation) write(dir string, at map[string]string, locked bool) (Places, error) {
	places, elsewhere := Places{}, map[string]string{}
	for name, child := range p.places {
		places[name] = filepath.Join(dir, child)
		if to, ok := at[name]; ok {
			parent := filepath.Dir(to)
			if err := os.MkdirAll(parent, 0o755); err != nil {
				return nil, err
			}
			parent, err := filepath.EvalSymlinks(parent)
			if err != nil {
				return nil, err
			}
			to = filepath.Join(parent, filepath.Base(to))
			places[name], elsewhere[child] = to, to
		}
	}
	if err := p.canMove(elsewhere); err != nil {
		return nil, err
	}
	where := func(rel string) string {
		child, rest, _ := strings.Cut(rel, "/")
		if to, ok := elsewhere[child]; ok {
			return filepath.Join(to, rest)
		}
		return filepath.Join(dir, rel)
	}
	for _, f := range p.files {
		if locked && f.mode.IsRegular() {
			f.mode &^= 0o222
		}
		if err := f.write(where(f.path), dir, elsewhere, p); err != nil {
			return nil, err
		}
	}
	for _, f := range p.files { // git goes by the times of the files, and the index is written after them
		if path.Base(f.path) == ".git" && f.kind == ofGit {
			if _, err := kitGit(filepath.Dir(where(f.path)), "update-index", "-q", "--unmerged", "--refresh"); err != nil {
				return nil, err
			}
		}
	}
	for _, f := range slices.Backward(p.files) { // a directory last, for what is written in it moves its time
		if f.mode.IsDir() {
			if err := errors.Join(os.Chmod(where(f.path), f.mode.Perm()), os.Chtimes(where(f.path), f.time, f.time)); err != nil {
				return nil, err
			}
		}
	}
	return places, nil
}

func (f keptFile) write(to, dir string, elsewhere map[string]string, p *preparation) error {
	text, link := f.text, f.link
	if f.kind == ofGit {
		text, link = p.moved(text, dir, elsewhere), string(p.moved([]byte(link), dir, elsewhere))
	}
	switch {
	case f.mode.IsDir():
		return os.Mkdir(to, 0o700)
	case f.mode&fs.ModeSymlink != 0: // the time of a link itself is not kept
		return os.Symlink(link, to)
	}
	err := writeAlone(to, text, f.mode.Perm())
	if f.mode.Perm()&0o022 != 0 { // which the process's mask takes away
		err = errors.Join(err, os.Chmod(to, f.mode.Perm()))
	}
	return errors.Join(err, os.Chtimes(to, f.time, f.time))
}

// writeAlone writes a file. One that can be started is written while this process starts no other: a program started beside the write
// would hold the file open for a moment, and a file open for writing may not be startable.
func writeAlone(to string, text []byte, mode fs.FileMode) error {
	if mode&0o111 != 0 {
		syscall.ForkLock.RLock()
		defer syscall.ForkLock.RUnlock()
	}
	return os.WriteFile(to, text, mode)
}

// canMove refuses a place that cannot stand where the test wants it.
func (p *preparation) canMove(elsewhere map[string]string) error {
	if len(elsewhere) == 0 {
		return nil
	}
	childOf := func(rel string) string { child, _, _ := strings.Cut(rel, "/"); return child }
	for _, f := range p.files {
		own := childOf(f.path)
		if f.kind == ofGit {
			name := path.Base(f.path)
			plain := name == ".git" || name == "gitdir" // git reads these to their end, whatever a path holds
			value := name == "config" || name == "config.worktree" || name == "alternates"
			for child, to := range elsewhere {
				if !p.names(f.text, child) {
					continue
				}
				if !plain && strings.ContainsFunc(to, func(r rune) bool { return r < ' ' || r == 0x7f }) ||
					value && (strings.ContainsAny(to, "\"\\#;") || strings.HasSuffix(to, " ")) ||
					strings.Contains(to, "%") && bytes.Contains(f.text, []byte("file://"+p.dir)) { // git decodes a URL
					return fmt.Errorf("git could not read %q back from %s", to, f.path)
				}
			}
		}
		if f.kind != ofGit && f.link == "" {
			continue
		}
		for _, ref := range relatives(f) {
			for _, from := range p.bases(f) {
				other, _, _ := p.placeIn([]byte("/" + filepath.Join(from, ref)))
				if other != "" && other != own && (elsewhere[other] != "" || elsewhere[own] != "") {
					return fmt.Errorf("%s refers to %q by a relative path: it cannot stand elsewhere", f.path, other)
				}
			}
		}
	}
	return nil
}

func (p *preparation) children() (all []string) {
	for _, child := range p.places {
		all = append(all, child)
	}
	return all
}

// relatives is every path in f that leads up from where it stands, with what follows it on its line: a name may hold a space.
func relatives(f keptFile) (refs []string) {
	if f.link != "" {
		return []string{f.link}
	}
	for text, at := string(f.text), 0; ; at += len("../") {
		i := strings.Index(text[at:], "../")
		if i < 0 {
			return refs
		}
		at += i
		before := text[:at]
		for strings.HasSuffix(before, "./") {
			before = strings.TrimSuffix(before, "./")
		}
		if before == "" || strings.IndexByte(" \t\n\"=", before[len(before)-1]) >= 0 {
			ref := text[at:]
			if end := strings.IndexAny(ref, "\t\n\""); end >= 0 {
				ref = ref[:end]
			}
			refs = append(refs, ref)
		}
	}
}

// bases is the directories a relative path in f may start from: the file's own and each one above it in its place. git takes a remote's from the
// working tree, an alternate's from the store and a worktree's from the file.
func (p *preparation) bases(f keptFile) (from []string) {
	for d := path.Dir(f.path); d != "."; d = path.Dir(d) {
		from = append(from, d)
	}
	return from
}
