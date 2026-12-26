package checks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// The trunk audit takes its start from the real prior-anchor verb: the anchors file's entry for the sprint
// before the one named, resolved by git. No stand-in is between the two.
func TestCloseTrunkAuditStartsAtTheRealPriorAnchor(t *testing.T) {
	r, seed := closeTrunkNewRepo(t)
	schema, err := record.CloseAnchorsSchemaPath(r.w)
	if err != nil {
		t.Fatal(err)
	}
	closeTestPut(t, schema, closeAnchorsTestSchema)
	r.classes("class: all", "paths: .", "validator: test ! -f bad")
	r.write(strings.TrimPrefix(record.SnapshotPath(r.w), r.w.Root+"/"), closeTrunkSnapshot("carry-over"))
	bad := r.commit("bad", "x\n")
	fixed := r.commit("bad", "")
	last := r.commit("a", "1\n")
	anchors := strings.TrimPrefix(record.CloseAnchorsPath(r.w), r.w.Root+"/")
	// With a watermark the anchor is not asked, so each case starts with none.
	fresh := func() {
		if err := os.Remove(record.CloseWatermarkPath(r.w)); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	closeTrunkEscStandIn(t, func(string, []string, string) closeEscAnswer { return closeEscAnswer{Exit: 1} })

	// Sprint 4's anchor is the commit after the failing one: the audit of sprint 5 starts past it and is clean.
	fresh()
	r.write(anchors, "- sprint: 3\n  sha: "+seed+"\n- sprint: 4\n  sha: "+fixed[:12]+"\n")
	if res := closeCallOwn(r.w, CloseTrunkAudit, "--sprint", "5"); res.Exit != 0 || res.Values["outcome"] != closeTrunkPass || r.mark() != last {
		t.Errorf("from sprint 4's anchor: exit %d %+v mark %s\n%s%s", res.Exit, res.Values, r.mark(), res.Printed, res.PrintedErr)
	}
	// Sprint 3's anchor is before it: the audit of sprint 4 meets the failing commit.
	fresh()
	if res := closeCallOwn(r.w, CloseTrunkAudit, "--sprint", "4"); res.Exit != 1 || res.Values["failed_sha"] != bad {
		t.Errorf("from sprint 3's anchor: exit %d %+v\n%s%s", res.Exit, res.Values, res.Printed, res.PrintedErr)
	}
	// An anchor that is still a placeholder gives the audit no start, and the audit does not answer pass.
	fresh()
	r.write(anchors, "- sprint: 4\n  sha: PENDING\n")
	if res := closeCallOwn(r.w, CloseTrunkAudit, "--sprint", "5"); res.Exit != 2 || res.Status != "" {
		t.Errorf("a placeholder anchor: exit %d %+v\n%s", res.Exit, res.Values, res.Printed)
	}
}

// closeTestUpperHex writes the letters a to f of a sha in capitals, byte by byte.
func closeTestUpperHex(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'f' {
			b[i] = c - 'a' + 'A'
		}
	}
	return string(b)
}

// closeTestWrites records the path of every change a verb asks of the file layer.
type closeTestWrites struct {
	base.FS
	log *[]string
}

func (f closeTestWrites) note(op, p string) { *f.log = append(*f.log, op+" "+p) }
func (f closeTestWrites) WriteFile(p string, data []byte, mode uint32) error {
	f.note("write", p)
	return f.FS.WriteFile(p, data, mode)
}
func (f closeTestWrites) Append(p string, data []byte, mode uint32) error {
	f.note("append", p)
	return f.FS.Append(p, data, mode)
}
func (f closeTestWrites) Remove(p string) error { f.note("remove", p); return f.FS.Remove(p) }
func (f closeTestWrites) Mkdir(p string, mode uint32) error {
	f.note("mkdir", p)
	return f.FS.Mkdir(p, mode)
}
func (f closeTestWrites) Rename(from, to string) error {
	f.note("rename", from)
	f.note("rename", to)
	return f.FS.Rename(from, to)
}

// Each verb changes only its own file through the file layer: the close record goes onto the anchors file it
// was given, the trunk audit writes the watermark, and no other verb changes anything. Each row gives the exit
// the verb reaches here, so a verb that stopped at its arguments does not pass as one that changed nothing.
func TestCloseVerbsChangeOnlyTheirOwnFiles(t *testing.T) {
	basetest.Beside(t)
	r, seed := closeTrunkNewRepo(t)
	schema, err := record.CloseAnchorsSchemaPath(r.w)
	if err != nil {
		t.Fatal(err)
	}
	closeTestPut(t, schema, closeAnchorsTestSchema)
	r.classes("class: all", "paths: .", "validator: test ! -f bad")
	r.write(strings.TrimPrefix(record.SnapshotPath(r.w), r.w.Root+"/"), closeTrunkSnapshot("carry-over"))
	anchors := record.CloseAnchorsPath(r.w)
	r.write(strings.TrimPrefix(anchors, r.w.Root+"/"), record.CloseAnchorsRender("x")+"- sprint: 3\n  sha: "+seed+"\n")
	head := r.commit("a", "1\n")
	mark := record.CloseWatermarkPath(r.w)
	skills := r.w.Root + "/.claude" + "/skills"
	closeTestPut(t, skills+"/ai-dlc/a.md", "/bmad-x\n")
	closeTestPut(t, skills+"/bmad-x/SKILL.md", "")
	closeTestPut(t, skills+"/ai-dlc/core-manifest.md", closeRouteTestList)
	register, backlog := r.w.Root+"/reg.jsonl", r.w.Root+"/bl.md"
	closeTestPut(t, register, closeDebtTestRow("e", "kept")+"\n")
	closeTestPut(t, backlog, "### CO-S1-HERE: one\n\nEdit steps/a.md here.\n")

	for _, k := range []struct {
		verb  string
		f     func(base.World, []string) base.Result
		args  []string
		may   []string // the paths the verb may change; a path under one that ends in a slash is allowed too
		wrote bool     // the verb is expected to change something here
		exit  int      // the exit the verb gives here: each got past its arguments, and its inputs where the row gives them
	}{
		{CloseAuditAnchorsVerb, CloseAuditAnchors, []string{anchors}, nil, false, 1},
		{CloseAuditEntriesVerb, CloseAuditEntries, []string{anchors}, nil, false, 0},
		{ClosePriorAnchorVerb, ClosePriorAnchor, []string{anchors, "4"}, nil, false, 0},
		{CloseAuditRenderVerb, CloseAuditRender, nil, nil, false, 0},
		{CloseAuditBackfillVerb, CloseAuditBackfill, nil, nil, false, 0},
		{CloseAuditCloseVerb, CloseAuditClose, []string{anchors, "4", "reset", head}, []string{anchors}, true, 0},
		{CloseBmadInvocationsVerb, CloseBmadInvocations, nil, nil, false, 0},
		{CloseCIGatesVerb, CloseCIGates, nil, nil, false, 0},
		{CloseCycleCommitsVerb, CloseCycleCommits, nil, nil, false, 1},
		{CloseMandatoryRulesVerb, CloseMandatoryRules, []string{"4"}, nil, false, 1},
		{CloseRetroEvidenceVerb, CloseRetroEvidence, []string{"main", "4"}, nil, false, 1},
		{CloseLayerDebtVerb, CloseLayerDebt, []string{"--register", register}, nil, false, 0},
		{CloseUpstreamRoutingVerb, CloseUpstreamRouting, []string{"--backlog", backlog}, nil, false, 0},
		{CloseTrunkCommitsVerb, CloseTrunkCommits, []string{seed}, []string{mark}, true, 0},
		{CloseTrunkAuditVerb, CloseTrunkAudit, []string{"--sprint", "5"}, []string{mark}, false, 0},
	} {
		var log []string
		w := r.w
		w.FS = closeTestWrites{FS: r.w.FS, log: &log}
		res := closeCallOwn(w, k.f, k.args...)
		if res.Exit != k.exit {
			t.Errorf("%s exit %d, want %d\n%s%s", k.verb, res.Exit, k.exit, res.Printed, res.PrintedErr)
		}
		for _, l := range log {
			_, p, _ := strings.Cut(l, " ")
			ok := false
			for _, m := range k.may {
				ok = ok || p == m || (strings.HasSuffix(m, "/") && strings.HasPrefix(p, m))
			}
			if !ok {
				t.Errorf("%s (exit %d) asked for %q", k.verb, res.Exit, l)
			}
		}
		if k.wrote && len(log) == 0 {
			t.Errorf("%s (exit %d) changed nothing, so this case shows nothing\n%s%s", k.verb, res.Exit, res.Printed, res.PrintedErr)
		}
	}
}

// A path with a line end in its name is printed quoted, so it writes no line of its own. The end is a carriage
// return: a walk refuses a name with a newline before anything is printed.
func TestCloseOddNamesArePrintedQuoted(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	odd := w.Root + "/a\rPASS b"
	if err := os.MkdirAll(odd, 0o755); err != nil {
		t.Fatal(err)
	}
	set := func(name string) base.World {
		x, env := w, w.Env
		x.Env = func(k string) string {
			if k == name {
				return odd
			}
			return env(k)
		}
		return x
	}
	for _, c := range []struct {
		name string
		w    base.World
		run  func(base.World, []string) base.Result
		args []string
	}{
		{"bmad skills", w, CloseBmadInvocations, []string{"--skills-root", odd + "/x", "--rules-root", w.Root}},
		{"ci retros", set(closeCIRetroEnv), CloseCIGates, nil},
		{"debt register", w, CloseLayerDebt, []string{"--register", odd}},
		{"snapshot", w, CloseTrunkAudit, []string{"--snapshot", odd}},
	} {
		res := closeCallOwn(c.w, c.run, c.args...)
		all := string(res.Printed) + string(res.PrintedErr)
		if strings.Contains(all, "\rPASS b") || !strings.Contains(all, `a\rPASS b`) {
			t.Errorf("%s: exit %d printed %q", c.name, res.Exit, all)
		}
	}
	esc := "o\x1b[31m\nd"
	var said []string
	place, _ := closeMandPlaceOf("a/s{n}/stories", "{n}", 7)
	for _, y := range closeMandRecords(closeMandCorpus{Sprint: 7, Place: place, Stories: []closeMandStory{{Path: "p", Name: esc + ".md", Text: "## Dev Agent Record\nlead (self-executed)\n"}}}).Whys {
		said = append(said, y.Text)
	}
	for _, f := range closeBmadJudge(closeBmadCall{Name: "bmad-x"}, closeBmadSkill{Exists: true, Missing: []closeBmadTarget{{Path: esc}}}) {
		said = append(said, f.Text)
	}
	for _, rep := range []closeDebtReport{
		{Open: []closeDebtOpen{{Entry: "a/" + esc}}},
		{Undeclared: []closeDebtUndeclared{{Entry: "a/" + esc}}},
		{Withdrawals: []closeDebtWithdrawal{{Entry: "a/" + esc}}},
		{Unowed: []closeDebtRuling{{Entry: "a/" + esc}}},
		{Future: []closeDebtFuture{{Entry: "a/" + esc}}},
	} {
		said = append(said, closeDebtText(rep, "r"))
	}
	if len(said) != 7 {
		t.Errorf("%d texts, want 7", len(said))
	}
	for _, s := range said {
		if strings.Contains(s, "\x1b") || !strings.Contains(s, `o\x1b[31m\nd`) {
			t.Errorf("printed raw: %q", s)
		}
	}
	if got := closeMandRel(w, odd); got != `"a\rPASS b"` {
		t.Errorf("a project path is shown as %s", got)
	}
}

// A header region this reader does not know hides nothing from the entries check or from the close record:
// a bad entry inside it is found, and a sprint recorded inside it is not recorded a second time.
func TestCloseAnchorsUnknownRegionHidesNothing(t *testing.T) {
	basetest.Beside(t)
	w, _ := closeAnchorsTestWorld(t)
	closeTestGit(t, w, "init", "-q", "-b", "main")
	sha := closeTestCommit(t, w, "one", "a", "1\n")
	open := "<!-- BEGIN GENERATED: audit-anchors-header — source: schemas/audit-anchors.json; rendered by hand; do not edit by hand -->\n"
	shut := "<!-- END GENERATED: audit-anchors-header -->\n"
	file := filepath.Join(w.Root, "anchors.md")

	closeTestPut(t, file, open+"- sprint: x\n  sha: "+sha+"\n"+shut+"- sprint: 2\n  sha: "+sha+"\n")
	if res := closeCallOwn(w, CloseAuditEntries, file); res.Exit != 1 || len(res.Findings) == 0 {
		t.Errorf("a bad entry inside the region: exit %d %v\n%s", res.Exit, res.Findings, res.Printed)
	}
	closeTestPut(t, file, open+shut+"- sprint: 2\n  sha: "+sha+"\n")
	if res := closeCallOwn(w, CloseAuditEntries, file); res.Exit != 0 {
		t.Errorf("an empty region and one good entry: exit %d %v", res.Exit, res.Findings)
	}

	text := open + "- sprint: 7\n  sha: " + sha + "\n" + shut + "- sprint: 2\n  sha: " + sha + "\n"
	closeTestPut(t, file, text)
	if res := closeCallOwn(w, CloseAuditClose, file, "7", "reset", sha); res.Exit != 1 || closeTestRead(t, file) != text {
		t.Errorf("a sprint already inside the region: exit %d, file changed: %v", res.Exit, closeTestRead(t, file) != text)
	}
	if res := closeCallOwn(w, CloseAuditClose, file, "8", "reset", sha); res.Exit != 0 || closeTestRead(t, file) == text {
		t.Errorf("a sprint not yet recorded: exit %d\n%s%s", res.Exit, res.Printed, res.PrintedErr)
	}
}
