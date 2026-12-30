package hooks

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

// tRecKinds is the longest block of each kind: every part that can stand in it does.
func tRecKinds(l base.Layout) map[string]lifeRecoverFacts {
	in := func(p string) string { s, _ := base.InLayout(l, p); return s }
	f := lifeRecoverFacts{
		Program: in("core/scripts/go/" + shcmdEntry), Snapshot: record.OutputName + "/" + record.SnapshotName,
		Digest: in(lifeRecoverSkillDir + "postcompact-digest.md"), Skill: in(lifeRecoverSkillDir + "SKILL.md"),
		Step: lifeRecoverStep{File: in(lifeRecoverSkillDir + "steps/deep-codebase-analysis.md"), Resolved: true},
		Gate: lifeRecoverGate{Nonce: "implementation-20300102T030405Z"},
		Timed: []string{"- DP-1234-12 proceeds at 2030-01-01T00:00:00Z -- DUE NOW",
			"- DP-1234-13 proceeds at 2030-01-01T00:00:00Z -- DUE NOW"},
		TimedFiles: []string{"docs/escalations/pending.md", "docs/escalations/pending-archive.md"},
		Sidecar:    record.OutputName + "/" + lifeSidecarName,
		Position:   strings.TrimSuffix(strings.Repeat("- key: some value of a line\n", 42), "\n"),
	}
	ranges, twice, none, unarmed, left := f, f, f, f, f
	ranges.Step.Ranges, ranges.Step.Section = "1-1234 2345-3456", "a-long-section"
	name := strings.Repeat("n", 60)
	twice.Step = lifeRecoverStep{Ambiguous: true, Names: []string{name, name, name, name}}
	none.Step = lifeRecoverStep{}
	unarmed.Unarmed = "its marker could not be written"
	left.Gate.LeftTo = "carry-over-evaluation"
	return map[string]lifeRecoverFacts{"whole": f, "ranges": ranges, "several": twice, "none": none, "unarmed": unarmed, "left": left}
}

const tRecNonce = "0123456789abcdef"

// Every kind of block holds all its instructions, and with every part but the excerpt it fits beside the
// longest block of rules-floor.
func TestLifeRecoverKinds(t *testing.T) {
	head := record.ProvenanceMarker(lifeRecoverName, evStart, tRecNonce) + "\n"
	room := lifeRecoverRoom(FrameContextCap, FrameContextCap)
	always := []string{
		"The summary above is lossy and is NOT the authoritative pipeline state", "**Your FIRST tool call MUST be `Read ", "chunks of at most 16 KB, never `ctx_*`",
		"Do NOT re-Read completed step files", "Rule 21 makes this Read the first call after any READ AND FOLLOW", "Rule 23(a)", "RECOVERY-SKIP: <file> -- <why it was not readable>", "The MUSTs still bind", "are not reasons",
		"postcompact-digest.md` in full", "Before acting on a rule you meet there, `Read ", "Do not reconstruct a rule", "do not ask the operator to re-invoke",
		"emit a verification turn naming: the current step file, the last gate passed with its timestamp, any in-flight sub-step", "`held:`",
		"current git branch and last commit", "in the same response", "Do not pause for user confirmation", "route.md Step 0 path 2",
		"do NOT re-dispatch on that basis", "`TaskOutput(<agent name>)`", "**Status `stopped`** -> SKIP", "Take this arm FIRST", "**`dispatched-at` is `-`** -> DELIVERED if finished by this dispatch; else absent, no `--since`.", "NEWER than the row's `dispatched-at`",
		"strike the row", "PREDATES `dispatched-at`", "Treat it as absent and re-arm, as below.", "ARMING A FRESH beat", round.WaitVerb, "`run_in_background: true`", "BEFORE you end your turn", "`--since <dispatched-at>`",
		"no live beat armed", "ONLY on Rule 20 non-delivery", "`max_wait_beats`", "`LIVE DISPATCH`", "`STOPPED DISPATCH`", "`TEAMMATE STALLED`",
		"retro finding", "treat it as empty", "snapshot update --section-add \"In-Flight Teammates\"", "snapshot update --set <key> none \"Context Reminders\"",
		"Before the next gate", "context_reminders_sent", "last_yellow_fire_tokens", "last_red_fire_tokens", "last_yellow_fire_turns", "last_red_fire_turns",
		"exactly ONE `ctx_search`", "rejected approaches this sprint", "constraints the user set", "errors already encountered", "sort: \"timeline\"",
		"NOT a standing order", "most recent message wins", "route it through `ctx_execute` with `file` set, or to a subagent", "only to Edit it",
		"Read it before any round look-up", "Open timed decisions (rule-11.md",
	}
	own := map[string][]string{
		"whole":   {"**Your SECOND tool call MUST be `Read ", "refuses any other call", "RESUME it", "Keep recording at this nonce", "record gate-slice --type <gate type> --done"},
		"ranges":  {" offset=1 limit=1234`, then lines 2345-3456 (section `a-long-section`)", "only those two ranges"},
		"several": {"refuses to pick one", "say WHICH and WHY", "your SECOND tool call MUST be `Read <that path>` in full", "ONE live position bullet", "`(prior)`", "do not report it as", "CANNOT ARM"},
		"none":    {"Take the step file's path from the Pipeline Position section", "say so in your verification turn", "CANNOT ARM"},
		"unarmed": {"NOT armed", "Your honesty alone"},
		"left":    {"do not resume it", "record checkpoint put --nonce implementation-20300102T030405Z <id> <verdict>"},
	}
	for _, layout := range []base.Layout{base.Distribution, base.Installed} {
		for name, f := range tRecKinds(layout) {
			text := lifeRecoverFit(f, head, room)
			if n := lifeRecoverLen(text); n > room {
				t.Errorf("%s: %d characters, room %d", name, n, room)
			}
			tRecWant(t, name, text, append(append([]string{}, always...), own[name]...)...)
			tRecNot(t, name, text, shcmdExt)
			// The first arm that fits is taken: a stopped row before the one with no time, and that one before the arms by time.
			stopped, untimed, newer := strings.Index(text, "**Status `stopped`**"), strings.Index(text, "**`dispatched-at` is `-`**"), strings.Index(text, "NEWER than the row's")
			if stopped >= untimed || untimed >= newer {
				t.Errorf("%s: the arms stand at %d, %d and %d", name, stopped, untimed, newer)
			}
			bare := f
			bare.Gate, bare.Timed, bare.Sidecar, bare.Position = lifeRecoverGate{}, nil, "", ""
			if n := lifeRecoverLen(lifeRecoverText(bare, lifeRecoverParts{})); n > 6000 {
				t.Errorf("%s: the fixed text is %d characters", name, n)
			} else {
				t.Logf("%s: fixed text %d, whole block %d of %d", name, n, lifeRecoverLen(text), room)
			}
		}
	}
}

// Each part gives way at one character over the room and not before, in the order excerpt, list, sidecar; the
// room counts the marker line, the join and the block of rules-floor, and stays one character under the limit.
func TestLifeRecoverTrim(t *testing.T) {
	if got := lifeRecoverRoom(10000, 10000); got != 10000-1-2-lifeFloorRoom {
		t.Fatalf("room %d", got)
	}
	if lifeRecoverRoom(9000, 10000) != 9000-1-2-lifeFloorRoom || lifeRecoverRoom(10000, 8000) != 8000-1-2-lifeFloorRoom {
		t.Error("the room is not taken from the lower of the two limits")
	}
	head := record.ProvenanceMarker(lifeRecoverName, evStart, tRecNonce) + "\n"
	f := tRecKinds(base.Installed)["ranges"]
	const list, count, sidecar, excerpt = "- DP-1234-12", "2 open timed decisions", "Read it before any round look-up", "(excerpt -- "
	size := func(p lifeRecoverParts) int { return lifeRecoverLen(head + lifeRecoverText(f, p)) }
	for _, c := range []struct {
		name      string
		room      int
		want, not []string
		exact     bool
	}{
		{"all of it", size(lifeRecoverParts{true, true, f.Position}), []string{list, sidecar, f.Position}, []string{count}, true},
		{"one short", size(lifeRecoverParts{true, true, f.Position}) - 1, []string{list, sidecar, excerpt, f.Position[:1000]}, []string{f.Position, count}, true},
		{"the shortest excerpt", size(lifeRecoverParts{true, true, f.Position[:200]}), []string{list, sidecar, f.Position[:200]}, []string{f.Position[:201]}, true},
		{"no excerpt that short", size(lifeRecoverParts{true, true, f.Position[:200]}) - 1, []string{list, sidecar}, []string{excerpt}, false},
		{"no excerpt", size(lifeRecoverParts{true, true, ""}), []string{list, sidecar}, []string{excerpt, count}, true},
		{"the list to its count", size(lifeRecoverParts{true, true, ""}) - 1, []string{count, sidecar}, []string{list, excerpt}, false},
		{"the count and the sidecar", size(lifeRecoverParts{false, true, ""}), []string{count, sidecar}, []string{list}, true},
		{"no sidecar", size(lifeRecoverParts{false, true, ""}) - 1, []string{count}, []string{list, sidecar}, false},
		{"no room at all", 0, []string{count, "FIRST tool call", "SECOND tool call", "RESUME it", "Rule 23"}, []string{sidecar, excerpt}, false},
	} {
		text := lifeRecoverFit(f, head, c.room)
		tRecWant(t, c.name, text, c.want...)
		tRecNot(t, c.name, text, c.not...)
		if n := lifeRecoverLen(text); c.room > 0 && n > c.room || c.exact && n != c.room {
			t.Errorf("%s: %d characters in a room of %d", c.name, n, c.room)
		}
	}
}

// tRecFrame runs the hook program with the two rows of a compaction's start and returns the joined context.
func tRecFrame(t *testing.T, x *tRec, recover, floor func(w base.World, p Payload) Answer) (context, message string) {
	t.Helper()
	frameNoneAttached(t)
	frameSet(t, "recover", evStart, 1, recover)
	frameSet(t, "rules-floor", evStart, 1, floor)
	stop := make(chan struct{})
	defer close(stop)
	w := x.w
	w.Sleep = func(time.Duration) { <-stop }
	before := len(x.c.Stdout())
	x.c.SetStdin([]byte(`{"hook_event_name":"SessionStart","source":"compact","session_id":"s-1"}`))
	if exit := frameMain(w, []string{evStart}); exit != 0 {
		t.Fatalf("exit %d: %s", exit, x.c.Stderr())
	}
	o := frameOne(t, x.c.Stdout()[before:])
	return frameStr(frameSpecOf(o), "additionalContext"), frameStr(o, "systemMessage")
}

// tRecFloorWorld is a project whose rules-floor block is exactly lifeFloorRoom characters: the floor is not
// met and the rule files' names fill the room.
func tRecFloorWorld(t *testing.T, opts ...basetest.Option) *tRec {
	t.Helper()
	x := tRecNew(t, opts...)
	x.c.SetEnv("AI_AGENT", "claude-code_1-0-0_agent")
	head := record.ProvenanceMarker(lifeFloorName, evStart, tRecNonce) + "\n"
	contract := lifeContract(lifeRecoverFromRoot(x.w, record.ProvenancePath(x.w)))
	size := func(files []string) int {
		return lifeRecoverLen(head + lifeFloorBody(contract, "1.0.0", files, false, 1<<20))
	}
	name := func(i, n int) string { return fmt.Sprintf("ai-dlc-%02d%s.md", i, strings.Repeat("r", n)) }
	files := []string{name(0, 0)}
	for i := 1; lifeFloorRoom-size(files) > 120; i++ {
		files = append(files, name(i, 60))
	}
	files[0] = name(0, lifeFloorRoom-size(files))
	if got := size(files); got != lifeFloorRoom {
		t.Fatalf("the floor block is %d characters", got)
	}
	for _, f := range files {
		x.put(lifeFloorRules+"/"+f, "r\n")
	}
	return x
}

func tRecContracts(t *testing.T, name, context string) {
	t.Helper()
	if n := strings.Count(context, "AI/DLC PROVENANCE CONTRACT"); n != 1 {
		t.Errorf("%s: %d contracts", name, n)
	}
}

// The two blocks of one start arrive whole together: with every part present the join is one
// character under the harness's limit, and what would bring it to the limit is trimmed first.
func TestLifeRecoverJoined(t *testing.T) {
	tRecRanges(t, func(string, []byte) (string, error) { return "1-1234 2345-3456", nil })
	x := tRecFloorWorld(t, basetest.Installed())
	x.step("deep-codebase-analysis.md", "x\n")
	x.snapshot("- current_step_file: deep-codebase-analysis.md\n- sub_step: deep-codebase-analysis.md#a-long-section\n" + strings.Repeat("- key: some value of a line\n", 60))
	x.state(lifeSidecarName, "s\n")
	entry := func(id string) string {
		return tRecEntry("##", id, "DECIDED_AUTONOMOUSLY", "recommendation", "**Proceeds at:** 2030-01-01T00:00:00Z")
	}
	x.put(record.DecPendingPaths(x.w)[0], entry("DP-1234-12"))
	x.put(record.DecPendingPaths(x.w)[1], entry("DP-1234-13"))
	if err := record.CheckpointOpenGate(x.w, "implementation-20300102T030405Z"); err != nil {
		t.Fatal(err)
	}
	x.c.SetEnv(lifeRecoverPositionEnv, "9000")
	context, message := tRecFrame(t, x, lifeRecoverRow, lifeFloorRow)
	if n := lifeRecoverLen(context); n != FrameContextCap-1 || message != "" {
		t.Errorf("%d characters joined, message %q", n, message)
	}
	tRecContracts(t, "worst case", context)
	tRecWant(t, "worst case", context, "DP-1234-12", "DP-1234-13", "RESUME it", "2345-3456", "Read it before any round look-up", "(excerpt -- ", "RULES FLOOR NOT MET")
	if m := x.marker(); m.Degraded != "no" || m.InjectedBytes != fmt.Sprint(FrameContextCap-1-2-lifeFloorRoom) {
		t.Errorf("marker %+v", m)
	}
	// Both markers carry the one nonce the store holds for this start.
	nonce, _ := record.ProvenanceNonce(x.w)
	if strings.Count(context, "nonce="+nonce+" ") != 2 {
		t.Error("the two blocks do not carry the store's nonce")
	}

	// Two characters more in recover's block pass the limit, and the frame says so. This is what the trim prevents.
	_, floor, _ := strings.Cut(context[1:], "\n\n[")
	over, message := tRecFrame(t, x, func(w base.World, p Payload) Answer {
		a := lifeRecoverRow(w, p)
		a.Context += "xx"
		return a
	}, func(base.World, Payload) Answer { return Answer{Context: "[" + floor} })
	tRecContracts(t, "one over", over)
	if n := lifeRecoverLen(over); n != FrameContextCap+1 || !strings.Contains(message, "10001 characters") {
		t.Errorf("%d characters joined, message %q", n, message)
	}

	// With no excerpt to give: under the limit the list stays, and at the limit it gives way to its count. The
	// step file's path is stretched past what a real one can have, until the block with its list has the size.
	head := record.ProvenanceMarker(lifeRecoverName, evStart, tRecNonce) + "\n"
	for _, c := range []struct {
		name string
		size int
		list bool
	}{{"9,999", FrameContextCap - 1, true}, {"10,000", FrameContextCap, false}} {
		f := tRecKinds(base.Installed)["ranges"]
		f.Position = ""
		bare := lifeRecoverLen(head + lifeRecoverText(f, lifeRecoverParts{List: true, Sidecar: true}))
		f.Step.File += strings.Repeat("p", c.size-2-lifeFloorRoom-bare)
		context, message := tRecFrame(t, x, func(w base.World, p Payload) Answer {
			return Answer{Context: lifeRecoverFit(f, lifeStartWrap(w, p, lifeRecoverName, ""), lifeRecoverRoom(p.ContextLeft, FrameContextCap))}
		}, lifeFloorRow)
		tRecContracts(t, c.name, context)
		n := lifeRecoverLen(context)
		if n >= FrameContextCap || (n == FrameContextCap-1) != c.list || strings.Contains(context, "- DP-1234-12") != c.list ||
			strings.Contains(context, "2 open timed decisions") == c.list || message != "" {
			t.Errorf("%s: %d characters, message %q", c.name, n, message)
		}
	}
}

// A block that reaches a lowered limit is marked: at the limit the harness already puts a file path in its place.
func TestLifeRecoverDegraded(t *testing.T) {
	x := tRecNew(t)
	x.snapshot("- current_step_file: a.md\n")
	n := lifeRecoverLen(lifeRecoverRow(x.w, x.payload()).Context)
	x.c.SetEnv(lifeRecoverPositionEnv, "0")
	n = lifeRecoverLen(lifeRecoverRow(x.w, x.payload()).Context)
	for limit, want := range map[int]string{n + 1: "no", n: "yes", n - 1: "yes"} {
		x.c.SetEnv(lifeRecoverLimitEnv, fmt.Sprint(limit))
		a := lifeRecoverRow(x.w, x.payload())
		m := x.marker()
		if m.Degraded != want || m.ContextLimit != fmt.Sprint(limit) || m.InjectedBytes != fmt.Sprint(lifeRecoverLen(a.Context)) {
			t.Errorf("limit %d: %+v", limit, m)
		}
		tRecWant(t, "lowered", a.Context, "FIRST tool call", "SECOND tool call")
	}
}

// The recorded payload of a compaction reaches both rows through the program.
func TestLifeRecoverRecordedPayload(t *testing.T) {
	raw, err := os.ReadFile("testdata/payloads/SessionStart-compact.json")
	if err != nil {
		t.Fatal(err)
	}
	p, err := frameParse(raw)
	if err != nil || p.Source != "compact" || !json.Valid(p.Raw) {
		t.Fatalf("%+v, %v", p, err)
	}
	x := tRecNew(t)
	x.snapshot("- current_step_file: a.md\n")
	p.ContextLeft = FrameContextCap
	if a := lifeRecoverRow(x.w, p); a.Context == "" || x.marker().SessionID != p.SessionID {
		t.Error("no block for the recorded payload")
	}
}
