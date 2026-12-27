package gate

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestTransitionParse(t *testing.T) {
	whole := func(more ...string) []string {
		return append([]string{"1-1", "1", "-C", "/w", "--base", "b", "--sprint", "7", "--story-file", "s/a b.md"}, more...)
	}
	with := func(at int, v string) []string {
		a := whole()
		a[at] = v
		return a
	}
	for name, c := range map[string]struct {
		args  []string
		named bool
		fault string // "" for none
	}{
		"whole":                      {whole(), true, ""},
		"flags first":                {[]string{"-C", "/w", "--base", "b", "--sprint", "7", "1-1", "--story-file", "s", "close"}, true, ""},
		"pass 12":                    {whole("--pass", "12"), true, ""},
		"pass 0":                     {whole("--pass", "0"), false, "positive number"},
		"pass 02":                    {whole("--pass", "02"), false, "positive number"},
		"pass of nothing":            {whole("--pass", ""), false, "positive number"},
		"pass of other digits":       {whole("--pass", "\u0662"), false, "positive number"},
		"gate 4":                     {with(1, "4"), false, "the gate must be"},
		"no gate":                    {whole()[2:], false, "the gate must be"},
		"index of a path":            {with(0, "a/b"), false, "story index"},
		"index with a dot in front":  {with(0, ".a"), false, "story index"},
		"index with a dash in front": {with(0, "-a"), false, "the gate must be"},
		"index with a line end":      {with(0, "a\n"), false, "story index"},
		"index with a wide letter":   {with(0, "1-é"), false, "story index"},
		"index with every byte":      {with(0, "_1.a-B"), true, ""},
		"sprint of a word":           {with(7, "S7"), false, "--sprint"},
		"sprint 07":                  {with(7, "07"), false, "--sprint"},
		"sprint 0":                   {with(7, "0"), true, ""},
		"no sprint":                  {[]string{"1-1", "1"}, false, "--sprint"},
		"an unknown flag":            {whole("--later"), false, "unknown flag"},
		"a third word":               {whole("x"), false, "unexpected argument"},
		"a flag with no value":       {whole("--pass"), false, "needs a value"},
		"a pass twice":               {whole("--pass", "1", "--pass", "2"), false, "--pass is given twice"},
		"a sprint twice":             {whole("--sprint", "7"), false, "--sprint is given twice"},
		"a flag twice":               {whole("--base", "c"), true, "given twice"},
		"no base":                    {with(5, ""), true, "--base is required"},
		"a base that is a flag":      {with(5, "--all"), true, "no name of a commit"},
		"a range for a base":         {with(5, "a:b"), true, "no name of a commit"},
		"no worktree":                {with(3, ""), true, "-C is required"},
		"a worktree with a line end": {with(3, "/w\nx: y"), true, "line end"},
		"a story up and out":         {with(9, "s/../../a"), true, "no path below"},
		"a story from the top":       {with(9, "/s/a"), true, "no path below"},
		"a story with a NUL":         {with(9, "s\x00"), true, "NUL"},
		"a story that is a flag":     {with(9, "-s"), true, "no path below"},
		"a story with a bar":         {with(9, "s/a|b.md"), true, "rename the file"},
		"a story with a bracket":     {with(9, "s/a[b.md"), true, "rename the file"},
		"a story with a backslash":   {with(9, "s/a\\b.md"), true, "rename the file"},
		"a directory with a bar":     {with(9, "s|[\\/a+(]b.md"), true, ""},
		"gate 3 with no transcripts": {with(1, "3"), true, "--transcript-dir"},
		"gate 3 with them":           {append(with(1, "3"), "--transcript-dir", "/t"), true, ""},
		"empty transcripts, gate 3":  {append(with(1, "3"), "--transcript-dir", ""), true, "--transcript-dir"},
		"transcripts, a line end":    {append(with(1, "3"), "--transcript-dir", "/t\n"), true, "line end"},
	} {
		_, named, fault := transitionParse(c.args)
		if named != c.named || (fault == "") != (c.fault == "") || !strings.Contains(fault, c.fault) {
			t.Errorf("%s: named %v, %q", name, named, fault)
		}
	}
}

// The line for another gate runs as it stands, whatever is in its values.
func TestTransitionNextLine(t *testing.T) {
	a := transitionAsk{Index: "1-1", Base: "b", Sprint: "7", Story: "s/it's.md"}
	program := Command(TransitionVerb) + " "
	if got, want := transitionNextLine(a, "2", "<next QA pass>", "/w t"), program+`1-1 2 --pass <next QA pass> -C '/w t' --base b --sprint 7 --story-file `+ShellWord("s/it's.md"); got != want {
		t.Errorf("%s\n%s", got, want)
	}
	a.Story = "s"
	if got, want := transitionNextLine(a, "3", "", "/w"), program+`1-1 3 -C /w --base b --sprint 7 --story-file s --transcript-dir <transcript dir>`; got != want {
		t.Errorf("%s\n%s", got, want)
	}
	a.Transcripts = "/t s"
	if got := transitionNextLine(a, "3", "4", "/w"); !strings.HasSuffix(got, " --transcript-dir '/t s'") || !strings.Contains(got, " 3 --pass 4 -C ") {
		t.Error(got)
	}
}

// Must-not 22: whatever ends a run, the plan of an earlier one is gone, and at gate 3 is put aside at its nonce.
func TestTransitionStale(t *testing.T) {
	w, _ := basetest.World(t)
	dir := record.MergePlanDir(w, "7")
	for name, c := range map[string]struct {
		gate, text string
		aside      string // what stands at the nonce before
		want       string // what stands there after
	}{
		"gate 1":                   {"1", "nonce: " + transitionNonce + "\n", "", ""},
		"gate 3":                   {"3", "a: b\nnonce: " + transitionNonce + "\nnonce: x\n", "", "a: b\nnonce: " + transitionNonce + "\nnonce: x\n"},
		"gate 3, one put aside":    {"3", "nonce: " + transitionNonce + "\n", "before", "before"},
		"gate 3, no nonce":         {"3", "sha: a\n", "", ""},
		"gate 3, a path for nonce": {"3", "nonce: ../../x\n", "", ""},
		"close":                    {"close", "nonce: " + transitionNonce + "\n", "", ""},
	} {
		os.RemoveAll(dir)
		os.MkdirAll(dir, 0o755)
		path := record.GatePlanPath(w, "7", "1-1", c.gate, "2")
		os.WriteFile(path, []byte(c.text), 0o644)
		aside := record.GatePlanAsidePath(path, transitionNonce)
		if c.aside != "" {
			os.WriteFile(aside, []byte(c.aside), 0o644)
		}
		// A command line that lacks everything else.
		res := Transition(w, []string{"1-1", c.gate, "--pass", "2", "--sprint", "7"})
		got, _ := os.ReadFile(aside)
		if _, err := os.Lstat(path); res.Exit != 2 || !errors.Is(err, os.ErrNotExist) || string(got) != c.want {
			t.Errorf("%s: exit %d, plan %v, aside %q", name, res.Exit, err, got)
		}
		if names, _ := os.ReadDir(dir); len(names) > 1 {
			t.Errorf("%s: %v", name, names)
		}
	}
}

type transitionFS struct {
	base.FS
	remove, rename, read, list, write func(path string) error
}

func transitionFault(f func(string) error, path string) error {
	if f == nil {
		return nil
	}
	return f(path)
}

func (f transitionFS) Remove(p string) error {
	if err := transitionFault(f.remove, p); err != nil {
		return err
	}
	return f.FS.Remove(p)
}

func (f transitionFS) Rename(from, to string) error {
	if err := transitionFault(f.rename, from); err != nil {
		return err
	}
	return f.FS.Rename(from, to)
}

func (f transitionFS) ReadFile(p string) ([]byte, error) {
	if err := transitionFault(f.read, p); err != nil {
		return nil, err
	}
	return f.FS.ReadFile(p)
}

func (f transitionFS) ReadDir(p string) ([]string, error) {
	if err := transitionFault(f.list, p); err != nil {
		return nil, err
	}
	return f.FS.ReadDir(p)
}

func (f transitionFS) WriteFile(p string, data []byte, mode uint32) error {
	if err := transitionFault(f.write, p); err != nil {
		return err
	}
	return f.FS.WriteFile(p, data, mode)
}

func transitionNo(end string) func(string) error {
	return func(p string) error {
		if strings.HasSuffix(p, end) {
			return os.ErrPermission
		}
		return nil
	}
}

// A plan that cannot be put aside or read is removed all the same; one that cannot be removed is said to stand.
func TestTransitionStaleFaults(t *testing.T) {
	for name, c := range map[string]struct {
		fs   transitionFS
		says string
		left bool
	}{
		"no rename": {transitionFS{rename: transitionNo(".plan")}, "cannot be put aside, and was removed", false},
		"no read":   {transitionFS{read: transitionNo(".plan")}, "cannot be read, and was removed", false},
		"no remove": {transitionFS{remove: transitionNo(".plan"), rename: transitionNo(".plan")}, "may still stand", true},
	} {
		w, ctl := basetest.World(t)
		path := record.GatePlanPath(w, "7", "1-1", "3", "1")
		os.MkdirAll(filepath.Dir(path), 0o755)
		os.WriteFile(path, []byte("nonce: "+transitionNonce+"\n"), 0o644)
		c.fs.FS = w.FS
		w.FS = c.fs
		res := Transition(w, []string{"1-1", "3", "--sprint", "7"})
		if _, err := os.Lstat(path); res.Exit != 2 || !strings.Contains(ctl.Stderr(), c.says) || (err == nil) != c.left {
			t.Errorf("%s: exit %d, %v, %s", name, res.Exit, err, ctl.Stderr())
		}
	}
}
