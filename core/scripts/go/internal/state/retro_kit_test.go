package state

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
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
}

var retroKitWho = []string{"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
	"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid"}

func retroNew(t *testing.T, opts ...basetest.Option) *retroKit {
	t.Helper()
	w, c := basetest.World(t, opts...)
	home := t.TempDir() // no program a test starts sees the home or the temporary directory of whoever runs it
	// Git's own maintenance goes on after the command that started it, and takes its lock file away while a test
	// reads the repository. A -c argument would not reach the remote a push writes to.
	config := filepath.Join(home, "gitconfig")
	if err := os.WriteFile(config, []byte("[maintenance]\n\tauto = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run := w.Run
	w.Run = func(cmd base.Cmd) base.Out {
		cmd.Env = append(append([]string{"HOME=" + home, "TMPDIR=" + home, "GIT_CONFIG_GLOBAL=" + config}, retroKitWho...), cmd.Env...)
		return run(cmd)
	}
	return &retroKit{t: t, w: w, c: c}
}

// No git of a test leaves maintenance running, in the project or in the remote a push writes to.
func TestRetroKitStartsNoMaintenance(t *testing.T) {
	k := landNew(t)
	trace := filepath.Join(t.TempDir(), "trace")
	for _, args := range [][]string{{"commit", "-q", "--allow-empty", "-m", "two"}, {"push", "-q", "origin", "HEAD:two"}} {
		out := k.w.Run(base.Cmd{Dir: k.w.Root, Argv: append([]string{"git"}, args...), Env: []string{"GIT_TRACE=" + trace}})
		if out.Err != nil || out.Exit != 0 {
			t.Fatalf("git %v: exit %d %v\n%s", args, out.Exit, out.Err, out.Stderr)
		}
	}
	data, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	if s := string(data); !strings.Contains(s, "receive-pack") || strings.Contains(s, "maintenance run") {
		t.Errorf("the trace of a commit and a push shows no push received, or maintenance started:\n%s", s)
	}
}

// schema puts a shipped schema where the World's layout has it, and shipped any file of the core.
func (k *retroKit) schema(name string) { k.t.Helper(); k.shipped("core/schemas/" + name) }

// rules puts the escalation rules file in the project: the status set is read from it.
func (k *retroKit) rules() { k.t.Helper(); k.shipped("core/skills/ai-dlc/escalations" + ".md") }

func (k *retroKit) shipped(dist string) {
	k.t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		k.t.Fatal(err)
	}
	has := func(p string) (bool, bool) {
		st, err := os.Stat(p)
		return err == nil, err == nil && st.IsDir()
	}
	root := base.ResolveRoot(base.RootInputs{Cwd: cwd, Has: has})
	from, _ := base.InLayout(base.LayoutOf(root, has), dist)
	data, err := os.ReadFile(filepath.Join(root, from))
	if err != nil {
		k.t.Fatal(err)
	}
	to, _ := base.InLayout(k.w.Layout, dist)
	k.put(to, string(data))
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
	k.gitIn(k.w.Root, "init", "-q", "--bare", "-b", "main", bare)
	k.git("remote", "add", "origin", bare)
	k.git("push", "-q", "origin", "main")
	k.git("fetch", "-q", "origin")
	k.bare = bare
	return bare
}

// retroImage is a project with its remote as one test made it. Every later test that asks for the same one gets
// a copy of the files, which starts git once and not once for each step of making it.
type retroImage struct {
	once        sync.Once
	root, bare  string // where it was made
	files, more map[string]retroImageFile
}

type retroImageFile struct {
	mode fs.FileMode
	text string
}

func (m *retroImage) world(t *testing.T, build func(*retroKit), opts ...basetest.Option) *retroKit {
	t.Helper()
	m.once.Do(func() {
		k := retroNew(t, opts...)
		build(k)
		m.root, m.bare, m.files, m.more = k.w.Root, k.bare, retroImageRead(t, k.w.Root), retroImageRead(t, k.bare)
	})
	if len(m.files) == 0 || len(m.more) == 0 {
		t.Fatal("the project all these tests copy was not made")
	}
	k := retroNew(t, opts...)
	k.bare = filepath.Join(t.TempDir(), "origin.git")
	moved := strings.NewReplacer(m.bare, k.bare, m.root, k.w.Root)
	for to, files := range map[string]map[string]retroImageFile{k.w.Root: m.files, k.bare: m.more} {
		for rel, f := range files {
			p, text := filepath.Join(to, rel), f.text
			if b := filepath.Base(rel); b == "config" || b == "FETCH_HEAD" {
				text = moved.Replace(text)
			}
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if f.mode.IsDir() {
				err := os.MkdirAll(p, 0o755)
				if err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(p, []byte(text), f.mode.Perm()); err != nil {
				t.Fatal(err)
			}
		}
	}
	k.git("update-index", "-q", "--refresh") // the index names the files it was made beside
	return k
}

func retroImageRead(t *testing.T, root string) map[string]retroImageFile {
	t.Helper()
	files := map[string]retroImageFile{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		st, err := d.Info()
		if err != nil {
			return err
		}
		f := retroImageFile{mode: st.Mode()}
		if !d.IsDir() {
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			f.text = string(data)
		}
		files[rel] = f
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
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
