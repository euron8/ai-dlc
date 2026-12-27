package update

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestClassifyBlocks(t *testing.T) {
	w, _ := basetest.World(t)
	for _, c := range []struct {
		name, a, b string
		want       []ClassifyBlock
	}{
		{"same", "a\n", "a\n", nil},
		{"one line", "a\nb\nc\n", "a\nX\nc\n", []ClassifyBlock{{AFirst: 2, BFirst: 2, A: []string{"b"}, B: []string{"X"}}}},
		{"added", "a\nc\n", "a\nb\nc\n", []ClassifyBlock{{AFirst: 1, BFirst: 2, B: []string{"b"}}}},
		{"from nothing", "", "a\n", []ClassifyBlock{{BFirst: 1, B: []string{"a"}}}},
		{"to nothing", "a\n", "", []ClassifyBlock{{AFirst: 1, A: []string{"a"}}}},
		{"two places", "a\nb\nc\n", "A\nb\nC\n", []ClassifyBlock{
			{AFirst: 1, BFirst: 1, A: []string{"a"}, B: []string{"A"}}, {AFirst: 3, BFirst: 3, A: []string{"c"}, B: []string{"C"}}}},
		{"lines that look like headers", "-- x\n@@ -1 +1 @@\n", "++ y\n\\ z\n", []ClassifyBlock{
			{AFirst: 1, BFirst: 1, A: []string{"-- x", "@@ -1 +1 @@"}, B: []string{"++ y", `\ z`}}}},
		{"only the last newline", "a\nb\n", "a\nb", []ClassifyBlock{
			{AFirst: 2, BFirst: 2, A: []string{"b"}, B: []string{"b"}, BOpen: true}}},
		{"carriage return", "a\n", "a\r\n", []ClassifyBlock{{AFirst: 1, BFirst: 1, A: []string{"a"}, B: []string{"a\r"}}}},
		{"NUL and a byte that is not UTF-8", "a\x00\n", "a\xff\n", []ClassifyBlock{
			{AFirst: 1, BFirst: 1, A: []string{"a\x00"}, B: []string{"a\xff"}}}},
		{"empty lines", "a\n", "a\n\n\n", []ClassifyBlock{{AFirst: 1, BFirst: 2, B: []string{"", ""}}}},
	} {
		got, err := ClassifyBlocks(w, []byte(c.a), []byte(c.b))
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, %v\nwant %+v", c.name, got, err, c.want)
		}
	}
}

// The scratch files lie inside a project whose settings and attributes change every comparison made there, and
// the caller's home and environment say the same.
func TestClassifyBlocksObeysNoSettings(t *testing.T) {
	w, c := basetest.World(t)
	home := t.TempDir()
	put := func(p, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const attributes = "* text eol=crlf diff=odd filter=shout\n"
	const settings = "[core]\n autocrlf = true\n[diff]\n external = /usr/bin/false\n interHunkContext = 9\n[diff \"odd\"]\n textconv = /usr/bin/true\n" +
		" command = /usr/bin/false\n[filter \"shout\"]\n clean = tr a-z A-Z\n required = true\n"
	put(w.Root+"/tmp/.gitattributes", attributes)
	put(w.Root+"/.gitattributes", attributes)
	put(w.Root+"/.git/info/attributes", attributes)
	put(home+"/.config/git/attributes", attributes)
	put(home+"/xdg/git/attributes", attributes)
	put(home+"/xdg/git/config", settings)
	put(home+"/.gitconfig", settings)
	own, err := os.ReadFile(w.Root + "/.git/config")
	if err != nil {
		t.Fatal(err)
	}
	put(w.Root+"/.git/config", string(own)+settings)
	c.SetEnv("TMPDIR", w.Root+"/tmp")

	hostile := []string{"HOME=" + home, "GIT_CONFIG_GLOBAL=" + home + "/.gitconfig", "XDG_CONFIG_HOME=" + home + "/xdg", "GIT_DIR=" + w.Root + "/.git", "GIT_WORK_TREE=" + w.Root,
		"GIT_EXTERNAL_DIFF=/usr/bin/false", "GIT_DIFF_OPTS=-u5", "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=diff.interHunkContext",
		"GIT_CONFIG_VALUE_0=9", "GIT_CONFIG_PARAMETERS='diff.interHunkContext'='9'"}
	run := w.Run
	var inside bool
	inherit := func(cmd base.Cmd) base.Out {
		inside = inside || strings.HasPrefix(cmd.Dir, w.Root+"/tmp/")
		var env []string
		for _, e := range hostile {
			if name, _, _ := strings.Cut(e, "="); !slices.Contains(cmd.Unset, name) {
				env = append(env, e)
			}
		}
		cmd.Env = append(env, cmd.Env...)
		return run(cmd)
	}
	w.Run = inherit

	a, b := []byte("one\ntwo\nthree\nfour\n"), []byte("one\r\nTwo\r\nthree\nFour\n")
	want := []ClassifyBlock{{AFirst: 1, BFirst: 1, A: []string{"one", "two"}, B: []string{"one\r", "Two\r"}},
		{AFirst: 4, BFirst: 4, A: []string{"four"}, B: []string{"Four"}}}
	got, err := ClassifyBlocks(w, a, b)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v\nwant %+v", got, err, want)
	}
	if !inside {
		t.Error("the comparison did not run inside the project, so this test held nothing")
	}
	if left, _ := os.ReadDir(w.Root + "/tmp"); len(left) != 1 {
		t.Errorf("scratch left behind: %v", left)
	}
	// The same command without the isolation does obey them.
	put(w.Root+"/tmp/x/a", string(a))
	put(w.Root+"/tmp/x/b", string(b))
	argv := slices.DeleteFunc(classifyBlocksArgs(), func(s string) bool { return s == "-c" || strings.HasPrefix(s, "core.") })
	out := run(base.Cmd{Dir: w.Root + "/tmp/x", Argv: argv, Env: []string{"HOME=" + home}})
	if got, err := classifyBlocksParse(string(out.Stdout)); err == nil && reflect.DeepEqual(got, want) {
		t.Error("the settings change nothing without the isolation either")
	}
}

func TestClassifyBlocksRefuses(t *testing.T) {
	w, _ := basetest.World(t)
	run := w.Run
	for _, c := range []struct {
		name string
		out  base.Out
	}{
		{"exit 1, no output", base.Out{Exit: 1}},
		{"exit 0 on texts that differ", base.Out{}},
		{"exit 128", base.Out{Exit: 128, Stdout: []byte("@@ -1 +1 @@\n-a\n+b\n")}},
		{"cut short", base.Out{Exit: 1, Stdout: []byte("@@ -1,2 +1 @@\n-a\n")}},
		{"a line too many", base.Out{Exit: 1, Stdout: []byte("@@ -1 +1 @@\n-a\n+b\n+c\n")}},
		{"binary", base.Out{Exit: 1, Stdout: []byte("Binary files a/a and b/b differ\n")}},
	} {
		w.Run = func(base.Cmd) base.Out { return c.out }
		if got, err := ClassifyBlocks(w, []byte("a\n"), []byte("b\n")); err == nil {
			t.Errorf("%s: %+v and no error", c.name, got)
		}
	}
	w.Run = run
}
