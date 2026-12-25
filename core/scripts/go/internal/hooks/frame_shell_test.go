package hooks

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// frameShellShow writes one segment on one line: [before] wrap:… NAME=value … words … redirections …
// [after] and the flags that are set (bg, d<depth>, l<loops>, c for a -c body). A quoted word stands in
// single quotes, an expanding one has a leading ^.
func frameShellShow(s FrameShellSeg) string {
	word := func(w FrameShellWord) string {
		t := frameShellPlainLine(w.Text)
		if w.Quoted {
			t = "'" + t + "'"
		}
		if w.Expands {
			t = "^" + t
		}
		return t
	}
	var parts []string
	parts = append(parts, "["+strings.ReplaceAll(s.Before, "\n", "nl")+"]")
	if len(s.Wrap) > 0 {
		parts = append(parts, "wrap:"+strings.Join(s.Wrap, ","))
	}
	for _, a := range s.Assign {
		parts = append(parts, a.Name+"="+word(a.Value))
	}
	for _, w := range s.Words {
		parts = append(parts, word(w))
	}
	for _, r := range s.Redirs {
		parts = append(parts, r.Fd+r.Op+word(r.Target))
	}
	parts = append(parts, "["+strings.ReplaceAll(s.After, "\n", "nl")+"]")
	if s.Bg {
		parts = append(parts, "bg")
	}
	if s.Depth > 0 {
		parts = append(parts, fmt.Sprintf("d%d", s.Depth))
	}
	if s.Loops > 0 {
		parts = append(parts, fmt.Sprintf("l%d", s.Loops))
	}
	if s.InC {
		parts = append(parts, "c")
	}
	return strings.Join(parts, " ")
}

func frameShellShowAll(c FrameShellCmd) string {
	var lines []string
	for _, s := range c.Segs {
		lines = append(lines, frameShellShow(s))
	}
	for _, h := range c.Heredocs {
		lines = append(lines, "heredoc:"+frameShellPlainLine(h))
	}
	if c.Open {
		lines = append(lines, "open")
	}
	return strings.Join(lines, "\n")
}

// frameShellPlainLine keeps a text on one line: a newline and a tab are shown as written in Go.
func frameShellPlainLine(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\n", `\n`), "\t", `\t`)
}

// frameShellReadings reads testdata/shell/readings.txt: a line `> "<command, quoted as in Go>"`, then the
// reading, one line a segment, as frameShellShowAll writes it.
func frameShellReadings(t *testing.T) (commands, readings []string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "shell", "readings.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		switch {
		case strings.HasPrefix(line, "> "):
			in, err := strconv.Unquote(line[2:])
			if err != nil {
				t.Fatalf("%s: %v", line, err)
			}
			commands, readings = append(commands, in), append(readings, "")
		case line != "" && len(readings) > 0:
			if last := len(readings) - 1; readings[last] == "" {
				readings[last] = line
			} else {
				readings[last] += "\n" + line
			}
		}
	}
	if len(commands) < 200 {
		t.Fatalf("read %d commands from the readings file, 200 or more are kept there", len(commands))
	}
	return commands, readings
}

// Every kept command is read as written down. The readings of the commands made only of p1 to p4, cat and
// the shell's own words were held, once, against what bash ran with those names as programs that log their
// arguments.
func TestFrameShellReadings(t *testing.T) {
	commands, readings := frameShellReadings(t)
	for i, in := range commands {
		if got := frameShellShowAll(FrameShell(in)); got != readings[i] {
			t.Errorf("%q\nread as:\n%s\nkept:\n%s", in, got, readings[i])
		}
	}
}

// No text makes the reader fail or run on: every cut of every kept command, and forms opened many times
// and never closed.
func TestFrameShellAnyText(t *testing.T) {
	commands, _ := frameShellReadings(t)
	for _, in := range commands {
		for i := 0; i <= len(in); i++ {
			FrameShell(in[:i])
			FrameShell(in[i:])
		}
	}
	// A heredoc owed when a double quote that never closes is taken back.
	FrameShell("<<&\"$(")
	FrameShell("a <<T \"$(b\nT\n c")
	for _, unit := range []string{"$(", "${", "<(", "(", "`", "'", `"`, `"$(`, `" $( `, "$((", "((", "{ ", "if ", "while a; do ", "case x in ", "<<A ", "bash -c ", "bash -c '", "x=", "a |", "a &", "\\", ")", "}", ";;", "$'", "<<-", "2>&", "done ", "fi ", "esac "} {
		for _, n := range []int{1, 2, 65, 400} {
			c := FrameShell(strings.Repeat(unit, n))
			FrameShellVars(c)
			for _, s := range c.Segs {
				s.Prog()
				FrameShellGit(s)
				FrameShellRuns(s, "a", "b")
			}
		}
	}
}

func TestFrameShellOpen(t *testing.T) {
	for in, want := range map[string]bool{
		"a 'b":         true,
		`a "b`:         true,
		"a `b":         true,
		"a $(b":        true,
		"a ${b":        true,
		"a <(b":        true,
		"a $'b":        true,
		"a <<T\nb":     true,
		"a $((1+":      true,
		"a \"$(b 'c)'": true,
		"a 'b' \"c\"":  false,
		"a <<T\nb\nT":  false,
		"a $(b) `c`":   false,
		"a # 'b":       false,
		strings.Repeat("$(", 64) + "a" + strings.Repeat(")", 64): false,
		strings.Repeat("$(", 65) + "a" + strings.Repeat(")", 65): true,
	} {
		if got := FrameShell(in).Open; got != want {
			t.Errorf("%q: Open %v, want %v", in, got, want)
		}
	}
}

func frameShellTexts(ws []FrameShellWord) string {
	var ts []string
	for _, w := range ws {
		ts = append(ts, w.Text)
	}
	return strings.Join(ts, "|")
}

func frameShellOne(t *testing.T, in string) FrameShellSeg {
	t.Helper()
	c := FrameShell(in)
	if len(c.Segs) != 1 {
		t.Fatalf("%q: %d segments, want 1", in, len(c.Segs))
	}
	return c.Segs[0]
}

func TestFrameShellProg(t *testing.T) {
	for in, want := range map[string]string{
		"git push":            "git",
		"/usr/bin/git push":   "git",
		"./tools/gate close":  "gate",
		"'/opt/my tools/x' a": "x",
		"X=1":                 "",
		"> out":               "",
		"nohup":               "",
		"env A=1 prog a":      "prog",
		"bash -- -script a":   "-script",
		"bash -x -- prog a":   "prog",
	} {
		if got := frameShellOne(t, in).Prog(); got != want {
			t.Errorf("%q: Prog %q, want %q", in, got, want)
		}
	}
}

func TestFrameShellVars(t *testing.T) {
	for in, want := range map[string]map[string][]string{
		"B=upd/x; B=main; git push origin $B":         {"B": {"upd/x", "main"}},
		"export P=q; local R=s; readonly T; X=1 c":    {"P": {"q"}, "R": {"s"}, "X": {"1"}},
		"S='a b' D=\"$S/x\"; sed -i '' s/a/b/ \"$S\"": {"S": {"a b"}, "D": {"$S/x"}},
		"declare -r D=v; typeset E=w":                 {"D": {"v"}, "E": {"w"}},
		"echo A=1; grep B=2 f":                        {},
		"bash -c 'I=1; (J=2)'; K=$(L=3 c)":            {"I": {"1"}, "J": {"2"}, "K": {"$(L=3 c)"}, "L": {"3"}},
		"export \"B=main\"; git push origin $B":       {"B": {"main"}},
		"env \"N=a b\" prog; A[0]=1 c":                {"N": {"a b"}, "A": {"1"}},
		"env M=1 prog; M=2":                           {"M": {"1", "2"}},
		"":                                            {},
	} {
		if got := FrameShellVars(FrameShell(in)); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %v, want %v", in, got, want)
		}
	}
}

func TestFrameShellGit(t *testing.T) {
	for _, c := range []struct {
		in, sub, global, args string
		ok                    bool
	}{
		{`git -c "a b" push origin x`, "push", "-c|a b", "origin|x", true},
		{"/usr/bin/git -C d commit -m y", "commit", "-C|d", "-m|y", true},
		{"git --git-dir x push", "push", "--git-dir|x", "", true},
		{"git --git-dir=x push", "push", "--git-dir=x", "", true},
		{"git -C a -C b commit", "commit", "-C|a|-C|b", "", true},
		{"git --work-tree w --namespace n --no-pager -p log -1", "log", "--work-tree|w|--namespace|n|--no-pager|-p", "-1", true},
		{"git commit-tree t", "commit-tree", "", "t", true},
		{"git pushx", "pushx", "", "", true},
		{"nohup timeout 30 git push --delete origin b", "push", "", "--delete|origin|b", true},
		{"git", "", "", "", false},
		{"git -C d", "", "-C|d", "", false},
		{"git -C", "", "-C", "", false},
		{"gitk push", "", "", "", false},
		{"echo git push", "", "", "", false},
		{"legit push", "", "", "", false},
	} {
		sub, global, args, ok := FrameShellGit(frameShellOne(t, c.in))
		if sub != c.sub || frameShellTexts(global) != c.global || frameShellTexts(args) != c.args || ok != c.ok {
			t.Errorf("%q: %q %q %q %v, want %q %q %q %v", c.in, sub, frameShellTexts(global), frameShellTexts(args), ok, c.sub, c.global, c.args, c.ok)
		}
	}
}

func TestFrameShellRuns(t *testing.T) {
	for _, c := range []struct {
		in, program string
		words       []string
		args        string
		ok          bool
	}{
		{"round-tool wait x y", "round-tool", []string{"wait"}, "x|y", true},
		{"round-tool wait-status", "round-tool", []string{"wait"}, "", false},
		{"round-tool wait", "round-tool", []string{"wait"}, "", true},
		{"round-tool", "round-tool", []string{"wait"}, "", false},
		{"./tools/gate close", "gate", []string{"close"}, "", true},
		{"record checkpoint close", "gate", []string{"close"}, "", false},
		{"record checkpoint close", "record", []string{"close"}, "", false},
		{"record checkpoint close now", "record", []string{"checkpoint", "close"}, "now", true},
		{"/a/b/prog", "prog", nil, "", true},
		{"prog a", "prog", nil, "a", true},
		{"program a", "prog", nil, "", false},
		{"X=1", "prog", nil, "", false},
		{"nohup bash prog a", "prog", nil, "a", true},
		{"echo prog a", "prog", nil, "", false},
	} {
		args, ok := FrameShellRuns(frameShellOne(t, c.in), c.program, c.words...)
		if frameShellTexts(args) != c.args || ok != c.ok {
			t.Errorf("%q as %s %v: %q %v, want %q %v", c.in, c.program, c.words, frameShellTexts(args), ok, c.args, c.ok)
		}
	}
}

// The hold sentence is what the steering budget's reader looks for in a hook's recorded standard error.
// Its pattern is taken at test time from that reader's own line; the reader stands one directory above the
// Go module in the distribution and in a project alike.
func TestFrameHoldSentence(t *testing.T) {
	if got, want := FrameHoldSentence(300, true), "the incoming call's own transcript line did not land within the 300s safety net"; got != want {
		t.Errorf("with another call pending: %q, want %q", got, want)
	}
	if got, want := FrameHoldSentence(15, false), "the incoming call's own transcript line did not land within the 15s safety net (no other gate call of this session was pending)"; got != want {
		t.Errorf("with none pending: %q, want %q", got, want)
	}
	b, err := os.ReadFile(filepath.Join(frameModuleRoot(t), "..", "validate-steering-budget"+frameShell))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^const HOOK_NET = /(.+)/;$`).FindSubmatch(b)
	if m == nil {
		t.Fatal("the steering budget's reader has no HOOK_NET line: the hold sentence is bound to nothing")
	}
	re, err := regexp.Compile(string(m[1]))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{FrameHoldSentence(300, true), FrameHoldSentence(15, false), FrameHoldSentence(1, true)} {
		if !re.MatchString(s) {
			t.Errorf("%q is not found by the reader's pattern %s", s, m[1])
		}
	}
	if re.MatchString("did not land within the s safety net") {
		t.Errorf("the pattern %s is satisfied without a number", m[1])
	}
}

// A heredoc whose body is read inside a double quote that then turns out never to close is still read once,
// as data, when the text is read again with the quote as a plain character.
func TestFrameShellHeredocTakenBack(t *testing.T) {
	c := FrameShell("a <<T \"$(b\nx y\nT\n c")
	if len(c.Heredocs) != 1 || c.Heredocs[0] != "x y" || !c.Open {
		t.Fatalf("heredocs %q, open %v; want one body \"x y\" and open", c.Heredocs, c.Open)
	}
	for _, s := range c.Segs {
		if s.Prog() == "x" || s.Prog() == "T" {
			t.Errorf("the heredoc's body was read as a command: %s", frameShellShow(s))
		}
	}
}

// frameShellPushes are command lines in which bash runs `git push`; each must give a segment whose program
// is git and whose subcommand is push. They are the forms a reading by patterns, or an earlier state of this
// reader, did not see through.
var frameShellPushes = []string{
	"flock f bash --rcfile r -c 'a; git push'",
	"su me -c 'cd r; git push origin x'",
	"su - me -c 'git push'",
	"$D/\"bash\" -c 'git push'",
	"flock sh bash -c 'git push'",
	"find . -name sh -exec bash -c 'git push' \\;",
	"$D/bash -c 'git push'",
	"\"$D/sh\" -c 'git push'",
	"$D/sudo git push",
	"flock f bash -c 'a; git push'",
	"find . -exec sh -c 'a; git push' \\;",
	"flock f bash -o pipefail -ec 'git push' x",
	"bash() { git push; }; bash",
	"env () { git push; }; env",
	"env -S git push",
	"git push",
	"sleep 1 & git push",
	"git \\\n push",
	"echo `git push`",
	"echo \"$(git push)\"",
	"a |& git push",
	"echo $'x\\''; git push #'",
	"sudo -u me git push",
	"sudo --user root git push",
	"sudo A=1 git push",
	"time A=1 git push",
	"nice -n 5 git push",
	"timeout -k 5 30s git push",
	"timeout $T git push",
	"timeout \"${T:-60}\" git push",
	"env \"PATH=$PATH\" git push",
	"env \"A=b c\" git push",
	"git -c \"a;b\" push",
	"bash -o pipefail -c 'git push'",
	"bash -euo pipefail -c 'git push'",
	"bash -eo pipefail -c 'git push'",
	"bash -O extglob -c 'git push'",
	"bash -ce 'git push'",
	"bash -c -e 'git push'",
	"bash -c -- 'git push'",
	"f=${x%%{*}; git push",
	"x=${y:-{}; git push",
	"a \"${x%%{*}\"; git push",
	"a ${x:-\"}\"}; git push; a \"z\"",
	"a ${x%%'}'*}; git push; a 'z'",
	"p=(\"foo(\" b); git push",
	"p=($(git push))",
	"(( $(git push) + 1 ))",
	"x=$(( $(git push) + 1 ))",
	"((git push); a)",
	"((git push) && a)",
	"x=$((git push); a)",
	"function f { git push; }; f",
	"for ((i=0;i<1;i++)) { git push; }",
	"for x in 1; { git push; }",
	"x=$(cat <<EOF\nhi\nEOF); git push",
	"x=\"$(time (a); git push)\"",
	"x=\"$(local z=(q); git push)\"",
	"x=\"$( { f() { a; }; f; git push; } )\"",
	"A[0]=1 git push",
	"> \\\n out git push",
	"$'\\x67it' push",
	"$\"git\" push",
	"echo \"`echo \\\"x\\\"; git push`\"",
	"x=\"$(a ${y:-'}'}; git push; b 'c')\"",
	"a \"${x//'\"'/}\"; git push; a \"z\"",
	"a \"${x#'}'}\"; git push",
	"a \"${x%'}'}\"; git push",
	"(( $((git push); echo 1) + 1 ))",
	"(( \"it's\" )); git push; a 'z'",
}

// frameShellNoPushes hold the words git push where bash runs no such command.
var frameShellNoPushes = []string{
	"flock f bash -o -c 'git push'",
	"su me 'git push'",
	"flock f bash x -c 'git push'",
	"$D/$B -c 'git push'",
	"grep -c 'x|git push|y' f",
	"echo \"a; git push\"",
	"cat <<EOF\ngit push\nEOF",
	"echo git push",
	"# git push",
	"git pushx; git commit-tree push",
	"bash -c 'p1' <<EOF\ngit push\nEOF",
	"echo \"`echo \\\"git push\\\"`\"",
	"declare -a p=(\n git push\n)\na",
}

// frameShellUnreadPushes are command lines in which bash runs `git push` and the reader, by the limits its
// head states, gives no push segment: the text is run by a shell or a program the reader does not follow. A
// check that must not miss these decides on them by name; the reader says only that the shell or program is
// there.
var frameShellUnreadPushes = []string{
	"bash <<EOF\ngit push\nEOF",
	"sh <<< 'git push'",
	"bash -s arg <<'EOF'\ngit push\nEOF",
	"bash -s -- arg <<'EOF'\ngit push\nEOF",
	"bash /dev/stdin <<'EOF'\ngit push\nEOF",
	"bash -s arg <<< 'git push'",
	"(bash) <<< 'git push'",
	"{ bash; } <<< 'git push'",
	"if a; then bash; fi <<< 'git push'",
	"bash <<EOF\na \\$(git push)\nEOF",
	"bash <<EOF\na \"\\$(git push)\"\nEOF",
	"bash <<EOF\na \\`git push\\`\nEOF",
	"bash <<-EOF\n\tcat <<X\n\ty\n\tX\n\tgit push\nEOF",
	"bash <<A <<B\na\nA\ngit push\nB",
	"bash /dev/fd/0 <<EOF\ngit push\nEOF",
	"<<EOF bash\ngit push\nEOF",
	"cat <<EOF | bash\ngit push\nEOF",
	"echo 'git push' | sh",
	"eval 'git push'",
	"trap 'git push' EXIT",
	"echo push | xargs git",
	"env -S 'git push'",
	"B=push; git $B",
}

func frameShellHasPush(c FrameShellCmd) bool {
	for _, s := range c.Segs {
		if sub, _, _, ok := FrameShellGit(s); ok && sub == "push" {
			return true
		}
	}
	return false
}

func TestFrameShellFindsPush(t *testing.T) {
	for _, in := range frameShellPushes {
		if c := FrameShell(in); !frameShellHasPush(c) || c.Unread {
			t.Errorf("%q: no git push segment (unread %v)\n%s", in, c.Unread, frameShellShowAll(c))
		}
	}
	for _, in := range frameShellUnreadPushes {
		if c := FrameShell(in); frameShellHasPush(c) || c.Unread {
			t.Errorf("%q: listed as left unread, yet read as a push (unread %v): move it to the forms that must give one\n%s", in, c.Unread, frameShellShowAll(c))
		}
	}
	for _, in := range frameShellNoPushes {
		if c := FrameShell(in); frameShellHasPush(c) {
			t.Errorf("%q: a git push segment where the shell runs none\n%s", in, frameShellShowAll(c))
		}
	}
}

// The reader's work is bounded, and past a bound it says so: Unread is set and a check must not take "no
// push" from the segments. Under the bounds everything is read and Unread stays false.
func TestFrameShellBounds(t *testing.T) {
	nest := func(n int) string {
		return strings.Repeat(`bash -c "$(`, n) + "git push" + strings.Repeat(`)"`, n)
	}
	// A closed form that costs more with every level: it must end, flagged, within the work bound.
	for _, n := range []int{16, 32, 400} {
		in := nest(n)
		c := FrameShell(in)
		if !c.Unread || !c.Open {
			t.Errorf("%d levels: Unread %v, Open %v; want both", n, c.Unread, c.Open)
		}
		if most := frameShellWorkTimes*len(in) + frameShellWorkBase; len(c.Segs) > most {
			t.Errorf("%d levels: %d segments from a work bound of %d bytes", n, len(c.Segs), most)
		}
	}
	if c := FrameShell(nest(2)); c.Unread || !frameShellHasPush(c) {
		t.Errorf("2 levels: Unread %v, push found %v; want read whole", c.Unread, frameShellHasPush(c))
	}
	// -c bodies: 8 texts deep are read, the 9th is not, and that is said.
	deep := func(n int) string {
		s := "git push"
		for i := 0; i < n; i++ {
			s = "bash -c " + strconv.Quote(s)
		}
		return s
	}
	if c := FrameShell(deep(frameShellMaxLevel)); c.Unread || !frameShellHasPush(c) {
		t.Errorf("%d -c bodies: Unread %v, push found %v; want read whole", frameShellMaxLevel, c.Unread, frameShellHasPush(c))
	}
	if c := FrameShell(deep(frameShellMaxLevel + 1)); !c.Unread || frameShellHasPush(c) {
		t.Errorf("%d -c bodies: Unread %v, push found %v; want unread and said so", frameShellMaxLevel+1, c.Unread, frameShellHasPush(c))
	}
	// Expansions: 64 inside one another are read, the 65th is not.
	subst := func(n int) string { return strings.Repeat("$(", n) + "git push" + strings.Repeat(")", n) }
	if c := FrameShell("x=" + subst(frameShellMaxDeep)); c.Unread || !frameShellHasPush(c) {
		t.Errorf("%d substitutions: Unread %v, push found %v; want read whole", frameShellMaxDeep, c.Unread, frameShellHasPush(c))
	}
	if c := FrameShell("x=" + subst(frameShellMaxDeep+1)); !c.Unread {
		t.Errorf("%d substitutions: Unread false", frameShellMaxDeep+1)
	}
	// Looking ahead counts as work: forms that cost the square of their length end at the bound, flagged.
	for name, in := range map[string]string{
		"parentheses":                  strings.Repeat("(", 32000) + strings.Repeat(" )", 32000),
		"arithmetic, substituted":      strings.Repeat("$(( $(", 20000) + "git push" + strings.Repeat(") ))", 20000),
		"braces closed by parentheses": strings.Repeat("{ ", 30000) + strings.Repeat(") ", 30000),
		"heredocs owed at each quote":  "a " + strings.Repeat("<<A \"b\" ", 64000),
		"groups backgrounded in turn":  strings.Repeat("(a;", 64000) + "a" + strings.Repeat(") &", 64000),
		"braces backgrounded in turn":  strings.Repeat("{ a;", 64000) + "a" + strings.Repeat(";} &", 64000),
	} {
		if c := FrameShell(in); !c.Unread {
			t.Errorf("%s (%d bytes): Unread false; want the work bound passed and said", name, len(in))
		}
	}
	for in, want := range map[string]bool{"git push": false, "a 'b": false, "a $(b": false} {
		if got := FrameShell(in).Unread; got != want {
			t.Errorf("%q: Unread %v, want %v", in, got, want)
		}
	}
}

// What the loop count and the background mark say for the forms that were read wrongly once.
func TestFrameShellLoopsAndBackground(t *testing.T) {
	find := func(c FrameShellCmd, prog string) FrameShellSeg {
		t.Helper()
		for _, s := range c.Segs {
			if s.Prog() == prog {
				return s
			}
		}
		t.Fatalf("no segment runs %s:\n%s", prog, frameShellShowAll(c))
		return FrameShellSeg{}
	}
	for _, c := range []struct {
		in, prog string
		loops    int
		bg       bool
	}{
		{"for ((i=0;i<1;i++)) do sleep 5; done", "sleep", 1, false},
		{"for ((i=0;i<1;i++)) { sleep 5; }; after", "sleep", 1, false},
		{"for ((i=0;i<1;i++)) { sleep 5; }; after", "after", 0, false},
		{"for x in 1; { a; }; sleep 5", "sleep", 0, false},
		{"for a in 1; do for b in 1; do :; done; sleep 5; done", "sleep", 1, false},
		{"case x in x) a;; esac\nb &\nwait", "a", 0, false},
		{"case x in x) a;; esac\nb &\nwait", "b", 0, true},
		{"wfd x && ( sleep 5 & )", "wfd", 0, false},
		{"wfd x && ( sleep 5 & )", "sleep", 0, true},
		{"( wfd x ) &", "wfd", 0, true},
		{"time (wfd x; b) &", "wfd", 0, true},
	} {
		s := find(FrameShell(c.in), c.prog)
		if s.Loops != c.loops || s.Bg != c.bg {
			t.Errorf("%q, %s: Loops %d Bg %v, want %d %v", c.in, c.prog, s.Loops, s.Bg, c.loops, c.bg)
		}
	}
}
