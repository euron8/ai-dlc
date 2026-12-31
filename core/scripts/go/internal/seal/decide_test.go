package seal

import (
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

// Paths in these tests are built from parts: the old suite's checks read this file as text.
const (
	tPlan   = planningName
	tReview = "docs" + "/reviews/"
)

type tSetCase struct {
	rel  string
	want bool
}

// The two sealed sets: each declared shape, and the nearest path outside it. The comparison with the
// shell reads the same tables.
var tSealedCases = []tSetCase{
	{tPlan + "/s3/shards/arch-p1/a.md", true},
	{tPlan + "/s3/shards/arch-p1/sections/01.md", true}, // any depth under shards/
	{tPlan + "/s12x/shards/requirements-elicitation/b.md", true},
	// A newline in a name is a character like another, as in the shell's patterns.
	{tPlan + "/s3/shards/arch\np1/a.md", true},
	{tPlan + "/s3\nx/a-repair-p1.md", true},
	{"gate-adjudication/n\n1.part-1of3.jsonl", true},
	{"specs/s3/sl\nug/SPEC.md", true},
	{"specs/s3/sl\nug/.memlog.md", true},
	{tPlan + "/s3/shards/a.md", false},          // no directory under shards/
	{tPlan + "/s3/shards/arch-p1/a.txt", false}, // not .md
	{tPlan + "/sx/shards/arch-p1/a.md", false},  // no sprint number
	{tPlan + "/3/shards/arch-p1/a.md", false},   // no s
	{"x/" + tPlan + "/s3/shards/p/a.md", false}, // not from the state directory
	{tPlan + "/s3/arch-repair-p2.md", true},     // a joined record
	{tPlan + "/s3/deep/gate-x-repair-p1.md", true},
	{tPlan + "/s3/arch-repairs.txt", false},
	{tPlan + "/s3/arch-adversarial-p2.md", false}, // a pass file is outside the set
	{"gate-adjudication/n1.part-1of3.jsonl", true},
	{"gate-adjudication/n1.jsonl", false}, // the merged verdict
	{"gate-adjudication/n1.part-1of3.json", false},
	{"specs/s3/slug/SPEC.md", true},
	{"specs/s3/slug/.memlog.md", true},
	{"specs/s3/SPEC.md", false},
	{"specs/s3/slug/SPEC.md.bak", false},
	{"specs/s3/slug/memlog.md", false},
	{"pipeline-snapshot.md", false},
}

var tReviewCases = []tSetCase{
	{tReview + "s3/shards/1-code-review-abc123/a.md", true},
	{tReview + "s3/shards/1-code-review-abc123-p2/sub/a.md", true},
	{tReview + "s3/shards/2-qa-validation-abc123/a.md", true},
	{tReview + "s3/shards/1-code-review-abc\n123/sub\ndir/a.md", true},
	{tReview + "s3/shards/2-qa-validation-abc\n123/a.md", true},
	{tReview + "s3/shards/2-other-abc123/a.md", false},
	{tReview + "s3/1-code-review-abc/a.md", false},
	{tReview + "sx/shards/1-code-review-abc/a.md", false},
	{tReview + "s3/shards/1-code-review-abc/a.txt", false},
	{"x/" + tReview + "s3/shards/1-code-review-abc/a.md", false},
	{tPlan + "/s3/shards/arch-p1/a.md", false},
}

func TestSealedSets(t *testing.T) {
	for _, c := range tSealedCases {
		if got := Sealed(c.rel); got != c.want {
			t.Errorf("Sealed(%q) = %v", c.rel, got)
		}
	}
	for _, c := range tReviewCases {
		if got := SealedReview(c.rel); got != c.want {
			t.Errorf("SealedReview(%q) = %v", c.rel, got)
		}
		if c.want && !looksReview("/w/"+c.rel) {
			t.Errorf("looksReview misses %q", c.rel)
		}
	}
	if looksReview("/w/" + tPlan + "/s3/shards/a/b.md") {
		t.Error("looksReview takes a planning shard")
	}
}

func TestAgentID(t *testing.T) {
	for id, want := range map[string]bool{
		"a0123456789abcdef":  true,
		"a0123456789abcde":   false, // fifteen
		"a0123456789abcdef0": false, // seventeen
		"b0123456789abcdef":  false,
		"a0123456789ABCDEF":  false,
		"":                   false,
	} {
		if AgentID(id) != want {
			t.Errorf("AgentID(%q) = %v", id, !want)
		}
	}
}

const tMark = seatMarker + "step adversary sha=x"

var tBodyCases = []struct {
	name, text, drop, keep, last string
}{
	{"a final newline", "a\nb\n" + tMark + "\n", "a\nb\n", "a\nb\n" + tMark + "\n", tMark},
	{"no final newline", "a\nb\n" + tMark, "a\nb\n", "a\nb\n" + tMark + "\n", tMark},
	{"trailing blank lines", "a\n" + tMark + "\n\n \t\n", "a\n", "a\n" + tMark + "\n", tMark},
	{"a blank line inside", "a\n\nb\n", "a\n\n", "a\n\nb\n", "b"},
	{"one line", "only", "", "only\n", "only"},
	{"only blank lines", "\n \n", "", "", ""},
	{"empty", "", "", "", ""},
	{"a carriage return is no blank", "a\n\r\n", "a\n", "a\n\r\n", "\r"},
}

func TestBody(t *testing.T) {
	const mark = tMark
	for _, c := range tBodyCases {
		if got := string(Body([]byte(c.text), false)); got != c.drop {
			t.Errorf("%s: the body above the last line is %q", c.name, got)
		}
		if got := string(Body([]byte(c.text), true)); got != c.keep {
			t.Errorf("%s: the body with the last line is %q", c.name, got)
		}
		if got := LastLine([]byte(c.text)); got != c.last {
			t.Errorf("%s: the last line is %q", c.name, got)
		}
	}
	if Sha(nil) != "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
		t.Error("the hash of nothing")
	}
	if BodyHash([]byte("a\n"+mark+"\n"), false) != Sha([]byte("a\n")) {
		t.Error("BodyHash is not the hash of Body")
	}
	// A review row's body leaves out a closing seat marker, and nothing else.
	if reviewBodyHash([]byte("a\n"+mark+"\n")) != Sha([]byte("a\n")) || reviewBodyHash([]byte("a\nb\n")) != Sha([]byte("a\nb\n")) {
		t.Error("the body hash a review row carries")
	}
}

func tRows(t *testing.T, lines ...string) []record.ArtifactRow {
	t.Helper()
	rows, skipped, _ := record.ArtifactParse([]byte(strings.Join(lines, "")))
	if skipped != 0 {
		t.Fatalf("%d test lines did not parse", skipped)
	}
	return sealRows(rows)
}

func tSeal(s record.ArtifactSeal) string { return string(record.ArtifactSealEncode(s)) }

// newestFor and lastToolFor are the two selections over the rows of this tree for a path.
func newestFor(rows []record.ArtifactRow, path, root string) (record.ArtifactSeal, bool) {
	return newestOf(named(rows, path, root))
}

func lastToolFor(rows []record.ArtifactRow, path, root string) (record.ArtifactSeal, bool) {
	return lastToolOf(named(rows, path, root))
}

func TestRowDecisions(t *testing.T) {
	const p, root, ts = "st/" + tPlan + "/s3/shards/a-p1/x.md", "/r", "2030-01-02T03:04:05Z"
	seal := func(actor, sha, at string, more ...func(*record.ArtifactSeal)) string {
		s := record.ArtifactSeal{TS: ts, Path: p, Actor: actor, Root: at, SHA256: sha}
		if actor == ActorAgent {
			s.AgentID = "a0123456789abcdef"
		}
		for _, m := range more {
			m(&s)
		}
		return tSeal(s)
	}
	rows := tRows(t,
		seal(ActorAgent, "1", root),
		seal(ActorAgent, "2", root), // the same second: file order decides
		seal(ActorAgent, "3", "/other"),
		`{"kind":"artifact-write","path":"`+p+`","root":"/r"}`+"\n",
	)
	if r, ok := newestFor(rows, p, root); !ok || r.SHA256 != "2" {
		t.Errorf("newest by file order: %+v %v", r, ok)
	}
	if r, ok := newestFor(rows, p, "/other"); !ok || r.SHA256 != "3" {
		t.Errorf("another tree's row: %+v %v", r, ok)
	}
	if _, ok := newestFor(rows, p, "/third"); ok {
		t.Error("a tree with no row of its own got one")
	}
	if _, ok := newestFor(rows, "st/other.md", root); ok {
		t.Error("another path got a row")
	}
	// An older row that matches does not acquit: only the newest is compared.
	if got := compare(record.ArtifactSeal{SHA256: "2"}, true, "1"); got != StatusMismatch {
		t.Error(got)
	}
	if compare(record.ArtifactSeal{SHA256: "2"}, true, "2") != StatusMatch || compare(record.ArtifactSeal{}, false, "2") != StatusNone ||
		compare(record.ArtifactSeal{SHA256: ""}, true, "") != StatusMismatch {
		t.Error("compare")
	}
	// A row that names no root is this tree's.
	rows = tRows(t, seal(ActorAgent, "1", root), seal(ActorSession, "4", ""))
	if r, ok := newestFor(rows, p, root); !ok || r.SHA256 != "4" {
		t.Errorf("a row with no root: %+v", r)
	}

	// The last tool row: a program's row after a session's edit does not hide the edit.
	rows = tRows(t, seal(ActorAgent, "1", root), seal(ActorSession, "2", root), seal(ProgramActor+ProgramWait, "3", root))
	if r, ok := lastToolFor(rows, p, root); !ok || r.Actor != ActorSession || r.AgentID != "" || r.SHA256 != "2" {
		t.Errorf("last tool row: %+v", r)
	}
	if r, _ := newestFor(rows, p, root); r.Actor != ProgramActor+ProgramWait {
		t.Errorf("newest row: %+v", r)
	}
	if _, ok := lastToolFor(tRows(t, seal(ProgramActor+"x", "1", root)), p, root); ok {
		t.Error("a program's row read as a tool's")
	}

	// The first tool time: program rows, review rows and another tree's rows do not count.
	at := func(when string) func(*record.ArtifactSeal) { return func(s *record.ArtifactSeal) { s.TS = when } }
	body := func(s *record.ArtifactSeal) { s.BodySHA = "bb" }
	rows = tRows(t,
		seal(ProgramActor+"x", "1", root, at("2030-01-01T00:00:00Z")),
		seal(ActorAgent, "1", root, at("2030-01-01T00:00:01Z"), body),
		seal(ActorAgent, "1", "/other", at("2030-01-01T00:00:02Z")),
		seal(ActorSession, "1", root, at("2030-01-03T00:00:00Z")),
		seal(ActorAgent, "1", "", at("2030-01-02T00:00:00Z")),
	)
	if got, ok := firstToolTime(rows, root); !ok || got != "2030-01-02T00:00:00Z" {
		t.Errorf("first tool time %q %v", got, ok)
	}
	if _, ok := firstToolTime(rows[:1], root); ok {
		t.Error("a program row counted as the recorder's first run")
	}

	// Attestation: the program's own newest row, at any root; another program's row never attests.
	rows = tRows(t, seal(ProgramActor+"merge", "1", root), seal(ProgramActor+"merge", "2", "/other"), seal(ProgramActor+"join", "9", root), seal(ActorAgent, "9", root))
	got := programNewest(rows, "merge")
	if len(got) != 1 || got[p].SHA256 != "2" {
		t.Errorf("program rows: %+v", got)
	}
	if len(programNewest(rows, "mer")) != 0 {
		t.Error("a name that is the start of another's matched")
	}
	for _, c := range []struct {
		has        bool
		want, have string
		out        string
	}{{false, "", "2", AttestNone}, {true, "2", "2", AttestAttested}, {true, "2", "3", AttestDiffers}, {true, "2", "", AttestDiffers}, {true, "", "", AttestDiffers}} {
		if a := attest(record.ArtifactSeal{SHA256: c.want}, c.has, c.have); a != c.out {
			t.Errorf("attest(%v, %q, %q) = %s", c.has, c.want, c.have, a)
		}
	}

	for _, c := range []struct {
		in   []string
		want string
	}{
		{[]string{StatusMatch, StatusNone, StatusMismatch, StatusUnsealed}, StatusMismatch},
		{[]string{StatusMatch, StatusNone, StatusUnsealed}, StatusNone},
		{[]string{StatusUnsealed, StatusMatch}, StatusMatch},
		{[]string{StatusUnsealed}, ""},
		{nil, ""},
	} {
		if got := worst(c.in); got != c.want {
			t.Errorf("worst(%v) = %q", c.in, got)
		}
	}
}

func TestWriterAndRemedy(t *testing.T) {
	if got := writer(ActorAgent, "a1", "Edit"); got != "agent a1 (Edit)" {
		t.Error(got)
	}
	if got := writer(ActorSession, "", ""); !strings.Contains(got, "top-level session") || !strings.Contains(got, "(tool)") {
		t.Error(got)
	}
	if got := writer(ProgramActor+"merge", "", ""); got != "program merge" {
		t.Error(got)
	}
	shard, repair, part, joined := tPlan+"/s3/shards/a-p1/x.md", tPlan+"/s3/shards/a-repair-p1/x.md", "gate-adjudication/n.part-1of2.jsonl", tPlan+"/s3/a-repair-p1.md"
	spec := "specs/s3/a/SPEC.md"
	for _, c := range []struct{ actor, rel, has string }{
		{ActorAgent, tReview + "s3/shards/1-code-review-a/x.md", "re-dispatch the reviewer"},
		{ActorAgent, shard, "re-dispatch the adversary"},
		{ProgramActor + ProgramWait, shard, "`/e/go/ai-dlc round mark _bmad-output/" + shard + " <step> <seat> <shard>... findings=<n>`"},
		{ProgramActor + ProgramWait, repair, "`/e/go/ai-dlc round mark _bmad-output/" + repair + " <step> remediator <shard>... findings=<n>`"},
		{ProgramActor + ProgramWait, joined, "`/e/go/ai-dlc round mark --repair _bmad-output/" + joined + " <pass>`"},
		{ActorAgent, repair, "restore the file with Write or Edit"},
		{ActorSession, part, "re-dispatch the gate-adjudicator"},
		{ProgramActor + "join-remediator-shards", joined, "restore its bytes with Edit, which seals them again"},
		{ProgramActor + "requirements-bookkeeping", spec, "restore its bytes with Edit, which seals them again"},
		{ProgramActor + "another", joined, "restore its bytes with Edit, which seals them again"},
		{ActorSession, joined, "restore the file with Write or Edit"},
	} {
		if got := remedy("/e", c.actor, c.rel, "_bmad-output/"+c.rel); !strings.Contains(got, c.has) {
			t.Errorf("remedy(%s, %s) = %q", c.actor, c.rel, got)
		}
		if name, is := strings.CutPrefix(c.actor, ProgramActor); is && strings.Contains(remedy("/e", c.actor, c.rel, "_bmad-output/"+c.rel), name) {
			t.Errorf("remedy(%s, %s) gives the row's name for a command", c.actor, c.rel)
		}
	}
	text := mismatchText("/e", record.ArtifactSeal{Actor: ActorAgent, AgentID: "a1", Tool: "Write", SHA256: "aa"}, "", shard, "_bmad-output/"+shard)
	for _, want := range []string{"agent a1 (Write)", "<no ts>", "sha256 aa", "<unreadable>", "re-dispatch the adversary"} {
		if !strings.Contains(text, want) {
			t.Errorf("the mismatch sentence lacks %q: %s", want, text)
		}
	}
}

func TestToolRoot(t *testing.T) {
	for _, c := range [][2]string{
		{"", "/"}, // the state directory stands under the file system's root
		{"/other/tree", "/other/tree"},
	} {
		if got := toolRoot(c[0]); got != c[1] {
			t.Errorf("toolRoot(%q) = %q", c[0], got)
		}
	}
	if _, raw, ok := normPath("/"+record.OutputName+"/"+tPlan+"/s3/shards/a/b.md", record.OutputName, "/p/"+record.OutputName); !ok || raw != "" {
		t.Errorf("a state directory under the root: raw root %q %v", raw, ok)
	}
}

func TestNormPath(t *testing.T) {
	const name, state = "out", "/proj/out"
	for _, c := range []struct {
		fp, rel, root string
		ok            bool
	}{
		{"/proj/out/" + tPlan + "/s1/shards/a/b.md", "out/" + tPlan + "/s1/shards/a/b.md", "/proj", true},
		{"/proj/out/x/out/y.md", "out/x/out/y.md", "/proj", true}, // a directory below that shares the name does not move the cut
		{"/wt/out/specs/s1/a/SPEC.md", "out/specs/s1/a/SPEC.md", "/wt", true},
		{"out/specs/s1/a/SPEC.md", "", "", false}, // a file is placed by its whole path, never by a relative one
		{"/proj/src/a.md", "", "", false},
		{"/proj/output/a.md", "", "", false},
		{"specs/s1/a/SPEC.md", "", "", false},
	} {
		rel, root, ok := normPath(c.fp, name, state)
		if rel != c.rel || root != c.root || ok != c.ok {
			t.Errorf("normPath(%q) = %q, %q, %v", c.fp, rel, root, ok)
		}
	}
}

func TestRecordArgs(t *testing.T) {
	good := strings.Repeat("ab", 32)
	for _, c := range []struct {
		program, sha string
		ok           bool
	}{
		{"merge-adversarial-shards", good, true},
		{"program:merge", good, false},
		{"", good, false},
		{"-x", good, false},
		{"Merge", good, false},
		{"merge", "", false},
		{"merge", "XYZ", false},
		{"merge", good + "\n", false},
	} {
		err := recordArgs(c.program, c.sha)
		if (err == nil) != c.ok {
			t.Errorf("recordArgs(%q, %q): %v", c.program, c.sha, err)
		}
		if err != nil && CauseOf(err) != CauseUsage {
			t.Errorf("recordArgs(%q, %q): cause %s", c.program, c.sha, CauseOf(err))
		}
	}
}

func TestMarkerDecisions(t *testing.T) {
	for _, c := range []struct {
		line string
		want marker
	}{
		{seatMarker + "step-3 adversary shard=a sha=abc", marker{markerSeat, "adversary", true, "abc"}},
		{seatMarker + "step-3 adversary", marker{markerSeat, "adversary", false, ""}},
		{seatMarker + "step-3", marker{markerSeat, "", false, ""}},
		{seatMarker + "step-3 adversary sha=", marker{markerSeat, "adversary", true, ""}},
		{seatMarker + "s a sha=1 \t sha=2", marker{markerSeat, "a", true, "2"}},
		{repairMarker + "x sha=ff", marker{markerRepair, repairSeat, true, "ff"}},
		{"repair-complete: parallel x", marker{}},
		{" " + seatMarker + "s a", marker{}}, // the marker starts the line
		{"done", marker{}},
		{"", marker{}},
	} {
		if got := parseMarker(c.line); got != c.want {
			t.Errorf("parseMarker(%q) = %+v", c.line, got)
		}
	}
	for seat, want := range map[string]bool{"adversary": true, "code-reviewer": true, "": false, "-x": false, "a/b": false, "A": false, "a.md": false} {
		if seatNamesRole(seat) != want {
			t.Errorf("seatNamesRole(%q)", seat)
		}
	}
	if st, rel, ok := markerState("/p/o/" + tPlan + "/s1/x/" + tPlan + "/y.md"); !ok || st != "/p/o" || rel != tPlan+"/s1/x/"+tPlan+"/y.md" {
		t.Errorf("markerState: %q %q %v", st, rel, ok)
	}
	if _, _, ok := markerState("/p/o/epics/part-1.md"); ok {
		t.Error("a path with no planning directory was cut")
	}
	for _, c := range []struct {
		name, kind, role string
		closed           bool
	}{
		{"the old instruction", markerSeat, "run " + oldMarkText + "<file>", true},
		{"the new instruction", markerSeat, "run ai-dlc " + MarkInstruction + "<file>", true},
		{"the fallback token beside the instruction", markerSeat, "run " + oldMarkText + "<file>; on " + oldFallbackText + " append a bare line", false},
		{"the fallback token beside the new instruction", markerSeat, MarkInstruction + "f\n" + oldFallbackText, false},
		{"neither", markerSeat, "write the shard", false},
		{"only the old repair instruction", markerSeat, "run " + oldRepairText + " <file>", false},
		{"only the new repair instruction", markerSeat, "run " + MarkRepairInstruction + "<file>", false},
		{"the repair instruction, then the mark", markerSeat, MarkRepairInstruction + "f and " + MarkInstruction + "g", true},
		{"a repair marker, old repair instruction", markerRepair, "run " + oldRepairText + " <file>", true},
		{"a repair marker, new repair instruction", markerRepair, "run " + MarkRepairInstruction + "<file>", true},
		{"a repair marker, only the mark instruction", markerRepair, "run " + MarkInstruction + "<file> and " + oldMarkText + "f", false},
		{"a repair marker, the fallback token", markerRepair, oldRepairText + " " + oldFallbackText, false},
	} {
		if got := windowClosed(c.kind, c.role); got != c.closed {
			t.Errorf("%s: closed = %v", c.name, got)
		}
	}
	if MarkInstruction != "round mark " || MarkRepairInstruction != "round mark --repair " {
		t.Error("the mark instructions are fixed on two cards")
	}
}

func TestReviewJudge(t *testing.T) {
	const mark = seatMarker + "s code-reviewer"
	body := []byte("finding\n")
	marked := []byte("finding\n" + mark + "\n")
	other := []byte("finding\nnot a marker\n")
	agent := record.ArtifactSeal{Actor: ActorAgent, AgentID: "a1", Tool: "Write"}
	session := record.ArtifactSeal{Actor: ActorSession, Tool: "Edit"}
	row := func(sha, bsha string) record.ArtifactSeal {
		r := agent
		r.SHA256, r.BodySHA = sha, bsha
		return r
	}
	for _, c := range []struct {
		name   string
		f      reviewFacts
		status string
		has    string
	}{
		{"no row", reviewFacts{}, ReviewRefused, "carries no content-seal row"},
		{"no row, legacy", reviewFacts{Legacy: true}, ReviewNoRow, "legacy marker"},
		{"the whole file matches", reviewFacts{Data: marked, Has: true, Newest: row(Sha(marked), Sha(body)), HasTool: true, Tool: agent}, ReviewSound, "matches"},
		{"the whole file matches, legacy", reviewFacts{Data: marked, Legacy: true, Has: true, Newest: row(Sha(marked), ""), HasTool: true, Tool: agent}, ReviewSound, ""},
		{"a changed file", reviewFacts{Data: other, Has: true, Newest: row(Sha(marked), Sha(body)), HasTool: true, Tool: agent}, ReviewRefused, "changed after its last sealed write"},
		{"the body matches under a marker, legacy", reviewFacts{Data: marked, Legacy: true, Has: true, Newest: row(Sha(body), Sha(body)), HasTool: true, Tool: agent}, ReviewSound, ""},
		{"the body matches under a marker, not legacy", reviewFacts{Data: marked, Has: true, Newest: row(Sha(body), Sha(body)), HasTool: true, Tool: agent}, ReviewRefused, ""},
		{"the body matches but the last line is no marker, legacy", reviewFacts{Data: other, Legacy: true, Has: true, Newest: row(Sha(body), Sha(body)), HasTool: true, Tool: agent}, ReviewRefused, ""},
		{"a row with no body hash, legacy", reviewFacts{Data: marked, Legacy: true, Has: true, Newest: row(Sha(body), ""), HasTool: true, Tool: agent}, ReviewRefused, ""},
		{"an unreadable file", reviewFacts{Has: true, Newest: row("", ""), HasTool: true, Tool: agent}, ReviewRefused, "<unreadable>"},
		{"last written by the session", reviewFacts{Data: marked, Has: true, Newest: row(Sha(marked), ""), HasTool: true, Tool: session}, ReviewRefused, "not by its reviewer"},
		{"last written by the session, legacy", reviewFacts{Data: marked, Legacy: true, Has: true, Newest: row(Sha(marked), ""), HasTool: true, Tool: session}, ReviewRefused, "not by its reviewer"},
		{"a program row only", reviewFacts{Data: marked, Has: true, Newest: row(Sha(marked), "")}, ReviewSound, ""},
	} {
		c.f.File, c.f.Rel = "f.md", tReview+"s3/shards/1-code-review-a/f.md"
		if c.f.Has {
			c.f.Have = ""
			if c.f.Data != nil {
				c.f.Have = Sha(c.f.Data)
			}
		}
		status, text := reviewJudge("/e", c.f)
		if status != c.status || !strings.Contains(text, c.has) || !strings.Contains(text, "f.md") {
			t.Errorf("%s: %s: %s", c.name, status, text)
		}
	}
	// The rows of a shard: its own path at its own root, exactly.
	const rel, top = "r/x.md", "/wt"
	rows := tRows(t,
		tSeal(record.ArtifactSeal{Path: rel, Root: top, Actor: ActorSession, SHA256: "1"}),
		tSeal(record.ArtifactSeal{Path: rel, Root: top, Actor: ProgramActor + ProgramWait, SHA256: "2"}),
		tSeal(record.ArtifactSeal{Path: rel, Root: "", Actor: ActorAgent, SHA256: "3"}),
		tSeal(record.ArtifactSeal{Path: rel, Root: "/main", Actor: ActorAgent, SHA256: "4"}),
	)
	newest, tool, has, hasTool := reviewPick(rows, rel, top)
	if !has || !hasTool || newest.SHA256 != "2" || tool.SHA256 != "1" {
		t.Errorf("reviewPick: %+v %+v", newest, tool)
	}
	if _, _, has, _ := reviewPick(rows, rel, "/third"); has {
		t.Error("a row with no root, or another root's, matched a review shard")
	}
}

// A root that is absent, empty, null or false names no tree, so its row is this tree's. One of any other kind but
// text cannot be read (rowFault), and no question is asked of its row.
func TestRootKinds(t *testing.T) {
	const p, root = "st/" + tPlan + "/s3/shards/a-p1/x.md", "/r"
	here := tSeal(record.ArtifactSeal{TS: "2030-01-02T03:04:05Z", Path: p, Actor: ActorSession, Root: root, Tool: "Edit", SHA256: "aa"})
	odd := func(rootJSON string) string {
		return `{"v":1,"kind":"content-seal","ts":"2030-01-01T00:00:00Z","path":"` + p + `","actor":"agent","agent_id":"a0123456789abcdef","tool":"Write"` + rootJSON + `,"sha256":"bb"}` + "\n"
	}
	for _, rootJSON := range []string{`,"root":5`, `,"root":0`, `,"root":[]`, `,"root":{}`, `,"root":true`} {
		if why := rowFault(tRows(t, odd(rootJSON))[0]); !strings.Contains(why, "a root that is no text") {
			t.Errorf("root %q: %q", rootJSON, why)
		}
	}
	for rootJSON, counts := range map[string]bool{
		``:              true, // no root at all
		`,"root":""`:    true,
		`,"root":null`:  true,
		`,"root":false`: true,
		`,"root":"/x"`:  false,
		`,"root":"/r"`:  true,
	} {
		rows := tRows(t, here, odd(rootJSON))
		if why := rowFault(rows[0]) + rowFault(rows[1]); why != "" {
			t.Errorf("root %q: %q", rootJSON, why)
		}
		want := "aa"
		if counts {
			want = "bb"
		}
		if row, ok := newestFor(rows, p, root); !ok || row.SHA256 != want {
			t.Errorf("root %q: the newest row is %q", rootJSON, row.SHA256)
		}
		if row, ok := lastToolFor(rows, p, root); !ok || (row.Actor == ActorAgent) != counts {
			t.Errorf("root %q: the last tool row is %s's", rootJSON, row.Actor)
		}
		if ts, ok := firstToolTime(rows, root); !ok || (ts == "2030-01-01T00:00:00Z") != counts {
			t.Errorf("root %q: the first tool time is %s", rootJSON, ts)
		}
	}
}

func named(rows []record.ArtifactRow, path, root string) []record.ArtifactRow {
	var out []record.ArtifactRow
	for _, r := range rows {
		if isNamed(r, path, root) {
			out = append(out, r)
		}
	}
	return out
}

// Every refusal that names the mark that closes a seat's file runs it from the engine it is given, so that a reader
// in another tree runs that engine and not its own.
func TestMarkCommandsRunTheGivenEngine(t *testing.T) {
	const engine, want = "/e x/scripts/ai-dlc", "`'/e x/scripts/ai-dlc'/go/ai-dlc round mark "
	seat, repair := marker{Kind: markerSeat, Seat: "qa"}, marker{Kind: markerRepair}
	row := record.ArtifactSeal{Actor: ProgramActor + ProgramWait, SHA256: "aa"}
	_, judged := reviewJudge(engine, reviewFacts{File: "f.md", Rel: "s3/x-repair-p1.md", Has: true, Newest: row, Data: []byte("b"), Have: Sha([]byte("b"))})
	for label, text := range map[string]string{
		"a changed body":   bodyDiffersText(engine, "f.md", seat, "aa"),
		"no role text":     noRoleText(engine, "f.md", seat, "/r"),
		"a closed window":  closedText(engine, "f.md", repair, "r.md"),
		"a garbled marker": garbledText(engine, "f.md", seat),
		"a program's row":  remedy(engine, row.Actor, "s3/x-repair-p1.md", "s3/x-repair-p1.md"),
		"a changed file":   mismatchText(engine, row, "bb", "s3/x-repair-p1.md", "s3/x-repair-p1.md"),
		"a judged refusal": judged,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%s: %q does not hold %q", label, text, want)
		}
	}
}
