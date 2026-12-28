package basetest

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"ai-dlc/internal/base"
)

// Option changes the World that World makes.
type Option func(*config)

type config struct {
	installed bool
	subdir    string
	named     string
	ppid      int
}

// Named gives the root's own directory a name, such as one that a shell takes apart.
func Named(name string) Option { return func(c *config) { c.named = name } }

// Installed makes the Installed layout; without it, Distribution.
func Installed() Option { return func(c *config) { c.installed = true } }

// Ppid gives the World a parent process; without it Ppid is 0, a parent that cannot be read. The parent is
// not in the process table until the test puts it there with SetAlive.
func Ppid(pid int) Option { return func(c *config) { c.ppid = pid } }

// In makes the caller stand in a subdirectory of the root (created); without it, in the root.
func In(subdir string) Option { return func(c *config) { c.subdir = subdir } }

// Control is how a test moves what the World sees.
type Control struct {
	mu     sync.Mutex
	now    time.Time
	alive  map[int]time.Time
	env    map[string]string
	stdin  *bytes.Buffer
	stdout *lockedBuffer
	stderr *lockedBuffer
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// SetNow sets the clock.
func (c *Control) SetNow(t time.Time) { c.mu.Lock(); c.now = t; c.mu.Unlock() }

// Advance moves the clock forward.
func (c *Control) Advance(d time.Duration) { c.mu.Lock(); c.now = c.now.Add(d); c.mu.Unlock() }

// SetAlive puts a process in the table.
func (c *Control) SetAlive(pid int, started time.Time) {
	c.mu.Lock()
	c.alive[pid] = started
	c.mu.Unlock()
}

// SetDead takes a process out of the table.
func (c *Control) SetDead(pid int) { c.mu.Lock(); delete(c.alive, pid); c.mu.Unlock() }

// SetEnv sets an environment variable the World sees. The process's own environment is never read.
func (c *Control) SetEnv(name, value string) { c.mu.Lock(); c.env[name] = value; c.mu.Unlock() }

// SetStdin replaces what the World reads on standard input.
func (c *Control) SetStdin(b []byte) {
	c.mu.Lock()
	c.stdin.Reset()
	c.stdin.Write(b)
	c.mu.Unlock()
}

// Stdout is everything written to the World's standard output so far.
func (c *Control) Stdout() string { return c.stdout.String() }

// Stderr is everything written to the World's standard error so far.
func (c *Control) Stderr() string { return c.stderr.String() }

// Start is the time every test World's clock begins at.
var Start = time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)

// World makes a World on a real temporary directory holding a real git repo. Root, Layout, Cwd, Pid and Ppid
// are fixed here. Sleep advances the clock and returns at once. Run starts real commands, with Timeout judged
// on the real clock, in CleanEnv with a HOME and a TMPDIR of the test's own. Alive answers from the table, which
// starts with this process alone. Env answers from
// the test's own table, which starts empty. What a verb gives AtExit runs when the runner is used
// (base.RunProgram), and otherwise when the test ends; a lock still held is released then too.
func World(t *testing.T, opts ...Option) (base.World, *Control) {
	t.Helper()
	var cfg config
	for _, o := range opts {
		o(&cfg)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("basetest: %v", err)
	}
	if cfg.named != "" {
		root = filepath.Join(root, cfg.named)
		if err := os.Mkdir(root, 0o755); err != nil {
			t.Fatalf("basetest: %v", err)
		}
	}
	own := t.TempDir() // beside the root, never in it
	var ownDirs []string
	for name, dir := range map[string]string{"HOME": "home", "TMPDIR": "tmp"} {
		dir = filepath.Join(own, dir)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatalf("basetest: %v", err)
		}
		ownDirs = append(ownDirs, name+"="+dir)
	}
	environ := func() []string { return append(CleanEnv(), ownDirs...) }
	if err := initRepo(root); err != nil {
		t.Fatalf("basetest: %v", err)
	}
	layout := base.Distribution
	marker := "core/skills/ai-dlc"
	if cfg.installed {
		layout, marker = base.Installed, ".claude"
	}
	if err := os.MkdirAll(filepath.Join(root, marker), 0o755); err != nil {
		t.Fatalf("basetest: %v", err)
	}
	cwd := root
	if cfg.subdir != "" {
		cwd = filepath.Join(root, cfg.subdir)
		if err := os.MkdirAll(cwd, 0o755); err != nil {
			t.Fatalf("basetest: %v", err)
		}
	}
	pid := os.Getpid()
	c := &Control{
		now:    Start,
		alive:  map[int]time.Time{pid: Start.Add(-time.Hour)},
		env:    map[string]string{},
		stdin:  &bytes.Buffer{},
		stdout: &lockedBuffer{},
		stderr: &lockedBuffer{},
	}
	alive := func(p int) (time.Time, bool) {
		c.mu.Lock()
		defer c.mu.Unlock()
		s, ok := c.alive[p]
		return s, ok
	}
	exits := base.NewExits()
	t.Cleanup(func() {
		for _, p := range exits.Run() {
			t.Errorf("panic at exit: %s", p)
		}
	})
	system := base.OSFS(cwd)
	w := base.World{
		Root:   root,
		Layout: layout,
		Cwd:    cwd,
		Pid:    pid,
		Ppid:   cfg.ppid,
		FS:     base.FSOver(aboveFS{FS: system, test: filepath.Dir(root)}, system),
		Run:    base.OSRunExits(cwd, environ, exits),
		Lock:   base.OSLockExits(pid, alive, exits),
		Env: func(name string) string {
			c.mu.Lock()
			defer c.mu.Unlock()
			return c.env[name]
		},
		HasEnv: func(name string) bool {
			c.mu.Lock()
			defer c.mu.Unlock()
			_, ok := c.env[name]
			return ok
		},
		Now: func() time.Time {
			c.mu.Lock()
			defer c.mu.Unlock()
			return c.now
		},
		Sleep:  func(d time.Duration) { c.Advance(d) },
		Alive:  alive,
		Stdin:  stdinReader{c},
		Stdout: c.stdout,
		Stderr: c.stderr,
	}
	return w.WithExits(exits), c
}

type stdinReader struct{ c *Control }

func (s stdinReader) Read(p []byte) (int, error) {
	s.c.mu.Lock()
	defer s.c.mu.Unlock()
	return s.c.stdin.Read(p)
}

// Stub registers a stand-in verb under name until the test ends, in place of any verb that holds the name.
// The registry is the whole process's, so the test runs alone.
func Stub(t *testing.T, name string, run func(w base.World, args []string) base.Result) {
	t.Helper()
	Alone(t)
	restore := base.Swap(base.Verb{Name: name, Run: run})
	t.Cleanup(restore)
}

// CleanEnv is the environment every command of a test World starts from: this process's own, less every
// GIT_ variable, with git's user configuration replaced by the kit's (quietGit)
// and its system configuration switched off. A git hook exports GIT_DIR and its
// like to what it starts; a test that obeyed them would write its commits into the repository being pushed.
func CleanEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") {
			env = append(env, kv)
		}
	}
	return append(env, "GIT_CONFIG_GLOBAL="+GitConfig(), "GIT_CONFIG_SYSTEM=/dev/null")
}
