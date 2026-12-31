package hooks

import (
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

// shcmdCommitShow is the places of every commit of a line: names joined with " > ", places with " | ".
func shcmdCommitShow(command string) string {
	var out []string
	for _, c := range shcmdCommitCalls(command, func(n string) string {
		return map[string]string{"HOME": "/home/me", "LEAD": "/lead"}[n]
	}) {
		for _, p := range c.Places {
			s := strings.ReplaceAll(strings.Join(p, " > "), shcmdCommitNowhere, "?")
			if s == "" {
				s = "."
			}
			if c.Unread {
				s = "unread " + s
			}
			out = append(out, s)
		}
	}
	return strings.Join(out, " | ")
}

func TestShcmdCommitPlaces(t *testing.T) {
	for _, c := range []struct{ command, want string }{
		{"git commit -m x", "."},
		{"/usr/bin/git commit", "."},
		{"A=1 B='two words' git commit -m x", "."},
		{"env -u X A=1 git commit", "."},
		{"timeout 60 nohup git commit", "."},
		{"cd /wt && git commit -m x", "/wt"},
		{"cd /wt; git add .\ngit commit -m x", "/wt"},
		{"cd /wt && cd sub && git commit", "/wt > sub | sub"},
		{"cd sub && git -C ../b -C c commit", "sub > ../b > c"},
		{"git -C /wt commit -m x", "/wt"},
		{"git -c user.name=me -C /wt commit", "/wt"},
		{"git -C '/a b' commit", "/a b | ?"},
		{"cd ~/p && git commit", "/home/me/p"},
		{"cd && git commit", "/home/me"},
		{"cd -P /wt && git commit", "/wt | -P"},
		{"pushd /wt; git commit", ". | /wt"},
		{"cd /a\\ b; git commit", `/a b | ? | /a\ b`},
		{`cd "/wt"/sub && git -C "x"/y commit`, "/wt/sub > x/y | /wt/sub > x\"/y | /wt\"/sub > x/y | /wt\"/sub > x\"/y"},
		{"cd - && git commit", "? | -"},
		{"env -C /wt git commit", "/wt"},
		{"cd /wt || git commit", ". | /wt"},
		{"cd /wt || exit 1; git commit", "/wt"},
		{"cd /wt | git commit", ". | /wt"},
		{"cd /wt & git commit", ". | /wt"},
		{"if x; then cd /wt; fi; git commit", ". | /wt"},
		// both group cases
		{"( cd /wt; git commit )", "/wt"},
		{"( cd /wt && make ); git commit", "."},
		{"( cd /wt; ls ) && ( ( git commit ) )", "."},
		{"( cd /wt; ); ( if x; then git commit; fi )", ". | /wt"},
		{"( cd /wt; make; ) && ( ( git commit ) )", ". | /wt"},
		{`d="$(cd /wt && pwd)"; git commit`, "."},
		{"cd /wt && out=$(make x) && git commit", "/wt"},
		{"(cd /wt && out=$(make x) && git commit)", "/wt"},
		{"x=$(cd /wt; git commit)", "/wt"},
		// a shell's -c text is a process of its own
		{`bash -c "cd /wt && git commit -m \"x\""`, "/wt"},
		{"bash -c 'cd /wt; make'; git commit", ". | /wt"},
		{"bash -c 'cd /wt' && bash -c 'git commit'", ". | /wt"},
		{"cd /wt && bash -lc 'git commit'", "/wt"},
		{"bash -c git commit -m x", "."},
		// the quoted text behind any option cluster ending in c, whatever program stands in front
		{`flock f -c "cd /wt; git commit -m x"`, "/wt | ."},
		{`cd /wt && flock -n f -c "git commit"`, "/wt"},
		{`runuser -u me -c 'make; git commit'`, ". | ."},
		{`git rebase --exec "make; git commit --amend" main`, ". | ."},
		{`sudo -c "a; git commit" x`, ". | ."},
		{`flock f -c "flock g -c 'cd /wt; git commit'"`, "/wt | ."},
		// a function's commands run when it is called, if it is
		{"function f { cd /wt; }; git commit", ". | /wt"},
		{"f() { ls; cd /wt; }; git commit", ". | /wt"},
		{"{ cd /wt; git commit; }", "/wt"},
		{"cd /wt && git commit -m 'fix f()'", "/wt"},
		// a parenthesis that closes more than was opened
		{"cd /wt; case x in a) ls;; esac; git commit", ". | /wt"},
		{"cd /wt; case x in (a) ls;; esac; git commit", "/wt"},
		{"cd /wt; echo a\\); git commit", ". | /wt"},
		{"cd /wt # :)\ngit commit", ". | /wt"},
		{"cd /wt # :(\ngit commit", "/wt"},
		{"bash -c \"cd /wt; case \\\"x\\\" in a) ls;; esac; git commit\"", ". | /wt"},
		{"cd /wt && cat > f <<EOF\n1) x\nEOF\ngit commit", "/wt"},
		{"cd /wt && git commit -m \"$(cat <<'EOF'\n1) it's\nEOF\n)\"", "/wt"},
		// a quote in a comment
		{"# it's\ncd /wt\n# it's\ngit commit", ". | /wt"},
		{"cd /wt # don't\ngit commit -m 'a'", "/wt"},
		{"# it's\ncd /wt\ngit commit", "/wt"},
		{"env --chdir=/wt git commit", ". | /wt"},
		{"cd \\\n /wt; git commit", ". | /wt"},
		{"cd /wt \\\n && git commit", "/wt"},
		{"git commit \\\n --dry-run", "."},
		{"git commit --dry\\-run", "."},
		{"git commit --dry\\-run -m 'no --dry-run'", "."},
		{"git commit \"--dry\"-run", "."},
		{"git commit $(x) --dry-run", "."},
		{"git commit \"--dry-run\"", ""},
		{"git commit -m \"$(x; y)\" --dry-run", ""},
		{"git commit -m 'a\nb' --dry-run", ""},
		// the repository named apart from the directory
		{"git --work-tree=/w commit", ". | /w"},
		{"git --git-dir /w/.git commit", ". | /w/"},
		{"cd /wt; GIT_DIR=/r/.git GIT_WORK_TREE=/w git commit", "/wt | /w | /r/"},
		{"export GIT_WORK_TREE=/w; git commit", ". | /w"},
		{"env GIT_WORK_TREE=/w git commit", ". | /w"},
		// a directory in a variable: as written, and with each value put in
		{`W=/wt; git -C "$W" commit`, "$W | /wt"},
		{`A=/wt; B=${A}/sub; cd $B && git commit`, "$B | ${A}/sub | /wt/sub"},
		{`cd "$LEAD" && git commit`, "$LEAD | /lead"},
		{`cd '$LEAD' && git commit`, "$LEAD"},
		{"git -C $(pwd) commit", "$(pwd)"},
		// text the shell reader leaves as words or data
		{"eval 'cd /wt; git commit'", "/wt"},
		{"bash <<EOF\ncd /wt\ngit commit\nEOF", "/wt"},
		{"bash <<< 'git commit'", "."},
		{"cat <<END-1\nx\ngit commit\nEND-1", "."},
		{"cat <<A <<B\nA\ngit commit\nB", "."},
		{"git -C commit status", "commit"},
		{"cat <<EOF\ngit commit", "."},
		{"a=(git commit)", "."},
		{"[[ $x =~ (git commit) ]]", "."},
		{"xargs \\\n git commit", "."},
		{"eval cd /wt; git commit", ". | /wt"},
		{`flock f -c "x; cd /wt"; git commit`, ". | /wt"},
		{`flock f -c "cd /wt; x"; git commit`, "."},
		{"builtin cd /wt; git commit", ". | /wt"},
		{"/bin/cd /wt; git commit", ". | /wt"},
		{"cd 2>/dev/null /wt; git commit", ". | /wt"},
		{"cd /wt 2>/dev/null; git commit", "/wt"},
		{"ls # first this; git commit", ". | ."},
		{"# first this; git commit\nls", "."},
		{"git\u00a0commit", "."},
		{"cd\u2003/wt;\u3000git commit", "/wt"},
		{"git commit -m '--dry-run'", "."},
		{"git commit -m --dry-run", "."},
		{"git commit -am --dry-run", "."},
		{"git commit -- --dry-run", "."},
		{"git commit --dry-run --no-dry-run", "."},
		{"git commit --dry-run; git commit", "."},
		// the quiet forms
		{"git commit --dry-run -m x", ""},
		{"git commit -v --dry-run", ""},
		{"git commit-tree HEAD^{tree}", ""},
		{"git log --grep commit", ""},
		{"echo 'git commit'", ""},
		{`echo "x; git commit"`, ""},
		{"grep -c 'git commit' f", ""},
		{"cat <<'EOF'\nx; git commit\n# y; git commit\nEOF", ""},
		{"cat <<EOF >f\ngit commit\nEOF\nls", ""},
		{"# git commit", ""},
		{"digit commit", ""},
		{"GIT commit", ""},
		{"", ""},
	} {
		if got := shcmdCommitShow(c.command); got != c.want {
			t.Errorf("%q:\n got %s\nwant %s", c.command, got, c.want)
		}
	}
}

func TestShcmdCommitUnread(t *testing.T) {
	basetest.Beside(t)
	deep := func(inner string) string {
		for i := 0; i < 12; i++ {
			inner = "bash -c " + shcmdCommitQuoted(inner)
		}
		return inner
	}
	if got := shcmdCommitShow(deep("git commit")); got != "unread ." {
		t.Errorf("a commit past the reader's bound: %q", got)
	}
	if got := shcmdCommitShow(deep("ls")); got != "" {
		t.Errorf("no commit past the bound: %q", got)
	}
	// Long lines are read to the end or said not to be; none grows its places without a bound.
	for name, line := range map[string]string{
		"moves":     strings.Repeat("cd a; ", 5000) + "git commit",
		"maybe":     strings.Repeat("cd a | ", 5000) + "git commit",
		"commits":   strings.Repeat("git commit; ", 5000),
		"variables": strings.Repeat("V=$V/$V; ", 3000) + "git -C $V commit",
		"bodies":    strings.Repeat(`flock f -c "(cd \"a\"; x"; `, 3000) + "git commit",
		"quotes":    strings.Repeat(`"$("`, 3000) + "; git commit",
	} {
		calls := shcmdCommitCalls(line, func(string) string { return "" })
		if len(calls) == 0 {
			t.Errorf("%s: no commit found", name)
		}
		for _, c := range calls {
			if len(c.Places) == 0 || len(c.Places) > shcmdCommitMost+1 {
				t.Fatalf("%s: %d places", name, len(c.Places))
			}
		}
	}
}

func shcmdCommitTable(rows ...string) record.InflightTable {
	return record.InflightParse([]byte("## " + record.InflightSection + "\n\n" + record.InflightHeader + "\n" + strings.Join(rows, "\n") + "\n\n## Other\n"))
}

func TestShcmdCommitReason(t *testing.T) {
	spawn := func(id, name string) record.SpawnRow {
		return record.SpawnRow{ToolUseID: id, Name: name, Role: "dev", TS: "2026-01-02T03:04:05Z", MarkFile: "out/it's.md"}
	}
	const update = "`scripts/ai-dlc/go/ai-dlc snapshot update "
	for name, c := range map[string]struct {
		live shcmdCommitLive
		want []string // all in the reason; none: the commit passes
		not  []string
	}{
		"nobody": {live: shcmdCommitLive{Table: shcmdCommitTable()}},
		"a row in flight": {shcmdCommitLive{Table: shcmdCommitTable("dev-1 | dev | a.md | t | in-flight, since t")},
			[]string{"while 1 dispatched", "dev-1 | dev | a.md | t (In-Flight row", update + "--row-status dev-1 delivered-reachable`", update + "--row-status dev-1 stopped`", "Defer the commit", "--dry-run"}, []string{"Do not retry"}},
		"a row that delivered":                 {live: shcmdCommitLive{Table: shcmdCommitTable("dev-1 | dev | a.md | t | delivered-reachable")}},
		"an open dispatch a row carries":       {live: shcmdCommitLive{Table: shcmdCommitTable("a1 toolu_1 | dev | a.md | t | delivered-reachable"), Open: []string{"toolu_1"}}},
		"an open dispatch another row carries": {shcmdCommitLive{Table: shcmdCommitTable("a1 toolu_12 | dev | a.md | t | delivered-reachable"), Open: []string{"toolu_1"}}, []string{"1 dispatched", "`toolu_1`"}, nil},
		"an open dispatch": {shcmdCommitLive{Table: shcmdCommitTable(), Open: []string{"toolu_1"}, Spawns: []record.SpawnRow{spawn("toolu_1", "old"), spawn("toolu_1", "ann")}, Metas: []record.TranscriptSubagent{{AgentID: "a1", ToolUseID: "toolu_1"}}},
			[]string{"while 1 dispatched", "`toolu_1` -- ann | dev", update + `--row-add 'a1 toolu_1 | dev | out/it'\''s.md | 2026-01-02T03:04:05Z | delivered-reachable'`, "TaskStop"}, nil},
		"an open dispatch no ledger row names": {shcmdCommitLive{Table: shcmdCommitTable(), Open: []string{"toolu_1"}}, []string{"<no ledger row> | <no role>", "--row-add 'toolu_1 | <role> | <deliverable> | <dispatched-at> | delivered-reachable'"}, nil},
		// one teammate, counted once
		"joined by name": {shcmdCommitLive{Table: shcmdCommitTable("ann | dev | a.md | t | in-flight"), Open: []string{"toolu_1"}, Spawns: []record.SpawnRow{spawn("toolu_1", "ann")}},
			[]string{"while 1 dispatched", "its In-Flight row `ann` reads in-flight", update + "--row-replace ann 'toolu_1 | dev"}, []string{"--row-status", "--row-add", "counted twice"}},
		"joined by agent id": {shcmdCommitLive{Table: shcmdCommitTable("a1b2c3d4 | dev | a.md | t | in-flight"), Open: []string{"toolu_1"}, Metas: []record.TranscriptSubagent{{AgentID: "a1b2c3d4", ToolUseID: "toolu_1"}}},
			[]string{"while 1 dispatched", update + "--row-replace a1b2c3d4 'a1b2c3d4 toolu_1 |"}, []string{"--row-status", "--row-add"}},
		"a name-only row that delivered does not clear": {shcmdCommitLive{Table: shcmdCommitTable("ann | dev | a.md | t | stopped"), Open: []string{"toolu_1"}, Spawns: []record.SpawnRow{spawn("toolu_1", "ann")}},
			[]string{"while 1 dispatched", "that row does not clear it", "--row-replace ann "}, nil},
		// a name two dispatches or two rows share is not joined, and that is said
		"two dispatches, one name": {shcmdCommitLive{Table: shcmdCommitTable("ann | dev | a.md | t | in-flight"), Open: []string{"toolu_1", "toolu_2"}, Spawns: []record.SpawnRow{spawn("toolu_1", "ann"), spawn("toolu_2", "ann")}},
			[]string{"while 3 dispatched", "may be counted twice", "--row-status ann "}, []string{"--row-replace"}},
		"two rows, one name": {shcmdCommitLive{Table: shcmdCommitTable("ann | dev | a.md | t | in-flight", "ann | dev | b.md | t | in-flight"), Open: []string{"toolu_1"}, Spawns: []record.SpawnRow{spawn("toolu_1", "ann")}},
			[]string{"while 3 dispatched", "may be counted twice"}, []string{"--row-replace"}},
		// text of a row, a ledger or a meta file that would end a line is quoted
		"a row that ends a line": {shcmdCommitLive{Table: shcmdCommitTable("d\u2028x | dev | a.md | t | in-flight", "e\ty | dev | a.md | t | in-flight")},
			[]string{"\n  - \"d\\u2028x | dev | a.md | t\" (In-Flight row", "\n  - e\ty | dev | a.md | t (In-Flight row", "\n  - `\"d\\u2028x\"`: `", "\n  - `e`: `"}, []string{"\u2028"}},
		"a dispatch that ends a line": {shcmdCommitLive{Table: shcmdCommitTable(), Open: []string{"t\u2028"}, Spawns: []record.SpawnRow{{ToolUseID: "t\u2028", Name: "a\u2028n", Role: "d\u2028v"}}},
			[]string{"\n  - `\"t\\u2028\"` -- \"a\\u2028n\" | \"d\\u2028v\" (dispatched", "\n  - `\"t\\u2028\"`: `"}, []string{"\u2028"}},
		"a joined row that ends a line": {shcmdCommitLive{Table: shcmdCommitTable("a\u2028n | dev | a.md | t | in-flight"), Open: []string{"toolu_1"}, Spawns: []record.SpawnRow{spawn("toolu_1", "a\u2028n")}},
			[]string{"its In-Flight row `\"a\\u2028n\"` reads in-flight"}, []string{"\u2028"}},
		"a delivered row that ends a line": {shcmdCommitLive{Table: shcmdCommitTable("a\u2028n | dev | a.md | t | stopped"), Open: []string{"toolu_1"}, Spawns: []record.SpawnRow{spawn("toolu_1", "a\u2028n")}},
			[]string{"its In-Flight row `\"a\\u2028n\"` does not carry"}, []string{"\u2028"}},
		// the caller is not one of the others
		"the caller's row by agent id":    {live: shcmdCommitLive{Table: shcmdCommitTable("`a1` x | dev | a.md | t | in-flight"), Caller: "a1"}},
		"the caller's row by dispatch id": {live: shcmdCommitLive{Table: shcmdCommitTable("ann toolu_1 | dev | a.md | t | in-flight"), Caller: "a1", CallerID: "toolu_1"}},
		"the caller's dispatch":           {live: shcmdCommitLive{Table: shcmdCommitTable(), Open: []string{"toolu_1"}, Caller: "a1", CallerID: "toolu_1"}},
		"another teammate beside the caller": {shcmdCommitLive{Table: shcmdCommitTable("a1 | dev | a.md | t | in-flight", "a12 | dev | b.md | t | in-flight"), Caller: "a1"},
			[]string{"while 1 other dispatched", "a12 | dev", "Do not retry this commit and do not wait", "name every file you left uncommitted"}, []string{"Defer the commit", "snapshot update", "a1 | dev"}},
		"not known, for the lead":     {shcmdCommitLive{Table: shcmdCommitTable(), Unknown: "the file f is damaged"}, []string{"cannot be told", "the file f is damaged", "What clears the reading"}, []string{"0 dispatched"}},
		"not known, for a teammate":   {shcmdCommitLive{Table: shcmdCommitTable(), Unknown: "the file f is damaged", Caller: "a1"}, []string{"the file f is damaged", "Do not retry"}, []string{"What clears"}},
		"a command that was not read": {shcmdCommitLive{Table: shcmdCommitTable("d | dev | a.md | t | in-flight"), Unread: true}, []string{"may hold a git commit", "calls of their own"}, []string{"this git commit targets"}},
	} {
		got := shcmdCommitReason(c.live)
		if (got == "") != (len(c.want) == 0) {
			t.Errorf("%s: %q", name, got)
		}
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: no %q in\n%s", name, w, got)
			}
		}
		for _, n := range c.not {
			if strings.Contains(got, n) {
				t.Errorf("%s: %q is in\n%s", name, n, got)
			}
		}
	}
}

// The session's kind and the push exemption are read by the steering unit's functions: the commit guard's
// files spell neither, and call the one live reading and the one session reading.
func TestShcmdCommitDeclaresNoSecondReading(t *testing.T) {
	var all strings.Builder
	for _, f := range []string{"shcmd_commit.go", "shcmd_commit_decide.go", "shcmd_commit_text_decide.go"} {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		all.Write(data)
	}
	src := all.String()
	for _, s := range []string{"command-name", "command-message", steer.SkillUpdater, `"skill"`, "invoked_skills", "push\\", "git push", "tool-use-id", "task" + "-notification", "MustCompile(`^"} {
		if strings.Contains(src, s) {
			t.Errorf("the commit guard spells %q", s)
		}
	}
	for _, s := range []string{"record.InflightLive(", "record.InflightRead(", "steer.SessionKind("} {
		if strings.Count(src, s) != 1 {
			t.Errorf("%s is called %d times", s, strings.Count(src, s))
		}
	}
	if n := len(regexp.MustCompile(`regexp\.`).FindAllString(src, -1)); n != 1 {
		t.Errorf("%d patterns, want the dispatch id's alone", n)
	}
}

// A text of quotes and command parts that never close is scanned inside a bound of steps set by its length,
// said to be not read whole, and a commit in it is then one the guard could not place. A text that closes
// what it opens, as deep, is read whole.
func TestShcmdCommitScanIsBounded(t *testing.T) {
	basetest.Beside(t)
	env := func(string) string { return "" }
	open := strings.Repeat(`"$(`, 2000)
	sc := newShcmdCommitScan(open)
	if end := sc.quote(0); end != -1 || !sc.over || sc.steps > 32*len(open)+1025 {
		t.Errorf("never closed: end %d, over %v, %d steps for %d bytes", end, sc.over, sc.steps, len(open))
	}
	if sc.skip(1) != len(open) {
		t.Error("a part of a text not scanned whole does not run to its end")
	}
	if calls := shcmdCommitCalls(open, env); len(calls) != 0 {
		t.Errorf("no commit is spelled, and %d were found", len(calls))
	}
	calls := shcmdCommitCalls(open+"git commit", env)
	if len(calls) == 0 || !calls[len(calls)-1].Unread {
		t.Errorf("a commit in a text not read whole: %+v", calls)
	}
	closed := strings.Repeat(`"$(`, 2000) + "x" + strings.Repeat(`)"`, 2000)
	sc = newShcmdCommitScan(closed)
	if end := sc.quote(0); end != len(closed) || sc.over || sc.steps > 4*len(closed) {
		t.Errorf("closed: end %d of %d, over %v, %d steps", end, len(closed), sc.over, sc.steps)
	}
	for i := 0; i < len(closed); i++ {
		if closed[i] == '"' && i < 6000 {
			sc.quote(i)
		}
	}
	if sc.over || sc.steps > 4*len(closed) {
		t.Errorf("each start asked again: over %v, %d steps", sc.over, sc.steps)
	}
}

// The places of many commits behind many uncertain changes of directory are worked out inside a bound: past it
// the text is said to be not read whole, and the commits behind are ones the guard could not place.
func TestShcmdCommitPlacesAreBounded(t *testing.T) {
	line := strings.Repeat("cd a||", 60) + strings.Repeat("git commit;", 4000)
	r := &shcmdCommitReader{env: func(string) string { return "" }, left: 8*len(line) + 1<<16}
	r.read(line, nil, nil, 0)
	if !r.unread || r.spent > shcmdCommitSpend+shcmdCommitMost*shcmdCommitMost || len(r.calls) != 4000 || !r.calls[len(r.calls)-1].Unread {
		t.Errorf("unread %v, %d spent, %d calls", r.unread, r.spent, len(r.calls))
	}
	few := strings.Repeat("cd a||", 5) + strings.Repeat("git commit;", 50)
	r = &shcmdCommitReader{env: func(string) string { return "" }, left: 8*len(few) + 1<<16}
	r.read(few, nil, nil, 0)
	if r.unread || len(r.calls) != 50 || r.calls[49].Unread {
		t.Errorf("a line inside the bound: unread %v, %d spent, %d calls", r.unread, r.spent, len(r.calls))
	}
}

// A variable with many values, gone to by many uncertain changes of directory or named by many -C, is placed
// inside the same bound: the work is counted in places times readings, and past it the commit is not placed.
func TestShcmdCommitReadingsAreBounded(t *testing.T) {
	var names strings.Builder
	for i := 0; i < 64; i++ {
		names.WriteString("T=d" + strconv.Itoa(i) + ";")
	}
	for name, line := range map[string]string{
		"moves":    names.String() + strings.Repeat("cd $T||", 60) + strings.Repeat("git commit;", 17),
		"options":  names.String() + strings.Repeat("git -C $T -C $T commit;", 100),
		"wrappers": "env " + strings.Repeat("--chdir=a ", 3001) + "git commit",
	} {
		r := &shcmdCommitReader{env: func(string) string { return "" }, left: 8*len(line) + 1<<16}
		r.read(line, nil, nil, 0)
		if !r.unread || r.spent > shcmdCommitSpend+shcmdCommitMost*shcmdCommitMost || len(r.calls) == 0 || !r.calls[len(r.calls)-1].Unread {
			t.Errorf("%s: unread %v, %d spent, %d calls", name, r.unread, r.spent, len(r.calls))
		}
	}
}

// Each text read inside another is charged with the variables handed down to it, so many of them under many
// bindings end the reading inside its bound.
func TestShcmdCommitInnerReadingsAreBounded(t *testing.T) {
	line := func(vars, texts int) string {
		var b strings.Builder
		for i := 0; i < vars; i++ {
			b.WriteString("a" + strconv.Itoa(i) + "=1;")
		}
		return b.String() + strings.Repeat("$a c;", texts)
	}
	big := line(1500, 2500)
	r := &shcmdCommitReader{env: func(string) string { return "" }, left: 8*len(big) + 1<<16}
	r.read(big, nil, nil, 0)
	if !r.unread {
		t.Errorf("1500 bindings under 2500 inner texts were all read: %d left", r.left)
	}
	small := line(5, 5)
	r = &shcmdCommitReader{env: func(string) string { return "" }, left: 8*len(small) + 1<<16}
	r.read(small, nil, nil, 0)
	if r.unread {
		t.Errorf("a short line was not read whole: %d left", r.left)
	}
}

// Past the bound no directory is built and no variable asked for: one that is not placed stands for them all.
func TestShcmdCommitReadingsEndAtTheBound(t *testing.T) {
	asked := 0
	r := &shcmdCommitReader{env: func(string) string { asked++; return "/x" }, spent: shcmdCommitSpend}
	w := FrameShellWord{Text: "$A", Raw: "$A", Expands: true}
	if got := r.readings(w, nil); !slices.Equal(got, []string{"$A", "/x"}) || asked == 0 {
		t.Errorf("at the bound: %q, %d asked", got, asked)
	}
	asked = 0
	if got := r.readings(w, nil); !slices.Equal(got, []string{shcmdCommitLost}) || asked != 0 {
		t.Errorf("past the bound: %q, %d asked", got, asked)
	}
}

// The directories a cd may name are charged as they are built, however often it stands there.
func TestShcmdCommitReadingsOfACdAreCharged(t *testing.T) {
	line := ""
	for _, c := range "abcd" {
		line += "X=" + strings.Repeat(string(c), 4096) + "; "
	}
	line += strings.Repeat("cd $X$X$X$X; ", 200)
	r := &shcmdCommitReader{env: func(string) string { return "" }, left: 1 << 20}
	r.read(line, nil, nil, 0)
	if r.spent <= shcmdCommitSpend {
		t.Errorf("%d names charged", r.spent)
	}
	if calls := shcmdCommitCalls(line+"git commit", func(string) string { return "" }); len(calls) == 0 || !calls[0].Unread {
		t.Errorf("a commit behind them is placed: %d", len(calls))
	}
	if calls := shcmdCommitCalls(line+"git status", func(string) string { return "" }); len(calls) != 0 {
		t.Errorf("no commit, and %d read", len(calls))
	}
}

// A quoted text among git's options counts as a commit once for a segment, however many there are, and where
// the options end is worked out once: the texts handed on do not grow with the quoted texts.
func TestShcmdCommitGitOptionsAreReadOnce(t *testing.T) {
	for name, c := range map[string]struct {
		command string
		want    int
	}{
		"options":    {"git " + strings.Repeat("-c 'a commit b' ", 5000) + "status", 1},
		"arguments":  {"git log " + strings.Repeat("'a commit b' ", 5000), 0},
		"one option": {"git -c 'a commit b' status", 1},
	} {
		segs := FrameShell(c.command).Segs
		if len(segs) != 1 {
			t.Fatalf("%s: %d segments", name, len(segs))
		}
		texts, _, _ := shcmdCommitTexts(segs[0])
		got := 0
		for _, text := range texts {
			if text.text == "git commit" {
				got++
			}
		}
		if got != c.want || len(texts) != c.want {
			t.Errorf("%s: %d commit texts of %d texts, want %d", name, got, len(texts), c.want)
		}
	}
	text := "git " + strings.Repeat("-c 'a b' ", 3) + "log 'x commit y'"
	if from, to := shcmdCommitGitOptions(text, "git", newShcmdCommitScan(text)); from != 3 || to != strings.Index(text, "log") {
		t.Errorf("the options stand from %d to %d, want 3 to %d", from, to, strings.Index(text, "log"))
	}
}

// Past a bound on the places of one commit, what was left out is said to be not placed, wherever the bound is met.
func TestShcmdCommitLeftOutPlacesAreLost(t *testing.T) {
	var names []string
	var places []shcmdCommitPlace
	for i := 0; i < shcmdCommitMost; i++ {
		names = append(names, "d"+strconv.Itoa(i))
		places = append(places, shcmdCommitPlace{names[i]})
	}
	lost := func(list []shcmdCommitPlace) bool {
		last := list[len(list)-1]
		return len(list) <= shcmdCommitMost && len(last) == 1 && last[0] == shcmdCommitLost
	}
	spent := 0
	if got := shcmdCommitGo([]shcmdCommitPlace{{"a"}, {"b"}}, names, &spent); !lost(got) {
		t.Errorf("gone on from: %d places, the last %q", len(got), got[len(got)-1])
	}
	if got := shcmdCommitGo([]shcmdCommitPlace{{}}, names, &spent); lost(got) || len(got) != shcmdCommitMost {
		t.Errorf("as many as are kept: %d places", len(got))
	}
	if got := shcmdCommitJoin(places, []shcmdCommitPlace{{"more"}}); !lost(got) {
		t.Errorf("joined: %d places, the last %q", len(got), got[len(got)-1])
	}
	if got := shcmdCommitFill([]string{"$T"}, "$T", func(string) []string { return names }); got[len(got)-1] != shcmdCommitLost {
		t.Errorf("put in: %d readings, the last %q", len(got), got[len(got)-1])
	}
}

// The work of placing is counted in names, a place of many names or a long one as its length, and that of an
// inner reading in the values handed down, not in the variables.
func TestShcmdCommitWorkIsCountedByLength(t *testing.T) {
	calls := func(line string) (*shcmdCommitReader, shcmdCommitCall) {
		r := &shcmdCommitReader{env: func(string) string { return "" }, left: 8*len(line) + 1<<16}
		r.read(line, nil, nil, 0)
		if len(r.calls) == 0 {
			return r, shcmdCommitCall{}
		}
		return r, r.calls[len(r.calls)-1]
	}
	if r, last := calls("git " + strings.Repeat("-C aaaa ", 3000) + "commit"); !last.Unread {
		t.Errorf("3000 options, one behind another: %d spent", r.spent)
	}
	if r, last := calls("cd " + strings.Repeat("a", 60000) + ";" + strings.Repeat("git commit;", 500)); !last.Unread {
		t.Errorf("a name of 60000 bytes under 500 commits: %d spent", r.spent)
	}
	if r, last := calls(strings.Repeat("cd a;", 20) + strings.Repeat("git commit;", 20)); last.Unread || len(r.calls) != 20 {
		t.Errorf("a line inside the bound: %d spent, %d calls", r.spent, len(r.calls))
	}
	if r, _ := calls(strings.Repeat("A=1;", 3000) + strings.Repeat("$a c;", 2500)); !r.unread {
		t.Errorf("3000 values of one variable under 2500 inner texts were all read: %d left", r.left)
	}
}

// Segments that are not those of the text, though as many, stand nowhere known.
func TestShcmdCommitSpotsOfAnotherText(t *testing.T) {
	text := "cd a; git commit"
	for other, known := range map[string]bool{text: true, "cd b; git commit": false, "cd a && git commit": false} {
		for i, spot := range shcmdCommitSpots(text, FrameShell(other).Segs) {
			if (spot != shcmdCommitUnknown) != known {
				t.Errorf("segment %d of %q in %q: %+v", i, other, text, spot)
			}
		}
	}
}

// A program written with a command inside its word stands at its own name, not at that of the command inside.
func TestShcmdCommitSpotOfAWordWithTwoNames(t *testing.T) {
	text := "$(cd a; pwd)/git commit"
	segs := FrameShell(text).Segs
	spots := shcmdCommitSpots(text, segs)
	seen := false
	for i, s := range segs {
		if len(s.Words) > 0 && s.Words[0].Raw == "$(cd a; pwd)/git" {
			seen = true
			if want := strings.Index(text, "git") + len("git") - 1; spots[i].at != want {
				t.Errorf("the program stands at %d, want %d", spots[i].at, want)
			}
		}
	}
	if !seen {
		t.Errorf("no segment of %q has the whole word: %+v", text, segs)
	}
}

// The operator in front is read past keywords, blanks and line ends; a start that is not known is behind an or.
func TestShcmdCommitFront(t *testing.T) {
	for _, c := range []struct {
		before, operator string
		own              bool
	}{
		{"a & ", "&", false},
		{"a & { ", "&", false},
		{"a &\n{ ! ", "&", true},
		{"a || {\n", "||", true},
		{"a & b ", "", false},
		{"a; ", "", false},
	} {
		if operator, own := shcmdCommitFront(c.before+"cd x", len(c.before)); operator != c.operator || own != c.own {
			t.Errorf("behind %q: %q, %v", c.before, operator, own)
		}
	}
	if operator, own := shcmdCommitFront("a; cd x", -1); operator != "||" || own {
		t.Errorf("no known start: %q, %v", operator, own)
	}
}
