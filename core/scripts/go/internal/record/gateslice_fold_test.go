package record

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// Two anchors under one heading leave the first with no line of its own. Planned, it would be listed and
// never read: refused. Once that check is done, the plan is given.
func TestGatesliceEmptySpan(t *testing.T) {
	text := gatesliceGate(gatesliceTestRows, "1", "2", "9")
	text = strings.Replace(text, gatesliceMark("2")+"\n", gatesliceMark("7")+"\n"+gatesliceMark("2")+"\n", 1)
	_, err := gateslicePlan("s/steps/g.md", text, "planning", nil, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "no lines of its own in s/steps/g.md: 7\n") {
		t.Errorf("planned with an empty span: %v", err)
	}
	p, err := gateslicePlan("s/steps/g.md", text, "planning", []string{"7"}, nil, nil)
	if err != nil || strings.Join(p.Planned, " ") != "1 2" {
		t.Errorf("with that check done: %v %v", p.Planned, err)
	}
	// the near miss: every anchor under its own heading
	if _, err := gateslicePlan("s/steps/g.md", gatesliceGate(gatesliceTestRows, "1", "2", "7"), "planning", nil, nil, nil); err != nil {
		t.Errorf("a whole file: %v", err)
	}
}

// Two meta files that name one dispatch: a dispatch nested under EITHER agent counts.
func TestInflightLiveTwoMetasOneDispatch(t *testing.T) {
	for _, parent := range []string{"A1", "A1b"} {
		w, _ := basetest.World(t)
		transcript := w.Root + "/s1.jsonl"
		transcriptWrite(t, transcript, transcriptAgent("d1")+"\n")
		for agent, id := range map[string]string{"A1": "d1", "A1b": "d1", "M1": "m1"} {
			transcriptWrite(t, TranscriptSubagentMetaPath(transcript, agent), `{"toolUseId":"`+id+`"}`)
		}
		for _, r := range []SpawnRow{{ToolUseID: "d1"}, {ToolUseID: "m1", ParentAgentID: parent}} {
			r.Role = "dev"
			if err := SpawnAppend(w, r); err != nil {
				t.Fatal(err)
			}
		}
		got, err := InflightLive(w, transcript)
		if err != nil || got.Answer != InflightLiveKnown || strings.Join(got.IDs, " ") != "d1 m1" {
			t.Errorf("nested under %s: %+v %v", parent, got, err)
		}
	}
}

// No session is no one's rows.
func TestHandoffLogPauseProseNoSession(t *testing.T) {
	log := "## 2030-01-02T03:00:01Z -- USER_PAUSE\n- Session: s1\n- Prompt (first 120 chars): text\n"
	if got := HandoffLogPauseProse([]byte(log), "", ""); got != nil {
		t.Errorf("with no session: %q", got)
	}
	if got := HandoffLogPauseProse([]byte(log), "s1", ""); len(got) != 1 {
		t.Errorf("control: %q", got)
	}
}
