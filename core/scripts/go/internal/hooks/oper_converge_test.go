package hooks

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/state"
	"ai-dlc/internal/steer"
)

// operConvergeRig is newOperAckRig's project in sprint 7, judged by the convergence rule itself.
func operConvergeRig(t *testing.T) *operAckRig {
	t.Helper()
	return newOperAckRig(t, operAckTyped).converge()
}

// operConvergeCapped is operConvergeRig over a copy of operCappedMade.
func operConvergeCapped(t *testing.T) *operAckRig {
	t.Helper()
	w, c, _ := operCappedMade.Copy(t)
	return operAckRigOver(t, w, c, operAckTyped).converge()
}

// operConvergeToChange is operConvergeRig for a test that then changes the repository with git itself.
func operConvergeToChange(t *testing.T, why basetest.WhyChange) *operAckRig {
	t.Helper()
	w, c := basetest.WorldToChange(t, why)
	return operAckRigOver(t, w, c, operAckTyped).converge()
}

// converge puts the rig in sprint 7, judged by the convergence rule itself.
func (r *operAckRig) converge() *operAckRig {
	r.t.Helper()
	operConverge = operConvergeLive
	for _, name := range []string{"sprint-status.json", "harness-origin.json"} {
		operAckPut(r.t, filepath.Join(r.w.Root, "core", "schemas", name), operRulingsFile(r.t, "core", "schemas", name))
	}
	r.sprint("7")
	return r
}

func (r *operAckRig) sprint(n string) {
	r.t.Helper()
	operAckPut(r.t, record.SprintViewPath(r.w.Root, record.SprintImplementation), "sprint: "+n+"\nstatus: in_progress\n")
}

func (r *operAckRig) planning(elem ...string) string {
	return filepath.Join(append([]string{operConvergePlanning(r.w)}, elem...)...)
}

// pass writes pass n of the series x-adversarial- in sprint 7, newer than every pass before it.
func (r *operAckRig) pass(n int, verdict string, crit, major string) string {
	r.t.Helper()
	p := r.planning("s7", "x-adversarial-p"+strconv.Itoa(n)+".md")
	block := "SKILL_INVOCATION_" + "PROVENANCE"
	operAckPut(r.t, p, "# pass\n<!-- "+block+" v1\nverdict: "+verdict+"\nfindings_critical: "+crit+"\nfindings_major: "+major+
		"\ninvoked_at: 2026-05-01T0"+strconv.Itoa(n)+":00:00Z\nartifact_sha: "+strings.Repeat(strconv.Itoa(n), 64)+"\n"+block+"_END -->\nbody\n")
	at := basetest.Start.Add(time.Duration(n) * time.Minute)
	if err := os.Chtimes(p, at, at); err != nil {
		r.t.Fatal(err)
	}
	return p
}

// operRulebook commits the installed rulebook with the cap's sentence at a time of the day of the passes. The rule asks git for the
// time of that commit.
func operRulebook(w base.World, at string) error {
	rel := strings.Join([]string{".claude", "skills", "ai-dlc", "steps", "_gate-procedures.md"}, "/")
	return operCommitted(w, rel, "rule: "+round.ConvEraToken+" caps.\n", "2026-05-01T"+at+"Z", "the rule")
}

// operCommitted writes a file and commits it at a time.
func operCommitted(w base.World, rel, text, at, message string) error {
	if err := madeFile(filepath.Join(w.Root, rel), text); err != nil {
		return err
	}
	for _, args := range [][]string{{"add", "-f", rel}, {"-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-m", message}} {
		out := w.Run(base.Cmd{Dir: w.Root, Argv: append([]string{"git"}, args...), Env: []string{"GIT_AUTHOR_DATE=" + at, "GIT_COMMITTER_DATE=" + at,
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t"}})
		if out.Err != nil || out.Exit != 0 {
			return fmt.Errorf("git %v: %+v", args, out)
		}
	}
	return nil
}

const (
	operOpenPass = "EXIT_CONDITION_NOT_MET"
	operMetPass  = "EXIT_CONDITION_MET"
)

// merged makes p a pass a merge wrote, with a count the rule has a note on when no write ledger stands.
func (r *operAckRig) merged(p string) {
	r.t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		r.t.Fatal(err)
	}
	text := strings.Replace(string(data), "invoked_at: ", "shard_tool_use_ids: toolu_a,toolu_b\nfindings_major_repair_introduced: 1\ninvoked_at: ", 1)
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// shutRecord writes a resolution record of pass 2 that cannot be read.
func (r *operAckRig) shutRecord() {
	r.t.Helper()
	p := r.planning("s7", "x-resolution-p2.md")
	operAckPut(r.t, p, "a record\n")
	if err := os.Chmod(p, 0); err != nil {
		r.t.Fatal(err)
	}
}

// Real pass files through the real rule: a stop refuses, a go-on says nothing, and an answer that is neither is
// told. Nothing the rule prints reaches this program's own output.
func TestOperConvergeLive(t *testing.T) {
	for _, c := range []struct {
		name string
		make func(r *operAckRig)
		deny string // a part of the refusal, "" for an allowed call
		line string // a part of the log
		tell bool   // the lead is told beside an allowed call
	}{
		{"one open pass", func(r *operAckRig) { r.pass(1, operOpenPass, "1", "5") }, "", "", false},
		{"closed", func(r *operAckRig) { r.pass(1, operMetPass, "0", "1") }, "", "", false},
		{"a hard block", func(r *operAckRig) {
			r.pass(1, operOpenPass, "1", "0")
			r.pass(2, "DIVERGENT_HARD_BLOCK", "2", "0")
		}, "HAS STOPPED (DIVERGENT)", "- DIVERGENT at x-adversarial-p2.md; no resolution record present\n", false},
		{"a hard block beside a pass that links to itself", func(r *operAckRig) {
			r.pass(1, operOpenPass, "1", "0")
			r.pass(2, "DIVERGENT_HARD_BLOCK", "2", "0")
			p := r.planning("s7", "x-adversarial-p3.md")
			if err := os.Symlink(p, p); err != nil {
				t.Fatal(err)
			}
		}, "HAS STOPPED (DIVERGENT)", "- DIVERGENT at x-adversarial-p2.md; no resolution record present\n", false},
		{"a stall", func(r *operAckRig) {
			for n, major := range []string{"4", "4", "5"} {
				r.pass(n+1, operOpenPass, "0", major)
			}
		}, "HAS STOPPED (STALLED)", "- STALLED at x-adversarial-p3.md", false},
		{"a cap", func(r *operAckRig) {
			for n, major := range []string{"9", "6", "3"} {
				r.pass(n+1, operOpenPass, "0", major)
			}
		}, "HAS STOPPED (CAPPED)", "- CAPPED at x-adversarial-p3.md", false},
		{"opened again", func(r *operAckRig) {
			r.pass(1, operMetPass, "0", "0")
			r.pass(2, operOpenPass, "1", "0")
		}, "HAS STOPPED (REOPENED)", "- REOPENED at x-adversarial-p1.md; a later pass ran past it without a standing record\n", false},
		{"a count that is read two ways", func(r *operAckRig) { r.pass(1, operOpenPass, "0", "010") }, "CANNOT BE JUDGED AS WRITTEN (UNFILLED)",
			"- UNFILLED at x-adversarial-p1.md; a pass cannot be judged as written, so the series may stand at a stop\n", false},
		{"no count at all", func(r *operAckRig) {
			operAckPut(t, r.planning("s7", "x-adversarial-p1.md"), "# pass\n")
		}, "", " | outcome: unadjudicable | {S7}/x-adversarial-p1.md: ", true},
		{"no pass", func(r *operAckRig) { operAckPut(t, r.planning("s7", "prd.md"), "") }, "", "- Series: <none> | outcome: no-series | ", false},
		{"a series with no pass", func(r *operAckRig) { operAckPut(t, r.planning("s7", "x-focus.adversarial-p1.md"), "") }, "",
			"- Series: {S7}/x-focus.adversarial- | outcome: no-series | no file in the series was a pass\n", true},
		{"no sprint directory at all", func(*operAckRig) {}, "", "- Series: <none> | outcome: no-series | ", false},
		{"before the first artifact", func(r *operAckRig) { operAckPut(t, r.planning("s6", "prd.md"), "") }, "", "- Series: <none> | outcome: no-series | ", false},
		{"another sprint's directory", func(r *operAckRig) { operAckPut(t, r.planning("s9", "prd.md"), "") }, "",
			"- Series: <none> | outcome: misdeclared | " + "{S7} is not there, while other sprints' directories are\n", true},
		{"no sprint named", func(r *operAckRig) {
			operAckPut(t, record.SprintViewPath(r.w.Root, record.SprintImplementation), "status: in_progress\n")
		}, "", "- Series: <none> | outcome: unresolved | the declared sprint could not be resolved", true},
		{"a sprint directory that cannot be listed", func(r *operAckRig) {
			r.pass(1, "DIVERGENT_HARD_BLOCK", "2", "0")
			dir := r.planning("s7")
			if err := os.Chmod(dir, 0); err != nil {
				t.Fatal(err)
			}
			r.t.Cleanup(func() { os.Chmod(dir, 0o755) })
		}, "", "- Series: <none> | outcome: unresolved | the declared sprint could not be resolved: open {S7}: ", true},
		{"a rule that cannot run", func(r *operAckRig) {
			r.pass(1, operOpenPass, "1", "5")
			r.c.SetEnv(round.ConvReleaseCeilingEnv, "many")
		}, "", " | outcome: could-not-run | round converge-state: " + round.ConvReleaseCeilingEnv, true},
		{"a stop behind a rule that cannot run", func(r *operAckRig) {
			r.pass(1, "DIVERGENT_HARD_BLOCK", "2", "0")
			r.c.SetEnv(round.ConvReleaseCeilingEnv, "many")
		}, "FOUND WITH SOMETHING UNREAD: round converge-state: " + round.ConvReleaseCeilingEnv,
			"- DIVERGENT at x-adversarial-p1.md; found with something unread: round converge-state: " + round.ConvReleaseCeilingEnv, false},
		{"a resolution record that cannot be read", func(r *operAckRig) {
			r.pass(1, operOpenPass, "1", "0")
			r.pass(2, "DIVERGENT_HARD_BLOCK", "2", "0")
			r.shutRecord()
		}, "x-resolution-p2.md cannot be read", "- DIVERGENT at x-adversarial-p2.md; found with something unread: round converge-state: {S7}/x-resolution-p2.md cannot be read", false},
		{"a shut record behind a merged pass the rule has a note on", func(r *operAckRig) {
			r.pass(1, operOpenPass, "1", "0")
			r.merged(r.pass(2, "DIVERGENT_HARD_BLOCK", "2", "0"))
			r.shutRecord()
		}, "SOMETHING UNREAD: round converge-state: ", "- DIVERGENT at x-adversarial-p2.md; found with something unread: round converge-state: {S7}/x-resolution-p2.md cannot be read", false},
		{"a shut record that hides no stop, behind a merged pass", func(r *operAckRig) {
			r.pass(1, operOpenPass, "1", "0")
			r.merged(r.pass(2, operOpenPass, "1", "0"))
			r.shutRecord()
		}, "", " | outcome: could-not-run | round converge-state: {S7}/x-resolution-p2.md cannot be read", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			rig := operConvergeRig
			if c.name == "a cap" { // the cap binds only where the rulebook held it before the series opened
				rig = operConvergeCapped
			}
			r := rig(t)
			c.make(r)
			a := r.call("Agent", "", nil)
			if (a.Deny != "") != (c.deny != "") || !strings.Contains(a.Deny, c.deny) || strings.ContainsAny(a.Deny, "~{") {
				t.Errorf("refusal %q", a.Deny)
			}
			line := strings.ReplaceAll(c.line, "{S7}", r.planning("s7"))
			if !strings.Contains(r.log(), line) || (r.log() != "") != (c.line != "") {
				t.Errorf("log %q", r.log())
			}
			if (a.Context != "") != c.tell {
				t.Errorf("told %q", a.Context)
			}
			if r.c.Stdout() != "" || r.c.Stderr() != "" {
				t.Errorf("printed %q and %q", r.c.Stdout(), r.c.Stderr())
			}
		})
	}
}

// A pass that cannot be judged as written is no resolution record: the refusal names the pass and what to repair in
// it, and never says that a record waits to be filled in.
func TestOperConvergeHeldPass(t *testing.T) {
	r := operConvergeRig(t)
	p := r.pass(1, operOpenPass, "0", "010")
	d := r.call("Agent", "", nil).Deny
	for _, want := range []string{p + ": ", "findings_major", shcmdProgram + " " + round.ConvergeStateVerb + " --series " + r.planning("s7") + "/x-adversarial-",
		shcmdProgram + " " + steer.VerbSessionClearPause} {
		if !strings.Contains(d, want) {
			t.Errorf("no %q in %s", want, d)
		}
	}
	for _, not := range []string{"IS NOT FILLED IN", "after-state", "ADJUDICATE"} {
		if strings.Contains(d, not) {
			t.Errorf("%q in %s", not, d)
		}
	}
	r.pass(1, operOpenPass, "0", "10")
	if a := r.call("Agent", "", nil); a.Deny != "" {
		t.Errorf("repaired: %s", a.Deny)
	}
}

// The operator's words behind a resolution record are looked for in the session's own transcript and beside it.
func TestOperConvergeTranscript(t *testing.T) {
	r := operConvergeRig(t)
	r.pass(1, operOpenPass, "1", "0")
	r.pass(2, "DIVERGENT_HARD_BLOCK", "2", "0")
	block := "ADVERSARIAL_" + "RESOLUTION"
	operAckPut(t, r.planning("s7", "x-resolution-p2.md"), "<!-- "+block+" v1\nresolves: x-adversarial-p2.md\nresolution: CHANGE_APPROACH\n"+
		"artifact_sha_before: "+strings.Repeat("2", 64)+"\nartifact_sha_after: "+strings.Repeat("3", 64)+"\nartifact_bytes_before: 900\nartifact_bytes_after: 800\n"+
		"scope_delta: the export path is gone\noperator_authorization: 2026-05-01T02:30:00Z | \"take the second option and cut the export\"\n"+
		"options_presented: 3\nrecommended_option: B\n"+block+"_END -->\n")
	said := func(text string) string {
		return `{"type":"user","timestamp":"2026-05-01T02:30:10Z","message":{"role":"user","content":"` + text + `"}}`
	}
	r.say(operAckTyped, said("OK, take the second option and cut the export."))
	if a := r.call("Agent", "", nil); a.Deny != "" || a.Context != "" || r.log() != "" {
		t.Errorf("said: %+v %s", a, r.log())
	}
	r.say(operAckTyped, said("no idea what you are asking about here"))
	if a := r.call("Agent", "", nil); !strings.Contains(a.Deny, "(DIVERGENT)") {
		t.Errorf("not said: %+v", a)
	}
	// said, and only the session's own transcript can be read for it
	r.say(operAckTyped, said("OK, take the second option and cut the export."))
	ask := operConvergeAsk{Planning: operConvergePlanning(r.w), Transcript: r.transcript}
	if _, res := operConvergeLive(r.w, ask); res.Values[round.ConvValueState] != round.ConvStateResolved || res.Values[round.ConvValueUnverifiable] != "" {
		t.Errorf("the transcript alone: %+v", res)
	}
	r.say(operAckTyped, said("no idea what you are asking about here"))
	// said in another session, whose transcript stands beside this one's
	operAckPut(t, filepath.Join(filepath.Dir(r.transcript), "two.jsonl"), said("OK, take the second option and cut the export.")+"\n")
	if a := r.call("Agent", "", nil); a.Deny != "" {
		t.Errorf("said elsewhere: %s", a.Deny)
	}
}

// A stop found with something unread says so ahead of its remedy, in each of the three refusals; any other says
// nothing of it.
func TestOperConvergeUnread(t *testing.T) {
	const why = "/s7/x-resolution-p2.md cannot be read"
	for _, c := range []struct{ state, outcome, unjudged, remedy string }{
		{round.ConvStateDivergent, "", "READ\tunreadable", "ANOTHER PASS IS NOT"},
		{round.ConvStateUnfilled, "", "CAP\tera\nREAD\tunreadable", "the fix"},
		{round.ConvStateUnfilled, round.ConvOutcomeUnadjudicable, "READ\tunreadable", "the fix"},
		{round.ConvStateDivergent, "", "ATTESTATION\tunreadable", ""},
		{round.ConvStateUnfilled, "", "", ""},
	} {
		got := operConvergeOf("/s7/x-adversarial-", base.Result{Exit: 1, Findings: []base.Finding{{Text: why + "."}}, Values: map[string]string{
			round.ConvValueState: c.state, round.ConvValueOutcome: c.outcome, round.ConvValueUnjudged: c.unjudged, round.ConvValueFix: "the fix"}})
		v := operAckVerdict{}
		operAckRule8(operAckFacts{Tool: "Agent", Converge: got}, &v)
		said := strings.Index(v.Deny, "WITH SOMETHING UNREAD: "+why+". ")
		if (said >= 0) != (c.remedy != "") || said > strings.Index(v.Deny, c.remedy) && c.remedy != "" || strings.ContainsAny(v.Deny, "~{") {
			t.Errorf("%+v: %s", c, v.Deny)
		}
		if row := strings.Join(v.Logs[0].Body, "\n"); strings.Contains(row, "found with something unread: "+why) != (c.remedy != "") {
			t.Errorf("%+v: %s", c, row)
		}
	}
}

// The reason is the line ahead of the rule's second judgement, whatever notes stand before it, and the rule prints
// that line.
func TestOperConvergeWhy(t *testing.T) {
	again := "round converge-state: " + operConvergeAgain + ", with"
	for said, want := range map[string]string{"": "", "why\n": "why", "why\nmore\n": "why", "note\nwhy\n" + again + "\nlast\n" + again + "\n": "why", again + "\nx": again} {
		if got := operConvergeWhy(said); got != want {
			t.Errorf("%q: %q, want %q", said, got, want)
		}
	}
	r := operConvergeRig(t)
	r.pass(1, "DIVERGENT_HARD_BLOCK", "2", "0")
	r.c.SetEnv(round.ConvReleaseCeilingEnv, "many")
	round.ConvHookState(r.w, []string{"--series", r.planning("s7", "x-adversarial-")})
	if lines := strings.Split(r.c.Stderr(), "\n"); len(lines) < 2 || !strings.Contains(lines[0], round.ConvReleaseCeilingEnv) || !strings.Contains(lines[1], operConvergeAgain) {
		t.Errorf("%q", lines)
	}
}

// Every state word of the rule is listed here as a stop or as a go-on, and as the rule itself has it.
func TestOperConvergeStates(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), filepath.Join("..", "round", "conv_words.go"), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var words []string
	ast.Inspect(file, func(n ast.Node) bool {
		v, ok := n.(*ast.ValueSpec)
		if !ok || !strings.HasPrefix(v.Names[0].Name, "ConvState") {
			return true
		}
		word, err := strconv.Unquote(v.Values[0].(*ast.BasicLit).Value)
		if err != nil {
			t.Fatal(err)
		}
		words = append(words, word)
		return true
	})
	if len(words) != len(operConvergeStops)+len(operConvergeGoes) || len(operConvergeStops) != len(round.ConvStopStates()) {
		t.Errorf("%d words, %d stops, %d go-ons", len(words), len(operConvergeStops), len(operConvergeGoes))
	}
	for _, word := range words {
		if _, stop := operConvergeStops[word]; stop == operConvergeGoes[word] || stop != round.ConvStateIsStop(word) || operConvergeStands(word) != stop {
			t.Errorf("%s: stop %v, go-on %v", word, stop, operConvergeGoes[word])
		}
	}
}

// The commands the refusals name are verbs of the program.
func TestOperAckNamesVerbs(t *testing.T) {
	for _, verb := range []string{round.ConvergeStateVerb, state.SessionResumeRangesVerb, steer.VerbSessionClearPause} {
		if !slices.Contains(base.Names(), verb) {
			t.Errorf("no verb %q", verb)
		}
	}
}

// The rule gets the time that is left. With none it is not asked. Commands cut off by it make no go-on: the answer is
// a stop that is said to rest on them, or none. That is so where the cap binds and where it does not, the series
// having opened before the rulebook held it.
func TestOperConvergeDeadline(t *testing.T) {
	t.Run("capped", func(t *testing.T) { operConvergeDeadline(t, operConvergeCapped(t), round.ConvStateCapped) })
	t.Run("not capped", func(t *testing.T) {
		r := operConvergeToChange(t, basetest.OnlyThisTest)
		if err := operRulebook(r.w, "02:30:00"); err != nil {
			t.Fatal(err)
		}
		operConvergeDeadline(t, r, round.ConvStateContinue)
	})
}

func operConvergeDeadline(t *testing.T, r *operAckRig, inTime string) {
	for n, major := range []string{"9", "6", "3"} {
		r.pass(n+1, operOpenPass, "0", major)
	}
	ask := operConvergeAsk{Planning: operConvergePlanning(r.w), Deadline: basetest.Start}
	w := r.w
	w.FS = nil // nothing is read
	if series, res := operConvergeLive(w, ask); series != "" || res.Exit != 2 || !strings.Contains(res.Findings[0].Text, "no time was left") {
		t.Errorf("%q %+v", series, res)
	}
	ask.Deadline = basetest.Start.Add(3 * time.Second)
	// run judges the series with git answering through do, and gives how many commands were started.
	run := func(do func(n int, c base.Cmd) base.Out) (runs int, res base.Result) {
		w := r.w
		w.Run = func(c base.Cmd) base.Out {
			runs++
			if c.Timeout <= 0 || c.Timeout > 3*time.Second {
				t.Errorf("%v gets %v", c.Argv, c.Timeout)
			}
			return do(runs, c)
		}
		_, res = operConvergeLive(w, ask)
		return runs, res
	}
	all, res := run(func(_ int, c base.Cmd) base.Out { return r.w.Run(c) })
	if all == 0 || res.Values[round.ConvValueState] != inTime || operConvergeUnread(res) {
		t.Errorf("in time: %d commands, %+v", all, res)
	}
	for at := 1; at <= all; at++ {
		for _, c := range []struct {
			on   bool // so is every later command, the second look's included
			stop bool
		}{{false, inTime == round.ConvStateCapped}, {true, true}} {
			_, res := run(func(n int, cmd base.Cmd) base.Out {
				if n == at || c.on && n > at {
					return base.Out{Exit: -1, Err: base.ErrTimeout}
				}
				return r.w.Run(cmd)
			})
			capped := res.Exit == 1 && res.Values[round.ConvValueState] == round.ConvStateCapped && operConvergeUnread(res)
			if len(res.Findings) != 1 || !strings.HasPrefix(res.Findings[0].Text, operConvergeCutText) || strings.HasSuffix(res.Findings[0].Text, "; ") || capped != c.stop || !capped && res.Exit != 2 {
				t.Errorf("command %d cut off (and all after it: %v): %+v", at, c.on, res)
			}
		}
	}
	// the clock runs out while the first command works: no other one is started
	runs, res := run(func(_ int, c base.Cmd) base.Out {
		r.c.Advance(3 * time.Second)
		return r.w.Run(c)
	})
	if runs != 1 || !strings.HasPrefix(res.Findings[0].Text, operConvergeCutText) || operConvergeGoes[res.Values[round.ConvValueState]] {
		t.Errorf("%d commands after the time ran out: %+v", runs, res)
	}
}

// Behind a command that was cut off a stop stands, and a go-on is none.
func TestOperConvergeCut(t *testing.T) {
	for word, stands := range map[string]bool{round.ConvStateStalled: true, "PARKED": true, round.ConvStateContinue: false, round.ConvStateResolved: false, "": false} {
		res := operConvergeCut(base.Result{Exit: 1, Values: map[string]string{round.ConvValueState: word}})
		if (res.Values[round.ConvValueState] == word && res.Exit == 1) != stands || !stands && (res.Exit != 2 || len(res.Findings) != 1) {
			t.Errorf("%q: %+v", word, res)
		}
	}
}

// Every name the rule's answer brings along is printed quoted when it holds a line end.
func TestOperConvergeNames(t *testing.T) {
	const odd, shown = "/s7/a\n## b", `"/s7/a\n## b"`
	got := operConvergeOf(odd, base.Result{Exit: 1, Values: map[string]string{round.ConvValueFix: odd, round.ConvValuePass: "/s7/" + "a\n## b"},
		Findings: []base.Finding{{Path: odd, Text: "text"}}})
	want := operConvergeSeen{Series: shown, Fix: shown, Pass: `"a\n## b"`, Why: shown + ": text", Exit: 1}
	if got != want {
		t.Errorf("%+v, want %+v", got, want)
	}
	res := operConvergeNoSeries(round.ConvLive{Scope: round.ConvLiveScopeMisdeclared, Dir: odd})
	if len(res.Findings) != 1 || !strings.HasPrefix(res.Findings[0].Text, shown+" is not there") {
		t.Errorf("%+v", res)
	}
	v := operAckVerdict{}
	operAckRule8(operAckFacts{Converge: operConvergeSeen{State: "X\n## Y", Pass: "p"}}, &v)
	if all := v.Deny + strings.Join(v.Logs[0].Body, "|"); strings.Contains(all, "X\n## Y") || strings.Count(all, `"X\n## Y"`) < 2 {
		t.Errorf("%s", all)
	}
}

// A row that cannot be written under a directory whose name holds a line end is told on one line.
func TestOperAckRowNotWritten(t *testing.T) {
	r := newOperAckRig(t, operAckTyped)
	w := r.w
	w.Root = filepath.Join(w.Root, "a\nb")
	if err := os.MkdirAll(record.HandoffLogPath(w), 0o755); err != nil {
		t.Fatal(err)
	}
	operAckLogs(w, Payload{SessionID: "s"}, []operAckLog{{Kind: "X"}})
	if got := r.c.Stderr(); strings.Count(got, "\n") != 1 || !strings.Contains(got, "X row is not written") {
		t.Errorf("%q", got)
	}
}

// A transcript named without a directory stands in the working directory.
func TestOperConvergeAskDir(t *testing.T) {
	r := newOperAckRig(t, operAckTyped)
	var ask operConvergeAsk
	was := operConverge
	t.Cleanup(func() { operConverge = was })
	operConverge = func(_ base.World, a operConvergeAsk) (string, base.Result) { ask = a; return "", base.Result{} }
	operConvergeRun(r.w, Payload{TranscriptPath: "one.jsonl"}, operSessionSeen{Read: true})
	if ask.Transcript != "one.jsonl" || ask.TranscriptDir != "." {
		t.Errorf("%+v", ask)
	}
}
