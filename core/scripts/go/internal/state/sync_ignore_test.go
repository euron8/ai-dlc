package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	syncTestBegin = "# >>> made-up transient state (generated; do not edit)"
	syncTestEnd   = "# <<< made-up transient state"
	// A made-up declaration: two paths kept out of git, one tracked, one pattern outside the state directory.
	syncTestStatePaths = `{
  "root": "zz-state",
  "block_begin": "` + syncTestBegin + `",
  "block_end": "` + syncTestEnd + `",
  "paths": [
    {"name": "scratch", "transient": true, "producer": "core/scripts/x", "ignore": "zz-state/scratch/", "reason": "per-run"},
    {"name": "kept", "transient": false, "producer": "core/scripts/x", "reason": "committed"},
    {"name": "logs", "transient": true, "producer": "core/scripts/y", "ignore": "zz-state/logs/*.log", "reason": "per-run"}
  ],
  "out_of_root": [
    {"pattern": ".claude/worktrees/", "reason": "the harness"}
  ]
}
`
	syncTestBlock = syncTestBegin + "\nzz-state/scratch/\nzz-state/logs/*.log\n.claude/worktrees/\n" + syncTestEnd + "\n"
)

// syncTestStateSchema puts the made-up declaration where the World's layout keeps it.
func syncTestStateSchema(t *testing.T, w base.World, content string) string {
	t.Helper()
	rel, ok := base.InLayout(w.Layout, "core/schemas/pipeline-state-paths.json")
	if !ok {
		t.Fatal("the declaration has no path in this layout")
	}
	syncTestPut(t, w, rel, content)
	return rel
}

// Must-nots 12-15, on the cut and splice: what each .gitignore is judged and what a write makes of it.
func TestSyncIgnoreJudge(t *testing.T) {
	want := syncTestBlock
	lines, err := syncIgnoreBlock(syncTestBegin, syncTestEnd, []string{"zz-state/scratch/", "zz-state/logs/*.log", ".claude/worktrees/"})
	if got := strings.Join(lines, "\n") + "\n"; err != nil || got != want {
		t.Fatalf("the block: %q, %v", got, err)
	}
	old := syncTestBegin + "\nzz-state/old/\n" + syncTestEnd + "\n"
	for _, c := range []struct {
		label, in string
		state     syncIgnoreState
		next      string
	}{
		{"no file", "", syncIgnoreMissing, want},
		{"no block", "node_modules/\n", syncIgnoreMissing, "node_modules/\n\n" + want},
		{"no block, no final line feed", "node_modules/\n*.tmp", syncIgnoreMissing, "node_modules/\n*.tmp\n\n" + want},
		{"current, alone", want, syncIgnoreCurrent, want},
		{"current, mid-file with rules after", "a\n" + want + "b\n", syncIgnoreCurrent, "a\n" + want + "b\n"},
		{"current, a last rule with no line feed after it", "a\n" + want + "b", syncIgnoreCurrent, "a\n" + want + "b"},
		{"stale", "a\n" + old + "b\n", syncIgnoreStale, "a\n" + want + "b\n"},
		{"stale, rules after with no final line feed", old + "b", syncIgnoreStale, want + "b"},
		{"two blocks", "a\n" + want + "b\n" + want + "c\n", syncIgnoreStale, "a\n" + want + "b\nc\n"},
		{"two blocks, the second stale", want + old, syncIgnoreStale, want},
		{"begin without end", "a\n" + syncTestBegin + "\nmine\n", syncIgnoreOpen, ""},
		{"a block, then a begin without end", want + syncTestBegin + "\nmine\n", syncIgnoreOpen, ""},
		{"a begin inside an open block", syncTestBegin + "\nmine2\n" + want, syncIgnoreOpen, ""},
		{"a current block, then a begin inside an open block", want + syncTestBegin + "\nmine2\n" + want, syncIgnoreOpen, ""},
		{"stray end", "a\n" + syncTestEnd + "\nb\n", syncIgnoreMissing, "a\n" + syncTestEnd + "\nb\n\n" + want},
		{"markers ending CR LF are no markers", strings.ReplaceAll(want, "\n", "\r\n"), syncIgnoreMissing, strings.ReplaceAll(want, "\n", "\r\n") + "\n" + want},
		{"a marker inside a longer line is no marker", syncTestBegin + " \nx" + syncTestEnd + "\n", syncIgnoreMissing, syncTestBegin + " \nx" + syncTestEnd + "\n\n" + want},
		{"an end marker with no line feed closes its block", syncTestBegin + "\nzz-state/old/\n" + syncTestEnd, syncIgnoreStale, want},
	} {
		state, next := syncIgnoreJudge(c.in, lines)
		if state != c.state || next != c.next {
			t.Errorf("%s: state %d next %q, want state %d next %q", c.label, state, next, c.state, c.next)
		}
		if c.state == syncIgnoreOpen {
			continue
		}
		// A second write changes nothing, and leaves one block.
		again, same := syncIgnoreJudge(next, lines)
		if again != syncIgnoreCurrent || same != next || strings.Count(next, syncTestBegin+"\n") != 1 {
			t.Errorf("%s: the written file is judged %d, or a second write changes it", c.label, again)
		}
	}
	for _, bad := range [][3]string{{"", syncTestEnd, "x"}, {syncTestBegin, "", "x"}, {syncTestBegin, syncTestEnd, ""}, {"a\nb", syncTestEnd, "x"}, {syncTestBegin, syncTestBegin, "x"}} {
		var pats []string
		if bad[2] != "" {
			pats = []string{bad[2]}
		}
		if got, err := syncIgnoreBlock(bad[0], bad[1], pats); err == nil {
			t.Errorf("a block was rendered from %q: %q", bad, got)
		}
	}
}

// The bytes recorded once by hand for this declaration: a project with no .gitignore, and one whose last
// line has no line feed.
func TestSyncIgnoreRecorded(t *testing.T) {
	syncTestWorlds(t, func(t *testing.T, w base.World, c *basetest.Control) {
		syncTestStateSchema(t, w, syncTestStatePaths)
		syncTestWant(t, "check, no file", SyncIgnore(w, []string{"--check"}), 1, "", "sync-ignore-missing")
		if syncTestExists(w, ".gitignore") {
			t.Fatal("the check made the file")
		}
		syncTestWant(t, "write", SyncIgnore(w, nil), 0, "", "")
		got := syncTestMust(t, w, ".gitignore")
		if len(got) != 142 || syncTestSum(got) != "b81538dc9e4e03e53ae7906f7d2c97f12f3261e3e6b3e4dc05aa40fdab1afe61" {
			t.Errorf("no file: wrote %q", got)
		}
		syncTestPut(t, w, ".gitignore", "node_modules/\n*.tmp")
		syncTestWant(t, "check, no block", SyncIgnore(w, []string{"--check"}), 1, "", "sync-ignore-missing")
		syncTestWant(t, "write", SyncIgnore(w, nil), 0, "", "")
		got = syncTestMust(t, w, ".gitignore")
		if len(got) != 163 || syncTestSum(got) != "3af17ada7c5510da1c75f0ca00a3299c26d0e7d18d5d515e41f4460d304254c9" {
			t.Errorf("no final line feed: wrote %q", got)
		}
		// Check after write passes; a second write leaves the bytes and the file's time alone.
		syncTestWant(t, "check after write", SyncIgnore(w, []string{"--check"}), 0, "", "")
		p := filepath.Join(w.Root, ".gitignore")
		old := syncTestTime(t, p)
		syncTestWant(t, "second write", SyncIgnore(w, nil), 0, "", "")
		if syncTestMust(t, w, ".gitignore") != got || !syncTestTime(t, p).Equal(old) {
			t.Error("a second write changed the file")
		}
		// Stale, then written back; the consumer's lines stay.
		syncTestPut(t, w, ".gitignore", strings.Replace(got, "zz-state/scratch/\n", "zz-state/other/\n", 1)+"mine\n")
		syncTestWant(t, "check, stale", SyncIgnore(w, []string{"--check"}), 1, "", "sync-ignore-stale")
		syncTestWant(t, "write", SyncIgnore(w, nil), 0, "", "")
		if syncTestMust(t, w, ".gitignore") != got+"mine\n" {
			t.Errorf("stale: wrote %q", syncTestMust(t, w, ".gitignore"))
		}
		for _, args := range [][]string{{"--check", "--check"}, {"--root", "."}, {"x"}, {"--chec"}} {
			if r := SyncIgnore(w, args); r.Exit != 2 {
				t.Errorf("%v: exit %d, want 2", args, r.Exit)
			}
		}
	})
}

// Must-not 13: a begin marker with no end. The check is red, the write refuses, the file keeps every byte.
func TestSyncIgnoreOpenBlock(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	syncTestStateSchema(t, w, syncTestStatePaths)
	open := "a\n" + syncTestBegin + "\nmine/\nalso-mine/"
	syncTestPut(t, w, ".gitignore", open)
	syncTestWant(t, "check", SyncIgnore(w, []string{"--check"}), 1, "", "sync-ignore-stale")
	syncTestWant(t, "write", SyncIgnore(w, nil), 2, "", "")
	if syncTestMust(t, w, ".gitignore") != open {
		t.Error("the file changed")
	}
	// A .gitignore that is a link is written where it leads, and stays a link.
	w, _ = basetest.World(t, basetest.Installed())
	syncTestStateSchema(t, w, syncTestStatePaths)
	syncTestPut(t, w, "shared/ignore", "mine\n")
	if err := os.Symlink("shared/ignore", filepath.Join(w.Root, ".gitignore")); err != nil {
		t.Fatal(err)
	}
	syncTestWant(t, "write through a link", SyncIgnore(w, nil), 0, "", "")
	if st, err := os.Lstat(filepath.Join(w.Root, ".gitignore")); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link was replaced (%v)", err)
	}
	if got := syncTestMust(t, w, "shared/ignore"); got != "mine\n\n"+syncTestBlock {
		t.Errorf("through the link: %q", got)
	}
	// A directory at the name is neither read as empty nor written into.
	w, _ = basetest.World(t, basetest.Installed())
	syncTestStateSchema(t, w, syncTestStatePaths)
	if err := os.Mkdir(filepath.Join(w.Root, ".gitignore"), 0o755); err != nil {
		t.Fatal(err)
	}
	syncTestWant(t, "a directory, check", SyncIgnore(w, []string{"--check"}), 2, "", "")
	syncTestWant(t, "a directory, write", SyncIgnore(w, nil), 2, "", "")
}

// Must-not 16: a declaration that is not there or cannot render a block leads to no write and no pass.
func TestSyncIgnoreDeclaration(t *testing.T) {
	edit := func(old, new string) string {
		if !strings.Contains(syncTestStatePaths, old) {
			t.Fatalf("the declaration does not hold %q", old)
		}
		return strings.Replace(syncTestStatePaths, old, new, 1)
	}
	syncTestWorlds(t, func(t *testing.T, w base.World, c *basetest.Control) {
		for label, content := range map[string]string{
			"absent":                "",
			"not JSON":              "{",
			"empty begin marker":    edit(syncTestBegin, ""),
			"empty end marker":      edit(syncTestEnd, ""),
			"no transient pattern":  edit(`"transient": true, "producer": "core/scripts/x", "ignore": "zz-state/scratch/"`, `"transient": false, "producer": "core/scripts/x"`),
			"a marker of two lines": edit(syncTestEnd, `a\nb`),
		} {
			rel := syncTestStateSchema(t, w, content)
			if label == "absent" {
				os.Remove(filepath.Join(w.Root, rel))
			}
			if label == "no transient pattern" {
				content = strings.Replace(content, `"transient": true, "producer": "core/scripts/y", "ignore": "zz-state/logs/*.log"`, `"transient": false, "producer": "core/scripts/y"`, 1)
				syncTestPut(t, w, rel, content)
			}
			syncTestPut(t, w, ".gitignore", "mine\n")
			for _, args := range [][]string{nil, {"--check"}} {
				if r := SyncIgnore(w, args); r.Exit != 2 || r.Status != "" {
					t.Errorf("%s %v: exit %d status %q, want 2", label, args, r.Exit, r.Status)
				}
			}
			if syncTestMust(t, w, ".gitignore") != "mine\n" {
				t.Errorf("%s: the file changed", label)
			}
		}
		// The declaration of the other layout is not this tree's.
		other := base.Distribution
		if w.Layout == base.Distribution {
			other = base.Installed
		}
		rel := syncTestStateSchema(t, w, syncTestStatePaths)
		os.Remove(filepath.Join(w.Root, rel))
		if orel, ok := base.InLayout(other, "core/schemas/pipeline-state-paths.json"); ok {
			syncTestPut(t, w, orel, syncTestStatePaths)
		}
		syncTestWant(t, "only the other layout's path", SyncIgnore(w, nil), 2, "", "")
	})
}

// Must-not 17: a tracked path under a pattern is named after a write and stays tracked; nothing is staged.
// Outside a repository nothing is said. Must-not 31: the root is the World's, with no layout marker in it.
func TestSyncIgnoreTracked(t *testing.T) {
	w, c := basetest.WorldToChange(t, basetest.OnlyThisTest, basetest.Installed())
	syncTestStateSchema(t, w, syncTestStatePaths)
	syncTestPut(t, w, "zz-state/scratch/a.txt", "a\n")
	syncTestPut(t, w, "zz-state/scratch/b.txt", "b\n")
	syncTestPut(t, w, "zz-state/logs/x.log", "x\n")
	syncTestPut(t, w, "zz-state/kept/k.txt", "k\n")
	if out := base.Git(w, w.Root, "add", "zz-state/scratch", "zz-state/kept"); out.Err != nil || out.Exit != 0 {
		t.Fatalf("git add: %v %s", out.Err, out.Stderr)
	}
	index := func() string {
		out := base.Git(w, w.Root, "ls-files", "-s")
		if out.Err != nil || out.Exit != 0 {
			t.Fatalf("git ls-files: %v", out.Err)
		}
		return string(out.Stdout)
	}
	before := index()
	if strings.Count(before, "\n") != 3 {
		t.Fatalf("the index before: %q", before)
	}
	syncTestWant(t, "write", SyncIgnore(w, nil), 0, "", "")
	if !strings.Contains(c.Stdout(), "zz-state/scratch/(2)") || strings.Contains(c.Stdout(), "zz-state/logs") || strings.Contains(c.Stdout(), "kept") {
		t.Errorf("the tracked paths named:\n%s", c.Stdout())
	}
	if index() != before {
		t.Errorf("the index changed:\n%s", index())
	}
	// The check starts no git and names nothing.
	n := len(c.Stdout())
	syncTestWant(t, "check", SyncIgnore(w, []string{"--check"}), 0, "", "")
	if strings.Contains(c.Stdout()[n:], "TRACKED") {
		t.Error("the check named tracked paths")
	}

	// A bare directory: no repository, no layout marker. The block is written and nothing more is said.
	bare := w
	bare.Root = t.TempDir()
	if real, err := filepath.EvalSymlinks(bare.Root); err == nil {
		bare.Root = real
	}
	bare.Cwd = bare.Root
	syncTestStateSchema(t, bare, syncTestStatePaths)
	n = len(c.Stdout())
	syncTestWant(t, "write outside a repository", SyncIgnore(bare, nil), 0, "", "")
	if got := syncTestMust(t, bare, ".gitignore"); got != syncTestBlock {
		t.Errorf("outside a repository: %q", got)
	}
	if strings.Contains(c.Stdout()[n:], "TRACKED") {
		t.Errorf("outside a repository something was named:\n%s", c.Stdout()[n:])
	}
	if syncTestExists(w, ".gitignore") && syncTestMust(t, w, ".gitignore") != syncTestBlock {
		t.Error("the write for another root changed this one")
	}
}

// Must-not 13: a begin line inside an open block leaves that block open, whatever closes after it.
func TestSyncIgnoreBeginInsideOpenBlock(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	syncTestStateSchema(t, w, syncTestStatePaths)
	text := syncTestBegin + "\nmine2\n" + syncTestBlock
	syncTestPut(t, w, ".gitignore", text)
	syncTestWant(t, "check", SyncIgnore(w, []string{"--check"}), 1, "", "sync-ignore-stale")
	syncTestWant(t, "write", SyncIgnore(w, nil), 2, "", "")
	if got := syncTestMust(t, w, ".gitignore"); got != text {
		t.Errorf("the file changed: %q", got)
	}
}

// Must-not 16: a key of the declaration in another letter case is not that key. The declaration is not read,
// nothing is written and nothing passes. A key that is none of its keys changes nothing.
func TestSyncIgnoreKeyCase(t *testing.T) {
	for _, c := range []struct {
		old, new string
		exit     int
	}{
		{`"block_begin"`, `"BLOCK_BEGIN"`, 2},
		{`"block_end"`, `"Block_end"`, 2},
		{`"transient"`, `"Transient"`, 2},
		{`"ignore"`, `"IGNORE"`, 2},
		{`"paths"`, `"PATHS"`, 2},
		{`"out_of_root"`, `"Out_Of_Root"`, 2},
		{`"pattern"`, `"Pattern"`, 2},
		{`"transient"`, `"tran\u017fient"`, 2},
		{`"transient"`, `"tranſient"`, 2},
		// U+212A stands for a k, so this one folds to block_begin and is refused like the others.
		{`"block_begin"`, `"bloc\u212a_begin"`, 2},
		{`"block_begin"`, `"$comment": "n", "description": "n", "Description": "n", "block_begin"`, 0},
		{`"name": "scratch"`, `"$comment": "n", "description": "n", "name": "scratch"`, 0},
		{`"pattern"`, `"$comment": "n", "description": "n", "pattern"`, 0},
	} {
		w, stderr := basetest.World(t, basetest.Installed())
		content := strings.Replace(syncTestStatePaths, c.old, c.new, 1)
		if content == syncTestStatePaths {
			t.Fatalf("the declaration does not hold %s", c.old)
		}
		syncTestStateSchema(t, w, content)
		syncTestPut(t, w, ".gitignore", "mine\n")
		want := "mine\n"
		checkExit := c.exit
		if c.exit == 0 {
			want, checkExit = "mine\n\n"+syncTestBlock, 1 // no block yet
		}
		if r := SyncIgnore(w, []string{"--check"}); r.Exit != checkExit || r.Status != "" {
			t.Errorf("%s, check: exit %d status %q, want %d", c.new, r.Exit, r.Status, checkExit)
		}
		if syncTestMust(t, w, ".gitignore") != "mine\n" {
			t.Errorf("%s: the check changed the file", c.new)
		}
		if r := SyncIgnore(w, nil); r.Exit != c.exit || r.Status != "" {
			t.Errorf("%s, write: exit %d status %q, want %d", c.new, r.Exit, r.Status, c.exit)
		}
		if got := syncTestMust(t, w, ".gitignore"); got != want {
			t.Errorf("%s: the file is %q, want %q", c.new, got, want)
		}
		if c.exit == 2 && !strings.Contains(stderr.Stderr(), "in another letter case") {
			t.Errorf("%s: the refusal does not say why:\n%s", c.new, stderr.Stderr())
		}
	}

	for in, want := range map[string]string{
		"BLOCK_BEGIN": "block_begin", "Out_Of_Root": "out_of_root", "tran\u017fient": "transient", "bloc\u212a_begin": "block_begin",
		"paths": "paths", "$comment": "$comment", "É": "É", "ｐaths": "ｐaths", "@[`{": "@[`{", "": "",
	} {
		if got := syncIgnoreFold(in); got != want {
			t.Errorf("fold %q: %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		`{"paths":[{"name":"a"}],"root":"r"}`:        "",
		`{"description":1,"$comment":{"x":2}}`:       "",
		`{"ROOT":"r"}`:                               "ROOT",
		`{"paths":[{"name":"a"},{"Name":"b"}]}`:      "Name",
		`{"paths":[{"ledgers":[{"Producer":"b"}]}]}`: "Producer",
		`{"other":{"deep":[[{"Reason":"b"}]]}}`:      "Reason",
		`{"root":"ROOT"}`:                            "", // a value is no key
		`{"r\u006fot":"r"}`:                          "", // another spelling of the same characters is the key
		`["PATHS"]`:                                  "",
		`"PATHS"`:                                    "",
		`{"path":1,"PATHSX":2,"block-begin":3}`:      "",
		`{"tran\u017fient":true}`:                    "tran\u017fient",
	} {
		v, err := syncJSONParse([]byte(in))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		if got := syncIgnoreMisspelt(v); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}

// Must-not 17: git that cannot list what is tracked is never "nothing is tracked". The block is in place by
// then, and the refusal says so.
func TestSyncIgnoreGitCannotList(t *testing.T) {
	w, c := basetest.WorldToChange(t, basetest.OnlyThisTest, basetest.Installed())
	syncTestStateSchema(t, w, syncTestStatePaths)
	syncTestPut(t, w, "zz-state/scratch/a.txt", "a\n")
	if out := base.Git(w, w.Root, "add", "zz-state/scratch"); out.Err != nil || out.Exit != 0 {
		t.Fatalf("git add: %v %s", out.Err, out.Stderr)
	}
	syncTestPut(t, w, ".git/index", "this is no index\n")
	syncTestWant(t, "write", SyncIgnore(w, nil), 2, "", "")
	if got := syncTestMust(t, w, ".gitignore"); got != syncTestBlock {
		t.Errorf("the block: %q", got)
	}
	if !strings.Contains(c.Stderr(), "the block is in place, but git could not say whether zz-state/scratch/ is still tracked") {
		t.Errorf("the refusal:\n%s", c.Stderr())
	}
}

// A write keeps the file's mode.
func TestSyncIgnoreKeepsMode(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	syncTestStateSchema(t, w, syncTestStatePaths)
	syncTestPut(t, w, ".gitignore", "mine\n")
	syncTestChmod(t, w, ".gitignore", 0o600)
	syncTestWant(t, "write", SyncIgnore(w, nil), 0, "", "")
	if got := syncTestMust(t, w, ".gitignore"); got != "mine\n\n"+syncTestBlock {
		t.Errorf("wrote %q", got)
	}
	if got := syncTestMode(t, w, ".gitignore"); got != 0o600 {
		t.Errorf("the mode is %o, want 600", got)
	}
}

// Must-not 16: a declaration that gives a key twice in one object is not read, whichever value comes last:
// nothing is written and nothing passes. The same key in two objects is the declaration's ordinary shape.
func TestSyncIgnoreKeyTwice(t *testing.T) {
	for _, c := range []struct{ old, new string }{
		{`"block_end"`, `"block_end": null, "block_end"`},
		{`"block_begin"`, `"block_begin": "# other", "block_begin"`},
		{`"ignore"`, `"ignore": null, "ignore"`},
		{`"out_of_root"`, `"out_of_root": [{"name": "n"}], "out_of_root"`},
		{`"transient"`, `"transient": false, "transient"`},
		{`"block_end"`, `"": 1, "": 2, "block_end"`},
		{`"block_end"`, `"": 1, "": 2, "block_end": null, "block_end"`},
	} {
		w, stderr := basetest.World(t, basetest.Installed())
		content := strings.Replace(syncTestStatePaths, c.old, c.new, 1)
		if content == syncTestStatePaths {
			t.Fatalf("the declaration does not hold %s", c.old)
		}
		syncTestStateSchema(t, w, content)
		syncTestPut(t, w, ".gitignore", "mine\n\n"+syncTestBlock)
		for _, args := range [][]string{{"--check"}, nil} {
			if r := SyncIgnore(w, args); r.Exit != 2 || r.Status != "" {
				t.Errorf("%s %v: exit %d status %q, want 2", c.new, args, r.Exit, r.Status)
			}
		}
		if got := syncTestMust(t, w, ".gitignore"); got != "mine\n\n"+syncTestBlock {
			t.Errorf("%s: the file was changed: %q", c.new, got)
		}
		if !strings.Contains(stderr.Stderr(), "twice in one object") {
			t.Errorf("%s: the refusal does not say why:\n%s", c.new, stderr.Stderr())
		}
	}
	w, _ := basetest.World(t, basetest.Installed())
	syncTestStateSchema(t, w, syncTestStatePaths)
	syncTestPut(t, w, ".gitignore", "mine\n\n"+syncTestBlock)
	if r := SyncIgnore(w, []string{"--check"}); r.Exit != 0 {
		t.Errorf("the declaration as it is, over its own block: exit %d, want 0", r.Exit)
	}
	type answer struct {
		key   string
		twice bool
	}
	for in, want := range map[string]answer{
		`{"a":1,"b":{"a":2},"c":[{"a":3},{"a":4}]}`: {"", false},
		`{"a":1,"a":1}`:                 {"a", true},
		`{"b":{"k":1,"x":2,"k":null}}`:  {"k", true},
		`{"c":[[{"d":{"e":1,"e":2}}]]}`: {"e", true},
		`[{"a":1},{"a":1}]`:             {"", false},
		`{"":1,"":2}`:                   {"", true}, // the empty key is a key
		`{"":1,"b":{"":2}}`:             {"", false},
		`{"x":{"":1,"":2},"k":1}`:       {"", true},
	} {
		v, err := syncJSONParse([]byte(in))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		got, twice := syncIgnoreRepeated(v)
		if got != want.key || twice != want.twice {
			t.Errorf("%s: %q %v, want %q %v", in, got, twice, want.key, want.twice)
		}
	}
}

// A removal takes out every closed block by its marker lines, whatever stands between them, and keeps every other byte.
// Where what is ours cannot be told, the file stays.
func TestSyncIgnoreRemove(t *testing.T) {
	block, open := syncTestBegin+"\nours/\n"+syncTestEnd+"\n", syncTestBegin+"\nours/\n"
	for label, c := range map[string]struct {
		text, want string // want "": the file stays, and the answer is exit 1
		out        string
	}{
		"a block":                         {"a/\n" + block + "b/\n", "a/\nb/\n", "removed=yes\n"},
		"two blocks and a stray end line": {block + "a/\n" + block + syncTestEnd + "\nb/\n", "a/\n" + syncTestEnd + "\nb/\n", "removed=yes\n"},
		"a last line with no line feed":   {block + "a/", "a/", "removed=yes\n"},
		"a block with no last line feed":  {"a/\n" + strings.TrimSuffix(block, "\n"), "a/\n", "removed=yes\n"},
		"a pattern of ours outside":       {"ours/\n" + block, "ours/\n", "removed=yes\n"},
		"no block":                        {"a/\nours/\n", "a/\nours/\n", "removed=no\n"},
		"no block, and a NUL":             {"a\x00b/\n", "a\x00b/\n", "removed=no\n"},
		"an end line alone":               {syncTestEnd + "\na/\n", syncTestEnd + "\na/\n", "removed=no\n"},
		"a marker with a blank behind it": {syncTestBegin + " \na/\n", syncTestBegin + " \na/\n", "removed=no\n"},
		"a block that no line closes":     {"a/\n" + open + "b/\n", "", ""},
		"a begin line inside a block":     {"a/\n" + open + "b/\n" + block + "c/\n", "", ""},
		"a second block left open":        {block + "a/\n" + open + "b/", "", ""},
		"a NUL beside a block":            {"a\x00b/\n" + block, "", ""},
	} {
		t.Run(label, func(t *testing.T) {
			w, c2 := basetest.World(t, basetest.Installed())
			syncTestStateSchema(t, w, syncTestStatePaths)
			syncTestPut(t, w, ".gitignore", c.text)
			exit, rules, want := 0, "", c.want
			if want == "" {
				exit, rules, want = 1, "sync-ignore-stale", c.text
			}
			r := SyncIgnore(w, []string{"--remove"})
			syncTestWant(t, "remove", r, exit, "", rules)
			if got := syncTestMust(t, w, ".gitignore"); got != want {
				t.Errorf("the file reads %q, want %q", got, want)
			}
			if c2.Stdout() != c.out {
				t.Errorf("it says %q, want %q", c2.Stdout(), c.out)
			}
			if exit == 1 && !(strings.Contains(r.Findings[0].Text, syncTestBegin) && strings.Contains(r.Findings[0].Text, syncTestEnd)) {
				t.Errorf("the lines to delete by hand are not named: %s", r.Findings[0].Text)
			}
		})
	}
}

// A file that is a block and nothing else is left empty, and a link and the mode of the file behind it stay.
func TestSyncIgnoreRemoveThroughLink(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	syncTestStateSchema(t, w, syncTestStatePaths)
	syncTestPut(t, w, "shared", syncTestBlock)
	syncTestChmod(t, w, "shared", 0o600)
	syncTestLink(t, w, "shared", ".gitignore")
	syncTestWant(t, "remove", SyncIgnore(w, []string{"--remove"}), 0, "", "")
	if got := syncTestMust(t, w, "shared"); got != "" || !syncTestIsLink(w, ".gitignore") || syncTestMode(t, w, "shared") != 0o600 {
		t.Errorf("the file reads %q, a link %v, mode %o", got, syncTestIsLink(w, ".gitignore"), syncTestMode(t, w, "shared"))
	}
}

// A removal needs the two marker lines of the declaration and no more of it. Without them nothing is cut; without a
// .gitignore the declaration is not asked for.
func TestSyncIgnoreRemoveDeclaration(t *testing.T) {
	marks := `"block_begin": "` + syncTestBegin + `", "block_end": "` + syncTestEnd + `"`
	for label, c := range map[string]struct {
		declaration string
		exit        int
	}{
		"only the markers":           {"{" + marks + "}", 0},
		"another release's":          {"{" + marks + `, "paths": "later", "ROOT": 1}`, 0},
		"none":                       {"", 2},
		"no JSON":                    {"{" + marks, 2},
		"no end line":                {`{"block_begin": "` + syncTestBegin + `"}`, 2},
		"an empty begin line":        {strings.Replace("{"+marks+"}", syncTestBegin, "", 1), 2},
		"a marker of two lines":      {strings.Replace("{"+marks+"}", syncTestEnd, `x\ny`, 1), 2},
		"one line for both":          {strings.Replace("{"+marks+"}", syncTestEnd, syncTestBegin, 1), 2},
		"a marker that is no text":   {`{"block_begin": 1, "block_end": 2}`, 2},
		"the begin line given twice": {`{"block_begin": "x", ` + marks + "}", 2},
	} {
		w, _ := basetest.World(t, basetest.Installed())
		if c.declaration != "" {
			syncTestStateSchema(t, w, c.declaration)
		}
		if r := SyncIgnore(w, []string{"--remove"}); r.Exit != 0 {
			t.Errorf("%s, and no .gitignore: exit %d", label, r.Exit)
		}
		text, want := "a/\n\n"+syncTestBlock, "a/\n\n"
		if c.exit != 0 {
			want = text
		}
		syncTestPut(t, w, ".gitignore", text)
		syncTestWant(t, label, SyncIgnore(w, []string{"--remove"}), c.exit, "", "")
		if got := syncTestMust(t, w, ".gitignore"); got != want {
			t.Errorf("%s: the file reads %q, want %q", label, got, want)
		}
	}
	w, _ := basetest.World(t, basetest.Installed())
	syncTestStateSchema(t, w, syncTestStatePaths)
	syncTestPut(t, w, ".gitignore/x", "")
	syncTestWant(t, "a directory", SyncIgnore(w, []string{"--remove"}), 2, "", "")
	syncTestWant(t, "two forms at once", SyncIgnore(w, []string{"--check", "--remove"}), 2, "", "")
}
