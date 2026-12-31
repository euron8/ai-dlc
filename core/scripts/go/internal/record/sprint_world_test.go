package record

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

var (
	realSchemaOnce sync.Once
	realSchemaData []byte
	realSchemaErr  string
)

// readRealSchema reads the schema of the tree this test file lives in, where that tree's layout puts it, and says why
// it could not.
func readRealSchema() ([]byte, string) {
	realSchemaOnce.Do(func() {
		cwd, err := os.Getwd()
		if err != nil {
			realSchemaErr = err.Error()
			return
		}
		has := func(p string) (bool, bool) {
			st, err := os.Stat(p)
			if err != nil {
				return false, false
			}
			return true, st.IsDir()
		}
		root := base.ResolveRoot(base.RootInputs{Cwd: cwd, Has: has})
		rel, ok := base.InLayout(base.LayoutOf(root, has), sprintSchemaDist)
		if root == "" || !ok {
			realSchemaErr = "no project root above " + cwd
			return
		}
		realSchemaData, err = os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			realSchemaErr = err.Error()
		}
	})
	return realSchemaData, realSchemaErr
}

// realSchema is readRealSchema for a test.
func realSchema(t *testing.T) []byte {
	t.Helper()
	data, errText := readRealSchema()
	if errText != "" {
		t.Fatalf("the schema: %s", errText)
	}
	return data
}

func schemaOf(t *testing.T) *SprintSchema {
	t.Helper()
	s, err := sprintParseSchema(realSchema(t))
	if err != nil {
		t.Fatalf("the real schema does not parse: %v", err)
	}
	return s
}

// tw is a test World with the schema in place.
type tw struct {
	t *testing.T
	w base.World
	c *basetest.Control
	s *SprintSchema
}

func newWorld(t *testing.T, opts ...basetest.Option) *tw {
	t.Helper()
	w, c := basetest.World(t, opts...)
	return newWorldOver(t, w, c)
}

// newWorldToChange is newWorld for a test that then changes the repository with git itself.
func newWorldToChange(t *testing.T, why basetest.WhyChange, opts ...basetest.Option) *tw {
	t.Helper()
	w, c := basetest.WorldToChange(t, why, opts...)
	return newWorldOver(t, w, c)
}

func newWorldOver(t *testing.T, w base.World, c *basetest.Control) *tw {
	t.Helper()
	x := &tw{t: t, w: w, c: c, s: schemaOf(t)}
	rel, _ := base.InLayout(w.Layout, sprintSchemaDist)
	x.put(rel, string(realSchema(t)))
	return x
}

func (x *tw) abs(rel string) string {
	if filepath.IsAbs(rel) {
		return rel
	}
	return filepath.Join(x.w.Root, rel)
}

func (x *tw) put(rel, content string) {
	x.t.Helper()
	p := x.abs(rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		x.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		x.t.Fatal(err)
	}
}

func (x *tw) get(rel string) string {
	x.t.Helper()
	b, err := os.ReadFile(x.abs(rel))
	if err != nil {
		x.t.Fatal(err)
	}
	return string(b)
}

func (x *tw) exists(rel string) bool {
	_, err := os.Lstat(x.abs(rel))
	return err == nil
}

// run calls a verb the way the program does and returns what it printed.
func (x *tw) run(verb string, args ...string) (base.Result, string, string) {
	x.t.Helper()
	r := base.Call(x.w, verb, args...)
	return r, string(r.Printed), string(r.PrintedErr)
}

func (x *tw) git(args ...string) string {
	x.t.Helper()
	argv := append([]string{"git", "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)
	out := x.w.Run(base.Cmd{Dir: x.w.Root, Argv: argv})
	if out.Err != nil || out.Exit != 0 {
		x.t.Fatalf("git %v: exit %d %v\n%s%s", args, out.Exit, out.Err, out.Stdout, out.Stderr)
	}
	return strings.TrimSpace(string(out.Stdout))
}

func (x *tw) commit(msg string) string {
	x.t.Helper()
	x.git("add", "-A")
	x.git("commit", "-q", "--allow-empty", "-m", msg)
	return x.git("rev-parse", "HEAD")
}

const (
	implView = sprintOutput + "/implementation-artifacts/" + sprintFileName
	planView = sprintOutput + "/planning-artifacts/" + sprintFileName
)

// storyRel is a story file of a sprint, from the root.
func (x *tw) storyRel(sprint int, name string) string { return x.s.StoriesDir(sprint) + "/" + name }

func viewText(sprint int, status string, entries ...string) string {
	s := "sprint: " + sprintItoa(sprint) + "\nstatus: " + status + "\n"
	if len(entries) > 0 {
		s += "stories:\n" + strings.Join(entries, "")
	}
	return s
}

func entry(key, status, file string, more ...string) string {
	s := "  " + key + ":\n    status: " + status + "\n"
	if file != "" {
		s += "    file: " + file + "\n"
	}
	for _, m := range more {
		s += "    " + m + "\n"
	}
	return s
}

func storyText(status string, more ...string) string {
	s := "---\nstatus: " + status + "\n"
	for _, m := range more {
		s += m + "\n"
	}
	return s + "---\n\n# Story\n"
}

func wantExit(t *testing.T, r base.Result, exit int, out, errOut string) {
	t.Helper()
	if r.Exit != exit {
		t.Fatalf("exit %d, want %d\nstdout: %s\nstderr: %s", r.Exit, exit, out, errOut)
	}
}

func wantHas(t *testing.T, what, text, part string) {
	t.Helper()
	if !strings.Contains(text, part) {
		t.Fatalf("%s lacks %q:\n%s", what, part, text)
	}
}

// failFS fails the write of one path, once armed.
type failFS struct {
	base.FS
	fail string
}

func (f *failFS) WriteFile(p string, data []byte, mode uint32) error {
	if f.fail != "" && strings.HasSuffix(p, f.fail) {
		return os.ErrPermission
	}
	return f.FS.WriteFile(p, data, mode)
}

// editFS makes a hand edit to one file the first time another file is read: a writer between this
// program's read and its write.
type editFS struct {
	base.FS
	onRead, edit, with string
	done               bool
}

func (f *editFS) ReadFile(p string) ([]byte, error) {
	if !f.done && strings.HasSuffix(p, f.onRead) {
		f.done = true
		if err := os.WriteFile(f.edit, []byte(f.with), 0o644); err != nil {
			return nil, err
		}
	}
	return f.FS.ReadFile(p)
}
