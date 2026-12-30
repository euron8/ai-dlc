package checks

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	escTestSaid   = "ship the blue widget now"
	escTestSaidAt = "2030-01-02T01:00:05Z"
	escTestCite   = "**Operator authorization:** " + escTestSaidAt + " | \"" + escTestSaid + "\""
)

// escTestWorld is a project with the enforcement map the suppression rule reads, the harness declaration the
// citation check reads, and a transcript directory in which the operator said escTestSaid at escTestSaidAt.
func escTestWorld(t *testing.T, opts ...basetest.Option) (w base.World, c *basetest.Control, dir string) {
	t.Helper()
	w, c = suppressWorld(t, opts...)
	return w, c, escTestLay(t, w, c)
}

// escTestWorldToChange is escTestWorld for a test that writes with git there. It has no enforcement map, which is read for an
// entry that suppresses a check, and none of these tests has one; nor have those of escTestCopy and escTestCopyToChange.
func escTestWorldToChange(t *testing.T, why basetest.WhyChange, opts ...basetest.Option) (w base.World, c *basetest.Control, dir string) {
	t.Helper()
	w, c = basetest.WorldToChange(t, why, opts...)
	return w, c, escTestLay(t, w, c)
}

// escTestHard is a project whose one commit holds the escalation file with escTestHardBlock.
var (
	escTestHardBlock = escTestEntry("## S50 the block", "HARD_BLOCK", "why")
	escTestHard      = committed(suppressEsc, escTestHardBlock)
)

// escTestCopy is a copy of a prepared project with what escTestLay lays; escTestCopyToChange is one that the test changes with git.
func escTestCopy(t *testing.T, made *basetest.Prepared) (w base.World, c *basetest.Control, dir string) {
	t.Helper()
	w, c, _ = made.Copy(t)
	return w, c, escTestLay(t, w, c)
}

func escTestCopyToChange(t *testing.T, made *basetest.Prepared, why basetest.WhyChange) (w base.World, c *basetest.Control, dir string) {
	t.Helper()
	w, c, _ = made.CopyToChange(t, why)
	return w, c, escTestLay(t, w, c)
}

// escTestLay gives a project the harness declaration, and its World a HOME and the transcript directory, which it returns.
func escTestLay(t *testing.T, w base.World, c *basetest.Control) (dir string) {
	t.Helper()
	text, err := os.ReadFile("../../../../schemas/harness-origin.json")
	if err != nil {
		t.Fatal(err)
	}
	rel := "core/schemas/harness-origin.json"
	if at, ok := base.InLayout(w.Layout, rel); ok {
		rel = at
	}
	stubPut(t, w, rel, string(text))
	c.SetEnv("TZ", "UTC")
	c.SetEnv("HOME", t.TempDir())
	dir = filepath.Join(t.TempDir(), "sessions")
	line, _ := json.Marshal(map[string]any{"type": "user", "timestamp": "2030-01-02T01:00:05.000Z",
		"message": map[string]any{"role": "user", "content": "yes: " + escTestSaid + ", and tell me after"}})
	escTestPut(t, filepath.Join(dir, "s.jsonl"), string(line)+"\n")
	return dir
}

func escTestRuleNames(res base.Result) string {
	var out []string
	for _, f := range res.Findings {
		out = append(out, f.Rule)
	}
	return strings.Join(out, " ")
}

func TestEscAcceptedVerb(t *testing.T) {
	basetest.Beside(t)
	cases := []struct {
		name string
		text string
		exit int
		vals string
	}{
		{"a resolved entry with a citation", escTestEntry("## S50 a", "RESOLVED", escTestCite), 0, "1 1"},
		{"an overridden entry with a citation", escTestEntry("## story b", "OVERRIDDEN", escTestCite), 0, "1 1"},
		{"the second of two carries it", escTestEntry("## S50 a", "RESOLVED") + escTestEntry("## S50 b", "RESOLVED", escTestCite), 0, "2 1"},
		{"a short quote", escTestEntry("## S50 a", "RESOLVED", "**Operator authorization:** \"yes\""), 1, "1 0"},
		{"no authorization", escTestEntry("## S50 a", "RESOLVED"), 1, "1 0"},
		{"a suppression is not a resolution", escTestEntry("## S50 a", "SUPPRESSED", escTestCite), 1, "0 0"},
		{"an open entry", escTestEntry("## S50 a", "HARD_BLOCK", escTestCite), 1, "0 0"},
		{"a timed decision alone", escTestEntry("## S50 a", "RESOLVED", escTimedLabel+" DP-50-1"), 1, "1 0"},
		{"an empty file", "", 1, "0 0"},
		{"a line that is no text", "## S50 a\xff\n" + escTestStatus + "RESOLVED\n" + escTestCite + "\n", 2, ""},
		{"a wide blank where a field is read", "## S50 a\n" + escTestStatus + "RESOLVED\n\u2003" + escTestCite + "\n", 2, ""},
	}
	for _, c := range cases {
		w, _, _ := escTestWorld(t)
		escTestPut(t, escTestPending(w.Root), c.text)
		res := EscResolution(w, []string{"accepted"})
		got := ""
		if res.Exit != 2 {
			got = res.Values["terminal"] + " " + res.Values["authorized"]
		}
		if res.Exit != c.exit || got != c.vals {
			t.Errorf("%s: exit %d values %q; want %d %q", c.name, res.Exit, got, c.exit, c.vals)
		}
		if (res.Exit == 0) != (res.Values["first"] != "") {
			t.Errorf("%s: exit %d with first %q", c.name, res.Exit, res.Values["first"])
		}
	}

	w, c, _ := escTestWorld(t)
	if res := EscResolution(w, []string{"accepted"}); res.Exit != 1 || !strings.HasPrefix(c.Stdout(), "NONE: ") {
		t.Errorf("no file: exit %d, printed %q", res.Exit, c.Stdout())
	}
	p := escTestPending(w.Root)
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	if res := EscResolution(w, []string{"accepted"}); res.Exit != 2 {
		t.Errorf("a directory in the file's place: exit %d, want 2", res.Exit)
	}
	os.Remove(p)
	if err := os.Symlink(filepath.Join(w.Root, "nowhere"), p); err != nil {
		t.Fatal(err)
	}
	if res := EscResolution(w, []string{"accepted"}); res.Exit != 2 {
		t.Errorf("a link that leads nowhere: exit %d, want 2", res.Exit)
	}
	os.Remove(p)
	escTestPut(t, p, escTestEntry("## S50 a", "RESOLVED", escTestCite))
	if os.Getuid() != 0 {
		os.Chmod(p, 0)
		if res := EscResolution(w, []string{"accepted"}); res.Exit != 2 {
			t.Errorf("a file that cannot be read: exit %d, want 2", res.Exit)
		}
		os.Chmod(p, 0o644)
	}
	// The file is the work tree's own, from any directory inside it.
	sub := filepath.Join(w.Root, "docs", "deep")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	w.Cwd = sub
	if res := EscResolution(w, []string{"accepted"}); res.Exit != 0 {
		t.Errorf("from a directory below the root: exit %d, want 0", res.Exit)
	}
	for _, args := range [][]string{nil, {"accepted", "x"}, {"releases"}, {"releases", "CORE-EDIT"}, {"releases", "AUDIT-PAST", "x"},
		{"releases", "CORE-EDIT", ""}, {"releases", "CORE-EDIT", "a", "b"}, {"sprint"}, {"sprint", "x"}, {"sprint", "50", "--dir"},
		{"sprint", "50", "--dir", "a", "--dir", "b"}, {"sprint", "50", "--escalations"},
		{"sprint", "50", "--escalations", ""}, {"sprint", "50", "--escalations", "a", "--escalations", "b"}, {"sprint", "50", "--other", "a"}, {"other"}} {
		if res := EscResolution(w, args); res.Exit != 2 {
			t.Errorf("arguments %q: exit %d, want 2", args, res.Exit)
		}
	}
}

func TestEscReleasesVerb(t *testing.T) {
	const target = "scripts/x"
	cases := []struct {
		name    string
		text    *string
		archive string // "", "file", "dir"
		exit    int
	}{
		{"no file", nil, "", 1},
		{"a quoted citation releases nothing", escStr(escTestEntry("## S50 a", "RESOLVED", escTestCite)), "", 1},
		{"an entry with neither", escStr(escTestEntry("## S50 a", "RESOLVED")), "", 1},
		{"an open entry naming a decision", escStr(escTestEntry("## S50 a", "HARD_BLOCK", escTimedLabel+" DP-50-1")), "", 1},
		{"an archive that cannot be read", escStr(escTestEntry("## S50 a", "RESOLVED", escTestCite)), "dir", 2},
		{"a line that is no text", escStr("## S50 a\xff\n"), "", 2},
	}
	for _, c := range cases {
		w, _, _ := escTestWorld(t)
		p := escTestPending(w.Root)
		if c.text != nil {
			escTestPut(t, p, *c.text)
		}
		if c.archive == "dir" {
			if err := os.MkdirAll(escArchiveBeside(p), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		res := EscResolution(w, []string{"releases", "CORE-EDIT", target})
		if res.Exit != c.exit || res.Values["decision"] != "" && res.Exit != 0 {
			t.Errorf("%s: exit %d decision %q; want %d", c.name, res.Exit, res.Values["decision"], c.exit)
		}
	}
	// A named decision that no file records is never a yes.
	w, _, _ := escTestWorld(t)
	escTestPut(t, escTestPending(w.Root), escTestEntry("## S50 a", "RESOLVED", escTimedLabel+" DP-50-1"))
	if res := EscResolution(w, []string{"releases", "CORE-EDIT", target}); res.Exit == 0 || res.Values["decision"] != "" {
		t.Errorf("a decision nobody recorded: exit %d decision %q", res.Exit, res.Values["decision"])
	}
}

func TestEscSprintVerb(t *testing.T) {
	basetest.Beside(t)
	forged := "**Operator authorization:** " + escTestSaidAt + " | \"words nobody ever wrote here\""
	far := "**Operator authorization:** 2030-03-01T00:00:00Z | \"" + escTestSaid + "\""
	untimed := "**Operator authorization:** \"" + escTestSaid + "\""
	minute := "**Operator authorization:** 2030-01-02T01:00Z | \"" + escTestSaid + "\""
	farMinute := "**Operator authorization:** 2030-01-02T09:00Z | \"" + escTestSaid + "\""
	cases := []struct {
		name    string
		pending *string
		archive *string
		corpus  string // "dir", "file", "none", "empty", "missing"
		exit    int
		skip    bool
		rules   string
		checked string
	}{
		{"no file and no archive", nil, nil, "dir", 0, true, "", ""},
		{"a blank file and no archive", escStr(" \n\t\n"), nil, "dir", 0, true, "", ""},
		{"a blank file beside an archive", escStr(""), escStr(escTestEntry("## S50 old", "RESOLVED")), "dir", 0, false, "", "0"},
		{"no file beside an archive holding a waiver", nil, escStr(escTestEntry("## S50 old", "SUPPRESSED")), "dir", 1, false, escRuleUncited, "1"},
		{"nothing of this sprint", escStr(escTestEntry("## S49 a", "RESOLVED") + escTestEntry("## S500 b", "RESOLVED") + escTestEntry("## S50 c", "HARD_BLOCK")), nil, "dir", 0, false, "", "0"},
		{"a citation the operator made", escStr(escTestEntry("## S50 a", "RESOLVED", escTestCite)), nil, "dir", 0, false, "", "1"},
		{"the same from one file", escStr(escTestEntry("## S50 a", "RESOLVED", escTestCite)), nil, "file", 0, false, "", "1"},
		{"a citation with no time", escStr(escTestEntry("## s50 a", "OVERRIDDEN", untimed)), nil, "dir", 0, false, "", "1"},
		{"a suppression of this sprint, cited", escStr(escTestEntry("## S50 a", "SUPPRESSED", escTestCite)), nil, "dir", 0, false, "", "1"},
		{"words nobody wrote", escStr(escTestEntry("## S50 a", "RESOLVED", forged)), nil, "dir", 1, false, escRuleUnsaid, "1"},
		{"the words at another time", escStr(escTestEntry("## S50 a", "RESOLVED", far)), nil, "dir", 1, false, escRuleUnsaid, "1"},
		{"a time written to the minute", escStr(escTestEntry("## S50 a", "RESOLVED", minute)), nil, "dir", 0, false, "", "1"},
		{"the words hours from a time written to the minute", escStr(escTestEntry("## S50 a", "RESOLVED", farMinute)), nil, "dir", 1, false, escRuleUnsaid, "1"},
		{"no authorization", escStr(escTestEntry("## S50 a", "RESOLVED")), nil, "dir", 1, false, escRuleUncited, "1"},
		{"a short quote", escStr(escTestEntry("## S50 a", "RESOLVED", "**Operator authorization:** \"yes\"")), nil, "dir", 1, false, escRuleShort, "1"},
		{"a citation and nothing to check it against", escStr(escTestEntry("## S50 a", "RESOLVED", escTestCite)), nil, "none", 1, false, escRuleNoCorpus, "1"},
		{"a directory holding no transcript", escStr(escTestEntry("## S50 a", "RESOLVED", escTestCite)), nil, "empty", 1, false, escRuleNoCorpus, "1"},
		{"a file that is not there", escStr(escTestEntry("## S50 a", "RESOLVED", escTestCite)), nil, "missing", 1, false, escRuleNoCorpus, "1"},
		{"one good and one bad", escStr(escTestEntry("## S50 a", "RESOLVED", escTestCite) + escTestEntry("## S50 b", "RESOLVED", forged)), nil, "dir", 1, false, escRuleUnsaid, "2"},
		{"a resolved entry in the archive is out of scope", escStr(escTestEntry("## S50 a", "RESOLVED", escTestCite)), escStr(escTestEntry("## S50 old", "RESOLVED")), "dir", 0, false, "", "1"},
		{"a waiver in the archive is in scope", escStr(escTestEntry("## S50 a", "RESOLVED", escTestCite)), escStr(escTestEntry("## S50 old", "SUPPRESSED", forged)), "dir", 1, false, escRuleUnsaid, "2"},
		{"an archive that is no text", escStr(escTestEntry("## S50 a", "RESOLVED", escTestCite)), escStr("## S50 old\xff\n"), "dir", 2, false, "", ""},
		{"a file that is no text", escStr("## S50 a\xff\n"), nil, "dir", 2, false, "", ""},
		{"a lead interpretation answered in free text", escStr(escTestEntry("## S50 a", "RESOLVED", "**Decision/Question:** LR-S50-3 (lead interpretation) -- confirm, keep it", escTestCite)), nil, "dir", 1, false, escRuleInterpretation, "1"},
		{"a timed decision nobody recorded", escStr(escTestEntry("## S50 a", "RESOLVED", escTimedLabel+" DP-50-1")), nil, "dir", -1, false, "", "1"},
	}
	for _, c := range cases {
		w, ctl, dir := escTestWorld(t)
		p := escTestPending(w.Root)
		if c.pending != nil {
			escTestPut(t, p, *c.pending)
		}
		if c.archive != nil {
			escTestPut(t, escArchiveBeside(p), *c.archive)
		}
		args := []string{"sprint", "S50"}
		switch c.corpus {
		case "dir":
			args = append(args, "--dir", dir)
		case "file":
			args = append(args, "--transcript", filepath.Join(dir, "s.jsonl"))
		case "empty":
			args = append(args, "--dir", t.TempDir())
		case "missing":
			args = append(args, "--transcript", filepath.Join(dir, "absent.jsonl"))
		}
		res := EscResolution(w, args)
		if c.exit == -1 {
			// Whatever the timed-decision check says of a decision no file records, it is not a pass.
			if res.Exit == 0 || res.Values["timed"] != "0" {
				t.Errorf("%s: exit %d timed %q", c.name, res.Exit, res.Values["timed"])
			}
			continue
		}
		if res.Exit != c.exit || (res.Status == "SKIP") != c.skip || escTestRuleNames(res) != c.rules {
			t.Errorf("%s: exit %d status %q rules %q; want %d skip=%v %q\n%s%s", c.name, res.Exit, res.Status, escTestRuleNames(res), c.exit, c.skip, c.rules, ctl.Stdout(), ctl.Stderr())
		}
		if c.checked != "" && res.Values["checked"] != c.checked {
			t.Errorf("%s: checked %q, want %q", c.name, res.Values["checked"], c.checked)
		}
		for _, f := range res.Findings {
			if f.Line < 1 || f.Path != p && f.Path != escArchiveBeside(p) {
				t.Errorf("%s: a finding without its file and line: %+v", c.name, f)
			}
		}
	}
}

// TestEscSprintNamedFile: a named escalation file is the one judged, also in a project below the top of its
// repository; with none named it is the one of the work tree.
func TestEscSprintNamedFile(t *testing.T) {
	const rel = "docs/" + "escalations/pending" + ".md"
	nested := func() (w base.World, ctl *basetest.Control, dir, top string) {
		w, ctl, dir = escTestWorld(t, basetest.In("below"))
		top, w.Root = w.Root, w.Cwd
		if err := os.Rename(top+"/core", w.Root+"/core"); err != nil {
			t.Fatal(err)
		}
		return w, ctl, dir, top
	}
	bad, good := escTestEntry("## S50 a", "RESOLVED"), escTestEntry("## S50 a", "RESOLVED", escTestCite)
	for _, r := range []struct {
		name       string
		top, below string // the two files; "" is none
		file       string // "" names none
		exit       int
		status     string
	}{
		{"named, unauthorized, and none at the top", "", bad, rel, 1, ""},
		{"named, unauthorized, and a good one at the top", good, bad, rel, 1, ""},
		{"named, authorized, and a bad one at the top", bad, good, rel, 0, ""},
		{"named and not there, and a bad one at the top", bad, "", rel, 0, "SKIP"},
		{"none named, and a bad one at the top", bad, good, "", 1, ""},
		{"none named, and none at the top", "", bad, "", 0, "SKIP"},
		{"a directory", "", bad, "docs", 2, ""},
	} {
		w, ctl, dir, top := nested()
		for at, text := range map[string]string{top: r.top, w.Root: r.below} {
			if text != "" {
				escTestPut(t, escTestPending(at), text)
			}
		}
		args := []string{"sprint", "50", "--dir", dir}
		if r.file != "" {
			args = append(args, "--escalations", r.file)
		}
		if res := EscResolution(w, args); res.Exit != r.exit || res.Status != r.status {
			t.Errorf("%s: %+v\n%s%s", r.name, res, ctl.Stdout(), ctl.Stderr())
		}
	}
	// The history asked for a relabel is the named file's.
	w, ctl, dir, _ := nested()
	escTestPut(t, escTestPending(w.Root), escTestEntry("## S50 a", "HARD_BLOCK"))
	basetest.EmptyAtToChange(t, w, w.Root, basetest.OnlyThisTest)
	stubCommit(t, w)
	escTestPut(t, escTestPending(w.Root), escTestEntry("## S50 a", "DECIDED_AUTONOMOUSLY"))
	if res := EscResolution(w, []string{"sprint", "50", "--escalations", rel, "--dir", dir}); res.Exit != 1 || escTestRuleNames(res) != escRuleRelabel {
		t.Errorf("a relabel in the named file: %+v\n%s%s", res, ctl.Stdout(), ctl.Stderr())
	}
}

func TestEscSprintVerbValues(t *testing.T) {
	w, ctl, dir := escTestWorld(t)
	untimed := "**Operator authorization:** \"" + escTestSaid + "\""
	escTestPut(t, escTestPending(w.Root), escTestEntry("## S50 a", "RESOLVED", escTestCite)+escTestEntry("## S50 b", "SUPPRESSED", untimed))
	res := EscResolution(w, []string{"sprint", "50", "--dir", dir})
	if res.Exit != 0 || res.Values["checked"] != "2" || res.Values["suppressed"] != "1" || res.Values["timed"] != "0" ||
		res.Values["unbounded"] != "1" || res.Values["relabelled"] != "0" || res.Values["unjudged"] != "" || res.Values["corpus"] == "" {
		t.Errorf("exit %d values %v", res.Exit, res.Values)
	}
	if !strings.Contains(ctl.Stdout(), "PASS: all 2 S50 escalation(s)") || !strings.Contains(ctl.Stdout(), "unbounded-citation: 1 ") {
		t.Errorf("printed %q", ctl.Stdout())
	}
}

func TestEscSprintSuppressionsInForce(t *testing.T) {
	// A waiver of an earlier sprint that is still in force is judged at this gate; one whose lifetime is
	// over is not. suppressEntry's own citation is five letters: in scope, it is refused as too short.
	const at = "2029-01-01T00:00:00Z"
	live := suppressEntry("S49 live waiver", "5", "3", at)
	over := suppressEntry("S49 waiver that ran out", "5", "0", at)
	for name, c := range map[string]struct {
		text  string
		exit  int
		rules string
	}{
		"in force":            {live, 1, escRuleShort},
		"out of its lifetime": {over, 0, ""},
		"both":                {over + live, 1, escRuleShort},
	} {
		w, ctl, dir := escTestWorld(t)
		stubPut(t, w, suppressLedger, "")
		escTestPut(t, escTestPending(w.Root), c.text)
		res := EscResolution(w, []string{"sprint", "50", "--dir", dir})
		if res.Exit != c.exit || escTestRuleNames(res) != c.rules {
			t.Errorf("%s: exit %d rules %q; want %d %q\n%s%s", name, res.Exit, escTestRuleNames(res), c.exit, c.rules, ctl.Stdout(), ctl.Stderr())
		}
	}
	// In force, with the operator's own words: a pass that counts it as a suppression.
	w, _, dir := escTestWorld(t)
	stubPut(t, w, suppressLedger, "")
	good := strings.Replace(live, "\"go on\" "+at, escTestSaidAt+" | \""+escTestSaid+"\"", 1)
	escTestPut(t, escTestPending(w.Root), good)
	res := EscResolution(w, []string{"sprint", "50", "--dir", dir})
	if res.Exit != 0 || res.Values["checked"] != "1" || res.Values["suppressed"] != "1" {
		t.Errorf("in force and cited: exit %d values %v", res.Exit, res.Values)
	}
	// In force in the archive.
	w, _, dir = escTestWorld(t)
	stubPut(t, w, suppressLedger, "")
	escTestPut(t, escTestPending(w.Root), escTestEntry("## S50 a", "RESOLVED", escTestCite))
	escTestPut(t, escArchiveBeside(escTestPending(w.Root)), live)
	res = EscResolution(w, []string{"sprint", "50", "--dir", dir})
	if res.Exit != 1 || escTestRuleNames(res) != escRuleShort || res.Findings[0].Path != escArchiveBeside(escTestPending(w.Root)) {
		t.Errorf("in force in the archive: exit %d findings %+v", res.Exit, res.Findings)
	}
	// Whether it is in force could not be read: no verdict.
	w, _, dir = escTestWorld(t)
	stubPut(t, w, suppressLedger, "")
	escTestPut(t, escTestPending(w.Root), live)
	stubPut(t, w, suppressLedger, "this is no metrics row\n")
	if res := EscResolution(w, []string{"sprint", "50", "--dir", dir}); res.Exit != 2 {
		t.Errorf("gate metrics that cannot be read: exit %d, want 2", res.Exit)
	}
	// The same broken metrics beside a file that holds no suppression field: nothing is owed, so it is judged.
	w, _, dir = escTestWorld(t)
	stubPut(t, w, suppressLedger, "")
	escTestPut(t, escTestPending(w.Root), escTestEntry("## S50 a", "RESOLVED", escTestCite))
	stubPut(t, w, suppressLedger, "this is no metrics row\n")
	if res := EscResolution(w, []string{"sprint", "50", "--dir", dir}); res.Exit != 0 {
		t.Errorf("broken metrics with no suppression to ask about: exit %d, want 0", res.Exit)
	}
}

func TestEscSprintRelabel(t *testing.T) {
	basetest.Beside(t)
	hard := escTestHardBlock
	own := escTestEntry("## S50 the block", "DECIDED_AUTONOMOUSLY", "why")
	run := func(w base.World) base.Result { return EscResolution(w, []string{"sprint", "50"}) }

	// Committed as a hard block, now the lead's own call.
	w, ctl, _ := escTestCopyToChange(t, escTestHard, basetest.BetweenRuns)
	p := escTestPending(w.Root)
	if res := run(w); res.Exit != 0 || res.Values["relabelled"] != "0" {
		t.Errorf("still a hard block: exit %d values %v", res.Exit, res.Values)
	}
	escTestPut(t, p, own)
	res := run(w)
	if res.Exit != 1 || escTestRuleNames(res) != escRuleRelabel || res.Values["relabelled"] != "1" || res.Findings[0].Line != 1 || res.Values["unjudged"] != "" {
		t.Errorf("relabelled in the work tree: exit %d findings %+v values %v\n%s", res.Exit, res.Findings, res.Values, ctl.Stderr())
	}
	stubCommit(t, w)
	if res := run(w); res.Exit != 1 || res.Values["relabelled"] != "1" {
		t.Errorf("relabelled and committed: exit %d values %v", res.Exit, res.Values)
	}
	// The variables a git hook exports, naming another repository, change nothing.
	elsewhere, _ := filepath.EvalSymlinks(t.TempDir())
	basetest.EmptyAt(t, w, elsewhere)
	hooked := func() []string {
		return append(basetest.CleanEnv(), "GIT_DIR="+filepath.Join(elsewhere, ".git"), "GIT_WORK_TREE="+elsewhere, "GIT_REFERENCE_BACKEND=files://"+filepath.Join(elsewhere, ".git"))
	}
	plain := w.Run
	w.Run = base.OSRunEnv(w.Cwd, hooked)
	if out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"git", "rev-parse", "--show-toplevel"}}); strings.TrimRight(string(out.Stdout), "\n") != elsewhere {
		t.Fatalf("the control: a git with the variables left in answers %q, want the other repository %q", out.Stdout, elsewhere)
	}
	if res := run(w); res.Exit != 1 || res.Values["relabelled"] != "1" {
		t.Errorf("with git variables set: exit %d values %v", res.Exit, res.Values)
	}
	w.Run = plain

	// Never committed as hard.
	w, _, _ = escTestWorldToChange(t, basetest.OnlyThisTest)
	p = escTestPending(w.Root)
	escTestPut(t, p, own)
	stubCommit(t, w)
	if res := run(w); res.Exit != 0 || res.Values["relabelled"] != "0" || res.Values["unjudged"] != "" {
		t.Errorf("never a hard block: exit %d values %v", res.Exit, res.Values)
	}
	// Another sprint's relabel is not this gate's.
	w, _, _ = escTestWorldToChange(t, basetest.OnlyThisTest)
	p = escTestPending(w.Root)
	escTestPut(t, p, strings.Replace(hard, "S50", "S49", 1))
	stubCommit(t, w)
	escTestPut(t, p, strings.Replace(own, "S50", "S49", 1))
	if res := run(w); res.Exit != 0 || res.Values["relabelled"] != "0" {
		t.Errorf("another sprint's entry: exit %d values %v", res.Exit, res.Values)
	}
	// The heading held twice: which one was hard cannot be said, so neither is a finding, and the run says so.
	w, ctl, _ = escTestCopy(t, escTestHard)
	p = escTestPending(w.Root)
	escTestPut(t, p, own+own)
	if res := run(w); res.Exit != 0 || res.Values["relabelled"] != "0" || !strings.Contains(res.Values["unjudged"], "held twice") || !strings.Contains(ctl.Stderr(), "held twice") {
		t.Errorf("a heading held twice: exit %d values %v stderr %q", res.Exit, res.Values, ctl.Stderr())
	}
	// A file with no committed version: the check says it judged nothing, and fails nothing.
	w, ctl, _ = escTestWorld(t)
	p = escTestPending(w.Root)
	escTestPut(t, p, own)
	res = run(w)
	if res.Exit != 0 || !strings.HasPrefix(res.Values["unjudged"], "relabel: ") || ctl.Stderr() == "" {
		t.Errorf("no committed version: exit %d values %v stderr %q", res.Exit, res.Values, ctl.Stderr())
	}
	// No own-call entry of this sprint: the history is not read at all.
	w, _, _ = escTestWorld(t)
	escTestPut(t, escTestPending(w.Root), hard)
	if res := run(w); res.Exit != 0 || res.Values["unjudged"] != "" {
		t.Errorf("no own-call entry: exit %d values %v", res.Exit, res.Values)
	}
}

func TestEscInstalledLayout(t *testing.T) {
	w, _, dir := escTestWorld(t, basetest.Installed())
	stubPut(t, w, suppressLedger, "")
	escTestPut(t, escTestPending(w.Root), escTestEntry("## S50 a", "RESOLVED", escTestCite)+suppressEntry("S49 live waiver", "5", "3", "2029-01-01T00:00:00Z"))
	res := EscResolution(w, []string{"sprint", "50", "--dir", dir})
	if res.Exit != 1 || escTestRuleNames(res) != escRuleShort || res.Values["checked"] != "2" {
		t.Errorf("installed layout: exit %d rules %q values %v", res.Exit, escTestRuleNames(res), res.Values)
	}
}

func TestEscGitThatCannotStart(t *testing.T) {
	own := escTestEntry("## S50 the block", "DECIDED_AUTONOMOUSLY", "why")
	w, _, _ := escTestWorldToChange(t, basetest.OnlyThisTest)
	escTestPut(t, escTestRulesPath(w.Root, false), escTestRules)
	p := escTestPending(w.Root)
	escTestPut(t, p, escTestEntry("## S50 a", "RESOLVED", escTestCite)+own)
	stubCommit(t, w)
	if res := EscResolution(w, []string{"accepted"}); res.Exit != 0 {
		t.Fatalf("with git: exit %d, want 0", res.Exit)
	}
	if res := EscStatus(w, nil); res.Exit != 0 {
		t.Fatalf("with git, the status verb with no argument: exit %d, want 0", res.Exit)
	}
	plain := w.Run
	w.Run = func(base.Cmd) base.Out { return base.Out{Exit: -1, Err: errors.New("no git")} }
	for _, args := range [][]string{{"accepted"}, {"releases", "CORE-EDIT", "x"}, {"sprint", "50"}} {
		if res := EscResolution(w, args); res.Exit != 2 {
			t.Errorf("%q with no git to start: exit %d, want 2", args, res.Exit)
		}
	}
	if res := EscStatus(w, nil); res.Exit != 2 {
		t.Errorf("the status verb with no argument and no git to start: exit %d, want 2", res.Exit)
	}
	if res := EscStatus(w, []string{p}); res.Exit != 0 {
		t.Errorf("the status verb on a named file starts no git: exit %d, want 0", res.Exit)
	}
	// The history alone cannot be read: each of its three commands in turn.
	for _, word := range []string{"--is-shallow-repository", "-1", "-p"} {
		w.Run = func(c base.Cmd) base.Out {
			for _, a := range c.Argv {
				if a == word {
					return base.Out{Exit: -1, Err: base.ErrTimeout}
				}
			}
			return plain(c)
		}
		if res := EscResolution(w, []string{"sprint", "50"}); res.Exit != 2 {
			t.Errorf("git stopped at %q: exit %d, want 2", word, res.Exit)
		}
	}
	w.Run = plain
	if res := EscResolution(w, []string{"sprint", "50"}); res.Exit == 2 {
		t.Errorf("with git back: exit 2")
	}
}
