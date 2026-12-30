package round

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A pass with a review shard is a sharded pass even where another `.md` name beside it is not a plain file: the
// pass file then resolves nothing.
func TestJoinCoeShardBesideADirectory(t *testing.T) {
	for _, source := range []string{"coe-adversarial-p1.md#F-1", "1.md#F-1"} {
		s := joinCoeTestNew(t, "1", source)
		s.coe("1", ".era", joinCoeTestEra)
		s.coe("1", "1.md", joinCoeTestShard)
		if err := s.w.FS.Mkdir(s.slot+"/shards/coe-p1/a.md", 0o755); err != nil {
			t.Fatal(err)
		}
		joinPartTestPut(t, s.w, s.slot+"/coe-adversarial-p1.md", joinCoeTestShard)
		s.wantCoe(source, 1, "names no seat file")
	}
}

// A kept document that cannot be read once the record is written: the join still files its plan, and the plan
// holds one lane and one item that says the worklist was not assessed, so its worklist count is not 0.
func TestJoinDocLanesUnread(t *testing.T) {
	s := joinDocTestNew(t)
	s.repaired()
	s.fs.read = func(p string) error {
		if p == s.docReal && s.there(s.record()) {
			return errors.New("made to fail")
		}
		return nil
	}
	res, out, errs := s.join("--keep-sections")
	s.fs.read = nil
	item := "LANE-ITEM: 1 WORKLIST UNASSESSED: exit 2: ERROR: " + s.docReal + " cannot be read for the serial lanes: made to fail"
	if res.Exit != 0 || errs != "" || !strings.Contains(out, "JOINED: "+s.record()+" (") || !strings.Contains(out, item) ||
		!strings.Contains(out, "\nLANE-COUNT: 1\n") || !strings.Contains(out, "\nWORKLIST-COUNT: 1\n") || res.Values["worklist"] != "1" || res.Values["lanes"] != "1" {
		t.Fatalf("exit %d values %v\nout %s\nerr %s", res.Exit, res.Values, out, errs)
	}
	if res.Values["plan_file"] != record.JoinPlanPath(s.dir) || !strings.HasSuffix(out, record.JoinPlanFileLine(s.dir)+"\n") {
		t.Errorf("the plan file: values %v\nout %s", res.Values, out)
	}
	plan, err := record.JoinPlanRead(s.w, s.dir)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Worklist.N != 1 || !plan.Worklist.OK || plan.Lanes.N != 1 || len(plan.LaneItems) != 1 || !strings.Contains(plan.LaneItems[0].Text, "WORKLIST UNASSESSED") {
		t.Errorf("the plan as read back: %+v", plan)
	}
	// The plan file opens serial work to whatever reads its lines: an item line is there.
	data, err := s.w.FS.ReadFile(record.JoinPlanPath(s.dir))
	if err != nil || !regexp.MustCompile(`(?m)^(LANE-ITEM|FANIN): `).Match(data) {
		t.Errorf("the plan file carries no item line: %v\n%s", err, data)
	}
}

// A line of a part ends at a zero byte: a fence closed on such a line is closed and the entry after it is read,
// and words after the zero byte hand nothing off.
func TestJoinPartZeroByteLine(t *testing.T) {
	entry := func(id, disposition string) string {
		return "### " + id + " MAJOR the heading\n- disposition: " + disposition + "\n- edit: tree/a.md\n- derivation: none\n\n"
	}
	const tail = "- advisor: called\n- derivations: replayed 1\n"
	w, _ := basetest.World(t)
	for _, row := range []struct {
		label, closer string
		refused, open bool
	}{
		{"a fence closed on a plain line", "```", true, false},
		{"a fence closed before a zero byte", "```\x00x", true, false},
		{"a fence not closed", "```x", false, true},
	} {
		body := entry("F-1", "repaired") + "```\nan example\n" + row.closer + "\n" + entry("F-2", "done") + tail
		a := JoinCheckPart(w, w.Root+"/1.md", []byte(body))
		got := false
		for _, r := range a.Refusals {
			got = got || strings.Contains(r, "F-2")
		}
		open := slices.Contains(a.Refusals, "1.md: line 6 opens a code fence that nothing closes, so every line below it is read as quoted text; close the fence")
		if a.Fault != "" || got != row.refused || open != row.open {
			t.Errorf("%s: %+v", row.label, a)
		}
	}
	for _, row := range []struct {
		label, claim string
		refused      bool
	}{
		{"set aside, nothing handed off", "outside this shard and is not required.", true},
		{"set aside, handed off", "outside this shard and is not required. escalated below", false},
		{"the hand-off after a zero byte", "outside this shard and is not required.\x00 escalated below", true},
	} {
		body := strings.Replace(entry("F-1", "repaired"), "- derivation:", "- claim now asserted: the rest is "+row.claim+"\n- derivation:", 1) + tail
		a := JoinCheckPart(w, w.Root+"/1.md", []byte(body))
		if a.Fault != "" || (len(a.Refusals) > 0) != row.refused {
			t.Errorf("%s: %+v", row.label, a)
		}
	}
}

// A ruling under an entry with no name is no cite.
func TestJoinPartRulingNoName(t *testing.T) {
	const iso = "2030-01-01T00:00:00Z"
	w, _ := basetest.World(t)
	joinPartTestPut(t, w, record.HistoryRequestsPath(w), "# H\n\n"+record.DecHistFormat(record.DecHistEntry{Heading: iso + " -- (typed)", Body: "words"}))
	for head, refused := range map[string]bool{"F-1 — x": false, "`": true} {
		body := strings.Replace(joinPartMoreRuled(iso), "F-1 — x", head, 1)
		path := record.OutputPath(w, joinPartMoreRel)
		joinPartTestPut(t, w, path, body)
		a := JoinCheckPart(w, path, []byte(body))
		got := false
		for _, r := range a.Refusals {
			got = got || strings.Contains(r, "carries no '- ruling:' cite")
		}
		if a.Fault != "" || got != refused || (!refused && len(a.Refusals) != 0) {
			t.Errorf("%q: %+v", head, a)
		}
	}
}

// A timed decision is asked about by the repair directory as the join was given it, not by where a link leads.
func TestJoinRulingTimedByGivenName(t *testing.T) {
	s := joinRulingTestTimed(t, "")
	slot := record.OutputPath(s.w, "planning-artifacts/s7")
	body := joinPartMoreRuled("DP-7-1")
	joinPartTestPut(t, s.w, slot+"/shards/held/5.md", body)
	joinPartMoreLink(t, "held", slot+"/shards/prd-repair-p1")
	at := s.w.Now().UTC()
	if err := record.ArtifactWriteAppend(s.w, record.ArtifactWrite{TS: at.Add(-1800e9).Format(joinStamp), Path: record.OutputName + "/planning-artifacts/s7/tree/a.md", AgentID: "a1", Tool: "Write"}); err != nil {
		t.Fatal(err)
	}
	Join(s.w, []string{"--sprint", "7", "--artifact", "prd", "--pass", "1", "--artifact-path", record.OutputName + "/planning-artifacts/s7",
		"--since", at.Add(-3600e9).Format(joinStamp), "--until", at.Add(-60e9).Format(joinStamp)})
	if len(s.asked) != 1 || !strings.Contains(strings.Join(s.asked[0], "|"), "|RULING F-1 in prd-repair-p1/5.md|") {
		t.Errorf("asked %q", s.asked)
	}
}

// A part named from inside its repair directory is asked about by that directory as the working directory names
// it, a link or not.
func TestJoinPartRulingTimedFromInside(t *testing.T) {
	s := joinRulingTestTimed(t, "")
	slot := record.OutputPath(s.w, "planning-artifacts/s7")
	body := joinPartMoreRuled("DP-7-1")
	joinPartTestPut(t, s.w, slot+"/shards/held/5.md", body)
	joinPartMoreLink(t, "held", slot+"/shards/prd-repair-p1")
	for cwd, want := range map[string]string{slot + "/shards/prd-repair-p1": "prd-repair-p1/5.md", slot + "/shards/held": "held/5.md"} {
		w := s.w
		w.Cwd = cwd
		s.asked = nil
		a := JoinCheckPart(w, "5.md", []byte(body))
		if a.Fault != "" || len(s.asked) != 1 || !strings.Contains(strings.Join(s.asked[0], "|"), "|RULING F-1 in "+want+"|") {
			t.Errorf("from %s: %+v, asked %q", cwd, a, s.asked)
		}
	}
}

// A decision named after a zero byte on its line is not the section's decision.
func TestJoinGapZeroByte(t *testing.T) {
	for text, want := range map[string]string{"# H\nsee D-12\n": "D-12", "# H\nsee \x00 D-12\n": "", "# H\nsee D-12\x00 x\n": "D-12"} {
		_, token, ok := joinGapSection([]byte(text), 2, 1, 2)
		if !ok || token != want {
			t.Errorf("%q: %q %v", text, token, ok)
		}
	}
}

// A text that may read as a number, and one that cannot.
func TestJoinWrNumberRE(t *testing.T) {
	for s, want := range map[string]bool{
		"5": true, " 5": true, "5 ": true, "\x0b5": true, "+5": true, "5.0": true, ".5": true, "5.": true, "1e2": true, "1e-400": true,
		"0x5": true, "0x5.0": true, "0X5.": true, "nan": true, "-NaN": true, "nan(5)": true, "inf": true, "+Infinity": true,
		"12345678901234567890": true,
		"a1":                   false, "3fa9c1": false, "5a": false, "1_0": false, "0b101": false, "0o5": false, "": false, "-": false, "e5": false, "1e": false,
	} {
		if got := joinWrNumberRE.MatchString(s); got != want {
			t.Errorf("%q: %v", s, got)
		}
	}
}

// A part's place is read from names: the working directory as named, then the path, with no look at the disk.
func TestJoinPartNamed(t *testing.T) {
	for _, c := range [][3]string{
		{"/r/a", "5.md", "/r/a/5.md"}, {"/r/a/", "./5.md", "/r/a/5.md"}, {"/r/held", "../a/5.md", "/r/a/5.md"},
		{"/r", "/x//a/./5.md", "/x/a/5.md"}, {"/", "../5.md", "/5.md"},
	} {
		if got := joinPartNamed(c[0], c[1]); got != c[2] {
			t.Errorf("%q %q: %q", c[0], c[1], got)
		}
	}
}

// A timed decision is asked about by the names the part was given under, each way of spelling them, and is
// refused where those names spell no sprint.
func TestJoinPartRulingTimedByNames(t *testing.T) {
	s := joinRulingTestTimed(t, "")
	slot := record.OutputPath(s.w, "planning-artifacts/s7")
	body := joinPartMoreRuled("DP-7-1")
	joinPartTestPut(t, s.w, slot+"/shards/held/5.md", body)
	joinPartMoreLink(t, "held", slot+"/shards/prd-repair-p1")
	joinPartMoreLink(t, slot+"/shards/held", s.w.Root+"/alias")
	for _, c := range [][2]string{
		{slot + "/shards/prd-repair-p1", "./5.md"}, {slot + "/shards/prd-repair-p1", "../prd-repair-p1/5.md"},
		{slot + "/shards/held", "../prd-repair-p1/5.md"}, {slot + "/shards", "./prd-repair-p1/5.md"},
		{slot, "./shards/prd-repair-p1/5.md"}, {"/", slot + "/shards/prd-repair-p1/./5.md"},
	} {
		w := s.w
		w.Cwd = c[0]
		s.asked = nil
		a := JoinCheckPart(w, c[1], []byte(body))
		if a.Fault != "" || len(s.asked) != 1 || !strings.Contains(strings.Join(s.asked[0], "|"), "|RULING F-1 in prd-repair-p1/5.md|") {
			t.Errorf("from %s, %s: %+v, asked %q", c[0], c[1], a, s.asked)
		}
	}
	for _, c := range [][2]string{{s.w.Root + "/alias", "5.md"}, {s.w.Root, "alias/5.md"}, {"/", s.w.Root + "/alias/5.md"}} {
		w := s.w
		w.Cwd = c[0]
		s.asked = nil
		a := JoinCheckPart(w, c[1], []byte(body))
		got := false
		for _, r := range a.Refusals {
			got = got || strings.Contains(r, "this record's sprint is unknown")
		}
		if !got || len(s.asked) != 0 {
			t.Errorf("outside the layout, from %s, %s: %+v, asked %q", c[0], c[1], a, s.asked)
		}
	}
}

// A `..` step that crosses a link names a directory the part is not in: the check answers nothing.
func TestJoinPartNamedAcrossALink(t *testing.T) {
	w, _ := basetest.World(t)
	far := w.Root + "/far"
	other := w
	other.Root = far + "/top"
	body := joinPartTestGood
	real := record.OutputPath(other, joinPartMoreRel)
	joinPartTestPut(t, w, real, body)
	joinPartTestPut(t, w, far+"/top/sub/x", "")
	joinPartTestPut(t, w, w.Root+"/box/x", "")
	joinPartMoreLink(t, far+"/top/sub", w.Root+"/box/link")
	path := w.Root + "/box/link/../" + record.OutputName + "/" + joinPartMoreRel
	a := JoinCheckPart(w, path, []byte(body))
	if !strings.Contains(a.Fault, "crosses a link") || joinPartTestHas(a.Lines, "CHECK-PART: ") {
		t.Errorf("%+v", a)
	}
	if a := JoinCheckPart(w, real, []byte(body)); strings.Contains(a.Fault, "crosses a link") {
		t.Errorf("the plain path: %+v", a)
	}
}

// An operator's words for a part named by a path that spells no layout are looked up in the project's history.
func TestJoinPartRulingFromInsideAnotherTree(t *testing.T) {
	const iso = "2030-01-01T00:00:00Z"
	w, _ := basetest.World(t)
	other := w
	other.Root = w.Root + "/other"
	body := joinPartMoreRuled(iso)
	far := record.OutputPath(other, joinPartMoreRel)
	joinPartTestPut(t, w, far, body)
	joinPartTestPut(t, w, record.HistoryRequestsPath(other), "# H\n\n"+record.DecHistFormat(record.DecHistEntry{Heading: iso + " -- (typed)", Body: "words"}))
	if a := JoinCheckPart(w, far, []byte(body)); a.Fault != "" || len(a.Refusals) != 0 {
		t.Fatalf("by its whole path: %+v", a)
	}
	in := w
	in.Cwd = joinPathDir(far)
	a := JoinCheckPart(in, joinBase(far), []byte(body))
	if a.Fault != "" || len(a.Refusals) != 1 || !strings.Contains(a.Refusals[0], "resolves to nothing in "+record.HistoryRequestsPath(w)) {
		t.Errorf("from inside: %+v", a)
	}
}

// A path that spells the layout with a `.` or `..` step for its repair directory answers nothing.
func TestJoinPartDotForTheRepairDir(t *testing.T) {
	w, _ := basetest.World(t)
	slot := record.OutputPath(w, "planning-artifacts/s7")
	joinPartTestPut(t, w, slot+"/shards/7.md", joinPartTestGood)
	joinPartTestPut(t, w, slot+"/7.md", joinPartTestGood)
	for _, path := range []string{slot + "/shards/./7.md", slot + "/shards/../7.md", record.OutputName + "/planning-artifacts/s7/shards/./7.md"} {
		a := JoinCheckPart(w, path, []byte(joinPartTestGood))
		if !strings.Contains(a.Fault, "where its repair directory stands") || joinPartTestHas(a.Lines, "CHECK-PART: ") {
			t.Errorf("%s: %+v", path, a)
		}
	}
}
