package base

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const startsChild = "AI_DLC_STARTS_CHILD"

// startsCopy starts a copy of this test on its child's side, in dir, with the starts file at name. The directory of a test: standards 5.10, degree 1.
func startsCopy(dir, name, does string) (said string, err error) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestStartsAreCounted$")
	cmd.Dir = dir
	cmd.Env = commandEnv(os.Environ(), []string{StartsFileEnv}, []string{startsChild + "=" + does})
	if name != "" {
		cmd.Env = append(cmd.Env, StartsFileEnv+"="+name)
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// The commands that a process's Worlds start are counted in the file that its environment names, git apart from the others. With no
// name nothing is written and the commands run all the same. With a name that cannot be used no command runs, and the process fails.
func TestStartsAreCounted(t *testing.T) {
	if does := os.Getenv(startsChild); does != "" {
		startsChildDoes(t, does)
		return
	}
	t.Parallel()
	dir, tree := t.TempDir(), t.TempDir()
	file, none, shut, headless := filepath.Join(dir, "starts"), filepath.Join(dir, "none"), filepath.Join(dir, "shut"), filepath.Join(dir, "headless")
	head := string(StartsHead(tree))
	for name, text := range map[string]string{file: head, shut: head, headless: "..\n"} {
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(shut, 0o444); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		ends bool
	}{{file, false}, {none, true}, {shut, true}, {headless, true}, {"", false}} {
		said, err := startsCopy(dir, c.name, "count")
		if c.ends != (err != nil) || c.ends != strings.Contains(said, c.name+", the file AI_DLC_STARTS_FILE names, cannot take") && c.name != "" {
			t.Errorf("with %q: %v %s", c.name, err, said)
		}
		if got, err := os.ReadFile(file); err != nil || string(got) != head+".g.." {
			t.Errorf("with %q: counted %q, %v", c.name, got, err)
		}
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) != 3 {
		t.Errorf("files that were made: %v %v", left, err)
	}
}

func startsChildDoes(t *testing.T, does string) {
	does, tree, _ := strings.Cut(does, ":")
	switch does {
	case "count":
		run := OSRun(t.TempDir())
		for _, argv := range [][]string{{"true"}, {"git", "--version"}, {"/no/such/program"}, {"sh", "-c", "true; true"}} {
			if out := run(Cmd{Argv: argv}); (out.Err != nil) != (argv[0] == "/no/such/program") || out.Exit > 0 {
				t.Errorf("%v: %+v", argv, out)
			}
		}
		if _, there := OSAlive(os.Getpid()); !there {
			t.Error("this process is said to be gone")
		}
	case "reach":
		here, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(here, "way")
		if err := os.Symlink(tree, link); err != nil {
			t.Fatal(err)
		}
		for _, c := range startsReaches(tree) {
			OSRunEnv(here, func() []string { return commandEnv(os.Environ(), []string{startsChild}, c.has) })(c.cmd)
		}
	}
}

// startsReaches is commands beside the tree, each with whether it reaches into it.
func startsReaches(tree string) []struct {
	name string
	cmd  Cmd
	want string   // the beginning of what is written down
	has  []string // what it inherits beside the rest
} {
	sh := func(words ...string) Cmd { return Cmd{Argv: append([]string{"sh", "-c", "true"}, words...)} }
	with := func(c Cmd, change func(*Cmd)) Cmd { change(&c); return c }
	const named = "a command given a name in it: "
	return []struct {
		name string
		cmd  Cmd
		want string
		has  []string
	}{
		{"nothing of it", with(sh("plain", "/usr/bin", "a/b", "-x/y", "../..", ""), func(c *Cmd) { c.Env = []string{"A=/usr/bin:/bin"} }), "", nil},
		{"its directory", with(sh(), func(c *Cmd) { c.Dir = tree }), "a command run in it: ", nil},
		{"below it, by a link", with(sh(), func(c *Cmd) { c.Dir = "way/sub" }), "a command run in it: ", nil},
		{"its program", Cmd{Argv: []string{"way/sub/run"}}, "a program of it: ", nil},
		{"a word", sh(tree + "/sub"), named, nil},
		{"a word by a link", sh("way"), named, nil},
		{"a name that is not there", sh("way/none/deeper"), named, nil},
		{"a word joined to a flag", sh("-Iway/sub"), named, nil},
		{"a value joined to a flag", sh("--at=way/sub"), named, nil},
		{"a path among others in a script", sh("cat a way/sub;true"), named, nil},
		{"a value of the environment", with(sh(), func(c *Cmd) { c.Env = []string{"A=/usr/bin:way/sub"} }), named, nil},
		{"a value that it inherits", sh(), named, []string{"A=/usr/bin:way/sub"}},
		{"a PWD that it inherits", sh(), "", []string{"PWD=" + tree}},
		{"a PWD that is set for it", with(sh(), func(c *Cmd) { c.Env = []string{"PWD=" + tree} }), named, []string{"PWD=" + tree}},
	}
}

// A command that reaches into the tree is written down before it starts, whatever way it is told where; one that does not is counted alone.
func TestReachesAreWrittenDown(t *testing.T) {
	t.Parallel()
	dir, tree := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(tree, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "sub/run"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "starts")
	run := func(dir, does string) Starts {
		if err := os.WriteFile(file, StartsHead(tree), 0o644); err != nil {
			t.Fatal(err)
		}
		if said, err := startsCopy(dir, file, does); err != nil {
			t.Fatalf("%v %s", err, said)
		}
		text, err := os.ReadFile(file)
		got, ok := ReadStarts(text)
		if err != nil || !ok {
			t.Fatalf("%v %q", err, text)
		}
		return got
	}
	got := run(dir, "reach:"+tree)
	rows := startsReaches(tree)
	left := got.Reaches
	for _, c := range rows {
		if c.want == "" {
			continue
		}
		if len(left) == 0 || !strings.HasPrefix(left[0], c.want) {
			t.Fatalf("%s: written down %q, want %q", c.name, left, c.want)
		}
		left = left[1:]
	}
	if len(left) != 0 || got.All != len(rows) {
		t.Errorf("%d starts of %d; beyond the rows: %q", got.All, len(rows), left)
	}
	// A copy of the test program that stands in the tree logs none of its reads; one beside it is held by what its test gives it.
	if got := run(filepath.Join(tree, "sub"), "count"); len(got.Reaches) != 1 || !strings.HasPrefix(got.Reaches[0], "a program that stands in it: ") {
		t.Errorf("a copy in the tree: %q", got.Reaches)
	}
	if got := run(dir, "count"); len(got.Reaches) != 0 {
		t.Errorf("a copy beside it: %q", got.Reaches)
	}
}

func TestReadStarts(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"tree /a\n":                 "0 0 []",
		"tree /a\n.g.":              "3 1 []",
		"tree /a\n.!g. x\ng!y\n.":   "3 1 [g. x y]",
		"":                          "no",
		"tree /a":                   "no",
		"tree a\n.":                 "no",
		".g.":                       "no",
		"tree /a\n.x":               "no",
		"tree /a\n.!cut in its lin": "no",
	} {
		got := "no"
		if s, ok := ReadStarts([]byte(text)); ok {
			got = strings.Join([]string{strconv.Itoa(s.All), strconv.Itoa(s.Git), "[" + strings.Join(s.Reaches, " ") + "]"}, " ")
		}
		if got != want {
			t.Errorf("%q: %s, want %s", text, got, want)
		}
	}
	if got := namesIn("a b/c=/d"); !slices.Equal(got, []string{"a b/c=/d", "b/c", "/d"}) {
		t.Errorf("%q", got)
	}
}
