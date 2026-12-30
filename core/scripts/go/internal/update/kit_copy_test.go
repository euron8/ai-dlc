package update

import (
	"bytes"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"

	"ai-dlc/internal/basetest"
)

// newerCopy is what newNewerKit gives to each test: the releases, the project with its clone, and the ids. Git makes
// them for the first test of the process that asks, and each test gets files of its own, written from memory.
type newerCopy struct {
	dist, root   string // where they were made
	release, own []kitFile
	b, th        string
	drops, side  string
	from, now    classifyFiles
}

// kitFile is one file or directory by its path below the copied one.
type kitFile struct {
	path string
	mode fs.FileMode
	text []byte
}

var newerKept struct {
	sync.Mutex
	*newerCopy
}

// kitFiles is everything below root.
func kitFiles(t *testing.T, root string) (out []kitFile) {
	t.Helper()
	must(t, filepath.WalkDir(root, func(at string, e fs.DirEntry, err error) error {
		if err != nil || at == root {
			return err
		}
		st, err := e.Info()
		if err != nil {
			return err
		}
		f := kitFile{path: strings.TrimPrefix(at, root+"/"), mode: st.Mode()}
		if !e.IsDir() {
			if !f.mode.IsRegular() {
				t.Fatalf("%s is no file that can be copied", at)
			}
			if f.text, err = os.ReadFile(at); err != nil {
				return err
			}
		}
		out = append(out, f)
		return nil
	}))
	return out
}

// kitLay writes the files below root in place of what is there. Outside git's store of objects each name of moved, which goes by
// pairs, is written as the one after it.
func kitLay(t *testing.T, root string, files []kitFile, moved ...string) {
	t.Helper()
	old, err := os.ReadDir(root)
	must(t, err)
	for _, e := range old {
		must(t, os.RemoveAll(filepath.Join(root, e.Name())))
	}
	for _, f := range files {
		at := filepath.Join(root, f.path)
		if f.mode.IsDir() {
			must(t, os.Mkdir(at, f.mode.Perm()))
			continue
		}
		text := f.text
		if !strings.Contains(f.path, "/objects/") {
			for i := 0; i < len(moved); i += 2 {
				text = bytes.ReplaceAll(text, []byte(moved[i]), []byte(moved[i+1]))
			}
		}
		must(t, os.WriteFile(at, text, f.mode.Perm()))
	}
}

func newNewerKit(t *testing.T) *newerKit {
	t.Helper()
	c := newerCopied(t)
	// Its own release, whose place a stamp names in one word: a settled kit is for a test that needs none.
	dw, _ := basetest.WorldToChange(t, basetest.OtherChange("some of these tests commit another release, and all of them lay theirs by this one call"))
	kitLay(t, dw.Root, c.release)
	return c.project(t, dw.Root, c.own)
}

// newerCopied is what the copies are made of. Nothing changes it once it is made.
func newerCopied(t *testing.T) *newerCopy {
	t.Helper()
	newerKept.Lock()
	defer newerKept.Unlock()
	if newerKept.newerCopy == nil {
		k := makeNewerKit(t, basetest.Named("it's a b"))
		newerKept.newerCopy = &newerCopy{k.r.Dist.dir, k.w.Root, kitFiles(t, k.r.Dist.dir), kitFiles(t, k.w.Root), k.b, k.th, k.drops, k.side, k.from, k.now}
	}
	return newerKept.newerCopy
}

// project is a project of the test's own that holds the files own, over the release at dist. The word is that of most such tests: they commit,
// or move a branch, between two steps of an update.
func (c *newerCopy) project(t *testing.T, dist string, own []kitFile, moved ...string) *newerKit {
	t.Helper()
	w, _ := basetest.WorldToChange(t, basetest.BetweenRuns, basetest.Named("it's a b"), basetest.Installed())
	kitLay(t, w.Root, own, append(moved, c.dist, dist, c.root, w.Root)...)
	proj, gitDir, err := pullProject(w)
	must(t, err)
	a := &applyKit{w: w, r: ClassifyRefs{Dist: DistOpen(w, dist), Proj: proj, Base: c.b, Theirs: c.th}, from: maps.Clone(c.from), now: maps.Clone(c.now)}
	return &newerKit{pullKit: pullKit{a, t, gitDir, new(int)}, b: c.b, th: c.th, drops: c.drops, side: c.side, one: filepath.Join(w.Root, pullScripts+"one.sh")}
}

// settledCopy is a project that a recipe has taken some steps of an update into, and its remote if it has one.
type settledCopy struct {
	dir, dist   string // dist, in dir, is the release that every copy names: a commit of the project holds its path
	root        string // where the project was made: a delivery's records name it
	remoteAt    string // where the remote was made; none: ""
	own, remote []kitFile
	runs        int
	said        string
}

// settledKept makes one settledCopy for a test process, for the first test that asks.
type settledKept struct {
	sync.Mutex
	*settledCopy
	lay func(k *newerKit) (remote, said string) // said: what a test of the copy has to know of it
}

var settledAll []*settledKept

func settled(lay func(k *newerKit) (remote, said string)) *settledKept {
	s := &settledKept{lay: lay}
	settledAll = append(settledAll, s)
	return s
}

var appliedKept = settled(func(k *newerKit) (remote, said string) {
	k.at(k.from, k.b)
	k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
	return "", ""
})

var finishedKept = settled(func(k *newerKit) (remote, said string) {
	k.at(k.from, k.b)
	remote = k.github()
	k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
	k.types("the finish", []string{PullFinishVerb, k.b, k.th}, 0)
	return remote, ""
})

// make lays the recipe in a new project over the release at dist.
func (s *settledKept) make(t *testing.T, dist string) (k *newerKit, remote, said string) {
	t.Helper()
	c := newerCopied(t)
	k = c.project(t, dist, c.own)
	remote, said = s.lay(k)
	return k, remote, said
}

func (s *settledKept) copied(t *testing.T) *settledCopy {
	t.Helper()
	s.Lock()
	defer s.Unlock()
	if s.settledCopy == nil {
		dir, err := os.MkdirTemp("", "settled-kit")
		must(t, err)
		made := false
		defer func() {
			if !made {
				os.RemoveAll(dir)
			}
		}()
		dir, err = filepath.EvalSymlinks(dir)
		must(t, err)
		dist := filepath.Join(dir, "release")
		must(t, os.Mkdir(dist, 0o755))
		kitLay(t, dist, newerCopied(t).release)
		k, remote, said := s.make(t, dist)
		c := &settledCopy{dir: dir, dist: dist, root: k.w.Root, remoteAt: remote, own: kitFiles(t, k.w.Root), runs: *k.runs, said: said}
		if remote != "" {
			c.remote = kitFiles(t, remote)
		}
		s.settledCopy, made = c, true
	}
	return s.settledCopy
}

// settledGone takes the kept releases away once every test has ended.
func settledGone() {
	for _, s := range settledAll {
		if s.settledCopy != nil {
			os.RemoveAll(s.dir)
		}
	}
}

// kit is a test's own copy of the project, and of its remote. The release under it is the one that the other copies have too: a test
// that writes there makes its own project with newNewerKit.
func (s *settledKept) kit(t *testing.T) (k *newerKit, remote, said string) {
	t.Helper()
	c := s.copied(t)
	var moved []string
	if c.remoteAt != "" {
		remote = filepath.Join(t.TempDir(), "remote.git")
		must(t, os.Mkdir(remote, 0o755))
		kitLay(t, remote, c.remote)
		moved = []string{c.remoteAt, remote}
	}
	from := *newerCopied(t)
	from.root = c.root
	k = from.project(t, c.dist, c.own, moved...)
	if remote != "" {
		k.hosted()
	}
	*k.runs = c.runs
	return k, remote, c.said
}

// newAppliedKit is a project with the update applied, not finished, and no remote. A test of the apply itself runs its own.
func newAppliedKit(t *testing.T) *newerKit {
	t.Helper()
	k, _, _ := appliedKept.kit(t)
	return k
}

// newFinishedKit is a project with the update applied and finished, and its remote.
func newFinishedKit(t *testing.T) (k *newerKit, remote string) {
	t.Helper()
	k, remote, _ = finishedKept.kit(t)
	return k, remote
}

// asMadeInPlace holds a copy against a project made in place: the same in every file but some of git's own. The index is compared by its
// rows, the project's commit by what it holds and not by its id, which comes of the time of day, the objects by that and by fsck, and the
// log of HEAD by what it says was done, which a delivery reads. The logs of the branches are not compared.
func (s *settledKept) asMadeInPlace(t *testing.T) (copied *newerKit) {
	t.Helper()
	kept := s.copied(t)
	made, madeRemote, _ := s.make(t, kept.dist)
	copied, copiedRemote, _ := s.kit(t)
	holds := func(k *newerKit, remote string) (map[string]string, map[string]string) {
		files, head := map[string]string{}, git(t, k.w, k.w.Root, "rev-parse", "HEAD")
		names, roots := []string{head, "<head>"}, []string{k.w.Root}
		if remote != "" {
			names, roots = append(names, remote, "<remote>"), append(roots, remote)
		}
		for _, at := range roots {
			for _, f := range kitFiles(t, at) {
				name := filepath.Base(at) + "/" + f.path
				if at == k.w.Root && (f.path == ".git/index" || strings.HasPrefix(f.path, ".git/logs/") || strings.HasPrefix(f.path, ".git/objects/")) {
					continue
				}
				if remote != "" && bytes.Contains(f.text, []byte(kept.remoteAt)) {
					t.Errorf("%s leads to the kept remote", name)
				}
				files[name] = f.mode.String() + " " + strings.NewReplacer(names...).Replace(string(f.text))
			}
		}
		says := map[string]string{"steps": strconv.Itoa(*k.runs)}
		for _, ask := range []string{"show -s --format=%T,%P,%B HEAD", "branch --show-current", "ls-files -s", "status --porcelain -uall", "for-each-ref", "diff HEAD", "reflog --format=%gs", "fsck --strict"} {
			says[ask] = strings.ReplaceAll(git(t, k.w, k.w.Root, strings.Fields(ask)...), head, "<head>")
		}
		return files, says
	}
	want, says := holds(made, madeRemote)
	got, said := holds(copied, copiedRemote)
	for name := range want {
		if got[name] != want[name] {
			t.Errorf("%s: %q in the copy, %q in place", name, got[name], want[name])
		}
	}
	for name := range got {
		if _, there := want[name]; !there {
			t.Errorf("%s is in the copy alone", name)
		}
	}
	for ask, answer := range says {
		if said[ask] != answer {
			t.Errorf("%s: %q in the copy, %q in place", ask, said[ask], answer)
		}
	}
	if root := filepath.Base(made.w.Root); len(want) < 20 || want[root+"/.git/ai-dlc-pull/pull-writes"] == "" || !strings.Contains(says["status --porcelain -uall"], "steps/new.md") {
		t.Errorf("%d files are no applied update:\n%s", len(want), says["status --porcelain -uall"])
	}
	return copied
}

// The apply leaves its mark, and the stamp still names the release before.
func TestAnAppliedCopyIsAsMadeInPlace(t *testing.T) {
	basetest.Beside(t)
	k := appliedKept.asMadeInPlace(t)
	if stamp := k.read(filepath.Join(k.w.Root, StampRel)); !strings.Contains(stamp, "\ncommit: "+k.b+"\n") || k.read(filepath.Join(k.w.Root, KeyApplyingRel)) == "" {
		t.Errorf("it is not applied, or finished: %s", stamp)
	}
}

// The finish stamps the release and takes the apply's mark away.
func TestDeliverFromACopyIsAsMadeInPlace(t *testing.T) {
	basetest.Beside(t)
	k := finishedKept.asMadeInPlace(t)
	if stamp := k.read(filepath.Join(k.w.Root, StampRel)); !strings.Contains(stamp, "\ncommit: "+k.th[:7]+"\n") || k.read(filepath.Join(k.w.Root, KeyApplyingRel)) != "" {
		t.Errorf("it is not finished: %s", stamp)
	}
}

// Each test's copy is its own to the last file: what one writes, in the clone's store of objects too, no other sees.
func TestEachCopyIsItsOwn(t *testing.T) {
	basetest.Beside(t)
	one, two := newNewerKit(t), newNewerKit(t)
	for _, at := range [][2]string{{one.r.Dist.dir, two.r.Dist.dir}, {one.w.Root, two.w.Root}} {
		var files int
		for _, f := range kitFiles(t, at[0]) {
			if f.mode.IsDir() {
				continue
			}
			files++
			a, err := os.Stat(filepath.Join(at[0], f.path))
			must(t, err)
			b, err := os.Stat(filepath.Join(at[1], f.path))
			must(t, err)
			if n := a.Sys().(*syscall.Stat_t).Nlink; os.SameFile(a, b) || n != 1 {
				t.Errorf("%s: %d names", f.path, n)
			}
			if bytes.Contains(f.text, []byte(at[1])) || bytes.Contains(f.text, []byte(newerKept.dist)) || bytes.Contains(f.text, []byte(newerKept.root)) || strings.HasSuffix(f.path, "alternates") {
				t.Errorf("%s leads to the other copy", f.path)
			}
			must(t, os.Remove(filepath.Join(at[0], f.path)))
			must(t, os.WriteFile(filepath.Join(at[0], f.path), []byte("spoiled"), 0o644))
		}
		if files < 20 {
			t.Errorf("%d files are no release and no project", files)
		}
	}
	next := newNewerKit(t) // after one was spoiled
	for _, at := range [][2]string{{two.r.Dist.dir, next.r.Dist.dir}, {two.w.Root, next.w.Root}} {
		was, now := kitFiles(t, at[0]), kitFiles(t, at[1])
		for i := range was {
			for _, p := range [][2]string{{two.r.Dist.dir, next.r.Dist.dir}, {two.w.Root, next.w.Root}} {
				was[i].text = bytes.ReplaceAll(was[i].text, []byte(p[0]), []byte(p[1]))
			}
		}
		if !reflect.DeepEqual(was, now) {
			t.Errorf("%s is not as the copy before it", at[1])
		}
	}
	git(t, two.w, two.r.Dist.dir, "fsck", "--strict")
	git(t, two.w, two.clone(), "fsck", "--strict")
	two.at(two.from, two.b)
	pair := []string{two.b, two.th}
	two.types("the apply", append([]string{PullApplyVerb}, pair...), 0)
	two.types("the finish", append([]string{PullFinishVerb}, pair...), 0)
}
