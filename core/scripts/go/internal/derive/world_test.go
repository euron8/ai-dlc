package derive

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const fence = "```"

// doc is a document of derived blocks: each pair a command and its recorded output.
func doc(pairs ...string) string {
	var b strings.Builder
	b.WriteString("# Doc\n\n")
	for i := 0; i+1 < len(pairs); i += 2 {
		b.WriteString(fence + "derived\n$ " + pairs[i] + "\n")
		if pairs[i+1] != "" {
			b.WriteString(pairs[i+1] + "\n")
		}
		b.WriteString(fence + "\n\n")
	}
	return b.String()
}

// tw is a test World with a data file every test derives from.
type tw struct {
	t *testing.T
	w base.World
	c *basetest.Control
}

func newWorld(t *testing.T, opts ...basetest.Option) *tw {
	t.Helper()
	w, c := basetest.World(t, opts...)
	return seeded(&tw{t: t, w: w, c: c})
}

// newWorldToChange is newWorld for a test that then changes its repository with git.
func newWorldToChange(t *testing.T, why basetest.WhyChange, opts ...basetest.Option) *tw {
	t.Helper()
	w, c := basetest.WorldToChange(t, why, opts...)
	return seeded(&tw{t: t, w: w, c: c})
}

func seeded(x *tw) *tw {
	x.t.Helper()
	x.put("data.txt", "alpha\nbeta\nalpha gamma\n")
	return x
}

func (x *tw) abs(rel string) string {
	if filepath.IsAbs(rel) {
		return rel
	}
	return filepath.Join(x.w.Root, rel)
}

func (x *tw) put(rel, content string) string {
	x.t.Helper()
	p := x.abs(rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		x.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		x.t.Fatal(err)
	}
	return p
}

func (x *tw) exists(rel string) bool {
	_, err := os.Lstat(x.abs(rel))
	return err == nil
}

func (x *tw) run(verb string, args ...string) (base.Result, string, string) {
	x.t.Helper()
	r := base.Call(x.w, verb, args...)
	return r, string(r.Printed), string(r.PrintedErr)
}

// git runs git in a directory through the World, so no inherited GIT_ variable reaches it.
func (x *tw) git(dir string, args ...string) string {
	x.t.Helper()
	argv := append([]string{"git", "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)
	out := x.w.Run(base.Cmd{Dir: dir, Argv: argv})
	if out.Err != nil || out.Exit != 0 {
		x.t.Fatalf("git %v: exit %d %v\n%s%s", args, out.Exit, out.Err, out.Stdout, out.Stderr)
	}
	return strings.TrimSpace(string(out.Stdout))
}

func (x *tw) commit() {
	x.t.Helper()
	x.git(x.w.Root, "add", "-A")
	x.git(x.w.Root, "commit", "-q", "--allow-empty", "-m", "c")
}

// prepGit runs git in a preparation, as tw.git does in a test.
func prepGit(m *basetest.Making, dir string, args ...string) error {
	argv := append([]string{"git", "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)
	out := m.World.Run(base.Cmd{Dir: dir, Argv: argv})
	if out.Err != nil || out.Exit != 0 {
		return fmt.Errorf("git %v: exit %d %v\n%s%s", args, out.Exit, out.Err, out.Stdout, out.Stderr)
	}
	return nil
}

// prepCommit writes files into the preparation's project and commits all of it.
func prepCommit(m *basetest.Making, files map[string]string) error {
	for rel, content := range files {
		p := filepath.Join(m.World.Root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			return err
		}
	}
	if err := prepGit(m, m.World.Root, "add", "-A"); err != nil {
		return err
	}
	return prepGit(m, m.World.Root, "commit", "-q", "--allow-empty", "-m", "c")
}

// copyWorld is a copy of a prepared state, and the places of it.
func copyWorld(t *testing.T, k *basetest.Prepared) (*tw, basetest.Places) {
	t.Helper()
	w, c, places := k.Copy(t)
	return &tw{t: t, w: w, c: c}, places
}

// spy wraps the World's Run: every start is counted by kind, and env is added to each.
type spy struct {
	mu          sync.Mutex
	words, runs int
	other       int
	env         []string
}

func (x *tw) spy(env ...string) *spy {
	s := &spy{env: env}
	real := x.w.Run
	x.w.Run = func(c base.Cmd) base.Out {
		s.mu.Lock()
		switch {
		case argvHas(c.Argv, wordsScript):
			s.words++
		case argvHas(c.Argv, runScript):
			s.runs++
		default:
			s.other++
		}
		s.mu.Unlock()
		c.Env = append(append([]string(nil), c.Env...), s.env...)
		return real(c)
	}
	return s
}

func wantExit(t *testing.T, r base.Result, exit int, out, errOut string) {
	t.Helper()
	if r.Exit != exit {
		t.Fatalf("exit %d, want %d\nstdout: %s\nstderr: %s", r.Exit, exit, out, errOut)
	}
}

func wantValues(t *testing.T, r base.Result, want map[string]string) {
	t.Helper()
	if !reflect.DeepEqual(r.Values, want) {
		t.Fatalf("values %v, want %v", r.Values, want)
	}
}

func rules(r base.Result) []string {
	var out []string
	for _, f := range r.Findings {
		out = append(out, f.Rule+"@"+strconv.Itoa(f.Line))
	}
	return out
}

var layouts = map[string][]basetest.Option{"distribution": nil, "installed": {basetest.Installed()}}

func TestCheckVerb(t *testing.T) {
	for name, opts := range layouts {
		t.Run(name, func(t *testing.T) {
			x := newWorld(t, opts...)
			good := x.put("docs/good.md", doc("grep -c alpha data.txt", "2", "grep -n beta data.txt", "2:beta", "grep -c nothing data.txt", "0", "grep zzz data.txt", ""))
			r, out, errOut := x.run(CheckVerb, good)
			wantExit(t, r, 0, out, errOut)
			if out != "OK: 4 derivation(s) in 4 block(s) across 1 file(s) reproduce.\n" || errOut != "" || len(r.Findings) != 0 {
				t.Fatalf("reproduce: %q %q %v", out, errOut, r.Findings)
			}
			wantValues(t, r, map[string]string{"outcome": "reproduce", "checked": "4", "failed": "0"})

			// The twin of the stdin reader below: the same count with its file named, piped on.
			twin := x.put("docs/twin.md", doc("grep -c X data.txt | cat", "0"))
			if r, out, errOut := x.run(CheckVerb, twin); r.Exit != 0 {
				t.Fatalf("a command that names its file: exit %d %q %q", r.Exit, out, errOut)
			}
			bad := x.put("docs/bad.md", doc("grep -c alpha data.txt", "5", "rm data.txt", "", "grep -c X", "0", "grep -c X data.txt", "0"))
			r, out, errOut = x.run(CheckVerb, bad)
			wantExit(t, r, 1, out, errOut)
			if got, want := rules(r), []string{RuleStale + "@4", RuleRefused + "@9", RuleReadsStdin + "@13"}; !reflect.DeepEqual(got, want) {
				t.Fatalf("findings %v, want %v", got, want)
			}
			if f := r.Findings[0]; f.Path != bad || !strings.Contains(f.Text, "recorded: 5; actual: 2") {
				t.Errorf("the stale finding: %+v", f)
			}
			if out != "" || !strings.Contains(errOut, "FAIL: 3 stale or unrunnable derivation(s) of 4 checked in 1 file(s).") {
				t.Errorf("stdout %q stderr %q", out, errOut)
			}
			wantValues(t, r, map[string]string{"outcome": "stale", "checked": "4", "failed": "3"})
			if !x.exists("data.txt") {
				t.Fatal("a refused command ran")
			}
			// Both files, and the relative spelling.
			r, out, errOut = x.run(CheckVerb, "docs/good.md", bad)
			wantExit(t, r, 1, out, errOut)
			wantValues(t, r, map[string]string{"outcome": "stale", "checked": "8", "failed": "3"})
			if r.Findings[0].Path != bad {
				t.Errorf("a finding's path is not the target as given: %s", r.Findings[0].Path)
			}
			for _, args := range [][]string{nil, {"--all"}, {"--help"}} {
				if r, _, errOut := x.run(CheckVerb, args...); r.Exit != 2 || !strings.HasPrefix(errOut, "usage: "+CheckVerb+" [--all]") {
					t.Errorf("%v: exit %d %q", args, r.Exit, errOut)
				}
			}
		})
	}
}

// A grammar finding is a finding: a block never closed, and an opener with a carriage return.
func TestCheckGrammar(t *testing.T) {
	x := newWorld(t)
	p := x.put("g.md", fence+"derived\r\n$ grep -c alpha data.txt\r\n9\r\n"+fence+"\r\n\n"+fence+"derived\n$ grep -c alpha data.txt\n2\n$ grep -c beta data.txt\n7\n")
	r, out, errOut := x.run(CheckVerb, p)
	wantExit(t, r, 1, out, errOut)
	if got, want := rules(r), []string{RuleGrammar + "@1", RuleGrammar + "@6"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("findings %v, want %v", got, want)
	}
	// The pair before the unclosed block's last command ran; the last one, whose output has no end, did not.
	wantValues(t, r, map[string]string{"outcome": "stale", "checked": "1", "failed": "2"})
}

// The pairs the check judges are the pairs the block reader returns, on one table.
func TestBlocksDriveTheCheck(t *testing.T) {
	x := newWorld(t)
	for i, tc := range blockCases {
		p := x.put("b"+strconv.Itoa(i)+".md", tc.text)
		got, err := List(x.w, Options{Targets: []string{p}})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		var want []Listed
		for _, pr := range allPairs(tc.blocks) {
			want = append(want, Listed{Path: p, Line: pr.Line, Command: pr.Command})
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: listed %v, want %v", tc.name, got, want)
		}
		rep := Run(x.w, Options{Targets: []string{p}})
		if len(rep.Derivations) != len(want) {
			t.Errorf("%s: %d derivation(s) judged, %d pair(s) read", tc.name, len(rep.Derivations), len(want))
		}
		for j, d := range rep.Derivations {
			if d.Line != want[j].Line || d.Command != want[j].Command {
				t.Errorf("%s: judged %d %q, read %d %q", tc.name, d.Line, d.Command, want[j].Line, want[j].Command)
			}
		}
	}
}

// No refused command runs: the file each would have written is absent.
func TestRefusedCommandsWriteNothing(t *testing.T) {
	x := newWorld(t)
	cmds := []string{
		"sed -n 'w canary' data.txt", "sed 's/a/b/w canary' data.txt", "sed '/a/w canary' data.txt", "sed 's/a/b/gw canary' data.txt",
		"sed -n '$w canary' data.txt", "sed -n '1,3w canary' data.txt", "sed -n '2!w canary' data.txt", "sed -n '/alpha/wp' data.txt",
		"sort -o canary data.txt", "grep alpha data.txt > canary", "awk '{print > \"canary\"}' data.txt", "grep alpha data.txt | tee canary",
		"cp data.txt canary", "touch canary", "grep -c a data.txt; touch canary", "grep -c a data.txt && touch canary", "echo $(touch canary)",
		"echo `touch canary`", "find . -name data.txt -exec touch canary ;", "git -c core.pager='touch canary' log", "uniq data.txt canary",
		"grep alpha data.txt\ntouch canary",
	}
	var pairs []string
	for _, c := range cmds {
		if strings.Contains(c, "\n") {
			continue
		}
		pairs = append(pairs, c, "")
	}
	p := x.put("r.md", doc(pairs...))
	r, out, errOut := x.run(CheckVerb, p)
	wantExit(t, r, 1, out, errOut)
	if len(r.Findings) != len(pairs)/2 {
		t.Fatalf("%d finding(s) for %d command(s):\n%s", len(r.Findings), len(pairs)/2, errOut)
	}
	for i, f := range r.Findings {
		if f.Rule != RuleRefused {
			t.Errorf("%q: %s", pairs[2*i], f.Rule)
		}
	}
	for _, c := range cmds {
		if a := Admit(x.w, "", c); a.Admitted || a.Reason == "" || a.Unrun != "" {
			t.Errorf("%q: %+v", c, a)
		}
		if got := RunCommand(x.w, "", c, time.Time{}); got.Refused == "" {
			t.Errorf("RunCommand ran %q", c)
		}
	}
	names, _ := x.w.FS.ReadDir(x.w.Root)
	for _, n := range names {
		if n != "data.txt" && n != "r.md" && n != ".git" && n != "core" {
			t.Errorf("a refused command left %s", n)
		}
	}
}

// What starts, and when. A refusal the byte scan makes starts nothing at all; one the walk makes starts
// bash once, for the words, and never the command.
func TestStartsAreCounted(t *testing.T) {
	x := newWorld(t)
	s := x.spy()
	if a := Admit(x.w, "", "grep -c a data.txt; rm data.txt"); a.Admitted {
		t.Fatal("a chain was admitted")
	}
	if s.words+s.runs+s.other != 0 {
		t.Fatalf("a byte-scan refusal started %d+%d+%d command(s)", s.words, s.runs, s.other)
	}
	if got := RunCommand(x.w, "", "rm data.txt", time.Time{}); got.Refused == "" {
		t.Fatal("rm ran")
	}
	if s.words != 1 || s.runs != 0 {
		t.Fatalf("a walk refusal: %d word start(s), %d run(s)", s.words, s.runs)
	}
	// The control: an admitted command is one of each.
	if got := RunCommand(x.w, "", "grep -c alpha data.txt", time.Time{}); got.Refused != "" || got.Unrun != "" || string(got.Output) != "2\n" || got.Status != 0 {
		t.Fatalf("an admitted command: %+v", got)
	}
	if s.words != 2 || s.runs != 1 {
		t.Fatalf("an admitted command: %d word start(s), %d run(s)", s.words, s.runs)
	}
	// A directory `git -C` may not enter: git is asked where it is, and the command still never runs.
	before := s.other
	if got := RunCommand(x.w, "", "git -C "+filepath.Dir(x.w.Root)+" log --oneline", time.Time{}); got.Refused == "" {
		t.Fatal("git ran in a directory outside the repository")
	}
	if s.runs != 1 || s.other == before {
		t.Fatalf("a -C refusal: %d run(s), %d other start(s) (want the run count unchanged and git asked)", s.runs, s.other-before)
	}
	if got := RunCommand(x.w, "", "grep zzz data.txt", time.Time{}); got.Status != 1 || got.Refused != "" || got.Unrun != "" {
		t.Errorf("a non-zero status is no failure: %+v", got)
	}
	if got := RunCommand(x.w, "", "grep -c X", time.Time{}); !strings.Contains(got.Refused, "standard input") {
		t.Errorf("a stdin reader: %+v", got)
	}
}

// argvHas says whether a start carries the script, wherever its options put it.
func argvHas(argv []string, script string) bool {
	for _, a := range argv {
		if a == script {
			return true
		}
	}
	return false
}

func psHas(t *testing.T, token string) bool {
	t.Helper()
	out, err := exec.Command("ps", "-axo", "command").Output()
	if err != nil {
		t.Fatalf("ps: %v", err)
	}
	return strings.Contains(string(out), token)
}

// A derivation that did not run to completion has no verdict: exit 2, no finding, whatever else failed.
func TestUnrun(t *testing.T) {
	x := newWorld(t)
	// Job control exported by the caller must not reach a run: under it a command gets a process group of its
	// own, and the stop at the deadline would miss it.
	x.spy("SHELLOPTS=monitor")
	// The status of a kill signal, in the last stage and in an earlier one.
	for _, c := range []string{"awk 'BEGIN { exit 137 }'", "awk 'BEGIN { exit 143 }'", "awk 'BEGIN { exit 137 }' | wc -l"} {
		p := x.put("u.md", doc("grep -c alpha data.txt", "9", c, "0"))
		r, out, errOut := x.run(CheckVerb, p)
		wantExit(t, r, 2, out, errOut)
		if len(r.Findings) != 0 || out != "" {
			t.Errorf("%q: findings %v stdout %q", c, r.Findings, out)
		}
		if !strings.Contains(errOut, "UNRUN: "+p+":9 ") || !strings.Contains(errOut, "REFUSED: 1 derivation(s) did not run to completion") || strings.Contains(errOut, "FAIL:") {
			t.Errorf("%q: stderr %q", c, errOut)
		}
		wantValues(t, r, map[string]string{"outcome": "unrun", "checked": "2", "failed": "1"})
	}
	// The twin: another non-zero status is a verdict.
	p := x.put("v.md", doc("awk 'BEGIN { exit 3 }'", ""))
	if r, out, errOut := x.run(CheckVerb, p); r.Exit != 0 {
		t.Fatalf("exit 3 is a status like any other: %d %q %q", r.Exit, out, errOut)
	}
	// A deadline: the command is stopped, nothing of it is left running, and nothing after it starts.
	// The command reads a pipe that this process holds open and never writes to: its limit is always met, whatever the load, and it
	// ends by itself when this process is gone, however that ended. It is handed the pipe open, since an open of its own would wait for ever
	// for a process that is gone already. The limit of that one
	// start is shortened here on the real clock; every other start keeps what the deadline leaves, which the
	// test clock holds at one hour, so no start but the command's can run out of time.
	token := "aidlc_l3_probe_" + strconv.Itoa(os.Getpid()) + "_" + strconv.FormatInt(time.Now().UnixNano(), 10)
	if err := syscall.Mkfifo(x.abs("held"), 0o600); err != nil {
		t.Fatal(err)
	}
	held, err := os.OpenFile(x.abs("held"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { held.Close() })
	p = x.put("d.md", doc("grep -c "+token+" /dev/fd/9", "", "grep -c alpha data.txt", "2"))
	s := x.spy()
	spied := x.w.Run
	var given []time.Duration
	x.w.Run = func(c base.Cmd) base.Out {
		given = append(given, c.Timeout)
		if argvHas(c.Argv, runScript) {
			c.Timeout = 500 * time.Millisecond
			c.Argv = append([]string{"sh", "-c", `exec 8<>"$0" 9<"$0" 8>&-; exec "$@"`, x.abs("held")}, c.Argv...)
		}
		return spied(c)
	}
	rep := Run(x.w, Options{Targets: []string{p}, Deadline: x.w.Now().Add(time.Hour)})
	x.w.Run = spied
	if rep.Outcome != OutcomeUnrun || rep.Unrun != 2 || rep.Failed != 0 || len(rep.Findings()) != 0 {
		t.Fatalf("a deadline: %+v", rep)
	}
	// The command did start, once; the derivation after it started nothing at all.
	if s.words != 1 || s.runs != 1 {
		t.Errorf("%d word start(s) and %d run(s); the command must start and the one after it must not", s.words, s.runs)
	}
	// Each start was given what the deadline leaves.
	if !reflect.DeepEqual(given, []time.Duration{time.Hour, time.Hour}) {
		t.Errorf("the starts were given %v, want what is left of the deadline", given)
	}
	// Nothing of it is left running. The control: the listing does show a running command (itself).
	if !psHas(t, "-axo") {
		t.Fatal("the process listing shows nothing")
	}
	// No clock decides: one that was killed is gone in the end, and one left running stays until this test is stopped for its silence, which shows it.
	for psHas(t, token) {
		time.Sleep(5 * time.Millisecond)
	}
	// A deadline already past: nothing starts.
	s = x.spy()
	rep = Run(x.w, Options{Targets: []string{p}, Deadline: x.w.Now().Add(-time.Second)})
	if rep.Outcome != OutcomeUnrun || rep.Unrun != 2 || s.words+s.runs+s.other != 0 {
		t.Fatalf("a past deadline: %+v, %d start(s)", rep, s.words+s.runs+s.other)
	}
	if got := RunCommand(x.w, "", "grep -c alpha data.txt", x.w.Now()); got.Unrun == "" {
		t.Errorf("RunCommand at its deadline: %+v", got)
	}
}

// A verdict is a function of the tree: what the caller's environment holds does not reach a derivation.
func TestEnvironmentIsPinned(t *testing.T) {
	x := newWorldToChange(t, basetest.BetweenRuns)
	const show = `awk 'BEGIN { print ENVIRON["COLUMNS"] "," ENVIRON["GREP_OPTIONS"] "," ENVIRON["GIT_EXTERNAL_DIFF"] "," ENVIRON["GIT_PAGER"] "," ENVIRON["RIPGREP_CONFIG_PATH"] }'`
	x.spy("COLUMNS=200", "GREP_OPTIONS=-v", "GIT_EXTERNAL_DIFF=/usr/bin/true", "GIT_PAGER=cat", "RIPGREP_CONFIG_PATH=/x")
	// The control: a plain command does see them.
	if out := x.w.Run(base.Cmd{Dir: x.w.Root, Argv: []string{"bash", "-c", show}}); string(out.Stdout) != "200,-v,/usr/bin/true,cat,/x\n" {
		t.Fatalf("the control saw %q", out.Stdout)
	}
	p := x.put("e.md", doc(show, "80,,,,", "grep -c alpha data.txt", "2"))
	r, out, errOut := x.run(CheckVerb, p)
	wantExit(t, r, 0, out, errOut)
	// git draws a --stat graph to the width: the same at 200 columns as at none.
	x.put("wide.txt", strings.Repeat("x\n", 300))
	x.commit()
	x.put("wide.txt", strings.Repeat("y\n", 300))
	x.commit()
	got := RunCommand(x.w, "", "git diff --stat HEAD~1 HEAD", time.Time{})
	if got.Refused != "" || got.Unrun != "" {
		t.Fatalf("git diff --stat: %+v", got)
	}
	y := newWorldToChange(t, basetest.OnlyThisTest)
	y.put("wide.txt", strings.Repeat("x\n", 300))
	y.commit()
	y.put("wide.txt", strings.Repeat("y\n", 300))
	y.commit()
	plain := RunCommand(y.w, "", "git diff --stat HEAD~1 HEAD", time.Time{})
	if string(got.Output) != string(plain.Output) || len(plain.Output) == 0 {
		t.Errorf("the width moved the output:\n%s\n%s", got.Output, plain.Output)
	}
}

// The 160-column cut counts characters where the run reads UTF-8 and bytes where it does not.
func TestLocale(t *testing.T) {
	long := strings.Repeat("é", 200)
	for _, tc := range []struct {
		locale string
		bytes  int
	}{{"C", 160}, {"en_US.UTF-8", 320}} {
		x := newWorld(t)
		x.put("long.txt", long+"\n")
		x.spy("LC_ALL="+tc.locale, "LANG="+tc.locale)
		if tc.locale != "C" {
			if out := x.w.Run(base.Cmd{Argv: []string{"bash", "-c", `e=$'\342\202\254'; printf %s "${#e}"`}}); string(out.Stdout) != "1" {
				t.Logf("this machine cannot load %s; the character cut is not measured here", tc.locale)
				continue
			}
		}
		// Trailing white space is what the run's character set calls white space: a no-break space is, in UTF-8.
		x.put("nb.txt", "x\u00a0\n")
		want := 0
		if tc.locale == "C" {
			want = 1
		}
		if r, out, errOut := x.run(CheckVerb, x.put("nb.md", doc("cat nb.txt", "x"))); r.Exit != want {
			t.Errorf("%s: a trailing no-break space: exit %d, want %d %q %q", tc.locale, r.Exit, want, out, errOut)
		}
		p := x.put("l.md", doc("grep é long.txt", "other"))
		r, out, errOut := x.run(CheckVerb, p)
		wantExit(t, r, 1, out, errOut)
		_, actual, _ := strings.Cut(r.Findings[0].Text, "; actual: ")
		if len(actual) != tc.bytes {
			t.Errorf("%s: the actual side is %d bytes, want %d", tc.locale, len(actual), tc.bytes)
		}
		// A reproducing derivation reproduces in either.
		p = x.put("m.md", doc("grep -c é long.txt", "1"))
		if r, out, errOut := x.run(CheckVerb, p); r.Exit != 0 {
			t.Errorf("%s: exit %d %q %q", tc.locale, r.Exit, out, errOut)
		}
	}
}

// Commands run at the root whatever the World's directory; a relative target is read from that directory.
func TestSubdirectory(t *testing.T) {
	x := newWorld(t, basetest.In("a/b"))
	x.put("a/b/here.md", doc("grep -c alpha data.txt", "2"))
	r, out, errOut := x.run(CheckVerb, "here.md")
	wantExit(t, r, 0, out, errOut)
	r, out, errOut = x.run(CheckVerb, "../b")
	wantExit(t, r, 0, out, errOut)
	if !strings.Contains(out, "OK: 1 derivation(s)") {
		t.Errorf("a relative directory: %q", out)
	}
}

// repositoriesAround is a committed project with a linked worktree and a second repository beside it, a bare clone of it and a
// repository of its own inside it.
var repositoriesAround = basetest.Prepare(func(m *basetest.Making) error {
	if err := prepCommit(m, map[string]string{"data.txt": "alpha\nbeta\nalpha gamma\n", "sub/in.txt": "x\n"}); err != nil {
		return err
	}
	root := m.World.Root
	for _, args := range [][]string{
		{"worktree", "add", "-q", "--detach", m.Place("linked-wt")},
		{"init", "-q", m.Place("second")},
		{"clone", "-q", "--bare", root, filepath.Join(root, "bare.git")},
		{"init", "-q", filepath.Join(root, "nested")},
	} {
		if err := prepGit(m, root, args...); err != nil {
			return err
		}
	}
	return nil
})

func TestGitDirectories(t *testing.T) {
	x, places := copyWorld(t, repositoriesAround)
	wt, second, bare := places["linked-wt"], places["second"], filepath.Join(x.w.Root, "bare.git")
	if err := os.Symlink(second, filepath.Join(x.w.Root, "away")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(x.w.Root, "sub"), filepath.Join(x.w.Root, "near")); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		dir   string
		admit bool
	}{
		{"sub", true},
		{".", true},
		{"near", true},
		{wt, true}, // a linked worktree of this repository, outside the root
		{x.w.Root, true},
		{second, false}, // another repository
		{bare, false},   // a bare clone, inside the root
		{"bare.git", false},
		{"nested", false},  // a repository inside the root
		{"away", false},    // a link out of the root
		{"away/..", false}, // links are followed before the ..
		{"..", false},
		{"sub/../..", false},
		{"missing", false},
	}
	for _, tc := range cases {
		c := "git -C " + tc.dir + " log --oneline"
		a := Admit(x.w, "", c)
		if a.Unrun != "" || a.Admitted != tc.admit {
			t.Errorf("%s: admitted %v (%s %s), want %v", c, a.Admitted, a.Reason, a.Unrun, tc.admit)
		}
	}
	if a := Admit(x.w, "", "git -C sub -C .. log"); a.Admitted {
		t.Error("a second -C was admitted")
	}
	// The bare clone's own config never runs: its diff.external would.
	// The line is written as a file: the rows above are asked before the clone holds it.
	config, err := os.ReadFile(bare + "/config")
	if err != nil {
		t.Fatal(err)
	}
	x.put("bare.git/config", string(config)+"[diff]\n\texternal = \"touch "+filepath.Join(x.w.Root, "canary")+"\"\n")
	if said := x.git(bare, "config", "diff.external"); said != "touch "+filepath.Join(x.w.Root, "canary") {
		t.Fatalf("the bare clone's configuration says %q", said)
	}
	if got := RunCommand(x.w, "", "git -C bare.git log --oneline", time.Time{}); got.Refused == "" {
		t.Error("a command in the bare clone ran")
	}
	if x.exists("canary") {
		t.Error("the bare clone's configuration ran a program")
	}
}

func TestTargets(t *testing.T) {
	x := newWorld(t)
	good := doc("grep -c alpha data.txt", "2")
	stale := doc("grep -c alpha data.txt", "9")
	x.put("d/a.md", good)
	x.put("d/empty.md", "")
	x.put("d/notes.txt", stale)
	x.put("d/s3/story.md", good)
	x.put("d/s3/story-adversarial-p1.md", stale)
	x.put("d/s3/shards/x.md", stale)
	x.put("d/s3/shards/deep/y.md", stale)
	if err := os.Symlink(x.abs("d/s3/shards/x.md"), x.abs("d/link.md")); err != nil {
		t.Fatal(err)
	}
	r, out, errOut := x.run(CheckVerb, x.abs("d"))
	wantExit(t, r, 0, out, errOut)
	want := "EXCLUDED: 3 frozen file(s) under " + x.abs("d") + " not walked (2 under shards/, 1 review/repair record(s)); pass --all to walk them.\nOK: 2 derivation(s) in 2 block(s) across 3 file(s) reproduce.\n"
	if out != want {
		t.Errorf("the default walk:\n%s\nwant\n%s", out, want)
	}
	r, out, errOut = x.run(CheckVerb, "--all", x.abs("d"))
	wantExit(t, r, 1, out, errOut)
	if len(r.Findings) != 3 || strings.Contains(out, "EXCLUDED") {
		t.Errorf("--all: %v %q", rules(r), out)
	}
	// Findings come in path order.
	if got := []string{r.Findings[0].Path, r.Findings[1].Path, r.Findings[2].Path}; !reflect.DeepEqual(got, []string{x.abs("d/s3/shards/deep/y.md"), x.abs("d/s3/shards/x.md"), x.abs("d/s3/story-adversarial-p1.md")}) {
		t.Errorf("order: %v", got)
	}
	// A file target is never excluded.
	if r, _, _ := x.run(CheckVerb, x.abs("d/s3/shards/x.md")); r.Exit != 1 {
		t.Errorf("a frozen file named as a target: exit %d", r.Exit)
	}
	// An empty file holds no derivation, and that is a pass.
	r, out, errOut = x.run(CheckVerb, x.abs("d/empty.md"))
	wantExit(t, r, 0, out, errOut)
	wantValues(t, r, map[string]string{"outcome": "reproduce", "checked": "0", "failed": "0"})
	// A target that does not exist refuses the run before anything starts; one that cannot be read refuses it
	// when it is reached.
	s := x.spy()
	r, out, errOut = x.run(CheckVerb, x.abs("d/a.md"), x.abs("d/missing.md"))
	wantExit(t, r, 2, out, errOut)
	if !strings.HasPrefix(errOut, "REFUSED: ") || len(r.Findings) != 0 || s.words+s.runs != 0 {
		t.Errorf("a missing target: %q, %d start(s)", errOut, s.words+s.runs)
	}
	wantValues(t, r, map[string]string{"outcome": "unrun", "checked": "0", "failed": "0"})
	if os.Geteuid() != 0 {
		p := x.put("d/locked.md", stale)
		if err := os.Chmod(p, 0); err != nil {
			t.Fatal(err)
		}
		r, out, errOut = x.run(CheckVerb, p)
		wantExit(t, r, 2, out, errOut)
		if len(r.Findings) != 0 {
			t.Errorf("an unreadable target: %v", r.Findings)
		}
	}
}

// In a frozen record only the last copy of a command runs.
func TestSupersession(t *testing.T) {
	x := newWorld(t)
	text := doc("grep -c alpha data.txt", "9", "grep -c beta data.txt", "1", "grep -c alpha data.txt", "2")
	rec := x.put("d/s3/story-repair-p1.md", text)
	r, out, errOut := x.run(CheckVerb, rec)
	wantExit(t, r, 0, out, errOut)
	if errOut != "SUPERSEDED: "+rec+":4 by "+rec+":14\n" || !strings.Contains(out, "OK: 2 derivation(s) in 3 block(s)") {
		t.Errorf("a record: %q %q", out, errOut)
	}
	// The twin: the same text in a document is judged whole.
	plain := x.put("d/s3/story.md", text)
	if r, _, _ := x.run(CheckVerb, plain); r.Exit != 1 || len(r.Findings) != 1 {
		t.Errorf("a document: exit %d %v", r.Exit, rules(r))
	}
	// A masked copy holding only the first is still superseded by the real file's later copy.
	masked := x.put("mask/copy.md", doc("grep -c alpha data.txt", "9"))
	rep := Run(x.w, Options{Targets: []string{masked}, SupersedeFrom: rec})
	if rep.Refused != "" || rep.Checked != 0 || len(rep.Derivations) != 1 || rep.Derivations[0].Kind != KindSuperseded || rep.Derivations[0].By != 14 {
		t.Errorf("a masked copy: %+v", rep)
	}
	// A masked copy whose command is not the real file's at that line: no verdict.
	other := x.put("mask/other.md", doc("grep -c gamma data.txt", "1"))
	if rep := Run(x.w, Options{Targets: []string{other}, SupersedeFrom: rec}); rep.Refused == "" || rep.Outcome != OutcomeUnrun {
		t.Errorf("a copy the source does not carry: %+v", rep)
	}
	// A later copy in a block never closed never runs, so it supersedes nothing.
	open := x.put("d/s3/open-repair-p1.md", fence+"derived\n$ grep -c alpha data.txt\n9\n"+fence+"\n"+fence+"derived\n$ grep -c alpha data.txt\n2\n")
	r, _, _ = x.run(CheckVerb, open)
	if got, want := rules(r), []string{RuleStale + "@2", RuleGrammar + "@5"}; r.Exit != 1 || !reflect.DeepEqual(got, want) {
		t.Errorf("an unclosed later copy: exit %d %v", r.Exit, got)
	}
}

func (x *tw) digest(text string) string {
	x.t.Helper()
	out := x.w.Run(base.Cmd{Dir: x.w.Root, Argv: []string{"git", "hash-object", "--stdin"}, Stdin: []byte(text)})
	if out.Exit != 0 || out.Err != nil {
		x.t.Fatalf("hash-object: %v %s", out.Err, out.Stderr)
	}
	return strings.TrimSpace(string(out.Stdout))
}

func (x *tw) owedRecord(rows ...record.OwedRow) string {
	var b strings.Builder
	for _, r := range rows {
		b.WriteString(r.Text() + "\n")
	}
	return x.put(record.OutputName+"/ai-dlc-update/owed-derivations.tsv", b.String())
}

// A derivation stale by line numbers alone is accepted only on the pull's own record of that shift.
func TestLineShift(t *testing.T) {
	x := newWorld(t)
	const cmd = "grep -n beta data.txt"
	p := x.put("docs/shift.md", doc(cmd, "1:beta"))
	stale := func(label string) {
		t.Helper()
		if r, _, errOut := x.run(CheckVerb, p); r.Exit != 1 || len(r.Findings) != 1 || r.Findings[0].Rule != RuleStale {
			t.Fatalf("%s: exit %d %v %q", label, r.Exit, rules(r), errOut)
		}
	}
	stale("no record")
	shifted := record.OwedRow{Kind: record.OwedKindShifted, Key: "docs/shift.md:4", Command: cmd, Recorded: x.digest("1:beta\n"), Actual: x.digest("beta\n"), Range: "a..b", Log: "log.md"}
	x.owedRecord(shifted)
	r, out, errOut := x.run(CheckVerb, p)
	wantExit(t, r, 0, out, errOut)
	if !strings.HasPrefix(errOut, "LINE-SHIFT: "+p+":4 ") {
		t.Errorf("stderr %q", errOut)
	}
	// The matched text itself changed: the row no longer witnesses it.
	x.put("data.txt", "alpha\nbeta two\nalpha gamma\n")
	stale("the text changed")
	x.put("data.txt", "alpha\nbeta\nalpha gamma\n")
	for label, row := range map[string]record.OwedRow{
		"another file":    {Kind: record.OwedKindShifted, Key: "docs/other.md:4", Command: cmd, Recorded: shifted.Recorded, Actual: shifted.Actual, Range: "a..b", Log: "l"},
		"another command": {Kind: record.OwedKindShifted, Key: shifted.Key, Command: cmd + " ", Recorded: shifted.Recorded, Actual: shifted.Actual, Range: "a..b", Log: "l"},
		"another output":  {Kind: record.OwedKindShifted, Key: shifted.Key, Command: cmd, Recorded: x.digest("3:beta\n"), Actual: shifted.Actual, Range: "a..b", Log: "l"},
	} {
		x.owedRecord(row)
		stale(label)
	}
	// A damaged line elsewhere in the record does not lose the witnessing row.
	x.put(record.OutputName+"/ai-dlc-update/owed-derivations.tsv", "garbage\n"+shifted.Text()+"\n")
	if r, _, _ := x.run(CheckVerb, p); r.Exit != 0 {
		t.Errorf("a damaged line lost the row: exit %d", r.Exit)
	}
	// An OWED row holding this very recorded output proves it once reproduced.
	x.owedRecord(record.OwedRow{Kind: record.OwedKindOwed, Key: "docs/shift.md:4", Command: cmd, Recorded: "1:beta", Actual: "2:beta", Range: "a..b", Log: "l"})
	if r, _, _ := x.run(CheckVerb, p); r.Exit != 0 {
		t.Errorf("an owed row with the recorded output: exit %d", r.Exit)
	}
	// A line range: the recorded lines stand whole, once, in the file.
	q := x.put("docs/range.md", doc("sed -n '1,2p' data.txt", "beta\nalpha gamma"))
	x.owedRecord(record.OwedRow{Kind: record.OwedKindShifted, Key: "docs/range.md:4", Command: "sed -n '1,2p' data.txt", Recorded: x.digest("beta\nalpha gamma\n"), Actual: x.digest("beta\nalpha gamma\n"), Range: "a..b", Log: "l"})
	if r, _, errOut := x.run(CheckVerb, q); r.Exit != 0 || !strings.Contains(errOut, "LINE-SHIFT") {
		t.Errorf("a line range: exit %d %q", r.Exit, errOut)
	}
	x.put("data.txt", "alpha\nbeta\nalpha gamma\nbeta\nalpha gamma\n")
	if r, _, _ := x.run(CheckVerb, q); r.Exit != 1 {
		t.Errorf("lines that stand twice: exit %d", r.Exit)
	}
}

func TestShiftText(t *testing.T) {
	x := newWorld(t)
	got := ShiftText(x.w, ShiftOptions{}, []string{"grep -n beta data.txt", "grep -n alpha data.txt | cut -d: -f1", "grep -c beta data.txt", "rm data.txt", "grep -n zzz data.txt", "sed -n '2,3p' data.txt", "sed -n '3,9p' data.txt"})
	want := []ShiftDigest{
		{Eligible: true, Whole: "ec406972397d7028512f5babb27fae75f1b3c1fb", Text: "65b2df87f7df3aeedef04be96703e55ac19c2cfb"},
		{Eligible: true, Whole: x.digest("1\n3\n"), Text: x.digest("alpha\nalpha gamma\n")},
		{}, {}, {},
		{Eligible: true, Whole: x.digest("beta\nalpha gamma\n"), Text: x.digest("beta\nalpha gamma\n")},
		{}, // fewer lines than asked for
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ShiftText:\n%+v\nwant\n%+v", got, want)
	}
	// A line range against a base tree: the lines must be carried over by the diff of the two files.
	base1 := newWorld(t)
	base1.put("data.txt", "beta\nalpha gamma\n")
	if got := ShiftText(x.w, ShiftOptions{Base: base1.w.Root}, []string{"sed -n '1,2p' data.txt"}); !got[0].Eligible || got[0].Whole != x.digest("beta\nalpha gamma\n") {
		t.Errorf("lines pushed down by an insertion above: %+v", got[0])
	}
	base1.put("data.txt", "beta\nremoved\nalpha gamma\n")
	if got := ShiftText(x.w, ShiftOptions{Base: base1.w.Root}, []string{"sed -n '1,3p' data.txt"}); got[0].Eligible {
		t.Errorf("lines with a deletion among them: %+v", got[0])
	}
}

func TestOperands(t *testing.T) {
	x := newWorld(t)
	x.put("sub/in.txt", "x\n")
	words := func(c string) []string {
		t.Helper()
		segs, err := Operands(x.w, "", c)
		if err != nil {
			t.Fatalf("%s: %v", c, err)
		}
		return PathWords(segs)
	}
	cases := []struct {
		command string
		want    []string
	}{
		{"grep -c alpha data.txt", []string{"alpha", "data.txt"}},
		{"grep -c 'two words' data.txt | wc -l", []string{"two words", "data.txt"}},
		{"rm data.txt", nil}, // refused, and still read: the command is not on the list, so no word is classified
		{"grep -c a data.txt; wc -l sub/in.txt", []string{"a", "data.txt", "sub/in.txt"}},
		{"cd sub && wc -l in.txt", []string{"sub/in.txt"}},
		{"cd sub && wc -l ../data.txt", []string{"data.txt"}},
		{"cd sub && cd .. && wc -l data.txt", []string{"data.txt"}},
		{"cd sub && wc -l /abs/x", []string{"/abs/x"}},
		{"cd sub; wc -l in.txt", nil}, // not carried across ;, and nothing after a cd is explained
		{"cd sub || wc -l in.txt", nil},
		{"wc -l data.txt && cd sub && wc -l in.txt", []string{"data.txt", "sub/in.txt"}},
		{"wc -l data.txt || cd sub && wc -l in.txt", []string{"data.txt"}},
		{"cd sub && wc -l *.txt", nil},      // a glob under a carried directory
		{"cd sub && grep -c x in.txt", nil}, // grep's first operand is no path: not on the closed list
		{"cd \"$HOME\" && wc -l in.txt", nil},
		{"eval wc -l data.txt; wc -l data.txt", nil},
		{"wc -l data.txt > out; wc -l sub/in.txt", []string{"sub/in.txt"}},
		{"wc -l $(echo data.txt)", nil},
	}
	for _, tc := range cases {
		if got := words(tc.command); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q: %q, want %q", tc.command, got, tc.want)
		}
	}
	if x.exists("out") {
		t.Error("explaining a command ran it")
	}
	a := Admit(x.w, "", "grep -n alpha data.txt | wc -l")
	if !a.Admitted || len(a.Segments) != 2 || a.Segments[0].Cmd != "grep" || !reflect.DeepEqual(a.Segments[1].Argv, []string{"wc", "-l"}) {
		t.Errorf("Admit: %+v", a)
	}
}

// Shell options a caller exported do not reach a derivation: globs still expand, and a command that exits
// non-zero still returns its status.
func TestShellOptionsArePinned(t *testing.T) {
	x := newWorld(t)
	x.spy("SHELLOPTS=errexit:noglob")
	// The control: a plain bash does take them.
	if out := x.w.Run(base.Cmd{Dir: x.w.Root, Argv: []string{"bash", "-c", "echo dat*.txt"}}); string(out.Stdout) != "dat*.txt\n" {
		t.Fatalf("the control expanded the glob: %q", out.Stdout)
	}
	p := x.put("o.md", doc("cat dat*.txt", "alpha\nbeta\nalpha gamma", "grep -c zzz data.txt", "0"))
	r, out, errOut := x.run(CheckVerb, p)
	wantExit(t, r, 0, out, errOut)
	// Nor do others, nor a startup file the caller named, nor a variable that changes how the tools read
	// their arguments: the same document, the same verdict.
	x = newWorld(t)
	p = x.put("o.md", doc("cat dat*.txt", "alpha\nbeta\nalpha gamma", "grep -c zzz data.txt", "0"))
	x.put("startup", "set -f\necho startup\n")
	x.spy("SHELLOPTS=keyword:noclobber:monitor", "BASH_ENV="+x.abs("startup"))
	if out := x.w.Run(base.Cmd{Dir: x.w.Root, Argv: []string{"bash", "-c", "echo dat*.txt"}}); string(out.Stdout) != "startup\ndat*.txt\n" {
		t.Fatalf("the control did not read the startup file: %q", out.Stdout)
	}
	r, out, errOut = x.run(CheckVerb, p)
	wantExit(t, r, 0, out, errOut)
	x = newWorld(t)
	q := x.put("q.md", doc("grep alpha data.txt -c", "2"))
	x.spy("POSIXLY_CORRECT=1")
	if out := x.w.Run(base.Cmd{Dir: x.w.Root, Argv: []string{"grep", "alpha", "data.txt", "-c"}}); out.Exit == 0 {
		t.Fatalf("the control read the option after the file as an option: %q", out.Stdout)
	}
	r, out, errOut = x.run(CheckVerb, q)
	wantExit(t, r, 0, out, errOut)
}

// A pipe named like a document is never opened: a walk passes over it, and one named as a target or standing
// where the owed record is kept is refused, as anything that is not a regular file is.
func TestSpecialFilesAreNotOpened(t *testing.T) {
	x := newWorld(t)
	x.put("ff/a.md", doc("grep -c alpha data.txt", "2"))
	pipe := x.abs("ff/p.md")
	if err := syscall.Mkfifo(pipe, 0o644); err != nil {
		t.Fatal(err)
	}
	type answer struct {
		r   base.Result
		out string
	}
	// The pipe itself says whether anyone waits on it, so no clock decides: a write end opens without
	// waiting only when a reader has the pipe open, and that open lets the reader go.
	ends := func(verb string, args ...string) answer {
		t.Helper()
		done := make(chan answer, 1)
		go func() {
			r, out, _ := x.run(verb, args...)
			done <- answer{r, out}
		}()
		for {
			select {
			case a := <-done:
				return a
			case <-time.After(20 * time.Millisecond):
				if f, err := os.OpenFile(pipe, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
					f.Close()
					t.Fatalf("%s %v: waiting on the pipe", verb, args)
				}
			}
		}
	}
	if a := ends(CheckVerb, x.abs("ff")); a.r.Exit != 0 || !strings.Contains(a.out, "OK: 1 derivation(s) in 1 block(s) across 1 file(s)") {
		t.Errorf("a pipe in a walked directory: exit %d %q", a.r.Exit, a.out)
	}
	if a := ends(CheckVerb, pipe); a.r.Exit != 2 || len(a.r.Findings) != 0 {
		t.Errorf("a pipe as a target: exit %d %q %v", a.r.Exit, a.out, a.r.Findings)
	}
	// The owed record: named to the owed reader, and at its own place under a stale derivation, where the
	// check reads it for a row that witnesses a line shift.
	if a := ends(OwedVerb, pipe); a.r.Exit != 2 {
		t.Errorf("a pipe as the record: exit %d %q", a.r.Exit, a.out)
	}
	rec := x.abs(record.OwedPath(x.w))
	if err := os.MkdirAll(filepath.Dir(rec), 0o755); err != nil {
		t.Fatal(err)
	}
	pipe = rec
	if err := syscall.Mkfifo(pipe, 0o644); err != nil {
		t.Fatal(err)
	}
	if a := ends(CheckVerb, x.put("st.md", doc("grep -n alpha data.txt", "9:alpha"))); a.r.Exit != 1 {
		t.Errorf("a stale derivation beside a pipe as the record: exit %d %q", a.r.Exit, a.out)
	}
}
