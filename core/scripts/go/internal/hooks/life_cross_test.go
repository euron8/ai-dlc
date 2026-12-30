package hooks

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// One compaction through the checks that share its files: each reads what the one before it wrote, and no test
// writes a file for another.
func TestLifeCompactionThrough(t *testing.T) {
	for _, layout := range [][]basetest.Option{nil, {basetest.Installed()}} {
		for _, step := range []string{"story-dev", "handoff"} {
			for _, session := range []string{"s1", "s2"} {
				if session == "s2" && (layout != nil || step != "handoff") {
					continue // another session is told apart by its id alone
				}
				t.Run(fmt.Sprintf("%s/%s/%d", step, session, len(layout)), func(t *testing.T) {
					x := tGateNew(t, layout...)
					x.step = x.steps(step)
					x.put(x.step, tLines(700, 60))
					x.put(x.snap, "# Snapshot\n\n## Pipeline Position\n- current_step_file: "+step+".md\n\n## Recent Activity\n"+tLines(600, 60))
					x.put(record.StatefileSensorPath(x.w), "{}\n")

					before := x.payload(evPreC, "", nil)
					before.Trigger = "auto"
					if a := lifePrecompact(x.w, before); a.Deny != "" || a.Context == "" {
						t.Fatalf("precompact: %+v", a)
					}
					start := x.payload(evStart, "", nil)
					start.Source = "compact"
					block := lifeRecoverRow(x.w, start)
					x.want("the block names the state precompact wrote", strings.Contains(block.Context, "`"+record.OutputName+"/"+lifeSidecarName+"`"))
					x.want("the block names the step", strings.Contains(block.Context, x.step))
					x.want("the sensor's state is gone", !x.has(filepath.Base(record.StatefileSensorPath(x.w))))

					after := x.payload(evPostC, "", nil)
					after.Trigger, after.SessionID = "auto", session
					lifePostRow(x.w, after)
					log, err := record.StatefileCompactionRead(x.w)
					if err != nil || len(log) != 1 {
						t.Fatalf("log %+v, %v", log, err)
					}
					own := map[string]string{"s1": lifePostYes, "s2": lifePostNo}[session]
					if log[0].Recovery != own || (log[0].InjectedBytes == fmt.Sprint(lifeRecoverLen(block.Context))) != (session == "s1") {
						t.Errorf("logged %+v for a block of %d", log[0], lifeRecoverLen(block.Context))
					}

					// The gate holds the session the block went to, and no other.
					call := func(tool string, input any, id string) Payload {
						p := x.payload(evPre, tool, input)
						p.SessionID, p.ToolUseID = session, id
						return p
					}
					if session == "s2" {
						x.want("another session is not held", lifeGateFirst(x.w, call("Bash", tObj{"command": "ls"}, "a")).Deny == "")
						return
					}
					reads := 0
					for ; x.has(filepath.Base(lifeMarkerPath(x.w))); reads++ {
						if reads > 40 {
							t.Fatal("the recovery does not end")
						}
						path, offset, limit := tNamed(t, lifeGateFirst(x.w, call("Bash", tObj{"command": "ls"}, "a")).Deny)
						in := tObj{"file_path": path, "offset": offset, "limit": limit}
						p := call("Read", in, fmt.Sprint("r", reads))
						if a := lifeGateFirst(x.w, p); a.Deny != "" {
							t.Fatalf("the named read is refused: %s", a.Deny)
						}
						q := x.after(in, tPart(offset, limit, 700))
						q.ToolUseID = p.ToolUseID
						lifeEntry(x.w, q)
					}
					x.want("more than one read each", reads > 3)
					x.want("a read the recovery asked for does not start a handoff", !x.entered())
					x.want("the advisor is owed", x.has(lifeOwedName))
					x.want("the next call goes through", lifeGateFirst(x.w, call("Bash", tObj{"command": "ls"}, "b")).Deny == "")

					// The next compaction starts clean.
					lifeRecoverRow(x.w, start)
					x.want("no credit and no debt of the last recovery", x.credits() == 0 && !x.has(lifeOwedName) && !x.has(lifeSatisfiedName))
					x.want("held again", lifeGateFirst(x.w, call("Bash", tObj{"command": "ls"}, "c")).Deny != "")
				})
			}
		}
	}
}

// The slice recover leaves counts for the gate until the snapshot changes.
func TestLifeSliceThrough(t *testing.T) {
	x := tGateNew(t)
	x.put(x.snap, "# Snapshot\n\n## Pipeline Position\n- current_step_file: story-dev.md\n\n## Recent Activity\n"+tLines(900, 60))
	start := x.payload(evStart, "", nil)
	start.Source = "compact"
	lifeRecoverRow(x.w, start)
	if !x.has(lifeSliceName) {
		t.Fatal("recover left no slice")
	}
	x.want("the refusal offers it", strings.Contains(x.ls().Deny, lifeSliceName))
	f, err := os.OpenFile(x.path(x.snap), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("- more\n")
	f.Close()
	x.want("not after the snapshot changed", !strings.Contains(x.ls().Deny, lifeSliceName))
}

// A stopped series: the Stop check raises the pause and holds once, the driver's signal follows the flag, and
// the next stop goes through.
func TestLifeSeriesThrough(t *testing.T) {
	lifeLayouts(t, func(t *testing.T, r *lifeRig) {
		lifeSeriesIs(t, lifeSeries{Exit: 1, State: "DIVERGENT", Pass: "r/pass-3.md", Outcome: "judged", Series: "r"})
		idle, err := record.HandoffDriverPath(r.w, record.HandoffDriverIdle)
		if err != nil {
			t.Fatal(err)
		}
		there := func() bool { return r.read(idle) != "" || lifeRegular(r.w, idle) }
		if lifeDriverSignal(r.w, r.p); there() {
			t.Error("a signal before the pause")
		}
		if a := r.stop(); !strings.Contains(a.Deny, "DIVERGENT") {
			t.Errorf("not held for the series: %+v", a)
		}
		if lifeDriverSignal(r.w, r.p); !there() {
			t.Error("no signal after the pause")
		}
		r.p.StopHookActive = true
		if a := r.stop(); a.Deny != "" {
			t.Errorf("held again: %s", a.Deny)
		}
	})
}

// Under a pause, a read of the handoff step by the lead's own will is what the Stop check takes for a handoff
// under way.
func TestLifeHandoffThrough(t *testing.T) {
	for _, agent := range []string{"", "a"} {
		lifeLayouts(t, func(t *testing.T, r *lifeRig) {
			step, _ := record.OursPath(r.w, "core/skills/ai-dlc/steps/handoff.md")
			r.put(step, "a\n")
			r.pause("")
			lifeEntry(r.w, Payload{Event: evPost, ToolName: "Read", SessionID: r.p.SessionID, AgentID: agent, TranscriptPath: r.p.TranscriptPath,
				Cwd: r.w.Root, ToolInput: []byte(tJSON(tObj{"file_path": step})), ToolResponse: []byte(tJSON(tPart(1, 1, 1))), ContextLeft: FrameContextCap})
			if said := r.stop().Deny; strings.HasPrefix(said, lifeGuardOpens) != (agent == "") {
				t.Errorf("read by agent %q: %q", agent, said)
			}
		})
	}
}

// A gate that a read of another step closed is told by the next recovery and by no later one, with no record
// written by the test.
func TestLifeLeftGateThrough(t *testing.T) {
	for _, layout := range [][]basetest.Option{nil, {basetest.Installed()}} {
		x := tGateNew(t, layout...)
		x.gate(tNonceA, "story-dev", "s1")
		x.put(x.snap, "# Snapshot\n\n## Pipeline Position\n- current_step_file: review.md\n")
		note := x.got("review")
		open, _, left := x.at()
		if open != "" || left != tNonceA || !strings.Contains(note.Context, tNonceA) {
			t.Fatalf("the gate was not left: open %q, left %q, %q", open, left, note.Context)
		}
		start := x.payload(evStart, "", nil)
		start.Source = "compact"
		for i, told := range []bool{true, false} {
			a := lifeRecoverRow(x.w, start)
			if strings.Contains(a.Context, tNonceA) != told || strings.Contains(a.Context, "do not resume it") != told {
				t.Errorf("recovery %d after it: told %v wanted", i+1, told)
			}
		}
	}
}
