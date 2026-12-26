package record

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// pendingState puts every input of the pending question in the tree and returns their paths. What arms the
// handoff is the log's request, the last thing asked: the snapshot's record is one the stamp carries.
func pendingState(t *testing.T) (base.World, []string) {
	t.Helper()
	w, _ := basetest.World(t)
	schema, ok := OursPath(w, handoffRoutingDist)
	if !ok {
		t.Fatal("no place for the declaration")
	}
	record := "## HANDOFF" + " POINT one"
	put := func(p, text string) string {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	return w, []string{
		put(HandoffPauseFlagPath(w), ""),
		put(InflightSnapshotPath(w), record+"\n"),
		put(HandoffStampPath(w), "completed_at: 2030-01-02T03:00:00Z\nsession: s1\n"+record+"\n"),
		put(HandoffLogPath(w), "## 2030-01-02T04:00:00Z -- USER_PAUSE\n- Session: s1\n- Channel: UserPromptSubmit (typed message)\n- Prompt (first 120 chars): handoff\n"),
		put(schema, `{"handoff_intent_pattern":"handoff","handoff_mention_exclusion_pattern":"resume prompt"}`),
		HandoffEntryMarkerPath(w), // not there: with it, nothing else would decide
	}
}

// Every question the pending answer asks is made to fail in turn. Each time an error names the input, and no
// failure turns an answer into "pending" that was not.
func TestHandoffPendingSaysWhatItCouldNotRead(t *testing.T) {
	w, inputs := pendingState(t)
	w1, plain := askedOf(w, "", 0)
	if pending, key, err := HandoffPending(w1, "s1"); !pending || key != HandoffKeyLogRequest || err != nil {
		t.Fatalf("with nothing failed: %v %q %v", pending, key, err)
	}
	nth, failed := map[string]int{}, map[string]bool{}
	for _, q := range plain.asked {
		nth[q]++
		w2, _ := askedOf(w, q, nth[q])
		_, path, _ := strings.Cut(q, " ")
		_, _, err := HandoffPending(w2, "s1")
		if err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("%q failed from asking %d on: error %v", q, nth[q], err)
		}
		failed[path] = true
	}
	for _, p := range inputs {
		if !failed[p] {
			t.Errorf("%s was never asked for", p)
		}
	}
	// The same project with no request: an input that cannot be read arms nothing.
	if err := os.WriteFile(HandoffLogPath(w), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, q := range plain.asked {
		w2, _ := askedOf(w, q, 1)
		if pending, key, err := HandoffPending(w2, "s1"); pending && key != HandoffKeySnapshot || err == nil {
			t.Errorf("no request, %q failed: %v %q %v", q, pending, key, err)
		}
	}
}

// Nothing at an input's path is no error; a directory there is one, and is no pause, marker or stamp.
func TestHandoffPendingNothingThereIsNoError(t *testing.T) {
	w, inputs := pendingState(t)
	for i := len(inputs) - 1; i >= 0; i-- {
		p := inputs[i]
		os.RemoveAll(p)
		if _, _, err := HandoffPending(w, "s1"); err != nil {
			t.Errorf("nothing at %s: %v", p, err)
		}
		if i == 0 {
			if up, err := HandoffPaused(w); up || err != nil {
				t.Errorf("no flag: paused %v, %v", up, err)
			}
		}
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if pending, key, err := HandoffPending(w, "s1"); pending && key == HandoffKeyEntryMarker || err == nil {
			t.Errorf("a directory at %s: %v %q %v", p, pending, key, err)
		}
		if i == 0 {
			if up, err := HandoffPaused(w); up || err == nil {
				t.Errorf("a directory at the flag's path: paused %v, %v", up, err)
			}
			continue
		}
		os.RemoveAll(p)
	}
	// A link to a file is the file.
	flag := HandoffPauseFlagPath(w)
	os.RemoveAll(flag)
	os.WriteFile(flag+".real", nil, 0o644)
	if err := os.Symlink(flag+".real", flag); err != nil {
		t.Fatal(err)
	}
	if up, err := HandoffPaused(w); !up || err != nil {
		t.Errorf("a link to the flag: paused %v, %v", up, err)
	}
}
