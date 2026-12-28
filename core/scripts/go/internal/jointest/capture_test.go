package jointest

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

// capture is a regular file that takes what a command prints. A Go pipe is no place for the output of a shell script:
// bash 3.2 gives up an echo when a child's end interrupts its write to a pipe, so the script's exit would depend on how
// busy the computer is. A write to a regular file is not interrupted.
type capture struct {
	*os.File
	t *testing.T
}

func newCapture(t *testing.T) capture {
	t.Helper()
	f, err := os.CreateTemp("", "capture")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	// The open file is all that is used: its name goes now, so that nothing is left behind.
	if err := os.Remove(f.Name()); err != nil {
		t.Fatal(err)
	}
	return capture{f, t}
}

// String is all that was printed so far.
func (c capture) String() string {
	c.t.Helper()
	b, err := io.ReadAll(io.NewSectionReader(c.File, 0, 1<<40))
	if err != nil {
		c.t.Fatal(err)
	}
	return string(b)
}

// TestHelpersCaptureInAFile: each helper that judges what a shell script prints gives it a regular file, not a pipe. The
// script says of each of its two outputs whether it is one.
func TestHelpersCaptureInAFile(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "which")
	text := "#!/bin/bash\nk() { if [ -f \"$1\" ]; then echo file; else echo other; fi; }\nk /dev/stdout\nk /dev/stderr >&2\n"
	if err := os.WriteFile(script, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
	held, err := os.Open(script)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	tr := &tree{t: t, src: dir, home: dir, tmp: dir, held: held}
	fp := &frameProject{t: t, tr: tr, dir: dir, hook: script, home: dir}
	pp := &pushProject{t: t, dir: dir, home: dir, env: os.Environ()}

	both, _ := installRun(t, os.Environ(), dir, script)
	dec, _ := decShell(t, script, nil)
	hook := fp.hookRun(nil, nil)
	launch := tr.runEnv(os.Environ(), "", "which")
	push, _ := pp.git(dir, "-c", "alias.which=!'"+script+"'", "which")
	timedOut, timedErr, _ := timedScript(t, dir, dir, script)
	for _, c := range []struct{ name, got, want string }{
		{"installRun", both, "file\nfile\n"},
		{"decShell", dec, "file\n"},
		{"hookRun, output", hook.stdout, "file\n"},
		{"hookRun, errors", hook.stderr, "file\n"},
		{"runEnv, output", launch.stdout, "file\n"},
		{"runEnv, errors", launch.stderr, "file\n"},
		{"the push project's git", push, "file\nfile\n"},
		{"timedScript, output", timedOut, "file\n"},
		{"timedScript, errors", timedErr, "file\n"},
	} {
		if c.got != c.want {
			t.Errorf("%s: the script says %q, want %q", c.name, c.got, c.want)
		}
	}
}
