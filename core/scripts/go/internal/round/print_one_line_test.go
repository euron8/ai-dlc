package round

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A line a program of the module prints holds one line whatever a name from outside it holds. Each row here seeds a
// name that ends a line, holds the whole line it must print, and holds beside it the near-miss names a guard keyed on
// anything unusual would quote and a guard keyed on a line end must not. Every line is compared byte for byte.

// oddName is a name no line can hold: it ends a line where the program prints it.
const oddName = "sm\nzz"

// nearMiss are names a widened guard would key on. None ends a line, so each prints as it is.
var nearMiss = []string{"a b.md", "séquence.md", `q"uote.md`, `back\slash.md`, `lit\neral.md`}

// oneLineSay is the line a verb prints for one of its values, as the value is quoted when it would not print on a
// single line. want is the whole line, the writer's newline included.
func wantSay(t *testing.T, label, want, said string) {
	t.Helper()
	if said != want {
		t.Errorf("%s:\n got %q\nwant %q", label, said, want)
	}
}

func oneLineSay(t *testing.T, label, want, said string) {
	t.Helper()
	wantSay(t, label, want, said)
	if n := strings.Count(said, "\n"); n != 1 {
		t.Errorf("%s: %d line end(s) in the line, want 1:\n%s", label, n, said)
	}
}

// sayLines holds the WHOLE output of a run against the number of lines it must be. A run that prints one note and one
// pass holds two; a name that ends a line makes three.
func sayLines(t *testing.T, label string, want int, said string) {
	t.Helper()
	if n := strings.Count(said, "\n"); n != want {
		t.Errorf("%s: %d line(s) in the output, want %d:\n%s", label, n, want, said)
	}
}

// sayLine is the one line of said that carries marker, its newline included. Where a value ends a line, the marker
// opens a line in two and what comes back falls short of the line the verb must print. It reports and returns ""
// rather than stopping the test, so that the run's other rows are still judged: a mutant that breaks the marker must
// not hide the rows beside it.
func sayLine(t *testing.T, label, marker, said string) string {
	t.Helper()
	var found []string
	for _, l := range strings.Split(said, "\n") {
		if strings.Contains(l, marker) {
			found = append(found, l)
		}
	}
	if len(found) != 1 {
		t.Errorf("%s: %d line(s) carry %q in\n%s", label, len(found), marker, said)
		return ""
	}
	return found[0] + "\n"
}

// Row 1. `round seats-owed` refuses a seat file whose name ends a line, and says so on one line.
func TestSeatsOwedSaysAnOddSeatNameOnOneLine(t *testing.T) {
	basetest.Beside(t)
	const step = "stories-test-strategy.md"
	s := owedSceneNew(t, "standard", "feature")
	s.sentence()
	s.story("s7-1.md")
	s.seat(oddName+".md", "# seat\n")
	at := len(s.c.Stderr())
	res := SeatsOwed(s.w, []string{"--sprint", "7", "--step", step})
	if res.Exit != 2 {
		t.Fatalf("exit %d, want 2: %s", res.Exit, s.c.Stderr()[at:])
	}
	oneLineSay(t, "an odd seat file",
		OwedVerb+": "+strconv.Quote("the seat file "+s.seats+"/"+oddName+".md has a name no line can hold")+"\n",
		s.c.Stderr()[at:])
}

// Row 1's control in the other direction: a seat file whose name holds none of those characters is not refused for its
// name, so the refusal above is keyed on the line end and not on an unusual name.
func TestSeatsOwedTakesASeatNameThatEndsNoLine(t *testing.T) {
	basetest.Beside(t)
	const step = "stories-test-strategy.md"
	for _, name := range nearMiss {
		t.Run(name, func(t *testing.T) {
			s := owedSceneNew(t, "standard", "feature")
			s.sentence()
			s.story("s7-1.md")
			s.seat("stories-"+name, "# seat\n")
			at := len(s.c.Stderr())
			res := SeatsOwed(s.w, []string{"--sprint", "7", "--step", step})
			if res.Exit == 2 && strings.Contains(s.c.Stderr()[at:], "name no line can hold") {
				t.Errorf("a seat file named %q was refused for its name:\n%s", name, s.c.Stderr()[at:])
			}
		})
	}
}

// Row 2. The story files of the sprint are named in a note, and the odd one is not the first of them.
func TestSeatsOwedSaysAnOddStoryNameOnOneLine(t *testing.T) {
	basetest.Beside(t)
	const step = "stories-test-strategy.md"
	const head = OwedVerb + ": NOTE the party round 'stories': "
	const unnamed = "story file(s) no record of the round names: "

	// The odd name sorts after the ordinary one, so a note that named only its first story would not carry it.
	s := owedSceneNew(t, "standard", "feature")
	s.sentence()
	s.story("s7-1.md")
	s.one()
	s.cover("stories")
	s.story(oddName + ".md")
	at := len(s.c.Stdout())
	if res := SeatsOwed(s.w, []string{"--sprint", "7", "--step", step}); res.Exit != 0 {
		t.Fatalf("exit %d, want 0: %s%s", res.Exit, s.c.Stdout()[at:], s.c.Stderr())
	}
	said := s.c.Stdout()[at:]
	sayLines(t, "an odd story file", 2, said)
	wantSay(t, "an odd story file", head+strconv.Quote(unnamed+oddName+".md")+"\n",
		sayLine(t, "an odd story file", "NOTE the party round '", said))

	// The same note over names that end no line prints them as they are.
	n := owedSceneNew(t, "standard", "feature")
	n.sentence()
	n.story("s7-1.md")
	n.one()
	n.cover("stories")
	for _, name := range nearMiss {
		n.story(name)
	}
	at = len(n.c.Stdout())
	if res := SeatsOwed(n.w, []string{"--sprint", "7", "--step", step}); res.Exit != 0 {
		t.Fatalf("exit %d, want 0: %s%s", res.Exit, n.c.Stdout()[at:], n.c.Stderr())
	}
	said = n.c.Stdout()[at:]
	// The stories directory is listed in order, so the note names them sorted.
	sorted := slices.Clone(nearMiss)
	slices.Sort(sorted)
	sayLines(t, "story files that end no line", 2, said)
	wantSay(t, "story files that end no line", head+unnamed+strings.Join(sorted, " ")+"\n",
		sayLine(t, "story files that end no line", "NOTE the party round '", said))
}

// Row 3. The same note through the spawn ledger: a row's shard, decoded from JSON, carries the line end.
func TestSeatsOwedSaysAnOddShardStoryOnOneLine(t *testing.T) {
	basetest.Beside(t)
	const step = "stories-test-strategy.md"
	const head = OwedVerb + ": NOTE the party round 'stories': "
	const uncovered = "story file(s) a seat of the round covers that the cover record does not name: "

	// One story file stands, so the cover record names it; every seat's first part is recorded under the odd name.
	s := owedSceneNew(t, "standard", "feature")
	s.sentence()
	s.story("s7-2.md")
	for _, seat := range owedSeatsOf(t, step) {
		for _, p := range [][2]string{{"1", "1/2 " + oddName + ".md"}, {"2", "2/2 s7-2.md"}, {"cross", "cross/2 g1/1 1,2"}} {
			name := "stories-" + seat + "-" + p[0] + ".md"
			s.seat(name, owedSeal("stories", seat, p[0]))
			s.row(seat, p[1], name, 900)
		}
	}
	s.cover("stories")
	at := len(s.c.Stdout())
	if res := SeatsOwed(s.w, []string{"--sprint", "7", "--step", step}); res.Exit != 0 {
		t.Fatalf("exit %d, want 0: %s%s", res.Exit, s.c.Stdout()[at:], s.c.Stderr())
	}
	said := s.c.Stdout()[at:]
	sayLines(t, "an odd shard in the ledger", 2, said)
	wantSay(t, "an odd shard in the ledger", head+strconv.Quote(uncovered+oddName+".md")+"\n",
		sayLine(t, "an odd shard in the ledger", "NOTE the party round '", said))
}

// oddWriteFS fails the write of a cover record with words that name where.
type oddWriteFS struct {
	base.FS
	plain bool
}

func (f oddWriteFS) WriteFile(path string, data []byte, mode uint32) error {
	if strings.HasSuffix(path, "-cover.md") {
		if f.plain {
			return errors.New("no room at " + path)
		}
		return errors.New("no room")
	}
	return f.FS.WriteFile(path, data, mode)
}

// Row 4. `round brief party` says, on one line, that the cover record of the round was not written.
func TestBriefPartySaysAnUnwrittenCoverRecordOnOneLine(t *testing.T) {
	seats := func(w base.World) string {
		return record.OutputPath(w, joinSeatParty+"/s"+tBriefSprint)
	}
	head := BriefPartyVerb + ": the cover record of the round was not written: "
	tail := ". Repair what that names, then run this again; no brief was written\n"

	// The record stands, and a seat file of the round whose name ends a line stops the run that would replace it.
	w, c := basetest.World(t)
	tBriefCurrent(t, false)
	_, out := tBriefFiles(t, w)
	tWaitPut(t, w, "in/cited.txt", "SUFFIX a b\n")
	if r := BriefParty(w, tBriefPartyArgs(out)); r.Exit != 0 {
		t.Fatalf("the first run refused: %s", c.Stderr())
	}
	joinPartTestPut(t, w, seats(w)+"/stories-party-"+oddName+".md", "## Findings\n")
	at := len(c.Stderr())
	if r := BriefParty(w, tBriefPartyArgs(out)); r.Exit != 2 {
		t.Fatalf("exit %d, want 2: %s", r.Exit, c.Stderr()[at:])
	}
	oneLineSay(t, "an odd seat file under the cover record",
		head+strconv.Quote("the seat file "+seats(w)+"/stories-party-"+oddName+".md has a name no line can hold")+tail,
		c.Stderr()[at:])

	// The same refusal where the words that name the failure end no line print them as they are.
	w2, c2 := basetest.World(t)
	tBriefCurrent(t, false)
	_, out2 := tBriefFiles(t, w2)
	tWaitPut(t, w2, "in/cited.txt", "SUFFIX a b\n")
	w2.FS = oddWriteFS{w2.FS, true}
	at = len(c2.Stderr())
	if r := BriefParty(w2, tBriefPartyArgs(out2)); r.Exit != 2 {
		t.Fatalf("exit %d, want 2: %s", r.Exit, c2.Stderr()[at:])
	}
	oneLineSay(t, "a failure that names a plain path",
		head+"no room at "+seats(w2)+"/"+coverFileName("stories-party")+tail, c2.Stderr()[at:])
}

// oddSeatRuleScene is a part that cites one seat file of a sprint's round, and no rulebook at the project's root. It
// returns the scene and the part's path.
func oddSeatRuleScene(t *testing.T) (*joinTestScene, string) {
	t.Helper()
	s := joinTestNew(t)
	part := s.slot + "/shards/stories-party-repair-p1/1.md"
	joinPartTestPut(t, s.w, part,
		strings.Replace(joinPartTestGood, "- disposition", "- source: p-tea.md#F-1\n- disposition", 1))
	joinPartTestPut(t, s.w, record.OutputPath(s.w, joinSeatParty+"/s7/p-tea.md"),
		"# seat\n\n## F-1 a finding\nseat-complete: p tea 1 findings=1\n")
	return s, part
}

const oddSeatHead = "NOTE: SEAT-ROWS: SKIP -- the installed "
const oddSeatTail = " does not carry the sharded seat-record sentence, so sharded party seats are not joined to spawn-ledger rows under this rulebook"

// seatSkipLine is the one SEAT-ROWS line of a run's Stdout, and the run's exit.
func seatSkipLine(t *testing.T, label string, res base.Result, out string) string {
	t.Helper()
	var found []string
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "SEAT-ROWS: SKIP") {
			found = append(found, l)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%s: %d SEAT-ROWS line(s) in a run of exit %d:\n%s", label, len(found), res.Exit, out)
	}
	return found[0] + "\n"
}

// Row 5. The join's part check skips the seat rows under a rulebook, and names it on one line where the project's own
// root ends a line while the part lies in another tree that does not.
func TestJoinPartSaysAnOddRulebookOnOneLine(t *testing.T) {
	basetest.Beside(t)
	s, part := oddSeatRuleScene(t)
	s.w.Root = s.w.Root + "/" + oddName
	res, out, _ := joinOddRun(s.w, func(w base.World) base.Result { return JoinPart(w, []string{part}) })
	if res.Exit != 0 {
		t.Fatalf("exit %d, want 0: %s", res.Exit, out)
	}
	oneLineSay(t, "an odd project root",
		oddSeatHead+strconv.Quote(s.w.Root+"/"+joinSeatRulebook)+oddSeatTail+"\n",
		seatSkipLine(t, "an odd project root", res, out))

	// The same skip under a root that ends no line names the rulebook as it is.
	p, plain := oddSeatRuleScene(t)
	res, out, _ = joinOddRun(p.w, func(w base.World) base.Result { return JoinPart(w, []string{plain}) })
	if res.Exit != 0 {
		t.Fatalf("exit %d, want 0: %s", res.Exit, out)
	}
	oneLineSay(t, "a plain project root",
		oddSeatHead+p.w.Root+"/"+joinSeatRulebook+oddSeatTail+"\n",
		seatSkipLine(t, "a plain project root", res, out))
}

// The six brief verbs answer a refusal through one printer, and that printer must NOT fold a refusal that
// legitimately holds several lines. `briefRouteNo` at brief_repair.go:350 joins its faults with a line end under
// "and rerun:", so the no-key refusal of `round brief repair` is a header line and a fault line. This is the row
// that keeps it so: quoting `no.Text` in `briefEnd` would fold a correct refusal into one line.
func TestBriefRepairKeepsItsRouteRefusalBroken(t *testing.T) {
	w, c := basetest.World(t)
	tBriefCurrent(t, false)
	_, _, _, args := tBriefRepair(t, w)
	tWaitPut(t, w, "in/find/cross.txt", "no-key\n")
	at := len(c.Stderr())
	r := BriefRepair(w, args)
	said := c.Stderr()[at:]
	tBriefRefused(t, "a cross token that is no route key", r, 1, BriefRefusedRouteFile)
	if !strings.Contains(said, "and rerun:\n") {
		t.Errorf("the route refusal does not break before its faults:\n%s", said)
	}
	if strings.HasPrefix(said, `"`) {
		t.Errorf("the route refusal was quoted whole:\n%s", said)
	}
	lines := strings.Split(strings.TrimSuffix(said, "\n"), "\n")
	if len(lines) < 2 || lines[1] == "" {
		t.Errorf("the route refusal holds %d line(s), want a header and a fault:\n%s", len(lines), said)
	}
}

// The skip of a rulebook whose install cannot be dated names the project's root on its one line, in both its forms.
func TestJoinSeatSkipInstallKeepsARootToItsLine(t *testing.T) {
	const head, tail = "SEAT-ROWS: SKIP install-date-unreadable -- ", ", so no round can be told from a legacy one"
	for _, root := range []struct{ given, shown string }{{"/p/a\nb", `"/p/a\nb"`}, {"/p/a b", "/p/a b"}} {
		for shallow, why := range map[bool]string{
			false: "no commit of " + root.shown + " introduces the seat-record sentence into the tracked installed rulebook",
			true:  root.shown + " is a shallow clone, whose boundary commit git log -S reads as the install",
		} {
			wantSay(t, "the root "+strconv.Quote(root.given), head+why+tail, joinSeatSkipInstall(root.given, shallow))
		}
	}
}
