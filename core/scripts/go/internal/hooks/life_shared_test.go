package hooks

import (
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

func TestLifeMarkerRoundTrip(t *testing.T) {
	whole := lifeMarker{FiredAt: "2030-01-02T03:04:05Z", InjectedBytes: "812", ContextLimit: "10000", Degraded: "no",
		SnapshotPath: "out/snap.md", StepFile: "steps/a.md", StepResolved: "1", StepRanges: "1-4 9-12", StepRangesID: "90-7", SessionID: "s-1"}
	if got := lifeMarkerParse(lifeMarkerRender(whole)); got != whole {
		t.Errorf("read back as %+v", got)
	}
	bare := whole
	bare.StepRanges, bare.StepRangesID = "", ""
	if text := string(lifeMarkerRender(bare)); strings.Contains(text, "step_ranges") {
		t.Errorf("a marker with no ranges has a range line:\n%s", text)
	}
	// A line end inside a value adds no key, and the first line of a key is the one that counts.
	sly := whole
	sly.StepFile = "x\nsession_id=other"
	if got := lifeMarkerParse(lifeMarkerRender(sly)); got.SessionID != "s-1" {
		t.Errorf("a value's second line was read as a key: %+v", got)
	}
	if got := lifeMarkerParse([]byte("degraded=yes\ndegraded=no\nnot a line\n")); got.Degraded != "yes" || got.SessionID != "" {
		t.Errorf("first line and absent key: %+v", got)
	}
	// Bytes that are no UTF-8 and a NUL stay in the value they stand in.
	if got := lifeMarkerParse([]byte("step_file=a\xff\x00b\nsession_id=s\n")); got.StepFile != "a\xff\x00b" || got.SessionID != "s" {
		t.Errorf("odd bytes: %+v", got)
	}
}

func TestLifeForeign(t *testing.T) {
	for _, c := range []struct {
		owner, session string
		want           bool
	}{{"a", "b", true}, {"a", "a", false}, {"", "b", false}, {"a", "", false}} {
		if got := lifeForeign(lifeMarker{SessionID: c.owner}, c.session); got != c.want {
			t.Errorf("marker of %q, session %q: %v", c.owner, c.session, got)
		}
	}
}

// One SessionStart carries one nonce, and it is a new one: the first row mints, the second reuses.
func TestLifeStartWrapMintsOnce(t *testing.T) {
	w, c := basetest.World(t)
	before, err := record.ProvenanceMint(w)
	if err != nil {
		t.Fatal(err)
	}
	c.Advance(time.Second)
	first := lifeStartWrap(w, Payload{ContextLeft: FrameContextCap}, "ai-dlc-recover", "one")
	now, err := record.ProvenanceNonce(w)
	if err != nil || now == before {
		t.Fatalf("the first row did not mint: %q, %v", now, err)
	}
	second := lifeStartWrap(w, Payload{ContextLeft: FrameContextCap - 1}, "ai-dlc-rules-floor", "two")
	if first != record.ProvenanceMarker("ai-dlc-recover", evStart, now)+"\none" {
		t.Errorf("the first block: %q", first)
	}
	if second != record.ProvenanceMarker("ai-dlc-rules-floor", evStart, now)+"\ntwo" {
		t.Errorf("the second block: %q", second)
	}
}

func TestLifeStateNames(t *testing.T) {
	w, _ := basetest.World(t)
	if _, err := lifeStateNames(w, lifeCreditPrefix); err == nil {
		t.Error("a state directory that is not there gave a list")
	}
	for _, n := range []string{lifeCreditPrefix + ".snap.1.2", lifeCreditPrefix + "s", lifeSatisfiedName} {
		if err := w.FS.Mkdir(record.OutputDir(w), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := w.FS.WriteFile(lifeStatePath(w, n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := lifeStateNames(w, lifeCreditPrefix)
	if err != nil || len(got) != 1 || got[0] != lifeCreditPrefix+".snap.1.2" {
		t.Errorf("the credits: %q, %v", got, err)
	}
}

// lifeUpdaterTranscript is the transcript of a session that runs an update.
func lifeUpdaterTranscript(t *testing.T, w base.World) string {
	path := w.Root + "/t/updater.jsonl"
	lifePut(t, w, path, `{"type":"user","message":{"role":"user","content":"<command-message>`+steer.SkillUpdater+
		`</command-message>\n<command-name>/`+steer.SkillUpdater+`</command-name>"}}`+"\n")
	return path
}

func TestLifeUpdater(t *testing.T) {
	w, _ := basetest.World(t)
	if !lifeUpdater(w, lifeUpdaterTranscript(t, w)) {
		t.Error("an update session is not seen")
	}
	lead := w.Root + "/t/lead.jsonl"
	lifePut(t, w, lead, "{}\n")
	for _, path := range []string{"", lead, w.Root + "/t/none.jsonl", w.Root} {
		if lifeUpdater(w, path) {
			t.Errorf("%q is an update session", path)
		}
	}
}
