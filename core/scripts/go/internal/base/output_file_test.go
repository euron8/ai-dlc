package base

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func outputFileText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The child writes only once the test, which has Run's answer by then, says so.
func TestOutputFileLateChild(t *testing.T) {
	dir := t.TempDir()
	got := make(chan Out, 1)
	go func() {
		got <- OSRun(dir)(Cmd{OutputFile: "out", Argv: []string{"/bin/sh", "-c",
			"(while [ ! -f go ]; do sleep 0.02; done; echo late; echo later >&2; : > done) & echo own; exit 4"}})
	}()
	release := func() {
		if err := os.WriteFile(filepath.Join(dir, "go"), nil, 0o644); err != nil {
			t.Error(err)
		}
	}
	select {
	case out := <-got:
		if out.Err != nil || out.Exit != 4 || len(out.Stdout)+len(out.Stderr) != 0 {
			t.Errorf("%+v", out)
		}
	case <-time.After(time.Minute):
		release()
		t.Fatal("Run waits for a child the command left behind")
	}
	if text := outputFileText(t, dir+"/out"); text != "own\n" {
		t.Errorf("at the command's end the file holds %q", text)
	}
	release()
	for end := time.Now().Add(time.Minute); ; time.Sleep(5 * time.Millisecond) {
		if _, err := os.Stat(dir + "/done"); err == nil {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the child did not end")
		}
	}
	if text := outputFileText(t, dir+"/out"); text != "own\nlate\nlater\n" {
		t.Errorf("after the child the file holds %q", text)
	}
}

func TestOutputFileStreams(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/out"
	for _, c := range []struct{ name, script, want string }{
		{"both streams, in the order written", "echo 1; echo 2 >&2; echo 3; echo 4 >&2", "1\n2\n3\n4\n"},
		{"a file that held more is emptied", "echo x", "x\n"},
		{"the input is the null device", "[ -c /dev/fd/0 ] && echo device; cat; echo end", "device\nend\n"},
	} {
		if out := OSRun(dir)(Cmd{OutputFile: path, Argv: []string{"/bin/sh", "-c", c.script}}); out.Err != nil || out.Exit != 0 {
			t.Errorf("%s: %+v", c.name, out)
		}
		if text := outputFileText(t, path); text != c.want {
			t.Errorf("%s: %q, want %q", c.name, text, c.want)
		}
	}
}

func TestOutputFileRefused(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(c *Cmd)
		want error // nil: any
	}{
		{"with Stdout", func(c *Cmd) { c.Stdout = io.Discard }, errOutputFile},
		{"with Stderr", func(c *Cmd) { c.Stderr = &bytes.Buffer{} }, errOutputFile},
		{"with Stdin", func(c *Cmd) { c.Stdin = []byte("x") }, errOutputFile},
		{"with Idle", func(c *Cmd) { c.Idle = time.Hour }, errOutputFile},
		{"in no directory", func(c *Cmd) { c.OutputFile = "none/out" }, os.ErrNotExist},
		{"a .. below no directory", func(c *Cmd) { c.OutputFile = "none/../out" }, os.ErrNotExist},
		{"a directory", func(c *Cmd) { c.OutputFile = "." }, nil},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(dir+"/out", []byte("before\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := Cmd{OutputFile: "out", Argv: []string{"/bin/sh", "-c", ": > ran"}}
		c.set(&cmd)
		out := OSRun(dir)(cmd)
		if out.Err == nil || out.Exit != -1 || c.want != nil && !errors.Is(out.Err, c.want) {
			t.Errorf("%s: %+v, want %v", c.name, out, c.want)
		}
		if _, err := os.Stat(dir + "/ran"); err == nil {
			t.Errorf("%s: the command was run", c.name)
		}
		if text := outputFileText(t, dir+"/out"); text != "before\n" {
			t.Errorf("%s: the file holds %q", c.name, text)
		}
	}
}

// A command an exit function asks the verb's World for is not started, and the file is as it was.
func TestOutputFileFromAnExit(t *testing.T) {
	path := t.TempDir() + "/out"
	if err := os.WriteFile(path, []byte("before\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e := NewExits()
	run := OSRunExits("/", os.Environ, e)
	e.AtExit(func(World) { run(Cmd{OutputFile: path, Argv: []string{"/bin/echo", "x"}}) })
	if panics := e.Run(); len(panics) != 1 || panics[0] != errVerbWorld {
		t.Errorf("%q", panics)
	}
	if text := outputFileText(t, path); text != "before\n" {
		t.Errorf("the file holds %q", text)
	}
}

// Everything but where the output goes is as without the field.
func TestOutputFileOtherwiseTheSame(t *testing.T) {
	t.Setenv("OUTPUT_FILE_GONE", "here")
	dir := t.TempDir()
	if err := os.Mkdir(dir+"/sub", 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		script string
		exit   int
		err    error
		limit  time.Duration
	}{
		{script: "pwd -P; echo $OUTPUT_FILE_SET.$OUTPUT_FILE_GONE.; exit 3", exit: 3},
		{script: "echo x; kill -9 $$", exit: 137},
		{script: "exec sleep 600", exit: -1, err: ErrTimeout, limit: 20 * time.Millisecond},
	} {
		cmd := Cmd{Dir: "sub", Argv: []string{"/bin/sh", "-c", c.script}, Timeout: c.limit,
			Env: []string{"OUTPUT_FILE_SET=set"}, Unset: []string{"OUTPUT_FILE_GONE"}}
		plain := OSRun(dir)(cmd)
		cmd.OutputFile = "out"
		out := OSRun(dir)(cmd)
		if out.Exit != c.exit || out.Err != c.err || plain.Exit != c.exit || plain.Err != c.err {
			t.Errorf("%s: %+v, without the field %+v", c.script, out, plain)
		}
		if text := outputFileText(t, dir+"/out"); text != string(plain.Stdout) {
			t.Errorf("%s: %q, without the field %q", c.script, text, plain.Stdout)
		}
	}
	if out := OSRun(dir)(Cmd{OutputFile: "out", Argv: []string{"./none"}}); out.Exit != -1 || !errors.Is(out.Err, os.ErrNotExist) {
		t.Errorf("no such command: %+v", out)
	}
}
