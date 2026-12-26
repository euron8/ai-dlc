package checks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A file holding a NUL byte is not text: no form judges it. The same file without the byte is judged.
func TestEscNulIsNotText(t *testing.T) {
	basetest.Beside(t)
	st := escTestStatus
	for name, text := range map[string]string{
		"before a status token":     "## 2026-01-01 S50 a\n" + st + "\x00RESOLVED\n",
		"in a core-ambiguity value": "## Items\nCore ambiguity: \x00 PC-S1-ALPHA\n",
		"in a body":                 "## 2026-01-01 S50 a\n" + st + "RESOLVED\nte\x00xt\n",
	} {
		w, _ := escTestStatusWorld(t)
		p := escTestPending(w.Root)
		escTestPut(t, escTestLedger(w.Root, false), "## PC-S1-ALPHA x\n")
		escTestPut(t, p, text)
		for _, verb := range []func(base.World, []string) base.Result{EscStatus, EscOpen, EscEntries} {
			if res := verb(w, []string{p}); res.Exit != 2 {
				t.Errorf("%s: exit %d, want 2", name, res.Exit)
			}
		}
		if _, exit := EscScan(w, w.Root, p); exit != 2 {
			t.Errorf("%s: the scan's exit %d, want 2", name, exit)
		}
		escTestPut(t, p, strings.ReplaceAll(text, "\x00", ""))
		if res := EscStatus(w, []string{p}); res.Exit != 0 {
			t.Errorf("%s without the byte: exit %d, want 0", name, res.Exit)
		}
	}

	label := "**Operator authorization:"
	for name, entry := range map[string]string{
		"inside the quote":  escTestEntry("## S50 a", "RESOLVED", label+"** "+escTestSaidAt+" | \"\x00"+escTestSaid+"\""),
		"inside the label":  escTestEntry("## S50 a", "RESOLVED", label+"\x00** "+escTestSaidAt+" | \""+escTestSaid+"\""),
		"in another entry":  escTestEntry("## S50 a", "RESOLVED", escTestCite) + escTestEntry("## S49 b", "RESOLVED", "te\x00xt"),
		"in the first line": "\x00\n" + escTestEntry("## S50 a", "RESOLVED", escTestCite),
	} {
		w, _, dir := escTestWorld(t)
		p := escTestPending(w.Root)
		escTestPut(t, p, entry)
		for _, args := range [][]string{{"accepted"}, {"releases", "CORE-EDIT", "x"}, {"sprint", "50", "--dir", dir}} {
			if res := EscResolution(w, args); res.Exit != 2 {
				t.Errorf("%s, %q: exit %d, want 2", name, args, res.Exit)
			}
		}
		if ans := EscAuditPast(w, []byte(entry), []string{p}, "abc"); ans.Exit != 2 || ans.Accepted {
			t.Errorf("%s, the audit's question: exit %d accepted %v, want 2 and no", name, ans.Exit, ans.Accepted)
		}
		// The archive is read as strictly as the file beside it.
		escTestPut(t, p, escTestEntry("## S50 a", "RESOLVED", escTestCite))
		escTestPut(t, escArchiveBeside(p), entry)
		for _, args := range [][]string{{"releases", "CORE-EDIT", "x"}, {"sprint", "50", "--dir", dir}} {
			if res := EscResolution(w, args); res.Exit != 2 {
				t.Errorf("%s in the archive, %q: exit %d, want 2", name, args, res.Exit)
			}
		}
		escTestPut(t, escArchiveBeside(p), strings.ReplaceAll(entry, "\x00", ""))
		if res := EscResolution(w, []string{"sprint", "50", "--dir", dir}); res.Exit != 0 {
			t.Errorf("%s without the byte: exit %d, want 0", name, res.Exit)
		}
	}
}

// A tab inside an inline id cannot be told from the row's own separators.
func TestEscInlineIDWithATab(t *testing.T) {
	w, ctl := escTestStatusWorld(t)
	p := escTestPending(w.Root)
	escTestPut(t, p, "## Items\n**[A\tB]** S"+"tatus: RESOLVED\n")
	for _, verb := range []func(base.World, []string) base.Result{EscStatus, EscOpen, EscEntries} {
		if res := verb(w, []string{p}); res.Exit != 2 || ctl.Stdout() != "" {
			t.Errorf("a tab in the id: exit %d printed %q, want 2 and nothing", res.Exit, ctl.Stdout())
		}
	}
	escTestPut(t, p, "## Items\n**[A B]** S"+"tatus: RESOLVED\n")
	if res := EscEntries(w, []string{p}); res.Exit != 0 || !strings.Contains(ctl.Stdout(), "**[A B]**") {
		t.Errorf("a space in the id: exit %d printed %q", res.Exit, ctl.Stdout())
	}
}

// A label only one of the two readings takes for the core-ambiguity label is refused whatever its value.
func TestEscCoreLabelReadTwoWays(t *testing.T) {
	w, _ := escTestStatusWorld(t)
	p := escTestPending(w.Root)
	for text, want := range map[string]int{
		"## Items\nCore amb\u0130guity: none.\n":          2,
		"## Items\nCore amb\u0130guity: none\n":           2,
		"## Items\n- **Core amb\u0130guity:** None.\n":    2,
		"## Items\nCore ambiguity: none.\n":               0,
		"## Items\nThe core amb\u0130guity: none here.\n": 0,
	} {
		escTestPut(t, p, text)
		if res := EscStatus(w, []string{p}); res.Exit != want {
			t.Errorf("%q: exit %d, want %d", text, res.Exit, want)
		}
	}
}

// The rules file and the ledgers are text too.
func TestEscRulesAndLedgerAreText(t *testing.T) {
	st := escTestStatus
	terminal := "\n**Terminal statuses** (set at resolution): `RESOLVED | OVERRIDDEN`\n"
	for name, c := range map[string]struct {
		rules string
		want  int
	}{
		"a sound rules file":           {"**S" + "tatus:** AA | BB\n" + terminal, 0},
		"a byte that is no UTF-8":      {"**S" + "tatus:**\xffAA | BB\n" + terminal, 2},
		"a NUL inside a token":         {"**S" + "tatus:** A\x00A | BB\n" + terminal, 2},
		"a byte that is no UTF-8 late": {"**S" + "tatus:** AA | BB\n" + terminal + "caf\xe9\n", 2},
	} {
		w, _ := basetest.World(t)
		escTestPut(t, escTestRulesPath(w.Root, false), c.rules)
		p := escTestPending(w.Root)
		escTestPut(t, p, "## 2030-01-01 a\n"+st+"AA\n")
		if res := EscStatus(w, []string{p}); res.Exit != c.want {
			t.Errorf("%s: exit %d, want %d", name, res.Exit, c.want)
		}
	}
	for name, c := range map[string]struct {
		ledger string
		want   int
	}{
		"a sound ledger":          {"## PC-S1-A x\n", 0},
		"a byte that is no UTF-8": {"## PC-S1-A x\ncaf\xe9\n", 2},
		"a NUL":                   {"## PC-S1-A x\n\x00\n", 2},
	} {
		w, _ := escTestStatusWorld(t)
		p := escTestPending(w.Root)
		escTestPut(t, p, "## Items\nCore ambiguity: PC-S1-A\n")
		escTestPut(t, escTestLedger(w.Root, true), c.ledger)
		if res := EscStatus(w, []string{p}); res.Exit != c.want {
			t.Errorf("%s: exit %d, want %d", name, res.Exit, c.want)
		}
	}
}

// escTestStand moves a World's caller into dir.
func escTestStand(t *testing.T, w base.World, dir string) base.World {
	t.Helper()
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	w.Cwd = real
	w.Run = base.OSRunEnv(real, basetest.CleanEnv)
	return w
}

// With no file named, the file judged is the one of the work tree the caller stands in. Outside every work
// tree it is the project's. Where a git entry is there and git cannot read it, nothing is judged.
func TestEscWhichTreeIsJudged(t *testing.T) {
	basetest.Beside(t)
	st := escTestStatus
	sound := "## 2030-01-01 S50 a\n" + st + "HARD_BLOCK\n"
	bogus := "## 2030-01-01 S50 a\n" + st + "BOGUS\n"
	w, _ := escTestStatusWorld(t)
	escTestPut(t, escTestPending(w.Root), sound)
	if res := EscStatus(w, nil); res.Exit != 0 {
		t.Fatalf("the project's own file: exit %d, want 0", res.Exit)
	}

	// Another work tree, with its own file.
	other := escTestStand(t, w, t.TempDir())
	if out := other.Run(base.Cmd{Argv: []string{"git", "init", "-q", "."}}); out.Err != nil || out.Exit != 0 {
		t.Fatalf("git init: %v %s", out.Err, out.Stderr)
	}
	escTestPut(t, escTestPending(other.Cwd), bogus)
	if res := EscStatus(other, nil); res.Exit != 1 {
		t.Errorf("standing in another work tree: exit %d, want that tree's finding, 1", res.Exit)
	}
	// From a directory below its top, the same tree.
	below := filepath.Join(other.Cwd, "a", "b")
	if err := os.MkdirAll(below, 0o755); err != nil {
		t.Fatal(err)
	}
	if res := EscStatus(escTestStand(t, w, below), nil); res.Exit != 1 {
		t.Errorf("standing below another work tree's top: exit %d, want 1", res.Exit)
	}
	// No commit in it yet: the relabel check says it judged nothing.
	escTestPut(t, escTestPending(other.Cwd), escTestEntry("## S50 the block", "DECIDED_AUTONOMOUSLY", "why"))
	if res := EscResolution(other, []string{"sprint", "50"}); res.Exit != 0 || !strings.Contains(res.Values["unjudged"], "no committed version") {
		t.Errorf("a tree with no commit: exit %d values %v", res.Exit, res.Values)
	}

	// Outside every work tree: the project's file.
	if res := EscStatus(escTestStand(t, w, t.TempDir()), nil); res.Exit != 0 {
		t.Errorf("standing outside every work tree: exit %d, want the project's verdict, 0", res.Exit)
	}

	// A git entry git cannot read, at the caller's directory and above it.
	broken := t.TempDir()
	escTestPut(t, filepath.Join(broken, ".git"), "gitdir: "+filepath.Join(broken, "nowhere")+"\n")
	escTestPut(t, escTestPending(broken), bogus)
	deep := filepath.Join(broken, "x")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{broken, deep} {
		at := escTestStand(t, w, dir)
		if res := EscStatus(at, nil); res.Exit != 2 {
			t.Errorf("a git entry that leads nowhere, from %s: exit %d, want 2", dir, res.Exit)
		}
		for _, args := range [][]string{{"accepted"}, {"releases", "CORE-EDIT", "x"}, {"sprint", "50"}} {
			if res := EscResolution(at, args); res.Exit != 2 {
				t.Errorf("a git entry that leads nowhere, %q: exit %d, want 2", args, res.Exit)
			}
		}
	}
}

// An archive that is there and cannot be read stops the gate.
func TestEscSprintArchiveThatCannotBeRead(t *testing.T) {
	w, _, dir := escTestWorld(t)
	p := escTestPending(w.Root)
	escTestPut(t, p, escTestEntry("## S50 a", "RESOLVED", escTestCite))
	old := escArchiveBeside(p)
	escTestPut(t, old, escTestEntry("## S49 b", "RESOLVED", "x"))
	args := []string{"sprint", "50", "--dir", dir}
	if res := EscResolution(w, args); res.Exit != 0 {
		t.Fatalf("a readable archive: exit %d, want 0", res.Exit)
	}
	if err := os.Chmod(old, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(old, 0o644)
	if _, err := os.ReadFile(old); err == nil {
		t.Skip("this user reads a file with no permission bits")
	}
	if res := EscResolution(w, args); res.Exit != 2 {
		t.Errorf("an unreadable archive: exit %d, want 2", res.Exit)
	}
}

// A history command that fails is never read as "no history".
func TestEscHistoryThatFails(t *testing.T) {
	w, _, _ := escTestWorld(t)
	p := escTestPending(w.Root)
	escTestPut(t, p, escTestEntry("## S50 the block", "HARD_BLOCK", "why"))
	stubCommit(t, w)
	escTestPut(t, p, escTestEntry("## S50 the block", "DECIDED_AUTONOMOUSLY", "why"))
	if res := EscResolution(w, []string{"sprint", "50"}); res.Exit != 1 {
		t.Fatalf("the control: exit %d, want the relabel, 1", res.Exit)
	}
	plain := w.Run
	for _, word := range []string{"-1", "-p"} {
		w.Run = func(c base.Cmd) base.Out {
			for _, a := range c.Argv {
				if a == word {
					return base.Out{Exit: 128, Stderr: []byte("fatal: unable to read tree\n")}
				}
			}
			return plain(c)
		}
		if res := EscResolution(w, []string{"sprint", "50"}); res.Exit != 2 {
			t.Errorf("git log %s exits 128: exit %d, want 2", word, res.Exit)
		}
	}
}

// A status set to a hard block in a later commit, under a heading that commit does not touch, is still a
// committed hard block; and what the repository says of how the file is compared changes nothing.
func TestEscRelabelUnderAnUnchangedHeading(t *testing.T) {
	basetest.Beside(t)
	entry := func(status string) string {
		return "## S50 the block\none\ntwo\nthree\n" + escTestStatus + status + "\nwhy\n"
	}
	w, _, _ := escTestWorld(t)
	p := escTestPending(w.Root)
	escTestPut(t, p, entry("OPERATOR_DECISION"))
	stubCommit(t, w)
	escTestPut(t, p, entry("HARD_BLOCK"))
	stubCommit(t, w)
	escTestPut(t, p, entry("DECIDED_AUTONOMOUSLY"))
	stubCommit(t, w)
	if res := EscResolution(w, []string{"sprint", "50"}); res.Exit != 1 || res.Values["relabelled"] != "1" {
		t.Errorf("hard in a later commit: exit %d values %v, want the relabel", res.Exit, res.Values)
	}
	if out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"git", "config", "diff.hide.textconv", "true"}}); out.Err != nil || out.Exit != 0 {
		t.Fatalf("git config: %v %s", out.Err, out.Stderr)
	}
	for name, attr := range map[string]string{"compared as binary": "*.md -diff\n", "compared through a converter": "*.md diff=hide\n"} {
		escTestPut(t, filepath.Join(w.Root, ".git", "info", "attributes"), attr)
		out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"git", "log", "-p", "--format=", "--", "docs"}})
		if out.Err != nil || out.Exit != 0 || strings.Contains(string(out.Stdout), "HARD_BLOCK") {
			t.Fatalf("the control, %s: a plain history still shows the patches (exit %d %v)", name, out.Exit, out.Err)
		}
		if res := EscResolution(w, []string{"sprint", "50"}); res.Exit != 1 || res.Values["relabelled"] != "1" {
			t.Errorf("%s: exit %d values %v, want the relabel", name, res.Exit, res.Values)
		}
	}
}

// A timed decision filed in the archive releases an entry of the file beside it.
func TestEscSprintTimedDecisionInTheArchive(t *testing.T) {
	entry := escTestEntry("## S50 the edit", "RESOLVED", escTimedLabel+" DP-7-1")
	decision := strings.Replace(escUpDecision("DP-7-1"), entry, "", 1)
	w, ctl, _ := escTestWorld(t)
	escUpSession(t, w, ctl)
	p := escTestPending(w.Root)
	escTestPut(t, p, entry)
	escUpSteering(t, "RESOLVE S50 the edit")
	if res := EscResolution(w, []string{"sprint", "50"}); res.Exit != 1 || escTestRuleNames(res) != escRuleTimed {
		t.Fatalf("the control, the decision filed nowhere: exit %d rules %q", res.Exit, escTestRuleNames(res))
	}
	escTestPut(t, escArchiveBeside(p), decision)
	if res := EscResolution(w, []string{"sprint", "50"}); res.Exit != 0 || res.Values["timed"] != "1" {
		t.Errorf("the decision in the archive: exit %d values %v\n%s%s", res.Exit, res.Values, ctl.Stdout(), ctl.Stderr())
	}
}

// A place that could not be looked at is never an empty one: the rules file's directory, the transcript
// directory and the transcript, each closed to this user, and each quiet once it is opened or is not there.
func TestEscPlacesThatCannotBeLookedAt(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("this user looks into a directory with no permission bits")
	}
	closed := func(dir string, do func()) {
		t.Helper()
		if err := os.Chmod(dir, 0); err != nil {
			t.Fatal(err)
		}
		do()
		if err := os.Chmod(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	w, _ := escTestStatusWorld(t)
	p := escTestPending(w.Root)
	escTestPut(t, p, "## 2030-01-01 a\n"+escTestStatus+"HARD_BLOCK\n")
	escTestPut(t, escTestRulesPath(w.Root, true), escTestRules)
	rules := filepath.Dir(escTestRulesPath(w.Root, false))
	closed(rules, func() {
		if res := EscStatus(w, []string{p}); res.Exit != 2 {
			t.Errorf("a closed rules directory beside another layout's rules file: exit %d, want 2", res.Exit)
		}
	})
	if err := os.RemoveAll(rules); err != nil {
		t.Fatal(err)
	}
	if res := EscStatus(w, []string{p}); res.Exit != 0 {
		t.Errorf("the other layout's rules file alone: exit %d, want 0", res.Exit)
	}

	w, _, dir := escTestWorld(t)
	escTestPut(t, escTestPending(w.Root), escTestEntry("## S50 a", "RESOLVED", escTestCite))
	file := filepath.Join(dir, "s.jsonl")
	closed(dir, func() {
		for _, args := range [][]string{{"sprint", "50", "--dir", dir}, {"sprint", "50", "--transcript", file}} {
			if res := EscResolution(w, args); res.Exit != 2 {
				t.Errorf("a closed transcript directory, %q: exit %d, want 2", args[2], res.Exit)
			}
		}
	})
	closed(file, func() {
		if res := EscResolution(w, []string{"sprint", "50", "--transcript", file}); res.Exit != 2 {
			t.Errorf("a closed transcript: exit %d, want 2", res.Exit)
		}
	})
	if res := EscResolution(w, []string{"sprint", "50", "--dir", dir}); res.Exit != 0 {
		t.Errorf("opened again: exit %d, want 0", res.Exit)
	}
}

// A repository that is damaged is never one with no commit: a branch file that holds no commit's name, and a
// work tree git refuses to answer for.
func TestEscDamagedRepositoryIsNoEmptyOne(t *testing.T) {
	basetest.Beside(t)
	w, _, _ := escTestWorld(t)
	p := escTestPending(w.Root)
	escTestPut(t, p, escTestEntry("## S50 the block", "HARD_BLOCK", "why"))
	stubCommit(t, w)
	escTestPut(t, p, escTestEntry("## S50 the block", "DECIDED_AUTONOMOUSLY", "why"))
	args := []string{"sprint", "50"}
	if res := EscResolution(w, args); res.Exit != 1 {
		t.Fatalf("the control: exit %d, want the relabel, 1", res.Exit)
	}
	out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"git", "rev-parse", "--path-format=absolute", "--git-path", "HEAD"}})
	head := strings.TrimRight(string(out.Stdout), "\n")
	text, err := os.ReadFile(head)
	if err != nil {
		t.Fatal(err)
	}
	name, is := strings.CutPrefix(strings.TrimRight(string(text), "\n"), "ref: ")
	if !is {
		t.Fatalf("HEAD holds %q", text)
	}
	branch := filepath.Join(filepath.Dir(head), name)
	sound, err := os.ReadFile(branch)
	if err != nil {
		t.Fatal(err)
	}
	for what, bad := range map[string]string{"no commit's name": "garbage\n", "nothing": "", "a commit that is not there": strings.Repeat("1", len(sound)-1) + "\n"} {
		escTestPut(t, branch, bad)
		if res := EscResolution(w, args); res.Exit != 2 {
			t.Errorf("a branch file holding %s: exit %d values %v, want 2", what, res.Exit, res.Values)
		}
	}
	escTestPut(t, branch, string(sound))
	plain := w.Run
	w.Run = func(c base.Cmd) base.Out {
		for _, a := range c.Argv {
			if a == "--is-shallow-repository" {
				return base.Out{Exit: 128}
			}
		}
		return plain(c)
	}
	if res := EscResolution(w, args); res.Exit != 2 {
		t.Errorf("git answers nothing where its entry is there: exit %d, want 2", res.Exit)
	}
}

// A transcript directory that lists and holds a file nobody could read is not one with no transcript, with or
// without a readable transcript named beside it; a directory with nothing but a subdirectory and a link that
// leads nowhere is one.
func TestEscUnreadableTranscriptInItsDirectory(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("this user reads a file with no permission bits")
	}
	w, _, dir := escTestWorld(t)
	escTestPut(t, escTestPending(w.Root), escTestEntry("## S50 a", "RESOLVED", escTestCite))
	file := filepath.Join(dir, "s.jsonl")
	sound, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	beside := filepath.Join(t.TempDir(), "other.jsonl")
	escTestPut(t, beside, string(sound))
	alone, both := []string{"sprint", "50", "--dir", dir}, []string{"sprint", "50", "--dir", dir, "--transcript", beside}
	if err := os.Chmod(file, 0); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{alone, both} {
		if res := EscResolution(w, args); res.Exit != 2 {
			t.Errorf("%d arguments, the directory's transcript closed: exit %d, want 2", len(args), res.Exit)
		}
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "gone"), file); err != nil {
		t.Fatal(err)
	}
	if res := EscResolution(w, alone); res.Exit != 1 {
		t.Errorf("no transcript in the directory: exit %d, want 1", res.Exit)
	}
	if res := EscResolution(w, both); res.Exit != 0 {
		t.Errorf("no transcript in the directory and a good one named: exit %d, want 0", res.Exit)
	}
}

// A plain file standing where a directory of the first layout would be means that layout is not there: the
// other layout's rules file is read. The same name closed to this user is a refusal.
func TestEscPlainFileOnTheWay(t *testing.T) {
	w, _ := escTestStatusWorld(t)
	p := escTestPending(w.Root)
	escTestPut(t, p, "## 2030-01-01 a\n"+escTestStatus+"HARD_BLOCK\n")
	core := filepath.Join(w.Root, "core")
	if err := os.RemoveAll(core); err != nil {
		t.Fatal(err)
	}
	escTestPut(t, core, "a plain file\n")
	if res := EscStatus(w, []string{p}); res.Exit != 2 {
		t.Errorf("no rules file in either layout: exit %d, want 2", res.Exit)
	}
	escTestPut(t, escTestRulesPath(w.Root, true), escTestRules)
	if res := EscStatus(w, []string{p}); res.Exit != 0 {
		t.Errorf("a plain file named core beside the installed layout: exit %d, want 0", res.Exit)
	}
	w2, _, _ := escTestWorld(t)
	escTestPut(t, escTestPending(w2.Root), escTestEntry("## S50 a", "RESOLVED", escTestCite))
	plain := filepath.Join(t.TempDir(), "plain")
	escTestPut(t, plain, "x\n")
	for _, flag := range []string{"--dir", "--transcript"} {
		if res := EscResolution(w2, []string{"sprint", "50", flag, plain + "/below"}); res.Exit != 1 {
			t.Errorf("%s below a plain file: exit %d, want 1, no corpus", flag, res.Exit)
		}
	}
}

// A directory with a transcript that can be read and one that cannot: a citation the readable one does not
// carry is not answered "never said".
func TestEscOneTranscriptOfTwoCannotBeRead(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("this user reads a file with no permission bits")
	}
	w, _, dir := escTestWorld(t)
	p := escTestPending(w.Root)
	hole := filepath.Join(dir, "t.jsonl")
	escTestPut(t, hole, "")
	args := []string{"sprint", "50", "--dir", dir}
	escTestPut(t, p, escTestEntry("## S50 a", "RESOLVED", "**Operator authorization:** "+escTestSaidAt+" | \"words that nobody ever said here\""))
	if res := EscResolution(w, args); res.Exit != 1 || escTestRuleNames(res) != escRuleUnsaid {
		t.Fatalf("both readable: exit %d rules %q, want 1, never said", res.Exit, escTestRuleNames(res))
	}
	if err := os.Chmod(hole, 0); err != nil {
		t.Fatal(err)
	}
	if res := EscResolution(w, args); res.Exit != 2 || escTestRuleNames(res) != escRuleUnverifiable {
		t.Errorf("one closed: exit %d rules %q, want 2, not checked", res.Exit, escTestRuleNames(res))
	}
}

// The search for a git entry goes where git goes, through a link: a folder that leads into a damaged
// repository is refused, and one that leads outside every repository has no history to judge.
func TestEscGitEntryThroughALink(t *testing.T) {
	w, _, _ := escTestWorld(t)
	broken, bare := t.TempDir(), t.TempDir()
	escTestPut(t, filepath.Join(broken, ".git"), "gitdir: "+filepath.Join(broken, "nowhere")+"\n")
	for _, row := range []struct {
		to   string
		want int
	}{{broken, 2}, {bare, 0}} {
		folder := filepath.Dir(escTestPending(w.Root))
		if err := os.RemoveAll(folder); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(folder), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(row.to, folder); err != nil {
			t.Fatal(err)
		}
		escTestPut(t, escTestPending(w.Root), escTestEntry("## S50 the block", "DECIDED_AUTONOMOUSLY", "why"))
		res := EscResolution(w, []string{"sprint", "50"})
		if res.Exit != row.want || (row.want == 0) != strings.Contains(res.Values["unjudged"], "in no git work tree") {
			t.Errorf("a folder linked to %s: exit %d values %v, want %d", row.to, res.Exit, res.Values, row.want)
		}
	}
}

// Where a core-ambiguity field starts on an inline entry's line cannot be told when a capital that changes
// length as it is made small stands on that line. A capital that keeps its length, a dash and a quotation
// mark change nothing, and neither does such a capital on a line with no such field.
func TestEscInlineFieldAfterACapitalThatChangesLength(t *testing.T) {
	w, _ := escTestStatusWorld(t)
	p := escTestPending(w.Root)
	escTestPut(t, escTestLedger(w.Root, false), "# L\n\n### PC-S1-ALPHA — x\n")
	inline := "S" + "tatus: RESOLVED "
	for _, row := range []struct {
		text string
		want int
	}{
		{"**[AB]** " + inline + "`x` Core ambiguity: none", 0},
		{"**[AB]** " + inline + "— “É” Core ambiguity: none", 0},
		{"**[AB]** " + inline + "`\u212ax`", 0},
		{"**[\u0130AB]** " + inline + "`x` Core ambiguity: none", 2},
		{"**[AB]** " + inline + "`\u212ax` Core ambiguity: none", 2},
		{"**[AB]** " + inline + "\u023a Core ambiguity: PC-S1-ALPHA", 2},
		{"**[AB]** " + inline + "`x` Core ambiguity: PC-S1-ALPHA", 0},
	} {
		escTestPut(t, p, row.text+"\n")
		for name, verb := range map[string]func(base.World, []string) base.Result{"status": EscStatus, "open": EscOpen, "entries": EscEntries} {
			if res := verb(w, []string{p}); res.Exit != row.want {
				t.Errorf("%s of %q: exit %d, want %d", name, row.text, res.Exit, row.want)
			}
		}
	}
}

// Something of the rules file's name that is no plain file is refused; the other layout's file, with a wider
// set, is never read in its place.
func TestEscRulesFileThatIsNoPlainFile(t *testing.T) {
	w, _ := escTestStatusWorld(t)
	p := escTestPending(w.Root)
	escTestPut(t, p, "## 2030-01-01 a\n"+escTestStatus+"BOGUS\n")
	first := escTestRulesPath(w.Root, false)
	escTestPut(t, escTestRulesPath(w.Root, true), strings.ReplaceAll(escTestRules, "HARD_BLOCK", "BOGUS"))
	if res := EscStatus(w, []string{p}); res.Exit != 1 {
		t.Fatalf("both plain files: exit %d, want 1", res.Exit)
	}
	for name, put := range map[string]func() error{
		"a directory":       func() error { return os.Mkdir(first, 0o755) },
		"a link to nowhere": func() error { return os.Symlink(first+".gone", first) },
		"a link to itself":  func() error { return os.Symlink(first, first) },
	} {
		if err := os.RemoveAll(first); err != nil {
			t.Fatal(err)
		}
		if err := put(); err != nil {
			t.Fatal(err)
		}
		if res := EscStatus(w, []string{p}); res.Exit != 2 {
			t.Errorf("%s: exit %d, want 2", name, res.Exit)
		}
	}
	if err := os.RemoveAll(first); err != nil {
		t.Fatal(err)
	}
	if res := EscStatus(w, []string{p}); res.Exit != 0 {
		t.Errorf("the other layout alone: exit %d, want 0", res.Exit)
	}
}

// Standing in a damaged work tree through a link is standing in it: the project's file is not judged instead.
func TestEscStandingThroughALink(t *testing.T) {
	w, _ := escTestStatusWorld(t)
	escTestPut(t, escTestPending(w.Root), "## 2030-01-01 a\n"+escTestStatus+"HARD_BLOCK\n")
	broken, plain, links := t.TempDir(), t.TempDir(), t.TempDir()
	escTestPut(t, filepath.Join(broken, ".git"), "gitdir: "+filepath.Join(broken, "nowhere")+"\n")
	for name, row := range map[string]struct {
		to   string
		want int
	}{"damaged": {broken, 2}, "plain": {plain, 0}} {
		below, link := filepath.Join(row.to, "x"), filepath.Join(links, name)
		if err := os.Mkdir(below, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(below, link); err != nil {
			t.Fatal(err)
		}
		at := escTestStand(t, w, below)
		at.Cwd = link
		if res := EscStatus(at, nil); res.Exit != row.want {
			t.Errorf("%s: exit %d, want %d", name, res.Exit, row.want)
		}
	}
}

// A named transcript that is there and is no plain file is refused, whether or not an entry needs one.
func TestEscTranscriptThatIsNoPlainFile(t *testing.T) {
	w, _, _ := escTestWorld(t)
	p := escTestPending(w.Root)
	folder := t.TempDir()
	for _, entry := range []string{escTestEntry("## S50 a", "RESOLVED", escTestCite), escTestEntry("## S49 a", "RESOLVED", escTestCite)} {
		escTestPut(t, p, entry)
		for _, at := range []string{folder, os.DevNull} {
			if res := EscResolution(w, []string{"sprint", "50", "--transcript", at}); res.Exit != 2 {
				t.Errorf("%s named as the transcript, %q: exit %d, want 2", at, entry, res.Exit)
			}
		}
	}
	if res := EscResolution(w, []string{"sprint", "50", "--transcript", filepath.Join(folder, "gone")}); res.Exit != 0 {
		t.Errorf("no such transcript and no entry in scope: exit %d, want 0", res.Exit)
	}
}

// A place on the search that cannot be looked at refuses: a working directory that cannot be resolved, one
// closed to this user, and a name in the transcript directory that leads into a closed one.
func TestEscPlacesOnTheSearch(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("this user looks into a directory with no permission bits")
	}
	w, _, dir := escTestWorld(t)
	escTestPut(t, escTestPending(w.Root), escTestEntry("## S50 a", "RESOLVED", escTestCite))
	outside := t.TempDir()
	loop, closed, open := filepath.Join(outside, "loop"), filepath.Join(outside, "closed"), filepath.Join(outside, "open")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	escTestPut(t, filepath.Join(closed, "x.jsonl"), "")
	if err := os.Mkdir(open, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(closed, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(closed, 0o755) })
	at := w
	at.Run = func(base.Cmd) base.Out { return base.Out{Exit: 128} }
	for cwd, want := range map[string]int{loop: 2, closed: 2, open: 0} {
		at.Cwd = cwd
		if res := EscResolution(at, []string{"accepted"}); res.Exit != want {
			t.Errorf("standing in %s: exit %d, want %d", filepath.Base(cwd), res.Exit, want)
		}
	}
	if err := os.Remove(filepath.Join(dir, "s.jsonl")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(closed, "x.jsonl"), filepath.Join(dir, "s.jsonl")); err != nil {
		t.Fatal(err)
	}
	if res := EscResolution(w, []string{"sprint", "50", "--dir", dir}); res.Exit != 2 {
		t.Errorf("a transcript that leads into a closed directory: exit %d, want 2", res.Exit)
	}
}

// In a tree with no commit, git says with exit 1 that the branch has no value. A git that fails on that
// question instead has answered nothing.
func TestEscNoCommitIsGitsOwnAnswer(t *testing.T) {
	w, _, _ := escTestWorld(t)
	at := escTestStand(t, w, t.TempDir())
	if out := at.Run(base.Cmd{Argv: []string{"git", "init", "-q", "."}}); out.Err != nil || out.Exit != 0 {
		t.Fatalf("git init: %v %s", out.Err, out.Stderr)
	}
	escTestPut(t, escTestPending(at.Cwd), escTestEntry("## S50 the block", "DECIDED_AUTONOMOUSLY", "why"))
	args := []string{"sprint", "50"}
	if res := EscResolution(at, args); res.Exit != 0 || res.Values["unjudged"] == "" {
		t.Fatalf("no commit yet: exit %d values %v, want 0 and unjudged", res.Exit, res.Values)
	}
	plain := at.Run
	at.Run = func(c base.Cmd) base.Out {
		if c.Argv[len(c.Argv)-2] == "--verify" {
			return base.Out{Exit: 128}
		}
		return plain(c)
	}
	if res := EscResolution(at, args); res.Exit != 2 {
		t.Errorf("a git that fails on the branch's value: exit %d, want 2", res.Exit)
	}
}
