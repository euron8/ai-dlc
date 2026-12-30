package state

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// retroKit is a test World whose commits carry a made-up identity, given in the environment so that no
// configuration is written.
type retroKit struct {
	t    *testing.T
	w    base.World
	c    *basetest.Control
	bare string // the remote, once there is one

	places basetest.Places // of the copy it is
}

var retroKitWho = []string{"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
	"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid"}

func retroNew(t *testing.T, opts ...basetest.Option) *retroKit {
	t.Helper()
	w, c := basetest.World(t, opts...)
	return retroOver(t, w, c)
}

// retroNewToChange is retroNew for a test that changes the repository with git, and says why.
func retroNewToChange(t *testing.T, why basetest.WhyChange, opts ...basetest.Option) *retroKit {
	t.Helper()
	w, c := basetest.WorldToChange(t, why, opts...)
	return retroOver(t, w, c)
}

func retroOver(t *testing.T, w base.World, c *basetest.Control) *retroKit {
	t.Helper()
	home := t.TempDir() // no program a test starts sees the home or the temporary directory of whoever runs it
	w.Run = retroNamed(w.Run, "HOME="+home, "TMPDIR="+home)
	return &retroKit{t: t, w: w, c: c}
}

// retroNamed gives each command the variables given and the made-up identity, below its own.
func retroNamed(run func(base.Cmd) base.Out, more ...string) func(base.Cmd) base.Out {
	return func(cmd base.Cmd) base.Out {
		cmd.Env = append(append(slices.Clone(more), retroKitWho...), cmd.Env...)
		return run(cmd)
	}
}

// schema puts a shipped schema where the World's layout has it, and shipped any file of the core.
func (k *retroKit) schema(name string) { k.t.Helper(); k.shipped("core/schemas/" + name) }

// rules puts the escalation rules file in the project: the status set is read from it.
func (k *retroKit) rules() { k.t.Helper(); k.shipped("core/skills/ai-dlc/escalations" + ".md") }

func (k *retroKit) shipped(dist string) {
	k.t.Helper()
	to, text, err := retroShipped(k.w.Layout, dist)
	if err != nil {
		k.t.Fatal(err)
	}
	k.put(to, text)
}

// retroShipped is the text of a file of the core, and the path a project of that layout has it at.
func retroShipped(layout base.Layout, dist string) (to, text string, err error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", "", err
	}
	has := func(p string) (bool, bool) {
		st, err := os.Stat(p)
		return err == nil, err == nil && st.IsDir()
	}
	root := base.ResolveRoot(base.RootInputs{Cwd: cwd, Has: has})
	from, _ := base.InLayout(base.LayoutOf(root, has), dist)
	data, err := os.ReadFile(filepath.Join(root, from))
	to, _ = base.InLayout(layout, dist)
	return to, string(data), err
}

func (k *retroKit) put(rel, text string)      { k.t.Helper(); syncTestPut(k.t, k.w, rel, text) }
func (k *retroKit) get(rel string) string     { k.t.Helper(); return syncTestMust(k.t, k.w, rel) }
func (k *retroKit) there(rel string) bool     { return syncTestExists(k.w, rel) }
func (k *retroKit) git(args ...string) string { k.t.Helper(); return k.gitIn(k.w.Root, args...) }
func (k *retroKit) commit(msg string) string {
	k.t.Helper()
	k.git("add", "-A")
	return k.commitStaged(msg)
}
func (k *retroKit) commitStaged(m string) string {
	k.t.Helper()
	k.git("commit", "-q", "--allow-empty", "-m", m)
	return k.git("rev-parse", "HEAD")
}

func (k *retroKit) gitIn(dir string, args ...string) string {
	k.t.Helper()
	out := k.w.Run(base.Cmd{Dir: dir, Argv: append([]string{"git", "-c", "commit.gpgsign=false"}, args...)})
	if out.Err != nil || out.Exit != 0 {
		k.t.Fatalf("git %v: exit %d %v\n%s%s", args, out.Exit, out.Err, out.Stdout, out.Stderr)
	}
	return strings.TrimSpace(string(out.Stdout))
}

// remote makes a bare repository beside the project, names it origin and pushes main to it.
func (k *retroKit) remote() string {
	k.t.Helper()
	bare := filepath.Join(k.t.TempDir(), "origin.git")
	basetest.EmptyBareAtToChange(k.t, k.w, bare, basetest.OnlyThisTest)
	k.git("remote", "add", "origin", bare)
	k.git("push", "-q", "origin", "main")
	k.git("fetch", "-q", "origin")
	k.bare = bare
	return bare
}

// retroMaking builds a project that several tests begin from. After the first error it does nothing.
type retroMaking struct {
	m   *basetest.Making
	w   base.World
	err error
}

// retroPrepare is a project that build makes; x.remote gives it a remote, the place "origin.git".
func retroPrepare(build func(x *retroMaking), opts ...basetest.Option) *basetest.Prepared {
	return basetest.Prepare(func(m *basetest.Making) error {
		x := &retroMaking{m: m, w: m.World}
		x.w.Run = retroNamed(x.w.Run)
		build(x)
		return x.err
	}, opts...)
}

func (x *retroMaking) put(rel, text string) {
	if at := filepath.Join(x.w.Root, rel); x.err == nil {
		x.err = errors.Join(os.MkdirAll(filepath.Dir(at), 0o755), os.WriteFile(at, []byte(text), 0o644))
	}
}

func (x *retroMaking) schema(name string) {
	if x.err == nil {
		var to, text string
		to, text, x.err = retroShipped(x.w.Layout, "core/schemas/"+name)
		x.put(to, text)
	}
}

func (x *retroMaking) git(args ...string) {
	if x.err == nil {
		x.err = sessionTestGits(x.w, args)
	}
}

func (x *retroMaking) commit(msg string) {
	x.git("add", "-A")
	x.git("commit", "-q", "--allow-empty", "-m", msg)
}

func (x *retroMaking) remote() {
	bare := x.m.Place("origin.git")
	x.git("init", "-q", "--bare", "-b", "main", bare)
	x.git("remote", "add", "origin", bare)
	x.git("push", "-q", "origin", "main")
	x.git("fetch", "-q", "origin")
}

// verb runs a verb of the program, which must pass, and with that outcome where one is given.
func (x *retroMaking) verb(outcome string, run func(base.World, []string) base.Result, args ...string) {
	if x.err == nil {
		if r := run(x.w, args); r.Exit != 0 || outcome != "" && r.Values["outcome"] != outcome {
			x.err = fmt.Errorf("%q: exit %d %s\n%s", args, r.Exit, r.Values["outcome"], x.m.Control.Stderr())
		}
	}
}

// retroOne has one commit, with nothing in it.
var retroOne = retroPrepare(func(x *retroMaking) { x.commit("one") })

// retroFrom is a copy of a project of retroPrepare. A test that changes the repository with git says why.
func retroFrom(t *testing.T, made *basetest.Prepared, why []basetest.WhyChange, opts ...basetest.Option) *retroKit {
	t.Helper()
	copied := func() (base.World, *basetest.Control, basetest.Places) { return made.Copy(t, opts...) }
	if len(why) > 0 {
		copied = func() (base.World, *basetest.Control, basetest.Places) { return made.CopyToChange(t, why[0], opts...) }
	}
	w, c, places := copied()
	k := retroOver(t, w, c)
	k.bare, k.places = places["origin.git"], places
	return k
}

// run calls a verb and gives its result and what it printed.
func (k *retroKit) run(f func(base.World, []string) base.Result, args ...string) (base.Result, string) {
	k.t.Helper()
	r := retroCall(k.w, f, args...)
	return r, string(r.Printed) + string(r.PrintedErr)
}

// want fails unless the verb ends with that exit and outcome and prints every one of the texts.
func (k *retroKit) want(label string, exit int, outcome string, f func(base.World, []string) base.Result, args []string, prints ...string) string {
	k.t.Helper()
	r, out := k.run(f, args...)
	if r.Exit != exit || r.Values["outcome"] != outcome {
		k.t.Errorf("%s: exit %d outcome %q, want %d %q\n%s", label, r.Exit, r.Values["outcome"], exit, outcome, out)
	}
	for _, p := range prints {
		if !strings.Contains(out, p) {
			k.t.Errorf("%s: %q is not printed:\n%s", label, p, out)
		}
	}
	return out
}
