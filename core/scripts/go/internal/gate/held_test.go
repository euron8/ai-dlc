package gate

import (
	"slices"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// A story index is read from a name that opens with story-.
const (
	heldFirst = "stories/story-1-1-a.md"
	heldOther = "stories/story-1-2-b.md"
)

// package checks spells the two verbs its message names, for it cannot import this one.
func TestHeldVerbsAreOurs(t *testing.T) {
	if checks.SuppressTransitionVerb != TransitionVerb || checks.SuppressArmsVerb != ArmsVerb {
		t.Errorf("%q %q", checks.SuppressTransitionVerb, checks.SuppressArmsVerb)
	}
}

// A gate 3 names its one story on each metrics row; no other gate does, a bug investigation of one story included.
func TestHeldMetricsStory(t *testing.T) {
	for _, c := range []struct {
		gate, asked, want string
		stories           []string
	}{
		{GateImplementation3, "1-1", "1-1", []string{"/p/stories/story-1-1-a.md"}},
		{GateImplementation3, "1-2", "1-2", []string{"/p/stories/a.md"}},
		{GateImplementation3, "", "1-1", []string{"/p/stories/story-1-1-a.md"}},
		{GateImplementation3, "", "", []string{"/p/stories/a.md"}},
		{"bug-investigation", "1-1", "", []string{"/p/stories/story-1-1-a.md"}},
		{"story", "", "", []string{"/p/stories/story-1-1-a.md"}},
	} {
		run := record.GateRun{AdjudRun: record.AdjudRun{Gate: c.gate, GateType: "implementation", Sprint: "7", Stories: c.stories}, Story: c.asked}
		rows := closeMetrics(run, []closeRow{{ID: "11", answer: answer{Result: resPass}}}, nil, nil, "")
		if len(rows) != 1 || rows[0].Story != c.want {
			t.Errorf("%s %q: %+v, want story %q", c.gate, c.stories, rows, c.want)
			continue
		}
		line, err := record.GatelogMetricsLines(rows)
		if back, _ := record.GatelogMetricsParse(line); err != nil || strings.Contains(string(line), `"story"`) != (c.want != "") || back[0].Story != c.want {
			t.Errorf("%s: %s %v", c.gate, line, err)
		}
	}
}

// heldBed is a gate-3 bed with a second story, check 11 suppressed for one gate, and these metrics rows. The
// gate's real table is run, with every rule of it standing in.
func heldBed(t *testing.T, rows ...record.GatelogMetric) *transitionBed {
	t.Helper()
	b := newTransitionBed(t)
	take := b.w.Lock
	b.ready()
	b.w.Lock = take // the real gates mint their own nonces and a close takes more locks than a gate 3 alone
	files := []string{"enforcement-map" + ".yaml"}
	for _, f := range []string{"gate-adjudication-verdict.json", "harness-origin.json"} {
		armsPutOurs(t, b.w, "core/schemas/"+f, transitionShipped(t, "schemas/"+f))
	}
	armsPutOurs(t, b.w, "core/skills/ai-dlc/"+files[0], transitionShipped(t, "skills/ai-dlc/"+files[0]))
	for _, story := range []string{heldFirst, heldOther} {
		b.commit(story, transitionStatus+transitionDone)
		put(t, b.w, story, transitionStatus+transitionDone)
	}
	put(t, b.w, pendingFile, repairedEntry("e", "11"))
	put(t, b.w, strings.TrimPrefix(record.GatelogMetricsPath(b.w), b.w.Root+"/"), "")
	if err := record.GatelogMetricsAppend(b.w, rows); err != nil {
		t.Fatal(err)
	}
	g, _ := Table(GateImplementation3)
	known := map[string]ruleFunc{}
	for _, row := range g.Rows {
		if row.Rule != "" {
			known[row.Rule] = armsPass("PASS")
		}
	}
	transitionArms = func(w base.World, ask armsAsk) armsOutcome {
		b.asked = append(b.asked, ask)
		return armsWith(w, ask, g, known)
	}
	return b
}

func heldRow(ts, story, verdict string) record.GatelogMetric {
	return record.GatelogMetric{V: 1, Sprint: 7, Gate: "implementation", Phase: "implementation", TS: ts, Catalog: "core", Check: "11",
		Title: "11", Verdict: verdict, Evidence: record.GatelogEvidence("x"), Story: story}
}

func (b *transitionBed) heldArgs(index, story string, more ...string) []string {
	return append([]string{index, "3", "-C", b.tree, "--base", b.base, "--sprint", "7", "--story-file", story, "--transcript-dir", b.tree + "/../talk"}, more...)
}

// A repair is taken of a story that holds the check, and of no other: nothing is asked, opened or written.
func TestHeldRepairRefused(t *testing.T) {
	for _, c := range []struct {
		name  string
		story string // of the older failing row, "" for none
		newer string // of the newer one
		args  [2]string
		says  string
	}{
		{"a story that is not red", "1-1", "1-1", [2]string{"1-2", heldOther}, "no expired suppression of it is held by story 1-2 of sprint 7"},
		{"a failure that names no story", "", "", [2]string{"1-1", heldFirst}, "its newest failing row names no story"},
		{"a failure that names no story after the story's own", "1-1", "", [2]string{"1-1", heldFirst}, "its newest failing row names no story"},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := heldBed(t, heldRow("2020-02-01T00:00:00Z", c.story, resFail), heldRow("2020-03-01T00:00:00Z", c.newer, resFail))
			before := tree(t, b.w)
			res, stdout, stderr := b.run(b.heldArgs(c.args[0], c.args[1], "--repaired", "11")...)
			if res.Exit != 2 || stdout != "" || !strings.Contains(stderr, c.says) {
				t.Errorf("exit %d %q\n%s", res.Exit, stdout, stderr)
			}
			if open, err := record.CheckpointOpenNonce(b.w); err != nil || open.Nonce != "" || len(b.asked) != 0 || tree(t, b.w) != before {
				t.Errorf("open %q %v, asked %d, or a file changed", open.Nonce, err, len(b.asked))
			}
		})
	}
}

// The way out, walked: story 1.1 failed check 11 under a suppression that has run out, story 1.2 passed it. 1.2's
// gate 3 is refused and names 1.1; the command it prints for 1.1, cut out by bash and run as printed with its
// slots filled, records the repair at 1.1's close; then 1.2's gate 3 passes.
func TestHeldWayOut(t *testing.T) {
	b := heldBed(t, heldRow("2020-02-01T00:00:00Z", "1-1", resFail), heldRow("2020-03-01T00:00:00Z", "1-2", resPass))
	res, stdout, stderr := b.run(b.heldArgs("1-2", heldOther)...)
	if res.Exit != 1 || stdout != "" || !strings.Contains(stderr, "the check still fails for story 1-1 (FAIL at 2020-02-01T00:00:00Z)") || len(b.asked) != 0 {
		t.Fatalf("exit %d %q\n%s", res.Exit, stdout, stderr)
	}
	start := strings.Index(stderr, Command(TransitionVerb, "1-1", "3", "--repaired", "11"))
	if start < 0 {
		t.Fatalf("no command for 1-1 in\n%s", stderr)
	}
	line, _, found := strings.Cut(stderr[start+len(Command(TransitionVerb))+1:], " ; ")
	if !found {
		t.Fatal(line)
	}
	// No gate 3 of 1-1 has run, so the bracketed pass is left out.
	for slot, typed := range map[string]string{" [--pass <next gate-3 pass>]": "", "<worktree>": b.tree, "<sha>": b.base, "<path>": heldFirst, "<dir>": b.tree + "/../talk"} {
		if !strings.Contains(line, slot) {
			t.Fatalf("no %s in %s", slot, line)
		}
		if typed != "" {
			typed = ShellWord(typed)
		}
		line = strings.Replace(line, slot, typed, 1)
	}
	cut := b.w.Run(base.Cmd{Argv: []string{"bash", "-c", `printf '%s\0' ` + line}})
	res, stdout, stderr = b.run(strings.Split(strings.TrimSuffix(string(cut.Stdout), "\x00"), "\x00")...)
	if res.Exit != 0 || !strings.Contains(stderr, "its expired suppression is set aside") {
		t.Fatalf("%s: exit %d %q\n%s", line, res.Exit, stdout, stderr)
	}
	open, err := record.CheckpointOpenNonce(b.w)
	if err != nil || open.Nonce == "" {
		t.Fatalf("%+v %v", open, err)
	}
	run, err := record.GateRunRead(b.w, open.Nonce)
	if err != nil || !slices.Equal(run.Repaired, []string{"11"}) {
		t.Fatalf("record: %v %v", run.Repaired, err)
	}
	f := heldClose(b, open.Nonce, run)
	// A verdict that does not show the check repaired: nothing is written, and the command names it again.
	f.verdict(nil)
	path := f.at(record.AdjudVerdictPath(f.w, f.nonce))
	put(t, f.w, path, strings.Replace(get(t, f.w, path), "seen 11 ", "SKIPPED: not loaded ", 1))
	before := tree(t, b.w)
	r := heldCloses(b, open.Nonce)
	again := Command(TransitionVerb, "1-1", "3", "--pass", "1", "-C", "<worktree>", "--base", "<sha>", "--sprint", "7", "--story-file", heldFirst,
		"--transcript-dir", "<dir>", "--repaired", "11") + " ; "
	if said := string(r.Printed) + string(r.PrintedErr); r.Exit != 1 || !strings.Contains(said, again) || tree(t, b.w) != before {
		t.Fatalf("skipped: %+v, want %q in\n%s", r, again, said)
	}
	f.verdict(nil)
	if r = heldCloses(b, open.Nonce); r.Exit != 0 {
		t.Fatalf("close: %+v\n%s%s", r, r.Printed, r.PrintedErr)
	}
	var wrote []record.GatelogMetric
	for _, m := range f.metrics() {
		if m.TS == run.TS && m.Check == "11" {
			wrote = append(wrote, m)
		}
	}
	if len(wrote) != 1 || wrote[0].Verdict != resPass || wrote[0].Story != "1-1" {
		t.Fatalf("metrics of the close: %+v", wrote)
	}
	b.c.Advance(time.Second)
	if res, stdout, stderr = b.run(b.heldArgs("1-2", heldOther)...); res.Exit != 0 {
		t.Errorf("1-2 after the repair: exit %d %q\n%s", res.Exit, stdout, stderr)
	}
}

// heldClose is the closing half of the gate 3 a bed has opened, its lead rows recorded.
func heldClose(b *transitionBed, nonce string, run record.GateRun) *closeFx {
	b.t.Helper()
	f := &closeFx{t: b.t, w: b.w, c: b.c, gate: GateImplementation3, nonce: nonce, run: run}
	f.units()
	if r := runRule(b.w, record.SnapshotUpdate, []string{"--init", "route.md", "7"}); r.Result.Exit != 0 {
		b.t.Fatalf("snapshot: %v", r.Lines)
	}
	for _, row := range run.Rows {
		if row.Kind == KindLead && row.ID != "failure" {
			f.lead(row.ID, resPass, "")
		}
	}
	return f
}

func heldCloses(b *transitionBed, nonce string) base.Result {
	return base.Call(b.w, CloseVerb, "--gate", GateImplementation3, "--nonce", nonce, "--sprint", "7", "--step", "implementation"+".md")
}

// A repaired check that the adjudicator fails ends the nonce, and the command for the next pass names it.
func TestHeldSoleFail(t *testing.T) {
	b := heldBed(t, heldRow("2020-02-01T00:00:00Z", "1-1", resFail), heldRow("2020-03-01T00:00:00Z", "1-2", resPass))
	if res, _, stderr := b.run(b.heldArgs("1-1", heldFirst, "--repaired", "11")...); res.Exit != 0 {
		t.Fatalf("exit %d\n%s", res.Exit, stderr)
	}
	open, err := record.CheckpointOpenNonce(b.w)
	if err != nil {
		t.Fatal(err)
	}
	run, err := record.GateRunRead(b.w, open.Nonce)
	if err != nil {
		t.Fatal(err)
	}
	f := heldClose(b, open.Nonce, run)
	f.verdict(map[string]string{"11": resFail})
	r := heldCloses(b, open.Nonce)
	want := Command(TransitionVerb, "<story>", "3", "--repaired", "11", "<flags>")
	if said := string(r.Printed) + string(r.PrintedErr); r.Exit != 1 || !strings.Contains(said, want) {
		t.Errorf("%+v, want %q in\n%s", r, want, said)
	}
}

// With two stories held, each takes its own repair, and neither is refused for the other's failure.
func TestHeldTwoStories(t *testing.T) {
	b := heldBed(t, heldRow("2020-02-01T00:00:00Z", "1-1", resFail), heldRow("2020-03-01T00:00:00Z", "1-2", resFail))
	for _, s := range [][2]string{{"1-1", heldFirst}, {"1-2", heldOther}} {
		b.c.Advance(time.Second) // a nonce is of one second
		if res, stdout, stderr := b.run(b.heldArgs(s[0], s[1], "--repaired", "11")...); res.Exit != 0 {
			t.Errorf("%s: exit %d %q\n%s", s[0], res.Exit, stdout, stderr)
		}
	}
}

// Row 2t of the other gates carries the commands whole.
func TestHeldRowMessageUncut(t *testing.T) {
	w := repairedProject(t)
	put(t, w, strings.TrimPrefix(record.GatelogMetricsPath(w), w.Root+"/"), "")
	if err := record.GatelogMetricsAppend(w, []record.GatelogMetric{
		{V: 1, Sprint: 7, TS: "2020-02-01T00:00:00Z", Catalog: "core", Check: "1", Verdict: resFail, Evidence: record.GatelogEvidence("x"), Story: "1-1"},
		{V: 1, Sprint: 7, TS: "2020-03-01T00:00:00Z", Catalog: "core", Check: "1", Verdict: resPass, Evidence: record.GatelogEvidence("x"), Story: "1-2"},
	}); err != nil {
		t.Fatal(err)
	}
	o := repairedArms(w)
	row, _ := o.row(checkSuppressions)
	want := Command(TransitionVerb, "1-1", "3", "--repaired", "1", "-C", "<worktree>", "--base", "<sha>", "--sprint", "7", "--story-file", "<path>", "--transcript-dir", "<dir>", "[--pass <next gate-3 pass>]") + " ; "
	if o.Exit != 1 || row.Result != resFail || !strings.Contains(row.Message, want) || !strings.Contains(row.Message, "--gate bug-investigation") {
		t.Errorf("%d %q", o.Exit, row.Message)
	}
}

// Beside a storyless failure the row's message carries the command of the way after the merge whole.
func TestHeldRowMessageStoryless(t *testing.T) {
	w := repairedProject(t)
	put(t, w, strings.TrimPrefix(record.GatelogMetricsPath(w), w.Root+"/"), "")
	if err := record.GatelogMetricsAppend(w, []record.GatelogMetric{
		{V: 1, Sprint: 7, TS: "2020-02-01T00:00:00Z", Catalog: "core", Check: "1", Verdict: resFail, Evidence: record.GatelogEvidence("x"), Story: "1-1"},
		{V: 1, Sprint: 7, TS: "2020-03-01T00:00:00Z", Catalog: "core", Check: "1", Verdict: resFail, Evidence: record.GatelogEvidence("x")},
	}); err != nil {
		t.Fatal(err)
	}
	row, _ := repairedArms(w).row(checkSuppressions)
	want := Command(ArmsVerb, "--gate", "bug-investigation", "--sprint", "7", "--step", "bug-investigation"+".md", "--repaired", "1",
		"--transcript", "<transcript>", "--transcript-dir", "<dir>") + " ;" // the row's message is trimmed of its last blank
	if row.Result != resFail || !strings.Contains(row.Message, want) || strings.Contains(row.Message, Command(TransitionVerb)) {
		t.Errorf("%q", row.Message)
	}
}

// heldTwoChecks is a bed with checks 6 and 11 suppressed past their lifetimes, held by these stories.
func heldTwoChecks(t *testing.T, six, eleven string) *transitionBed {
	t.Helper()
	of := func(check, ts, story, verdict string) record.GatelogMetric {
		m := heldRow(ts, story, verdict)
		m.Check = check
		return m
	}
	b := heldBed(t, of("6", "2020-02-01T00:00:00Z", six, resFail), of("11", "2020-02-01T00:00:00Z", eleven, resFail),
		of("6", "2020-03-01T00:00:00Z", "9-9", resPass), of("11", "2020-03-01T00:00:00Z", "9-9", resPass))
	put(t, b.w, pendingFile, repairedEntry("e", "6")+repairedEntry("f", "11"))
	return b
}

// Two stories that hold two checks do not block each other's repair.
func TestHeldTwoStoriesTwoChecks(t *testing.T) {
	b := heldTwoChecks(t, "1-1", "1-2")
	for _, s := range [][3]string{{"1-1", heldFirst, "6"}, {"1-2", heldOther, "11"}} {
		b.c.Advance(time.Second) // a nonce is of one second
		if res, _, stderr := b.run(b.heldArgs(s[0], s[1], "--repaired", s[2])...); res.Exit != 0 {
			t.Errorf("%s: exit %d\n%s", s[0], res.Exit, stderr)
		}
	}
}

// One story that holds two checks names both in one command.
func TestHeldOneStoryTwoChecks(t *testing.T) {
	b := heldTwoChecks(t, "1-1", "1-1")
	res, _, stderr := b.run(b.heldArgs("1-1", heldFirst, "--repaired", "6")...)
	if res.Exit != 1 || !strings.Contains(stderr, `the suppression of check "11"`) || len(b.asked) != 0 {
		t.Errorf("one of two: exit %d\n%s", res.Exit, stderr)
	}
	// The check already named is in the command still.
	both := Command(TransitionVerb, "1-1", "3", "--repaired", "11", "--repaired", "6", "-C", "<worktree>", "--base", "<sha>", "--sprint", "7",
		"--story-file", "<path>", "--transcript-dir", "<dir>", "[--pass <next gate-3 pass>]") + " ; "
	if !strings.Contains(stderr, both) {
		t.Errorf("no %q in %s", both, stderr)
	}
	if res, _, stderr = b.run(b.heldArgs("1-1", heldFirst, "--repaired", "6", "--repaired", "11")...); res.Exit != 0 {
		t.Errorf("both: exit %d\n%s", res.Exit, stderr)
	}
}

// Gate 3 is written under the index it is asked for. A story file whose name gives another index is refused; a
// slug that opens with digits and a letter, and a name that gives no index, are taken.
func TestHeldStoryFileIsTheStorys(t *testing.T) {
	const lettered, slugged, plain = "stories/story-4-2a-x.md", "stories/story-4-1-903b-w.md", "stories/b.md"
	b := heldBed(t)
	for _, f := range []string{lettered, slugged, plain} {
		b.commit(f, transitionStatus+transitionDone)
		put(t, b.w, f, transitionStatus+transitionDone)
	}
	for _, c := range [][]string{{"1-1", heldOther}, {"1-1", heldOther, "--repaired", "11"}, {"4-3", lettered}} {
		before := tree(t, b.w)
		res, stdout, stderr := b.run(b.heldArgs(c[0], c[1], c[2:]...)...)
		if res.Exit != 2 || stdout != "" || !strings.Contains(stderr, "and the gate is asked for story "+c[0]) || len(b.asked) != 0 || tree(t, b.w) != before {
			t.Errorf("%q: exit %d, asked %d\n%s", c, res.Exit, len(b.asked), stderr)
		}
	}
	for _, c := range [][3]string{{"4.2a", lettered, "4.2a"}, {"4-1", slugged, "4-1"}, {"1-2", plain, "1-2"}} {
		b.c.Advance(time.Second) // a nonce is of one second
		res, _, stderr := b.run(b.heldArgs(c[0], c[1])...)
		if res.Exit != 0 || len(b.asked) == 0 || b.asked[len(b.asked)-1].Story != c[2] {
			t.Errorf("%s: exit %d, asked %+v\n%s", c[0], res.Exit, b.asked, stderr)
		}
	}
}

// The checks a refusal offers the bug investigation are the judgment rows of its table.
func TestHeldBugInvestigationChecks(t *testing.T) {
	g, ok := Table("bug-investigation")
	var rows []string
	for _, r := range g.Rows {
		if r.Kind == KindJudgment {
			rows = append(rows, r.ID)
		}
	}
	listed := slices.Clone(checks.SuppressBugInvestigationChecks)
	slices.Sort(rows)
	slices.Sort(listed)
	if !ok || !slices.Equal(rows, listed) {
		t.Errorf("listed %q, the table judges %q", listed, rows)
	}
}

// The checks a refusal offers the transition are the judgment rows of gate 3's table.
func TestHeldGateThreeChecks(t *testing.T) {
	g, ok := Table(GateImplementation3)
	var rows []string
	for _, r := range g.Rows {
		if r.Kind == KindJudgment {
			rows = append(rows, r.ID)
		}
	}
	listed := slices.Clone(checks.SuppressGateThreeChecks)
	slices.Sort(rows)
	slices.Sort(listed)
	if !ok || !slices.Equal(rows, listed) {
		t.Errorf("listed %q, the table judges %q", listed, rows)
	}
}
