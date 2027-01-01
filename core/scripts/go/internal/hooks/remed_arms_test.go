package hooks

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func remedMarker(skill string) string {
	return `{"type":"user","message":{"role":"user","content":"<command-message>` + skill + `</command-message>\n<command-name>/` + skill + `</command-name>"}}` + "\n"
}

func remedAttached(skills ...string) string {
	var parts []string
	for _, s := range skills {
		parts = append(parts, `{"name":"`+s+`","path":"/w/`+s+`"}`)
	}
	return `{"type":"attachment","attachment":{"type":"invoked_skills","skills":[` + strings.Join(parts, ",") + `]}}` + "\n"
}

const (
	remedSkill   = "ai-" + "dlc"
	remedUpdater = remedSkill + "-update"
)

// In a pipeline session the lead writes no product code; in any other, and where it cannot be told, it may.
func TestRemedProductSessions(t *testing.T) {
	basetest.Beside(t)
	for name, c := range map[string]struct {
		lines string
		deny  bool
	}{
		"a pipeline session":                 {remedMarker(remedSkill), true},
		"no marker":                          {remedUser(remedAt, "hello"), false},
		"an updater session":                 {remedMarker(remedUpdater), false},
		"updater, then pipeline":             {remedMarker(remedUpdater) + remedMarker(remedSkill), true},
		"pipeline, then updater":             {remedMarker(remedSkill) + remedMarker(remedUpdater), false},
		"continued, the pipeline there":      {remedAttached("x", remedSkill), true},
		"an updater session, then continued": {remedMarker(remedUpdater) + remedAttached("x", remedSkill), false},
		"continued, both there":              {remedAttached(remedSkill, remedUpdater), false},
		"pipeline, updater on a bad line":    {remedMarker(remedSkill) + "\xff" + remedMarker(remedUpdater), true},
		"continued, updater behind a NUL":    {remedAttached(remedSkill) + "\x00" + remedAttached(remedUpdater), true},
		"continued, another skill there":     {remedAttached(remedSkill + "-retro"), false},
	} {
		b := remedNew(t)
		b.put(b.transcript, c.lines)
		if got := b.call("src/a.py").Deny != ""; got != c.deny {
			t.Errorf("%s: refused %v, want %v", name, got, c.deny)
		}
	}
	b := remedNew(t)
	b.put(b.transcript, remedMarker(remedSkill))
	b.deny("the text", "src/a.py", []string{"THE LEAD DOES NOT EDIT PRODUCT CODE", "`src/a.py` in the tree at `" + b.w.Root + "`"})
	b.allow("a teammate", "src/a.py", remedAgentCallOf("a1"))
	b.allow("too little time to read the transcript", "src/a.py", remedLeft(b, remedReadTime-1))
	if !strings.Contains(b.flow(), "-- LEAD_PRODUCT_EDIT_UNCHECKED\n") || !strings.Contains(b.flow(), "was NOT checked: the time for this call ran out") {
		t.Errorf("the flow log does not say the check did not run: %s", b.flow())
	}
	b.deny("just enough", "src/a.py", nil, remedLeft(b, remedReadTime))
	b.allow("no transcript", "src/a.py", func(p *Payload) { p.TranscriptPath = "/nowhere/x.jsonl" })
}

// Which paths are product code.
func TestRemedProductPaths(t *testing.T) {
	remedBoth(t, func(t *testing.T, opts ...basetest.Option) {
		b := remedNew(t, opts...)
		b.put(b.transcript, remedMarker(remedSkill))
		b.put("src/clash.py", "a\n<<<<<<< HEAD\nb\n")
		b.put("src/near.py", "a\n<<<<<<<HEAD\n <<<<<<< x\n")
		b.put("src/odd.py", "<<<<<<< \xff\n")
		b.put("src/late.py", "<<<<<<< caf\xe9\n")
		b.put("src/bare.py", "x\n<<<<<<< \n")
		b.put("src/both.py", "<<<<<<< \xff\n<<<<<<< x\n")
		outside := t.TempDir()
		for f, deny := range map[string]bool{
			"src/a.py": true, "a.py": true, b.path("src/deep/new/a.py"): true, "sub/.env": true, "sub/CLAUDE.md": true,
			remedDocs + "nx/../../src/app.py": true, "docsx/a": true, "src/near.py": true, ".claude/../src/a.py": true,
			".gitignore": false, "CLAUDE.md": false, "CLAUDE.local.md": false, "AGENTS.md": false, ".claude/x/y.py": false,
			remedDocs + "a.py": false, remedState + "x.py": false, "src/clash.py": false, outside + "/a.py": false,
			"../outside.py": false, "src/odd.py": true, "src/late.py": false, "src/bare.py": false, "src/both.py": false,
		} {
			if got := b.call(f).Deny != ""; got != deny {
				t.Errorf("%s: refused %v, want %v", f, got, deny)
			}
		}
		// A directory asked for under another spelling is not the one an exemption names.
		if _, err := os.Stat(b.path("SRC")); err == nil {
			b.put(remedDocs+"a.py", "x")
			for _, f := range []string{"SRC/a.py", "DOCS/a.py", ".CLAUDE/x.py", "Claude.md"} {
				b.deny("another spelling", f, nil)
			}
		} else {
			t.Log("not run: this disk opens a name by its stored spelling alone")
		}
		// The path test falls through: a guarded path is still judged against the gate.
		b.verdict(remedPass1, remedFail("core", "3a"), true)
		b.deny("a guarded path in a pipeline session", remedArch, []string{"GATE REMEDIATION IS DELEGATED"})
		b.put(b.transcript, remedUser(remedAt, "x"))
		b.deny("and in a session of no kind", remedArch, []string{"GATE REMEDIATION IS DELEGATED"})
	})
}

func remedGit(t *testing.T, w base.World, dir string, args ...string) {
	t.Helper()
	if basetest.MakeRefusal(append([]string{"git"}, args...)) != "" {
		t.Fatalf("git %v: call remedMake (docs/go-unit-standards.md 5.10)", args)
	}
	if out := base.Git(w, dir, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...); out.Err != nil || out.Exit != 0 {
		t.Fatalf("git %v: exit %d, %v: %s", args, out.Exit, out.Err, out.Stderr)
	}
}

// remedMake has git make a repository or a worktree: the records that git then writes are what the check reads.
func remedMake(t *testing.T, w base.World, dir string, args ...string) {
	t.Helper()
	basetest.MadeByGit(t, w, dir, basetest.GitsOwnMaking, args...)
}

// The trees seen by a reader of git's list that stops at a line that is not UTF-8 text: one that names a tree does not
// stop it.
func TestRemedWorktreesSeen(t *testing.T) {
	for _, c := range []struct {
		first, branch string
		seen          int
	}{{"/p", "main", 3}, {"/p\xff", "main", 3}, {"/p", "x\xff", 1}, {"/p\xff", "x\xff", 1}} {
		dirs, seen := remedWorktrees("worktree " + c.first + "\nHEAD 1\nbranch refs/heads/" + c.branch + "\n\nworktree /q\nHEAD 1\ndetached\n\nworktree /r\nHEAD 1\ndetached\n\n")
		if !slices.Equal(dirs, []string{c.first, "/q", "/r"}) || seen != c.seen {
			t.Errorf("%q on %q: %q, the first %d seen, want %d", c.first, c.branch, dirs, seen, c.seen)
		}
	}
}

// A worktree is a tree of its own, also one inside the project; with git failing its records on disk say so.
func TestRemedProductWorktrees(t *testing.T) {
	basetest.Beside(t)
	b, places := remedTrees(t, remedAroundMade)
	b.put(b.transcript, remedMarker(remedSkill))
	side := places["side"]
	real, err := filepath.EvalSymlinks(side)
	if err != nil {
		t.Fatal(err)
	}
	b.deny("a second worktree", side+"/src/a.py", []string{"`src/a.py` in the tree at `" + real + "`"})
	b.allow("its documents", side+"/docs/x.py")
	b.deny("a worktree inside the project", ".claude/worktrees/in/src/a.py", []string{"`src/a.py` in the tree at"})
	b.allow("the directory beside it", ".claude/worktrees/x.py")
	// Some readers of git's list stop at a branch name that is not UTF-8 text: a path is judged with and without the
	// trees after it.
	b.allow("the documents of a worktree under src", "src/w1/docs/a.py")
	run := b.w.Run
	b.w.Run = func(c base.Cmd) base.Out {
		out := run(c)
		// The odd name on the project's own branch, and the worktree under src the first one after it.
		main, rest, _ := bytes.Cut(out.Stdout, []byte("\n\n"))
		odd := bytes.Replace(main, []byte("\nbranch refs/heads/"), []byte("\nbranch refs/heads/\xff"), 1)
		if len(odd) != len(main)+1 {
			t.Errorf("no branch in %q", main)
		}
		out.Stdout = slices.Concat(odd, []byte("\n\nworktree "+b.w.Root+"/src/w1\n\n"), rest)
		return out
	}
	b.deny("the same after an odd branch name", "src/w1/docs/a.py", []string{"`src/w1/docs/a.py` in the tree at `" + b.w.Root + "`"})
	b.deny("product code of a worktree after one", side+"/src/a.py", []string{"`src/a.py` in the tree at `" + real + "`"})
	b.allow("documents outside the project after one", side+"/docs/x.py")
	b.w.Run = func(c base.Cmd) base.Out { return base.Out{Exit: 128, Err: errors.New("no git")} }
	b.deny("git failing", "src/a.py", []string{"in the tree at `" + b.w.Root + "`"})
	b.deny("git failing, another tree", side+"/src/a.py", []string{"`src/a.py` in the tree at `" + real + "`"})
	b.allow("git failing, the documents of a worktree under src", "src/w1/docs/a.py")
	b.w.Run = run
}

// A remediator does not write the escalation record, under any name; anyone else, and one whose definition cannot
// be read, does.
func TestRemedEscalationRecord(t *testing.T) {
	basetest.Beside(t)
	b := remedNew(t)
	b.put(remedPending, "x\n")
	meta := func(id, text string) { b.put(record.TranscriptSubagentMetaPath(b.transcript, id), text) }
	meta("r1", `{"customAgentType":"remediator","agentType":"x"}`)
	meta("r2", `{"agentType":"remediator"}`)
	meta("d1", `{"customAgentType":"dev","agentType":"remediator"}`)
	meta("b1", `{`)
	if err := os.Symlink(b.path(remedPending), b.path("alias"+".md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(b.path(remedPending), b.path("hard"+".md")); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{remedPending, b.path(remedPending), "./docs/x/.././escalations/pending" + ".md", "alias" + ".md", "hard" + ".md"} {
		b.deny("a remediator", f, []string{"A REMEDIATOR DOES NOT EDIT THE ESCALATION RECORD", "`" + f + "`"}, remedAgentCallOf("r1"))
	}
	if _, err := os.Stat(b.path("docs/escalations/PENDING" + ".md")); err == nil {
		b.deny("another spelling", "docs/escalations/PENDING"+".md", nil, remedAgentCallOf("r1"))
	} else {
		t.Log("not run: this disk opens a name by its stored spelling alone")
	}
	b.deny("named by its type", remedPending, nil, remedAgentCallOf("r2"))
	if !strings.Contains(b.flow(), "-- REMEDIATOR_ESCALATION_EDIT_DENIED\n") {
		t.Errorf("the flow log: %s", b.flow())
	}
	for _, id := range []string{"d1", "b1", "gone"} {
		b.allow("another agent", remedPending, remedAgentCallOf(id))
	}
	b.allow("another file", remedEsc+"pending-archive"+".md", remedAgentCallOf("r1"))
	b.allow("no transcript", remedPending, remedAgentCallOf("r1"), func(p *Payload) { p.TranscriptPath = "" })
	b.allow("a tool that edits nothing", remedPending, remedAgentCallOf("r1"), func(p *Payload) { p.ToolName = "Read" })
}

// The refusal at a failing gate says what the snapshot is worth to this arm, and claims no more.
func TestRemedGateDenySnapshot(t *testing.T) {
	said := remedGateDeny(remedDenyFacts{Split: remedSplit{Owed: []remedOwed{{Stem: "pass-1"}}}})
	_, after, _ := strings.Cut(said, "WHAT DOES NOT LIFT THIS:\n")
	list, _, _ := strings.Cut(after, "\n\n")
	if !strings.Contains(list, " This arm takes nothing in the snapshot as a repair or an authorization, ") || strings.Count(list, "snapshot") != 1 {
		t.Errorf("what does not lift it: %s", list)
	}
	if !strings.Contains(said, "STILL ALLOWED right now: the pipeline snapshot and its history, ") {
		t.Errorf("what is still allowed: %s", said)
	}
}

// The rows a write leaves: whose, of which file, and in which ledger.
func TestRemedRows(t *testing.T) {
	basetest.Beside(t)
	b := remedNew(t)
	own := record.TranscriptSubagentPath(b.transcript, "a1")
	b.put(own, "")
	verdicts, artifacts := remedState+remedGateDir+".verdict-writes.jsonl", remedState+remedPlanning+".artifact-writes.jsonl"
	doc := remedDocs + "whole" + ".md"
	b.put(doc, "x")
	b.put(remedState+remedPlanning+"s7/shards/whole-p1/sections/.manifest", "document\t"+b.path(doc)+"\nsha256\tx\npart\tbroken\n")
	b.put(remedDocs+"x/y", "")
	if err := os.Symlink("docs", b.path("ld")); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	if err := os.MkdirAll(filepath.Join(other, remedState), 0o755); err != nil {
		t.Fatal(err)
	}
	physOther, _ := filepath.EvalSymlinks(other)
	tail := func(agent string, at string) string {
		return `","agent_id":"` + agent + `","session":"s-1","tool":"Edit","tool_use_id":"toolu_1","transcript_path":"` + b.transcript + `","agent_transcript":` + at
	}
	artifact := func(path, agent, at, root string) string {
		return `{"v":1,"kind":"artifact-write","ts":"2030-01-02T03:04:05Z","path":"` + path + tail(agent, at) + `,"root":"` + root + `"}` + "\n"
	}
	plan := remedState + remedPlanning
	pass := remedState + remedGateDir + remedPass1
	for name, c := range map[string]struct{ file, agent, verdict, row string }{
		"a verdict":                     {b.path(pass + remedVerdictSuffix), "a1", `{"v":1,"ts":"2030-01-02T03:04:05Z","stem":"` + remedPass1 + tail("a1", "true") + "}\n", ""},
		"a file that is no pass's":      {remedState + remedGateDir + "notes" + remedVerdictSuffix, "a1", "", ""},
		"an artifact":                   {b.path(plan + "s7/prd" + ".md"), "a1", "", artifact(plan+"s7/prd"+".md", "a1", "true", b.w.Root)},
		"an artifact, relative":         {plan + "s7/prd" + ".md", "a2", "", artifact(plan+"s7/prd"+".md", "a2", "false", b.w.Root)},
		"a shard":                       {plan + "s7/shards/x-p1/a" + ".md", "a1", "", artifact(plan+"s7/shards/x-p1/a"+".md", "a1", "true", b.w.Root)},
		"a spec":                        {remedState + "specs/s7/x" + ".md", "a1", "", artifact(remedState+"specs/s7/x"+".md", "a1", "true", b.w.Root)},
		"a spec of no sprint":           {remedState + "specs/x/x" + ".md", "a1", "", ""},
		"a part":                        {pass + ".part-1of2.jsonl", "a1", "", artifact(pass+".part-1of2.jsonl", "a1", "true", b.w.Root)},
		"another tree's":                {other + "/" + plan + "s7/x" + ".md", "a1", "", artifact(plan+"s7/x"+".md", "a1", "true", physOther)},
		"a document that was split":     {doc, "a1", "", artifact(doc, "a1", "true", b.w.Root)},
		"that document through a link":  {"ld/whole" + ".md", "a1", "", artifact(doc, "a1", "true", b.w.Root)},
		"that document by \"..\"":       {remedDocs + "x/../whole" + ".md", "a1", "", artifact(doc, "a1", "true", b.w.Root)},
		"one that was not":              {remedArch, "a1", "", ""},
		"the lead's artifact":           {plan + "s7/prd" + ".md", "", "", artifact(plan+"s7/prd"+".md", "", "false", b.w.Root)},
		"the lead's shard":              {plan + "s7/shards/x-p1/a" + ".md", "", "", ""},
		"the lead's repair record":      {plan + "s7/gate-x-repair-p1" + ".md", "", "", ""},
		"the lead's edit of the ledger": {artifacts, "", "", ""},
		"the lead's verdict":            {pass + remedVerdictSuffix, "", "", ""},
		"the lead's part":               {pass + ".part-1of2.jsonl", "", "", ""},
		"the lead's split document":     {doc, "", "", ""},
	} {
		os.Remove(b.path(verdicts))
		os.Remove(b.path(artifacts))
		b.allow(name, c.file, remedAgentCallOf(c.agent))
		if got := b.read(verdicts); got != c.verdict {
			t.Errorf("%s: verdict row\n%s want\n%s", name, got, c.verdict)
		}
		if got := b.read(artifacts); got != c.row {
			t.Errorf("%s: artifact row\n%s want\n%s", name, got, c.row)
		}
		if t.Failed() {
			return
		}
	}
	os.Remove(b.path(artifacts))
	b.allow("a tool that edits nothing", plan+"x"+".md", remedAgentCallOf("a1"), func(p *Payload) { p.ToolName = "Read" })
	b.allow("the lead, with such a tool", plan+"x"+".md", func(p *Payload) { p.ToolName = "Read" })
	if got := b.read(artifacts); got != "" {
		t.Errorf("a read left a row: %s", got)
	}
	if _, err := os.Stat(b.path("DOCS")); err == nil {
		b.allow("that document, its directory spelled another way", "DOCS/whole"+".md", remedAgentCallOf("a1"))
		if got := b.read(artifacts); got != "" { // as the shell hook has it: a row only for the name the split gives
			t.Errorf("another spelling: artifact row %s", got)
		}
	} else {
		t.Log("not run: this disk opens a name by its stored spelling alone")
	}
	// The lead's row is there though the write is then refused.
	b.verdict(remedPass1, remedFail("core", "3a"), true)
	b.deny("a held artifact", plan+"s7/prd"+".md", nil)
	if got := b.read(artifacts); got != artifact(plan+"s7/prd"+".md", "", "false", b.w.Root) {
		t.Errorf("the refused write left: %s", got)
	}
}

// Nothing that fails to be written changes what is allowed or refused. A flow log that is not there is created only
// with the time to wait for another that creates it, and a row that does not get into the log is told to the operator.
func TestRemedWritesChangeNoAnswer(t *testing.T) {
	basetest.Beside(t)
	b := remedNew(t)
	b.verdict(remedPass1, remedFail("core", "3a"), true)
	const lost = "gate-remediation-guard: this call's row is not in the flow log: "
	rows := func() int { return strings.Count(b.flow(), "-- GATE_REMEDIATION_DENIED\n") }
	// refused runs one edit by the lead, which is refused whatever became of its row.
	refused := func(name, message string, count int, more ...func(p *Payload)) Answer {
		t.Helper()
		a := b.call(remedArch, more...)
		if a.Deny == "" {
			t.Errorf("%s: the edit is allowed", name)
		}
		if a.Message != message {
			t.Errorf("%s: the message is %q, want %q", name, a.Message, message)
		}
		if got := rows(); got != count {
			t.Errorf("%s: %d rows, want %d: %s", name, got, count, b.flow())
		}
		return a
	}
	noLog := func(name string) {
		t.Helper()
		// b.flow() is also "" for a log that holds its legend alone
		if _, err := os.Stat(b.path(record.HandoffLogPath(b.w))); !os.IsNotExist(err) {
			t.Errorf("%s: the log was created: %v", name, err)
		}
	}

	refused("no log, too little time", lost+"too little time was left to start the log", 0, remedLeft(b, remedLogTime-1))
	noLog("no log, too little time")
	lock := b.w.Lock
	b.w.Lock = func(base.LockSpec) (func(), error) { return nil, errors.New("the header lock is held") }
	refused("no log, the header lock refused", lost+"the header lock is held", 0)
	noLog("no log, the header lock refused")
	b.w.Lock = lock
	// A log that cannot be looked at is not a log that is missing: with little time left the real error is told.
	loop := b.path(record.HandoffLogPath(b.w))
	if err := os.Symlink(filepath.Base(loop), loop); err != nil {
		t.Fatal(err)
	}
	a := b.call(remedArch, remedLeft(b, remedLogTime-1))
	if a.Deny == "" {
		t.Error("the log's name a link loop: the edit is allowed")
	}
	if reason, ok := strings.CutPrefix(a.Message, lost); !ok || reason == "" || strings.Contains(reason, "too little time") {
		t.Errorf("the log's name a link loop: the message is %q, want %q and the error", a.Message, lost)
	}
	if err := os.Remove(loop); err != nil {
		t.Fatal(err)
	}
	refused("no log, time enough", "", 1, remedLeft(b, remedLogTime))
	refused("a log, no time", "", 2, remedLeft(b, 0))
	b.w.FS = remedReadOnly{b.w.FS}
	denied := refused("a disk that takes nothing", lost+"read-only", 2)
	teammate := b.call(remedState+remedPlanning+"s7/x"+".md", remedAgentCallOf("a1"))
	const artifactLost = "gate-remediation-guard: this call's row was not written whole to the artifact-write ledger: "
	// It has no row for the flow log, and its artifact's row cannot be written.
	if teammate.Deny != "" || teammate.Message != artifactLost+"read-only" {
		t.Errorf("a teammate, on that disk: deny %.300q, message %q", teammate.Deny, teammate.Message)
	}

	// What the harness is given: the message stands beside the decision and changes nothing of it.
	rendered := func(a Answer) map[string]any {
		t.Helper()
		tot := frameTotal{Event: evPre}
		tot.add(frameResult{Row: rowOf("gate-remediation-guard", evPre, 1), Answer: a})
		out, _ := frameRender(tot)
		return frameObjectOf(t, out)
	}
	quiet := denied
	quiet.Message = ""
	with, without := rendered(denied), rendered(quiet)
	for name, m := range map[string]map[string]any{"with the message": with, "without it": without} {
		if s := frameSpecificOf(m); s["permissionDecision"] != "deny" || s["permissionDecisionReason"] != denied.Deny {
			t.Errorf("a refusal %s: %v", name, m)
		}
	}
	if with["systemMessage"] != lost+"read-only" {
		t.Errorf("a refusal with the message: systemMessage is %v", with["systemMessage"])
	}
	delete(with, "systemMessage")
	if !reflect.DeepEqual(with, without) {
		t.Errorf("the message changed more than systemMessage: %v, without it %v", with, without)
	}

	// An allowed call has a row too: the newest pass is no verdict, so the gate cannot be judged.
	b.put(remedState+remedGateDir+remedPass1+remedVerdictSuffix, "{")
	allowed := b.call(remedArch)
	if allowed.Deny != "" || allowed.Message != lost+"read-only" {
		t.Errorf("an allowed edit: deny %.300q, message %q", allowed.Deny, allowed.Message)
	}
	m := rendered(allowed)
	if _, has := frameSpecificOf(m)["permissionDecision"]; has || m["systemMessage"] != lost+"read-only" {
		t.Errorf("an allowed edit with a message: %v", m)
	}

	// A ledger row that does not get written is told too, beside the flow log's.
	b = remedNew(t)
	b.verdict(remedPass1, remedFail("core", "3a"), true)
	whole := b.w.FS
	failing := func(paths ...string) { b.w.FS = remedNoAppend{whole, paths} }
	artifacts, verdicts := record.ArtifactLedgerPath(b.w), record.StatefileVerdictPath(b.w)
	prd := remedState + remedPlanning + "s7/prd" + ".md"
	const verdictLost = "gate-remediation-guard: this call's row was not written whole to the verdict-write ledger: "

	input, err := json.Marshal(map[string]string{"file_path": b.path(prd)})
	if err != nil {
		t.Fatal(err)
	}
	edit := func(p *Payload) { p.ToolInput = input }
	failing(artifacts)
	refused("a lead's edit, the artifact ledger refused", artifactLost+"no append", 1, edit)
	failing(artifacts, record.HandoffLogPath(b.w))
	refused("a lead's edit, the artifact ledger and the flow log refused", artifactLost+"no append"+frameJoin+lost+"no append", 1, edit)
	for name, c := range map[string]struct{ ledger, file, want string }{
		"a teammate's verdict":  {verdicts, remedState + remedGateDir + remedPass2 + remedVerdictSuffix, verdictLost + "no append"},
		"a teammate's artifact": {artifacts, prd, artifactLost + "no append"},
	} {
		failing(c.ledger)
		if a := b.call(c.file, remedAgentCallOf("a1")); a.Deny != "" || a.Message != c.want {
			t.Errorf("%s, its ledger refused: deny %.300q, message %q, want %q", name, a.Deny, a.Message, c.want)
		}
	}
	// A verdict file's path that is an artifact's too gets a row in each ledger, and each that is lost is told.
	both := remedState + remedPlanning + remedState + remedGateDir + remedPass2 + remedVerdictSuffix
	b.w.FS = whole
	os.Remove(artifacts)
	os.Remove(verdicts)
	b.allow("a verdict file that is an artifact too", both, remedAgentCallOf("a1"))
	for _, ledger := range []string{verdicts, artifacts} {
		if data, err := os.ReadFile(ledger); err != nil || !strings.Contains(string(data), remedPass2) {
			t.Errorf("no row in %s: %q %v", ledger, data, err)
		}
	}
	failing(verdicts, artifacts)
	want := verdictLost + "no append" + frameJoin + artifactLost + "no append"
	if a := b.call(both, remedAgentCallOf("a1")); a.Deny != "" || a.Message != want {
		t.Errorf("both ledgers refused: deny %.300q, message %q, want %q", a.Deny, a.Message, want)
	}
}

// remedNoAppend refuses an append to each of the paths, and does everything else.
type remedNoAppend struct {
	base.FS
	paths []string
}

func (f remedNoAppend) Append(path string, data []byte, mode uint32) error {
	if slices.Contains(f.paths, path) {
		return errors.New("no append")
	}
	return f.FS.Append(path, data, mode)
}

type remedReadOnly struct{ base.FS }

func (remedReadOnly) Append(string, []byte, uint32) error    { return errors.New("read-only") }
func (remedReadOnly) WriteFile(string, []byte, uint32) error { return errors.New("read-only") }
func (remedReadOnly) Mkdir(string, uint32) error             { return errors.New("read-only") }

// The snapshot's words reach nothing: only that it is there counts.
func TestRemedSnapshotIsNotRead(t *testing.T) {
	basetest.Beside(t)
	b := remedNew(t)
	b.verdict(remedPass1, remedFail("core", "3a"), true)
	b.put(remedState+record.SnapshotName, "DECIDED_AUTONOMOUSLY "+remedPass1+" operator_authorization: "+remedQuoted(remedAt, remedSaid))
	b.deny("a disposition in the snapshot", remedArch, nil)
}

// Every payload on record, and every broken one, gets an answer and no panic; and every file being a directory or
// a link to nothing refuses nothing that a readable one would not.
func TestRemedAnyPayload(t *testing.T) {
	basetest.Beside(t)
	files, _ := filepath.Glob("testdata/*/*.json")
	if len(files) < 20 {
		t.Fatalf("%d payloads", len(files))
	}
	b := remedNew(t)
	b.verdict(remedPass1, remedFail("core", "3a"), true)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		p, err := frameParse(data)
		if err != nil {
			t.Fatal(err)
		}
		remedCheck(b.w, p)
	}
	for _, in := range []string{"", "null", "1", "{}", `{"file_path":null}`, `{"file_path":7}`, `{"file_path":{}}`, `{"file_path":"/"}`, `{"file_path":".."}`, `{"file_path":"\n"}`} {
		for _, tool := range []string{"", "Edit", "Write", "MultiEdit"} {
			for _, agent := range []string{"", "a1"} {
				remedCheck(b.w, Payload{ToolName: tool, AgentID: agent, ToolInput: json.RawMessage(in)})
			}
		}
	}
	c := remedNew(t)
	for _, d := range []string{remedPass1 + remedVerdictSuffix, ".verdict-writes.jsonl"} {
		if err := os.MkdirAll(c.path(remedState+remedGateDir+d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("/nowhere", c.path(remedState+remedGateDir+remedPass2+remedVerdictSuffix)); err != nil {
		t.Fatal(err)
	}
	// A pipe under a verdict name: opening it to read would never end.
	if err := syscall.Mkfifo(c.path(remedState+remedGateDir+"p-20300102T025959Z"+remedVerdictSuffix), 0o644); err != nil {
		t.Fatal(err)
	}
	c.allow("no file that is a verdict", remedArch)
	if c.flow() != "" {
		t.Errorf("a directory or a dead link counted as a pass: %s", c.flow())
	}
	c.put(remedState+remedGateDir+"."+remedPass2+remedVerdictSuffix, "{")
	c.put(remedState+remedGateDir+"x"+remedPass1+remedVerdictSuffix, remedFail("core", "3a"))
	c.deny("a hidden file is no pass", remedArch, []string{"Gate pass `x" + remedPass1 + "`"})
}

// The table has this check on its one row.
func TestRemedAttached(t *testing.T) {
	basetest.Beside(t)
	if frameFuncOf(Row{Check: "gate-remediation-guard", Event: evPre, Phase: 1}) == nil {
		t.Error("the row has no function")
	}
}

// The unit's one replaced file is of this distribution and has no command.
func TestReplacedRowsOfH3(t *testing.T) {
	basetest.Beside(t)
	old := "core/hooks/" + "ai-dlc-" + "gate-remediation-guard" + ".sh"
	n := 0
	for _, r := range base.ReplacedAll() {
		if r.Old == old {
			n++
			if r.Verb != "" || r.Note == "" || r.Form != "" {
				t.Errorf("the row: %+v", r)
			}
		}
	}
	if n != 1 {
		t.Errorf("%d rows, want 1", n)
	}
}

// The refusal of a product edit says what this arm does for a teammate, and nothing for the whole hook. The refusal of the
// escalation record says what it said.
func TestRemedDenySaysWhoIsDenied(t *testing.T) {
	basetest.Beside(t)
	b := remedNew(t)
	b.put(b.transcript, remedMarker(remedSkill))
	b.put(remedPending, "x\n")
	b.put(record.TranscriptSubagentMetaPath(b.transcript, "r1"), `{"customAgentType":"remediator"}`)
	said := b.deny("the lead", "src/a.py", []string{
		"This arm does not deny a dispatched teammate, whose call carries an `agent_id`, its edit of product code.\n\n",
		"STILL ALLOWED: everything under `.claude/`, `" + remedState + "` and `docs/`; "})
	// The refusal of a gate's repair by the lead sends it to dispatch a remediator, and says the same.
	b.verdict(remedPass1, remedFail("core", "3a"), true)
	gate := b.deny("the lead at a failing gate", remedArch, []string{"GATE REMEDIATION IS DELEGATED",
		" This arm does not deny a dispatched teammate, whose call carries an `agent_id`; a remediator's edit of `" + remedPending + "` is denied by another arm.\n4. THEN "})
	for _, text := range []string{said, gate} {
		if strings.Contains(text, "never denie") || strings.Contains(text, "edit anything") {
			t.Errorf("the flat claim stands: %s", text)
		}
	}
	b.allow("a remediator at a failing gate", remedArch, remedAgentCallOf("r1"))
	// What the sentence says is so, and a claim for the whole hook would not be, and the lead's own edit of an allowed place passes.
	b.allow("a remediator on product code", "src/a.py", remedAgentCallOf("r1"))
	b.deny("a remediator on the escalation record", remedPending, nil, remedAgentCallOf("r1"))
	b.allow("the lead on the escalation record", remedPending)

	want := "AI/DLC: A REMEDIATOR DOES NOT EDIT THE ESCALATION RECORD. `Edit` on `f` is DENIED: this dispatch's definition is `remediator` (read from `m`), and `" + remedPending + "` is the record the lead and the operator adjudicate. A correction written into it by a repair seat changes the premise the operator rules on.\n\n" +
		"DO THIS INSTEAD: record the correction as an `escalated` entry in YOUR OWN repair record (`disposition: escalated`, with an `edit:` line naming `" + remedPending + "` and the line(s) the correction is about, and the evidence). The lead reads your record and applies the correction to the escalation record itself.\n\n" +
		"STILL ALLOWED: every other file your brief names, and your repair record. The lead's own edit to `" + remedPending + "` is not affected by this arm."
	if got := remedPendingDeny("Edit", "f", "m"); got != want {
		t.Errorf("the refusal of the escalation record is now\n%s", got)
	}
}
