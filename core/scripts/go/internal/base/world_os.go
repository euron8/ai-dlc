package base

// This is the one file that touches the operating system. TestOnlyWorldTouchesOutside holds every other
// file under internal/ and cmd/ (tests and the test kit aside) to going through a World built here.

import (
	"bufio"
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
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"ai-dlc/internal/base/lazyre"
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
	// The list of patterns made before main is for a test. It ends here, so that a running program adds nothing to it.
	lazyre.TakeList()
	exit := run(w, program, args)
	w.exits.hold()
	return exit
}

// watchSignals makes INT, QUIT, TERM and HUP end the process the runner's way: TERM to the group of every command
// the verb still runs, a wait for them (KILL after termGrace), then the exit functions, then exit with 128
// plus the signal's number, which after an INT may be another's (endStopped). A command in this process's own group is signalled
// alone (runShared). A HUP or an INT
// that was ignored when the program started stays ignored: a program started under nohup is not ended by HUP. TERM and QUIT are taken even then: the Go runtime keeps an
// inherited ignore for those two only. It returns the signals it took.
func watchSignals(w World, program string) []os.Signal {
	var sigs []os.Signal
	for _, s := range []os.Signal{syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM, syscall.SIGHUP} {
		if !signal.Ignored(s) {
			sigs = append(sigs, s)
		}
	}
	if len(sigs) == 0 {
		return nil
	}
	// One that finds no room is lost. An INT may not end the process, so it never takes the room of those that do: of these the
	// first is enough, and so is one INT that waits.
	ints, ends := make(chan os.Signal, 1), make(chan os.Signal, 1)
	for _, s := range sigs {
		if s == syscall.SIGINT {
			signal.Notify(ints, s)
		} else {
			signal.Notify(ends, s)
		}
	}
	go func() {
		n := 0
		if sn, ok := endingSignal(ends, ints, w.exits.keepINT).(syscall.Signal); ok {
			n = int(sn)
		}
		os.Exit(EndOnSignal(w, program, n))
	}()
	return sigs
}

// endingSignal waits for the signal that ends the process: one of ends, or an INT that no command holds (runShared). One of ends goes
// before an INT that waits beside it, which may be one that was held.
func endingSignal(ends, ints <-chan os.Signal, held func() bool) os.Signal {
	for {
		select {
		case s := <-ends:
			return s
		default:
		}
		select {
		case s := <-ends:
			return s
		case s := <-ints:
			if !held() {
				return s
			}
		}
	}
}

// EndOnSignal is what a signal does, without the process's end: it stops the commands the verb runs, runs
// the exit functions, releases the locks, and returns the exit, 128 plus the signal's number (after an INT see endStopped). From its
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

// endStopped is EndOnSignal once the World is stopped; groups are the commands that ran then. After an INT the exit is that of a
// signal that kills, if this process's own group got one too before its commands had ended. One that a child they left sends
// later counts only if it comes before the watcher is asked. All else goes by the INT.
func endStopped(w World, program string, signum int, groups []int) int {
	e := w.exits
	awaited := e.awaited(signum)
	e.endCommands(groups, awaited)
	if len(awaited) > 0 {
		if _, idle := e.waiting(); idle != nil {
			<-idle // however long it takes: Cmd.Outlast
		}
	}
	exit := 128 + signum
	if signum == signumINT {
		// The commands were waited for, within the limits above, so the watcher has what they sent. This process's own copy may still be to come.
		if died := e.watcher.diedOf(); died != 0 {
			exit = 128 + int(died)
		}
	}
	for _, p := range e.Run() {
		fmt.Fprintf(w.Stderr, "%s: panic at exit: %s\n", program, p)
	}
	return exit
}

// StopCommands ends the commands that Worlds run, all Worlds side by side, as a signal to their process does: TERM, and KILL after the grace. From
// its first line no command of any of them starts, and their Run, Lock and Sleep never return. It runs no exit function and releases no
// lock, also stops a command with Outlast, and takes a World that was stopped before. It is for a process that then ends.
func StopCommands(worlds []World) {
	for _, w := range worlds {
		if w.exits != nil {
			w.exits.stop()
		}
	}
	var ends sync.WaitGroup
	for _, w := range worlds {
		if w.exits != nil {
			ends.Go(func() {
				groups, _ := w.exits.waiting()
				w.exits.endCommands(groups, nil)
			})
		}
	}
	ends.Wait()
}

// endCommands sends TERM to the groups, but those awaited, and returns when no command is listed any more, or when the time for it has
// passed. What is still listed after the grace gets KILL, one with EndsOwn after lateKill.
func (e *Exits) endCommands(groups, awaited []int) {
	send := func(sig syscall.Signal, late bool, groups []int) {
		for _, g := range groups {
			if !slices.Contains(awaited, g) && (sig == syscall.SIGTERM || e.late(g) == late) {
				e.signal(g, int(sig))
			}
		}
	}
	// Each command's own Run kills what is left of its group and waits until the group is gone before it
	// counts as ended, so "none is running" below means no process of any of them is left, but for what one in this
	// process's own group has started.
	over := func(most time.Duration) bool {
		_, idle := e.waiting()
		if idle == nil {
			return true
		}
		select {
		case <-idle:
			return true
		case <-time.After(most):
			return false
		}
	}
	send(syscall.SIGTERM, false, groups)
	if over(termGrace()) {
		return
	}
	// Still listed: the Run of each has not finished with it.
	live, _ := e.waiting()
	send(syscall.SIGKILL, false, live)
	if slices.ContainsFunc(live, func(g int) bool { return e.late(g) }) {
		if over(lateKill() - termGrace()) {
			return
		}
		live, _ = e.waiting()
		send(syscall.SIGKILL, true, live)
	}
	over(groupGoneWait + termGrace())
}

func signalGroup(pgid, sig int) { syscall.Kill(-pgid, syscall.Signal(sig)) }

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
	awaitGroup(pgid, groupGoneWait)
}

// awaitGroup waits until a group is gone, or nothing that this process can signal is left of it, and no longer than most.
func awaitGroup(pgid int, most time.Duration) {
	deadline := time.Now().Add(most)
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

// InputHeld reports whether standard input may stay open for ever with nothing to come: a terminal, a socket (what an
// agent's shell gives its commands), or any other device but the null one. A file, a pipe and the null device are read
// to their end, and so is a reader that is no file.
func InputHeld(w World) bool {
	f, ok := w.Stdin.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	if err != nil {
		return false // the read gives the error
	}
	if st.Mode()&fs.ModeSocket != 0 {
		return true
	}
	if st.Mode()&fs.ModeCharDevice == 0 {
		return false
	}
	null, err := os.Stat(os.DevNull)
	return err != nil || !os.SameFile(st, null)
}

// outStream is a standard stream of the process. When its reader has gone, the first write that fails stops the
// verb's World at once and has the runner end the process: nobody hears the answer, so the verb's commands must
// not run on, nor what it made stay behind. The write itself returns its error.
type outStream struct {
	file *os.File
	e    *Exits
}

// Once a signal has come nobody may be left to read, and a further signal is not looked at while the exit functions
// run: from then on a print waits for its reader for termGrace at most. One that waits already when the signal comes
// is given up too, for an exit function may wait for what the verb holds at that print. After a print that was given
// up the stream's later ones are not made, unless it is one that the verb began before the signal: the exit
// functions may not have spoken then. Before a signal a print waits for as long as its reader takes.
func (o outStream) Write(p []byte) (int, error) {
	came, ending := o.e.cameToPrint()
	if ending && o.e.unread(o.file, false) {
		return 0, errUnread
	}
	type answer struct {
		n   int
		err error
	}
	text, done := append([]byte{}, p...), make(chan answer, 1)
	go func() {
		n, err := o.write(text)
		done <- answer{n, err}
	}()
	select {
	case a := <-done:
		return a.n, a.err
	case <-came:
	}
	select {
	case a := <-done:
		return a.n, a.err
	case <-printAfter(termGrace()):
		select {
		case a := <-done: // made after all
			return a.n, a.err
		default:
		}
		if ending {
			o.e.unread(o.file, true)
		}
		return 0, errUnread
	}
}

// errUnread is the answer of a print that was given up after a signal.
var errUnread = errors.New("a signal came and nobody reads the output")

// printAfter is the timer of a print after a signal. A test sets it.
var printAfter = time.After

func (o outStream) write(p []byte) (int, error) {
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
		ChangeTime: sysTime(st.Sys(), "Ctimespec", "Ctim"),
		IsDir:      st.IsDir(),
		IsRegular:  st.Mode().IsRegular(),
		IsLink:     st.Mode()&os.ModeSymlink != 0,
		Mode:       uint32(st.Mode().Perm()),
	}
}

// accessTime reads the access time out of what the system said about a file. The field is named Atimespec
// on macOS and Atim on Linux; it is found by name, so that this file, the only one that may ask the
// system, needs no copy per system. Anything else is the zero time.
func accessTime(sys any) time.Time { return sysTime(sys, "Atimespec", "Atim") }

// sysTime is the time in the first field there is of these names.
func sysTime(sys any, names ...string) time.Time {
	v := reflect.ValueOf(sys)
	if v.Kind() == reflect.Pointer && !v.IsNil() {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return time.Time{}
	}
	for _, name := range names {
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
	tmp, err := os.CreateTemp(dir, tempFilePattern(leaf))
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

var lateKillNanos atomic.Int64 // from the signal on

func init() {
	termGraceNanos.Store(int64(2 * time.Second))
	lateKillNanos.Store(10 * termGraceNanos.Load())
}

func termGrace() time.Duration { return time.Duration(termGraceNanos.Load()) }

// lateKill is how long after a signal a command with EndsOwn is killed. A command that it ends takes one grace, and the KILL after it.
func lateKill() time.Duration { return time.Duration(lateKillNanos.Load()) }

// idleNow and idleAfter are the clock and the timer of a command's Idle time. A test sets them, so that no
// verdict about idle time hangs on how fast a command writes on a busy machine.
var (
	idleNow   = time.Now
	idleAfter = time.After
)

// timeoutAfter is the timer of a command's Timeout. A test sets it, so that a Timeout passes once the command has
// done what the test is about.
var timeoutAfter = time.After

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

// sizeSeen is the OutputFile of a command with an Idle. The command writes it by itself, so another size than at the
// last look is all that shows it at work. The open file is asked, not its name, which the command can take away.
// Both functions do nothing on nil.
type sizeSeen struct {
	f    *os.File
	size int64
}

// look has the idle time start again when the size has moved. A size that cannot be read has not.
func (s *sizeSeen) look(seen *idleSeen) {
	if s == nil {
		return
	}
	if st, err := s.f.Stat(); err == nil && st.Size() != s.size {
		s.size = st.Size()
		seen.touch(idleNow())
	}
}

func (s *sizeSeen) close() {
	if s != nil && s.f != nil {
		s.f.Close()
	}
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
var errOutputFile = errors.New("a command with an OutputFile takes no Stdin, Stdout or Stderr")

// errGroupIdle is Out.Err for a Cmd whose Group stands beside an Idle and no OutputFile.
var errGroupIdle = errors.New("a command that shares its group's signals takes no Idle without an OutputFile")

// errToOutputEnd is Out.Err for a Cmd whose ToOutputEnd stands beside a field it cannot be kept with.
var errToOutputEnd = errors.New("a command read to its output's end takes no OutputFile or Idle")

// commandGroups is where a signal reaches a command: the group it was started in, and the one it may have made for itself, whose
// number is its own (timeout does, where it does not lead one already). In this order, so that a command that leaves the first
// meanwhile gets a signal in the second. Where it leads the group it was started in, that is one.
// A number is taken out once nothing is left of its group: it may be another command's by then.
type commandGroups struct {
	mu   sync.Mutex
	live []int
}

func (g *commandGroups) numbers() []int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.live)
}

func (g *commandGroups) signal(sig syscall.Signal) {
	for _, n := range g.numbers() {
		syscall.Kill(-n, sig) // no such group: the command made none
	}
}

// gone takes out the groups with nothing left in them, and returns them. It is for a command that has ended, which can no longer make a
// group, and for the groups of a Stop, which are there already.
func (g *commandGroups) gone() (gone []int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.live = slices.DeleteFunc(g.live, func(n int) bool {
		if !errors.Is(syscall.Kill(-n, 0), syscall.ESRCH) {
			return false
		}
		gone = append(gone, n)
		return true
	})
	return gone
}

// furtherGroups is those of a Stop's groups that may be signalled: not the command's own, which Run ends itself, and not this process's. Minus 1 is
// every process there is, and minus 0 this process's group.
func furtherGroups(also, commands []int, own int) []int {
	return slices.DeleteFunc(slices.Clone(also), func(n int) bool { return n < 2 || n == own || slices.Contains(commands, n) })
}

// end sends the groups TERM, and KILL once over says so to what is left of them, whose numbers it returns. A group is taken out at the first look
// that finds nothing in it, and there is one every groupLook, so no signal goes to a number that came to another group later. What that does not see
// is a group that empties and whose number is given out again within one groupLook; the comment there says how long the system takes.
//
// These groups are in no list of Exits. A signal that ends this process meanwhile ends what the command left in its own groups, and not these.
func (g *commandGroups) end(over <-chan time.Time) (killed []int) {
	g.gone()
	g.signal(syscall.SIGTERM)
	for g.gone(); len(g.numbers()) > 0; g.gone() {
		select {
		case <-over:
			g.gone()
			killed = g.numbers()
			g.signal(syscall.SIGKILL)
			return killed
		case <-time.After(groupLook):
		}
	}
	return nil
}

// outputEnd is a command's output read until everything that holds it has closed it. The command itself is collected
// as soon as it ends, since a child it left may wait for just that; this process has the pipes itself and reads on.
type outputEnd struct {
	e      *Exits
	groups *commandGroups
	bound  time.Duration // how long after the command's end its output is read; 0: to its end
	freed  func(n int)   // called when nothing is left of group n, while a signal still waits for this command
	from   []*os.File
	copied sync.WaitGroup
	mu     sync.Mutex
	err    error // the first a copy met
}

// start starts cmd with a pipe for each of its streams that is not a file, and one for both where they go to the
// same place, so that they stay in the order written.
func (o *outputEnd) start(cmd *exec.Cmd, start func(*exec.Cmd) error) error {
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
	if err := start(cmd); err != nil {
		o.cut()
		return err
	}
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

// wait is the command's own wait, answered once its output has ended or was cut. From the command's own end, or the
// grace after it where a child still holds its input, it looks for the end of the command's groups. No process is given
// a number that is still a group's, so the number is the command's until that end, and from the look that finds it no
// signal is sent to it.
func (o *outputEnd) wait(own func() error) error {
	err := own()
	if o.bound > 0 {
		defer time.AfterFunc(o.bound, o.cut).Stop()
	}
	read := make(chan struct{})
	go func() {
		o.copied.Wait()
		close(read)
	}()
	for reading := true; reading; {
		for _, n := range o.groups.gone() {
			o.freed(n)
			if o.e != nil {
				o.e.ended(n) // a signal has nothing of it to stop, so it does not wait for the reading
			}
		}
		select {
		case <-read:
			reading = false
		case <-time.After(groupLook):
		}
	}
	if err != nil || o.bound > 0 && errors.Is(o.err, os.ErrClosed) { // cut: what it had written by then is its output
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
// so nothing here copies its output and its Wait waits for no one but the command. A watch that is not nil is given the file.
func startInto(cmd *exec.Cmd, path string, watch *sizeSeen, start func(*exec.Cmd) error) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if watch != nil {
		watch.f = f // closed by watch.close
	} else {
		defer f.Close() // this process's own; the command has its copy
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, f, f
	return start(cmd)
}

// lentTerminal is the terminal of a command that writes to it, which has it while it is in front there. A command is
// in a process group of its own, and the terminal stops a group that is not in front when it reads the terminal or
// changes its settings: a pager would never end. In front, the command also gets what the terminal sends (INT and QUIT
// from the keyboard, HUP, a stop), and this process does not; follow and endedBy pass on what it has to know.
type lentTerminal struct {
	fd   uintptr
	seen chan os.Signal // a child of this process stopped, went on or ended
	cont chan os.Signal // this process was continued
	// front says the command was put in front and did not stop there since. Until then the terminal is not this
	// process's to take back.
	front atomic.Bool
	// asked: this process asked for its own stop, and was not continued since. Of the main loop alone.
	asked bool
	// sent: a SIGCONT was sent to the command, so one can have been lost (sendAgain). Of the main loop alone.
	sent bool
	// The command is in a group that a process of ours leads, the watcher (runWatcher), as a script leads the group of
	// the commands it runs. In front, the terminal's keys reach that group and not this process. The watcher dies of a quit key
	// or a hangup, and else ends when its input, hold, does. got is the signal it got. It is ready before the group is in front.
	watcher *exec.Cmd
	hold    io.Closer
	first   chan byte      // the first byte it says, or closed
	noted   int            // how many it said after that
	before  bool           // the watcher ended before Run's own TERM at a Timeout, else false
	died    syscall.Signal // what it died of, else 0; for passOn
	dead    chan struct{}  // closed when it has ended, by itself or ended by unwatch
	reaped  chan struct{}  // closed when the watcher was waited for
	got     syscall.Signal
	// group is the command's own. With one that shares, the watcher tells every other signal to the group too, and there
	// may be no terminal: fd is then noTerminal.
	group GroupSignals
	gate  *startGate // where the command waits until all that is done
	pid   int        // the command's
	// command is the command itself, for a signal that must not reach another process with its number.
	command *os.Process
	// groups is where a signal reaches the command. Its own number there is that of a group only it can have made.
	groups *commandGroups
	// itsOwn: the command had put a group of its own in front when it stopped.
	itsOwn bool
	// apart: the command gets no terminal, though this process has one. It cannot be in a session of its own, since it joins the
	// watcher's group, so the gate gives the terminal up.
	apart bool
}

// noTerminal is the fd of a command that is watched and lent no terminal.
const noTerminal = ^uintptr(0)

// lendTerminal says whether cmd, not started yet, is lent the terminal one of its streams is. When this process is not in
// front there itself (started in the background, or with another of its commands in front), the command is not either:
// follow sees to it once it needs the terminal, and brought once this process is in front. It returns nil, and changes
// nothing, when neither stream is this process's own terminal, or when its own standard output is not the terminal: a
// pager it writes to is then in its group, and would lose the terminal with it.
func lendTerminal(cmd *exec.Cmd) *lentTerminal {
	f := lentStream(cmd)
	if f == nil {
		return nil
	}
	l := &lentTerminal{fd: f.Fd(), seen: make(chan os.Signal, 1), cont: make(chan os.Signal, 1)}
	signal.Notify(l.seen, syscall.SIGCHLD)
	signal.Notify(l.cont, syscall.SIGCONT)
	return l
}

// lentStream is the stream of cmd that lendTerminal lends it the terminal for, or nil.
func lentStream(cmd *exec.Cmd) *os.File {
	if g, ok := terminalGroup(os.Stdout.Fd()); !ok || g == 0 {
		return nil
	}
	for _, s := range []io.Writer{cmd.Stdout, cmd.Stderr} {
		f, ok := s.(*os.File)
		if !ok || f == nil {
			continue
		}
		if g, ok := terminalGroup(f.Fd()); ok && g != 0 {
			return f
		}
	}
	return nil
}

// changed gives seen and cont, or nil, which is never ready, when the command is not watched. cont is nil when it is lent no terminal.
func (l *lentTerminal) changed() (seen, cont <-chan os.Signal) {
	if l == nil {
		return nil, nil
	}
	return l.seen, l.cont
}

// look is how often a process that is not in front looks whether it is there now.
const look = 50 * time.Millisecond

// behind is ready after a while when the command is not in front. A shell that brings a running job in front only gives
// it the terminal, and no signal tells the job.
func (l *lentTerminal) behind() <-chan time.Time {
	if l == nil || l.fd == noTerminal || l.front.Load() {
		return nil
	}
	return time.After(look)
}

// brought puts the command in front when this process is there now.
func (l *lentTerminal) brought(pgid int) {
	if g, ok := terminalGroup(l.fd); ok && g == syscall.Getpgrp() {
		l.resume(pgid)
	}
}

func (l *lentTerminal) done() {
	if l != nil {
		signal.Stop(l.seen)
		signal.Stop(l.cont)
	}
}

// start starts the watcher, and cmd in its group at a gate, where it waits for lend. When either cannot be started, cmd is not:
// under a shell no command has the terminal without the shell noticing the quit key, and this process could not notice it.
func (l *lentTerminal) start(cmd *exec.Cmd) error {
	nul := func(s string) bool { return strings.IndexByte(s, 0) >= 0 }
	if l == nil || cmd.Err != nil || slices.ContainsFunc(cmd.Env, nul) { // which Start refuses, as the command's own fault
		return cmd.Start()
	}
	path, dir := cmd.Path, cmd.Dir
	l.gate = gated(cmd)
	if l.apart {
		cmd.Args[0] = gateApartName
	}
	err := cmd.Err
	if err == nil {
		err = l.watch()
	}
	if err == nil {
		cmd.SysProcAttr.Pgid = l.watcher.Process.Pid
		if err = cmd.Start(); err == nil {
			l.pid, l.command = cmd.Process.Pid, cmd.Process
			return nil
		}
		l.watcher.Process.Kill()
		l.collect()
		<-l.reaped
	}
	l.gate.none()
	// Its directory and a zero byte in an argument are the command's own faults, and are told as without a gate.
	if e := noDirectory(dir); e != nil {
		return &os.PathError{Op: "fork/exec", Path: path, Err: e}
	}
	if errors.Is(err, syscall.EINVAL) {
		return &os.PathError{Op: "fork/exec", Path: path, Err: syscall.EINVAL}
	}
	return l.gate.refused(err)
}

// noDirectory says why no program can be started in dir; "" is this process's own.
func noDirectory(dir string) error {
	if dir == "" {
		return nil
	}
	if st, err := os.Stat(dir); err == nil && !st.IsDir() {
		return syscall.ENOTDIR
	}
	return syscall.Access(dir, 1) // 1: it may be entered
}

// startGate holds a command between its start and its first instruction. The watcher has to be ready before a key can reach
// the group, and the group in front before the command touches the terminal. So this program is started in the command's place (runGate); it becomes the command, the same
// process, when it reads a byte from open. fail gets a "+" right before that, and then the error number of a command that
// could not be started.
type startGate struct {
	path             string
	open, fail       *os.File   // this process's ends
	openRead, failTo *os.File   // the gate's
	kept             []*os.File // copies of the files the command inherits
	why              error      // why lend did not let the command go
}

// The names, in place of its own as the first argument, that this program is started with as the gate and the watcher. A
// change of what either is told or answers changes its name too: the file may be another build's by the time it is started.
const (
	gateName      = "ai-dlc: a command waits for its terminal"
	gateApartName = "ai-dlc: a command waits, to be without a terminal"
	watcherName   = "ai-dlc: waits for a signal of its group"
)

// What the watcher tells, its one argument.
const (
	watchKeys  = "QUIT and HUP"
	watchGroup = "all"
	watchRun   = "all, at each question" // groupWatcher
)

// gated puts the gate in the place of cmd, not started yet. The gate's own files come after the last one the command
// inherits, each of which keeps its number.
func gated(cmd *exec.Cmd) *startGate {
	g := &startGate{path: cmd.Path}
	self, err := os.Executable()
	if err == nil {
		g.openRead, g.open, err = os.Pipe()
	}
	if err == nil {
		g.fail, g.failTo, err = os.Pipe()
	}
	if err == nil {
		g.kept, err = inherited()
	}
	cmd.Err = err // Start answers with the error
	cmd.Path, cmd.Args = self, append([]string{gateName, strconv.Itoa(3 + len(g.kept)), cmd.Path}, cmd.Args...)
	cmd.ExtraFiles = append(g.kept[:len(g.kept):len(g.kept)], g.openRead, g.failTo)
	return g
}

// inherited gives copies of the files, from number 3 on, that a program started here gets because this process was started
// with them, each in its number's place; nil is one it does not get. A file another goroutine is just making looks like
// one of them until it is marked, which is done under the lock taken here.
func inherited() (files []*os.File, err error) {
	syscall.ForkLock.Lock()
	defer syscall.ForkLock.Unlock()
	d, err := os.Open("/dev/fd")
	if err != nil {
		return nil, err
	}
	defer d.Close()
	open, err := d.Readdirnames(-1) // the names alone: the system does not say of each of them what it is
	if err != nil {
		return nil, err
	}
	for _, name := range open {
		n, err := strconv.Atoi(name)
		if err != nil || n < 3 {
			continue
		}
		flags, _, e := syscall.Syscall(syscall.SYS_FCNTL, uintptr(n), syscall.F_GETFD, 0)
		if e != 0 || flags&syscall.FD_CLOEXEC != 0 {
			continue
		}
		c, _, e := syscall.Syscall(syscall.SYS_FCNTL, uintptr(n), syscall.F_DUPFD_CLOEXEC, 3)
		if e != 0 {
			return files, e
		}
		for len(files) <= n-3 {
			files = append(files, nil)
		}
		files[n-3] = os.NewFile(c, name)
	}
	return files, nil
}

// started closes the gate's own ends here, once it has them or was not started.
func (g *startGate) started() {
	g.openRead.Close()
	g.failTo.Close()
	for _, f := range g.kept {
		f.Close() // nil too
	}
}

// none closes all of a gate that was not started.
func (g *startGate) none() {
	g.started()
	g.open.Close()
	g.fail.Close()
}

// refused is the error of a command that was not started because this program could not start itself. It is not the
// system's own error: that would say something of the command's file.
func (g *startGate) refused(why error) error {
	next := "run it again"
	if errors.Is(why, syscall.E2BIG) {
		next = "run it again with fewer arguments"
	}
	if e := (*os.PathError)(nil); errors.As(why, &e) {
		why = e.Err
	}
	return fmt.Errorf("%s was not started: this program could not start itself to watch over it (%v); %s", ShownName(g.path), why, next)
}

// errEnded is why the gate or the watcher is not there though it was started.
var errEnded = errors.New("it ended or did not answer, or another program is in its place")

// ended is called when the command was waited for: err, or what kept the command from being started.
func (g *startGate) ended(err error) error {
	g.open.Close()
	b, _ := io.ReadAll(g.fail)
	g.fail.Close()
	number, gone := strings.CutPrefix(string(b), "+")
	if n, e := strconv.Atoi(number); e == nil {
		return &os.PathError{Op: "fork/exec", Path: g.path, Err: syscall.Errno(n)}
	}
	if gone {
		return err
	}
	if g.why == nil {
		g.why = errEnded
	}
	return g.refused(g.why)
}

func init() {
	if len(os.Args) > 3 && (os.Args[0] == gateName || os.Args[0] == gateApartName) {
		runGate(os.Args[1], os.Args[2], os.Args[3:], os.Args[0] == gateApartName)
	}
	if len(os.Args) == 2 && os.Args[0] == watcherName {
		runWatcher(os.Args[1])
	}
	noteCopy()
}

// runGate is the gate: it waits, then becomes the command. first is the number of its file open, and fail is the next.
// With no byte, whoever started it is gone or does not let the command run.
func runGate(first, path string, args []string, apart bool) {
	n, err := strconv.Atoi(first)
	if err != nil {
		os.Exit(127)
	}
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGQUIT)
	go func() { // the watcher tells it; without this the Go runtime writes all its stacks to the terminal
		<-quit
		os.Exit(128 + int(syscall.SIGQUIT))
	}()
	open, fail := os.NewFile(uintptr(n), "open"), os.NewFile(uintptr(n+1), "fail")
	syscall.CloseOnExec(n)
	syscall.CloseOnExec(n + 1)
	if n, _ := open.Read(make([]byte, 1)); n == 1 {
		if apart {
			leaveTerminal()
		}
		if _, err := fail.WriteString("+"); err != nil {
			os.Exit(127)
		}
		if n, ok := syscall.Exec(path, args, os.Environ()).(syscall.Errno); ok {
			fmt.Fprint(fail, int(n))
		}
	}
	os.Exit(127)
}

// runWatcher becomes the watcher: a program that dies of the signals named by of, except that it notes an interrupt and stays, for
// another signal may follow, and that ignores the others a terminal sends, but for the stop key (stopped). It says "\1" once all that
// holds. When its input ends it says "i" for each interrupt it noted, and ends: a signal sent before that end is never overtaken by it.
// The one of a whole run says "i" at once, and a dot for each line it is given.
// A hangup or an interrupt it ignored before, under nohup, it ignores still.
func runWatcher(of string) {
	signal.Ignore(syscall.SIGTTIN, syscall.SIGTTOU)
	says := `trap 'printf i' INT; printf '\1'; read -r x; :`
	switch of {
	case watchKeys:
		signal.Ignore(syscall.SIGINT, syscall.SIGTERM) // bash cannot trap what it was started to ignore
	case watchGroup:
	case watchRun:
		says = `trap 'printf i' INT; printf '\1'; while read -r x; do printf .; done`
	default:
		os.Exit(127)
	}
	syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{})
	syscall.Exec("/bin/bash", []string{"bash", "-c", says}, nil)
	os.Exit(127)
}

// lend waits until the watcher is ready; then it puts the group pgid, which the watcher leads, in front if this process is there
// still, and lets the command go on from its gate. Until the group is in front a key reaches this process. Without a
// watcher it does not let the command go (ended).
func (l *lentTerminal) lend(pgid int) {
	if l == nil {
		return
	}
	l.gate.started()
	if l.gate.why = l.ready(); l.gate.why != nil {
		l.gate.open.Close()
		return
	}
	if g, ok := terminalGroup(l.fd); ok && g == syscall.Getpgrp() {
		l.front.Store(true)
		setTerminalGroup(l.fd, pgid)
	}
	l.gate.open.Write([]byte{1})
}

// watcherLimit is how long a watcher has to show that it is ready; then it is killed, and the command does not run.
var watcherLimit = 30 * time.Second

// watcherFile is the program that is started as the watcher.
var watcherFile = os.Executable

// watch starts the watcher as the leader of a new group. It is waited for only once the command has ended (collect): until then
// no other group is given the number.
func (l *lentTerminal) watch() error {
	self, err := watcherFile()
	if err != nil {
		return err
	}
	w := exec.Command(self)
	of := watchKeys
	if l.group != GroupApart {
		of = watchGroup
	}
	w.Args = []string{watcherName, of}
	w.Dir, w.Env = "/", []string{}
	w.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	hold, err := w.StdinPipe()
	if err != nil {
		return err
	}
	back, err := w.StdoutPipe()
	if err != nil {
		hold.Close()
		return err
	}
	if err := w.Start(); err != nil { // which closes the pipes
		return err
	}
	l.watcher, l.hold, l.reaped = w, hold, make(chan struct{})
	l.first, l.dead = make(chan byte, 1), make(chan struct{})
	go func() {
		b := []byte{0}
		if n, _ := back.Read(b); n == 1 {
			l.first <- b[0]
		}
		close(l.first)
		more, _ := io.ReadAll(back)
		l.noted = len(more)
		l.died = syscall.Signal(killedBy(w.Process.Pid)) // its output ends a moment before it does
		close(l.dead)
	}()
	return nil
}

// ready waits until the watcher says that it is. The command waits at its gate and the group is not in front, so the terminal does
// not stop the watcher before that.
func (l *lentTerminal) ready() error {
	limit := time.AfterFunc(watcherLimit, func() { l.watcher.Process.Kill() })
	b := <-l.first
	// Another program may write something too. Past the limit the watcher is killed, also one that has just answered.
	if !limit.Stop() || b != 1 {
		l.watcher.Process.Kill()
		return errEnded
	}
	return nil
}

// passOn is called when the watcher is dead. A command that has made itself a group did not get what the watcher died of: it gets
// it now, so that the program does not wait for it with nobody told.
func (l *lentTerminal) passOn() {
	if l.died == 0 || l.group == GroupApart && l.died != syscall.SIGQUIT && l.died != syscall.SIGHUP {
		return
	}
	if slices.Contains(l.groups.numbers(), l.pid) {
		syscall.Kill(-l.pid, l.died) // no such group: the command made none, and got the signal itself
		if syscall.Kill(-l.pid, syscall.SIGCONT) == nil {
			l.sent = true
		}
	}
}

// collect has the watcher waited for, once the command has ended: a dead watcher does not keep its group there from then on.
func (l *lentTerminal) collect() {
	if l == nil || l.watcher == nil {
		return
	}
	go func() {
		<-l.dead
		l.watcher.Wait()
		if l.got = diedOf(l.watcher.ProcessState); l.got == 0 && l.noted > 0 {
			l.got = syscall.SIGINT
		}
		close(l.reaped)
	}()
}

// unwatch ends the watcher, once the command itself has ended. It is not killed: a signal it was sent before is the one
// it tells. This runs beside the main loop, so it has a channel of its own and leaves that loop's fields alone.
func (l *lentTerminal) unwatch() {
	if l == nil || l.watcher == nil {
		return
	}
	changed := make(chan os.Signal, 1)
	signal.Notify(changed, syscall.SIGCHLD) // before the first continue: word of a stop that this one came too early for is not missed
	defer signal.Stop(changed)
	l.hold.Close()
	w := l.watcher.Process
	w.Signal(syscall.SIGCONT) // with its group stopped by a SIGSTOP, it would not see its input end
	for {
		select {
		case <-l.reaped:
			return
		case <-changed:
			if isLost(w.Pid) || isStopped(w.Pid) {
				w.Signal(syscall.SIGCONT)
			}
		}
	}
}

// beforeStop ends the watcher's wait and waits for its end before Run stops the group at a Timeout, and says it ended
// before the limit's own TERM.
func (l *lentTerminal) beforeStop() bool {
	if l == nil || l.watcher == nil || l.group == GroupApart || l.gate.why != nil {
		return false
	}
	changed := make(chan os.Signal, 1)
	signal.Notify(changed, syscall.SIGCHLD) // before the first continue, as in unwatch
	defer signal.Stop(changed)
	l.hold.Close()
	w := l.watcher.Process
	w.Signal(syscall.SIGCONT) // a stopped watcher would not see its input end
	for waiting := true; waiting; {
		select {
		case <-l.dead:
			waiting = false
		case <-changed:
			if isLost(w.Pid) || isStopped(w.Pid) {
				w.Signal(syscall.SIGCONT)
			}
		}
	}
	return true
}

// endedBy is the signal this process ends with after its command, else 0: one the command died of in front, or a quit
// or a hangup its group got, whatever the command did with it. A shell script waiting for a command dies of those two
// itself, but of the interrupt only when the command did. For a command that shares its group's signals it is any that the
// group got (GroupSignals); stopped says that Run ended the group itself, with TERM and KILL, and before says that the
// watcher ended before that TERM at a Timeout, so its own signal (got, from the watcher's ProcessState, right on every system)
// stands in place of the time limit.
func (l *lentTerminal) endedBy(st *os.ProcessState, stopped bool) syscall.Signal {
	if sig := terminalSignal(st); sig != 0 && l.front.Load() {
		return sig
	}
	switch l.got {
	case 0, syscall.SIGQUIT, syscall.SIGHUP:
		return l.got
	case syscall.SIGINT:
		if l.group != GroupSharedINT && diedOf(st) != syscall.SIGINT {
			return 0
		}
	case syscall.SIGTERM, syscall.SIGKILL:
		if stopped && !l.before {
			return 0
		}
	}
	if l.group == GroupApart || l.gate.why != nil { // why: the watcher's limit killed it, or it was another program
		return 0
	}
	return l.got
}

// takeBack puts this process's group in front again when the command's group pgid still is, or a group with
// nothing left in it. Any other group there was put there by someone else, a shell that took its terminal
// back, and stays.
func (l *lentTerminal) takeBack(pgid int) {
	if l == nil || !l.front.Load() {
		return
	}
	own := syscall.Getpgrp()
	g, ok := terminalGroup(l.fd)
	if ok && g != own && (g == pgid || g == l.pid || errors.Is(syscall.Kill(-g, 0), syscall.ESRCH)) {
		setTerminalGroup(l.fd, own)
	}
}

// follow is called when a child of this process changed. When it is the command that stopped, and this process is
// not in front, this process's group stops as well, as it would had the terminal stopped them both: the shell
// that started it has its terminal back and can continue it. Continued, or in front all along, it puts the
// command in front if it is there itself, and lets it go on (resume). A command that stopped because this process is
// in the background so gets the terminal once this process does.
func (l *lentTerminal) follow(pgid int) {
	if l.asked {
		return // word of the same stop, or of another child, and the continue is still to come
	}
	if !l.stopped() {
		l.sendAgain()
		return
	}
	own := syscall.Getpgrp()
	if g, _ := terminalGroup(l.fd); g != own {
		if g != pgid && g != l.pid && isChild(g) {
			return // another command of this process has the terminal, and is not to lose it
		}
		if g == pgid || g == l.pid {
			l.itsOwn = g == l.pid
		}
		l.takeBack(pgid)
		l.front.Store(false)
		l.asked = true
		syscall.Kill(0, syscall.SIGTSTP)
		if g, _ := terminalGroup(l.fd); g != own {
			return // in the background: a continue, or the look that finds this process in front, makes it worth another try
		}
		// The system stops no group that nobody could continue, nor one that ignores it.
		select {
		case <-l.cont:
		case <-time.After(notStopped):
		}
	}
	l.resume(pgid)
}

// resume is called when this process was continued, by follow, and by brought. It puts the command in front if this process is there,
// stopped or not: the shell that brought the job back meant both. In the background a stopped command goes on, and is
// stopped again once it needs the terminal.
func (l *lentTerminal) resume(pgid int) {
	l.asked = false
	if !isChild(l.pid) {
		return // it was collected: its group may be gone
	}
	if g, ok := terminalGroup(l.fd); ok && g == syscall.Getpgrp() {
		l.front.Store(true)
		if l.itsOwn && l.left() { // as an interactive shell has; timeout has not
			setTerminalGroup(l.fd, l.pid)
		} else {
			setTerminalGroup(l.fd, pgid)
		}
		l.goOn(pgid)
	} else if l.stopped() {
		l.goOn(pgid)
	} else {
		l.sendAgain()
	}
}

// left says that the command has a group of its own now, not the one the watcher leads.
func (l *lentTerminal) left() bool {
	g, err := syscall.Getpgid(l.pid)
	return err == nil && g == l.pid && slices.Contains(l.groups.numbers(), g)
}

// stopped says that the command stopped, or that the terminal stopped the group it has left: a script is in that one.
func (l *lentTerminal) stopped() bool {
	return isStopped(l.pid) || l.left() && isStopped(l.watcher.Process.Pid)
}

// goOn continues the command, also where it has left the group.
func (l *lentTerminal) goOn(pgid int) {
	l.sent = true
	syscall.Kill(-pgid, syscall.SIGCONT)
	syscall.Kill(-l.pid, syscall.SIGCONT)
}

// sendAgain sends the command, and the watcher, another SIGCONT when the last was lost (isLost). The system tells of a stop once the process
// is suspended, so this is called at each SIGCHLD. It goes to that process alone: another in its group may be stopped on purpose.
func (l *lentTerminal) sendAgain() {
	if !l.sent {
		return
	}
	again := func(p *os.Process) {
		// In this order: one that stops after the first answer reads as stopped in the second.
		if isLost(p.Pid) && !isStopped(p.Pid) {
			p.Signal(syscall.SIGCONT)
		}
	}
	again(l.command)
	if l.watcher != nil {
		again(l.watcher.Process)
	}
}

// notStopped is how long this process, having asked for its own stop, runs on before it takes the stop as refused.
// A stop holds the time too: what comes after it is right either way.
const notStopped = 200 * time.Millisecond

// terminalSignal is the signal a command died of when it is one the terminal ends its front group with, else 0.
// This process was not in front and did not get it.
func terminalSignal(st *os.ProcessState) syscall.Signal {
	switch s := diedOf(st); s {
	case syscall.SIGINT, syscall.SIGQUIT, syscall.SIGHUP:
		return s
	}
	return 0
}

// diedOf is the signal a process died of, else 0.
func diedOf(st *os.ProcessState) syscall.Signal {
	if st != nil {
		if ws, ok := st.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return ws.Signal()
		}
	}
	return 0
}

// hasTerminal says whether this process has a controlling terminal, in front there or not.
func hasTerminal() bool {
	f, err := os.OpenFile("/dev/tty", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return false
	}
	f.Close()
	return true
}

// leaveTerminal gives up this process's controlling terminal; its group and its session stay. What it starts has none either.
func leaveTerminal() {
	if f, err := os.OpenFile("/dev/tty", os.O_RDWR|syscall.O_NOCTTY, 0); err == nil {
		syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), syscall.TIOCNOTTY, 0)
		f.Close()
	}
}

// groupWatcher is the watcher of the commands that are in this process's own group (runShared): one for the whole run, in that group
// too. A signal to the group reaches the command, this process and the watcher at once, and the command may have ended before this
// process has taken its own. The watcher has it by then, and is asked before anyone hears how the command ended, and before an INT
// ends this process (endStopped).
type groupWatcher struct {
	starting sync.Mutex // held for the whole of start; mu is not, so nobody who asks waits for a start
	mu       sync.Mutex
	cmd      *exec.Cmd // nil: none runs
	in       io.WriteCloser
	back     io.Reader
	noted    int            // the interrupts it has told of
	died     syscall.Signal // what the last one that was ready died of; 0: none has died, or of no signal
}

// start starts the watcher if none runs, and waits until it is ready.
func (g *groupWatcher) start() error {
	g.starting.Lock()
	defer g.starting.Unlock()
	g.mu.Lock()
	runs := g.cmd != nil
	g.mu.Unlock()
	if runs {
		return nil
	}
	self, err := watcherFile()
	if err != nil {
		return err
	}
	w := exec.Command(self)
	w.Args = []string{watcherName, watchRun}
	w.Dir, w.Env = "/", []string{}
	in, err := w.StdinPipe()
	if err != nil {
		return err
	}
	back, err := w.StdoutPipe()
	if err != nil {
		in.Close()
		return err
	}
	// Sent to the group, these would end this process by the Go runtime's hand, with 2 and no exit function run. Taken and never
	// read: the watcher tells of them.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGABRT, syscall.SIGTRAP, syscall.SIGSYS, syscall.SIGILL, syscall.Signal(7), // 7: EMT here, BUS on Linux
		syscall.SIGFPE, syscall.SIGBUS, syscall.SIGSEGV)
	if err := w.Start(); err != nil { // which closes the pipes
		return err
	}
	limit := time.AfterFunc(watcherLimit, func() { w.Process.Kill() })
	b := []byte{0}
	n, _ := back.Read(b)
	if !limit.Stop() || n != 1 || b[0] != 1 {
		w.Process.Kill()
		w.Wait()
		return errEnded
	}
	g.mu.Lock()
	g.cmd, g.in, g.back = w, in, back
	g.mu.Unlock()
	return nil
}

// ask gives the signal that ended the watcher, or 0, and the number of interrupts it has noted so far. One that an earlier ask found
// dead is told of again. A watcher that ended of no
// signal, which it does not do while its input is open, counts as killed: nobody can say then what the group got.
func (g *groupWatcher) ask() (died syscall.Signal, noted int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.cmd == nil {
		if g.died != 0 {
			return g.died, g.noted
		}
		return syscall.SIGKILL, g.noted
	}
	w, answered := g.cmd, make(chan struct{})
	defer close(answered)
	go func() { // stopped by itself, it would never answer
		for {
			w.Process.Signal(syscall.SIGCONT)
			select {
			case <-answered:
				return
			case <-time.After(look):
			}
		}
	}()
	g.in.Write([]byte{'\n'})
	for b := []byte{0}; ; {
		n, err := g.back.Read(b)
		switch {
		case n == 1 && b[0] == '.':
			return 0, g.noted
		case n == 1 && b[0] == 'i':
			g.noted++
		case err != nil:
			w.Wait()
			g.cmd = nil
			if g.died = diedOf(w.ProcessState); g.died == 0 {
				return syscall.SIGKILL, g.noted
			}
			return g.died, g.noted
		}
	}
}

// diedOf asks the watcher and gives the signal that ended it, also when an earlier ask found it dead; 0 when it runs, never ran, or
// ended of no signal.
func (g *groupWatcher) diedOf() syscall.Signal {
	g.ask()
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.died
}

// runShared runs a command in this process's own group, as a shell script runs its commands. It is for one that is lent no
// terminal while this process has one: in a group of its own, the terminal would stop it for good as soon as it asks a question or
// changes a setting there, and nobody can lend it the terminal then without taking it from a pager that reads this process's
// output. Keys reach the command, this process and that pager alike.
//
// The command is listed as minus its number, and is signalled through its process handle (Exits.signal), never as a group: that
// would be this process's own. What it started lives on after a signal to this process alone, as under a script.
func runShared(c Cmd, cmd *exec.Cmd, cwd string, e *Exits, out, errb *bytes.Buffer) Out {
	cmd.WaitDelay = termGrace()
	before := 0
	if cmd.Err == nil {
		for died := syscall.Signal(1); died != 0; {
			if err := e.watcher.start(); err != nil {
				return Out{Exit: -1, Err: (&startGate{path: cmd.Path}).refused(err)}
			}
			if died, before = e.watcher.ask(); died != 0 {
				e.endAs(int(died)) // between two commands: this process has got it too
				if e.stopped() {
					select {}
				}
			}
		}
	}
	holds := c.Group == GroupShared // until the command itself has ended
	ints := 0
	var heard syscall.Signal
	hear := func() {
		died, noted := e.watcher.ask()
		told := noted > before
		before = noted
		if !holds {
			if heard = died; died == 0 && told {
				heard = syscall.SIGINT
			}
			return
		}
		holds = false
		st, kept := cmd.ProcessState, e.keptINTs()
		ofINT := diedOf(st) == syscall.SIGINT || st.ExitCode() == 128+int(syscall.SIGINT) // the last: a Go program that ended of it
		if died == 0 && told && !ofINT {
			// The command survived it, and so does this process: its own is not to come once it is no longer held. One sent to the
			// watcher alone never comes.
			for limit := time.Now().Add(termGrace()); kept == ints && time.Now().Before(limit); kept = e.keptINTs() {
				time.Sleep(time.Millisecond)
			}
		}
		if died != 0 {
			e.endAs(int(died)) // before an INT can end this process: one the group got first may reach it only now
		}
		late := e.freeINT(kept) // from here on an INT ends this process, if nothing has yet, whatever still holds the command's output
		if heard = died; died == 0 && (late || ofINT && (told || kept > ints)) {
			heard = syscall.SIGINT
			e.endAs(int(heard)) // now: a child it left may hold its output for long yet
		}
	}
	number := 0
	own := func() error {
		err := cmd.Wait()
		e.ended(number) // at once: it is nobody's number now
		if c.Group == GroupShared || c.Group == GroupSharedINT && !c.ToOutputEnd {
			hear() // what a child it left does to the group from here on is no answer of the command's, unless its output is waited for
		}
		return err
	}
	begin, wait := func() error { return startInto(cmd, against(cwd, c.OutputFile), nil, (*exec.Cmd).Start) }, own
	if c.OutputFile == "" {
		toEnd := &outputEnd{e: e, groups: &commandGroups{}}
		if !c.ToOutputEnd {
			toEnd.bound = termGrace()
		}
		begin = func() error { return toEnd.start(cmd, (*exec.Cmd).Start) }
		wait = func() error { return toEnd.wait(own) }
	}
	if err := e.start(func() (int, error) {
		if err := begin(); err != nil {
			return 0, err
		}
		number = -cmd.Process.Pid
		ints = e.ints // start holds the lock
		if holds {
			e.holdINT++
		}
		if e.alone == nil {
			e.alone = map[int]func(int){}
		}
		e.alone[number] = func(sig int) { cmd.Process.Signal(syscall.Signal(sig)) }
		if c.Outlast {
			e.outlast = append(e.outlast, number)
		}
		return number, nil
	}); err != nil {
		return Out{Exit: -1, Err: shownPath(err)}
	}
	noteStart(c.Argv[0])
	werr := wait()
	if heard == 0 && (c.Group == GroupApart || c.ToOutputEnd) {
		hear()
	}
	if heard != 0 {
		e.endAs(int(heard))
	}
	if e.stopped() {
		select {} // the verb does not hear how its command ended
	}
	return answer(cmd, werr, out, errb)
}

// StartsFileEnv names the file in which the commands that Worlds of this process start are counted, for a test run that is measured, and
// in which a reach into the tree that is tested is written down (Starts). Only a test run sets it. A process that has it and cannot
// open the file, or cannot write down a reach, ends with exit 2: its run would be taken for one that reached for nothing.
const StartsFileEnv = "AI_DLC_STARTS_FILE"

// ListMakersEnv, set to a file's path, has package basetest write every test down there that has git make a repository, and refuse none.
const ListMakersEnv = "AI_DLC_LIST_REPOSITORY_MAKERS"

type startsFile struct {
	*os.File
	tree string
}

// starts is that file, open for this process, or nil: the variable is not set.
var starts = sync.OnceValue(func() *startsFile {
	name := os.Getenv(StartsFileEnv)
	if name == "" {
		return nil
	}
	f, err := os.OpenFile(name, os.O_RDWR|os.O_APPEND, 0)
	head := ""
	if err == nil {
		head, err = bufio.NewReader(f).ReadString('\n')
	}
	if err == nil && startsTree(head) == "" {
		err = errors.New("it does not begin with the name of a tree")
	}
	if err != nil {
		startsLost(name, err)
	}
	return &startsFile{f, startsTree(head)}
})

func startsLost(name string, err error) {
	fmt.Fprintf(os.Stderr, "%s, the file %s names, cannot take what this run starts: %v\n", ShownName(name), StartsFileEnv, shownPath(err))
	os.Exit(2)
}

// noteStart counts a command that was started: one byte, g for git.
func noteStart(program string) {
	f := starts()
	if f == nil {
		return
	}
	mark := "."
	if filepath.Base(program) == "git" {
		mark = "g"
	}
	f.WriteString(mark)
}

// noteReach writes down a command that is about to start and reaches into the tree: by the directory it will run in, its program, a word
// of it, or a value of its environment. A PWD that it inherits is not looked at: go test itself sets that to the package's directory.
func noteReach(cmd *exec.Cmd, set []string) {
	f := starts()
	if f == nil {
		return
	}
	in := NewWithin(OSFS(""), f.tree)
	dir := cmd.Dir
	if !strings.HasPrefix(dir, "/") {
		wd, err := os.Getwd()
		if err != nil {
			f.reach("a command whose directory is not known: " + cmd.Path)
			return
		}
		dir = against(wd, dir)
	}
	reaches := func(name string) bool {
		if strings.Contains(name, f.tree) {
			return true
		}
		at, err := in.Find(against(dir, name))
		return err != nil || at.Inside
	}
	if reaches("") {
		f.reach("a command run in it: " + cmd.Path)
		return
	}
	if reaches(cmd.Path) {
		f.reach("a program of it: " + cmd.Path)
		return
	}
	words := append([]string{}, cmd.Args[1:]...)
	for _, kv := range cmd.Env {
		if name, value, _ := strings.Cut(kv, "="); name != "PWD" || slices.Contains(set, kv) {
			words = append(words, value)
		}
	}
	for _, word := range words {
		if slices.ContainsFunc(namesIn(word), reaches) {
			f.reach("a command given a name in it: " + cmd.Path + " " + word)
			return
		}
	}
}

func (f *startsFile) reach(what string) {
	if len(what) > 300 {
		what = what[:300]
	}
	if _, err := f.WriteString("!" + ShownName(what) + "\n"); err != nil {
		startsLost(f.Name(), err)
	}
}

// noteCopy writes down a process of this module that stands in the tree and that go test did not start itself: a copy of the test program,
// which logs none of its reads.
func noteCopy() {
	f := starts()
	if f == nil || slices.ContainsFunc(os.Args, func(a string) bool { return strings.HasPrefix(a, "-test.testlogfile=") }) {
		return
	}
	wd, err := os.Getwd()
	if err == nil {
		var at Place
		if at, err = NewWithin(OSFS(""), f.tree).Find(wd); err == nil && !at.Inside {
			return
		}
	}
	f.reach("a program that stands in it: " + strings.Join(os.Args, " "))
}

func osRun(cwd string, environ func() []string, e *Exits) func(c Cmd) Out {
	return func(c Cmd) Out {
		if len(c.Argv) == 0 {
			return Out{Exit: -1, Err: errors.New("no command")}
		}
		if c.OutputFile != "" && (len(c.Stdin) > 0 || c.Stdout != nil || c.Stderr != nil) {
			return Out{Exit: -1, Err: errOutputFile}
		}
		if c.ToOutputEnd && (c.OutputFile != "" || c.Idle > 0) {
			return Out{Exit: -1, Err: errToOutputEnd}
		}
		if c.Group != GroupApart && c.Idle > 0 && c.OutputFile == "" {
			return Out{Exit: -1, Err: errGroupIdle}
		}
		cmd := exec.Command(c.Argv[0], c.Argv[1:]...)
		cmd.Dir = cwd
		if c.Dir != "" {
			cmd.Dir = against(cwd, c.Dir)
		}
		cmd.Env = commandEnv(environ(), c.Unset, c.Env)
		noteReach(cmd, c.Env)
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
		var file *sizeSeen // with an Idle and an OutputFile: what the command writes does not pass here
		if c.Idle > 0 {
			// Both streams, wherever they go: a byte on either is the command at work.
			seen = &idleSeen{}
			cmd.Stdout = idleWriter{cmd.Stdout, seen}
			cmd.Stderr = idleWriter{cmd.Stderr, seen}
			if c.OutputFile != "" {
				file = &sizeSeen{}
				defer file.close()
			}
		} else {
			cmd.Stdout, cmd.Stderr = commandStream(cmd.Stdout), commandStream(cmd.Stderr)
		}
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		// With a terminal that it is not lent, a command in a group of its own would be stopped for good when it asks there. One that has
		// a limit needs such a group, for the limit ends the group, and so does one with OwnGroup, for a signal does: it gets no terminal,
		// so its question fails at once.
		apart := lentStream(cmd) == nil && hasTerminal()
		if apart && e != nil && c.Timeout == 0 && c.Idle == 0 && !c.OwnGroup && c.Stop == nil && c.Started == nil {
			cmd.SysProcAttr = nil
			return runShared(c, cmd, cwd, e, &out, &errb)
		}
		if apart && c.Group == GroupApart {
			cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // which makes the group too
		}
		// A child that outlives the command and still holds its pipes must not hold Run: once the command
		// itself has ended, its input is given for this long and no longer, and without ToOutputEnd its output is read so.
		cmd.WaitDelay = termGrace()
		pgid := 0 // the group the command is started in, which it leads unless it is watched
		groups := &commandGroups{}
		var lent *lentTerminal
		var toEnd *outputEnd
		wait := func() error {
			err := cmd.Wait()
			lent.collect()
			if toEnd == nil || len(toEnd.from) == 0 {
				lent.takeBack(pgid) // first, so that a quit key reaches the watcher or this process
			}
			if c.Group == GroupApart || !c.ToOutputEnd {
				lent.unwatch()
			}
			if lent != nil {
				err = lent.gate.ended(err)
			}
			return err
		}
		if c.ToOutputEnd || c.Group != GroupApart && c.OutputFile == "" {
			// For a command that shares its group's signals the pipes are read here in any case: the watching has to end with
			// the command itself, and cmd.Wait would say that only once a child it left has closed them.
			toEnd = &outputEnd{e: e, groups: groups}
			if !c.ToOutputEnd {
				toEnd.bound = termGrace()
			}
			own := wait
			wait = func() error {
				err := toEnd.wait(own)
				if c.Group != GroupApart && c.ToOutputEnd {
					lent.unwatch()
				}
				return err
			}
		}
		begin := func() (int, error) {
			if lent = lendTerminal(cmd); lent == nil && c.Group != GroupApart {
				lent = &lentTerminal{fd: noTerminal, seen: make(chan os.Signal, 1)}
				signal.Notify(lent.seen, syscall.SIGCHLD) // for sendAgain alone: passOn continues this command too
			}
			if lent != nil {
				lent.group, lent.groups, lent.apart = c.Group, groups, apart
			}
			start := func() error { return lent.start(cmd) }
			if toEnd != nil {
				start = func() error { return toEnd.start(cmd, lent.start) }
			}
			if c.OutputFile != "" { // opened here, so that a signal that came first leaves the file as it was
				start = func() error { return startInto(cmd, against(cwd, c.OutputFile), file, lent.start) }
			}
			if toEnd != nil {
				// A group with nothing left in it does not keep the terminal while its output is read on.
				toEnd.freed = func(n int) {
					if n == pgid {
						lent.takeBack(pgid)
					}
				}
			}
			if err := start(); err != nil {
				lent.done()
				return 0, err
			}
			pgid = cmd.Process.Pid
			groups.live = []int{pgid}
			if lent != nil && lent.watcher != nil {
				pgid = lent.watcher.Process.Pid
				groups.live = []int{pgid, cmd.Process.Pid}
			}
			if e != nil {
				for _, n := range groups.live {
					e.note(n) // start holds the lock
					if c.EndsOwn {
						e.endsOwn = append(e.endsOwn, n)
					}
				}
			}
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
		if c.Started != nil {
			select {
			case c.Started <- cmd.Process.Pid: // not pgid, which is the watcher's where there is one
			default:
			}
		}
		noteStart(c.Argv[0])
		lent.lend(pgid) // after that step: a signal finds the group and ends it, whatever this waits for
		var timeout, idle <-chan time.Time
		if c.Timeout > 0 {
			timeout = timeoutAfter(c.Timeout)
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
				groups.signal(syscall.SIGKILL)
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
		stoppedChild, continued := lent.changed()
		var dead <-chan struct{}
		if lent != nil {
			dead = lent.dead
		}
		stop, others := c.Stop, (*commandGroups)(nil)
		for ended := false; !ended && stopped == nil; {
			select {
			case werr = <-done:
				ended = true
			case <-timeout:
				stopped = ErrTimeout
			case also, sent := <-stop:
				if !sent {
					stop = nil
					continue
				}
				if e != nil && e.stopped() {
					continue // what the signal began goes on: a command with EndsOwn has until lateKill, not one grace
				}
				select { // select takes either of two that are ready: a command whose end is there was not stopped
				case werr = <-done:
					ended = true
				default:
					stopped = ErrStopped
					others = &commandGroups{live: furtherGroups(also, groups.numbers(), syscall.Getpgrp())}
				}
			case <-dead:
				dead = nil
				if e == nil || !e.stopped() { // a signal to this process was given to both groups
					lent.passOn()
				}
			case <-stoppedChild:
				if lent.fd == noTerminal {
					lent.sendAgain() // never follow, which would stop this process's own group
				} else {
					lent.follow(pgid)
				}
			case <-continued:
				lent.resume(pgid)
			case <-lent.behind():
				lent.brought(pgid)
			case <-idle:
				file.look(seen)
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
						file.look(seen)
						if left := c.Idle - seen.since(idleNow()); left > 0 {
							idle = idleAfter(left)
						} else {
							stopped = ErrIdle
						}
					}
				}
			}
		}
		if stopped != nil {
			if lent != nil && stopped != ErrIdle { // an Idle stop keeps its own answer
				lent.before = lent.beforeStop() // the TERM and KILL below reach the watcher too
			}
			ended := false
			within := func(most time.Duration) bool {
				select {
				case werr = <-done:
					return true
				case <-time.After(most):
					return false
				}
			}
			if stopped == ErrIdle && c.IdleQuit > 0 {
				groups.signal(syscall.SIGQUIT)
				ended = within(c.IdleQuit)
			}
			if !ended {
				groups.signal(syscall.SIGTERM)
				if others != nil {
					// Beside the wait below, for their time does not hang on the command's end. They never join groups, whose numbers Exits
					// waits for: one taken out there would stay listed.
					othersEnded := make(chan struct{})
					go func() {
						others.end(time.After(termGrace()))
						close(othersEnded)
					}()
					defer func() { <-othersEnded }()
				}
				begun := time.Now()
				ended = within(termGrace())
				if stopped == ErrStopped && c.EndsOwn {
					// The command can die of TERM at once and leave in its group the program that ends what it started, as go leaves its test program.
					// That program has the grace too. The numbers stay in groups: awaitGroup only looks.
					for _, n := range groups.numbers() {
						awaitGroup(n, termGrace()-time.Since(begun))
					}
				}
			}
			// The group, not only the command: a child it left must not outlive the stop.
			groups.signal(syscall.SIGKILL)
			if !ended {
				if toEnd != nil {
					defer time.AfterFunc(termGrace(), toEnd.cut).Stop() // a child outside the group may hold on
				}
				werr = <-done
			}
		}
		if lent != nil {
			// Before the groups are taken out below: from then on a signal may end this process. Where toEnd has taken it out
			// already, its freed did this first.
			lent.takeBack(pgid)
			lent.done()
			if sig := lent.endedBy(cmd.ProcessState, stopped != nil); e != nil && sig != 0 {
				e.endAs(int(sig))
			}
		}
		if left := groups.numbers(); e != nil && len(left) == 0 {
			if e.stopped() {
				select {} // as below; the groups are out of the list already
			}
		} else if e != nil && e.finish(left...) {
			// A signal is ending the process, and the groups are still listed as running. The groups, not only
			// the command: a child it left (one started after the TERM, or one that ignores it) must be
			// gone before the exit functions run.
			for _, n := range left {
				if c.EndsOwn {
					awaitGroup(n, lateKill())
				}
				killGroup(n)
				e.ended(n)
			}
			select {} // the verb does not hear how its command ended
		}
		if stopped != nil {
			left := answer(cmd, werr, &out, &errb)
			left.Exit, left.Err = -1, stopped
			return left
		}
		return answer(cmd, werr, &out, &errb)
	}
}

// answer is what a command that was waited for left; werr is what its wait said.
func answer(cmd *exec.Cmd, werr error, out, errb *bytes.Buffer) Out {
	res := Out{Stdout: out.Bytes(), Stderr: errb.Bytes()}
	if st := cmd.ProcessState; st != nil {
		res.User, res.System = st.UserTime(), st.SystemTime()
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
	if cmd.Process != nil {
		noteStart("ps")
	}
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

// lockPidFile is the file inside a lock directory that names its holder: the pid alone, on one line.
// Programs of every release read the file, so nothing else may be in it.
// lockStartFile, beside it, holds the second the holder's process started: what tells the holder from a
// later process that was given the same pid. A lock with no start file is judged on its pid alone.
const (
	lockPidFile   = "pid"
	lockStartFile = "start"
)

// OSLock makes World.Lock for a process: a directory with a pid file inside. It is made whole under a
// temporary name and then renamed, only while nothing has the lock's name, and loses that name before its files,
// so a lock of ours does not stand without its pid (dropLock says when it can). The directory is held open from
// its making to its release: where a rename fails or answers an error, our files are removed through that handle,
// whatever name the directory has by then. A lock this process already holds
// is an immediate error. A holder that is not alive is broken after its pid file is read a second time, under a
// file lock that lets one breaker at a time look and remove, so a breaker does not take away a lock that came
// after a dead holder's. A lock directory with no readable pid is one that an older release has not filled yet, or
// one half released, and is broken only once it is older than lockNoPidGrace. A half released one whose release
// goes on at that moment is the one case known in which a breaker that takes its turn can take away a lock that
// came after (BL-1544).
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
		var root *os.Root // the lock's directory, held open while the lock is
		unlock := func() {
			once.Do(func() {
				dropLock(dir, pid, root)
				release()
			})
		}
		deadline := time.Now().Add(l.Wait)
		for {
			// The making of the lock and the note that undoes it are one step, and for the verb's side the
			// look at whether a signal came is part of it: the undoing never starts in the middle (it would
			// miss the lock), and never ends before a lock it has not seen.
			var err error
			stopped := false
			take := func() {
				if verb && e.stopped() {
					stopped = true
					return
				}
				if root, err = makeLock(dir, pid, mine); err != nil {
					return
				}
				set.mu.Lock()
				set.held[dir] = true
				set.mu.Unlock()
				if e != nil {
					lockMadePause()
					e.addLock(unlock)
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
				continue // the dead holder's lock is gone: try again at once
			}
			if !time.Now().Before(deadline) {
				return fail(fmt.Errorf("lock %s: held by pid %d after waiting %s", ShownName(dir), h.pid, l.Wait))
			}
			time.Sleep(lockPoll)
		}
	}
}

// dropLock releases the lock dir that pid holds, whose directory root is (nil when it could not be opened), and
// closes root. The lock loses its name first and its files after, so a lock never stands under its name without a
// pid here either, however long the release is held up. Only where that rename answers an error do the files go
// while the name may still be the lock's: through root (emptyLock). Where the name holds no pid file, or is no
// directory, the name is left and our files are removed through root, wherever our directory is by then. A lock
// that does not name pid was most likely taken from it, by a hand or a program that is not ours, and is left
// alone. Where the pid cannot be read for another reason, the name is looked at, and root's directory is released
// as pid's own, since left it would name a holder that is none. In both cases, where the name is seen to be
// another directory than root's, that one is left and our files are removed through root: a breaker that has
// renamed our directory away can put it back, and it must not name us. Where the look fails on a pid that cannot
// be read, whose the name is is not known: nothing is renamed by it, our files go through root, and the name is
// removed only if that leaves it an empty directory. With no root, a pid that may not be read leaves the lock,
// and one that cannot be read for another reason is taken for pid's own. The pid is read once, so the answer is
// one.
func dropLock(dir string, pid int, root *os.Root) {
	if root != nil {
		defer root.Close()
	}
	b, err := os.ReadFile(filepath.Join(dir, lockPidFile))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		if root != nil {
			removeLockFiles(root)
		}
		return
	}
	if named, _ := holderFromFiles(string(b), ""); err == nil && named != pid {
		if root != nil {
			// The directory at the name can be our own with another pid written in it: that pid stays.
			if there, lookErr := lockLook(dir); lookErr == nil && !isRoot(root, there) {
				removeLockFiles(root)
			}
		}
		return
	}
	gone := dir + TempMark + "-gone." + strconv.Itoa(pid) // TempIgnore covers it
	if err != nil {
		if root == nil {
			if errors.Is(err, fs.ErrPermission) {
				return
			}
		} else {
			there, lookErr := lockLook(dir)
			if lookErr != nil {
				removeLockFiles(root)
				syscall.Rmdir(dir) // no rename was made, so the name alone can be ours
				return
			}
			if !isRoot(root, there) {
				removeLockFiles(root)
				return
			}
		}
	}
	os.RemoveAll(gone)
	held, _ := os.Lstat(dir)
	if renameAway(dir, gone) != nil {
		if root != nil {
			emptyLock(root, gone, dir)
		} else if isDir(held, dir) {
			os.RemoveAll(dir)
			return
		}
	}
	// Here too when the rename was done and answered with an error: what has the name now is another's.
	lockGonePause()
	os.RemoveAll(gone)
}

// removeLockFiles removes a lock's two files from the directory root is, under whatever name it has.
func removeLockFiles(root *os.Root) {
	root.Remove(lockStartFile)
	root.Remove(lockPidFile)
}

// isRoot says whether what a look saw is the directory root is. A root that cannot be asked is not it.
func isRoot(root *os.Root, seen os.FileInfo) bool {
	mine, err := root.Stat(".")
	return err == nil && os.SameFile(mine, seen)
}

// emptyLock takes a lock of ours apart after a rename between the names dir and beside answered an error. Our two
// files are removed through root, so they are ours wherever the directory is. Then an rmdir, which removes no
// directory that holds a file and no plain file: of beside, and only when that fails of the lock's name dir. An
// rmdir of beside that succeeds says our directory was there, and what has the name is left alone. So is a name
// that a look shows to be another than root's.
func emptyLock(root *os.Root, beside, dir string) {
	removeLockFiles(root)
	if syscall.Rmdir(beside) == nil {
		return
	}
	if seen, err := lockLook(dir); err == nil && !isRoot(root, seen) {
		return
	}
	syscall.Rmdir(dir)
}

// makeLock makes the lock dir for pid, whole or not at all: its files are written in a directory beside it, which
// is then given the lock's name. A name that is taken is fs.ErrExist. A process that stands still on the way
// holds nothing, and finds the name taken when it goes on. It returns the made directory held open, which
// follows it through the rename, or nil when it could not be opened.
func makeLock(dir string, pid int, started int64) (*os.Root, error) {
	if _, err := os.Lstat(dir); err == nil {
		return nil, fs.ErrExist // the common answer to a waiter, for one look
	}
	made, err := os.MkdirTemp(filepath.Dir(dir), filepath.Base(dir)+TempMark+"-new.*") // TempIgnore covers it
	if err != nil {
		return nil, err
	}
	root, _ := os.OpenRoot(made)
	lockFillPause(made)
	// A waiter of another user reads the pid too, whatever this process's umask is. A volume that keeps no modes
	// can refuse this: the lock is taken all the same.
	os.Chmod(made, 0o755)
	at := filepath.Join(made, lockPidFile)
	err = os.WriteFile(at, []byte(strconv.Itoa(pid)+"\n"), 0o644)
	os.Chmod(at, 0o644)
	lockFillPause(made)
	if err == nil {
		at = filepath.Join(made, lockStartFile)
		err = os.WriteFile(at, []byte(strconv.FormatInt(started, 10)+"\n"), 0o644)
		os.Chmod(at, 0o644)
	}
	lockFillPause(made)
	if err == nil {
		// A rename that was done and answers an error, with a look that does not see it, leaves our lock under
		// the name of a take that is refused.
		if err = nameLock(made, dir); err != nil && root != nil {
			emptyLock(root, made, dir)
		}
	}
	if err != nil {
		os.RemoveAll(made)
		if root != nil {
			root.Close()
		}
		return nil, err
	}
	return root, nil
}

// nameLock renames a whole lock directory to a lock's name, only while nothing has that name: fs.ErrExist when
// something does. Where the system or the volume has no such rename, a plain one does it. That one refuses
// every name but an empty directory's, which only an older release's holder leaves, between its mkdir and its pid.
// A network volume can do the rename and still answer with an error, or do it, say that a signal cut it short, and
// find nothing to rename the second time. So after an error the name is looked at: a rename that put the directory
// there was done. Where that look fails, the answer is the error, though the rename may have been done.
func nameLock(from, to string) error {
	made, _ := os.Lstat(from)
	err := error(syscall.EINTR)
	for errors.Is(err, syscall.EINTR) {
		err = renameNew(from, to)
		if errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.EINVAL) || errors.Is(err, syscall.ENOSYS) {
			// Not os.Rename: it asks first, and has its own answer for a directory that is there.
			err = syscall.Rename(from, to)
		}
	}
	switch {
	case err == nil, isDir(made, to):
		return nil
	case errors.Is(err, fs.ErrExist), errors.Is(err, syscall.ENOTDIR): // ErrExist is EEXIST and ENOTEMPTY
		return fs.ErrExist
	}
	return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
}

// isDir says whether path is the very directory that was looked at before, by a look that opens no file. That one is
// still there under some name, unless a hand deleted it, so no later directory has its number.
func isDir(before os.FileInfo, path string) bool {
	now, err := lockLook(path)
	return err == nil && before != nil && os.SameFile(before, now)
}

// lockLook is the look at a lock's name after a rename, or after a pid that cannot be read. A test replaces it
// to fail, or to answer what was there before.
var lockLook = os.Lstat

// renameAway takes the name from a lock that is released. A test replaces it to fail.
var renameAway = os.Rename

// renameNew is the system's rename that never replaces; ENOSYS where there is none. A test replaces it to refuse.
var renameNew = func(from, to string) error {
	call, cwd, flag := renameNewCall()
	if call == 0 {
		return syscall.ENOSYS
	}
	a, err := syscall.BytePtrFromString(from)
	if err != nil {
		return err
	}
	b, err := syscall.BytePtrFromString(to)
	if err != nil {
		return err
	}
	if _, _, e := syscall.Syscall6(call, cwd, uintptr(unsafe.Pointer(a)), cwd, uintptr(unsafe.Pointer(b)), flag, 0); e != 0 {
		return e
	}
	return nil
}

// breakLock takes a dead holder's lock away, and reports whether it did. Breakers of ours are serialised by
// a file lock on a sibling file: under it the holder is read again, and the directory is taken only when it
// still names the same dead holder. One with no pid is taken by an rmdir, which leaves it to a holder that
// has written its pid since. Any other is taken by a rename, so of several breakers exactly one gets the
// directory, one that does not take its turn on the file (none is known) included. What was taken is read
// once more: if such a breaker got in first and a new holder now owns the name, the directory taken is that
// holder's, and it is put back while the name is free.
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
	if now.pid == 0 {
		// Left with no pid: an rmdir takes it only while it is still empty, so a holder that goes on now
		// keeps it.
		if os.Remove(dir) == nil {
			return true
		}
		if now = readHolder(dir); !now.exists || now.pid != 0 {
			return false
		}
	}
	grave := dir + TempMark + "-dead." + strconv.Itoa(self) // TempIgnore covers it
	os.RemoveAll(grave)
	if os.Rename(dir, grave) != nil {
		return false
	}
	lockTookPause()
	if got := readHolder(grave); got.pid != seen.pid || got.started != seen.started {
		// Not the dead holder's: give the name back, unless someone has taken it since.
		if nameLock(grave, dir) == nil {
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

// lockFillPause runs after each step of filling a new lock's directory, made, before it has the lock's name. It
// does nothing; a test replaces it to hold a taker there.
var lockFillPause = func(made string) {}

// lockGonePause runs inside a release, when the lock has lost its name and still has its files. It does nothing; a
// test replaces it to hold a release there.
var lockGonePause = func() {}

// lockMadePause runs between a lock's making and the note that undoes it. It does nothing; a test replaces it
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
