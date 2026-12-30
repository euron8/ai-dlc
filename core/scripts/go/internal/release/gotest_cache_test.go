package release

import (
	"errors"
	"fmt"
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
		"above the share the oldest go until it is reached": {[]goCacheEntry{
			entry("5h", 30, 5*time.Hour), entry("23h", 30, 23*time.Hour), entry("4h", 30, 4*time.Hour), entry("10h", 30, 10*time.Hour),
		}, "23h 10h", 120, 60},
		"what may be in use stays above the share too": {[]goCacheEntry{
			entry("ahead", 20, -time.Hour), entry("under 3h", 40, 3*time.Hour-1), entry("3h", 50, 3*time.Hour), entry("now", 40, 0),
		}, "3h", 150, 100},
	} {
		given := slices.Clone(c.all)
		gone, before, after := goCacheChoice(c.all, now, 60*gib)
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
		if got, from, err := goCacheDue([]byte(goCacheStampText(now.Add(-age), 0xa7)), now); err != nil || got != want || from != 0xa7 {
			t.Errorf("a stamp %v old: due %v from %x, %v; want %v from a7", age, got, from, err, want)
		}
	}
	for text, want := range map[string]int{"1 1f": 0x1f, "1 00\n": 0, "1 09\n": 9, "1 1e\n": 0x1e, "1 ff\n": 255} {
		if got, from, err := goCacheDue([]byte(text), now); err != nil || !got || from != want {
			t.Errorf("%q: due %v from %x, %v; want it due from %x", text, got, from, err, want)
		}
	}
	for _, bad := range []string{
		"", "\n", "yesterday\n", "1", "1\n", "1\n2\n", strings.Repeat("9", 10000), " ab\n", "x ab\n",
		"1 \n", "1 a\n", "1 AB\n", "1 aB\n", "1 0ab\n", "1 100\n", "1 +a\n", "1 zz\n", "1  ab\n", "1 ab \n", "1 ab 2\n", "1 ab\n\n", "1\tab\n", "1 ab\x00\n", "1 " + strings.Repeat("a", 10000),
	} {
		if _, _, err := goCacheDue([]byte(bad), now); err == nil || !strings.HasPrefix(err.Error(), "it holds no time and place: ") || len(err.Error()) > 90 {
			t.Errorf("%.80q was read as a stamp, or is told at length: %.200v", bad, err)
		}
	}
}

// cacheLab is a goTestLab with a Go cache of its own in the test's directory.
type cacheLab struct {
	*goTestLab
	cache, stamp, main string                        // the cache by its physical path, the stamp beside it
	later              func(call, path string) error // set by a case for the calls after its own
}

func newCacheLab(t *testing.T) *cacheLab {
	l := &cacheLab{goTestLab: newGoTestLab(t)}
	l.main = l.w.Root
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
	l.cache, l.stamp = dir, dir+goCacheStamp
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
	r := goTestRun{leadDesk: &leadDesk{W: l.w, Verb: GoTestVerb, Main: commitFiles{leadRepo: leadRepo{l.w, l.main}}, Common: l.w.Root + "/.git"}}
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
			stay := []string{"ff/used-d", "trim.txt", "README", "00-a", "ab/notes", "ab/x-a.tmp", "ab/-dx", "fuzz/q-a", "a/q-a", "abc/q-a", "zz/q-a", "dd"}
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
			if got.Exit != exit || got.Values["outcome"] != map[int]string{0: "", 1: "T1"}[exit] || got.Values["unchanged"] != "0" || len(got.Values) != 3 {
				t.Errorf("exit %d, values %v", got.Exit, got.Values)
			}
			if want := GoTestVerb + ": Go's build cache " + l.cache + ": 256 of its 256 directories done, from 00 on: they held 3.5 GiB before, 2.0 GiB after, 4 file(s) removed in 0 s\n"; strings.Count(l.c.Stderr(), want) != 1 {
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

// Every reason not to trim, each a small step from a cache that is trimmed. A refused trim says one line, removes nothing and leaves no stamp
// and no lock, neither beside the cache nor beside the path that go printed.
func TestGoCacheRefusals(t *testing.T) {
	t.Parallel()
	moved := func(l *cacheLab, to string) {
		l.must(os.Rename(l.cache, to))
		l.cache, l.stamp = to, to+goCacheStamp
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
		"it holds the main checkout":      {func(l *cacheLab) { l.main = l.cache + "/x/main"; l.must(os.MkdirAll(l.main, 0o755)) }, "or holds it"},
		"the checkout by another name":    {func(l *cacheLab) { l.w.FS = base.FSOver(oneDir{l.w.FS, filepath.Dir(l.cache), l.w.Root}, l.w.FS) }, "is in this repository"},
		"the checkout cannot be asked":    {func(l *cacheLab) { l.main = l.dir() + "/none" }, "cannot be read"},
		"the programs' place is relative": {func(l *cacheLab) { l.c.SetEnv(goTestCacheEnv, "keep") }, ""},
		"the stamp cannot be read":        {func(l *cacheLab) { l.must(os.MkdirAll(l.stamp, 0o755)) }, "cannot be read"},
		"the stamp holds no time": {func(l *cacheLab) {
			l.setStamp("x")
		}, "holds no time"},
		"the stamp cannot be written": {func(l *cacheLab) { l.asked(failing("write", goCacheStamp)) }, "cannot be written: refused"},
		"a gate is live":              {func(l *cacheLab) { l.gate(true) }, "a push gate runs (pid " + itoa(goTestGate) + ")"},
		"a gate begins before the work": {func(l *cacheLab) {
			l.asked(func(call, path string) error {
				if call == "lstat" && strings.HasSuffix(path, "/trim.txt") {
					l.gate(true)
				}
				return nil
			})
		}, "a push gate runs (pid " + itoa(goTestGate) + ")"},
		"a gate has ended":           {func(l *cacheLab) { l.gate(true); l.gate(false) }, ""},
		"the gates cannot be read":   {func(l *cacheLab) { l.asked(failing("list", "/.git")) }, "whether a push gate runs cannot be read"},
		"another run holds the lock": {func(l *cacheLab) { l.locked(true) }, "another run is at it"},
		"a run that ended held it":   {func(l *cacheLab) { l.locked(false) }, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newCacheLab(t)
			c.set(l)
			_, err := os.Lstat(l.stamp + ".lock")
			held := err == nil
			said := l.trim()
			if c.want == "" {
				if !strings.Contains(said, "0.0 GiB after, 1 file(s) removed in 0 s\n") || l.there("00/old-a") {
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
			if _, err := os.Lstat(l.stamp + ".lock"); err == nil && !held {
				t.Error("a lock was left")
			}
			printed := strings.TrimSuffix(string(l.goEnv.Stdout), "\n")
			if left, err := filepath.Glob(printed + goCacheStamp + "*"); err != nil || strings.HasPrefix(printed, "/") && printed != l.cache && len(left) > 0 {
				t.Errorf("left beside the path that go printed: %v %v", left, err)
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

// home gives the runs that follow a HOME of their own, and no other place for their programs.
func (l *cacheLab) home() {
	l.c.SetEnv("HOME", l.dir())
	l.c.SetEnv(goTestCacheEnv, "")
}

// The hour is the cache's, not that of a HOME: of two runs with a HOME each and one cache the second does nothing and says nothing. It finds
// the lock of the first too. Another cache has an hour of its own, and a cache asked for through a link is the same cache.
func TestGoCacheHourIsTheCaches(t *testing.T) {
	t.Parallel()
	l := newCacheLab(t)
	one := l.cache
	trims := func(what string, want bool) {
		t.Helper()
		l.file("00/old-a", 0, 100*time.Hour)
		said := l.trim()
		if l.there("00/old-a") == want || strings.Contains(said, "1 file(s) removed in 0 s\n") != want || !want && said != "" {
			t.Errorf("%s: trimmed is not %v: %q", what, want, said)
		}
	}
	l.home()
	trims("the first run", true)
	l.home()
	trims("a run with another HOME", false)

	up := l.dir() + "/up"
	l.must(os.Symlink(filepath.Dir(one), up))
	l.goEnv.Stdout = []byte(up + "/go-build\n")
	trims("a link above the cache", false)
	link := l.dir() + "/go-build"
	l.must(os.Symlink(one, link))
	l.goEnv.Stdout = []byte(link + "\n")
	trims("a link to the cache", false)
	if left, err := filepath.Glob(link + goCacheStamp + "*"); err != nil || len(left) > 0 {
		t.Errorf("left beside the link: %v %v", left, err)
	}

	l.use(l.dir() + "/go-build")
	trims("another cache", true)
	trims("another cache again", false)
	l.c.Advance(time.Hour - time.Second)
	l.cache, l.stamp = one, one+goCacheStamp
	l.goEnv.Stdout = []byte(one + "\n")
	trims("the first cache, just within its hour", false)
	l.c.Advance(time.Second)

	l.home()
	other, met, inner := l.w.Lock, false, ""
	l.w.Lock = func(s base.LockSpec) (func(), error) {
		unlock, err := other(s)
		if err == nil && !met { // while this run holds the lock, one with another HOME comes
			met = true
			l.home()
			inner = l.trim()
		}
		return unlock, err
	}
	trims("an hour later", true)
	if !strings.Contains(inner, "did not trim Go's build cache: another run is at it") || strings.Count(inner, "\n") != 1 {
		t.Errorf("a run beside one that holds the lock said %q", inner)
	}
}

// A complete walk keeps the hour: a run ten minutes later is not due. Between two trims nothing is said and nothing removed.
func TestGoCacheTrimsOnceAnHour(t *testing.T) {
	t.Parallel()
	l := newCacheLab(t)
	for _, step := range []struct {
		later time.Duration
		trims bool
	}{{0, true}, {10 * time.Minute, false}, {time.Hour - 10*time.Minute - time.Second, false}, {time.Second, true}, {0, false}, {-time.Hour - time.Second, true}} {
		l.c.Advance(step.later)
		l.file("00/old-a", 0, 100*time.Hour)
		said := l.trim()
		if l.there("00/old-a") == step.trims || strings.Contains(said, "1 file(s) removed in 0 s") != step.trims || !step.trims && said != "" {
			t.Errorf("%v later: trimmed is not %v: %q", step.later, step.trims, said)
		}
	}
	// Another run trimmed between this one's look at the stamp and its lock.
	l.c.Advance(2 * time.Hour)
	l.file("00/old-a", 0, 100*time.Hour)
	lock, met := l.w.Lock, false
	l.w.Lock = func(s base.LockSpec) (func(), error) {
		met = true
		l.setStamp(goCacheStampText(l.w.Now(), 0))
		return lock(s)
	}
	if said := l.trim(); !met || said != "" || !l.there("00/old-a") {
		t.Errorf("a second trim in the hour: lock taken %v, said %q", met, said)
	}
	// Another run is still at the trim that wrote the stamp: this one does not ask for the lock.
	l.setStamp(goCacheStampText(l.w.Now(), 0))
	l.locked(true)
	met = false
	if said := l.trim(); met || said != "" || !l.there("00/old-a") {
		t.Errorf("a run beside the hour's trim: lock asked %v, said %q", met, said)
	}
}

// What changes while a trim runs. Each case has the entries 00/old-a, 00/old-d and ab/old-d to remove, of 1 GiB each. The stamp holds the
// begin of the trim and 00 before anything is removed, and at the end the next directory with that begin, or, after a trim stopped at
// its limit, with a time goCacheEvery less goCacheRetry before its end, so that the hour is over goCacheRetry later.
func TestGoCacheTrimsBesideOthers(t *testing.T) {
	t.Parallel()
	const all, begun = "00/old-a 00/old-d ab/old-d", "1893553445 "
	const whole, first, none = "256 of its 256 directories done, from 00 on: they held ", "1 of its 256 directories done, from 00 on: they held 2.0 GiB before, 0.0 GiB after, 2 file(s) removed in ", "0 of its 256 directories done, from 00 on: they held 0.0 GiB before, 0.0 GiB after, 0 file(s) removed in "
	const limit, gate = "60 s; stopped before the end: the trim has reached its limit of 60 s\n", "0 s; stopped before the end: a push gate runs (pid "
	const shifted = "1893550505 " // the begin plus 60 s, plus goCacheRetry, less goCacheEvery
	push := func(l *cacheLab) error { l.gate(true); return nil }
	for name, c := range map[string]struct {
		call, path string // before this call, at its first time,
		do         func(l *cacheLab) error
		stay       string
		said       string
		next       string
	}{
		"nothing happens":                {"write", goCacheStamp, func(*cacheLab) error { return nil }, "", whole + "3.0 GiB before, 0.0 GiB after, 3 file(s) removed in 0 s\n", "00"},
		"a gate while it lists":          {"list", "/00", push, "ab/old-d", first + gate, "01"},
		"the limit while it lists":       {"list", "/00", late(goCacheLimit), "ab/old-d", first + limit, "01"},
		"just in time while it lists":    {"list", "/00", late(goCacheLimit - 1), "", whole + "3.0 GiB before, 0.0 GiB after, 3 file(s) removed in 59 s\n", "00"},
		"the limit while it removes":     {"remove", "/00/old-a", late(goCacheLimit), "ab/old-d", first + limit, "01"},
		"just in time while removing":    {"remove", "/00/old-a", late(goCacheLimit - 1), "", whole + "3.0 GiB before, 0.0 GiB after, 3 file(s) removed in 59 s\n", "00"},
		"a gate while it removes":        {"remove", "/00/old-a", push, "ab/old-d", first + gate, "01"},
		"a gate in the middle":           {"list", "/ab", push, "", "172 of its 256 directories done, from 00 on: they held 3.0 GiB before, 0.0 GiB after, 3 file(s) removed in " + gate, "ac"},
		"a gate before the first one":    {"write", goCacheStamp, push, all, none + gate, "00"},
		"the limit before the first one": {"lstat", "/trim.txt", late(goCacheLimit), all, none + limit, "00"},
		"an entry is used":               {"remove", "/00/old-a", func(l *cacheLab) error { l.file("00/old-d", gib, 0); return nil }, "00/old-d", whole + "3.0 GiB before, 1.0 GiB after, 2 file(s) removed in 0 s\n", "00"},
		"an entry becomes a directory":   {"remove", "/00/old-a", swapped, "00/old-d", whole + "3.0 GiB before, 1.0 GiB after, 2 file(s) removed in 0 s\n", "00"},
		"an entry goes":                  {"remove", "/00/old-a", func(l *cacheLab) error { return os.Remove(l.cache + "/00/old-d") }, "", whole + "3.0 GiB before, 0.0 GiB after, 2 file(s) removed in 0 s\n", "00"},
		"an entry goes while listed":     {"lstat", "/00/old-d", func(l *cacheLab) error { return os.Remove(l.cache + "/00/old-d") }, "", whole + "2.0 GiB before, 0.0 GiB after, 2 file(s) removed in 0 s\n", "00"},
		"a directory goes":               {"list", "/ab", func(l *cacheLab) error { return os.RemoveAll(l.cache + "/ab") }, "", whole + "2.0 GiB before, 0.0 GiB after, 2 file(s) removed in 0 s\n", "00"},
		"a listing fails":                {"list", "/00", refused, "00/old-a 00/old-d", whole + "1.0 GiB before, 0.0 GiB after, 1 file(s) removed in 0 s; 1 could not be read or removed, the first: refused\n", "00"},
		"a directory cannot be read":     {"lstat", "/ab", refused, "ab/old-d", whole + "2.0 GiB before, 0.0 GiB after, 2 file(s) removed in 0 s; 1 could not be read or removed, the first: refused\n", "00"},
		"an entry cannot be read":        {"lstat", "/00/old-d", refused, "00/old-d", whole + "2.0 GiB before, 0.0 GiB after, 2 file(s) removed in 0 s; 1 could not be read or removed, the first: refused\n", "00"},
		"an entry cannot be removed":     {"remove", "/00/old-d", refused, "00/old-d", whole + "3.0 GiB before, 1.0 GiB after, 2 file(s) removed in 0 s; 1 could not be read or removed, the first: refused\n", "00"},
		"an entry cannot be read again":  {"remove", "/00/old-a", func(l *cacheLab) error { l.later = failing("lstat", "/00/old-d"); return nil }, "00/old-d", whole + "3.0 GiB before, 1.0 GiB after, 2 file(s) removed in 0 s; 1 could not be read or removed, the first: refused\n", "00"},
		"two different faults":           {"lstat", "/00/old-d", func(l *cacheLab) error { l.later = failing("list", "/ab"); return errors.New("refused before") }, "00/old-d ab/old-d", whole + "1.0 GiB before, 0.0 GiB after, 1 file(s) removed in 0 s; 2 could not be read or removed, the first: refused before\n", "00"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newCacheLab(t)
			for _, path := range strings.Fields(all) {
				l.file(path, gib, 30*time.Hour)
			}
			met := false
			l.asked(func(call, path string) error {
				if got := l.stamped(); call == "remove" && got != begun+"00\n" {
					t.Errorf("before %s is removed the stamp holds %q", path, got)
				}
				if l.later != nil {
					return l.later(call, path)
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
			if got := strings.Join(stay, " "); !met || got != c.stay || !strings.Contains(said, ": "+c.said) || strings.Count(said, "\n") != 1 {
				t.Errorf("met %v, stay %q, want %q; said %q, want %q", met, got, c.stay, said, c.said)
			}
			at := begun
			if strings.HasSuffix(c.said, limit) {
				at = shifted
			}
			if got := l.stamped(); got != at+c.next+"\n" {
				t.Errorf("the stamp holds %q, want %q", got, at+c.next+"\n")
			}
		})
	}
}

// stamped is what the stamp holds, "" when there is none.
func (l *cacheLab) stamped() string {
	b, err := os.ReadFile(l.stamp)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		l.Error(err)
	}
	return string(b)
}

func (l *cacheLab) setStamp(text string) {
	l.must(os.MkdirAll(filepath.Dir(l.stamp), 0o755))
	l.must(os.WriteFile(l.stamp, []byte(text), 0o644))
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

// A cache that takes longer to look through than one trim may last: a second for each look at an entry, in 256 directories. Each trim
// clears the directories it reaches, and the next one, due goCacheRetry after it ended, goes on from there until one comes round.
func TestGoCacheTooLargeForOneTrim(t *testing.T) {
	t.Parallel()
	l := newCacheLab(t)
	for n := range 256 {
		l.file(fmt.Sprintf("%02x/old-a", n), 0, 30*time.Hour)
	}
	l.asked(func(call, path string) error {
		if call == "lstat" && strings.HasSuffix(path, "-a") {
			l.c.Advance(time.Second)
		}
		return nil
	})
	// Two looks at each entry, so 30 directories in 60 seconds. The ninth trim has 16 left, and passes over the empty ones to its begin.
	for trim, place := range []string{"1e", "3c", "5a", "78", "96", "b4", "d2", "f0", "f0"} {
		begun := l.w.Now()
		said := l.trim()
		end := l.w.Now()
		for n := range 256 {
			if there := l.there(fmt.Sprintf("%02x/old-a", n)); there != (n >= 30*(trim+1)) {
				t.Fatalf("trim %d: the entry in %02x is there: %v; said %q", trim+1, n, there, said)
			}
		}
		last := trim == 8
		line, stampAt := "30 file(s) removed in 60 s", end.Add(goCacheRetry-goCacheEvery)
		if last {
			line, stampAt = "16 file(s) removed in 32 s", begun
		}
		if !strings.Contains(said, line) {
			t.Fatalf("trim %d: said %q, want %q in it", trim+1, said, line)
		}
		if got, want := l.stamped(), fmt.Sprintf("%d %s\n", stampAt.Unix(), place); got != want {
			t.Fatalf("trim %d: the stamp holds %q, want %q; said %q", trim+1, got, want, said)
		}
		if again := l.trim(); again != "" {
			t.Fatalf("trim %d: the next run at once trims again: %q", trim+1, again)
		}
		stamp := []byte(l.stamped())
		if last { // the walk was complete: the hour
			l.c.Advance(goCacheRetry)
			if again := l.trim(); again != "" {
				t.Fatalf("a run %v after a complete walk trims again: %q", goCacheRetry, again)
			}
			for at, want := range map[time.Time]bool{begun.Add(goCacheEvery - time.Second): false, begun.Add(goCacheEvery): true} {
				if due, _, err := goCacheDue(stamp, at); err != nil || due != want {
					t.Errorf("after a complete walk, %v after its begin: due %v, %v; want %v", at.Sub(begun), due, err, want)
				}
			}
			break
		}
		if trim == 0 {
			// goCacheDue is unchanged and is what a tree of the previous release runs on this stamp; it reads it due after 10 minutes
			// and not before.
			if due, _, err := goCacheDue(stamp, end.Add(9*time.Minute+59*time.Second)); err != nil || due {
				t.Errorf("9 m 59 s after a stop at the limit: due %v, %v", due, err)
			}
			if due, from, err := goCacheDue(stamp, end.Add(goCacheRetry)); err != nil || !due || from != 0x1e {
				t.Errorf("%v after a stop at the limit: due %v from %x, %v; want it due from 1e", goCacheRetry, due, from, err)
			}
		}
		l.c.Advance(goCacheRetry - time.Second)
		if again := l.trim(); again != "" {
			t.Fatalf("trim %d: a run %v after it trims again: %q", trim+1, goCacheRetry-time.Second, again)
		}
		l.c.Advance(time.Second)
	}
}

// Where a trim begins and where it stops, with an old entry in fd, fe, ff, 00 and 01.
func TestGoCacheGoesRound(t *testing.T) {
	t.Parallel()
	const all = "fd/old-a fe/old-a ff/old-a 00/old-a 01/old-a"
	for name, c := range map[string]struct {
		stamp   string // before the trim
		last    string // the limit is reached while this directory is listed
		write   int    // this write of the stamp fails
		stay    string
		said    string
		stamps  string // the place in the stamp after it
		atLimit bool   // the trim stops at its limit
	}{
		"no stamp":                    {"", "", 0, "", "256 of its 256 directories done, from 00 on: they held 0.0 GiB before, 0.0 GiB after, 5 file(s) removed in 0 s\n", "00", false},
		"stopped after the first":     {"1 00\n", "00", 0, "fd/old-a fe/old-a ff/old-a 01/old-a", "1 of its 256 directories done, from 00 on: ", "01", true},
		"a place in the middle":       {"1 fe\n", "", 0, "", "256 of its 256 directories done, from fe on: they held 0.0 GiB before, 0.0 GiB after, 5 file(s) removed in 0 s\n", "fe", false},
		"past ff":                     {"1 fe\n", "00", 0, "fd/old-a 01/old-a", "3 of its 256 directories done, from fe on: ", "01", true},
		"up to ff":                    {"1 fe\n", "ff", 0, "fd/old-a 00/old-a 01/old-a", "2 of its 256 directories done, from fe on: ", "00", true},
		"all but the last":            {"1 fe\n", "fc", 0, "fd/old-a", "255 of its 256 directories done, from fe on: ", "fd", true},
		"the limit in the last one":   {"1 fe\n", "fd", 0, "", "256 of its 256 directories done, from fe on: they held 0.0 GiB before, 0.0 GiB after, 5 file(s) removed in 60 s\n", "fe", false},
		"the place cannot be written": {"1 fe\n", "00", 2, "fd/old-a 01/old-a", "the trim has reached its limit of 60 s; the next trim begins at fe again: ", "fe", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newCacheLab(t)
			for _, path := range strings.Fields(all) {
				l.file(path, 0, 30*time.Hour)
			}
			l.file("fc/used-a", 0, 0)
			if c.stamp != "" {
				l.setStamp(c.stamp)
			}
			writes := 0
			l.asked(func(call, path string) error {
				if call == "list" && path == l.cache+"/"+c.last {
					l.c.Advance(goCacheLimit)
				}
				if call == "write" && path == l.stamp {
					if writes++; writes == c.write {
						return errors.New("refused")
					}
				}
				return nil
			})
			said := l.trim()
			var stay []string
			for _, path := range strings.Fields(all) {
				if l.there(path) {
					stay = append(stay, path)
				}
			}
			if got := strings.Join(stay, " "); got != c.stay || !strings.Contains(said, c.said) || strings.Count(said, "\n") != 1 || strings.Contains(said, "cannot be written: refused") != (c.write > 0) {
				t.Errorf("stay %q, want %q; said %q, want %q", got, c.stay, said, c.said)
			}
			at := basetest.Start.Unix()
			if c.atLimit && c.write != 2 { // stopped at the limit, and the place was written
				at += int64(goCacheLimit/time.Second + goCacheRetry/time.Second - goCacheEvery/time.Second)
			}
			if got, want := l.stamped(), fmt.Sprintf("%d %s\n", at, c.stamps); got != want || writes != 2 {
				t.Errorf("the stamp holds %q after %d writes, want %q after 2", got, writes, want)
			}
		})
	}
}

// Each directory has its own share, 240 MiB, however little the others hold. What can be in use stays above it.
func TestGoCacheShare(t *testing.T) {
	t.Parallel()
	const mib = gib / 1024
	type file struct {
		path string
		size int64
		age  time.Duration
	}
	for name, c := range map[string]struct {
		files []file
		gate  bool   // begins while ab is listed
		keep  string // its removal is refused
		gone  string
		said  string
	}{
		"one full directory, one at its share": {[]file{
			{"ab/10h-d", 200 * mib, 10 * time.Hour}, {"ab/5h-d", 200 * mib, 5 * time.Hour}, {"ab/4h-d", 200 * mib, 4 * time.Hour}, {"cd/10h-d", 240 * mib, 10 * time.Hour},
		}, false, "", "ab/10h-d ab/5h-d", "they held 0.8 GiB before, 0.4 GiB after, 3 file(s) removed in 0 s\n"},
		"all recent":                 {[]file{{"ab/1h-d", gib, time.Hour}, {"ab/2h-d", gib, 2 * time.Hour}}, false, "", "", "they held 2.0 GiB before, 2.0 GiB after, 1 file(s) removed in 0 s\n"},
		"above the cap":              {[]file{{"ab/used-d", 61 * gib, time.Hour}, {"cd/20h-d", 200 * mib, 20 * time.Hour}}, false, "", "", "they held 61.2 GiB before, 61.2 GiB after, 1 file(s) removed in 0 s; still above 60.0 GiB: what a directory holds above its share can have been used in the last 2 h\n"},
		"above the cap before it":    {[]file{{"ab/10h-d", 61 * gib, 10 * time.Hour}}, false, "", "ab/10h-d", "they held 61.0 GiB before, 0.0 GiB after, 2 file(s) removed in 0 s\n"},
		"above the cap by a fault":   {[]file{{"ab/10h-d", 61 * gib, 10 * time.Hour}}, false, "ab/10h-d", "", "they held 61.0 GiB before, 61.0 GiB after, 1 file(s) removed in 0 s; 1 could not be read or removed, the first: refused\n"},
		"above the cap, but stopped": {[]file{{"ab/used-d", 61 * gib, time.Hour}}, true, "", "", "172 of its 256 directories done, from 00 on: they held 61.0 GiB before, 61.0 GiB after, 1 file(s) removed in 0 s; stopped before the end: a push gate runs (pid " + itoa(goTestGate) + ")\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newCacheLab(t)
			for _, f := range c.files {
				l.file(f.path, f.size, f.age)
			}
			l.asked(func(call, path string) error {
				if c.gate && call == "list" && strings.HasSuffix(path, "/ab") {
					l.gate(true)
				}
				if c.keep != "" && call == "remove" && strings.HasSuffix(path, "/"+c.keep) {
					return errors.New("refused")
				}
				return nil
			})
			said := l.trim()
			var gone []string
			for _, f := range c.files {
				if !l.there(f.path) {
					gone = append(gone, f.path)
				}
			}
			if got := strings.Join(gone, " "); got != c.gone || !strings.HasSuffix(said, c.said) {
				t.Errorf("gone %q, want %q; said %q, want %q", got, c.gone, said, c.said)
			}
		})
	}
}
