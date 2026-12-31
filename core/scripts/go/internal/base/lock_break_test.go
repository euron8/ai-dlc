package base

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"
)

// Who asks for the lock: each is a running process to every other.
const (
	brokenFirst   = 100001 // held up while it takes the lock
	brokenBreaker = 100002
	brokenThird   = 100003
)

// brokenLock is one lock and who was told that they hold it.
type brokenLock struct {
	t   *testing.T
	dir string
	in  map[int]func()
}

func newBrokenLock(t *testing.T) *brokenLock {
	oldFill, oldLook, oldTook, oldGone := lockFillPause, lockBreakPause, lockTookPause, lockGonePause
	t.Cleanup(func() {
		lockFillPause, lockBreakPause, lockTookPause, lockGonePause = oldFill, oldLook, oldTook, oldGone
	})
	return &brokenLock{t: t, dir: filepath.Join(t.TempDir(), "the.lock"), in: map[int]func(){}}
}

func (l *brokenLock) take(pid int) {
	alive := func(p int) (time.Time, bool) { return time.Time{}, p > 100000 }
	unlock, err := OSLockExits(pid, alive, NewExits())(LockSpec{Dir: l.dir})
	if err == nil {
		l.in[pid] = unlock
	}
}

func (l *brokenLock) release(pid int) {
	if unlock := l.in[pid]; unlock != nil {
		delete(l.in, pid)
		unlock()
	}
}

func (l *brokenLock) named() int { return readHolder(l.dir).pid }

// want fails unless pid alone was told that it holds the lock, and the lock names it; 0 is nobody, and no lock.
func (l *brokenLock) want(when string, pid int) {
	l.t.Helper()
	holders := len(l.in)
	switch {
	case pid == 0 && (holders != 0 || readHolder(l.dir).exists):
		l.t.Errorf("%s: %d holders, and the lock names %d (there: %v); want none", when, holders, l.named(), readHolder(l.dir).exists)
	case pid != 0 && (holders != 1 || l.in[pid] == nil || l.named() != pid):
		l.t.Errorf("%s: %d holders, pid %d among them: %v, and the lock names %d", when, holders, pid, l.in[pid] != nil, l.named())
	}
}

func (l *brokenLock) wantNothingBeside(when string) {
	l.t.Helper()
	for _, n := range listNames(l.t, filepath.Dir(l.dir)) {
		if n != filepath.Base(l.dir) {
			l.t.Errorf("%s: left beside the lock: %q", when, n)
		}
	}
}

// keepYoung makes a lock young however long the test is held up.
func keepYoung(path string) {
	ahead := time.Now().Add(time.Hour)
	os.Chtimes(path, ahead, ahead)
}

func makeOld(path string) {
	past := time.Now().Add(-2 * lockNoPidGrace)
	os.Chtimes(path, past, past)
}

// A program that stands still at any point before the lock has its name holds nothing: the name is not there, or
// it names a holder. So a breaker of any release has no lock without a pid to judge. Another takes the lock
// meanwhile, and the one that was held up is refused when it goes on.
func TestLockHeldUpBeforeItHasItsName(t *testing.T) {
	const steps = 3
	for at := 0; at <= steps; at++ { // 0: nobody comes
		l := newBrokenLock(t)
		seen := 0
		lockFillPause = func(made string) {
			if seen++; seen > steps {
				return // the other one's take
			}
			if h := readHolder(l.dir); h.exists && h.pid == 0 {
				t.Errorf("step %d: the lock stands without a pid", seen)
			}
			if st, err := os.Stat(made); err != nil || !st.IsDir() || !IsTempName(filepath.Base(made)) || filepath.Dir(made) != filepath.Dir(l.dir) {
				t.Errorf("step %d: the lock is filled in %q (%v)", seen, made, err)
			}
			if seen == at {
				makeOld(made)
				step := seen
				seen = steps
				l.take(brokenBreaker)
				l.want("taken while the first is held up at step "+strconv.Itoa(step), brokenBreaker)
			}
		}
		l.take(brokenFirst)
		who := brokenFirst
		if at > 0 {
			who = brokenBreaker
		}
		if seen < steps {
			t.Fatalf("held up at %d: %d steps were seen", at, seen)
		}
		l.want("held up at step "+strconv.Itoa(at), who)
		l.wantNothingBeside("held up at step " + strconv.Itoa(at))
		l.release(who)
		l.want("released", 0)
	}
}

// A program of an older release makes the lock's directory under its own name and writes its pid there later. It
// is held up between the two, counts as gone, and goes on when a breaker has looked for the last time.
func TestLockOfAnOlderHolderThatGoesOn(t *testing.T) {
	for _, c := range []struct {
		meanwhile string
		then      func(l *brokenLock)
		want      int
	}{
		{"nothing", func(*brokenLock) {}, brokenFirst},
		{"a third asks", func(l *brokenLock) { l.take(brokenThird) }, brokenFirst},
		{"it releases", func(l *brokenLock) { l.release(brokenFirst) }, 0},
	} {
		t.Run(c.meanwhile, func(t *testing.T) {
			l := newBrokenLock(t)
			must(t, os.Mkdir(l.dir, 0o755))
			makeOld(l.dir)
			went, taken := false, false
			lockBreakPause = func() {
				if went {
					return
				}
				went = true
				must(t, os.WriteFile(filepath.Join(l.dir, lockPidFile), []byte(strconv.Itoa(brokenFirst)+"\n"), 0o644))
				l.in[brokenFirst] = func() { os.RemoveAll(l.dir) }
			}
			lockTookPause = func() { taken = true; c.then(l) } // the lock's name is free
			l.take(brokenBreaker)
			if !went || taken {
				t.Fatalf("the holder went on: %v; its lock was renamed away: %v", went, taken)
			}
			c.then(l)
			l.want("end", c.want)
			l.wantNothingBeside("end")
		})
	}
}

// A lock that was left behind is taken: its holder is gone, or it has no pid, or its pid file is empty. What a
// program that was killed while it filled the same lock left beside it is no hindrance, and stays.
func TestLockLeftBehindIsTaken(t *testing.T) {
	for _, c := range []struct {
		left string
		pid  int
		file bool
	}{{"a dead holder", 99, false}, {"no pid", 0, false}, {"an empty pid file", 0, true}} {
		l := newBrokenLock(t)
		plantLock(t, l.dir, c.pid)
		if c.file {
			must(t, os.WriteFile(filepath.Join(l.dir, lockPidFile), nil, 0o644))
		}
		if c.pid == 0 {
			keepYoung(l.dir)
			l.take(brokenThird)
			if len(l.in) != 0 {
				t.Errorf("%s: a young one was taken", c.left)
			}
		}
		makeOld(l.dir)
		half := l.dir + TempMark + "-new.1"
		plantLock(t, half, 99)
		l.take(brokenBreaker)
		l.want(c.left, brokenBreaker)
		if err := os.Remove(filepath.Join(half, lockPidFile)); err != nil {
			t.Errorf("%s: what was left half filled: %v", c.left, err)
		}
		must(t, os.Remove(half))
		l.wantNothingBeside(c.left)
	}
}

// A program whose lock was taken from it by hand, and taken by another since, releases nothing of the other's.
func TestLockReleaseLeavesAnothersLock(t *testing.T) {
	l := newBrokenLock(t)
	l.take(brokenFirst)
	l.want("a free lock", brokenFirst)
	must(t, os.RemoveAll(l.dir))
	first := l.in[brokenFirst]
	delete(l.in, brokenFirst)
	l.take(brokenBreaker)
	first()
	l.want("after the first's release", brokenBreaker)
	lockFillPause = func(string) { t.Error("a lock was filled for one that has only to wait") }
	l.take(brokenThird)
	l.want("a third asked", brokenBreaker)
	l.release(brokenBreaker)
	l.want("after its own release", 0)
}

// A release that stands still has already given up the name, so no breaker of any release finds the lock without a pid:
// another takes it, and keeps it when the release goes on.
func TestLockReleaseHeldUp(t *testing.T) {
	l := newBrokenLock(t)
	l.take(brokenFirst)
	held := 0
	lockGonePause = func() {
		if held++; held > 1 {
			return // the other one's release
		}
		if readHolder(l.dir).exists {
			t.Error("the lock still has its name while its files are removed")
		}
		names := listNames(t, filepath.Dir(l.dir))
		if len(names) != 1 || !IsTempName(names[0]) || readHolder(filepath.Join(filepath.Dir(l.dir), names[0])).pid != brokenFirst {
			t.Errorf("a release stands beside: %q", names)
		}
		l.take(brokenBreaker)
	}
	l.release(brokenFirst)
	if held != 1 {
		t.Fatalf("the release was held up %d times", held)
	}
	l.want("after the first's release went on", brokenBreaker)
	l.wantNothingBeside("after the first's release went on")
	l.release(brokenBreaker)
	l.want("after the other's", 0)
}

// A lock of an older holder that has not written its pid yet is not this process's to remove.
func TestLockReleaseLeavesOneWithNoPid(t *testing.T) {
	l := newBrokenLock(t)
	l.take(brokenFirst)
	must(t, os.RemoveAll(l.dir))
	must(t, os.Mkdir(l.dir, 0o755))
	l.release(brokenFirst)
	if !readHolder(l.dir).exists {
		t.Error("the release removed a lock that another had just made")
	}
}

// A pid file that this process may not read is another user's, who took the lock after a hand removed it.
func TestLockReleaseLeavesOneItMayNotRead(t *testing.T) {
	l := newBrokenLock(t)
	l.take(brokenFirst)
	must(t, os.RemoveAll(l.dir))
	plantLock(t, l.dir, 4242)
	must(t, os.Chmod(filepath.Join(l.dir, lockPidFile), 0))
	l.release(brokenFirst)
	if !readHolder(l.dir).exists {
		t.Error("the release removed another user's lock")
	}
}

// A holder that cannot read its own pid file any more releases its lock all the same. A directory in the file's place
// makes that read fail.
func TestLockReleaseWithAPidThatCannotBeRead(t *testing.T) {
	l := newBrokenLock(t)
	l.take(brokenFirst)
	at := filepath.Join(l.dir, lockPidFile)
	must(t, os.Remove(at))
	must(t, os.Mkdir(at, 0o755))
	l.release(brokenFirst)
	l.want("after the release", 0)
	l.wantNothingBeside("after the release")
}

// A release whose rename was done, and is answered with an error, leaves the lock that another has made since; one
// whose rename was refused still removes its own.
func TestLockReleaseWhoseRenameFails(t *testing.T) {
	real := renameAway
	t.Cleanup(func() { renameAway = real })
	l := newBrokenLock(t)
	l.take(brokenFirst)
	renameAway = func(from, to string) error {
		must(t, real(from, to))
		l.take(brokenBreaker)
		return syscall.EIO
	}
	l.release(brokenFirst)
	l.want("a rename that was done", brokenBreaker)
	l.wantNothingBeside("a rename that was done")
	// Refused, and with a directory of an earlier release still under the temporary name.
	renameAway = func(_, to string) error { plantLock(t, to, brokenBreaker); return syscall.ENOTEMPTY }
	l.release(brokenBreaker)
	l.want("a rename that was refused", 0)
}

// Who holds a lock can be read by every user, whatever the umask of the process that took it.
func TestLockIsReadableUnderAnyUmask(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	l := newBrokenLock(t)
	l.take(brokenFirst)
	for name, want := range map[string]os.FileMode{"": 0o755, lockPidFile: 0o644, lockStartFile: 0o644} {
		if st, err := os.Stat(filepath.Join(l.dir, name)); err != nil || st.Mode().Perm() != want {
			t.Errorf("%q of the lock: %v (%v), want %v", name, st.Mode(), err, want)
		}
	}
}

// nameLock never takes a name that is there. The rename that never replaces is refused in turn, as a volume or a
// system without it does, and a plain one goes in its place: that one takes an empty directory's name.
func TestNameLock(t *testing.T) {
	real := renameNew
	t.Cleanup(func() { renameNew = real })
	refusing := func(e error) func(string, string) error { return func(string, string) error { return e } }
	for _, by := range []struct {
		name     string
		rename   func(string, string) error
		replaces bool // an empty directory
		fails    error
	}{
		{"the system's", real, false, nil},
		{"ENOTSUP", refusing(syscall.ENOTSUP), true, nil},
		{"EINVAL", refusing(syscall.EINVAL), true, nil},
		{"ENOSYS", refusing(syscall.ENOSYS), true, nil},
		{"EACCES", refusing(syscall.EACCES), false, syscall.EACCES}, // no word on the call itself
	} {
		calls := 0
		renameNew = func(from, to string) error { calls++; return by.rename(from, to) }
		for _, c := range []struct {
			there string
			make  func(to string)
			taken bool
		}{
			{"nothing", func(string) {}, false},
			{"a whole lock", func(to string) { plantLock(t, to, 4242) }, true},
			{"a file", func(to string) { must(t, os.WriteFile(to, nil, 0o644)) }, true},
			{"an empty directory", func(to string) { must(t, os.Mkdir(to, 0o755)) }, !by.replaces},
		} {
			dir := t.TempDir()
			from, to := filepath.Join(dir, "from"), filepath.Join(dir, "to")
			plantLock(t, from, 7)
			c.make(to)
			calls = 0
			err := nameLock(from, to)
			var want error
			if by.fails != nil {
				want = by.fails
			} else if c.taken {
				want = fs.ErrExist
			}
			if calls != 1 || (want == nil) != (err == nil) || !errors.Is(err, want) {
				t.Errorf("%s, over %s: %v, want %v (%d calls)", by.name, c.there, err, want, calls)
			}
			if moved := readHolder(to).pid == 7; moved != (want == nil) || readHolder(from).exists == moved {
				t.Errorf("%s, over %s: moved: %v", by.name, c.there, moved)
			}
		}
	}

	// A call that a signal cut short is made again.
	cut := 0
	renameNew = func(from, to string) error {
		if cut++; cut < 3 {
			return syscall.EINTR
		}
		return real(from, to)
	}
	from := filepath.Join(t.TempDir(), "from")
	plantLock(t, from, 7)
	if err := nameLock(from, from+".to"); err != nil || cut != 3 {
		t.Errorf("a rename that was cut short: %v after %d calls", err, cut)
	}

	// A rename that was done and is answered with an error was done; one that was not is refused, though the name
	// holds a lock of the same process.
	for _, e := range []error{syscall.EINTR, syscall.EIO, syscall.EEXIST} {
		renameNew = func(from, to string) error {
			if err := real(from, to); err != nil {
				return err
			}
			return e
		}
		l := newBrokenLock(t)
		l.take(brokenFirst)
		l.want("a rename that was done and answered "+e.Error(), brokenFirst)
		l.wantNothingBeside("a rename that was done and answered " + e.Error())
		l.release(brokenFirst)
		l.want("after its release", 0)
	}
	renameNew = refusing(syscall.EEXIST)
	from = filepath.Join(t.TempDir(), "from")
	plantLock(t, from, 7)
	plantLock(t, from+".to", 7)
	if err := nameLock(from, from+".to"); !errors.Is(err, fs.ErrExist) {
		t.Errorf("a name taken by a lock that names the same process: %v", err)
	}

	// The whole take over the plain rename: it takes a free lock, waits on a held one, and breaks a dead one.
	renameNew = refusing(syscall.ENOTSUP)
	l := newBrokenLock(t)
	plantLock(t, l.dir, 99)
	l.take(brokenFirst)
	l.take(brokenThird)
	l.want("by the plain rename", brokenFirst)
	l.wantNothingBeside("by the plain rename")
}

// An older program makes the name after the look and before the rename: it keeps it.
func TestLockNameTakenWhileItIsFilled(t *testing.T) {
	l := newBrokenLock(t)
	made := false
	lockFillPause = func(string) {
		if !made {
			made = true
			must(t, os.Mkdir(l.dir, 0o755))
			keepYoung(l.dir)
		}
	}
	l.take(brokenBreaker)
	if !made || len(l.in) != 0 {
		t.Fatalf("the name was made: %v; taken from the one that made it: %v", made, l.in[brokenBreaker] != nil)
	}
	l.wantNothingBeside("refused")
}

// lookAs replaces the look at a lock's name until the test ends.
func lookAs(t *testing.T, look func(string) (os.FileInfo, error)) {
	old := lockLook
	t.Cleanup(func() { lockLook = old })
	lockLook = look
}

// A holder whose own pid file it may not read any more releases its lock: the name is still the directory it made.
// TestLockReleaseLeavesOneItMayNotRead is its neighbour, where the name is another directory.
func TestLockReleaseWithItsOwnPidNotToBeRead(t *testing.T) {
	l := newBrokenLock(t)
	l.take(brokenFirst)
	l.want("a free lock", brokenFirst)
	must(t, os.Chmod(filepath.Join(l.dir, lockPidFile), 0))
	l.release(brokenFirst)
	l.want("after the release", 0)
	l.wantNothingBeside("after the release")
}

// A release in a directory that was closed since the take leaves no pid under the name: with mode 0 neither the pid
// nor the name can be looked at, and with mode 0555 only the rename and the rmdir are refused. The empty directory
// that stays is broken once it is old.
func TestLockReleaseInAClosedDirectory(t *testing.T) {
	for _, mode := range []os.FileMode{0, 0o555} {
		l := newBrokenLock(t)
		parent := filepath.Dir(l.dir)
		l.take(brokenFirst)
		l.want("a free lock", brokenFirst)
		t.Cleanup(func() { os.Chmod(parent, 0o755) })
		must(t, os.Chmod(parent, mode))
		l.release(brokenFirst)
		must(t, os.Chmod(parent, 0o755))
		if h := readHolder(l.dir); !h.exists || h.pid != 0 {
			t.Errorf("mode %o: the lock is there: %v, and names %d; want an empty directory", mode, h.exists, h.pid)
		}
		if names := listNames(t, l.dir); len(names) != 0 {
			t.Errorf("mode %o: left in the lock: %q", mode, names)
		}
		l.wantNothingBeside("released in a closed directory")
		makeOld(l.dir)
		l.take(brokenBreaker)
		l.want("the next take", brokenBreaker)
		l.release(brokenBreaker)
	}
}

// A take whose rename was done and answered with an error, and whose look then fails, is refused and leaves no lock.
func TestLockTakeWhoseLookFails(t *testing.T) {
	real := renameNew
	t.Cleanup(func() { renameNew = real })
	l := newBrokenLock(t)
	renamed, looked := 0, 0
	renameNew = func(from, to string) error {
		renamed++
		must(t, real(from, to))
		return syscall.EIO
	}
	lookAs(t, func(string) (os.FileInfo, error) { looked++; return nil, syscall.EIO })
	l.take(brokenFirst)
	l.want("a take that was refused", 0)
	l.wantNothingBeside("a take that was refused")
	if renamed != 1 || looked == 0 {
		t.Errorf("renamed %d times, looked %d times", renamed, looked)
	}
}

// A take that is refused because another has made the name removes nothing of the other's: not the empty directory
// of an older release's holder, and not a plain file.
func TestLockRefusedTakeLeavesWhatHasTheName(t *testing.T) {
	for _, c := range []struct {
		what string
		make func(at string) error
	}{
		{"an empty directory", func(at string) error { return os.Mkdir(at, 0o755) }},
		{"a plain file", func(at string) error { return os.WriteFile(at, nil, 0o644) }},
	} {
		l := newBrokenLock(t)
		var was os.FileInfo
		lockFillPause = func(string) {
			if was != nil {
				return
			}
			must(t, c.make(l.dir))
			keepYoung(l.dir)
			st, err := os.Lstat(l.dir)
			must(t, err)
			was = st
		}
		l.take(brokenBreaker)
		if was == nil || len(l.in) != 0 || !isDir(was, l.dir) {
			t.Errorf("%s: made: %v; taken: %v; still there: %v", c.what, was != nil, len(l.in) != 0, was != nil && isDir(was, l.dir))
		}
		l.wantNothingBeside(c.what)
	}
}

// A release whose rename is refused, and whose look fails, removes its lock all the same.
func TestLockReleaseRefusedWhoseLookFails(t *testing.T) {
	real := renameAway
	t.Cleanup(func() { renameAway = real })
	l := newBrokenLock(t)
	l.take(brokenFirst)
	l.want("a free lock", brokenFirst)
	refused := 0
	renameAway = func(string, string) error { refused++; return syscall.EACCES }
	lookAs(t, func(string) (os.FileInfo, error) { return nil, syscall.EIO })
	l.release(brokenFirst)
	l.want("after the release", 0)
	l.wantNothingBeside("after the release")
	if refused != 1 {
		t.Errorf("the rename was asked %d times", refused)
	}
}

// A release whose rename was done and answered with an error leaves what has the name since, though a look would
// still answer with the released directory: another's whole lock, or an older holder's empty directory.
func TestLockReleaseWhoseLookIsStale(t *testing.T) {
	real := renameAway
	t.Cleanup(func() { renameAway = real })
	for _, whole := range []bool{true, false} {
		l := newBrokenLock(t)
		l.take(brokenFirst)
		l.want("a free lock", brokenFirst)
		was, err := os.Lstat(l.dir)
		must(t, err)
		var others os.FileInfo
		renameAway = func(from, to string) error {
			renameAway = real // the other one's release
			must(t, real(from, to))
			if whole {
				l.take(brokenBreaker)
			} else {
				must(t, os.Mkdir(l.dir, 0o755))
			}
			st, err := os.Lstat(l.dir)
			must(t, err)
			others = st
			lookAs(t, func(string) (os.FileInfo, error) { return was, nil })
			return syscall.EIO
		}
		l.release(brokenFirst)
		lockLook = os.Lstat
		if others == nil || !isDir(others, l.dir) {
			t.Errorf("a whole lock: %v: the other's directory was not made, or is gone", whole)
		}
		if whole {
			l.want("after the first's release", brokenBreaker)
		} else if h := readHolder(l.dir); len(l.in) != 0 || h.pid != 0 {
			t.Errorf("an empty directory: %d holders, and it names %d", len(l.in), h.pid)
		}
		l.wantNothingBeside("after the first's release")
		l.release(brokenBreaker)
	}
}

// A release that may not read the pid, and whose look at the name fails, renames nothing by that name: its own lock
// is removed, and one that another made since is kept.
func TestLockReleaseThatMayNotReadOrLook(t *testing.T) {
	for _, anothers := range []bool{false, true} {
		l := newBrokenLock(t)
		l.take(brokenFirst)
		l.want("a free lock", brokenFirst)
		old := l.dir + TempMark + "-gone." + strconv.Itoa(brokenFirst) // left empty by an earlier release
		if !anothers {
			must(t, os.Mkdir(old, 0o755))
		}
		if anothers {
			must(t, os.RemoveAll(l.dir))
			plantLock(t, l.dir, 4242)
		}
		must(t, os.Chmod(filepath.Join(l.dir, lockPidFile), 0))
		was, err := os.Lstat(l.dir)
		must(t, err)
		looked := 0
		lookAs(t, func(string) (os.FileInfo, error) { looked++; return nil, syscall.EIO })
		l.release(brokenFirst)
		lockLook = os.Lstat
		if !anothers {
			l.want("its own lock", 0)
			if err := os.Remove(old); err != nil { // still there: it did not stand in for the name
				t.Error(err)
			}
		} else if names := listNames(t, filepath.Dir(l.dir)); len(names) != 1 || !isDir(was, l.dir) || len(listNames(t, l.dir)) != 1 {
			t.Errorf("another's lock: beside %q; still there: %v", names, isDir(was, l.dir))
		}
		l.wantNothingBeside("after the release")
		if looked == 0 {
			t.Errorf("another's: %v: the release did not look", anothers)
		}
	}
}

// A release whose rename was done and answered with an error, and whose temporary name then cannot be removed,
// leaves what another has put at the lock's name: an empty directory that a look shows to be another, and a plain
// file also where the look fails.
func TestLockReleaseLeftBesideAFile(t *testing.T) {
	real := renameAway
	t.Cleanup(func() { renameAway = real })
	for _, c := range []struct {
		what  string
		make  func(at string) error
		blind bool // the look fails
	}{
		{"an empty directory", func(at string) error { return os.Mkdir(at, 0o755) }, false},
		{"a plain file", func(at string) error { return os.WriteFile(at, nil, 0o644) }, true},
	} {
		l := newBrokenLock(t)
		l.take(brokenFirst)
		l.want("a free lock", brokenFirst)
		var others os.FileInfo
		renameAway = func(from, to string) error {
			must(t, real(from, to))
			must(t, os.WriteFile(filepath.Join(to, "more"), nil, 0o644))
			must(t, c.make(l.dir))
			st, err := os.Lstat(l.dir)
			must(t, err)
			others = st
			return syscall.EIO
		}
		if c.blind {
			lookAs(t, func(string) (os.FileInfo, error) { return nil, syscall.EIO })
		}
		l.release(brokenFirst)
		lockLook = os.Lstat
		if others == nil || !isDir(others, l.dir) {
			t.Errorf("%s: the rename ran: %v; what another made is gone", c.what, others != nil)
		}
		l.wantNothingBeside(c.what)
	}
}

// Another's lock whose pid file cannot be read, here a directory, is left.
func TestLockReleaseLeavesAnothersUnreadablePid(t *testing.T) {
	l := newBrokenLock(t)
	l.take(brokenFirst)
	l.want("a free lock", brokenFirst)
	must(t, os.RemoveAll(l.dir))
	must(t, os.MkdirAll(filepath.Join(l.dir, lockPidFile), 0o755))
	was, err := os.Lstat(l.dir)
	must(t, err)
	l.release(brokenFirst)
	if names := listNames(t, filepath.Dir(l.dir)); len(names) != 1 || !isDir(was, l.dir) {
		t.Errorf("beside %q; still there: %v", names, isDir(was, l.dir))
	}
}

// A release while a breaker has the lock renamed away removes its files all the same, so what the breaker puts
// back names nobody: also when a third program holds the name at the release, whose pid it can read or not.
func TestLockReleaseWhileABreakerHasIt(t *testing.T) {
	for _, c := range []struct {
		what          string
		third, hidden bool
	}{{"the name is free", false, false}, {"a third holds the name", true, false}, {"its pid cannot be read", true, true}} {
		l := newBrokenLock(t)
		plantLock(t, l.dir, 99)
		came, released := false, false
		lockBreakPause = func() {
			if came {
				return
			}
			came = true
			must(t, os.RemoveAll(l.dir)) // the dead holder's lock goes, and a live one takes the name
			l.take(brokenFirst)
			l.want(c.what+": taken after the breaker's second look", brokenFirst)
		}
		lockTookPause = func() {
			released = true
			if c.third {
				l.take(brokenThird)
				if l.in[brokenThird] == nil {
					t.Errorf("%s: the third did not take the free name", c.what)
				}
				if c.hidden {
					must(t, os.Chmod(filepath.Join(l.dir, lockPidFile), 0))
				}
			}
			l.release(brokenFirst)
			l.release(brokenThird)
			keepYoung(l.dir + TempMark + "-dead." + strconv.Itoa(brokenBreaker))
		}
		l.take(brokenBreaker)
		if h := readHolder(l.dir); len(l.in) != 0 || !h.exists || h.pid != 0 || len(listNames(t, l.dir)) != 0 {
			t.Errorf("%s: %d holders; what was put back: there: %v, names %d", c.what, len(l.in), h.exists, h.pid)
		}
		l.wantNothingBeside(c.what)
		if !came || !released {
			t.Errorf("%s: taken: %v; released while renamed away: %v", c.what, came, released)
		}
	}
}

// A lock that is still the released one's directory, with another pid written in it, is left as it is.
func TestLockReleaseLeavesItsOwnWithAnotherPid(t *testing.T) {
	l := newBrokenLock(t)
	l.take(brokenFirst)
	l.want("a free lock", brokenFirst)
	must(t, os.WriteFile(filepath.Join(l.dir, lockPidFile), []byte("4242\n"), 0o644))
	l.release(brokenFirst)
	if h := readHolder(l.dir); h.pid != 4242 || len(listNames(t, l.dir)) != 2 {
		t.Errorf("there: %v, names %d; want both files and pid 4242", h.exists, h.pid)
	}
	l.wantNothingBeside("left")
}
