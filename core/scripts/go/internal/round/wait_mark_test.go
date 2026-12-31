package round

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/basetest/routine"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// tWaitPut writes a file under the test's root and returns its absolute path.
func tWaitPut(t *testing.T, w base.World, rel, text string) string {
	t.Helper()
	path := filepath.Join(w.Root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func tWaitRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// tWaitPlanning is a path under the root's planning directory, joined from its parts.
func tWaitPlanning(rel string) string {
	return record.OutputName + "/" + "planning-artifacts" + "/" + rel
}

func tWaitState(w base.World) string { return w.Root + "/" + record.OutputName }

// tWaitMarkCall runs the mark as its registered verb, and hands what it printed on to the World.
func tWaitMarkCall(w base.World, args []string) base.Result {
	r := base.Call(w, WaitMarkVerb, args...)
	_, _ = w.Stdout.Write(r.Printed)
	_, _ = w.Stderr.Write(r.PrintedErr)
	return r
}

// tWaitRow gives a file the seal row of its bytes on disk.
func tWaitRow(t *testing.T, w base.World, file string) {
	t.Helper()
	rec, err := seal.Record(w, tWaitState(w), seal.ProgramWait, seal.Sha([]byte(tWaitRead(t, file))), file)
	if err != nil || rec.Status != seal.RecordAppended {
		t.Fatalf("seeding a row for %s: %+v, %v", file, rec, err)
	}
}

// tWaitTree lists every file under the root with its bytes, the git directory left out.
func tWaitTree(t *testing.T, w base.World) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.Walk(w.Root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if info.Name() == ".git" {
				return filepath.SkipDir
			}
			out[p+"/"] = ""
			return nil
		}
		out[p] = tWaitRead(t, p)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func tWaitSameTree(t *testing.T, name string, before, after map[string]string) {
	t.Helper()
	for p, b := range after {
		if a, ok := before[p]; !ok || a != b {
			t.Errorf("%s: %s appeared or changed", name, p)
		}
	}
	for p := range before {
		if _, ok := after[p]; !ok {
			t.Errorf("%s: %s is gone", name, p)
		}
	}
}

// tWaitJoinStub is a stand-in for the join's calls.
type tWaitJoinStub struct {
	part    waitPartCheck
	partErr error
	seg     waitSegments
	segErr  error
	kept    bool
	party   bool
	rows    func(data []byte) []waitSourceRow
	seen    [][]byte // the bytes CheckPart was given
}

func (s *tWaitJoinStub) CheckPart(_ base.World, _ string, data []byte) (waitPartCheck, error) {
	s.seen = append(s.seen, append([]byte(nil), data...))
	return s.part, s.partErr
}
func (s *tWaitJoinStub) Segments([]byte, bool) (waitSegments, error)     { return s.seg, s.segErr }
func (s *tWaitJoinStub) LaneCopiesKept(base.World, string) (bool, error) { return s.kept, nil }
func (s *tWaitJoinStub) PartyName(string) (bool, error)                  { return s.party, nil }
func (s *tWaitJoinStub) SourceRows(_ string, data []byte) ([]waitSourceRow, error) {
	if s.rows == nil {
		return nil, nil
	}
	return s.rows(data), nil
}

func tWaitJoinSet(t *testing.T, s waitJoinCalls) {
	t.Helper()
	basetest.Alone(t)
	old := waitJoin
	waitJoin = s
	t.Cleanup(func() { waitJoin = old })
}

func tWaitSealed(t *testing.T, name, text, token string) string {
	t.Helper()
	line, ok := waitMarked([]byte(text), token)
	if !ok || waitSealOf([]byte(text)) != waitSealSealed {
		t.Fatalf("%s: the file does not close with a sealed %q marker:\n%s", name, token, text)
	}
	return line
}

func TestWaitMarkClosesAFileWithOneSealedLine(t *testing.T) {
	w, c := basetest.World(t)
	file := tWaitPut(t, w, "notes/x.md", "# findings\n\nbody\n\n\n")
	r := tWaitMarkCall(w, []string{file, "s1", "dev", "1", "findings=2"})
	if r.Exit != 0 {
		t.Fatalf("exit %d: %s", r.Exit, c.Stderr())
	}
	got := tWaitRead(t, file)
	line := tWaitSealed(t, "first mark", got, WaitSeatToken)
	want := "# findings\n\nbody\n" + line + "\n"
	if got != want || !strings.HasPrefix(line, "seat-complete: s1 dev 1 sha=") || !strings.HasSuffix(line, " findings=2") {
		t.Errorf("the file is\n%q\nwant\n%q", got, want)
	}
	if r.Values[WaitValueLine] != line || c.Stdout() != "MARKED "+file+" -- "+line+"\n" {
		t.Errorf("answer %q, printed %q", r.Values[WaitValueLine], c.Stdout())
	}
	if _, err := os.Stat(tWaitState(w)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a mark made the state directory: %v", err)
	}

	// marking again replaces the line, it does not stack a second one
	if r := tWaitMarkCall(w, []string{file, "s1", "dev", "1", "findings=3"}); r.Exit != 0 {
		t.Fatalf("second mark: exit %d: %s", r.Exit, c.Stderr())
	}
	again := tWaitRead(t, file)
	if strings.Count(again, WaitSeatToken) != 1 || !strings.HasSuffix(again, " findings=3\n") || !strings.HasPrefix(again, "# findings\n\nbody\nseat-complete: ") {
		t.Errorf("after a second mark the file is\n%q", again)
	}
	tWaitSealed(t, "second mark", again, WaitSeatToken)
}

func TestWaitMarkRepairClosesARecordAndLeavesASeatLineInPlace(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t)
	file := tWaitPut(t, w, "notes/rec.md", "entry\nseat-complete: coe remediator 1 sha=0 findings=1\n")
	r := tWaitMarkCall(w, []string{WaitMarkRepairFlag, file, "2"})
	if r.Exit != 0 {
		t.Fatalf("exit %d: %s", r.Exit, c.Stderr())
	}
	got := tWaitRead(t, file)
	line := tWaitSealed(t, "repair", got, WaitRepairToken)
	if got != "entry\nseat-complete: coe remediator 1 sha=0 findings=1\n"+line+"\n" || !strings.HasPrefix(line, "repair-complete: serial 2 sha=") || strings.Contains(line, "findings") {
		t.Errorf("the record is\n%q", got)
	}
	if !strings.HasPrefix(c.Stdout(), "MARKED "+file+" -- repair-complete: serial 2 sha=") {
		t.Errorf("printed %q", c.Stdout())
	}
}

func TestWaitMarkRefusesWordsThatAreNoMark(t *testing.T) {
	basetest.Beside(t)
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"no file", nil},
		{"an empty file word", []string{""}},
		{"three words", []string{"F", "s1", "dev", "findings=1"}},
		{"no count word", []string{"F", "s1", "dev", "1", "2"}},
		{"a count with a letter", []string{"F", "s1", "dev", "1", "findings=1x"}},
		{"a count with no digit", []string{"F", "s1", "dev", "1", "findings="}},
		{"a signed count", []string{"F", "s1", "dev", "1", "findings=-1"}},
		{"a count in other digits", []string{"F", "s1", "dev", "1", "findings=٣"}},
		{"a count no int holds", []string{"F", "s1", "dev", "1", "findings=99999999999999999999999"}},
		{"a capital in the count word", []string{"F", "s1", "dev", "1", "Findings=1"}},
		{"an empty field", []string{"F", "s1", "", "1", "findings=1"}},
		{"a line break in a field", []string{"F", "s1", "dev\nx", "1", "findings=1"}},
		{"a carriage return in a field", []string{"F", "s1", "dev\r", "1", "findings=1"}},
		{"a repair with no pass", []string{WaitMarkRepairFlag, "F"}},
		{"a repair with two words", []string{WaitMarkRepairFlag, "F", "1", "2"}},
		{"the repair flag after the file", []string{"F", WaitMarkRepairFlag, "1"}},
		{"a step up in the path", []string{"notes/../notes/x.md", "s1", "dev", "1", "findings=1"}},
	} {
		w, c := basetest.World(t)
		file := tWaitPut(t, w, "notes/x.md", "body\n")
		args := append([]string(nil), tc.args...)
		for i, a := range args {
			if a == "F" {
				args[i] = file
			}
		}
		before := tWaitTree(t, w)
		r := tWaitMarkCall(w, args)
		if r.Exit != 2 || r.Values[WaitValueRefused] != waitMarkCauseUsage || !strings.Contains(c.Stderr(), "Nothing was written.") {
			t.Errorf("%s: exit %d, cause %q, said %q", tc.name, r.Exit, r.Values[WaitValueRefused], c.Stderr())
		}
		tWaitSameTree(t, tc.name, before, tWaitTree(t, w))
	}
	// the nearest miss: four plain words and a count are a mark
	w, c := basetest.World(t)
	file := tWaitPut(t, w, "notes/x.md", "body\n")
	if r := tWaitMarkCall(w, []string{file, "s1", "dev", "1", "findings=0"}); r.Exit != 0 {
		t.Errorf("a plain mark: exit %d: %s", r.Exit, c.Stderr())
	}
}

func TestWaitMarkRefusesAFileItCannotClose(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		exit       int
		cause      string
	}{
		{"an empty file", "", 1, waitMarkCauseFile},
		{"an open fence", "body\n```\ncode\n", 1, waitMarkCauseFence},
		{"a fence closed by a shorter run", "body\n````\ncode\n```\n", 1, waitMarkCauseFence},
		{"a fence closed by the other character", "body\n~~~\ncode\n```\n", 1, waitMarkCauseFence},
	} {
		w, c := basetest.World(t)
		file := tWaitPut(t, w, "notes/x.md", tc.text)
		before := tWaitTree(t, w)
		r := tWaitMarkCall(w, []string{file, "s1", "dev", "1", "findings=1"})
		if r.Exit != tc.exit || r.Values[WaitValueRefused] != tc.cause {
			t.Errorf("%s: exit %d, cause %q, said %q", tc.name, r.Exit, r.Values[WaitValueRefused], c.Stderr())
		}
		tWaitSameTree(t, tc.name, before, tWaitTree(t, w))
	}
	w, c := basetest.World(t)
	missing := filepath.Join(w.Root, "notes", "none.md")
	if r := tWaitMarkCall(w, []string{missing, "s1", "dev", "1", "findings=1"}); r.Exit != 2 || r.Values[WaitValueRefused] != waitMarkCauseFile {
		t.Errorf("a missing file: exit %d, %q", r.Exit, c.Stderr())
	}
	dir := filepath.Join(w.Root, "notes")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if r := tWaitMarkCall(w, []string{dir, "s1", "dev", "1", "findings=1"}); r.Exit != 2 || r.Values[WaitValueRefused] != waitMarkCauseFile {
		t.Errorf("a directory: exit %d, %q", r.Exit, c.Stderr())
	}
	// the nearest miss: a fence that is closed takes the marker
	closed := tWaitPut(t, w, "notes/ok.md", "body\n```\ncode\n```  \n")
	if r := tWaitMarkCall(w, []string{closed, "s1", "dev", "1", "findings=1"}); r.Exit != 0 {
		t.Errorf("a closed fence: exit %d: %s", r.Exit, c.Stderr())
	}
}

func TestWaitMarkHoldsARowedFileToItsRowAndRecordsWhatItWrote(t *testing.T) {
	w, c := basetest.World(t)
	rel := tWaitPlanning("s1/coe-repair-p1.md")
	file := tWaitPut(t, w, rel, "entry one\n")
	tWaitRow(t, w, file)

	if r := tWaitMarkCall(w, []string{WaitMarkRepairFlag, file, "1"}); r.Exit != 0 {
		t.Fatalf("exit %d: %s", r.Exit, c.Stderr())
	}
	written := tWaitRead(t, file)
	tWaitSealed(t, "rowed record", written, WaitRepairToken)
	row, ok, err := seal.NewestRow(w, tWaitState(w), file)
	if err != nil || !ok || row.SHA256 != seal.Sha([]byte(written)) || row.Actor != seal.ProgramActor+seal.ProgramWait {
		t.Errorf("the newest row is %+v (ok %v, err %v); want the program's row for the written bytes", row, ok, err)
	}

	// bytes that changed outside a write tool are never sealed
	if err := os.WriteFile(file, []byte(written+"amended\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := tWaitTree(t, w)
	r := tWaitMarkCall(w, []string{WaitMarkRepairFlag, file, "1"})
	if r.Exit != 1 || r.Values[WaitValueRefused] != waitMarkCauseSeal {
		t.Errorf("amended bytes: exit %d, cause %q, %s", r.Exit, r.Values[WaitValueRefused], c.Stderr())
	}
	tWaitSameTree(t, "amended bytes", before, tWaitTree(t, w))
}

func TestWaitMarkGivesAFileWithNoRowNoRow(t *testing.T) {
	w, c := basetest.World(t)
	file := tWaitPut(t, w, tWaitPlanning("s1/coe-repair-p1.md"), "entry one\n")
	other := tWaitPut(t, w, tWaitPlanning("s1/other-repair-p1.md"), "x\n")
	tWaitRow(t, w, other) // the ledger exists and holds a row, for another file
	ledger := tWaitRead(t, record.ArtifactLedgerPath(w))
	if r := tWaitMarkCall(w, []string{WaitMarkRepairFlag, file, "1"}); r.Exit != 0 {
		t.Fatalf("exit %d: %s", r.Exit, c.Stderr())
	}
	tWaitSealed(t, "unrowed record", tWaitRead(t, file), WaitRepairToken)
	if got := tWaitRead(t, record.ArtifactLedgerPath(w)); got != ledger {
		t.Errorf("a file with no row gained one:\n%s", got)
	}
}

func TestWaitMarkNamesItsRowByTheStateDirectoryAsSpelled(t *testing.T) {
	w, c := basetest.World(t)
	real := filepath.Join(w.Root, "elsewhere")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, tWaitState(w)); err != nil {
		t.Fatal(err)
	}
	file := tWaitPut(t, w, tWaitPlanning("s1/coe-repair-p1.md"), "entry one\n")
	tWaitRow(t, w, file)
	if r := tWaitMarkCall(w, []string{WaitMarkRepairFlag, file, "1"}); r.Exit != 0 {
		t.Fatalf("exit %d: %s", r.Exit, c.Stderr())
	}
	sealed, err := seal.Check(w, tWaitState(w), []string{file})
	if err != nil || len(sealed) != 1 || sealed[0].Status != seal.StatusMatch {
		t.Errorf("after the mark the seal check says %+v, %v", sealed, err)
	}
}

func TestWaitMarkDerivesAPartsWordsAndAsksTheJoin(t *testing.T) {
	part := tWaitPlanning("s1/shards/coe-repair-p1/05.md")
	args := func(file string) []string { return []string{file, "typed", "words", "1/3", "findings=1"} }

	// it passes: the words are the path's, whatever was typed, and the join read the bytes that were written
	stub := &tWaitJoinStub{part: waitPartCheck{Verdict: true, Warnings: []string{"WARN: a line of the join"}}}
	tWaitJoinSet(t, stub)
	w, c := basetest.World(t)
	file := tWaitPut(t, w, part, "entry\n")
	if r := tWaitMarkCall(w, args(file)); r.Exit != 0 {
		t.Fatalf("a passing part: exit %d: %s", r.Exit, c.Stderr())
	}
	got := tWaitRead(t, file)
	line := tWaitSealed(t, "part", got, WaitSeatToken)
	if !strings.HasPrefix(line, "seat-complete: coe remediator 05 sha=") || !strings.HasSuffix(line, " findings=1") {
		t.Errorf("the part's line is %q", line)
	}
	if len(stub.seen) != 1 || string(stub.seen[0]) != got {
		t.Errorf("the join read %q, the file is %q", stub.seen, got)
	}
	if !strings.Contains(c.Stderr(), "WARN: a line of the join") {
		t.Errorf("the join's warning was not shown: %q", c.Stderr())
	}

	// it refuses: exit 1, nothing written
	stub.part = waitPartCheck{Refused: []string{"REFUSED: an entry has no disposition"}}
	w, c = basetest.World(t)
	file = tWaitPut(t, w, part, "entry\n")
	before := tWaitTree(t, w)
	if r := tWaitMarkCall(w, args(file)); r.Exit != 1 || r.Values[WaitValueRefused] != waitMarkCauseCheck || !strings.Contains(c.Stderr(), "REFUSED: an entry has no disposition") {
		t.Errorf("a refused part: exit %d, %s", r.Exit, c.Stderr())
	}
	tWaitSameTree(t, "a refused part", before, tWaitTree(t, w))

	// a refusal beside a fault is a refusal: exit 1, nothing written
	stub.part = waitPartCheck{Refused: []string{"REFUSED: an entry has no disposition"}, Fault: "a seat file cannot be read"}
	w, c = basetest.World(t)
	file = tWaitPut(t, w, part, "entry\n")
	before = tWaitTree(t, w)
	if r := tWaitMarkCall(w, args(file)); r.Exit != 1 || r.Values[WaitValueRefused] != waitMarkCauseCheck || !strings.Contains(c.Stderr(), "REFUSED: an entry has no disposition") || !strings.Contains(c.Stderr(), "did not finish: a seat file cannot be read") {
		t.Errorf("a refusal beside a fault: exit %d, %s", r.Exit, c.Stderr())
	}
	tWaitSameTree(t, "a refusal beside a fault", before, tWaitTree(t, w))

	// it gave no verdict: exit 2, nothing written
	for _, s := range []*tWaitJoinStub{
		{part: waitPartCheck{Fault: "its probe failed"}},
		{partErr: errors.New("the part could not be parsed")},
		{part: waitPartCheck{}},
	} {
		tWaitJoinSet(t, s)
		w, c = basetest.World(t)
		file = tWaitPut(t, w, part, "entry\n")
		before = tWaitTree(t, w)
		if r := tWaitMarkCall(w, args(file)); r.Exit != 2 || r.Values[WaitValueRefused] != waitMarkCauseEnv ||
			s.partErr != nil && !strings.Contains(c.Stderr(), s.partErr.Error()) {
			t.Errorf("a check with no verdict (%+v): exit %d, %q", s, r.Exit, c.Stderr())
		}
		tWaitSameTree(t, "no verdict", before, tWaitTree(t, w))
	}

	// a part is never closed as a repair
	w, c = basetest.World(t)
	file = tWaitPut(t, w, part, "entry\n")
	before = tWaitTree(t, w)
	r := tWaitMarkCall(w, []string{WaitMarkRepairFlag, file, "1"})
	want := tByEngine(tBriefEngine(w), WaitMarkVerb, file, "coe", WaitRemediatorSeat, "05", "findings=<n>")
	if r.Exit != 2 || !strings.Contains(c.Stderr(), want) {
		t.Errorf("a part closed as a repair: exit %d, %q; want the command %q", r.Exit, c.Stderr(), want)
	}
	tWaitSameTree(t, "a part closed as a repair", before, tWaitTree(t, w))
}

func TestWaitMarkReplaysARecordThatStatesItWasNot(t *testing.T) {
	text := "## entry\n  - derivations: not replayed\nbody\n"
	rel := tWaitPlanning("s1/coe-repair-p1.md")

	// the line is in the segment this call closes and the file's derivations reproduce: the line is rewritten
	tWaitJoinSet(t, &tWaitJoinStub{seg: waitSegments{NotReplayed: []int{2}}})
	w, c := basetest.World(t)
	file := tWaitPut(t, w, rel, text)
	if r := tWaitMarkCall(w, []string{WaitMarkRepairFlag, file, "1"}); r.Exit != 0 {
		t.Fatalf("a replay: exit %d: %s", r.Exit, c.Stderr())
	}
	got := tWaitRead(t, file)
	if !strings.HasPrefix(got, "## entry\n  - derivations: replayed 0\nbody\nrepair-complete: serial 1 sha=") {
		t.Errorf("after the replay the record is\n%q", got)
	}
	tWaitSealed(t, "replayed", got, WaitRepairToken)

	// the join names no line of this call's segment: the record is sealed as written
	tWaitJoinSet(t, &tWaitJoinStub{})
	w, c = basetest.World(t)
	file = tWaitPut(t, w, rel, text)
	if r := tWaitMarkCall(w, []string{WaitMarkRepairFlag, file, "1"}); r.Exit != 0 || !strings.HasPrefix(tWaitRead(t, file), text) {
		t.Errorf("no line named: exit %d, %q, %s", r.Exit, tWaitRead(t, file), c.Stderr())
	}

	// the join could not read the record: exit 2
	tWaitJoinSet(t, &tWaitJoinStub{segErr: errors.New("unreadable")})
	w, c = basetest.World(t)
	file = tWaitPut(t, w, rel, text)
	if r := tWaitMarkCall(w, []string{WaitMarkRepairFlag, file, "1"}); r.Exit != 2 || tWaitRead(t, file) != text {
		t.Errorf("an unreadable record: exit %d, %s", r.Exit, c.Stderr())
	}
}

func TestWaitMarkHoldsAPartyRecordToTheSourceGrammar(t *testing.T) {
	sealedHead := "old entry\nrepair-complete: serial 1 sha=0\n"
	own := "new entry\n"
	scan := func(ownRows, headRows []waitSourceRow) func([]byte) []waitSourceRow {
		return func(data []byte) []waitSourceRow {
			if string(data) == own {
				return ownRows
			}
			if string(data) == sealedHead {
				return headRows
			}
			return []waitSourceRow{{Kind: waitSourceBadForm, Text: "the scan was given other bytes: " + string(data)}}
		}
	}
	bad := waitSourceRow{Kind: waitSourceBadForm, Text: "a source line names no finding"}
	none := waitSourceRow{Kind: waitSourceNoSource, Text: "an entry has no source line"}
	above := waitSourceRow{Kind: waitSourceNoSource, NoHeading: true, Text: "an entry above every heading has no source line"}
	for _, tc := range []struct {
		name, file string
		party      bool
		own, head  []waitSourceRow
		exit       int
		warns      int
	}{
		{"a bad source line in this call's segment", "x-party-repair-p1.md", true, []waitSourceRow{bad}, nil, 1, 0},
		{"one in an earlier writer's segment", "x-party-repair-p1.md", true, nil, []waitSourceRow{bad}, 0, 1},
		{"an entry with no source line", "x-party-repair-p1.md", true, []waitSourceRow{none}, nil, 1, 0},
		{"one on a round's first record", "x-party-repair.md", true, []waitSourceRow{none}, nil, 1, 0},
		{"one on a name that is no round's own record", "x-party-repair-p1-answer-1.md", true, []waitSourceRow{none}, nil, 0, 1},
		{"a bad line on such a name", "x-party-repair-p1-answer-1.md", true, []waitSourceRow{bad}, nil, 1, 0},
		{"one above every heading under a sealed segment", "x-party-repair-p1.md", true, []waitSourceRow{above}, nil, 0, 1},
		{"one in an earlier segment", "x-party-repair-p1.md", true, nil, []waitSourceRow{none}, 0, 1},
		{"a name the join does not take as a party record", "x-party-repair-p1.md", false, []waitSourceRow{bad}, nil, 0, 0},
		{"a name with no party word", "x-repair-p1.md", true, []waitSourceRow{bad}, nil, 0, 0},
	} {
		tWaitJoinSet(t, &tWaitJoinStub{party: tc.party, rows: scan(tc.own, tc.head)})
		w, c := basetest.World(t)
		file := tWaitPut(t, w, tWaitPlanning("s1/"+tc.file), sealedHead+own)
		before := tWaitTree(t, w)
		r := tWaitMarkCall(w, []string{WaitMarkRepairFlag, file, "2"})
		if r.Exit != tc.exit || strings.Count(c.Stderr(), "WARN: ") != tc.warns {
			t.Errorf("%s: exit %d, said %q", tc.name, r.Exit, c.Stderr())
		}
		if tc.exit != 0 {
			tWaitSameTree(t, tc.name, before, tWaitTree(t, w))
		}
	}
	// with no sealed segment above, an entry above every heading is this call's own and refuses
	tWaitJoinSet(t, &tWaitJoinStub{party: true, rows: func([]byte) []waitSourceRow { return []waitSourceRow{above} }})
	w, c := basetest.World(t)
	file := tWaitPut(t, w, tWaitPlanning("s1/x-party-repair-p1.md"), own)
	if r := tWaitMarkCall(w, []string{WaitMarkRepairFlag, file, "1"}); r.Exit != 1 {
		t.Errorf("no sealed segment above: exit %d, %q", r.Exit, c.Stderr())
	}
}

func TestWaitMarkHoldsAReviewShardToItsKey(t *testing.T) {
	basetest.Beside(t)
	dir := "docs" + "/reviews/s1/shards/3-code-review-0123456789ab/"
	for _, tc := range []struct {
		name, file string
		args       []string
		exit       int
		cause      string
	}{
		{"another shard's key", "03.md", []string{"s1", "code-reviewer", "4", "findings=0"}, 1, waitMarkCauseKey},
		{"a key that is not a number", "03.md", []string{"s1", "code-reviewer", "cross", "findings=0"}, 1, waitMarkCauseKey},
		{"a key in other digits", "03.md", []string{"s1", "code-reviewer", "٣", "findings=0"}, 1, waitMarkCauseKey},
		{"a typed key word", "03.md", []string{"s1", "code-reviewer", "3", "key=3", "findings=0"}, 2, waitMarkCauseUsage},
		{"a typed sha word", "03.md", []string{"s1", "code-reviewer", "3", "sha=0", "findings=0"}, 2, waitMarkCauseUsage},
		{"a key word inside the seat word", "03.md", []string{"s1", "akey=9", "3", "findings=0"}, 2, waitMarkCauseUsage},
		{"a sha word as the step", "03.md", []string{"sha=0", "code-reviewer", "3", "findings=0"}, 2, waitMarkCauseUsage},
		{"a fourth word", "03.md", []string{"s1", "code-reviewer", "3", "of-9", "findings=0"}, 2, waitMarkCauseUsage},
		{"two words in one field", "03.md", []string{"s1 x", "code-reviewer", "3", "findings=0"}, 2, waitMarkCauseUsage},
		{"a field that closes with a blank", "03.md", []string{"s1", "code-reviewer ", "3", "findings=0"}, 2, waitMarkCauseUsage},
		{"a name that is no shard's", "notes.md", []string{"s1", "code-reviewer", "3", "findings=0"}, 2, waitMarkCauseUsage},
		{"a group that is not a number", "cross-x.md", []string{"s1", "code-reviewer", "cross-x", "findings=0"}, 2, waitMarkCauseUsage},
	} {
		w, c := basetest.World(t)
		file := tWaitPut(t, w, dir+tc.file, "## Findings\n\nnone\n")
		before := tWaitTree(t, w)
		r := tWaitMarkCall(w, append([]string{file}, tc.args...))
		if r.Exit != tc.exit || r.Values[WaitValueRefused] != tc.cause {
			t.Errorf("%s: exit %d, cause %q, said %q", tc.name, r.Exit, r.Values[WaitValueRefused], c.Stderr())
		}
		tWaitSameTree(t, tc.name, before, tWaitTree(t, w))
	}
	// the key as the file spells it, and with its zeros dropped, gets past the key and to the merge's own
	// check, which refuses a shard with no seal row and no header: still nothing is written
	for _, typed := range []string{"03", "3", "003"} {
		w, c := basetest.World(t)
		file := tWaitPut(t, w, dir+"03.md", "## Findings\n\nnone\n")
		before := tWaitTree(t, w)
		r := tWaitMarkCall(w, []string{file, "s1", "code-reviewer", typed, "findings=0"})
		if r.Exit == 0 || r.Values[WaitValueRefused] == waitMarkCauseKey || r.Values[WaitValueRefused] == waitMarkCauseUsage {
			t.Errorf("key %q: exit %d, cause %q, said %q", typed, r.Exit, r.Values[WaitValueRefused], c.Stderr())
		}
		tWaitSameTree(t, "key "+typed, before, tWaitTree(t, w))
	}
}

// tWaitSpyFS runs a function when a file is about to be replaced.
type tWaitSpyFS struct {
	base.FS
	onWrite func()
}

func (s tWaitSpyFS) WriteFile(path string, data []byte, mode uint32) error {
	if s.onWrite != nil {
		s.onWrite()
	}
	return s.FS.WriteFile(path, data, mode)
}

func TestWaitMarkToldToStopWritesNothingOrFileAndRow(t *testing.T) {
	rel := tWaitPlanning("s1/coe-repair-p1.md")

	// told to stop before the write: nothing is written
	w, c := basetest.World(t)
	file := tWaitPut(t, w, rel, "entry one\n")
	tWaitRow(t, w, file)
	before := tWaitTree(t, w)
	stopped := w
	stopped.AtExit = func(f func(base.World)) { f(w) } // the exit function runs at once: the program is stopping
	r := tWaitMarkCall(stopped, []string{WaitMarkRepairFlag, file, "1"})
	if r.Exit != 2 || r.Values[WaitValueRefused] != waitMarkCauseStopped {
		t.Errorf("stopped before the write: exit %d, cause %q, %s", r.Exit, r.Values[WaitValueRefused], c.Stderr())
	}
	tWaitSameTree(t, "stopped before the write", before, tWaitTree(t, w))

	// told to stop while the file is being replaced: the exit function waits until the row is written
	w, c = basetest.World(t)
	file = tWaitPut(t, w, rel, "entry one\n")
	tWaitRow(t, w, file)
	var exit func(base.World)
	done, exiting := make(chan struct{}), make(chan routine.ID, 1)
	rowAtExit := make(chan bool, 1)
	spied := w
	spied.AtExit = func(f func(base.World)) { exit = f }
	spied.FS = tWaitSpyFS{FS: w.FS, onWrite: func() {
		go func() {
			defer close(done)
			exiting <- routine.Self()
			exit(w)
			row, ok, _ := seal.NewestRow(w, tWaitState(w), file)
			rowAtExit <- ok && row.SHA256 == seal.Sha([]byte(tWaitRead(t, file)))
		}()
		if !(<-exiting).WaitsBefore(routine.Mutex, done) {
			t.Error("the exit function returned while the file was being replaced")
		}
	}}
	if r := tWaitMarkCall(spied, []string{WaitMarkRepairFlag, file, "1"}); r.Exit != 0 {
		t.Fatalf("exit %d: %s", r.Exit, c.Stderr())
	}
	if !<-rowAtExit {
		t.Error("when the exit function returned, the row for the written bytes was not there")
	}
	<-done
}

// tWaitAfterFS changes a file right after it was replaced.
type tWaitAfterFS struct {
	base.FS
	after func(path string)
}

func (s tWaitAfterFS) WriteFile(path string, data []byte, mode uint32) error {
	err := s.FS.WriteFile(path, data, mode)
	s.after(path)
	return err
}

func TestWaitMarkThatCouldNotRecordItsRowDoesNotReportSuccess(t *testing.T) {
	w, c := basetest.World(t)
	file := tWaitPut(t, w, tWaitPlanning("s1/coe-repair-p1.md"), "entry one\n")
	tWaitRow(t, w, file)
	ledger := tWaitRead(t, record.ArtifactLedgerPath(w))
	late := w
	late.FS = tWaitAfterFS{FS: w.FS, after: func(path string) {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString("a late write\n"); err != nil {
			t.Fatal(err)
		}
	}}
	r := tWaitMarkCall(late, []string{WaitMarkRepairFlag, file, "1"})
	if r.Exit != 2 || r.Values[WaitValueRefused] != waitMarkCauseNoRow || c.Stdout() != "" || !strings.Contains(c.Stderr(), "was replaced, but no seal row was recorded") {
		t.Errorf("exit %d, cause %q, printed %q, said %q", r.Exit, r.Values[WaitValueRefused], c.Stdout(), c.Stderr())
	}
	if got := tWaitRead(t, record.ArtifactLedgerPath(w)); got != ledger {
		t.Errorf("a row was recorded for bytes the mark did not write:\n%s", got)
	}
}

// tWaitMovingJoin changes the part while the join checks it.
type tWaitMovingJoin struct {
	tWaitJoinStub
	t *testing.T
}

func (s *tWaitMovingJoin) CheckPart(_ base.World, path string, _ []byte) (waitPartCheck, error) {
	if err := os.WriteFile(path, []byte("entry\nanother writer's line\n"), 0o644); err != nil {
		s.t.Fatal(err)
	}
	return waitPartCheck{Verdict: true}, nil
}

func TestWaitMarkLeavesAFileThatChangedDuringItsChecks(t *testing.T) {
	tWaitJoinSet(t, &tWaitMovingJoin{t: t})
	w, c := basetest.World(t)
	file := tWaitPut(t, w, tWaitPlanning("s1/shards/coe-repair-p1/05.md"), "entry\n")
	r := tWaitMarkCall(w, []string{file, "coe", "remediator", "05", "findings=1"})
	if r.Exit != 2 || r.Values[WaitValueRefused] != waitMarkCauseMoved {
		t.Errorf("exit %d, cause %q, said %q", r.Exit, r.Values[WaitValueRefused], c.Stderr())
	}
	if got := tWaitRead(t, file); got != "entry\nanother writer's line\n" {
		t.Errorf("the other writer's bytes were replaced: %q", got)
	}
}

// tWaitDerived is a record with one derivation block: lines 1-2 the entry, 3-6 the block.
func tWaitDerived(line, recorded string) string {
	const fence = "```"
	return "## entry\n" + line + "\n" + fence + "derived\n$ grep -c alpha data.txt\n" + recorded + "\n" + fence + "\ntail\n"
}

func TestWaitMarkRunsTheRecordsDerivations(t *testing.T) {
	rel := tWaitPlanning("s1/coe-repair-p1.md")
	world := func(text string) (base.World, *basetest.Control, string) {
		w, c := basetest.World(t)
		tWaitPut(t, w, "data.txt", "alpha\nbeta\nalpha gamma\n")
		return w, c, tWaitPut(t, w, rel, text)
	}

	// not replayed, and the block reproduces: the line is rewritten with the count of commands judged
	tWaitJoinSet(t, &tWaitJoinStub{seg: waitSegments{NotReplayed: []int{2}}})
	w, c, file := world(tWaitDerived("- derivations: not replayed", "2"))
	if r := tWaitMarkCall(w, []string{WaitMarkRepairFlag, file, "1"}); r.Exit != 0 {
		t.Fatalf("reproduces: exit %d: %s", r.Exit, c.Stderr())
	}
	if got := tWaitRead(t, file); !strings.HasPrefix(got, tWaitDerived("- derivations: replayed 1", "2")+"repair-complete: serial 1 sha=") {
		t.Errorf("after the replay the record is\n%s", got)
	}

	// not replayed, and the block is stale: refused, nothing written
	w, c, file = world(tWaitDerived("- derivations: not replayed", "5"))
	before := tWaitTree(t, w)
	r := tWaitMarkCall(w, []string{WaitMarkRepairFlag, file, "1"})
	if r.Exit != 1 || r.Values[WaitValueRefused] != waitMarkCauseReplay || !strings.Contains(c.Stderr(), ":4 (stale)") {
		t.Errorf("stale: exit %d, cause %q, %s", r.Exit, r.Values[WaitValueRefused], c.Stderr())
	}
	tWaitSameTree(t, "stale", before, tWaitTree(t, w))

	// a claimed replay whose segment holds the stale block: refused
	tWaitJoinSet(t, &tWaitJoinStub{seg: waitSegments{Replayed: true, First: 1, Last: 4}})
	w, c, file = world(tWaitDerived("- derivations: replayed 1", "5"))
	before = tWaitTree(t, w)
	r = tWaitMarkCall(w, []string{WaitMarkRepairFlag, file, "1"})
	if r.Exit != 1 || r.Values[WaitValueRefused] != waitMarkCauseReplay || !strings.Contains(c.Stderr(), "lines 1-4") {
		t.Errorf("a stale claim: exit %d, cause %q, %s", r.Exit, r.Values[WaitValueRefused], c.Stderr())
	}
	tWaitSameTree(t, "a stale claim", before, tWaitTree(t, w))

	// the stale block lies one line past the segment: another writer's, and the record is sealed as written
	tWaitJoinSet(t, &tWaitJoinStub{seg: waitSegments{Replayed: true, First: 1, Last: 3}})
	w, c, file = world(tWaitDerived("- derivations: replayed 1", "5"))
	if r := tWaitMarkCall(w, []string{WaitMarkRepairFlag, file, "1"}); r.Exit != 0 || !strings.HasPrefix(tWaitRead(t, file), tWaitDerived("- derivations: replayed 1", "5")) {
		t.Errorf("a stale block outside the segment: exit %d, %s", r.Exit, c.Stderr())
	}

	// a claimed replay that reproduces is sealed as written: the count it states is not rewritten
	tWaitJoinSet(t, &tWaitJoinStub{seg: waitSegments{Replayed: true, First: 1, Last: 6}})
	w, c, file = world(tWaitDerived("- derivations: replayed 9", "2"))
	if r := tWaitMarkCall(w, []string{WaitMarkRepairFlag, file, "1"}); r.Exit != 0 || !strings.HasPrefix(tWaitRead(t, file), tWaitDerived("- derivations: replayed 9", "2")) {
		t.Errorf("a claim that reproduces: exit %d, %s", r.Exit, c.Stderr())
	}

	// the time the replay is given has passed: no verdict, exit 2, nothing written
	tWaitJoinSet(t, &tWaitJoinStub{seg: waitSegments{NotReplayed: []int{2}}})
	w, c, file = world(tWaitDerived("- derivations: not replayed", "2"))
	before = tWaitTree(t, w)
	late, start, asked := w, w.Now(), 0
	late.Now = func() time.Time {
		asked++
		if asked == 1 {
			return start
		}
		return start.Add(waitMarkDeadlineSeconds*time.Second + time.Second)
	}
	r = tWaitMarkCall(late, []string{WaitMarkRepairFlag, file, "1"})
	if r.Exit != 2 || r.Values[WaitValueRefused] != waitMarkCauseNoAnswer {
		t.Errorf("out of time: exit %d, cause %q, %s", r.Exit, r.Values[WaitValueRefused], c.Stderr())
	}
	tWaitSameTree(t, "out of time", before, tWaitTree(t, w))
	// the nearest miss: one second inside the time given, the replay runs and the record is marked
	w, c, file = world(tWaitDerived("- derivations: not replayed", "2"))
	near, start, asked := w, w.Now(), 0
	near.Now = func() time.Time {
		asked++
		if asked == 1 {
			return start
		}
		return start.Add(waitMarkDeadlineSeconds*time.Second - time.Second)
	}
	if r := tWaitMarkCall(near, []string{WaitMarkRepairFlag, file, "1"}); r.Exit != 0 {
		t.Errorf("one second inside the time: exit %d, %s", r.Exit, c.Stderr())
	}
}
