package hooks

import (
	"strings"
	"testing"

	"ai-dlc/internal/round"
	"ai-dlc/internal/steer"
)

const (
	shcmdTestOld  = "scripts/x/" + shcmdOldWait
	shcmdTestWait = shcmdProgram + " " + round.WaitVerb
)

func shcmdJudged(command string) shcmdVerdict {
	v, _, _ := shcmdBudgetJudge(shcmdCall{Command: command})
	return v
}

// shcmdTable runs commands that must be judged want, and their nearest quiet cases.
func shcmdTable(t *testing.T, want shcmdVerdict, refused, quiet []string) {
	t.Helper()
	for _, c := range refused {
		if got := shcmdJudged(c); got != want {
			t.Errorf("verdict %d, want %d: %q", got, want, c)
		}
	}
	for _, c := range quiet {
		if got := shcmdJudged(c); got != shcmdNothing {
			t.Errorf("verdict %d, want no objection: %q", got, c)
		}
	}
}

func TestShcmdBudgetWaiterBehindAmpersand(t *testing.T) {
	for _, w := range []string{shcmdTestOld, shcmdTestWait} {
		shcmdTable(t, shcmdWaiter, []string{
			w + " --complete p >/dev/null 2>&1 & echo armed",
			w + " --complete p > /dev/null 2>&1 & sleep 0; echo",
			"( " + w + " x ) &",
			"nohup " + w + " x &", w + " x & disown", w + " a & " + w + " b & wait",
			"cd /r && " + w + " x &", w + " x 2>&1 &", w + " &",
			w + ` --since "$(date -u +%FT%TZ)" p >/dev/null 2>&1 & disown; echo`,
			w + " --since t p 2>&1 | head -3 &", w + " x &>f &", w + " x >& f &",
			"A=1 env B=2 bash " + w + " x &", "if true; then " + w + " x & fi",
			"bash -c '" + w + " x &'", `sh -c "cd r; ` + w + ` x & echo"`, "flock f -c '" + w + " x &'", "bash -c '" + w + " x 2>&1 | head -3 &'", "bash -c '( " + w + " x ) &'",
			"cat > f <<'EOF'\n" + w + " x &\nEOF", "bash <<EOF\n" + w + " x &\nEOF",
			"timeout 9 " + w + " x \\\n y &",
			`eval "true; ` + w + ` x &"`,
		}, []string{
			w + " x", w + " x; sleep 5 & y", w + " x 2>&1", w + " x >&2", w + " x &>f", w + " x && y", w + " x |& tee f",
			"grep '" + w + " x &' f", `echo "run ` + w + ` x &"`, "sleep 5 & " + w + " x", w + " x || y",
			"bash -c '" + w + " x'", "cat <<EOF\n" + w + " x\nEOF",
		})
	}
	shcmdTable(t, shcmdWaiter, []string{
		"'" + shcmdProgram + "' round  wait x &", shcmdEntry + " round wait x &", `"` + shcmdProgram + `" "round" wait x &`,
		"(" + shcmdTestWait + " x; ) &", "while :; do " + shcmdTestWait + " x; done &", shcmdTestWait + " x && echo y &", "V=$(" + shcmdTestWait + " x) &",
	}, []string{
		"T=$(" + shcmdProgram + " " + round.WaitDispatchTsVerb + " a) && sleep 1 &", shcmdProgram + " " + round.WaitStatusVerb + " x &",
		"T=$(" + shcmdTestOld + " " + shcmdOldFlagDispatch + " a) && sleep 1 &", "T=$(" + shcmdTestOld + " " + shcmdOldFlagDispatch + " a | tail -1) && sleep 1 &",
		"grep -n " + shcmdOldWait + " f &", "x/not-" + shcmdEntry + " round wait x &", shcmdProgram + " round waiter &",
	})
}

func TestShcmdBudgetRepairBeatInTheForeground(t *testing.T) {
	f := " " + round.WaitCompleteRepairFlag
	for _, w := range []string{shcmdTestOld, shcmdTestWait} {
		shcmdTable(t, shcmdRepair, []string{
			"bash " + w + f + " --dispatch a0 x.md", w + f + " x.md", w + f, w + " x" + f,
			"cd /r && " + w + f + " x.md 2>&1 | tail -3", w + ` "--complete-repair" x`, "bash -c '" + w + f + " x'",
			w + f + ` "ask --help first"`, "bash <<EOF\n" + w + f + " x\nEOF",
			w + " a | " + w + f + " b",
		}, []string{
			w + f + " --help", w + " -h" + f, w + " --complete --dispatch a x.md", w + f + "ed x",
			"grep -n -- '--complete-repair' " + w, "pgrep -f '" + w + f + "' | wc -l",
			w + " x; echo" + f, w + " x <<EOF\ny" + f + "\nEOF",
		})
		if v, _, _ := shcmdBudgetJudge(shcmdCall{Command: w + f + " x", Background: true}); v != shcmdNothing {
			t.Errorf("a repair beat run in the background is refused: %s", w)
		}
	}
	shcmdTable(t, shcmdRepair, nil, []string{
		shcmdTestOld + f + " --status x", shcmdProgram + " " + round.WaitStatusVerb + f + " x",
	})
}

func TestShcmdBudgetPoll(t *testing.T) {
	poll := func(c string) bool {
		_, _, p := shcmdBudgetJudge(shcmdCall{Command: c, Agent: true, HasTimeout: true, Timeout: 600000})
		return p
	}
	for _, c := range []string{
		"sleep 200; tail f", "cd /x && sleep 200", "sleep 30", "sleep 030", "until grep -q EXIT f; do sleep 5; done",
		"S=/x; for i in $(seq 1 25); do grep -q EXIT $S/f && break; sleep 10; done",
		"until grep -q '^done' f; do sleep 5; done", "S=/x; for i in 1 2; do [ -f $S/chain.done ] && break; sleep 20; done",
		"until " + shcmdTestWait + " --complete x; do sleep 5; done", "while sleep 5; do x; done",
		"sleep 5m", "sleep 20 20", "sleep 0.5h", "sleep infinity", "/bin/sleep 40", "timeout 90 sleep 40", "sleep 99999999999999999999999",
		"bash -c 'while :; do sleep 2; done'", "bash <<EOF\nsleep 40\nEOF", `eval "x; sleep 40"`,
		"cat <<EOF\nuntil x; do\n  sleep 5\ndone\nEOF",
		"for a in b; do echo; done; while x; do\nsleep 1\ndone",
	} {
		if !poll(c) {
			t.Errorf("no poll: %q", c)
		}
	}
	for _, c := range []string{
		"bash ci-local", "sleep 20", "sleep 29", "sleep 29.5", "sleep 10 10", "echo sleep 200", "grep 'sleep 200' f", "sleepy 200", "sleep $N",
		shcmdTestWait + " --complete p", "for f in a b; do echo $f; done; sleep 5", "for f in a b; do echo $f; done>out; sleep 5",
		"for f in a b; do echo $f; done</dev/null; sleep 5", "for f in a b; do echo $f; done 2>/dev/null; sleep 5",
		"cat <<EOF\nuntil x; do y; done\nsleep 5\nEOF",
	} {
		if poll(c) {
			t.Errorf("a poll: %q", c)
		}
	}
}

func TestShcmdBudgetScope(t *testing.T) {
	base := shcmdCall{Command: "make test", HasTimeout: true, Timeout: 600000}
	for _, c := range []struct {
		name string
		edit func(*shcmdCall)
		want shcmdVerdict
	}{
		{"a lead's foreground call with a timeout", func(*shcmdCall) {}, shcmdBudgeted},
		{"no timeout", func(c *shcmdCall) { c.HasTimeout = false }, shcmdNothing},
		{"in the background", func(c *shcmdCall) { c.Background = true }, shcmdNothing},
		{"a subagent's own long job", func(c *shcmdCall) { c.Agent = true }, shcmdNothing},
		{"a subagent's poll", func(c *shcmdCall) { c.Agent = true; c.Command = "sleep 90" }, shcmdBudgeted},
		{"a subagent's poll in the background", func(c *shcmdCall) { c.Agent = true; c.Command = "sleep 90"; c.Background = true }, shcmdNothing},
		{"the bare push", func(c *shcmdCall) { c.Command = shcmdBarePushText }, shcmdNothing},
		{"no command at all", func(c *shcmdCall) { c.Command = "" }, shcmdBudgeted},
	} {
		call := base
		c.edit(&call)
		if got, _, _ := shcmdBudgetJudge(call); got != c.want {
			t.Errorf("%s: verdict %d, want %d", c.name, got, c.want)
		}
	}
	if shcmdOver(120000, 120) || !shcmdOver(120001, 120) || shcmdOver(1e9, 1<<62) {
		t.Error("the budget's two sides are not told apart")
	}
}

// Every command is judged here and by the steering audit's own test, and both must say the same.
func TestShcmdBudgetPushes(t *testing.T) {
	p := shcmdBarePushText
	for _, c := range []struct {
		command string
		bare    bool
		push    shcmdPush
	}{
		{p, true, 0}, {"git push", true, 0}, {"cd /x && git push", true, 0}, {p + " 2>&1", true, 0}, {p + " > f 2>&1", true, 0},
		{"A=1 B=2 " + p, true, 0}, {"cd /x && A=1 " + p + " 2>&1", true, 0},
		{p + " > f 2>&1; echo rc=$?", false, shcmdPushFirst}, {p + " 2>&1 | tail -5", false, shcmdPushFirst},
		{p + " & sleep 900", false, shcmdPushFirst}, {p + " && echo done", false, shcmdPushFirst}, {p + " || echo", false, shcmdPushFirst},
		{p + "\necho", false, shcmdPushFirst}, {"git push; echo", false, shcmdPushFirst}, {`git push -o "a;b" origin`, false, shcmdPushFirst},
		{"cd /x; " + p, false, shcmdPushMoved}, {"cd /x\n" + p, false, shcmdPushMoved}, {"cd /x && " + p + "; echo $?", false, shcmdPushMoved},
		{"git -C /x push", false, shcmdPushMoved}, {"cd a && cd b && " + p, false, shcmdPushMoved},
		{"echo git push", false, 0}, {"git log --grep=push", false, 0}, {"git pushx", false, 0}, {"git status; git push", false, 0},
	} {
		v, push, _ := shcmdBudgetJudge(shcmdCall{Command: c.command, HasTimeout: true, Timeout: 600000})
		if bare := v == shcmdNothing; bare != c.bare || bare != steer.BarePush(c.command) {
			t.Errorf("exempt %v, the audit says %v, want %v: %q", bare, steer.BarePush(c.command), c.bare, c.command)
		}
		if push != c.push {
			t.Errorf("push %d, want %d: %q", push, c.push, c.command)
		}
	}
}

func TestShcmdBudgetTooDeepToRead(t *testing.T) {
	nest := func(inner string) string { return strings.Repeat("$(", 80) + inner + strings.Repeat(")", 80) }
	if got := shcmdJudged("echo " + nest("cat "+shcmdSnapName)); got != shcmdUnread {
		t.Errorf("a nest too deep to read that names the snapshot: verdict %d", got)
	}
	if got := shcmdJudged("echo " + nest(shcmdProgram+" round  wait x")); got != shcmdUnread {
		t.Errorf("a nest too deep to read that names a waiter: verdict %d", got)
	}
	for inner, want := range map[string]shcmdVerdict{"/bin/sleep 90": shcmdBudgeted, "cat other": shcmdNothing} {
		if got, _, _ := shcmdBudgetJudge(shcmdCall{Command: "echo " + nest(inner), Agent: true, HasTimeout: true, Timeout: 600000}); got != want {
			t.Errorf("a subagent's nest too deep to read around %q: verdict %d, want %d", inner, got, want)
		}
	}
	if got := shcmdJudged("echo " + nest("cat other")); got != shcmdNothing {
		t.Errorf("a nest too deep to read that names neither subject: verdict %d", got)
	}
}

// The work is counted, not timed: twice the text may cost at most a little over twice the steps.
func TestShcmdBudgetLinearWork(t *testing.T) {
	s := "out/" + shcmdSnapName
	for name, make := range map[string]func(n int) string{
		"bindings":      func(n int) string { return strings.Repeat("p="+s+"; ", n) + "cat $p" },
		"bindings used": func(n int) string { return strings.Repeat("p="+s+" cat $p; ", n) },
		"blanks":        func(n int) string { return shcmdTestWait + " x " + strings.Repeat(" ", 30*n) + "y; cat " + s },
		"redirections": func(n int) string {
			return shcmdTestWait + " x" + strings.Repeat(" >>f", n) + "; cp " + s + strings.Repeat(" >>f", n) + " y"
		},
		"copies":      func(n int) string { return "cp " + strings.Repeat(">"+s[4:]+".x "+s+" ", n) + "y" },
		"in place":    func(n int) string { return "sed " + strings.Repeat("-i ", n) + s + ".bak; cat " + s },
		"seds":        func(n int) string { return strings.Repeat("sed -i ", n) + s + ".bak; cat " + s },
		"gits":        func(n int) string { return strings.Repeat("git restore --staged ", n) + s },
		"waiters":     func(n int) string { return strings.Repeat(shcmdTestOld+" a | ", n) + "true; cat " + s },
		"repairs":     func(n int) string { return strings.Repeat(shcmdTestOld+" -h a | ", n) + "true; cat " + s },
		"open groups": func(n int) string { return strings.Repeat("(a=", n) + "; cat " + s },
		"open quotes": func(n int) string { return strings.Repeat(`tee "a' `, n) + s },
		"loops":       func(n int) string { return strings.Repeat("for f in $(", n) + "cat " + s },
		"newlines":    func(n int) string { return strings.Repeat("\n", 10*n) + "cat " + s },
	} {
		steps := func(n int) int {
			c := make(n)
			_, segs, _ := shcmdRead(c)
			scan := newShcmdScan(c)
			shcmdBackgrounded(scan, segs)
			shcmdRepairBeat(scan, segs)
			shcmdPoll(scan, segs)
			shcmdSnapshotWrite(scan, segs)
			if scan.steps < len(c) {
				t.Fatalf("%s: %d steps for %d bytes: nothing was counted", name, scan.steps, len(c))
			}
			return scan.steps
		}
		one, two := steps(1500), steps(3000)
		if two > one*22/10 {
			t.Errorf("%s: %d steps, then %d for twice the text", name, one, two)
		}
	}
}
