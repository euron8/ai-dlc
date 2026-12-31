package basetest

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

func TestAnswers(t *testing.T) {
	t.Parallel()
	asked, answer := 0, base.Out{Stdout: []byte("x")}
	var run func(base.Cmd) base.Out
	fresh := func() {
		asked, answer = 0, base.Out{Stdout: []byte("x")}
		run = Answers(func(base.Cmd) base.Out { asked++; return answer }, []string{"rev-parse", "log"}, []string{"remote"})
	}
	ask := func(line string) base.Out { return run(base.Cmd{Argv: strings.Split(line, " ")}) }

	// Each row asks its lines in order, and git is started so many times.
	for _, c := range []struct {
		name  string
		lines []string
		want  int
	}{
		{"a read twice", []string{"git rev-parse HEAD", "git rev-parse HEAD"}, 1},
		{"a command on neither list between", []string{"git rev-parse HEAD", "git commit -m x", "git rev-parse HEAD"}, 3},
		{"it clears every answer", []string{"git log", "git rev-parse HEAD", "git -C /x commit", "git log", "git rev-parse HEAD"}, 5},
		{"a command on neither list twice", []string{"git commit", "git commit"}, 2},
		{"git with no subcommand between", []string{"git log", "git --version", "git log"}, 3},
		{"another read between", []string{"git rev-parse HEAD", "git log", "git rev-parse HEAD"}, 2},
		{"a read behind git's own options", []string{"git -C /x -c a=b log", "git -C /x -c a=b log"}, 1},
		{"an option's value that is a read's name", []string{"git -C log commit", "git -C log commit"}, 2},
		{"a bare one twice", []string{"git remote", "git remote"}, 1},
		{"a bare one with a word", []string{"git remote", "git remote add o /x", "git remote"}, 3},
		{"a bare one with a word twice", []string{"git remote -v", "git remote -v"}, 2},
		{"what is not git", []string{"git log", "gh log", "gh log", "git log"}, 3},
	} {
		fresh()
		for _, l := range c.lines {
			if out := ask(l); string(out.Stdout) != "x" {
				t.Errorf("%s: %s answers %q", c.name, l, out.Stdout)
			}
		}
		if asked != c.want {
			t.Errorf("%s: %d starts, want %d", c.name, asked, c.want)
		}
	}

	for _, failed := range []base.Out{{Exit: 1}, {Exit: 128}, {Err: errors.New("no git")}} {
		fresh()
		answer = failed
		ask("git log")
		answer = base.Out{Stdout: []byte("then")}
		if out := ask("git log"); asked != 2 || string(out.Stdout) != "then" {
			t.Errorf("after %+v: %d starts, %q: a failure is asked again", failed, asked, out.Stdout)
		}
		if ask("git log"); asked != 2 {
			t.Errorf("after %+v and an answer: %d starts", failed, asked)
		}
	}

	// The output goes elsewhere: the command runs each time, and what was kept stays.
	fresh()
	ask("git log")
	for i, c := range []base.Cmd{{OutputFile: "x"}, {Stdout: &bytes.Buffer{}}, {Stderr: &bytes.Buffer{}}} {
		c.Argv = []string{"git", "log"}
		run(c)
		if run(c); asked != 3+2*i {
			t.Errorf("row %d, output elsewhere: %d starts, want %d", i, asked, 3+2*i)
		}
	}
	if ask("git log"); asked != 7 {
		t.Errorf("the kept answer after them: %d starts, want 7", asked)
	}

	// Each is another question than the one before it.
	fresh()
	ask("git log")
	for i, c := range []base.Cmd{{Dir: "/x"}, {Env: []string{"X"}}, {Unset: []string{"X"}}, {Stdin: []byte("X")}} {
		c.Argv = []string{"git", "log"}
		run(c)
		if run(c); asked != i+2 {
			t.Errorf("row %d, another question: %d starts, want %d", i, asked, i+2)
		}
	}
}

func TestSubcommand(t *testing.T) {
	t.Parallel()
	for line, want := range map[string]string{
		"git log -1":                     "log -1",
		"git -C /x -c a=b diff a..b":     "diff a..b",
		"git --git-dir /x show HEAD:a":   "show HEAD:a",
		"git --git-dir=/x show HEAD:a":   "show HEAD:a",
		"git --work-tree log add f":      "add f",
		"git --namespace log commit":     "commit",
		"git --config-env a=B rev-parse": "rev-parse",
		"git rev-parse --git-dir":        "rev-parse --git-dir",
		"git --version":                  "",
		"git":                            "",
		"gh log":                         "",
	} {
		if got := strings.Join(Subcommand(strings.Split(line, " ")), " "); got != want {
			t.Errorf("%s: %q, want %q", line, got, want)
		}
	}
	if got := Subcommand(nil); got != nil {
		t.Errorf("no words: %q", got)
	}
}
