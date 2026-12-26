package hooks

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const remedFence = "```"

// A path under a scan root of the project is no product code; with the grammar gone the check runs without them.
func TestRemedScanRoots(t *testing.T) {
	remedBoth(t, func(t *testing.T, opts ...basetest.Option) {
		b := remedNew(t, opts...)
		b.put(b.transcript, remedMarker(remedSkill))
		b.deny("before there is a grammar", "specs/a.md", nil)
		dir := "core/skills/" + remedSkill + "/"
		if b.w.Layout == base.Installed {
			dir = ".claude/skills/" + remedSkill + "/"
		}
		b.put(dir+"artifact-path-grammar"+".md", remedFence+"scan-roots\nspecs\ndocs\n"+remedFence+"\n")
		if roots, err := base.ArtifactScanRoots(b.w, b.w.Root, ""); err != nil || len(roots) != 2 {
			t.Fatalf("the test's grammar is not read: %q %v", roots, err)
		}
		b.allow("under a scan root", "specs/a.md")
		b.deny("beside it", "specsx/a.md", nil)
		b.deny("the other product code", "src/a.py", nil)
	})
}

// A corpus of one transcript, a decision on a suppression, and no transcript at all.
func TestRemedCitationSources(t *testing.T) {
	asked := ""
	released := false
	basetest.Stub(t, record.DecVerifyVerb, func(w base.World, args []string) base.Result {
		asked = strings.Join(args, " ")
		if released {
			return base.Result{Values: map[string]string{"outcome": record.DecReleased}}
		}
		return base.Result{Exit: 1}
	})
	b := remedNew(t)
	b.verdict(remedPass1, remedFail("core", "3a"), true)
	b.escalate(remedEntryText("one", "SUPPRESSED", "[core] 3a", remedQuoted(remedAt, remedSaid)))
	// The directory lists no transcript under a transcript's name: the one named is read by itself.
	alone := filepath.Join(t.TempDir(), "session.txt")
	b.put(alone, remedUser(remedAt, remedSaid))
	by := func(p string) func(*Payload) { return func(x *Payload) { x.TranscriptPath = p } }
	b.allow("one transcript by its name", remedArch, by(alone))
	b.deny("none", remedArch, []string{"unverified-citation:1"}, by(""))
	b.deny("one that is not there", remedArch, []string{"unverified-citation:1"}, by(filepath.Join(t.TempDir(), "x")))
	b.deny("too little time", remedArch, []string{"out-of-time", "THE VERIFICATION RAN OUT OF TIME"}, remedLeft(b, remedReadTime-1))

	timed := "## one\n**S" + "tatus:** SUPPRESSED\n**Suppresses:** [core] 3a\n**Expires after:** 1\n**Timed decision:** DP-7-1\n## d\n**Veto window:** DP-7-1\n**Proceeds at:** 2030-01-01 10:00\n"
	b.escalate(timed)
	b.deny("a decision that was not released", remedArch, nil)
	if asked == "" {
		t.Fatal("the entry is not one the suppression reader lists, so the decision was never asked for")
	}
	if !strings.Contains(asked, "--release ENTRY ## one --") || !strings.Contains(asked, "--dir "+filepath.Dir(b.transcript)) {
		t.Errorf("asked: %s", asked)
	}
	released = true
	b.allow("one that was", remedArch)
	b.allow("one that was, one transcript", remedArch, by(alone))
	if !strings.Contains(asked, "--transcript "+alone) {
		t.Errorf("asked: %s", asked)
	}
	// The hook ends a line at a NUL, so a decision judged from a file that holds one releases nothing.
	for _, p := range append(record.DecPendingPaths(b.w)[1:], record.HistoryRequestsPath(b.w), record.HistoryAnswersPath(b.w)) {
		b.put(p, "a line\x00its end\n")
		b.deny("a NUL in "+filepath.Base(p), remedArch, nil)
		b.put(p, "a line, its end\n")
		b.allow("no NUL in "+filepath.Base(p), remedArch)
	}
	if p := record.HistoryAnswersPath(b.w); os.Getuid() != 0 {
		if err := os.Chmod(p, 0); err != nil {
			t.Fatal(err)
		}
		b.deny("a history that cannot be read", remedArch, nil)
		if err := os.Chmod(p, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// A waiver on a timed decision asks with the entry's name.
	v := remedNew(t)
	v.verdict(remedPass1, remedFail("core", "4=S7 let it"), true)
	v.escalate("## S7 let it\n**S" + "tatus:** OVERRIDDEN\n**Timed decision:** DP-7-2\n## d\n**Veto window:** DP-7-2\n**Proceeds at:** 2030-01-01 10:00\n")
	asked = ""
	v.allow("a waiver whose decision was released", remedArch)
	if !strings.Contains(asked, "DP-7-2 --release ENTRY S7 let it --") {
		t.Errorf("asked for the waiver: %s", asked)
	}
	released = false
	v.deny("a waiver whose decision was not", remedArch, nil)
}

// What cannot be read on the way to a lift lifts nothing, and what cannot be read on the way to a deny denies
// nothing.
func TestRemedUnreadable(t *testing.T) {
	basetest.Beside(t)
	if os.Getuid() == 0 {
		t.Skip("root reads everything")
	}
	shut := func(b *remedBox, p string) {
		if err := os.Chmod(b.path(p), 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(b.path(p), 0o755) })
	}
	b := remedNew(t)
	b.verdict(remedPass1, remedFail("core", "3a"), true)
	b.verdict(remedPass2, remedFail("core"), false)
	b.deny("before", remedArch, nil)
	shut(b, remedState+remedGateDir+".verdict-writes.jsonl")
	b.allow("the ledger: the clean pass is taken at its word", remedArch)
	b.put(record.SpawnLedgerPath(b.w), `{"ts":"2030-01-01T00:00:00Z","role":"dev"}`+"\n")
	b.allow("one ledger of the two", remedArch)

	b = remedNew(t)
	b.verdict(remedPass1, remedFail("core", "3a"), true)
	shut(b, remedState+remedGateDir+remedPass1+remedVerdictSuffix)
	b.allow("the newest pass", remedArch)
	if !strings.Contains(b.flow(), "GATE_STATE_UNADJUDICABLE") {
		t.Error("the flow log does not say so")
	}

	b = remedNew(t)
	b.verdict(remedPass1, remedFail("core", "3a"), true)
	repair := remedState + remedGateDir + remedPass1 + ".repair.md"
	b.put(repair, remedRepairText(remedPass1, remedWho, "3a"))
	shut(b, b.transcript)
	b.allow("the transcript: the record stands on its structure", remedArch)
	b.put(repair, remedRepairText(remedPass1, remedWho, "3a"))
	shut(b, repair)
	b.deny("the repair record", remedArch, nil)

	b = remedNew(t)
	b.verdict(remedPass1, remedFail("core", "3a"), true)
	b.escalate(remedEntryText("one", "SUPPRESSED", "[core] 3a", remedQuoted(remedAt, remedSaid)))
	alone := filepath.Join(t.TempDir(), "session.txt")
	b.put(alone, remedUser(remedAt, remedSaid))
	by := func(p *Payload) { p.TranscriptPath = alone }
	b.allow("the operator's words", remedArch, by)
	shut(b, alone)
	b.deny("in a transcript that cannot be read", remedArch, []string{"unverified-citation:1"}, by)

	c := remedNew(t)
	c.verdict(remedPass1, remedFail("core", "4=S7 let it"), true)
	c.escalate(remedEntryText("S7 let it", "OVERRIDDEN", "", remedQuoted(remedAt, remedSaid)))
	shut(c, remedPending)
	c.deny("the escalation file", remedArch, []string{"No SUPPRESSED carve-out was applied (refused: "})
}

// A repair record in a sprint's directory for a pass that names no sprint, and one good record after a bad one.
func TestRemedRepairSearch(t *testing.T) {
	basetest.Beside(t)
	b := remedNew(t)
	b.verdict(remedPass1, `{"catalog":"core","verdicts":[{"check_id":"3a","verdict":"FAIL"}]}`, true)
	planned := remedState + remedPlanning
	b.put(planned+"s1/gate-a-repair-p1"+".md", remedRepairText(remedPass1, "remediator", "3a"))
	b.put(planned+"x7/gate-b-repair-p1"+".md", remedRepairText(remedPass1, remedWho, "3a"))
	b.deny("a role's name, and a directory of no sprint", remedArch, nil)
	b.put(planned+"s2/gate-c-repair-p1"+".md", remedRepairText(remedPass1, remedWho, "3a"))
	b.allow("a good one after it", remedArch)

	c := remedNew(t)
	c.verdict(remedPass1, remedFail("core", "3a"), true)
	c.put(planned+"s5/gate-a-repair-p1"+".md", "x")
	c.put(planned+"s6/gate-a-repair-p1"+".md", "x")
	c.put(planned+"s6/gate-b-repair-p1"+".md", "x")
	c.put(planned+"s7/gate-a-repair-p1"+".md", remedRepairText(remedPass1, "remediator", "3a"))
	c.deny("earlier sprints", remedArch, nil)
	if f := c.flow(); !strings.Contains(f, "is not an agent id") || !strings.Contains(f, "; older sprint directories not searched: 2") {
		t.Errorf("the flow log: %s", f)
	}
}

// The forms of a repair record's two fields, read by the one reader of them.
func TestRemedRepairForms(t *testing.T) {
	basetest.Beside(t)
	const who, checks = "remediator_agent_id", "repaired_checks"
	beside := remedState + remedGateDir + remedPass1 + ".repair.md"
	for name, c := range map[string]struct {
		text  string
		lifts bool
		why   string
	}{
		"a list on one line":              {who + ": " + remedWho + "\n" + checks + ": [\"4\", '3a']\n", true, ""},
		"a bullet before the label":       {"- " + who + ": " + remedWho + "\n  - " + checks + ": 4,3a\n", true, ""},
		"emphasis around both":            {"- **" + who + ":** `" + remedWho + "`\n- **" + checks + "**: **3a**\n", true, ""},
		"a part of an id":                 {who + ": " + remedWho + "\n" + checks + ": 3, a, 3ab, 13a\n", false, "names none of the live FAILs"},
		"a list on the lines below":       {who + ": " + remedWho + "\n" + checks + ":\n  - 3a\n", false, "names none of the live FAILs"},
		"the first line of a label holds": {who + ": " + remedWho + "\n" + checks + ": 4\n" + checks + ": 3a\n", false, "names none of the live FAILs"},
		"a word before the label":         {"the " + who + ": " + remedWho + "\n" + checks + ": 3a\n", false, "no remediator_agent_id"},
		"a label in capitals":             {strings.ToUpper(who) + ": " + remedWho + "\n" + checks + ": 3a\n", false, "no remediator_agent_id"},
		"a byte that is not UTF-8":        {"\xff\n" + who + ": " + remedWho + "\n" + checks + ": 3a\n", false, "the record is not UTF-8 text"},
		"a NUL before the check":          {who + ": " + remedWho + "\n" + checks + ": 9\x00, 3a\n", false, "the record holds a NUL"},
		"a wide space before a label":     {"\u00a0" + who + ": bogus\n" + who + ": " + remedWho + "\n" + checks + ": 3a\n", false, "after a space that is not a plain one"},
		"the same in a bullet":            {who + ": " + remedWho + "\n- \u00a0**" + checks + "**: 9\n" + checks + ": 3a\n", false, "after a space that is not a plain one"},
		"a wide space elsewhere":          {"a\u00a0" + who + ": x\n" + who + ": " + remedWho + "\n" + checks + ": 3a\n", true, ""},
	} {
		b := remedNew(t)
		b.verdict(remedPass1, remedFail("core", "3a"), true)
		b.put(beside, "gate_nonce: "+remedPass1+"\n"+c.text)
		if c.lifts {
			b.allow(name, remedArch)
			continue
		}
		b.deny(name, remedArch, nil)
		if !strings.Contains(b.flow(), c.why) {
			t.Errorf("%s: the flow log does not say %q: %s", name, c.why, b.flow())
		}
	}
}

// A name that holds a line end is printed quoted, so it writes no line of its own.
func TestRemedShownNames(t *testing.T) {
	basetest.Beside(t)
	b := remedNew(t)
	b.verdict(remedPass1, remedFail("core", "3a"), true)
	odd := "docs/a\n-- FORGED"
	said := b.deny("an odd name", odd, []string{`docs/a\n-- FORGED`})
	if strings.Contains(said, "\n-- FORGED") || strings.Contains(b.flow(), "\n-- FORGED") {
		t.Errorf("a name wrote a line: %s\n%s", said, b.flow())
	}
}

// Nor do a pass's name, a session's id or an agent's id write a line or a control character of their own.
func TestRemedShownValues(t *testing.T) {
	basetest.Beside(t)
	b := remedNew(t)
	b.verdict("x\n## 2030 -- FORGED\n- y-20300102T010000Z", remedFail("core", "3a"), true)
	b.verdict(remedPass1, remedFail("core", "3a"), true)
	b.verdict(remedPass2, remedFail("core"), false)
	b.put(remedState+remedGateDir+remedPass1+".repair.md", remedRepairText(remedPass1, "bad\x1b[2J", "3a"))
	odd := func(p *Payload) { p.SessionID = "s\n## 2030 -- FORGED" }
	b.deny("a session's id", remedArch, nil, odd)
	os.Remove(b.path(remedState + remedGateDir + remedPass1 + remedVerdictSuffix))
	b.deny("a pass's name", remedArch, nil)
	if f := b.flow(); strings.Contains(f, "\n## 2030 --") || strings.Contains(f, "\x1b") || strings.Count(f, `\n## 2030 -- FORGED`) < 2 || !strings.Contains(f, `bad\x1b[2J`) {
		t.Errorf("the flow log: %q", f)
	}
}

// One verdict file that cannot be looked at is no pass, and the others are still judged; a gate directory that
// cannot be read refuses nothing and is logged.
func TestRemedGateDirectory(t *testing.T) {
	basetest.Beside(t)
	if os.Getuid() == 0 {
		t.Skip("root reads everything")
	}
	b := remedNew(t)
	b.verdict(remedPass1, remedFail("core", "3a"), true)
	shut := b.path("shut")
	if err := os.MkdirAll(shut, 0o755); err != nil {
		t.Fatal(err)
	}
	b.put("shut/v", remedFail("core"))
	if err := os.Symlink(filepath.Join(shut, "v"), b.path(remedState+remedGateDir+remedPass2+remedVerdictSuffix)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(shut, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(shut, 0o755) })
	b.deny("a newer verdict that cannot be looked at", remedArch, []string{remedPass1})

	gate := b.path(remedState + strings.TrimSuffix(remedGateDir, "/"))
	if err := os.Chmod(gate, 0o311); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(gate, 0o755) })
	b.allow("a gate directory that cannot be listed", remedArch)
	if !strings.Contains(b.flow(), "The gate directory cannot be read") {
		t.Errorf("the flow log: %s", b.flow())
	}
}

// A directory of the project that may be entered and not listed hides no link: a guarded file reached through a
// link below it is held.
func TestRemedUnlisted(t *testing.T) {
	basetest.Beside(t)
	if os.Getuid() == 0 {
		t.Skip("root lists everything")
	}
	b := remedNew(t)
	b.verdict(remedPass1, remedFail("core", "3a"), true)
	b.put("docs/x.md", "x")
	b.put("a/b/c/y.txt", "y")
	b.put("a/b/c/d/z.txt", "z")
	for link, to := range map[string]string{"a/b/up": "../../docs", "a/b/abs": b.path("docs"), "a/b/two": "up", "a/b/loop": "loop",
		"a/b/in": "c/d", "a/b/c/deep": "../../../docs"} {
		if err := os.Symlink(to, b.path(link)); err != nil {
			t.Fatal(err)
		}
	}
	files := []string{"a/b/up/x.md", "a/b/abs/new.md", "a/b/two/x.md", "a/b/c/../up/x.md", "a/b/in/../deep/x.md"}
	for _, f := range files {
		b.deny("listed", f, nil)
	}
	if err := os.Chmod(b.path("a"), 0o311); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(b.path("a"), 0o755) })
	for _, f := range files {
		b.deny("not listed", f, nil)
	}
	for _, f := range []string{"a/b/c/y.txt", "a/b/loop/y.txt"} {
		b.allow("not listed", f)
	}
}

// A disk that opens a name under another spelling: the guarded directories, the escalation record and the project's
// own root are known by either.
func TestRemedOtherSpellings(t *testing.T) {
	basetest.Beside(t)
	b := remedNew(t)
	b.put("Docs/x.md", "x")
	if _, err := os.Stat(b.path("docs/x.md")); err != nil {
		t.Skip("this disk opens a name by its stored spelling alone")
	}
	b.put("Docs/escalations/other.md", "x")
	b.verdict(remedPass1, remedFail("core", "3a"), true)
	b.put(record.TranscriptSubagentMetaPath(b.transcript, "r1"), `{"customAgentType":"remediator"}`)
	for link, to := range map[string]string{"n": "docs", "e": "docs/escalations"} {
		if err := os.Symlink(to, b.path(link)); err != nil {
			t.Fatal(err)
		}
	}
	b.deny("a link whose text is a guarded name", "n/x.md", nil)
	b.deny("the record, not there yet, by a link's text", "e/pending.md", nil, remedAgentCallOf("r1"))

	c := remedNew(t)
	c.put("docs/escalations/other.md", "x")
	c.put(record.TranscriptSubagentMetaPath(c.transcript, "r1"), `{"customAgentType":"remediator"}`)
	c.deny("the record, not there yet, by its stored directory", "DOCS/escalations/pending.md", nil, remedAgentCallOf("r1"))
	c.put(c.transcript, remedMarker(remedSkill))
	c.w.Root = filepath.Join(strings.ToUpper(filepath.Dir(c.w.Root)), filepath.Base(c.w.Root))
	c.deny("the project's root", "src/a.py", nil)
	run := c.w.Run
	c.w.Run = func(base.Cmd) base.Out { return base.Out{Exit: 128, Err: errors.New("no git")} }
	c.deny("the project's root, git failing", "src/a.py", nil)
	c.w.Run = run
	c.allow("the project's root, a file that is no product code", "docs/a.py")
	c.call(c.path(remedState + remedPlanning + "s7/x.md"))
	if rows := c.read(remedState + remedPlanning + ".artifact-writes.jsonl"); !strings.Contains(rows, `"`+c.w.Root+`"`) {
		t.Errorf("the row names another tree than the shell's: %s", rows)
	}
}

// A pass's sprint is read from every verdict file some reader can read, so an older sprint's record lifts none.
func TestRemedSprintOfOddVerdicts(t *testing.T) {
	basetest.Beside(t)
	plain := `{"catalog":"core","gate_series_id":"planning-s7-1","verdicts":[{"check_id":"3a","verdict":"FAIL"}]}`
	for name, text := range map[string]string{
		"plain":                  plain,
		"a byte order mark":      "\ufeff" + plain,
		"a byte that is no text": strings.Replace(plain, "{", "{\"note\":\"caf\xe9\",", 1),
		"a number of no kind":    strings.Replace(plain, "{", `{"x":nan,"y":01,`, 1),
		"a list":                 strings.Replace(plain, `"planning-s7-1"`, `["planning-s7-1"]`, 1),
		"an object":              strings.Replace(plain, `"planning-s7-1"`, `{"a":"planning-s7-1"}`, 1),
		"an escape in a list":    strings.Replace(plain, `"planning-s7-1"`, `["planning\u002ds7-1"]`, 1),
		"a key there twice":      strings.Replace(plain, `"planning-s7-1"`, `{"a":"x-s6-1","a":"planning-s7-1"}`, 1),
		"two sprints, a key too": strings.Replace(plain, `"planning-s7-1"`, `{"z-s7-1":{"b":["x-s06-1"]}}`, 1),
		"escapes in plain text":  strings.Replace(plain, `planning-s7-1`, `planning-s\u0037-1`, 1),
	} {
		b := remedNew(t)
		b.verdict(remedPass1, text, true)
		b.put(remedState+remedPlanning+"s6/gate-planning-repair-p1.md", remedRepairText(remedPass1, remedWho, "3a"))
		b.deny(name, remedArch, nil)
		if !strings.Contains(b.flow(), "older sprint directories not searched: 1") {
			t.Errorf("%s: the flow log: %s", name, b.flow())
		}
		b.put(remedState+remedPlanning+"s7/gate-planning-repair-p1.md", remedRepairText(remedPass1, remedWho, "3a"))
		b.allow(name+", its own sprint", remedArch)
	}
}

// Links that lead through each other end, however many ways there are through them.
func TestRemedLinkChain(t *testing.T) {
	basetest.Beside(t)
	b := remedNew(t)
	last := "."
	for i := 0; i < 40; i++ {
		name := "l" + strconv.Itoa(i)
		if err := os.Symlink(last, b.path(name)); err != nil {
			t.Fatal(err)
		}
		last = name + "/" + name
	}
	asked := 0
	fsys := b.w.FS
	b.w.FS = base.FSOver(remedCounting{fsys, &asked}, fsys)
	remedPlaceOf(b.w, "l39/x.py")
	if asked == 0 || asked > 200000 {
		t.Errorf("%d questions asked of the disk", asked)
	}
}

type remedCounting struct {
	base.FS
	n *int
}

func (c remedCounting) Lstat(p string) (base.Info, error) { *c.n++; return c.FS.Lstat(p) }

// A check id with a control character is never printed as it stands.
func TestRemedOddCheckID(t *testing.T) {
	basetest.Beside(t)
	b := remedNew(t)
	b.verdict(remedPass1, remedFail("core", "3a\u0085x"), true)
	if d := b.deny("a next-line in the id", remedArch, []string{"(malformed-id)"}); strings.Contains(d, "\u0085") {
		t.Errorf("printed raw: %.300q", d)
	}
}
