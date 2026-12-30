package release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// save commits everything and returns the commit.
func save(t *testing.T, w base.World) string {
	t.Helper()
	git(t, w, "add", "-A")
	git(t, w, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "x")
	return strings.TrimRight(git(t, w, "rev-parse", "HEAD"), "\n")
}

// scoreRepo is a test tree whose base ref holds the files given.
func scoreRepo(t *testing.T, files map[string]string) (base.World, *basetest.Control) {
	t.Helper()
	w, c, _ := rotWorldToChange(t)
	for rel, text := range files {
		put(t, w, rel, text)
	}
	git(t, w, "update-ref", "refs/remotes/"+backlogPushBase, save(t, w))
	return w, c
}

// scoreRunOf is a run over the live ledger as the tree stands, against the base ref.
func scoreRunOf(t *testing.T, w base.World) *backlogRun {
	t.Helper()
	l, err := backlogLedgerOpen(w, "")
	if err != nil {
		t.Fatal(err)
	}
	common, err := backlogCommonDir(w, l.Top)
	if err != nil {
		t.Fatal(err)
	}
	r := &backlogRun{W: w, L: l, Common: common, Base: backlogPushBase, Limits: backlogPushLimits,
		Head: strings.TrimRight(git(t, w, "rev-parse", "HEAD"), "\n")}
	if r.BaseID, _, err = backlogCommit(w, l.Top, r.Base); err != nil {
		t.Fatal(err)
	}
	if out := backlogGit(w, l.Top, "merge-base", r.Base, "HEAD"); out.Exit == 0 {
		r.MergeBase = strings.TrimRight(string(out.Stdout), "\n")
	}
	return r
}

func sh(line string) string { return "verify: sh " + line }

// classes is the class of every open receipt named in the notes, by label.
func classes(v backlogVerdict) map[string]string {
	out := map[string]string{}
	for _, n := range v.Notes {
		if rest := strings.TrimPrefix(n, "open receipt "); rest != n {
			label, more, _ := strings.Cut(rest, ": ")
			out[label], _, _ = strings.Cut(more, " (")
		}
	}
	return out
}

func rulesOf(v backlogVerdict) string {
	var out []string
	for _, f := range v.Findings {
		label, _, _ := strings.Cut(f.Text, ":")
		if f.Line == 0 {
			label = "whole"
		}
		out = append(out, f.Rule+" "+label)
	}
	return strings.Join(out, ", ")
}

func TestBacklogScoreRulesClasses(t *testing.T) {
	run, broken := "tools/run"+scoreExt, "tools/broken"+scoreExt
	files := map[string]string{
		"src/a.txt":  "alpha\n",
		"src/b.json": "{\"k\": 1}\n",
		run:          "exit 1\n",
		broken:       "helper_nobody_has\n",
	}
	mark := filepath.Join(t.TempDir(), "mark")
	seesaw := filepath.Join(t.TempDir(), "seesaw")
	cases := []struct {
		n, line, class, rules string // rules: with every ceiling at 0
	}{
		{"1", "grep -q 'needle' src/a.txt", backlogScoreProse, "R2"},
		{"2", "grep -qx 'needle' src/a.txt", backlogScoreBound, ""},
		{"3", "grep -q 'alpha' src/a.txt", backlogScorePassing, ""},
		{"4", "bash " + run, backlogScoreScript, ""},
		{"5", "[ \"$(wc -l < src/b.json)\" -gt 1 ] || grep -q 'zzz' src/b.json", backlogScoreFormat, ""},
		{"6", "grep -q needle src/a.txt", backlogScoreUnscorable, "R3"},
		{"7", "grep -q 'needle' src/none.txt", backlogScoreOutside, "R4"},
		{"8", "if true; then", backlogScoreUnscorable, "R3"},
		{"9", "exit 9", backlogScoreOutside, "R4 R7"},
		{"10", "no_such_word_here", backlogScoreOutside, "R4 R7"},
		{"11", "bash " + broken, backlogScoreOutside, "R4"},
		{"12", "[ -e '" + mark + "' ] && exit 1; : > '" + mark + "'; exit 9", backlogScoreUnstable, "R6"},
		{"13", "echo x > src/made.txt; grep -q 'needle' src/made.txt", backlogScoreUnseedable, "R3"},
		{"14", "[ -r src/a.txt ] || exit 9; grep -q 'needle' ../../../outside.txt", backlogScoreUnseedable, "R3"},
		{"15", "kill -TERM $$", backlogScoreOutside, "R4 R7"},
		{"16", "[ -e '" + seesaw + "' ] && exit 0; : > '" + seesaw + "'; grep -q 'needle' src/a.txt", backlogScoreUnstable, "R6"},
		{"17", "read -r x && exit 0; grep -qx 'needle' src/a.txt", backlogScoreBound, ""},
	}
	ledger := pre
	for _, c := range cases {
		ledger += entry(c.n, sh(c.line))
	}
	files[ledgerRel] = ledger
	w, _ := scoreRepo(t, files)
	// Row 14 reads a file that is there, three directories above its checkout and in no tree.
	if err := os.WriteFile(filepath.Join(w.Env("TMPDIR"), "outside.txt"), []byte("other\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := scoreRunOf(t, w)
	r.Limits = backlogLimits{MinEntries: 1}
	v := backlogScoreRules(r)
	if v.Err != nil {
		t.Fatal(v.Err)
	}
	got, found := classes(v), map[string]string{}
	for _, f := range v.Findings {
		label, _, _ := strings.Cut(f.Text, ":")
		found[label] = strings.Trim(found[label]+" "+f.Rule, " ")
		if f.Path != r.L.Path || f.Line < 1 || !strings.HasPrefix(r.L.Doc.Lines[f.Line-1], "## "+label+" ") {
			t.Errorf("a finding that names no heading: %+v", f)
		}
	}
	for _, c := range cases {
		if got["BL-"+c.n] != c.class || found["BL-"+c.n] != c.rules {
			t.Errorf("BL-%s %s: %s [%s], want %s [%s]", c.n, c.line, got["BL-"+c.n], found["BL-"+c.n], c.class, c.rules)
		}
	}
}

func TestBacklogScoreRulesDriverGone(t *testing.T) {
	was, is := "tools/was"+scoreExt, "tools/is"+scoreExt
	never := "tools/never" + scoreExt
	ledger := pre + entry("1", sh("bash "+was)) + entry("2", sh("bash "+never)) + entry("3", sh("bash -e ./"+was)) +
		entry("4", sh("bash "+is)) + entry("5", sh("bash "+is+" && bash "+was))
	w, _ := scoreRepo(t, map[string]string{was: "exit 1\n", is: "exit 0\n", ledgerRel: ledger})
	git(t, w, "rm", "-q", was)
	save(t, w)
	r := scoreRunOf(t, w)
	r.Limits.OutOfPopulation = 9
	v := backlogScoreRules(r)
	if v.Err != nil || rulesOf(v) != "R7 BL-1, R7 BL-3, R7 BL-5" {
		t.Fatalf("%v: %s", v.Err, rulesOf(v))
	}
	want := map[string]string{"BL-1": backlogScoreOutside, "BL-2": backlogScoreOutside, "BL-3": backlogScoreOutside, "BL-4": backlogScoreScript, "BL-5": backlogScoreOutside}
	for l, c := range want {
		if classes(v)[l] != c {
			t.Errorf("%s: %s, want %s", l, classes(v)[l], c)
		}
	}
}

// A script the base gained after this branch left it is missed here, and the base holds it.
func TestBacklogScoreRulesDriverOnTheBaseOnly(t *testing.T) {
	late := "tools/late" + scoreExt
	w, _ := scoreRepo(t, map[string]string{ledgerRel: pre + entry("1", sh("bash "+late)) + entry("2", "verify: manual")})
	start := strings.TrimRight(git(t, w, "rev-parse", "HEAD"), "\n")
	put(t, w, late, "exit 1\n")
	git(t, w, "update-ref", "refs/remotes/"+backlogPushBase, save(t, w))
	git(t, w, "reset", "-q", "--hard", start)
	if v := backlogScoreRules(scoreRunOf(t, w)); v.Err != nil || !strings.Contains(rulesOf(v), "R7 BL-1") {
		t.Fatalf("%v: %s", v.Err, rulesOf(v))
	}
}

func TestBacklogScoreRulesNoReceipt(t *testing.T) {
	for _, c := range []struct{ name, ledger, want string }{
		{"all manual", pre + entry("1", "verify: manual"), ""},
		{"manual and has", pre + entry("1", "verify: manual") + entry("2", "verify: has VERSION \"9\""), ""},
		{"declared empty", "# Backlog\n\n" + BacklogEmptyMarker + "\n", ""},
		{"empty and not declared", "# Backlog\n", "R2 whole"},
		{"every entry closed", pre + entry("1", "verify: manual\n**LANDED (v1.5.0).** ok"), "R2 whole"},
		{"an unknown word", pre + entry("1", "verify: manual") + entry("2", "verify: hand"), "R2 BL-2"},
	} {
		w, _ := scoreRepo(t, map[string]string{ledgerRel: c.ledger})
		if v := backlogScoreRules(scoreRunOf(t, w)); v.Err != nil || rulesOf(v) != c.want {
			t.Errorf("%s: %v %q, want %q", c.name, v.Err, rulesOf(v), c.want)
		}
	}
}

func TestBacklogClosedRules(t *testing.T) {
	const ok, landed = "true", "\n**LANDED (v1.5.0).** ok"
	fail := entry("9", "verify: sh exit 9"+landed)
	was := pre + entry("1", sh(ok)) + entry("2", sh("exit 1")) + entry("3", sh("exit 9")) + entry("4", sh(ok)) + fail
	// Entries filed and closed by one branch are judged one by one, so one run judges them all.
	filed, refused := was, []string{}
	for i, c := range []struct {
		name, body string
		refused    bool
	}{
		{"a word nobody has", sh("no_such_word_here") + landed, true},
		{"no receipt", "text" + landed, true},
		{"a fenced receipt", "```\nverify: sh true\n```" + landed, true},
		{"an empty one-liner", "verify: sh" + landed, true},
		{"does not parse", sh("if true; then") + landed, true},
		{"a carriage return", "verify: manual\r" + landed, true},
		{"a no-break space", "verify: sh" + scoreNbsp + "true" + landed, true},
		{"a non-ASCII letter", sh("grep -q '"+scoreE+"' src/e.txt") + landed, false},
		{"manual", "verify: manual" + landed, false},
		{"has, held", "verify: has VERSION \"1.5\"" + landed, false},
		{"has, not held", "verify: has VERSION \"9.9\"" + landed, true},
		{"a fenced close line", sh("exit 1") + "\n```" + landed + "\n```", true},
	} {
		id := itoa(11 + i)
		filed += entry(id, c.body)
		if c.refused {
			refused = append(refused, "R8 BL-"+id)
		}
	}
	w, _ := scoreRepo(t, map[string]string{ledgerRel: was, archiveRel: "# Archive\n\n", "src/e.txt": scoreE + "\n"})
	for _, c := range []struct{ name, ledger, archive, want string }{
		{"nothing closed", was, "", ""},
		{"closed, passes", pre + entry("1", sh(ok)+landed) + fail, "", ""},
		{"closed, fails", pre + entry("2", sh("exit 1")+landed) + fail, "", "R8 BL-2"},
		{"closed, cannot measure", pre + entry("3", sh("exit 9")+landed), "", "R8 BL-3"},
		{"closed for the next release", pre + entry("2", sh("exit 1")+"\n**LANDED (v"+backlogPlaceholder+").** ok"), "", "R8 BL-2"},
		{"moved, passes", pre + fail, entry("1", sh(ok)+landed), ""},
		{"moved, fails", pre + fail, entry("2", sh("exit 1")+landed), "R8 BL-2"},
		{"closed and moved", pre + entry("2", sh("exit 1")+landed), entry("3", sh("exit 9")+landed), "R8 BL-2, R8 BL-3"},
		{"both files hold it", pre + entry("2", sh("exit 1")+landed), entry("2", sh("exit 1")+landed), "R8 BL-2"},
		{"filed and closed, each in its way", filed, "", strings.Join(refused, ", ")},
	} {
		put(t, w, ledgerRel, c.ledger)
		put(t, w, archiveRel, "# Archive\n\n"+c.archive)
		save(t, w)
		r := scoreRunOf(t, w)
		v := backlogClosedRules(r)
		if v.Err != nil || rulesOf(v) != c.want {
			t.Errorf("%s: %v %q, want %q", c.name, v.Err, rulesOf(v), c.want)
		}
		if len(v.Notes) == 0 {
			t.Errorf("%s: it says nothing of what it judged", c.name)
		}
		for _, f := range v.Findings {
			b, err := os.ReadFile(f.Path)
			if err != nil || !strings.HasPrefix(strings.Split(string(b), "\n")[f.Line-1], "## BL-") {
				t.Errorf("%s: a finding that names no heading: %+v", c.name, f)
			}
		}
	}
}

// The receipt of a closed entry is run at the pushed commit, not in the caller's files.
func TestBacklogClosedRulesReadsTheCommit(t *testing.T) {
	w, _ := scoreRepo(t, map[string]string{ledgerRel: pre + entry("1", sh("test -e fixed"))})
	put(t, w, ledgerRel, pre+entry("1", sh("test -e fixed")+"\n**LANDED (v1.5.0).** ok"))
	save(t, w)
	put(t, w, "fixed", "x\n")
	if v := backlogClosedRules(scoreRunOf(t, w)); v.Err != nil || rulesOf(v) != "R8 BL-1" {
		t.Fatalf("%v %q", v.Err, rulesOf(v))
	}
}

func TestBacklogScoreCannotJudge(t *testing.T) {
	ledger := pre + entry("1", sh("true"))
	both := func(r *backlogRun) map[string]backlogVerdict {
		return map[string]backlogVerdict{"open": backlogScoreRules(r), "closed": backlogClosedRules(r)}
	}
	w, _ := scoreRepo(t, map[string]string{ledgerRel: ledger})
	git(t, w, "update-ref", "-d", "refs/remotes/"+backlogPushBase)
	for name, v := range both(scoreRunOf(t, w)) {
		if v.Err == nil {
			t.Errorf("no base ref, %s: %+v", name, v)
		}
	}

	w, _ = scoreRepo(t, map[string]string{ledgerRel: ledger})
	git(t, w, "rm", "-q", "--cached", ledgerRel)
	git(t, w, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", "x")
	if v := backlogClosedRules(scoreRunOf(t, w)); v.Err == nil {
		t.Errorf("a ledger the commit does not hold: %+v", v)
	}

	w, _ = scoreRepo(t, map[string]string{ledgerRel: ledger, archiveRel: "# Archive\n"})
	put(t, w, archiveRel, "# Archive\n\xff\n")
	save(t, w)
	if v := backlogClosedRules(scoreRunOf(t, w)); v.Err == nil {
		t.Errorf("an archive that is not text: %+v", v)
	}
}

func TestBacklogScoreReentered(t *testing.T) {
	mark := filepath.Join(t.TempDir(), "ran")
	w, _ := scoreRepo(t, map[string]string{ledgerRel: pre})
	put(t, w, ledgerRel, pre+entry("1", sh(": > '"+mark+"'; exit 9"))+entry("2", sh(": > '"+mark+"'; exit 9")+"\n**LANDED (v1.5.0).** ok"))
	save(t, w)
	r := scoreRunOf(t, w)
	r.Reentered = true
	for name, v := range map[string]backlogVerdict{"open": backlogScoreRules(r), "closed": backlogClosedRules(r)} {
		if v.Err != nil || len(v.Findings) != 0 || len(v.Notes) != 1 || !strings.Contains(v.Notes[0], "not judged") {
			t.Errorf("%s: %+v", name, v)
		}
	}
	if _, err := os.Stat(mark); err == nil {
		t.Error("a receipt was run")
	}
}

// Every receipt is handed the ledger's identity and the build cache a go test needs, and not the caller's git variables or the engine's cache.
func TestBacklogScoreReceiptEnvironment(t *testing.T) {
	seen := filepath.Join(t.TempDir(), "seen")
	line := `printf '%s|%s|%s|%s' "$` + backlogReentryEnv + `" "${GIT_DIR-none}" "${` + backlogScoreMemo + `-none}" "$` + goTestCacheEnv + `" > '` + seen + `'; grep -qx 'zz' ./VERSION`
	w, c := scoreRepo(t, map[string]string{ledgerRel: pre + entry("1", sh(line))})
	c.SetEnv(goTestCacheEnv, "/the/cache")
	t.Setenv(backlogScoreMemo, "x")
	r := scoreRunOf(t, w)
	if v := backlogScoreRules(r); v.Err != nil || len(v.Findings) != 0 {
		t.Fatalf("%+v", v)
	}
	b, err := os.ReadFile(seen)
	if err != nil || string(b) != backlogReentryKey(r.Common, r.L.Top, r.L.Path)+"|none|none|/the/cache" {
		t.Fatalf("%v %q", err, b)
	}
}

// What a receipt writes stays in its checkout, and no checkout is left when the verb ends.
func TestBacklogScoreLeavesTheCallerAlone(t *testing.T) {
	const name = "score probe"
	dirty := "echo x > src/a.txt; echo y > new.txt; git add -A; rm -f VERSION; "
	w, c := scoreRepo(t, map[string]string{"src/a.txt": "alpha\n", ledgerRel: pre})
	put(t, w, ledgerRel, pre+entry("1", sh(dirty+"grep -qx 'needle' src/a.txt"))+entry("2", sh(dirty+"true")+"\n**LANDED (v1.5.0).** ok"))
	save(t, w)
	put(t, w, "mine.txt", "not committed\n")
	before := git(t, w, "status", "--porcelain")
	index := git(t, w, "ls-files", "-s")
	var got []backlogVerdict
	during := ""
	basetest.Stub(t, name, func(w base.World, args []string) base.Result {
		r := scoreRunOf(t, w)
		got = append(got, backlogScoreRules(r), backlogClosedRules(r))
		if _, err := r.backlogCheckout(r.Head); err != nil {
			t.Error(err)
		}
		during = git(t, w, "worktree", "list")
		return base.Result{}
	})
	if exit := base.RunProgram(w, "ai-dlc-release", strings.Split(name, " ")); exit != 0 {
		t.Fatalf("exit %d: %s", exit, c.Stderr())
	}
	for _, v := range got {
		if v.Err != nil || len(v.Findings) != 0 {
			t.Errorf("%+v", v)
		}
	}
	if !strings.Contains(during, backlogWorkName) {
		t.Fatalf("no checkout was registered while the verb ran: %s", during)
	}
	if after := git(t, w, "status", "--porcelain"); after != before {
		t.Errorf("status %q, was %q", after, before)
	}
	if after := git(t, w, "ls-files", "-s"); after != index {
		t.Error("the index changed")
	}
	if list := git(t, w, "worktree", "list"); strings.Contains(list, backlogWorkName) {
		t.Errorf("still registered: %s", list)
	}
	common, _ := backlogCommonDir(w, w.Root)
	root, _ := backlogWorkRoot(w, common)
	if left, err := os.ReadDir(root); err != nil || len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

// A receipt that reaches the caller's files or configuration voids the run.
func TestBacklogScoreCallerTouched(t *testing.T) {
	for _, c := range []struct{ name, line string }{
		{"a file", "echo x > '%s/stray.txt'"},
		{"the configuration", "git config probe.key x"},
		{"the hooks' path", "git config core.hooksPath /elsewhere"},
		{"a setting of all branches", "git config branch.autoSetupMerge false"},
		{"the branch checked out", "git config \"branch.$(git -C '%s' symbolic-ref --short HEAD).remote\" other"},
		{"the commit", "git -C '%s' -c user.name=t -c user.email=t@example.invalid commit -q --allow-empty -m y"},
	} {
		for _, shut := range []string{"", "\n**LANDED (v1.5.0).** ok"} {
			w, _ := scoreRepo(t, map[string]string{ledgerRel: pre})
			put(t, w, ledgerRel, pre+entry("1", sh(strings.ReplaceAll(c.line, "%s", w.Root))+shut))
			save(t, w)
			r := scoreRunOf(t, w)
			v := backlogScoreRules(r)
			if shut != "" {
				v = backlogClosedRules(r)
			}
			if v.Err == nil || !strings.Contains(v.Err.Error(), "changed while receipts ran") {
				t.Errorf("%s, closed %t: %+v", c.name, shut != "", v)
			}
		}
	}
}

// Another session of the repository makes or deletes a branch while receipts run: git writes the shared
// configuration, and the run still gives its verdict, on a branch and on none (a release's tree is on none).
func TestBacklogScoreBranchMadeMeanwhile(t *testing.T) {
	for _, c := range []struct{ name, line, at string }{
		{"made", "git branch -q --track new.b origin/main", "--detach"},
		{"deleted", "git branch -q -D old", "HEAD"},
	} {
		for _, shut := range []string{"", "\n**LANDED (v1.5.0).** ok"} {
			w, _ := scoreRepo(t, map[string]string{ledgerRel: pre})
			git(t, w, "remote", "add", "origin", "/nowhere")
			git(t, w, "branch", "-q", "--track", "old", "origin/main")
			put(t, w, ledgerRel, pre+entry("1", sh(c.line+" 2>/dev/null; grep -qx 1.5.0 VERSION")+shut))
			save(t, w)
			git(t, w, "checkout", "-q", c.at)
			r := scoreRunOf(t, w)
			conf := filepath.Join(r.Common, "config")
			was, _ := os.ReadFile(conf)
			v := backlogScoreRules(r)
			if shut != "" {
				v = backlogClosedRules(r)
			}
			now, err := os.ReadFile(conf)
			if err != nil || string(now) == string(was) {
				t.Errorf("%s, closed %t: the configuration was not written, so nothing is shown (%v)", c.name, shut != "", err)
			}
			if v.Err != nil {
				t.Errorf("%s, closed %t: %v", c.name, shut != "", v.Err)
			}
		}
	}
}

// A tracked link that leads out of the checkout is never written through.
func TestBacklogScoreLinkOut(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.txt")
	if err := os.WriteFile(out, []byte("alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w, _ := scoreRepo(t, map[string]string{ledgerRel: pre + entry("1", sh("grep -q 'needle' src/link"))})
	if err := os.MkdirAll(filepath.Join(w.Root, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(out, filepath.Join(w.Root, "src", "link")); err != nil {
		t.Fatal(err)
	}
	save(t, w)
	v := backlogScoreRules(scoreRunOf(t, w))
	if v.Err != nil || classes(v)["BL-1"] != backlogScoreUnseedable || !strings.Contains(rulesOf(v), "R3 BL-1") {
		t.Errorf("%+v", v)
	}
	if b, _ := os.ReadFile(out); string(b) != "alpha\n" {
		t.Errorf("written through the link: %q", b)
	}
}

func TestBacklogScoreReason(t *testing.T) {
	was := "tools/was" + scoreExt
	w, _ := scoreRepo(t, map[string]string{was: "exit 1\n"})
	old := strings.TrimRight(git(t, w, "rev-parse", "HEAD"), "\n")
	git(t, w, "rm", "-q", was)
	now := save(t, w)
	gone := func(p string) string { return "bash: " + p + ": No such file or directory\n" }
	for _, c := range []struct {
		exit                  int
		stderr, receipt, base string
		want                  string
	}{
		{0, "", "true", old, ""},
		{1, "", "false", old, ""},
		{9, "", "x", old, "exit-9"},
		{126, "", "x", old, "exit-126"},
		{137, "", "x", old, "exit-137"},
		{127, backlogReceiptName + ": line 1: x: command not found\n", "x", old, "own-shell"},
		{127, gone(was), "bash " + was, old, "driver-absent/DRIVER-REMOVED"},
		{127, gone(was), "bash " + was, now, "EXCLUDED-DRIVER-ABSENT-AT-BASE"},
		{127, gone(was), "bash " + was, "", "driver-absent/DRIVER-ABSENT-UNRESOLVED-BASE"},
		{127, gone("tools/../" + was), "bash tools/../" + was, now, "driver-absent/DRIVER-REMOVED"},
		{1, gone(was), "bash -e " + was, old, "driver-absent/DRIVER-REMOVED"},
		{1, gone(was), "bash " + was, old, ""},
		{2, gone(was), "bash -e " + was, old, ""},
		{127, "", "bash " + was, old, ""},
		{127, gone("VERSION"), "bash VERSION", old, ""},
		{127, gone(was), "cd tools && bash " + was, old, ""},
	} {
		if got, err := backlogScoreReason(w, c.exit, []byte(c.stderr), w.Root, c.receipt, c.base); err != nil || got != c.want {
			t.Errorf("exit %d, %s, base %q: %q %v, want %q", c.exit, c.receipt, c.base, got, err, c.want)
		}
	}
}
