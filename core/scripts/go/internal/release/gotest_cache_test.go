package release

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const gib = int64(1) << 30

func TestGoCacheChoice(t *testing.T) {
	t.Parallel()
	now := basetest.Start
	entry := func(path string, size int64, age time.Duration) goCacheEntry {
		return goCacheEntry{path, size * gib, now.Add(-age)}
	}
	for name, c := range map[string]struct {
		all           []goCacheEntry
		gone          string
		before, after int64
	}{
		"nothing": {},
		"older than 24 h, and just not": {[]goCacheEntry{
			entry("day", 1, 24*time.Hour), entry("over", 2, 24*time.Hour+1), entry("week", 3, 168*time.Hour), entry("under", 4, 24*time.Hour-1),
		}, "week over", 10, 5},
		"above the cap the oldest go until it is reached": {[]goCacheEntry{
			entry("5h", 30, 5*time.Hour), entry("23h", 30, 23*time.Hour), entry("4h", 30, 4*time.Hour), entry("10h", 30, 10*time.Hour),
		}, "23h 10h", 120, 60},
		"what may be in use stays above the cap too": {[]goCacheEntry{
			entry("ahead", 20, -time.Hour), entry("under 3h", 40, 3*time.Hour-1), entry("3h", 50, 3*time.Hour), entry("now", 40, 0),
		}, "3h", 150, 100},
	} {
		given := slices.Clone(c.all)
		gone, before, after := goCacheChoice(c.all, now)
		var names []string
		for _, e := range gone {
			names = append(names, e.Path)
		}
		if got := strings.Join(names, " "); got != c.gone || before != c.before*gib || after != c.after*gib {
			t.Errorf("%s: gone %q, %d GiB, then %d; want %q, %d, %d", name, got, before/gib, after/gib, c.gone, c.before, c.after)
		}
		if !slices.Equal(given, c.all) {
			t.Errorf("%s: the caller's list was changed", name)
		}
	}
}

func TestGoCacheDue(t *testing.T) {
	t.Parallel()
	now := basetest.Start
	for age, want := range map[time.Duration]bool{
		time.Hour: true, time.Hour - time.Second: false, 0: false, -time.Hour: false, -time.Hour - time.Second: true, 100 * time.Hour: true,
	} {
		if got, err := goCacheDue([]byte(goCacheStampText(now.Add(-age))), now); err != nil || got != want {
			t.Errorf("a stamp %v old: due %v, %v; want %v", age, got, err, want)
		}
	}
	for _, bad := range []string{"", "\n", "yesterday\n", "1\n2\n", strings.Repeat("9", 10000)} {
		if _, err := goCacheDue([]byte(bad), now); err == nil || !strings.HasPrefix(err.Error(), "it holds no time: ") || len(err.Error()) > 80 {
			t.Errorf("%.80q was read as a time, or is told at length: %.200v", bad, err)
		}
	}
}

func TestGoTestFlags(t *testing.T) {
	t.Parallel()
	for caller, want := range map[string]string{
		"":                        "-trimpath",
		"-v":                      "-v -trimpath",
		"-trimpath":               "-trimpath",
		"--trimpath -v":           "--trimpath -v",
		"-trimpath=false -v":      "-trimpath=false -v -trimpath",
		"-trimpath --trimpath=0":  "-trimpath --trimpath=0 -trimpath",
		"-trimpathology":          "-trimpathology -trimpath",
		"'-ldflags=a -trimpath '": "'-ldflags=a -trimpath ' -trimpath",
	} {
		if got := goTestFlags(caller); got != want {
			t.Errorf("%q: %q, want %q", caller, got, want)
		}
	}
}

// cacheLab is a goTestLab with a Go cache of its own in the test's directory.
type cacheLab struct {
	*goTestLab
	cache, stamp, main string
}

func newCacheLab(t *testing.T) *cacheLab {
	l := &cacheLab{goTestLab: newGoTestLab(t)}
	l.main = l.w.Root
	keep := l.dir() + "/keep"
	l.c.SetEnv(goTestCacheEnv, keep)
	l.stamp = keep + "/" + goCacheStamp
	l.use(l.dir() + "/go-build")
	return l
}

func (l *cacheLab) dir() string {
	dir, err := filepath.EvalSymlinks(l.TempDir())
	l.must(err)
	return dir
}

func (l *cacheLab) must(err error) {
	l.Helper()
	if err != nil {
		l.Fatal(err)
	}
}

// use makes a cache at dir, with one entry to remove, and has `go env GOCACHE` name it.
func (l *cacheLab) use(dir string) {
	l.Helper()
	l.cache = dir
	l.file("trim.txt", 0, 0)
	l.file("README", 0, 0)
	l.file("00/old-a", 0, 30*time.Hour)
	l.goEnv.Stdout = []byte(dir + "\n")
}

// file writes a file of the cache whose bytes are a hole.
func (l *cacheLab) file(path string, size int64, age time.Duration) {
	l.Helper()
	at := l.cache + "/" + path
	l.must(os.MkdirAll(filepath.Dir(at), 0o755))
	l.must(os.WriteFile(at, nil, 0o644))
	l.must(os.Truncate(at, size))
	l.must(os.Chtimes(at, time.Time{}, basetest.Start.Add(-age)))
}

func (l *cacheLab) there(path string) bool {
	_, err := os.Lstat(l.cache + "/" + path)
	return err == nil
}

// trim is what one trim says.
func (l *cacheLab) trim() string {
	before := len(l.c.Stderr())
	r := goTestRun{leadDesk: &leadDesk{W: l.w, Verb: GoTestVerb, Main: leadRepo{l.w, l.main}, Common: l.w.Root + "/.git"}}
	r.tellTrim()
	return l.c.Stderr()[before:]
}

// cacheFS asks the test before each call that a trim makes; an error of the test is the call's.
type cacheFS struct {
	base.FS
	ask func(call, path string) error
}

func (f cacheFS) ReadDir(p string) ([]string, error) {
	if err := f.ask("list", p); err != nil {
		return nil, err
	}
	return f.FS.ReadDir(p)
}

func (f cacheFS) Lstat(p string) (base.Info, error) {
	if err := f.ask("lstat", p); err != nil {
		return base.Info{}, err
	}
	return f.FS.Lstat(p)
}

func (f cacheFS) Remove(p string) error {
	if err := f.ask("remove", p); err != nil {
		return err
	}
	return f.FS.Remove(p)
}

func (f cacheFS) WriteFile(p string, data []byte, mode uint32) error {
	if err := f.ask("write", p); err != nil {
		return err
	}
	return f.FS.WriteFile(p, data, mode)
}

func (l *cacheLab) asked(ask func(call, path string) error) {
	l.w.FS = base.FSOver(cacheFS{l.w.FS, ask}, l.w.FS)
}

// The verb trims after its last package, one that failed too, and only what is an entry: every other kind of name stays, however old.
// Its answer is the packages' own.
func TestGoTestTrimsTheCache(t *testing.T) {
	t.Parallel()
	for name, exit := range map[string]int{"passed": 0, "failed": 1} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newCacheLab(t)
			l.step = func(int) { l.end("./a", exit) }
			const old = 100 * time.Hour
			l.file("ab/x-a", gib, old)
			l.file("ab/x-d", gib/2, 25*time.Hour)
			l.file("ff/y-d", 0, old)
			l.file("ff/used-d", 2*gib, 2*time.Hour)
			stay := []string{"ff/used-d", "trim.txt", "README", "00-a", "ab/notes", "ab/x-a.tmp", "ab/-dx", "fuzz/q-a", "a/q-a", "abc/q-a", "zz/q-a", "EF/q-a", "dd"}
			for _, path := range stay[3:] {
				l.file(path, 0, old)
			}
			elsewhere := l.dir()
			l.must(os.WriteFile(elsewhere+"/q-a", nil, 0o644))
			l.must(os.Symlink(elsewhere, l.cache+"/ee"))
			l.must(os.Symlink(elsewhere+"/q-a", l.cache+"/ab/link-a"))
			l.must(os.Mkdir(l.cache+"/ab/program-d", 0o755))
			for _, at := range []string{elsewhere + "/q-a", l.cache + "/ab/program-d"} {
				l.must(os.Chtimes(at, time.Time{}, basetest.Start.Add(-old)))
			}
			if out, err := exec.Command("touch", "-h", "-t", basetest.Start.Add(-old).Format("200601021504"), l.cache+"/ab/link-a").CombinedOutput(); err != nil {
				t.Fatalf("the time of a link: %v %s", err, out)
			}
			stay = append(stay, "ee", "ee/q-a", "ab/link-a", "ab/program-d")
			looks := 0 // at what is no entry: one, for it is never among those chosen
			l.asked(func(call, path string) error {
				if call == "lstat" && strings.HasSuffix(path, "/ab/program-d") {
					looks++
				}
				return nil
			})

			got := l.run("./a")
			if got.Exit != exit || got.Values["outcome"] != map[int]string{0: "", 1: "T1"}[exit] || len(got.Values) != 2 {
				t.Errorf("exit %d, values %v", got.Exit, got.Values)
			}
			if want := GoTestVerb + ": Go's build cache " + l.cache + ": 3.5 GiB before, 2.0 GiB after, 4 file(s) removed\n"; strings.Count(l.c.Stderr(), want) != 1 {
				t.Errorf("said %s, want %s", l.c.Stderr(), want)
			}
			if looks != 1 {
				t.Errorf("a program that Go keeps was looked at %d times, want once", looks)
			}
			for _, path := range stay {
				if !l.there(path) {
					t.Errorf("%s was removed", path)
				}
			}
			for _, path := range []string{"00/old-a", "ab/x-a", "ab/x-d", "ff/y-d"} {
				if l.there(path) {
					t.Errorf("%s stays", path)
				}
			}
		})
	}
}

// A trim that fails changes nothing of the verb's answer.
func TestGoTestAnswersWithoutATrim(t *testing.T) {
	t.Parallel()
	for name, exit := range map[string]int{"passed": 0, "failed": 1} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newCacheLab(t)
			l.step = func(int) { l.end("./a", exit) }
			l.goEnv = base.Out{Exit: -1, Err: errors.New("no such program")}
			got := l.run("./a")
			if got.Exit != exit || got.Values["outcome"] != map[int]string{0: "", 1: "T1"}[exit] {
				t.Errorf("exit %d, values %v", got.Exit, got.Values)
			}
			if !strings.Contains(l.c.Stderr(), GoTestVerb+": did not trim Go's build cache: go env GOCACHE: exit -1 no such program") || !l.there("00/old-a") {
				t.Errorf("said %s", l.c.Stderr())
			}
		})
	}
}

// Every reason not to trim, each a small step from a cache that is trimmed. A refused trim says one line, removes nothing and leaves no stamp.
// Beside a live gate go is not even asked: its failure would be the reason given.
func TestGoCacheRefusals(t *testing.T) {
	t.Parallel()
	moved := func(l *cacheLab, to string) {
		l.must(os.Rename(l.cache, to))
		l.cache = to
	}
	linked := func(l *cacheLab, from string) {
		l.must(os.Symlink(l.cache, from))
		l.goEnv.Stdout = []byte(from + "\n")
	}
	for name, c := range map[string]struct {
		set  func(l *cacheLab)
		want string // "": it is trimmed
	}{
		"nothing changed":   {func(l *cacheLab) {}, ""},
		"go fails":          {func(l *cacheLab) { l.goEnv.Exit = 2; l.goEnv.Stderr = []byte("broken\n") }, "go env GOCACHE: exit 2 <nil>: broken"},
		"go prints nothing": {func(l *cacheLab) { l.goEnv.Stdout = []byte("\n") }, "printed nothing"},
		"the cache is off":  {func(l *cacheLab) { l.goEnv.Stdout = []byte("off\n") }, "off is no absolute path"},
		"a relative path": {func(l *cacheLab) {
			l.w.Cwd = filepath.Dir(l.cache)
			l.goEnv.Stdout = []byte("./go-build\n")
		}, "./go-build is no absolute path"},
		"another name":            {func(l *cacheLab) { l.use(l.dir() + "/my-go-build") }, "my-go-build is no absolute path that ends in /go-build"},
		"a link of another name":  {func(l *cacheLab) { linked(l, l.dir()+"/cache") }, "/cache is no absolute path that ends in"},
		"a link to another name":  {func(l *cacheLab) { moved(l, l.dir()+"/cache"); linked(l, l.dir()+"/go-build") }, "which does not end in /go-build"},
		"a link to a cache":       {func(l *cacheLab) { linked(l, l.dir()+"/go-build") }, ""},
		"it is not there":         {func(l *cacheLab) { l.goEnv.Stdout = []byte(l.dir() + "/go-build\n") }, "it has no trim.txt"},
		"no trim.txt":             {func(l *cacheLab) { os.Remove(l.cache + "/trim.txt") }, "it has no trim.txt"},
		"trim.txt is a link":      {func(l *cacheLab) { os.Remove(l.cache + "/trim.txt"); os.Symlink("README", l.cache+"/trim.txt") }, "it has no trim.txt"},
		"no README":               {func(l *cacheLab) { os.Remove(l.cache + "/README") }, "it has no README"},
		"no 00":                   {func(l *cacheLab) { l.must(os.Rename(l.cache+"/00", l.cache+"/01")) }, "it has no 00"},
		"00 is a file":            {func(l *cacheLab) { l.must(os.Rename(l.cache+"/00", l.cache+"/01")); l.file("00", 0, 0) }, "it has no 00"},
		"trim.txt cannot be read": {func(l *cacheLab) { l.asked(failing("lstat", "/trim.txt")) }, "trim.txt cannot be read: refused"},
		"in this worktree":        {func(l *cacheLab) { l.main = l.dir(); l.use(l.w.Root + "/a/go-build") }, "is in this repository"},
		"in the main checkout":    {func(l *cacheLab) { l.main = l.dir(); l.use(l.main + "/go-build") }, "is in this repository"},
		"beside the main checkout": {func(l *cacheLab) {
			l.main = l.dir() + "/main"
			l.must(os.Mkdir(l.main, 0o755))
			l.use(filepath.Dir(l.main) + "/go-build")
		}, ""},
		"it holds the main checkout":   {func(l *cacheLab) { l.main = l.cache + "/x/main"; l.must(os.MkdirAll(l.main, 0o755)) }, "or holds it"},
		"the checkout by another name": {func(l *cacheLab) { l.w.FS = base.FSOver(oneDir{l.w.FS, filepath.Dir(l.cache), l.w.Root}, l.w.FS) }, "is in this repository"},
		"the checkout cannot be asked": {func(l *cacheLab) { l.main = l.dir() + "/none" }, "cannot be read"},
		"no place for the stamp":       {func(l *cacheLab) { l.c.SetEnv(goTestCacheEnv, "keep") }, "is 'keep', no absolute path"},
		"the stamp cannot be read":     {func(l *cacheLab) { l.must(os.MkdirAll(l.stamp, 0o755)) }, "cannot be read"},
		"the stamp holds no time": {func(l *cacheLab) {
			l.must(os.Mkdir(filepath.Dir(l.stamp), 0o755))
			l.must(os.WriteFile(l.stamp, []byte("x"), 0o644))
		}, "holds no time"},
		"the stamp cannot be written": {func(l *cacheLab) { l.asked(failing("write", goCacheStamp)) }, "cannot be written: refused"},
		"the cache cannot be listed":  {func(l *cacheLab) { l.asked(failing("list", "/go-build")) }, "cannot be listed: refused"},
		"a gate is live":              {func(l *cacheLab) { l.gate(true); l.goEnv.Exit = 2 }, "a push gate runs (pid " + itoa(goTestGate) + ")"},
		"a gate has ended":            {func(l *cacheLab) { l.gate(true); l.gate(false) }, ""},
		"the gates cannot be read":    {func(l *cacheLab) { l.asked(failing("list", "/.git")) }, "whether a push gate runs cannot be read"},
		"another run holds the lock":  {func(l *cacheLab) { l.locked(true) }, "another run is at it"},
		"a run that ended held it":    {func(l *cacheLab) { l.locked(false) }, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newCacheLab(t)
			c.set(l)
			said := l.trim()
			if c.want == "" {
				if !strings.Contains(said, "0.0 GiB after, 1 file(s) removed\n") || l.there("00/old-a") {
					t.Errorf("not trimmed: %s", said)
				}
				return
			}
			if !strings.HasPrefix(said, GoTestVerb+": did not trim Go's build cache: ") || !strings.Contains(said, c.want) || strings.Count(said, "\n") != 1 {
				t.Errorf("said %q, want %q", said, c.want)
			}
			if !l.there("00/old-a") && !l.there("01/old-a") {
				t.Error("an entry was removed")
			}
			if st, err := os.Stat(l.stamp); err == nil && st.Mode().IsRegular() && st.Size() > 1 {
				t.Error("a stamp was left")
			}
		})
	}
}

func (l *cacheLab) locked(live bool) {
	if live {
		l.c.SetAlive(goTestGate, basetest.Start)
	}
	l.must(os.MkdirAll(l.stamp+".lock", 0o755))
	l.must(os.WriteFile(l.stamp+".lock/pid", []byte(itoa(goTestGate)+"\n"), 0o644))
}

func failing(call, end string) func(string, string) error {
	return func(c, path string) error {
		if c == call && strings.HasSuffix(path, end) {
			return errors.New("refused")
		}
		return nil
	}
}

// oneDir is a file system on which a and b are two names of one directory.
type oneDir struct {
	base.FS
	a, b string
}

func (f oneDir) SameFile(a, b string) (bool, error) {
	if a == f.a && b == f.b {
		return true, nil
	}
	return f.FS.SameFile(a, b)
}

// One trim an hour, for every run that keeps its stamp in the same place; between two trims nothing is said and nothing removed.
func TestGoCacheTrimsOnceAnHour(t *testing.T) {
	t.Parallel()
	l := newCacheLab(t)
	for _, step := range []struct {
		later time.Duration
		trims bool
	}{{0, true}, {time.Hour - time.Second, false}, {time.Second, true}, {0, false}, {-time.Hour - time.Second, true}} {
		l.c.Advance(step.later)
		l.file("00/old-a", 0, 100*time.Hour)
		said := l.trim()
		if l.there("00/old-a") == step.trims || strings.Contains(said, "1 file(s) removed") != step.trims || !step.trims && said != "" {
			t.Errorf("%v later: trimmed is not %v: %q", step.later, step.trims, said)
		}
	}
	// Another run trimmed between this one's look at the stamp and its lock.
	l.c.Advance(2 * time.Hour)
	l.file("00/old-a", 0, 100*time.Hour)
	lock, met := l.w.Lock, false
	l.w.Lock = func(s base.LockSpec) (func(), error) {
		met = true
		l.must(os.WriteFile(l.stamp, []byte(goCacheStampText(l.w.Now())), 0o644))
		return lock(s)
	}
	if said := l.trim(); !met || said != "" || !l.there("00/old-a") {
		t.Errorf("a second trim in the hour: lock taken %v, said %q", met, said)
	}
}

// What changes while a trim runs. Each case has the entries 00/old-a, 00/old-d and ab/old-d to remove, of 1 GiB each.
func TestGoCacheTrimsBesideOthers(t *testing.T) {
	t.Parallel()
	const all = "00/old-a 00/old-d ab/old-d"
	for name, c := range map[string]struct {
		call, path string // before this call, at its first time,
		do         func(l *cacheLab) error
		stay       string
		said       string
		stamped    bool
	}{
		"nothing happens":              {"write", goCacheStamp, func(*cacheLab) error { return nil }, "", "3.0 GiB before, 0.0 GiB after, 3 file(s) removed\n", true},
		"a gate while it lists":        {"list", "/00", func(l *cacheLab) error { l.gate(true); return nil }, all, "did not trim Go's build cache: nothing was removed, for it stopped before the end of the listing: a push gate runs", false},
		"the limit while it lists":     {"list", "/00", late(goCacheLimit), all, "did not trim Go's build cache: nothing was removed, for it stopped before the end of the listing: the trim has reached its limit of 60 s\n", false},
		"just in time while it lists":  {"list", "/00", late(goCacheLimit - 1), "", "3.0 GiB before, 0.0 GiB after, 3 file(s) removed\n", true},
		"the limit while it removes":   {"remove", "/00/old-a", late(goCacheLimit), "ab/old-d", "3.0 GiB before, 1.0 GiB after, 2 file(s) removed; stopped before the end: the trim has reached its limit of 60 s\n", true},
		"just in time while removing":  {"remove", "/00/old-a", late(goCacheLimit - 1), "", "3.0 GiB before, 0.0 GiB after, 3 file(s) removed\n", true},
		"a gate before it removes":     {"write", goCacheStamp, func(l *cacheLab) error { l.gate(true); return nil }, all, "3.0 GiB after, 0 file(s) removed; stopped before the end: a push gate runs", true},
		"a gate while it removes":      {"remove", "/00/old-a", func(l *cacheLab) error { l.gate(true); return nil }, "ab/old-d", "1.0 GiB after, 2 file(s) removed; stopped before the end: a push gate runs", true},
		"an entry is used":             {"write", goCacheStamp, func(l *cacheLab) error { l.file("00/old-d", gib, 0); return nil }, "00/old-d", "1.0 GiB after, 2 file(s) removed\n", true},
		"an entry becomes a directory": {"write", goCacheStamp, swapped, "00/old-d", "1.0 GiB after, 2 file(s) removed\n", true},
		"an entry goes":                {"write", goCacheStamp, func(l *cacheLab) error { return os.Remove(l.cache + "/00/old-d") }, "", "0.0 GiB after, 2 file(s) removed\n", true},
		"an entry goes while listed":   {"lstat", "/00/old-d", func(l *cacheLab) error { return os.Remove(l.cache + "/00/old-d") }, "", "2.0 GiB before, 0.0 GiB after, 2 file(s) removed\n", true},
		"a directory goes":             {"list", "/ab", func(l *cacheLab) error { return os.RemoveAll(l.cache + "/ab") }, "", "2.0 GiB before, 0.0 GiB after, 2 file(s) removed\n", true},
		"a listing fails":              {"list", "/ab", refused, "ab/old-d", "2.0 GiB before, 0.0 GiB after, 2 file(s) removed; 1 could not be read or removed, the first: refused\n", true},
		"a directory cannot be read":   {"lstat", "/ab", refused, "ab/old-d", "2 file(s) removed; 1 could not be read or removed, the first: refused\n", true},
		"an entry cannot be read":      {"lstat", "/00/old-d", refused, "00/old-d", "2.0 GiB before, 0.0 GiB after, 2 file(s) removed; 1 could not be read or removed, the first: refused\n", true},
		"an entry cannot be removed":   {"remove", "/00/old-d", refused, "00/old-d", "3.0 GiB before, 1.0 GiB after, 2 file(s) removed; 1 could not be read or removed, the first: refused\n", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newCacheLab(t)
			for _, path := range strings.Fields(all) {
				l.file(path, gib, 30*time.Hour)
			}
			met := false
			l.asked(func(call, path string) error {
				if _, err := os.Stat(l.stamp); call == "remove" && err != nil {
					t.Errorf("%s is removed before the stamp is written", path)
				}
				if met || call != c.call || !strings.HasSuffix(path, c.path) {
					return nil
				}
				met = true
				return c.do(l)
			})
			said := l.trim()
			var stay []string
			for _, path := range strings.Fields(all) {
				if l.there(path) {
					stay = append(stay, path)
				}
			}
			if got := strings.Join(stay, " "); !met || got != c.stay || !strings.Contains(said, c.said) || strings.Count(said, "\n") != 1 {
				t.Errorf("met %v, stay %q, want %q; said %q, want %q", met, got, c.stay, said, c.said)
			}
			if _, err := os.Stat(l.stamp); (err == nil) != c.stamped || err != nil && !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the stamp: %v, want it there: %v", err, c.stamped)
			}
		})
	}
}

func refused(*cacheLab) error { return errors.New("refused") }

// late lets the clock move while a call is made.
func late(by time.Duration) func(*cacheLab) error {
	return func(l *cacheLab) error { l.c.Advance(by); return nil }
}

func swapped(l *cacheLab) error {
	at := l.cache + "/00/old-d"
	return errors.Join(os.Remove(at), os.Mkdir(at, 0o755), os.Chtimes(at, time.Time{}, basetest.Start.Add(-30*time.Hour)))
}

func TestGoCacheAboveTheCap(t *testing.T) {
	t.Parallel()
	l := newCacheLab(t)
	l.file("ab/used-d", 61*gib, time.Hour)
	if said := l.trim(); !l.there("ab/used-d") || !strings.Contains(said, "61.0 GiB before, 61.0 GiB after, 1 file(s) removed; still above 60.0 GiB: what is left can have been used in the last 2 h\n") {
		t.Errorf("said %q", said)
	}
}
