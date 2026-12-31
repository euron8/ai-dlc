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
	"ai-dlc/internal/round"
	"ai-dlc/internal/state"
	"ai-dlc/internal/steer"
)

// printedTicked is the first command between backticks that opens with these words, as it is printed.
func printedTicked(t *testing.T, text, opens string) string {
	t.Helper()
	for i, part := range strings.Split(text, "`") {
		if i%2 == 1 && (part == opens || strings.HasPrefix(part, opens+" ")) {
			return part
		}
	}
	t.Fatalf("no command %q in %q", opens, text)
	return ""
}

// printedVerb types a command of this program: a shell cuts the line into words, and the registered verb they name is called with the rest.
// Words that set a variable in front of the program are set for that call.
func printedVerb(t *testing.T, w base.World, line string) base.Result {
	t.Helper()
	out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"/bin/sh", "-c", "set -- " + line + "\nprintf '%s\\0' \"$@\""}})
	if out.Err != nil || out.Exit != 0 {
		t.Fatalf("no shell takes %q: %+v", line, out)
	}
	words := strings.Split(strings.TrimSuffix(string(out.Stdout), "\x00"), "\x00")
	for len(words) > 0 && words[0] != shcmdProgram && strings.Contains(words[0], "=") {
		name, value, _ := strings.Cut(words[0], "=")
		w = basetest.Inherit(w, name, value)
		words = words[1:]
	}
	if len(words) < 2 || words[0] != shcmdProgram {
		t.Fatalf("not a command of this program: %q", line)
	}
	for n := len(words); n > 1; n-- {
		name := strings.Join(words[1:n], " ")
		for _, v := range base.Verbs() {
			if v.Name == name {
				return base.Call(w, name, words[n:]...)
			}
		}
	}
	t.Fatalf("no verb is named in %q", line)
	return base.Result{}
}

// printedShell types a command of another program, as it is printed, from the project's root.
func printedShell(t *testing.T, w base.World, line string) {
	t.Helper()
	if out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"/bin/sh", "-c", line}}); out.Err != nil || out.Exit != 0 {
		t.Fatalf("typed %q: %+v: %s", line, out, out.Stderr)
	}
}

// printedAnswers types a command and holds its exit and a part of what it says.
func printedAnswers(t *testing.T, w base.World, line string, exit int, want string) base.Result {
	t.Helper()
	res := printedVerb(t, w, line)
	if said := string(res.Printed) + string(res.PrintedErr); res.Exit != exit || !strings.Contains(said, want) {
		t.Errorf("%s: exit %d, want %d and %q: %s", line, res.Exit, exit, want, said)
	}
	return res
}

// printedTaken is a typed command that the verb took: it was not refused.
func printedTaken(t *testing.T, w base.World, line string) base.Result {
	t.Helper()
	return printedAnswers(t, w, line, 0, "")
}

// printedCut is what a text prints between these two pieces of it.
func printedCut(t *testing.T, text, after, before string) string {
	t.Helper()
	_, rest, ok := strings.Cut(text, after)
	line, _, end := strings.Cut(rest, before)
	if !ok || !end {
		t.Fatalf("nothing between %q and %q in %q", after, before, text)
	}
	return line
}

// The snapshot deny, the shell-write refusal and the recovery block name the snapshot's writer: each command is typed, and the snapshot
// holds what was written.
func TestPrintedSnapshotCommands(t *testing.T) {
	x := tRecNew(t)
	x.snapshot("- current_step_file: retro.md\n\n## " + record.SnapshotSectionReminders + "\n- context_reminders_sent: []")
	holds := func(want string) {
		t.Helper()
		if b, err := os.ReadFile(record.SnapshotPath(x.w)); !strings.Contains(string(b), want) {
			t.Errorf("no %q in the snapshot: %q %v", want, b, err)
		}
	}
	verb := shcmdProgram + " " + record.SnapshotUpdateVerb
	deny := writeSnapshotDenyText()
	// Where a text names the writer and no operation, the operation is the lead's change: it is one the printed --help lists.
	printedAnswers(t, x.w, printedTicked(t, deny, verb+" --help"), 0, "--activity")
	printedTaken(t, x.w, printedTicked(t, deny, verb)+" --activity 'from the deny'")
	holds("from the deny")
	printedTaken(t, x.w, strings.Replace(printedTicked(t, deny, verb+" --help <op>"), "<op>", "--activity", 1))

	shape := shcmdShapeReason(shcmdSnapshot)
	printedTaken(t, x.w, printedTicked(t, shape, verb)+" --activity 'from the shell refusal'")
	holds("from the shell refusal")
	printedTaken(t, x.w, printedTicked(t, shape, verb+" --help"))
	if form := shcmdUsage(record.SnapshotUpdateVerb); !strings.Contains(shape, "`"+form+"`") {
		t.Errorf("the form is not printed: %q", shape)
	}

	sensor := lifeSensorText(record.StatefileSensor{LastLevel: "imminent"}, lifeSensorLimits{}, 0)
	line := printedCut(t, sensor, "(through ", " ops such as")
	printedTaken(t, x.w, line+" "+strings.Replace(printedCut(t, sensor, "Recent Activity line with ", ", Open Items"), "<text>", "from the reminder", 1))
	holds("from the reminder")

	recover := lifeRecoverText(lifeRecoverFacts{Program: shcmdProgram}, lifeRecoverParts{})
	printedTaken(t, x.w, printedTicked(t, recover, verb+" --section-add"))
	holds(record.SnapshotSectionInflight)
	shcmdCommitPut(t, x.w.Root+"/out.md", "x\n")
	// The block names the wait, and asks for the undelivered paths after it.
	printedAnswers(t, x.w, printedTicked(t, recover, shcmdProgram+" "+round.WaitVerb)+" out.md", 0, "out.md")
	set := printedTicked(t, recover, verb+" --set")
	printedTaken(t, x.w, strings.Replace(set, "<key>", "context_reminders_sent", 1))
	holds("context_reminders_sent")
}

// The In-Flight row the stop blocks and the hook's advice ask for is written and then set, by the commands as they are printed.
func TestPrintedInflightCommands(t *testing.T) {
	shared, _ := basetest.World(t, basetest.Installed())
	w := agentTestOwn(t, shared)
	tree := agentFlightTree()
	tree[agentTestState+record.SnapshotName] += "\n## " + record.SnapshotSectionInflight + "\n" + record.InflightHeader + "\n"
	agentTestPlant(t, w.Root, tree)
	row := "a1 | dev | out/x.md | - | in-flight" // `-` is a dispatch time that is not told
	var table lifeStopSaid
	table.Guard.Facts.Table = lifeStageOwed
	text := lifeHandoffReason(table)
	add := strings.Replace(printedTicked(t, text, shcmdProgram+" "+record.SnapshotUpdateVerb+" --row-add"),
		"<agent> | <role> | <deliverable> | <dispatched-at> | <status>", row, 1)
	printedTaken(t, w, add)
	var mates lifeStopSaid
	mates.Guard.Facts.Teammates = lifeStageOwed
	set := printedTicked(t, lifeHandoffReason(mates), shcmdProgram+" "+record.SnapshotUpdateVerb+" --row-status")
	printedTaken(t, w, strings.Replace(set, "<agent>", "a1", 1))
	if b, err := os.ReadFile(record.SnapshotPath(w)); !strings.Contains(string(b), "stopped") {
		t.Errorf("the row is not stopped: %q %v", b, err)
	}

	w = agentTestOwn(t, shared)
	agentTestPlant(t, w.Root, tree)
	advice := agentFlightAdvice(agentFlight{Use: "u1", Agent: "a2", Status: "in-flight"}, "why", false)
	_, op, _ := strings.Cut(advice, "in order:\n  ")
	printedTaken(t, w, op)
	if b, err := os.ReadFile(record.SnapshotPath(w)); !strings.Contains(string(b), "u1") {
		t.Errorf("no row: %q %v", b, err)
	}
}

// The role citation refusal's render, the mark refusal's line and the serial note's mark are typed, and the dispatch is then taken.
func TestPrintedDispatchCommands(t *testing.T) {
	shared, _ := basetest.World(t, basetest.Installed())
	w := agentTestOwn(t, shared)
	agentTestPlant(t, w.Root, agentTestTree())
	agentTestPlant(t, w.Root, map[string]string{".claude/agents/dev.md": "-"})
	cite := agentCitationRefusal(agentBinding{Role: "dev", Pins: agentPins{Declared: true}})
	// Exit 1 is the render's answer here: the settings give adversary an effort that is no effort, which it says after writing the rest.
	printedAnswers(t, w, printedTicked(t, cite, shcmdProgram+" "+state.SyncAgentsVerb), 1, "adversary(loud)")
	if b, err := os.ReadFile(w.Root + "/.claude/agents/dev.md"); err != nil || !agentIsGenerated(b) {
		t.Errorf("the render wrote no definition: %v", err)
	}

	bad := agentTestCase{in: agentTestCall("dev", agentTestDL+agentTestMark("out/x.md", "1/1", "errors=3"))}
	first, _ := agentTestRun(w, bad.payload(t, w.Root))
	// The line and the grammar run the guard's own engine by its whole path; typed here as this program.
	own := base.ShellWord(record.EngineDir(w)) + "/go/ai-dlc "
	typed := func(line string) string {
		rest, ok := strings.CutPrefix(line, own)
		if !ok {
			t.Fatalf("%q does not run %q", line, own)
		}
		return shcmdProgram + " " + rest
	}
	if !strings.Contains(first.Deny, " -- the grammar is "+own+round.WaitMarkVerb+" <file> ") {
		t.Errorf("the grammar: %q", first.Deny)
	}
	_, line, ok := strings.Cut(first.Deny, "Re-dispatch with the line rendered as: ")
	line, _, _ = strings.Cut(line, " -- the grammar is ")
	if !ok {
		t.Fatalf("no line to render: %q", first.Deny)
	}
	agentTestPlant(t, w.Root, map[string]string{"out/x.md": "text\n"})
	line = strings.Replace(line, "<n>", "0", 1)
	good := agentTestCase{in: agentTestCall("dev", agentTestDL+"\nClose with `"+line+"`.")}
	if first, _ = agentTestRun(w, good.payload(t, w.Root)); first.Deny != "" {
		t.Errorf("still refused: %q", first.Deny)
	}
	printedTaken(t, w, typed(line))

	const seat = "party-mode/s291/stories-p1-pm-1.md"
	agentTestPlant(t, w.Root, map[string]string{seat: "text\n"})
	grammar := printedTicked(t, agentSeatText(record.EngineDir(w), "pm", seat, agentLines{}, agentMark{}), own+round.WaitMarkVerb)
	printedTaken(t, w, typed(strings.NewReplacer("<seat file>", seat, "<step>", "stories", "<shard>", "1/1", "<n>", "0").Replace(grammar)))
	marked := func(file, begins, holds string) {
		t.Helper()
		b, err := os.ReadFile(w.Root + "/" + file)
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, begins) && strings.Contains(line, holds) {
				return
			}
		}
		t.Errorf("no line %q with %q in %s: %q %v", begins, holds, file, b, err)
	}
	marked(seat, round.WaitSeatToken+"stories pm 1/1 sha=", " findings=0")

	const sealed = "out/record.md"
	agentTestPlant(t, w.Root, map[string]string{sealed: "text\n"})
	printedTaken(t, w, typed(printedTicked(t, agentSerialNote(record.EngineDir(w), sealed, "1"), own+round.WaitMarkVerb)))
	marked(sealed, round.WaitRepairToken+"1 sha=", "")
}

// The operator-pause refusal's two commands and the convergence rule's are typed, and the call they stood against is taken.
func TestPrintedPauseCommands(t *testing.T) {
	r := newOperAckRig(t, operAckTyped)
	r.pause(basetest.Start)
	deny := r.call("Agent", "", operAckM{"subagent_type": "ops"}).Deny
	operAckPut(t, r.w.Root+"/s.md", "# s\n\n## Resume\n\n| `one` | x |\n\n## Steps\n\n### one. First\nx\n")
	ranges := printedTicked(t, deny, shcmdProgram+" "+state.SessionResumeRangesVerb)
	ranges = strings.NewReplacer("<sub_step>", "s.md#one", "<step file path>", "s.md").Replace(ranges)
	if said := string(printedTaken(t, r.w, ranges).Printed); said != "1-6 9-10\n9: ### one. First\n" {
		t.Errorf("%s printed %q", ranges, said)
	}
	printedTaken(t, r.w, printedTicked(t, deny, shcmdProgram+" "+steer.VerbSessionClearPause))
	if after := r.call("Agent", "", operAckM{"subagent_type": "ops"}).Deny; after != "" {
		t.Errorf("still refused: %q", after)
	}

	stalled := newOperAckRig(t, operAckTyped)
	stalled.pause(basetest.Start)
	stalled.state("STALLED", 1)
	stop := stalled.call("Agent", "", nil).Deny
	// The stall's refusal prints the command on a line of its own.
	printedTaken(t, stalled.w, printedCut(t, stop, "own Bash call that must exit 0:\n   ", "\n"))
	if _, err := stalled.w.FS.Lstat(record.HandoffPauseFlagPath(stalled.w)); !base.NothingThere(err) {
		t.Errorf("the flag stands: %v", err)
	}

	// A state with no description is judged again by the command that names the series the rule answered for.
	c := operConvergeRig(t)
	for n := 1; n <= 3; n++ {
		c.pass(n, "EXIT_CONDITION_NOT_MET", "0", "5")
	}
	// The refusal of a stopped series names the proceed, for the decision it has the lead file.
	printedProceed(t, c.call("Agent", "", nil).Deny)
	series := c.planning("s7", "x-adversarial-")
	live := lifeSeriesLive(c.w, lifeSeriesAsk(c.w, Payload{}, operConvergePlanning(c.w), false))
	if live.State == "" || live.GoOn {
		t.Fatalf("no stop: %+v", live)
	}
	operConverge = func(base.World, operConvergeAsk) (string, base.Result) {
		return series, base.Result{Exit: 1, Values: map[string]string{round.ConvValueState: "NOT-A-STATE", round.ConvValuePass: series + "p3.md"}}
	}
	c.pause(basetest.Start)
	unknown := c.call("Agent", "", operAckM{"subagent_type": "ops"}).Deny
	printedAnswers(t, c.w, printedTicked(t, unknown, shcmdProgram+" "+round.ConvergeStateVerb), 1, live.State)

	operConverge = func(base.World, operConvergeAsk) (string, base.Result) {
		return series, base.Result{Exit: 1, Values: map[string]string{round.ConvValueState: round.ConvStateUnfilled, round.ConvValueOutcome: round.ConvOutcomeUnadjudicable}}
	}
	held := c.call("Agent", "", operAckM{"subagent_type": "ops"}).Deny
	printedTaken(t, c.w, printedTicked(t, held, shcmdProgram+" "+steer.VerbSessionClearPause))
	if _, err := c.w.FS.Lstat(record.HandoffPauseFlagPath(c.w)); !base.NothingThere(err) {
		t.Errorf("the flag stands: %v", err)
	}

	// The refusal over a sprint that a NUL byte leaves unread names the clearing too.
	d := operConvergeRig(t)
	d.sprint("7\x00")
	d.pause(basetest.Start)
	damaged := d.call("Agent", "", operAckM{"subagent_type": "ops"}).Deny
	// The pause's own refusal prints the same command, so this one is held to be the damaged one.
	if !strings.Contains(damaged, sprintNulSays) {
		t.Errorf("not the refusal over an unread sprint: %q", damaged)
	}
	printedTaken(t, d.w, printedTicked(t, damaged, shcmdProgram+" "+steer.VerbSessionClearPause))
	if _, err := d.w.FS.Lstat(record.HandoffPauseFlagPath(d.w)); !base.NothingThere(err) {
		t.Errorf("the flag stands: %v", err)
	}
}

// The stop blocks of a review series name the verbs that judge it. Each is typed exactly as printed, with the series the convergence rule
// itself answered for, and answers for that series. A stop is exit 1 of converge-state: the series stands at one.
func TestPrintedSeriesAndDueCommands(t *testing.T) {
	c := operConvergeRig(t)
	for n := 1; n <= 3; n++ {
		c.pass(n, "EXIT_CONDITION_NOT_MET", "0", "5")
	}
	live := lifeSeriesLive(c.w, lifeSeriesAsk(c.w, Payload{}, operConvergePlanning(c.w), false))
	if live.State == "" || live.GoOn || live.Series == "" {
		t.Fatalf("no stop to print: %+v", live)
	}
	typed := func(said lifeSeries, verb string, exit int, want string) {
		t.Helper()
		line := printedTicked(t, lifeSeriesReason(lifeStopSaid{Facts: lifeStopFacts{Series: said}}), shcmdProgram+" "+verb)
		if res := printedVerb(t, c.w, line); res.Exit != exit || !strings.Contains(string(res.Printed), want) {
			t.Errorf("%s: exit %d, want %d and %q: %s%s", line, res.Exit, exit, want, res.Printed, res.PrintedErr)
		}
	}
	unfilled, unjudged, unknown := live, live, live
	unfilled.State, unjudged.State, unknown.State = lifeSeriesUnfilled, lifeSeriesUnfilled, "NOT-A-STATE"
	unjudged.Outcome = round.ConvOutcomeUnadjudicable
	for _, said := range []lifeSeries{live, unfilled, unjudged, unknown} {
		typed(said, steer.VerbRoundConvergeState, 1, live.State)
	}
	typed(live, steer.VerbRoundConvergeKinds, 0, "RUNNABLE")
	printedProceed(t, lifeSeriesReason(lifeStopSaid{Facts: lifeStopFacts{Series: live}}))
}

// printedProceed types the command a stopped series' block prints for the proceed, filling only the entry's number and the kind, and
// holds that the verb asked the operator's transcript for that kind and that pass, and recorded the proceed.
func printedProceed(t *testing.T, text string) {
	t.Helper()
	line := printedTicked(t, text, shcmdProgram+" "+record.DecProceedVerb)
	line = strings.NewReplacer("<n>", "1", "<KIND>", "CUT_SCOPE").Replace(line)
	w, asked := printedDecisionWorld(t, "**Option:** CUT_SCOPE (Recommended)")
	printedTaken(t, w, line)
	// Whole words: the kind the (Recommended) line must carry, and the pass the message must name.
	for _, want := range [][2]string{{"--binds-badged", "CUT_SCOPE"}, {"--binds", "x-adversarial-p3.md"}} {
		found := false
		for i := 0; i+1 < len(*asked); i++ {
			found = found || (*asked)[i] == want[0] && (*asked)[i+1] == want[1]
		}
		if !found {
			t.Errorf("%s: the transcript was not asked %q: %q", line, want, *asked)
		}
	}
	if b, err := os.ReadFile(record.DecPendingPaths(w)[0]); !strings.Contains(string(b), "**Proceeded:**") {
		t.Errorf("%s: nothing recorded: %q %v", line, b, err)
	}
}

// printedDecisionWorld is a project with one open timed decision whose time has passed, in the session whose transcript is there, and
// the words the transcript was asked with. The verification of the operator's transcript is stood in for.
func printedDecisionWorld(t *testing.T, extra string) (base.World, *[]string) {
	t.Helper()
	asked := &[]string{}
	basetest.Stub(t, record.DecSteeringVerb, func(_ base.World, args []string) base.Result {
		*asked = append(*asked, args...)
		return base.Result{Values: map[string]string{"answer": "MATCH 2030-01-02T02:00:00Z 2030-01-02T03:00:00Z 2030-01-02T03:01:00Z"}}
	})
	w, c := basetest.World(t)
	home := t.TempDir()
	c.SetEnv("HOME", home)
	c.SetEnv(steer.SessionEnv, "s")
	shcmdCommitPut(t, home+"/.claude/projects/"+record.TranscriptSlug(w.Root)+"/s.jsonl", "{}\n")
	shcmdCommitPut(t, record.DecPendingPaths(w)[0], "# Pending\n\n## E-1 2030-01-02T02:00:00Z which way\n**Status:** DECIDED_AUTONOMOUSLY\n"+
		"**Decision/Question:** source: recommendation; which way\n**Veto window:** open \u2014 DP-7-1\n**Filed at step:** requirements.md\n"+
		"**Proceeds at:** 2030-01-02T03:00:00Z\n"+extra+"\n")
	return w, asked
}

// The proceed that the due block and the remediation refusal name records the decision's act; the pre-act likewise.
// The verification of the operator's transcript is stood in for.
func TestPrintedDecisionCommands(t *testing.T) {
	project := func(extra string) base.World { t.Helper(); w, _ := printedDecisionWorld(t, extra); return w }
	wrote := func(w base.World, want string) {
		t.Helper()
		if b, err := os.ReadFile(record.DecPendingPaths(w)[0]); !strings.Contains(string(b), want) {
			t.Errorf("no %q: %q %v", want, b, err)
		}
	}
	w := project("")
	remed := remedGateDeny(remedDenyFacts{Split: remedSplit{Owed: []remedOwed{{Stem: "pass-1"}}}})
	line := printedTicked(t, remed, remedProgram+" "+record.DecProceedVerb)
	printedTaken(t, w, strings.NewReplacer("DP-<s>-<n>", "DP-7-1").Replace(line))
	wrote(w, "**Proceeded:**")

	due := lifeDueReason(lifeStopSaid{})
	w = project("")
	// The block asks for the decision's id and its release after the verb, and prints the release for a decision nothing reads.
	printedTaken(t, w, printedTicked(t, due, shcmdProgram+" "+record.DecProceedVerb)+" DP-7-1 "+printedTicked(t, due, "--release NONE"))
	wrote(w, "**Proceeded:**")
	// The release it prints for the resolution record of a review series, filled.
	w = project("**Option:** CUT_SCOPE (Recommended)")
	review := strings.NewReplacer("<KIND>", "CUT_SCOPE", "<pass file>", "x-adversarial-p3.md").Replace(printedTicked(t, due, "--release "+record.DecReleaseReview))
	printedTaken(t, w, printedTicked(t, due, shcmdProgram+" "+record.DecProceedVerb)+" DP-7-1 "+review)
	wrote(w, "**Proceeded:**")
	w = project("**Irreversible act:** deploy\n**Act performer:** lead\n")
	printedTaken(t, w, printedTicked(t, due, shcmdProgram+" "+record.DecPreActVerb)+" DP-7-1")
	wrote(w, "**Act check:**")
}

// The handoff's blocks: the driver's signal, the pause flag and the marker are made as printed and the stop is then taken, and the three
// verbs of the refused push are typed.
func TestPrintedHandoffCommands(t *testing.T) {
	r := newLifeHandoffToChange(t, basetest.OtherChange("commits and pushes the handoff's work, as the block says, to a repository of its own"))
	r.w = basetest.Inherit(basetest.Inherit(basetest.Inherit(basetest.Inherit(r.w,
		"GIT_AUTHOR_NAME", "t"), "GIT_AUTHOR_EMAIL", "t@example.invalid"), "GIT_COMMITTER_NAME", "t"), "GIT_COMMITTER_EMAIL", "t@example.invalid")
	sig, err := record.HandoffDriverPath(r.w, record.HandoffDriverHandoff)
	if err != nil {
		t.Fatal(err)
	}
	r.gone(sig)
	old := basetest.Start.AddDate(-20, 0, 0)
	if err := os.Chtimes(record.SnapshotPath(r.w), old, old); err != nil {
		t.Fatal(err)
	}
	text := r.stop().Deny
	printedShell(t, r.w, printedTicked(t, text, "mkdir -p"))
	for _, opens := range []string{"touch", "rm -f"} {
		printedShell(t, r.w, printedTicked(t, text, opens))
	}
	if after := r.stop(); after.Deny != "" {
		t.Errorf("still held: %q", after.Deny)
	}

	var marked lifeStopSaid
	marked.Guard.Marker = r.w.Root + "/marker"
	r.put(marked.Guard.Marker, "")
	printedShell(t, r.w, printedTicked(t, lifeHandoffReason(marked), "rm -f"))
	if _, err := r.w.FS.Lstat(marked.Guard.Marker); !base.NothingThere(err) {
		t.Errorf("the marker stands: %v", err)
	}

	var push lifeStopSaid
	push.Guard.Facts.Push = lifeStageOwed
	owed := lifeHandoffReason(push)
	skip := shcmdAdvSkipText()
	// The hook refused nothing here, so the verb that reads its refusal answers 1: that is the block's "otherwise it refuses and names the remedy".
	for _, line := range []string{printedTicked(t, owed, shcmdProgram+" "+state.SessionHandoffBlockedVerb),
		printedCut(t, skip, "follow handoff.md step 3: run ", ", which reads")} {
		printedAnswers(t, r.w, line, 1, "the pre-push hook did not refuse HEAD")
	}
	// The commit verb commits what is there and names the one push, which the block says to follow.
	for _, line := range []string{printedTicked(t, owed, shcmdProgram+" "+state.SessionHandoffCommitVerb),
		printedCut(t, skip, "printed remedy and names ", " and one more push")} {
		printedAnswers(t, r.w, line, 0, "NEXT: git push -u origin HEAD")
	}
	finish := printedTicked(t, owed, shcmdProgram+" "+state.SessionHandoffFinishVerb)
	printedAnswers(t, r.w, strings.Replace(finish, "<no-remote|offline|protected>", "offline", 1), 0, "the push did not land (offline)")

	var dirty lifeStopSaid
	dirty.Guard.Facts.Commit = lifeStageOwed
	commit := lifeHandoffReason(dirty)
	bare := basetest.EmptyBareAtToChange(t, r.w, t.TempDir()+"/remote.git", basetest.OnlyThisTest)
	r.git("remote", "set-url", "origin", bare)
	r.put(r.w.Root+"/work.txt", "two\n")
	// The paths and the message of these two are the lead's own.
	printedShell(t, r.w, printedTicked(t, commit, "git add")+" work.txt")
	printedShell(t, r.w, printedTicked(t, commit, "git commit")+" -m handoff")
	printedShell(t, r.w, printedTicked(t, commit, "git push -u origin HEAD"))
	printedShell(t, r.w, printedTicked(t, owed, "git push -u origin HEAD"))
	if !strings.Contains(skip, shcmdBarePushText) {
		t.Fatalf("no push to run: %q", skip)
	}
	_, push2, _ := strings.Cut(skip, "steps/handoff.md step 3: ")
	push2, _, _ = strings.Cut(push2, ",")
	printedShell(t, r.w, push2)

	// The budget refusals name the push, from the project's root and from another directory. Each is typed with a commit the remote
	// does not hold, and the remote's branch then holds it.
	branch := r.git("branch", "--show-current")
	for i, x := range []struct {
		refused     shcmdPush
		opens, from string
	}{{shcmdPushMoved, "cd", t.TempDir()}, {shcmdPushMoved, shcmdBarePushText, r.w.Root}, {shcmdPushFirst, shcmdBarePushText, r.w.Root}} {
		line := printedTicked(t, shcmdBudgetReason(shcmdCall{Timeout: 600000}, x.refused, false, 60, false), x.opens)
		line = strings.Replace(line, "<path>", base.ShellWord(r.w.Root), 1)
		r.put(r.w.Root+"/work.txt", "more "+strconv.Itoa(i)+"\n")
		r.git("commit", "-q", "-a", "-m", "more")
		if out := r.w.Run(base.Cmd{Dir: x.from, Argv: []string{"/bin/sh", "-c", line}}); out.Err != nil || out.Exit != 0 {
			t.Fatalf("typed %q: %+v: %s", line, out, out.Stderr)
		}
		there := base.Git(r.w, bare, "rev-parse", branch)
		if head := r.git("rev-parse", "HEAD"); strings.TrimSpace(string(there.Stdout)) != head {
			t.Errorf("%s: the remote holds %q, not %s", line, there.Stdout, head)
		}
	}
}

// The push the budget refusals name is the one that goes through, from the directory and from another one.
func TestPrintedBudgetCommands(t *testing.T) {
	w, _ := basetest.World(t)
	ask := func(command, who string) string {
		return shcmdAsk(t, w, map[string]any{"command": command, "timeout": 600000}, "agent_id", who).Deny
	}
	bare := printedTicked(t, ask(shcmdBarePushText+"; echo", ""), shcmdBarePushText)
	moved := printedTicked(t, ask("cd x; git push", ""), "cd")
	for _, line := range []string{bare, strings.Replace(moved, "<path>", "x", 1)} {
		if d := ask(line, ""); d != "" {
			t.Errorf("%q is named and refused: %q", line, d)
		}
	}
	poll := ask("sleep 90", "a1")
	shcmdCommitPut(t, w.Root+"/sentinel", "rc=0\n")
	shcmdCommitPut(t, w.Root+"/log", "done\n")
	shcmdCommitPut(t, w.Root+"/seat.md", "one\nseat-complete: rev seat 1 findings=0\n")
	typed := 0
	for _, part := range strings.Split(poll, "`") {
		if !strings.HasPrefix(part, shcmdWaitBeatEnv+"=") {
			continue
		}
		line := strings.NewReplacer("<epoch>", "0", "<log>", "log", "<sentinel>", "sentinel", "<paths>", "seat.md").Replace(part)
		printedAnswers(t, w, line, 0, "DELIVERED")
		typed++
	}
	if typed != 2 {
		t.Errorf("%d waits in %q", typed, poll)
	}
}

// The default stop block names the wait, the audit and the pause flag, and the flag made as it says lets the turn end.
func TestPrintedDefaultStopCommands(t *testing.T) {
	r := newLifeRig(t)
	flag := record.HandoffPauseFlagPath(r.w)
	text := lifeDefaultReason(lifeStopSaid{PauseFlag: flag})
	// The block is said only of an active pipeline, whose snapshot stands beside the flag.
	r.put(record.SnapshotPath(r.w), "# s\n")
	_, touch, ok := strings.Cut(text, "create the pause flag (")
	touch, _, _ = strings.Cut(touch, ")")
	if !ok {
		t.Fatal("no flag to make")
	}
	printedShell(t, r.w, touch)
	if a := r.stop(); a.Deny != "" {
		t.Errorf("still held: %q", a.Deny)
	}
	r.put(r.w.Root+"/out.md", "x\n")
	wait := printedCut(t, text, "Bash(run_in_background: true) ", "; for a teammate")
	printedAnswers(t, r.w, strings.Replace(wait, "<path> [<path>...]", "out.md", 1), 0, "out.md")
	printedAnswers(t, r.w, printedTicked(t, text, shcmdProgram+" "+steer.VerbAudit), 0, "steering audit: no corpus named")
}

// The recovery block's gate commands are typed as printed, the handoff entry's likewise.
func TestPrintedGateCheckpointCommands(t *testing.T) {
	x := tRecNew(t)
	const nonce = agentTestNonce
	at, ok := base.InLayout(x.w.Layout, "core/skills/ai-dlc/steps/gate-validation"+".md")
	if !ok {
		t.Fatal("no place for the gate's checks")
	}
	shcmdCommitPut(t, x.w.Root+"/"+at, printedCoreFile(t, "skills/ai-dlc/steps/gate-validation"+".md"))
	f := lifeRecoverFacts{Program: shcmdProgram, Gate: lifeRecoverGate{Nonce: nonce}}
	left := f
	left.Gate.LeftTo = "retro"
	for _, text := range map[string]string{"left": lifeRecoverGateText(left), "entry": lifeEntryLeftText(shcmdProgram, nonce, "retro")} {
		put := printedTicked(t, text, shcmdProgram+" "+record.CheckpointPutVerb)
		printedAnswers(t, x.w, strings.NewReplacer("<id>", "1", "<verdict>", "PASS").Replace(put), 0, "")
		done := printedTicked(t, text, shcmdProgram+" "+record.CheckpointDoneVerb)
		printedAnswers(t, x.w, done, 0, "1\n")
	}
	// The resume line holds one command inside another. No program stands at its path in a test world, so the inner one is typed as it
	// is cut from the line, and then the outer one with what the inner one printed.
	slice := printedTicked(t, lifeRecoverGateText(f), shcmdProgram+" "+record.GatesliceVerb)
	outer, inner, ok := strings.Cut(slice, `"$(`)
	inner, tail, end := strings.Cut(inner, `)"`)
	if !ok || !end || tail != "" {
		t.Fatalf("no command inside another: %q", slice)
	}
	settled := strings.TrimSpace(string(printedTaken(t, x.w, inner).Printed))
	printedAnswers(t, x.w, strings.Replace(outer, "<gate type>", "implementation", 1)+base.ShellWord(settled), 0, "omitted as already verdicted at this nonce: 1")
}

// The commands the artifact-path and compaction texts name for more about what they say.
func TestPrintedReportCommands(t *testing.T) {
	w := writePlaceWorld(t)
	printedAnswers(t, w, printedTicked(t, writeArtpathContext, shcmdProgram+" "+state.SyncArtifactPathsVerb), 0, "VERDICT: already conforming")

	r, _, p := lifeRoundWorld(t)
	faulted := r
	faulted.FS = lifeFaultFS{FS: r.FS, at: r.Root + lifePendingAt, get: true}
	faulted.Run = lifeNoGit
	if lifePrecompact(faulted, p).Context == "" {
		t.Fatal("no compaction text")
	}
	line := printedCut(t, lifeGet(t, r, record.OutputPath(r, lifeSidecarName)), "it could not be judged; `", "` says why")
	// Exit 1 is the answer: the seeded file holds entries that are open.
	printedAnswers(t, r, line, 1, "HARD_BLOCK")
}

// printedCore is a file of this checkout under core/.
func printedCore(rel string) (string, error) {
	d, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for ; d != filepath.Dir(d); d = filepath.Dir(d) {
		if data, err := os.ReadFile(filepath.Join(d, "core", rel)); err == nil {
			return string(data), nil
		}
	}
	return "", errors.New(rel + " is not above the test")
}

// printedCoreFile is printedCore for a test.
func printedCoreFile(t *testing.T, rel string) string {
	t.Helper()
	text, err := printedCore(rel)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

const printedStory = "stories/1-1-a.md"

// printedPlanMade is an installed project with the gate's files and one story in development, committed, and a linked worktree at
// that commit.
var printedPlanMade = basetest.Prepare(func(m *basetest.Making) error {
	files := map[string]string{"src/a.go": "package a\n", printedStory: "---\nstatus: dev\n---\n# A\n"}
	for _, f := range []string{"schemas/sprint-status.json", "skills/ai-dlc/artifact-path-grammar" + ".md", "skills/ai-dlc/steps/gate-validation" + ".md", "team-roles/code-reviewer.md", "team-roles/qa.md"} {
		at, ok := base.InLayout(m.World.Layout, "core/"+f)
		if !ok {
			return errors.New("no place for " + f)
		}
		text, err := printedCore(f)
		if err != nil {
			return err
		}
		files[at] = text
	}
	for at, text := range files {
		if err := madeFile(filepath.Join(m.World.Root, at), text); err != nil {
			return err
		}
	}
	return madeGit(m.World, []string{"add", "-A"}, []string{"commit", "-q", "-m", "base"}, []string{"worktree", "add", "-q", "--detach", m.Place(madeTree)})
}, basetest.Installed())

// The command a refused gate dispatch names writes a plan, and the dispatch that names that plan is taken.
func TestPrintedGatePlanCommand(t *testing.T) {
	const story = printedStory
	const status = "---\nstatus: review\n---\n# A\n"
	const done = "## Dev Agent Record\nBuilt it.\n"
	w, c, places := printedPlanMade.CopyToChange(t, basetest.OtherChange("commits the story's work in its worktree, which the verb then reads from git"))
	c.SetEnv("TMPDIR", t.TempDir())
	tree := places[madeTree]
	git := func(dir string, args ...string) string {
		t.Helper()
		out := base.Git(w, dir, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "maintenance.auto=false"}, args...)...)
		if out.Err != nil || out.Exit != 0 {
			t.Fatalf("git %v: %v exit %d: %s", args, out.Err, out.Exit, out.Stderr)
		}
		return strings.TrimSpace(string(out.Stdout))
	}
	first := git(w.Root, "rev-parse", "HEAD")
	shcmdCommitPut(t, tree+"/src/a.go", "package a\n\nvar A = 1\n")
	shcmdCommitPut(t, tree+"/"+story, status+done)
	git(tree, "add", "-A")
	git(tree, "commit", "-q", "-m", "work")
	shcmdCommitPut(t, w.Root+"/"+story, status+done)

	line := printedTicked(t, agentPlanRemedy(), shcmdProgram+" "+round.MergeGateTransitionVerb)
	line = strings.NewReplacer("<story>", "1-1", "<1|2|3|close>", "1", "[--pass M]", "--pass 1", "<worktree>", tree, "<sha>", first, "<N>", "7", "<path>", story).Replace(line)
	res := printedTaken(t, w, line)
	path := res.Values["plan"]
	plan, there, err := record.GatePlanRead(w, path)
	if err != nil || !there {
		t.Fatalf("%s wrote no plan at %q: %v", line, path, err)
	}
	agentTestPlant(t, w.Root, agentTestTree())
	call := agentTestCase{in: agentTestCall("code-reviewer", agentTestDL+"\nshard: 1/1 "+plan.Story+"\ngate-plan: "+path)}
	if first, _ := agentTestRun(w, call.payload(t, w.Root)); first.Deny != "" {
		t.Errorf("with the plan it prints: %q", first.Deny)
	}
}

// printedListed types a command of another program and holds a part of what it lists.
func printedListed(t *testing.T, w base.World, line, want string) {
	t.Helper()
	out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"/bin/sh", "-c", line}})
	if out.Err != nil || out.Exit != 0 || !strings.Contains(string(out.Stdout), want) {
		t.Errorf("%q: %+v", line, out)
	}
}

// The way round that a refused pattern names runs and lists what it says it lists. Its third command wants rg, which a box need not
// have, and is judged only (TestWriteProtectInstead).
func TestPrintedWayRoundCommands(t *testing.T) {
	w, _ := basetest.World(t)
	shcmdCommitPut(t, w.Root+"/docs/a.md", "a\n")
	parts := strings.Split(writeProtectInstead, "`")
	for i, want := range map[int]string{1: "a.md", 3: "docs"} {
		printedListed(t, w, parts[i], want)
	}
}
