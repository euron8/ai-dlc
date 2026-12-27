package record_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// Must-not 32
func TestMergeLeadNames(t *testing.T) {
	for name, ok := range map[string]bool{
		"s1-1": true, "s12-B6-rebind": true, "s3-5-browser_smoke": true, "s1-_x": true,
		"": false, "s1": false, "s1-": false, "s-1": false, "s1a-1": false, "x1-1": false, "s1--1": false,
		"s1-a.b": false, "s1-a/b": false, "s1-a b": false, "s1-é": false, "s1-1\n": false,
	} {
		sprint, idx, got := record.MergeLeadNameSplit(name)
		if got != ok {
			t.Errorf("%q: %v", name, got)
		}
		back, made := record.MergeLeadName(sprint, idx)
		if made != ok || ok && back != name {
			t.Errorf("%q came back as %q, %v", name, back, made)
		}
	}
}

// Must-not 30, 31
func TestMergeLeadText(t *testing.T) {
	const have = "dispatch: a\nworktree: w: x\ndispatch: b\ndispatched: c\n\nlast: no newline"
	for key, want := range map[string]string{"dispatch": "a", "worktree": "w: x", "last": "no newline", "none": "-", "dispat": "-"} {
		got, ok := record.MergeLeadTextGet([]byte(have), key)
		if !ok {
			got = "-"
		}
		if got != want {
			t.Errorf("%s: %q, want %q", key, got, want)
		}
	}
	// Every line of the key goes and the new one is last; the rest stays as it was.
	if got := string(record.MergeLeadTextPut([]byte(have), "dispatch", "d")); got != "worktree: w: x\ndispatched: c\n\nlast: no newline\ndispatch: d\n" {
		t.Errorf("put: %q", got)
	}
	if got := string(record.MergeLeadTextPut(nil, "k", "")); got != "k: \n" {
		t.Errorf("put in nothing: %q", got)
	}
}

func mergeLeadCommit(t *testing.T, w base.World, dir string) string {
	t.Helper()
	for _, args := range [][]string{
		{"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "c"}, {"rev-parse", "HEAD"},
	} {
		out := w.Run(base.Cmd{Dir: dir, Argv: append([]string{"git"}, args...)})
		if out.Err != nil || out.Exit != 0 {
			t.Fatalf("git %v: %v %s", args, out.Err, out.Stderr)
		}
		if args[0] == "rev-parse" {
			return strings.TrimRight(string(out.Stdout), "\n")
		}
	}
	return ""
}

func mergeLeadGit(t *testing.T, w base.World, args ...string) {
	t.Helper()
	if out := w.Run(base.Cmd{Argv: append([]string{"git"}, args...)}); out.Err != nil || out.Exit != 0 {
		t.Fatalf("git %v: %v %s", args, out.Err, out.Stderr)
	}
}

// A linked worktree finds the record of its main checkout; another repository has its own; a leaked repository
// variable changes neither. Must-not 32, 41
func TestMergeLeadPath(t *testing.T) {
	w, _ := basetest.World(t)
	mergeLeadCommit(t, w, "")
	linked, other := filepath.Join(t.TempDir(), "linked"), filepath.Join(t.TempDir(), "other")
	mergeLeadGit(t, w, "worktree", "add", "-q", "--detach", linked)
	mergeLeadGit(t, w, "init", "-q", other)
	want := w.Root + "/.git/ai-dlc/stories/s1-1"
	other, _ = filepath.EvalSymlinks(other)
	for repo, path := range map[string]string{".": want, "core": want, linked: want, other: other + "/.git/ai-dlc/stories/s1-1"} {
		run := w.Run
		leaky := w
		leaky.Run = func(c base.Cmd) base.Out {
			dropped := false
			for _, name := range c.Unset {
				dropped = dropped || name == "GIT_DIR"
			}
			if !dropped {
				c.Env = append(c.Env, "GIT_DIR=/nowhere")
			}
			return run(c)
		}
		if got, err := record.MergeLeadPath(leaky, repo, "s1-1"); err != nil || got != path {
			t.Errorf("%s: %q, %v; want %q", repo, got, err, path)
		}
	}
	if _, err := record.MergeLeadPath(w, ".", "s1-1.2"); !errors.Is(err, record.ErrMergeLeadName) {
		t.Errorf("a refused name: %v", err)
	}
	for _, repo := range []string{t.TempDir(), "none", ".git/HEAD"} {
		if got, err := record.MergeLeadPath(w, repo, "s1-1"); err == nil || errors.Is(err, record.ErrMergeLeadName) {
			t.Errorf("%s: %q, %v", repo, got, err)
		}
	}
}

// Must-not 30, 31, 33
func TestMergeLeadFile(t *testing.T) {
	w, _ := basetest.World(t)
	path, err := record.MergeLeadPath(w, ".", "s1-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, found, err := record.MergeLeadGet(w, path, "dispatch"); found || err != nil {
		t.Errorf("no record: %v %v", found, err)
	}
	if has, kept, err := record.MergeLeadPutFirst(w, path, "dispatch", "a"); has != "a" || kept || err != nil {
		t.Errorf("first: %q %v %v", has, kept, err)
	}
	if has, kept, err := record.MergeLeadPutFirst(w, path, "dispatch", "b"); has != "a" || !kept || err != nil {
		t.Errorf("second: %q %v %v", has, kept, err)
	}
	for _, v := range []string{"/w", "/other"} {
		if err := record.MergeLeadAppend(w, path, "worktree", v); err != nil {
			t.Fatal(err)
		}
	}
	if err := record.MergeLeadAppend(w, path, "deliverable", "/w/d.md"); err != nil {
		t.Fatal(err)
	}
	if err := record.MergeLeadPutMany(w, path, []record.MergeLeadLine{{Key: "x", Value: "1"}, {Key: "y", Value: "2"}, {Key: "x", Value: "3"}}); err != nil {
		t.Fatal(err)
	}
	if err := record.MergeLeadPut(w, path, "y", "4"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if string(b) != "dispatch: a\nworktree: /w\ndeliverable: /w/d.md\nx: 3\ny: 4\n" {
		t.Errorf("the record: %q", b)
	}
	// What cannot be read is never written over.
	if err := os.Mkdir(filepath.Join(filepath.Dir(path), "s1-2"), 0o755); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(filepath.Dir(path), "s1-2")
	if err := record.MergeLeadPut(w, dir, "k", "v"); err == nil {
		t.Error("a record that cannot be read was written")
	}
	if _, _, err := record.MergeLeadGet(w, dir, "k"); err == nil {
		t.Error("a record that cannot be read reads as empty")
	}
}

// Must-not 33
func TestMergeLeadList(t *testing.T) {
	w, _ := basetest.World(t)
	beside, err := record.MergeLeadPath(w, ".", "s9-9")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := record.MergeLeadList(w, beside, "1"); len(got) != 0 || err != nil {
		t.Errorf("no directory: %v %v", got, err)
	}
	dir := filepath.Join(w.Root, ".git", "ai-dlc", "stories")
	if err := os.MkdirAll(filepath.Join(dir, "s1-dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"s1-2", "s1-1", "s11-1", "s1-1.tmp.77", "s1-", "s01-1"} {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := record.MergeLeadList(w, beside, "1")
	if err != nil || strings.Join(got, " ") != dir+"/s1-1 "+dir+"/s1-2" {
		t.Errorf("%v %v", got, err)
	}
	for _, sprint := range []string{"", "x", "1-1"} {
		if _, err := record.MergeLeadList(w, beside, sprint); sprint != "1-1" && err == nil {
			t.Errorf("sprint %q was listed", sprint)
		}
	}
}

// Twenty processes each put a key of their own while the record is watched: every key is there afterwards, and
// nobody ever saw part of a line. Must-not 31
func TestMergeLeadManyPuts(t *testing.T) {
	at := func(root string) string { return filepath.Join(root, "stories", "s1-1") }
	if i, w, ok := checkpointContender(); ok {
		if err := record.MergeLeadPut(w, at(w.Root), fmt.Sprintf("k%02d", i), strings.Repeat("v", 200)); err != nil {
			t.Fatal(err)
		}
		return
	}
	w, _ := basetest.World(t)
	path := at(w.Root)
	seen := 0
	look := func() {
		b, err := os.ReadFile(path)
		if os.IsNotExist(err) && seen == 0 {
			return
		}
		lines := strings.Split(string(b), "\n")
		if err != nil || lines[len(lines)-1] != "" || len(lines)-1 < seen {
			t.Fatalf("after %d lines: %v %q", seen, err, b)
		}
		seen = len(lines) - 1
		for _, l := range lines[:seen] {
			if len(l) != len("k00: ")+200 {
				t.Fatalf("part of a line: %q", l)
			}
		}
	}
	checkpointContend(t, "TestMergeLeadManyPuts", w.Root, look)
	look()
	for i := 0; i < checkpointContenders; i++ {
		if _, found, err := record.MergeLeadGet(w, path, fmt.Sprintf("k%02d", i)); !found || err != nil {
			t.Errorf("key %d is lost (%v)", i, err)
		}
	}
	if seen != checkpointContenders {
		t.Errorf("%d lines", seen)
	}
}

// Twenty processes each bring another first dispatch: one is kept, whole. Must-not 30
func TestMergeLeadManyFirsts(t *testing.T) {
	at := func(root string) string { return filepath.Join(root, "stories", "s1-1") }
	if i, w, ok := checkpointContender(); ok {
		if _, _, err := record.MergeLeadPutFirst(w, at(w.Root), "dispatch", fmt.Sprint(i)); err != nil {
			t.Fatal(err)
		}
		return
	}
	w, _ := basetest.World(t)
	first := ""
	look := func() {
		if b, err := os.ReadFile(at(w.Root)); err == nil {
			if first == "" {
				first = string(b)
			}
			if string(b) != first || strings.Count(first, "\n") != 1 {
				t.Fatalf("%q after %q", b, first)
			}
		}
	}
	checkpointContend(t, "TestMergeLeadManyFirsts", w.Root, look)
	if look(); first == "" {
		t.Error("nothing was recorded")
	}
}

// A shell reads a record's lines with a plain loop, as it always has.
func TestMergeLeadShellReads(t *testing.T) {
	w, _ := basetest.World(t)
	path := filepath.Join(w.Root, "stories", "s1-1")
	for _, l := range [][2]string{{"dispatch", "abc"}, {"worktree", "/a b"}} {
		if err := record.MergeLeadAppend(w, path, l[0], l[1]); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("/bin/bash", "-c", `while IFS= read -r ln; do printf '[%s|%s]' "${ln%%: *}" "${ln#*: }"; done < "$1"`, "x", path)
	if out, err := cmd.Output(); err != nil || string(out) != "[dispatch|abc][worktree|/a b]" {
		t.Errorf("%q %v", out, err)
	}
}

// A key or a value holding a line break is refused, and the record stays as it was. Must-not 31
func TestMergeLeadLineBreak(t *testing.T) {
	w, _ := basetest.World(t)
	path := filepath.Join(w.Root, "stories", "s1-1")
	first := func(key, value string) error {
		_, _, err := record.MergeLeadPutFirst(w, path, key, value)
		return err
	}
	for name, put := range map[string]func(key, value string) error{
		"put":    func(k, v string) error { return record.MergeLeadPut(w, path, k, v) },
		"append": func(k, v string) error { return record.MergeLeadAppend(w, path, k, v) },
		"first":  first,
		"many": func(k, v string) error {
			return record.MergeLeadPutMany(w, path, []record.MergeLeadLine{{Key: "sound", Value: "1"}, {Key: k, Value: v}})
		},
	} {
		had, _ := os.ReadFile(path)
		for _, l := range [][2]string{{"k", "a\nb"}, {"k", "a\r"}, {"k\n", "a"}, {"\rk", "a"}} {
			if err := put(l[0], l[1]); !errors.Is(err, record.ErrMergeLeadValue) {
				t.Errorf("%s %q: %v", name, l, err)
			}
		}
		if now, _ := os.ReadFile(path); string(now) != string(had) {
			t.Errorf("%s: the record changed: %q", name, now)
		}
		if err := put("k-"+name, "a\tb \\n"); err != nil {
			t.Errorf("%s: a value of one line: %v", name, err)
		}
	}
}

// Every refusal made here names its path or its name on one line, and still wraps its reason.
func TestMergeLeadShownPath(t *testing.T) {
	w, _ := basetest.World(t)
	out := t.TempDir() // in no repository
	if err := os.Mkdir(filepath.Join(out, "a\nb"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"f\ng", "zero\nbyte"} {
		if err := os.WriteFile(filepath.Join(out, name), []byte("k: \x00\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	path := func(repo, name string) error { _, err := record.MergeLeadPath(w, repo, name); return err }
	_, zero := record.MergeLeadRead(w, filepath.Join(out, "zero\nbyte"))
	for _, c := range []struct {
		err   error
		says  string
		wraps error
	}{
		{path(".", "s1-a\nb"), `'"s1-a\nb"' is not s<N>`, record.ErrMergeLeadName},
		{path(filepath.Join(out, "f\ng"), "s1-1"), `f\ng" is not a directory`, nil},
		{path(filepath.Join(out, "a\nb"), "s1-1"), `a\nb" is not in a git repository`, nil},
		{zero, `zero\nbyte" holds a zero byte`, record.ErrMergeLeadZero},
	} {
		if c.err == nil || strings.Contains(c.err.Error(), "\n") || !strings.Contains(c.err.Error(), c.says) || c.wraps != nil && !errors.Is(c.err, c.wraps) {
			t.Errorf("%s: %v", c.says, c.err)
		}
	}
	if err := path(out, "s1-1"); err == nil || err.Error() != out+" is not in a git repository" {
		t.Errorf("a plain path: %v", err)
	}
}
