package base

// This is the one file that touches the operating system. TestOnlyWorldTouchesOutside holds every other
// file under internal/ and cmd/ (tests and the test kit aside) to going through a World built here.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Main is the runner of a program that takes verbs: ai-dlc, ai-dlc-update, ai-dlc-release.
func Main() {
	w := RealWorld()
	os.Exit(RunProgram(w, filepath.Base(os.Args[0]), os.Args[1:]))
}

// MainFunc is the runner of a program that takes no verb: ai-dlc-hook, ai-dlc-push. It runs the function
// SetMain gave for the program; with none set it prints "not built" and exits 2.
func MainFunc(program string) {
	w := RealWorld()
	os.Exit(RunFunc(w, program, os.Args[1:]))
}

// RealWorld builds the World of this process. Root is "" when no root resolves; the runner refuses then.
func RealWorld() World {
	cwd, _ := os.Getwd()
	has := func(p string) (bool, bool) {
		st, err := os.Lstat(p)
		if err != nil {
			return false, false
		}
		if st.Mode()&os.ModeSymlink != 0 {
			if t, err := os.Stat(p); err == nil {
				return true, t.IsDir()
			}
			return true, false
		}
		return true, st.IsDir()
	}
	root := ResolveRoot(RootInputs{
		Override:   os.Getenv("AI_DLC_PROJECT_ROOT"),
		EntryDir:   os.Getenv("AI_DLC_ENTRY_DIR"),
		ProjectDir: os.Getenv("CLAUDE_PROJECT_DIR"),
		Cwd:        cwd,
		Has:        has,
	})
	w := World{
		Root:   root,
		Cwd:    cwd,
		Pid:    os.Getpid(),
		FS:     OSFS(cwd),
		Run:    OSRun(cwd),
		Env:    os.Getenv,
		Now:    time.Now,
		Sleep:  time.Sleep,
		Alive:  OSAlive,
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	}
	if root != "" {
		w.Layout = LayoutOf(root, has)
	}
	w.Lock = OSLock(w.Pid, w.Alive)
	return w
}

// OSFS is the real file system, with relative paths taken against cwd.
func OSFS(cwd string) FS { return osFS{cwd: cwd} }

type osFS struct{ cwd string }

func (f osFS) abs(p string) string { return Abs(f.cwd, p) }

func (f osFS) ReadFile(p string) ([]byte, error) { return os.ReadFile(f.abs(p)) }

func info(st os.FileInfo) Info {
	return Info{
		Size:    st.Size(),
		ModTime: st.ModTime(),
		IsDir:   st.IsDir(),
		IsLink:  st.Mode()&os.ModeSymlink != 0,
		Mode:    uint32(st.Mode().Perm()),
	}
}

func (f osFS) Stat(p string) (Info, error) {
	st, err := os.Stat(f.abs(p))
	if err != nil {
		return Info{}, err
	}
	return info(st), nil
}

func (f osFS) Lstat(p string) (Info, error) {
	st, err := os.Lstat(f.abs(p))
	if err != nil {
		return Info{}, err
	}
	return info(st), nil
}

func (f osFS) Readlink(p string) (string, error) { return os.Readlink(f.abs(p)) }

func (f osFS) ReadDir(p string) ([]string, error) {
	ents, err := os.ReadDir(f.abs(p))
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(ents))
	for _, e := range ents {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names, nil
}

// Glob answers in the caller's spelling: a relative pattern gives relative paths.
func (f osFS) Glob(pattern string) ([]string, error) {
	got, err := filepath.Glob(f.abs(pattern))
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(pattern) {
		for i, g := range got {
			if r, err := filepath.Rel(f.cwd, g); err == nil {
				got[i] = r
			}
		}
	}
	sort.Strings(got)
	return got, nil
}

// WriteFile writes a temporary file in the same directory and renames it into place, so a reader sees the
// old bytes or the new ones and never a part.
func (f osFS) WriteFile(p string, data []byte, mode uint32) error {
	p = f.abs(p)
	tmp, err := os.CreateTemp(filepath.Dir(p), "."+filepath.Base(p)+".tmp*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	if werr == nil {
		werr = tmp.Chmod(os.FileMode(mode))
	}
	cerr := tmp.Close()
	if werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Rename(name, p)
	}
	if werr != nil {
		os.Remove(name)
	}
	return werr
}

// Append makes one write call on a file opened for append, so rows from several processes never interleave.
func (f osFS) Append(p string, data []byte, mode uint32) error {
	fh, err := os.OpenFile(f.abs(p), os.O_WRONLY|os.O_APPEND|os.O_CREATE, os.FileMode(mode))
	if err != nil {
		return err
	}
	n, werr := fh.Write(data)
	if werr == nil && n != len(data) {
		werr = fmt.Errorf("append %s: wrote %d of %d bytes", p, n, len(data))
	}
	if cerr := fh.Close(); werr == nil {
		werr = cerr
	}
	return werr
}

func (f osFS) Remove(p string) error {
	err := os.Remove(f.abs(p))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func (f osFS) Mkdir(p string, mode uint32) error { return os.MkdirAll(f.abs(p), os.FileMode(mode)) }

func (f osFS) Rename(from, to string) error { return os.Rename(f.abs(from), f.abs(to)) }

// termGrace is how long a command's process group has between TERM and KILL once its Timeout passed.
const termGrace = 2 * time.Second

// OSRun starts real commands. A Cmd with an empty Dir runs in cwd; a relative Dir is taken against it.
func OSRun(cwd string) func(c Cmd) Out { return OSRunEnv(cwd, os.Environ) }

// OSRunEnv is OSRun with the environment commands start from given by environ instead of this process's own.
// The test kit uses it so that no command a test starts obeys a GIT_DIR the test binary inherited.
func OSRunEnv(cwd string, environ func() []string) func(c Cmd) Out {
	return func(c Cmd) Out {
		if len(c.Argv) == 0 {
			return Out{Exit: -1, Err: errors.New("no command")}
		}
		cmd := exec.Command(c.Argv[0], c.Argv[1:]...)
		cmd.Dir = cwd
		if c.Dir != "" {
			cmd.Dir = Abs(cwd, c.Dir)
		}
		cmd.Env = append(envWithout(environ(), c.Unset), c.Env...)
		cmd.Stdin = bytes.NewReader(c.Stdin)
		var out, errb bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errb
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		// A child that outlives the command and still holds its pipes must not hold Run: once the command
		// itself has ended, its output is read for this long and no longer.
		cmd.WaitDelay = termGrace
		if err := cmd.Start(); err != nil {
			return Out{Exit: -1, Err: err}
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		var werr error
		timedOut := false
		if c.Timeout > 0 {
			select {
			case werr = <-done:
			case <-time.After(c.Timeout):
				timedOut = true
				syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
				ended := false
				select {
				case werr = <-done:
					ended = true
				case <-time.After(termGrace):
				}
				// The group, not only the command: a child it left must not outlive the timeout.
				syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
				if !ended {
					werr = <-done
				}
			}
		} else {
			werr = <-done
		}
		res := Out{Stdout: out.Bytes(), Stderr: errb.Bytes()}
		if timedOut {
			res.Exit, res.Err = -1, ErrTimeout
			return res
		}
		var ee *exec.ExitError
		switch {
		case werr == nil:
		case errors.Is(werr, exec.ErrWaitDelay):
			// The command ended; something it left kept the pipes. Its own exit is the answer.
			res.Exit = cmd.ProcessState.ExitCode()
		case errors.As(werr, &ee):
			res.Exit = ee.ExitCode()
			if res.Exit < 0 { // ended by a signal
				res.Exit = 128
				if st, ok := ee.Sys().(syscall.WaitStatus); ok && st.Signaled() {
					res.Exit = 128 + int(st.Signal())
				}
			}
		default:
			res.Exit, res.Err = -1, werr
		}
		return res
	}
}

// OSAlive says whether a process exists and when it started. The start time is what tells a live holder
// from a later process that was given the same pid.
func OSAlive(pid int) (time.Time, bool) {
	if pid <= 0 {
		return time.Time{}, false
	}
	if err := syscall.Kill(pid, 0); err != nil && !errors.Is(err, syscall.EPERM) {
		return time.Time{}, false
	}
	cmd := exec.Command("ps", "-o", "lstart=", "-p", strconv.Itoa(pid))
	cmd.Env = append(os.Environ(), "LC_ALL=C", "TZ=UTC")
	out, err := cmd.Output()
	if err != nil {
		return time.Time{}, false // gone between the two looks
	}
	started, perr := time.Parse("Mon Jan _2 15:04:05 2006", strings.TrimSpace(string(out)))
	if perr != nil {
		return time.Time{}, true // alive; its start could not be read
	}
	return started, true
}

// lockPoll is how often a waiter looks again. It is a real pause: another process holds the lock.
const lockPoll = 25 * time.Millisecond

// lockPidFile is the file inside a lock directory that names its holder: the pid on the first line, and on
// the second the second its process started (0 when that could not be read). The start time is what tells
// the holder from a later process that was given the same pid.
const lockPidFile = "pid"

// OSLock makes World.Lock for a process: a directory made with one mkdir, a pid file inside. A lock this
// process already holds is an immediate error. A holder that is not alive is broken after its pid file is
// read a second time, under a file lock that lets one breaker at a time look and remove, so a breaker can
// never take away the lock of a holder that came after the dead one. A lock directory with no readable
// pid is a holder between its mkdir and its write, and is broken only once it is older than
// lockNoPidGrace.
func OSLock(pid int, alive func(pid int) (time.Time, bool)) func(l LockSpec) (func(), error) {
	var mu sync.Mutex
	held := map[string]bool{}
	return func(l LockSpec) (func(), error) {
		dir := filepath.Clean(l.Dir)
		mu.Lock()
		if held[dir] {
			mu.Unlock()
			return nil, fmt.Errorf("lock %s: this process already holds it", dir)
		}
		held[dir] = true
		mu.Unlock()
		release := func() {
			mu.Lock()
			delete(held, dir)
			mu.Unlock()
		}
		if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
			release()
			return nil, err
		}
		var mine int64
		if started, ok := alive(pid); ok && !started.IsZero() {
			mine = started.Unix()
		}
		deadline := time.Now().Add(l.Wait)
		for {
			err := os.Mkdir(dir, 0o755)
			if err == nil {
				body := strconv.Itoa(pid) + "\n" + strconv.FormatInt(mine, 10) + "\n"
				if werr := os.WriteFile(filepath.Join(dir, lockPidFile), []byte(body), 0o644); werr != nil {
					os.RemoveAll(dir)
					release()
					return nil, werr
				}
				var once sync.Once
				return func() {
					once.Do(func() {
						os.RemoveAll(dir)
						release()
					})
				}, nil
			}
			if !errors.Is(err, fs.ErrExist) {
				release()
				return nil, err
			}
			h := readHolder(dir)
			if lockAction(h.pid, holderAlive(h, alive), h.age) == lockBreak && breakLock(dir, h, pid, alive) {
				continue // the dead holder's lock is gone: try the mkdir again at once
			}
			if !time.Now().Before(deadline) {
				release()
				return nil, fmt.Errorf("lock %s: held by pid %d after waiting %s", dir, h.pid, l.Wait)
			}
			time.Sleep(lockPoll)
		}
	}
}

// breakLock takes a dead holder's lock away, and reports whether it did. Breakers are serialised by a file
// lock on a sibling file: under it the holder is read again, and the directory is removed only when it
// still names the same dead holder. A new holder takes the lock with mkdir, which can only succeed after
// the directory is gone, so what a breaker removes is never a live holder's.
func breakLock(dir string, seen holder, self int, alive func(pid int) (time.Time, bool)) bool {
	gate, err := os.OpenFile(dir+".break", os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return false
	}
	defer gate.Close()
	if err := syscall.Flock(int(gate.Fd()), syscall.LOCK_EX); err != nil {
		return false
	}
	defer syscall.Flock(int(gate.Fd()), syscall.LOCK_UN)
	now := readHolder(dir)
	if !now.exists || now.pid != seen.pid || now.started != seen.started {
		return false
	}
	if lockAction(now.pid, holderAlive(now, alive), now.age) != lockBreak {
		return false
	}
	lockBreakPause()
	grave := dir + ".dead." + strconv.Itoa(self)
	os.RemoveAll(grave)
	if os.Rename(dir, grave) != nil {
		return false
	}
	os.RemoveAll(grave)
	return true
}

// holder is what a lock directory says about who holds it.
type holder struct {
	exists  bool          // the lock directory is there
	pid     int           // 0 when no pid can be read
	started int64         // the second the holder's process started; 0 when not recorded
	age     time.Duration // how old the lock directory is
}

// holderAlive says whether the process the lock names is still its holder: it runs, and it did not start
// at another time than the one the holder recorded (a later process given the same pid).
func holderAlive(h holder, alive func(pid int) (time.Time, bool)) bool {
	if h.pid <= 0 {
		return false
	}
	started, ok := alive(h.pid)
	return sameProcess(ok, h.started, started)
}

func readHolder(dir string) holder {
	var h holder
	st, err := os.Stat(dir)
	if err != nil {
		return h
	}
	h.exists = true
	h.age = time.Since(st.ModTime())
	b, err := os.ReadFile(filepath.Join(dir, lockPidFile))
	if err != nil {
		return h
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	n, err := strconv.Atoi(strings.TrimSpace(lines[0]))
	if err != nil || n <= 0 {
		return h
	}
	h.pid = n
	if len(lines) > 1 {
		h.started, _ = strconv.ParseInt(strings.TrimSpace(lines[1]), 10, 64)
	}
	return h
}

// lockBreakPause runs between a breaker's second look at a dead holder and its removal of the lock. It does
// nothing; a test replaces it to hold a breaker at the one point where, without the file lock around the
// break, another breaker could finish and a new holder come in.
var lockBreakPause = func() {}

// ReadTail returns the last max bytes of a file, starting at the first whole line: when the cut falls
// inside a line, that partial line is dropped. A file no longer than max comes back whole.
func (f osFS) ReadTail(p string, max int64) ([]byte, error) {
	fh, err := os.Open(f.abs(p))
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	st, err := fh.Stat()
	if err != nil {
		return nil, err
	}
	if max < 0 {
		max = 0
	}
	if st.Size() <= max {
		return io.ReadAll(fh)
	}
	// One byte before the tail says whether the tail starts on a line boundary.
	buf := make([]byte, max+1)
	n, err := fh.ReadAt(buf, st.Size()-max-1)
	if err != nil && err != io.EOF {
		return nil, err
	}
	return tailFromWholeLine(buf[:n]), nil
}
