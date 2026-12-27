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
	"os/signal"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// Main is the runner of a program that takes verbs: ai-dlc, ai-dlc-update, ai-dlc-release.
func Main() { os.Exit(runProcess(filepath.Base(os.Args[0]), os.Args[1:], RunProgram)) }

// MainFunc is the runner of a program that takes no verb: ai-dlc-hook, ai-dlc-push. It runs the function
// SetMain gave for the program; with none set it prints "not built" and exits 2.
func MainFunc(program string) { os.Exit(runProcess(program, os.Args[1:], RunFunc)) }

// runProcess is a runner with the process's World and signals around it. It returns the exit; when a signal
// came while the verb was returning it does not return, and the signal's side ends the process.
// A write to a standard stream whose reader has gone ends the process the same way, with SIGPIPE's number.
func runProcess(program string, args []string, run func(w World, program string, args []string) int) int {
	w := RealWorld()
	w.exits.onEnd(func(signum int, groups []int) { os.Exit(endStopped(w, program, signum, groups)) })
	// Taken, so that such a write answers with an error and does not end the process on the spot. Never ignored:
	// a command started here would inherit that. The channel is never read: a write into a command's pipe sends the
	// signal too, and is no reason to end.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	watchSignals(w, program)
	exit := run(w, program, args)
	w.exits.hold()
	return exit
}

// watchSignals makes INT, TERM and HUP end the process the runner's way: TERM to the group of every command
// the verb still runs, a wait for them (KILL after termGrace), then the exit functions, then exit with 128
// plus the signal's number. A HUP or an INT that was ignored when the program started stays ignored: a
// program started under nohup is not ended by HUP. TERM is taken even then: the Go runtime keeps an
// inherited ignore for those two only. It returns the signals it took.
func watchSignals(w World, program string) []os.Signal {
	var sigs []os.Signal
	for _, s := range []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP} {
		if !signal.Ignored(s) {
			sigs = append(sigs, s)
		}
	}
	if len(sigs) == 0 {
		return nil
	}
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, sigs...)
	go func() {
		s := <-ch
		n := 0
		if sn, ok := s.(syscall.Signal); ok {
			n = int(sn)
		}
		os.Exit(EndOnSignal(w, program, n))
	}()
	return sigs
}

// EndOnSignal is what a signal does, without the process's end: it stops the commands the verb runs, runs
// the exit functions, releases the locks, and returns the exit, 128 plus the signal's number. From its
// first line the verb's World is stopped: no command of the verb's starts and none answers. A second call
// never returns: the first is doing the work.
func EndOnSignal(w World, program string, signum int) int {
	e := w.exits
	if e == nil {
		return 128 + signum
	}
	groups, first := e.stop()
	if !first {
		select {} // the first signal's side ends the process
	}
	return endStopped(w, program, signum, groups)
}

// endStopped is EndOnSignal once the World is stopped; groups are the commands that ran then.
func endStopped(w World, program string, signum int, groups []int) int {
	e := w.exits
	for _, g := range groups {
		syscall.Kill(-g, syscall.SIGTERM)
	}
	// Each command's own Run kills what is left of its group and waits until the group is gone before it
	// counts as ended, so "none is running" below means no process of any of them is left.
	if _, idle := e.waiting(); idle != nil {
		select {
		case <-idle:
		case <-time.After(termGrace()):
			// Still listed: the Run of each has not finished with it.
			live, idle := e.waiting()
			for _, g := range live {
				syscall.Kill(-g, syscall.SIGKILL)
			}
			if idle != nil {
				select {
				case <-idle:
				case <-time.After(groupGoneWait + termGrace()):
				}
			}
		}
	}
	for _, p := range e.Run() {
		fmt.Fprintf(w.Stderr, "%s: panic at exit: %s\n", program, p)
	}
	return 128 + signum
}

// groupGoneWait bounds the wait for a killed process group to be gone. KILL cannot be refused, so the bound
// is reached only when the kernel does not get to it, or on a system where a dead process nobody has
// collected still answers for its group.
const groupGoneWait = 30 * time.Second

// killGroup sends KILL to what is left of a command's process group and waits, at most groupGoneWait, until
// the group is gone or nothing this process can kill is left of it. It is called right after the command
// was waited for: the id was the command's a moment ago, and only a process started in that moment and
// given the same id as a group of its own could be hit instead.
func killGroup(pgid int) {
	if syscall.Kill(-pgid, syscall.SIGKILL) != nil {
		return // no such group, or nothing in it that this process can kill
	}
	deadline := time.Now().Add(groupGoneWait)
	for pause := 200 * time.Microsecond; time.Now().Before(deadline); {
		if syscall.Kill(-pgid, 0) != nil {
			return // gone, or only what this process cannot kill is left (a dead process not yet collected)
		}
		time.Sleep(pause)
		if pause < 20*time.Millisecond {
			pause *= 2
		}
	}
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
	fsys := osFS{cwd: cwd, seeking: true}
	override, ok1 := climbed(fsys, cwd, os.Getenv("AI_DLC_PROJECT_ROOT"))
	entry, ok2 := climbed(fsys, cwd, os.Getenv("AI_DLC_ENTRY_DIR"))
	project, ok3 := climbed(fsys, cwd, os.Getenv("CLAUDE_PROJECT_DIR"))
	// A root named with a ".." that does not resolve is no root, and the runner refuses; a name the root
	// is never taken from decides nothing.
	in := RootInputs{Override: override, EntryDir: entry, ProjectDir: project, Cwd: cwd, Has: has}
	root := ""
	if ok1 && (override != "" || ok2) && (ok3 || !reachesProject(in)) {
		root = ResolveRoot(in)
	}
	e := NewExits()
	w := World{
		Root:   root,
		Cwd:    cwd,
		Pid:    os.Getpid(),
		Ppid:   os.Getppid(),
		FS:     osFS{cwd: cwd, root: root},
		Run:    OSRunExits(cwd, os.Environ, e),
		Lock:   OSLockExits(os.Getpid(), OSAlive, e),
		Env:    os.Getenv,
		HasEnv: func(name string) bool { _, ok := os.LookupEnv(name); return ok },
		Now:    time.Now,
		Sleep:  time.Sleep,
		Alive:  OSAlive,
		Stdin:  os.Stdin,
		Stdout: outStream{os.Stdout, e},
		Stderr: outStream{os.Stderr, e},
	}
	if root != "" {
		w.Layout = LayoutOf(root, has)
	}
	return w.WithExits(e) // last: what an exit function is handed is fixed from w as it stands here
}

// outStream is a standard stream of the process. When its reader has gone, the first write that fails stops the
// verb's World at once and has the runner end the process: nobody hears the answer, so the verb's commands must
// not run on, nor what it made stay behind. The write itself returns its error.
type outStream struct {
	file *os.File
	e    *Exits
}

func (o outStream) Write(p []byte) (int, error) {
	n, err := o.file.Write(p)
	if errors.Is(err, syscall.EPIPE) {
		o.e.endAs(int(syscall.SIGPIPE))
	}
	return n, err
}

// commandStream is where a command writes that is given out: the process's own stream itself, not a copy through
// this process, when out is one.
func commandStream(out io.Writer) io.Writer {
	if o, ok := out.(outStream); ok {
		return o.file
	}
	return out
}

// OSFS is the real file system, with relative paths taken against cwd.
func OSFS(cwd string) FS { return osFS{cwd: cwd} }

type osFS struct {
	cwd     string
	root    string // the project this file system was made for; "" when it was told of none
	seeking bool   // made to look for a project root with: no directory is inside a project yet
}

// project is what PhysicalPath asks about a directory it may not list.
func (f osFS) project() (root string, seeking bool) { return f.root, f.seeking }

// abs is the path the system is given: p itself when absolute, else against cwd. Nothing is cleaned, so the
// system resolves it: a ".." after a link climbs from where the link leads, as it does for a command, for
// git and in PhysicalPath, and every method here opens the file they open.
func (f osFS) abs(p string) string { return against(f.cwd, p) }

func against(cwd, p string) string {
	if strings.HasPrefix(p, "/") || cwd == "" {
		return p
	}
	return cwd + "/" + p
}

// shownPath is an error of the system with each path in it as a program prints one (ShownName): the text of the
// error may end up inside a printed line. Its type, its reason and what errors.Is says of it stay. Any other
// error comes back as it is.
func shownPath(err error) error {
	switch e := err.(type) {
	case *fs.PathError:
		return &fs.PathError{Op: e.Op, Path: ShownName(e.Path), Err: e.Err}
	case *os.LinkError:
		return &os.LinkError{Op: e.Op, Old: ShownName(e.Old), New: ShownName(e.New), Err: e.Err}
	}
	return err
}

func (f osFS) ReadFile(p string) ([]byte, error) {
	b, err := os.ReadFile(f.abs(p))
	return b, shownPath(err)
}

func info(st os.FileInfo) Info {
	return Info{
		Size:       st.Size(),
		ModTime:    st.ModTime(),
		AccessTime: accessTime(st.Sys()),
		IsDir:      st.IsDir(),
		IsRegular:  st.Mode().IsRegular(),
		IsLink:     st.Mode()&os.ModeSymlink != 0,
		Mode:       uint32(st.Mode().Perm()),
	}
}

// accessTime reads the access time out of what the system said about a file. The field is named Atimespec
// on macOS and Atim on Linux; it is found by name, so that this file, the only one that may ask the
// system, needs no copy per system. Anything else is the zero time.
func accessTime(sys any) time.Time {
	v := reflect.ValueOf(sys)
	if v.Kind() == reflect.Pointer && !v.IsNil() {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return time.Time{}
	}
	for _, name := range []string{"Atimespec", "Atim"} {
		if f := v.FieldByName(name); f.IsValid() {
			if ts, ok := f.Interface().(syscall.Timespec); ok {
				return time.Unix(ts.Unix())
			}
		}
	}
	return time.Time{}
}

func (f osFS) Stat(p string) (Info, error) {
	st, err := os.Stat(f.abs(p))
	if err != nil {
		return Info{}, shownPath(err)
	}
	return info(st), nil
}

func (f osFS) Lstat(p string) (Info, error) {
	st, err := os.Lstat(f.abs(p))
	if err != nil {
		return Info{}, shownPath(err)
	}
	return info(st), nil
}

func (f osFS) Readlink(p string) (string, error) {
	to, err := os.Readlink(f.abs(p))
	return to, shownPath(err)
}

func (f osFS) ReadDir(p string) (names []string, err error) {
	defer func() { err = shownPath(err) }()
	dir, err := os.Open(f.abs(p))
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	names, err = dir.Readdirnames(-1) // the names alone: no caller is given more
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	return names, nil
}

func (f osFS) namesUntil(p, name string) (names []string, found bool, err error) {
	defer func() { err = shownPath(err) }()
	if storedAs(f.abs(p), name) {
		return nil, true, nil
	}
	dir, err := os.Open(f.abs(p))
	if err != nil {
		return nil, false, err
	}
	defer dir.Close()
	return readUntil(dir.Readdirnames, name)
}

// Glob answers in the caller's spelling: a relative pattern gives relative paths. The matching itself joins
// names as text, so a pattern that holds a ".." is matched from the directory the system resolves its
// leading plain names to, and each answer is spelled back with those names as the caller wrote them: the
// answer opens, through this file system, the file that matched. A ".." after a pattern character names
// no one directory and is refused. A "." or an empty name is matched through and spelled as the shell does.
// "No match" means that every directory the pattern leads to was listed: one that cannot be is an error.
func (f osFS) Glob(pattern string) (out []string, err error) {
	defer func() { err = shownPath(err) }()
	plain, rest := globPlain(pattern)
	if hasDotDot(rest) {
		return nil, fmt.Errorf("glob %s: a \"..\" after a pattern character names no one directory", ShownName(pattern))
	}
	if rest == "" { // no pattern character: the one name, when it is there
		_, err := f.Lstat(pattern)
		if globNothing(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return []string{pattern}, nil
	}
	// The directory the plain names lead to. A "." or an empty name in it never changes which directory is
	// meant, and the matching cannot step through one, so they are left out; a ".." is the system's to take.
	rooted := strings.HasPrefix(pattern, "/")
	base := plain
	switch {
	case hasDotDot(plain):
		phys, err := PhysicalPath(f, f.cwd, plain)
		if globNothing(err) {
			return nil, nil // no such directory, or a link that leads round to itself: nothing matches under it
		}
		if err != nil {
			return nil, err // a directory that may be there and cannot be resolved: not "no match"
		}
		base = phys
	case rooted:
		base = "/" + plain
	case f.cwd != "":
		base = f.cwd + "/" + plain
	}
	if base = globSqueeze(base); base != "" {
		base = strings.TrimRight(base, "/") + "/"
	}
	// The names from the first pattern character on: the same two are left out of the matching and put
	// back in each answer as the shell puts them back (a "." stays, an empty name goes).
	names := strings.Split(strings.TrimPrefix(rest, "/"), "/")
	var match []string
	for _, n := range names {
		if n != "" && n != "." {
			match = append(match, n)
		}
	}
	got, err := globWalk(base, match)
	if err != nil {
		return nil, err
	}
	if got, err = globDirs(got, pattern); err != nil {
		return nil, err
	}
	head := ""
	if strings.HasPrefix(rest, "/") {
		head = plain + "/"
	}
	for _, g := range got {
		found := strings.Split(strings.TrimRight(strings.TrimPrefix(g, base), "/"), "/")
		if len(found) != len(match) {
			continue
		}
		if names[len(names)-1] == "." { // a last "." is a directory's own name: a file has none
			dir, err := globIsDir(g)
			if err != nil {
				return nil, err
			}
			if !dir {
				continue
			}
		}
		var parts []string
		for _, n := range names {
			switch {
			case n == "":
			case n == ".":
				parts = append(parts, ".")
			default:
				parts, found = append(parts, found[0]), found[1:]
			}
		}
		out = append(out, head+strings.Join(parts, "/")+g[len(strings.TrimRight(g, "/")):])
	}
	sort.Strings(out)
	return out, nil
}

// globNothing: nothing is at the path, or a link there leads round to itself, which no pattern matches through.
func globNothing(err error) bool { return NothingThere(err) || errors.Is(err, linkLoop) }

// globWalk lists each directory a pattern leads to and matches its names, one name of the pattern at a time.
// base is a path taken as it is, "" or ending in a slash. A directory that is there and cannot be listed is
// an error, as it may hold a match; filepath.Glob passes over it.
func globWalk(base string, match []string) ([]string, error) {
	if _, err := filepath.Match(strings.Join(match, "/"), ""); err != nil {
		return nil, err
	}
	at := []string{base}
	for i, m := range match {
		var next []string
		for _, dir := range at {
			open := dir
			if open == "" {
				open = "."
			}
			st, err := os.Stat(open)
			if err != nil && !globNothing(err) {
				return nil, err
			}
			if err != nil || !st.IsDir() {
				continue
			}
			ents, err := os.ReadDir(open)
			if err != nil && !globNothing(err) {
				return nil, err
			}
			for _, e := range ents {
				ok, err := filepath.Match(m, e.Name())
				if err != nil {
					return nil, err
				}
				if !ok {
					continue
				}
				name := dir + e.Name()
				if i < len(match)-1 {
					name += "/"
				}
				next = append(next, name)
			}
		}
		at = next
	}
	return at, nil
}

// globIsDir says whether a match is a directory, through a link too.
func globIsDir(p string) (bool, error) {
	st, err := os.Stat(p)
	if err != nil && !globNothing(err) {
		return false, err
	}
	return err == nil && st.IsDir(), nil
}

// globSqueeze drops each "." and each empty name from a path, which never changes the file it names.
func globSqueeze(p string) string {
	var keep []string
	for _, n := range strings.Split(p, "/") {
		if n != "" && n != "." {
			keep = append(keep, n)
		}
	}
	if strings.HasPrefix(p, "/") {
		return "/" + strings.Join(keep, "/")
	}
	return strings.Join(keep, "/")
}

// globDirs: a pattern that ends in a slash matches directories only (a link to one is one), and each
// answer ends in the slash, as the shell's does. Any other pattern's matches are given back as they are.
func globDirs(matches []string, pattern string) ([]string, error) {
	if !strings.HasSuffix(pattern, "/") {
		return matches, nil
	}
	out := matches[:0]
	for _, g := range matches {
		dir, err := globIsDir(g)
		if err != nil {
			return nil, err
		}
		if dir {
			out = append(out, strings.TrimRight(g, "/")+"/")
		}
	}
	return out, nil
}

func hasDotDot(p string) bool {
	for _, part := range strings.Split(p, "/") {
		if part == ".." {
			return true
		}
	}
	return false
}

// climbed is a path of the environment that names a root, with any ".." in it taken as the system takes
// it. One with no ".." is left as spelled. One with a ".." that does not resolve names no directory: ok is
// false, and it is never read as the directory its text would name.
func climbed(fsys FS, cwd, p string) (got string, ok bool) {
	if !hasDotDot(p) {
		return p, true
	}
	_, got, err := PhysicalPathAsked(fsys, cwd, p)
	return got, err == nil
}

// globPlain cuts a pattern before its first name that holds a pattern character: the plain names before
// it, with no trailing slash, and the rest from its slash on ("" when no name holds one). A pattern whose
// first name holds one has no plain names: the rest is the whole of it, and it holds the "..".
func globPlain(pattern string) (plain, rest string) {
	at := strings.IndexAny(pattern, "*?[\\")
	if at < 0 {
		return pattern, ""
	}
	cut := strings.LastIndex(pattern[:at], "/")
	if cut < 0 {
		return "", pattern
	}
	return pattern[:cut], pattern[cut:]
}

// WriteFile writes a temporary file in the same directory and renames it into place, so a reader sees the
// old bytes or the new ones and never a part.
func (f osFS) WriteFile(p string, data []byte, mode uint32) (err error) {
	defer func() { err = shownPath(err) }()
	p = f.abs(p)
	// The directory is taken as written, slash included, never cleaned: the system resolves it, so the
	// temporary file is in the directory the file itself is in and the rename stays inside it.
	cut := strings.LastIndex(p, "/") + 1
	dir, leaf := p[:cut], p[cut:]
	if dir == "" {
		dir = "." // a temporary file is never made in the system's own temporary directory
	}
	tmp, err := os.CreateTemp(dir, "."+leaf+".tmp*")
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
func (f osFS) Append(p string, data []byte, mode uint32) (err error) {
	defer func() { err = shownPath(err) }()
	fh, err := os.OpenFile(f.abs(p), os.O_WRONLY|os.O_APPEND|os.O_CREATE, os.FileMode(mode))
	if err != nil {
		return err
	}
	n, werr := fh.Write(data)
	if werr == nil && n != len(data) {
		werr = fmt.Errorf("append %s: wrote %d of %d bytes", ShownName(p), n, len(data))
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
	return shownPath(err)
}

func (f osFS) Mkdir(p string, mode uint32) error {
	return shownPath(os.MkdirAll(f.abs(p), os.FileMode(mode)))
}

func (f osFS) Rename(from, to string) error { return shownPath(os.Rename(f.abs(from), f.abs(to))) }

// SameFile says whether two names lead to one file, links followed. A name that leads nowhere is an error.
func (f osFS) SameFile(a, b string) (same bool, err error) {
	defer func() { err = shownPath(err) }()
	sa, err := os.Stat(f.abs(a))
	if err != nil {
		return false, err
	}
	sb, err := os.Stat(f.abs(b))
	if err != nil {
		return false, err
	}
	return os.SameFile(sa, sb), nil
}

// termGrace is how long a command's process group has between TERM and KILL, once its Timeout or its Idle
// time passed or a signal is ending the process. A test sets it, so that its verdict does not hang on two
// seconds of real time. Every command reads it, some of them still running when a test sets it, hence the
// atomic.
var termGraceNanos atomic.Int64

func init() { termGraceNanos.Store(int64(2 * time.Second)) }

func termGrace() time.Duration { return time.Duration(termGraceNanos.Load()) }

// idleNow and idleAfter are the clock and the timer of a command's Idle time. A test sets them, so that no
// verdict about idle time hangs on how fast a command writes on a busy machine.
var (
	idleNow   = time.Now
	idleAfter = time.After
)

// runWaited is called when a command with an Idle has been waited for and its end is there for Run to read.
// A test sets it, to know that moment without guessing at it.
var runWaited = func() {}

// idleSeen is a command's output on its way to where it goes, with the time of its last byte kept.
type idleSeen struct {
	mu   sync.Mutex
	last time.Time
}

func (s *idleSeen) touch(at time.Time) {
	s.mu.Lock()
	if at.After(s.last) { // the two streams are written at once: the later byte is the last one
		s.last = at
	}
	s.mu.Unlock()
}

func (s *idleSeen) since(now time.Time) time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return now.Sub(s.last)
}

type idleWriter struct {
	to   io.Writer
	seen *idleSeen
}

func (w idleWriter) Write(p []byte) (int, error) {
	if len(p) > 0 {
		w.seen.touch(idleNow())
	}
	return w.to.Write(p)
}

// OSRun starts real commands. A Cmd with an empty Dir runs in cwd; a relative Dir is taken against it.
func OSRun(cwd string) func(c Cmd) Out { return OSRunEnv(cwd, os.Environ) }

// OSRunEnv is OSRun with the environment commands start from given by environ instead of this process's own.
// The test kit uses it so that no command a test starts obeys a GIT_DIR the test binary inherited.
func OSRunEnv(cwd string, environ func() []string) func(c Cmd) Out {
	return OSRunExits(cwd, environ, nil)
}

// OSRunExits is OSRunEnv for the verb's World of a process whose undoing e keeps: e knows its commands while
// they run, so that a signal stops them before the exit functions run, and once a signal has come the call
// neither starts a command nor returns. It also gives e the Run an exit function is handed, which keeps
// working then. A nil e is none.
func OSRunExits(cwd string, environ func() []string, e *Exits) func(c Cmd) Out {
	if e != nil {
		e.mu.Lock()
		e.sideRun = osRun(cwd, environ, nil)
		e.mu.Unlock()
	}
	return osRun(cwd, environ, e)
}

// errOutputFile is Out.Err for a Cmd whose OutputFile stands beside a field it leaves no place for.
var errOutputFile = errors.New("a command with an OutputFile takes no Stdin, Idle, Stdout or Stderr")

// errToOutputEnd is Out.Err for a Cmd whose ToOutputEnd stands beside a field it cannot be kept with.
var errToOutputEnd = errors.New("a command read to its output's end takes no OutputFile or Idle")

// outputEnd is a command's output read until everything that holds it has closed it. The command itself is collected
// as soon as it ends, since a child it left may wait for just that; this process has the pipes itself and reads on.
type outputEnd struct {
	e      *Exits
	pgid   int
	gone   atomic.Bool // nothing is left of the command's group: its number may be another command's by now
	freed  func()      // called when that is seen, while a signal still waits for this command
	from   []*os.File
	copied sync.WaitGroup
	mu     sync.Mutex
	err    error // the first a copy met
}

// start starts cmd with a pipe for each of its streams that is not a file, and one for both where they go to the
// same place, so that they stay in the order written.
func (o *outputEnd) start(cmd *exec.Cmd) error {
	outs, to := []*io.Writer{&cmd.Stdout, &cmd.Stderr}, []io.Writer{cmd.Stdout, cmd.Stderr}
	var given []*os.File
	var places []io.Writer
	defer func() {
		for _, f := range given { // the command has its copies, or was not started
			f.Close()
		}
	}()
	for i, place := range to {
		if _, file := place.(*os.File); file {
			continue
		}
		if i == 1 && len(given) == 1 && samePlace(to[0], place) {
			*outs[1] = given[0]
			continue
		}
		r, w, err := os.Pipe()
		if err != nil {
			o.cut()
			return err
		}
		o.from, given, places = append(o.from, r), append(given, w), append(places, place)
		*outs[i] = w
	}
	if err := cmd.Start(); err != nil {
		o.cut()
		return err
	}
	o.pgid = cmd.Process.Pid
	for i, r := range o.from {
		o.copied.Add(1)
		go func() {
			defer o.copied.Done()
			_, err := io.Copy(places[i], r)
			r.Close() // where the place took no more, the command hears it from its next write
			o.mu.Lock()
			defer o.mu.Unlock()
			if o.err == nil {
				o.err = err
			}
		}()
	}
	return nil
}

// wait is cmd's Wait, answered once its output has ended or was cut. From the command's own end, or the grace after it
// where a child still holds its input, it looks for the end of the command's group. No process is given a number that
// is still a group's, so the number is the command's until that end, and from the look that finds it no signal is sent
// to it.
func (o *outputEnd) wait(cmd *exec.Cmd) error {
	err := cmd.Wait()
	read := make(chan struct{})
	go func() {
		o.copied.Wait()
		close(read)
	}()
	for reading := true; reading; {
		if !o.gone.Load() && errors.Is(syscall.Kill(-o.pgid, 0), syscall.ESRCH) {
			o.gone.Store(true)
			o.freed()
			if o.e != nil {
				o.e.ended(o.pgid) // a signal has nothing of it to stop, so it does not wait for the reading
			}
		}
		select {
		case <-read:
			reading = false
		case <-time.After(groupLook):
		}
	}
	if err != nil {
		return err
	}
	return o.err
}

// groupLook is the time between two looks for the end of a group: far less than the system needs to come round to a
// number again.
const groupLook = 50 * time.Millisecond

// cut stops the reading, whoever still holds the output.
func (o *outputEnd) cut() {
	for _, r := range o.from {
		r.Close()
	}
}

// samePlace says whether two writers are one. Two of a type that cannot be compared are not.
func samePlace(a, b io.Writer) (same bool) {
	defer func() { recover() }()
	return a == b
}

// startInto starts cmd with an open file as both its streams and no input. The command holds the file itself,
// so nothing here copies its output and its Wait waits for no one but the command.
func startInto(cmd *exec.Cmd, path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer f.Close() // this process's own; the command has its copy
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, f, f
	return cmd.Start()
}

// lentTerminal is the terminal while a command that writes to it is in front there. A command is in a process group
// of its own, and the terminal stops a group that is not in front when it reads the terminal or changes its
// settings: a pager would never end. In front, the command also gets what the terminal sends (INT and QUIT from the
// keyboard, HUP, a stop), and this process does not; follow and terminalSignal pass on what this process has to know.
type lentTerminal struct {
	fd   uintptr
	seen chan os.Signal // a child of this process stopped, went on or ended
}

// lendTerminal has cmd, not started yet, put its group in front on the terminal one of its streams is. It returns
// nil, and changes nothing, when neither is this process's own terminal, when this process is not in front there
// itself (started in the background, or with another of its commands in front), or when its own standard output is
// not the terminal: a pager it writes to is then in its group, and would lose the terminal with it.
func lendTerminal(cmd *exec.Cmd) *lentTerminal {
	own := syscall.Getpgrp()
	if g, ok := terminalGroup(os.Stdout.Fd()); !ok || g != own {
		return nil
	}
	for _, s := range []io.Writer{cmd.Stdout, cmd.Stderr} {
		f, ok := s.(*os.File)
		if !ok || f == nil {
			continue
		}
		if g, ok := terminalGroup(f.Fd()); ok && g == own {
			l := &lentTerminal{fd: f.Fd(), seen: make(chan os.Signal, 1)}
			signal.Notify(l.seen, syscall.SIGCHLD)
			cmd.SysProcAttr.Foreground, cmd.SysProcAttr.Ctty = true, int(l.fd)
			return l
		}
	}
	return nil
}

// changed is nil, which is never ready, when no terminal is lent.
func (l *lentTerminal) changed() <-chan os.Signal {
	if l == nil {
		return nil
	}
	return l.seen
}

func (l *lentTerminal) done() {
	if l != nil {
		signal.Stop(l.seen)
	}
}

// takeBack puts this process's group in front again when the command's group pgid still is, or a group with
// nothing left in it. Any other group there was put there by someone else, a shell that took its terminal
// back, and stays.
func (l *lentTerminal) takeBack(pgid int) {
	if l == nil {
		return
	}
	own := syscall.Getpgrp()
	g, ok := terminalGroup(l.fd)
	if ok && g != own && (g == pgid || errors.Is(syscall.Kill(-g, 0), syscall.ESRCH)) {
		setTerminalGroup(l.fd, own)
	}
}

// follow is called when a child of this process changed. When it is the command that stopped, and this process is
// not in front, this process's group stops as well, as it would had the terminal stopped them both: the shell
// that started it has its terminal back and can continue it. Continued, or in front all along, it puts the
// command in front if it is there itself, and lets it go on.
func (l *lentTerminal) follow(pgid int) {
	if !isStopped(pgid) {
		return
	}
	own := syscall.Getpgrp()
	if g, _ := terminalGroup(l.fd); g != own {
		l.takeBack(pgid)
		on := make(chan os.Signal, 1)
		signal.Notify(on, syscall.SIGCONT)
		syscall.Kill(0, syscall.SIGTSTP)
		select {
		case <-on:
		case <-time.After(notStopped): // the system stops no group that nobody could continue, nor one that ignores it
		}
		signal.Stop(on)
	}
	if g, ok := terminalGroup(l.fd); ok && g == own {
		setTerminalGroup(l.fd, pgid)
	}
	syscall.Kill(-pgid, syscall.SIGCONT)
}

// notStopped is how long this process, having asked for its own stop, runs on before it takes the stop as refused.
// A stop holds the time too: what comes after it is right either way.
const notStopped = 200 * time.Millisecond

// terminalSignal is the signal a command died of when it is one the terminal ends its front group with, else 0.
// This process was not in front and did not get it.
func terminalSignal(st *os.ProcessState) syscall.Signal {
	if st != nil {
		if ws, ok := st.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			switch s := ws.Signal(); s {
			case syscall.SIGINT, syscall.SIGQUIT, syscall.SIGHUP:
				return s
			}
		}
	}
	return 0
}

func osRun(cwd string, environ func() []string, e *Exits) func(c Cmd) Out {
	return func(c Cmd) Out {
		if len(c.Argv) == 0 {
			return Out{Exit: -1, Err: errors.New("no command")}
		}
		if c.OutputFile != "" && (len(c.Stdin) > 0 || c.Idle > 0 || c.Stdout != nil || c.Stderr != nil) {
			return Out{Exit: -1, Err: errOutputFile}
		}
		if c.ToOutputEnd && (c.OutputFile != "" || c.Idle > 0) {
			return Out{Exit: -1, Err: errToOutputEnd}
		}
		cmd := exec.Command(c.Argv[0], c.Argv[1:]...)
		cmd.Dir = cwd
		if c.Dir != "" {
			cmd.Dir = against(cwd, c.Dir)
		}
		cmd.Env = append(envWithout(environ(), c.Unset), c.Env...)
		cmd.Stdin = bytes.NewReader(c.Stdin)
		var out, errb bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errb
		if c.Stdout != nil {
			cmd.Stdout = c.Stdout
		}
		if c.Stderr != nil {
			cmd.Stderr = c.Stderr
		}
		var seen *idleSeen
		if c.Idle > 0 {
			// Both streams, wherever they go: a byte on either is the command at work.
			seen = &idleSeen{}
			cmd.Stdout = idleWriter{cmd.Stdout, seen}
			cmd.Stderr = idleWriter{cmd.Stderr, seen}
		} else {
			cmd.Stdout, cmd.Stderr = commandStream(cmd.Stdout), commandStream(cmd.Stderr)
		}
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		// A child that outlives the command and still holds its pipes must not hold Run: once the command
		// itself has ended, its input is given for this long and no longer, and without ToOutputEnd its output is read so.
		cmd.WaitDelay = termGrace()
		pgid := 0
		var lent *lentTerminal
		var toEnd *outputEnd
		wait := cmd.Wait
		if c.ToOutputEnd {
			toEnd = &outputEnd{e: e}
			wait = func() error { return toEnd.wait(cmd) }
		}
		begin := func() (int, error) {
			start := cmd.Start
			if toEnd != nil {
				start = func() error { return toEnd.start(cmd) }
			}
			if c.OutputFile != "" { // opened here, so that a signal that came first leaves the file as it was
				start = func() error { return startInto(cmd, against(cwd, c.OutputFile)) }
			}
			lent = lendTerminal(cmd)
			if toEnd != nil {
				// A group with nothing left in it does not keep the terminal while its output is read on.
				toEnd.freed = func() { lent.takeBack(pgid) }
			}
			if err := start(); err != nil {
				lent.takeBack(0) // the terminal is handed over before the command's own program is found
				lent.done()
				return 0, err
			}
			pgid = cmd.Process.Pid
			return pgid, nil
		}
		var err error
		if e != nil {
			err = e.start(begin) // one step against a signal: seen and stopped by it, or never started
		} else {
			_, err = begin()
		}
		if err != nil {
			return Out{Exit: -1, Err: shownPath(err)}
		}
		var timeout, idle <-chan time.Time
		if c.Timeout > 0 {
			timeout = time.After(c.Timeout)
		}
		if seen != nil {
			seen.touch(idleNow()) // the idle time starts when the command does
			idle = idleAfter(c.Idle)
		}
		done := make(chan error, 1)
		waited := func() {}
		if seen != nil {
			waited = runWaited // read, like the other two, only for a command with an Idle
		}
		go func() {
			done <- wait()
			waited()
		}()
		// ask calls Alive, which is the caller's code. If it does not answer (it panics, or ends its
		// goroutine), the command is not left running behind it, nor its group left listed.
		ask := func() (yes bool) {
			answered := false
			defer func() {
				if answered {
					return
				}
				syscall.Kill(-pgid, syscall.SIGKILL)
				<-done
				killGroup(pgid)
				if e != nil && e.finish(pgid) {
					e.ended(pgid)
					select {} // a signal is ending the process: the verb does not go on, panic or not
				}
			}()
			yes = c.Alive()
			answered = true
			return yes
		}
		var werr, stopped error
		for ended := false; !ended && stopped == nil; {
			select {
			case werr = <-done:
				ended = true
			case <-timeout:
				stopped = ErrTimeout
			case <-lent.changed():
				lent.follow(pgid)
			case <-idle:
				if left := c.Idle - seen.since(idleNow()); left > 0 {
					idle = idleAfter(left) // it wrote since the time was set: the rest of its time, from that byte
				} else if c.Alive != nil && ask() {
					idle = idleAfter(c.Idle) // progress was seen elsewhere: the whole time again
				} else {
					// Alive may have taken a while. A command that wrote meanwhile, or whose end is there, is not idle.
					select {
					case werr = <-done:
						ended = true
					default:
						if left := c.Idle - seen.since(idleNow()); left > 0 {
							idle = idleAfter(left)
						} else {
							stopped = ErrIdle
						}
					}
				}
			}
		}
		gone := func() bool { return toEnd != nil && toEnd.gone.Load() }
		if stopped != nil {
			if !gone() {
				syscall.Kill(-pgid, syscall.SIGTERM)
			}
			ended := false
			select {
			case werr = <-done:
				ended = true
			case <-time.After(termGrace()):
			}
			// The group, not only the command: a child it left must not outlive the stop.
			if !gone() {
				syscall.Kill(-pgid, syscall.SIGKILL)
			}
			if !ended {
				if toEnd != nil {
					defer time.AfterFunc(termGrace(), toEnd.cut).Stop() // a child outside the group may hold on
				}
				werr = <-done
			}
		}
		if lent != nil {
			// Before the group is taken out below: from then on a signal may end this process. Where toEnd has taken it out
			// already, its freed did this first.
			lent.takeBack(pgid)
			lent.done()
			if sig := terminalSignal(cmd.ProcessState); e != nil && sig != 0 {
				e.endAs(int(sig))
			}
		}
		if e != nil && gone() {
			if e.stopped() {
				select {} // as below; the group is out of the list already
			}
		} else if e != nil && e.finish(pgid) {
			// A signal is ending the process, and the group is still listed as running. The group, not only
			// the command: a child it left (one started after the TERM, or one that ignores it) must be
			// gone before the exit functions run.
			killGroup(pgid)
			e.ended(pgid)
			select {} // the verb does not hear how its command ended
		}
		res := Out{Stdout: out.Bytes(), Stderr: errb.Bytes()}
		if stopped != nil {
			res.Exit, res.Err = -1, stopped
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
			res.Exit, res.Err = -1, shownPath(werr)
		}
		return res
	}
}

// OSAlive says whether a process exists and when it started. The start time is what tells a live holder
// from a later process that was given the same pid. Only the system's own word that no such process is there
// answers false: where `ps` cannot run or fails, the process is alive with the zero time, a start not known.
func OSAlive(pid int) (time.Time, bool) {
	if pid <= 0 {
		return time.Time{}, false
	}
	there := func() bool { return !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) }
	if !there() {
		return time.Time{}, false
	}
	cmd := exec.Command("ps", "-o", "lstart=", "-p", strconv.Itoa(pid))
	cmd.Env = append(os.Environ(), "LC_ALL=C", "TZ=UTC")
	out, err := cmd.Output()
	if err != nil {
		return time.Time{}, there() // gone between the two looks, or ps did not answer
	}
	started, perr := time.Parse("Mon Jan _2 15:04:05 2006", TrimSpaceC(string(out)))
	if perr != nil {
		return time.Time{}, true // alive; its start could not be read
	}
	return started, true
}

// lockPoll is how often a waiter looks again. It is a real pause: another process holds the lock.
const lockPoll = 25 * time.Millisecond

// lockPidFile is the file inside a lock directory that names its holder: the pid alone, on one line. A
// shell that shares the lock hands the whole file to `kill -0`, so nothing else may be in it.
// lockStartFile, beside it, holds the second the holder's process started: what tells the holder from a
// later process that was given the same pid. A lock with no start file is judged on its pid alone.
const (
	lockPidFile   = "pid"
	lockStartFile = "start"
)

// OSLock makes World.Lock for a process: a directory made with one mkdir, a pid file inside. A lock this
// process already holds is an immediate error. A holder that is not alive is broken after its pid file is
// read a second time, under a file lock that lets one breaker at a time look and remove, so a breaker can
// never take away the lock of a holder that came after the dead one. A lock directory with no readable
// pid is a holder between its mkdir and its write, and is broken only once it is older than
// lockNoPidGrace.
func OSLock(pid int, alive func(pid int) (time.Time, bool)) func(l LockSpec) (func(), error) {
	return osLock(pid, alive, nil, newLockSet(), false)
}

// OSLockExits is OSLock for the verb's World of a process whose undoing e keeps: a lock still held when the
// verb returns, panics, or the process gets a signal is released after the exit functions, and once a signal
// has come the call neither takes a lock nor returns without one. It also gives e the Lock an exit function
// is handed, which keeps working then and knows the same held locks. A nil e is none.
func OSLockExits(pid int, alive func(pid int) (time.Time, bool), e *Exits) func(l LockSpec) (func(), error) {
	if e == nil {
		return OSLock(pid, alive)
	}
	e.mu.Lock()
	e.sideLock = osLock(pid, alive, e, e.held, false)
	e.mu.Unlock()
	return osLock(pid, alive, e, e.held, true)
}

// lockName is the directory a lock is, with no link and no ".." in the path to it: two spellings of one
// directory are one lock, held once. The path is resolved as far as its directories exist, and the names
// after that are kept, since the take makes them: the name is the same before the take and after it. A
// ".." above a directory that is not there names no directory, and is an error: no lock is taken.
func lockName(dir string) (string, error) {
	if !filepath.IsAbs(dir) {
		cwd, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("lock %s: %w", ShownName(dir), err)
		}
		dir = cwd + "/" + dir
	}
	head, tail := strings.TrimRight(dir, "/"), ""
	for {
		if head == "" {
			return "", fmt.Errorf("lock %s: it names no directory to make", dir)
		}
		cut := strings.LastIndex(head, "/")
		name := head[cut+1:]
		if name == ".." {
			return "", fmt.Errorf("lock %s: %q is taken from a directory that is not there", ShownName(dir), name)
		}
		if head = head[:cut]; name != "" { // a "." is dropped by the join
			tail = filepath.Join(name, tail)
		}
		at := head
		if at == "" {
			at = "/"
		}
		if got, err := filepath.EvalSymlinks(at); err == nil && tail != "" {
			return filepath.Join(got, tail), nil
		}
	}
}

// osLock is the lock maker. e, when not nil, is told of every lock taken; verb says the caller is the verb's
// side, which a signal stops.
func osLock(pid int, alive func(pid int) (time.Time, bool), e *Exits, set *lockSet, verb bool) func(l LockSpec) (func(), error) {
	return func(l LockSpec) (func(), error) {
		if verb {
			e.hold()
		}
		dir, err := lockName(l.Dir)
		if err != nil {
			return nil, err
		}
		// The verb's side (and a World with no Exits) asks once per name: a second ask while the first
		// holds the lock or still waits for it is refused at once. An exit function is refused only a lock
		// that is held: a name its stopped verb was merely waiting for is free to it.
		claims := verb || e == nil
		set.mu.Lock()
		if set.held[dir] || (claims && set.waiting[dir]) {
			set.mu.Unlock()
			return nil, fmt.Errorf("lock %s: this process already holds it", ShownName(dir))
		}
		if claims {
			set.waiting[dir] = true
		}
		set.mu.Unlock()
		stopWaiting := func() { // the lock was not taken
			if claims {
				set.mu.Lock()
				delete(set.waiting, dir)
				set.mu.Unlock()
			}
		}
		release := func() { // the lock was taken, and is given up
			set.mu.Lock()
			delete(set.held, dir)
			if claims {
				delete(set.waiting, dir)
			}
			set.mu.Unlock()
		}
		// fail is every way out without the lock. For the verb's side the last thing before it is a look
		// at whether a signal came while it waited: then it does not hear the answer.
		fail := func(err error) (func(), error) {
			stopWaiting()
			if verb {
				e.hold()
			}
			return nil, shownPath(err)
		}
		if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
			return fail(err)
		}
		var mine int64
		if started, ok := alive(pid); ok && !started.IsZero() {
			mine = started.Unix()
		}
		var once sync.Once
		unlock := func() {
			once.Do(func() {
				os.RemoveAll(dir)
				release()
			})
		}
		deadline := time.Now().Add(l.Wait)
		for {
			// The mkdir, the note that undoes it and the lock's two files are one step, and for the verb's
			// side the look at whether a signal came is part of it: the undoing never starts in the middle
			// (it would miss the lock, or remove it under the files still being written and leave a
			// directory behind), and never ends before a mkdir it has not seen.
			var err, werr error
			stopped := false
			take := func() {
				if verb && e.stopped() {
					stopped = true
					return
				}
				if err = os.Mkdir(dir, 0o755); err != nil {
					return
				}
				set.mu.Lock()
				set.held[dir] = true
				set.mu.Unlock()
				if e != nil {
					lockMadePause()
					e.addLock(unlock)
				}
				werr = os.WriteFile(filepath.Join(dir, lockPidFile), []byte(strconv.Itoa(pid)+"\n"), 0o644)
				if werr == nil {
					werr = os.WriteFile(filepath.Join(dir, lockStartFile), []byte(strconv.FormatInt(mine, 10)+"\n"), 0o644)
				}
			}
			if e != nil {
				e.whole(take)
			} else {
				take()
			}
			if stopped {
				select {} // never taken: an exit function may take it
			}
			if err == nil {
				if werr != nil {
					unlock()
					return fail(werr)
				}
				if verb {
					// Once a signal has come the lock is the undoing's to release, after the exit functions:
					// a verb still running between two commands must not drop it under them. The look and the
					// release are one step, so the undoing never starts between them.
					return func() {
						e.whole(func() {
							if !e.stopped() {
								lockDropPause()
								unlock()
							}
						})
					}, nil
				}
				return unlock, nil
			}
			if !errors.Is(err, fs.ErrExist) {
				return fail(err)
			}
			h := readHolder(dir)
			if lockAction(h.pid, holderAlive(h, alive), h.age) == lockBreak && breakLock(dir, h, pid, alive) {
				continue // the dead holder's lock is gone: try the mkdir again at once
			}
			if !time.Now().Before(deadline) {
				return fail(fmt.Errorf("lock %s: held by pid %d after waiting %s", ShownName(dir), h.pid, l.Wait))
			}
			time.Sleep(lockPoll)
		}
	}
}

// breakLock takes a dead holder's lock away, and reports whether it did. Breakers of ours are serialised by
// a file lock on a sibling file: under it the holder is read again, and the directory is taken only when it
// still names the same dead holder. The taking is a rename, so of several breakers (a shell's among them,
// which does not know the file lock) exactly one gets the directory. What was taken is read once more: if
// a breaker outside the file lock got in first and a new holder now owns the name, the directory taken is
// that holder's, and it is put back.
func breakLock(dir string, seen holder, self int, alive func(pid int) (time.Time, bool)) bool {
	gate := openGate(dir + ".break")
	if gate == nil {
		return false
	}
	// Removed while still locked: a breaker that was waiting on it finds the name gone, and opens it anew.
	defer gate.Close()
	defer os.Remove(dir + ".break")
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
	lockTookPause()
	if got := readHolder(grave); got.pid != seen.pid || got.started != seen.started {
		// Not the dead holder's: give the name back, unless someone has taken it since.
		if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) && os.Rename(grave, dir) == nil {
			return false
		}
	}
	os.RemoveAll(grave)
	return true
}

// openGate opens the file breakers of one lock take turns on, and returns it locked; nil when it cannot. The
// file is removed by the breaker that holds it, so one that waited for it checks, once it has the lock, that
// the name still leads to the file it locked, and starts over when it does not: two breakers never hold
// two files of the one name.
func openGate(path string) *os.File {
	for {
		gate, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
		if err != nil {
			return nil
		}
		if err := syscall.Flock(int(gate.Fd()), syscall.LOCK_EX); err != nil {
			gate.Close()
			return nil
		}
		mine, err1 := gate.Stat()
		named, err2 := os.Stat(path)
		if err1 == nil && err2 == nil && os.SameFile(mine, named) {
			return gate
		}
		gate.Close()
	}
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
	return SameProcess(ok, h.started, started)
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
	s, _ := os.ReadFile(filepath.Join(dir, lockStartFile))
	h.pid, h.started = holderFromFiles(string(b), string(s))
	return h
}

// lockBreakPause runs between a breaker's second look at a dead holder and its rename of the lock. It does
// nothing; a test replaces it to hold a breaker at the one point where, without the file lock around the
// break, another breaker could finish and a new holder come in.
var lockBreakPause = func() {}

// lockMadePause runs between a lock's mkdir and the note that undoes it. It does nothing; a test replaces it
// to start the undoing at the one point where, were the two not one step, it would miss the lock.
var lockMadePause = func() {}

// lockDropPause runs inside the verb's release of a lock, after its look at whether a signal came. It does
// nothing; a test replaces it to start the undoing at that moment.
var lockDropPause = func() {}

// lockTookPause runs between a breaker's rename and its look at what it renamed. It does nothing; a test
// replaces it to hold a breaker while the lock's name is free.
var lockTookPause = func() {}

// ReadTail returns the last max bytes of a file, starting at the first whole line: when the cut falls
// inside a line, that partial line is dropped. A file no longer than max comes back whole.
func (f osFS) ReadTail(p string, max int64) (tail []byte, err error) {
	defer func() { err = shownPath(err) }()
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

// The system's own words for a file where a directory was asked for, and for a link that leads round to itself.
var notADirectory, linkLoop error = syscall.ENOTDIR, syscall.ELOOP

// NothingThere says whether an error of the resolver, or of the file system, means that nothing is at the
// path: a name on the way is not there, or a file stands where a directory was asked for. Every other error,
// a link loop included, leaves open what is there, and a caller refuses on it.
func NothingThere(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, notADirectory)
}

// NoProgram says whether a command was not started because its file is no program and names none on a "#!" line. A
// shell, and git for a hook, runs such a file with sh.
func NoProgram(err error) bool { return errors.Is(err, syscall.ENOEXEC) }
