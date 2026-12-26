package record_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const handoffSess = "sess-aaaa-1111"

func handoffHP() string { return "HANDOFF" + " " + "POINT" }

// handoffRoutingFile finds the real pause-routing declaration by walking up from the test's directory.
func handoffRoutingFile(t *testing.T) string {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		for _, rel := range []string{"core/schemas/", ".claude/schemas/"} {
			p := filepath.Join(d, rel, "pause-routing.json")
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
		if filepath.Dir(d) == d {
			t.Fatal("pause-routing.json is in neither layout above the test")
		}
		d = filepath.Dir(d)
	}
}

// handoffWorld is a World whose project carries the real pause-routing declaration where its layout keeps it.
func handoffWorld(t *testing.T, opts ...basetest.Option) (base.World, *basetest.Control) {
	t.Helper()
	w, c := basetest.World(t, opts...)
	p, ok := record.OursPath(w, "core/schemas/pause-routing.json")
	if !ok {
		t.Fatal("the layout has no place for the pause-routing declaration")
	}
	data, err := os.ReadFile(handoffRoutingFile(t))
	if err != nil {
		t.Fatal(err)
	}
	handoffPut(t, p, string(data))
	return w, c
}

func handoffPut(t *testing.T, p, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func handoffRow(ts, sess, field, text string) string {
	return "## " + ts + " -- USER_PAUSE\n- Session: " + sess + "\n- Channel: UserPromptSubmit (typed message)\n- " + field + " (first 120 chars): " + text + "\n"
}

// handoffCase is one state of the project. Every case is asked of the Go and, where the old library is in
// the tree, of the old library on the same files.
type handoffCase struct {
	name    string
	noFlag  bool
	marker  bool
	snap    string // "" = no snapshot
	stamp   *string
	stampAt int // seconds the stamp's file is NEWER than the snapshot; negative = older
	log     string
	sess    string
	want    string // the key, "" = not pending
}

func handoffCases() []handoffCase {
	hp := handoffHP()
	s := func(v string) *string { return &v }
	rec := "**" + hp + " (operator-requested).**"
	snap := "# Snapshot\n\n" + rec + "\n\n## Open Items\n"
	plain := "# Snapshot\n\nsee the " + hp + " section below\n"
	done := "completed_at: 2030-01-02T03:00:00Z\nsession: " + handoffSess + "\n" + rec + "\n"
	return []handoffCase{
		{name: "no flag, everything else armed", noFlag: true, marker: true, snap: snap, log: handoffRow("2030-01-02T03:00:01Z", handoffSess, "Prompt", "handoff"), sess: handoffSess},
		{name: "flag only", sess: handoffSess},
		{name: "entry marker", marker: true, sess: handoffSess, want: record.HandoffKeyEntryMarker},
		{name: "entry marker with no session", marker: true, want: record.HandoffKeyEntryMarker},
		{name: "record, no stamp", snap: snap, sess: handoffSess, want: record.HandoffKeySnapshot},
		{name: "a mention in prose is no record", snap: plain, sess: handoffSess},
		{name: "record the stamp carries", snap: snap, stamp: s(done), sess: handoffSess},
		{name: "record the stamp carries, snapshot written later", snap: snap, stamp: s(done), stampAt: -60, sess: handoffSess},
		{name: "a NEW record beside the stamped one", snap: snap + "## " + hp + " two\n", stamp: s(done), stampAt: 60, sess: handoffSess, want: record.HandoffKeySnapshot},
		{name: "an EDITED record line", snap: strings.Replace(snap, "requested", "requested, again", 1), stamp: s(done), stampAt: 60, sess: handoffSess, want: record.HandoffKeySnapshot},
		{name: "stamp of another session still discharges the record", snap: snap, stamp: s(strings.Replace(done, handoffSess, "other", 1)), sess: handoffSess},
		{name: "empty stamp newer than the snapshot", snap: snap, stamp: s(""), stampAt: 60, sess: handoffSess},
		{name: "empty stamp older than the snapshot", snap: snap, stamp: s(""), stampAt: -60, sess: handoffSess, want: record.HandoffKeySnapshot},
		{name: "damaged stamp older than the snapshot", snap: snap, stamp: s("completed_at: yesterday\n" + rec + "\n"), stampAt: -60, sess: handoffSess, want: record.HandoffKeySnapshot},
		{name: "stamp with no session line, record carried on line 3", snap: snap, stamp: s("completed_at: 2030-01-02T03:00:00Z\n\n" + rec + "\n"), sess: handoffSess},
		{name: "record carried only on line 2 is not carried", snap: snap, stamp: s("completed_at: 2030-01-02T03:00:00Z\n" + rec + "\n"), sess: handoffSess, want: record.HandoffKeySnapshot},

		{name: "request row", log: handoffRow("2030-01-02T03:00:01Z", handoffSess, "Prompt", "handoff"), sess: handoffSess, want: record.HandoffKeyLogRequest},
		{name: "request as an answer", log: handoffRow("2030-01-02T03:00:01Z", handoffSess, "Answer", "please hand off to a fresh session"), sess: handoffSess, want: record.HandoffKeyLogRequest},
		{name: "request as the final sentence", log: handoffRow("2030-01-02T03:00:01Z", handoffSess, "Prompt", "I am solving this issue. handoff."), sess: handoffSess, want: record.HandoffKeyLogRequest},
		{name: "a noun mention is no request", log: handoffRow("2030-01-02T03:00:01Z", handoffSess, "Prompt", "why did the handoff guard fire"), sess: handoffSess},
		{name: "the question field never counts", log: "## 2030-01-02T03:00:01Z -- USER_PAUSE\n- Session: " + handoffSess + "\n- Question: handoff\n", sess: handoffSess},
		{name: "another session's request", log: handoffRow("2030-01-02T03:00:01Z", "other-session", "Prompt", "handoff"), sess: handoffSess},
		{name: "no session given", log: handoffRow("2030-01-02T03:00:01Z", handoffSess, "Prompt", "handoff")},
		{name: "the request is the FIRST of two rows", log: handoffRow("2030-01-02T03:00:01Z", handoffSess, "Prompt", "handoff") + handoffRow("2030-01-02T03:00:09Z", handoffSess, "Prompt", "what is taking so long"), sess: handoffSess, want: record.HandoffKeyLogRequest},
		{name: "a resume row beside the request does not veto it", log: handoffRow("2030-01-02T03:00:01Z", handoffSess, "Prompt", "/ai-dlc resume") + handoffRow("2030-01-02T03:00:09Z", handoffSess, "Prompt", "handoff"), sess: handoffSess, want: record.HandoffKeyLogRequest},
		{name: "a row that discusses the mechanism", log: handoffRow("2030-01-02T03:00:01Z", handoffSess, "Prompt", "do a handoff per the handoff protocol"), sess: handoffSess},
		{name: "a row of another event type", log: "## 2030-01-02T03:00:01Z -- BLOCKED\n- Session: " + handoffSess + "\n- Prompt (first 120 chars): handoff\n", sess: handoffSess},
		{name: "a request, then another event's heading", log: handoffRow("2030-01-02T03:00:01Z", handoffSess, "Prompt", "handoff") + "## 2030-01-02T03:00:02Z -- BLOCKED\n- Session: x\n", sess: handoffSess, want: record.HandoffKeyLogRequest},
		{name: "request older than this session's stamp", log: handoffRow("2030-01-02T02:59:59Z", handoffSess, "Prompt", "handoff"), stamp: s(done), sess: handoffSess},
		{name: "request at the stamp's own second", log: handoffRow("2030-01-02T03:00:00Z", handoffSess, "Prompt", "handoff"), stamp: s(done), sess: handoffSess, want: record.HandoffKeyLogRequest},
		{name: "request newer than the stamp, printed out of order", log: handoffRow("2030-01-02T03:00:05Z", handoffSess, "Prompt", "handoff") + handoffRow("2030-01-02T02:00:00Z", handoffSess, "Prompt", "ok"), stamp: s(done), sess: handoffSess, want: record.HandoffKeyLogRequest},
		{name: "old request, stamp of ANOTHER session", log: handoffRow("2030-01-02T02:59:59Z", handoffSess, "Prompt", "handoff"), stamp: s(strings.Replace(done, handoffSess, "other", 1)), sess: handoffSess, want: record.HandoffKeyLogRequest},
		{name: "old row whose time does not parse stays live", log: handoffRow("yesterday", handoffSess, "Prompt", "handoff"), stamp: s(done), sess: handoffSess, want: record.HandoffKeyLogRequest},
	}
}

func handoffSeed(t *testing.T, w base.World, c handoffCase) {
	t.Helper()
	out := record.OutputDir(w)
	os.RemoveAll(out)
	os.MkdirAll(out, 0o755)
	if !c.noFlag {
		handoffPut(t, record.HandoffPauseFlagPath(w), "")
	}
	if c.marker {
		handoffPut(t, record.HandoffEntryMarkerPath(w), "")
	}
	at := time.Date(2030, 1, 2, 3, 0, 0, 0, time.UTC)
	if c.snap != "" {
		handoffPut(t, record.InflightSnapshotPath(w), c.snap)
		os.Chtimes(record.InflightSnapshotPath(w), at, at)
	}
	if c.stamp != nil {
		handoffPut(t, record.HandoffStampPath(w), *c.stamp)
		st := at.Add(time.Duration(c.stampAt) * time.Second)
		os.Chtimes(record.HandoffStampPath(w), st, st)
	}
	if c.log != "" {
		handoffPut(t, record.HandoffLogPath(w), c.log)
	}
}

func TestHandoffPending(t *testing.T) {
	for _, opt := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, _ := handoffWorld(t, opt...)
		for _, c := range handoffCases() {
			handoffSeed(t, w, c)
			pending, key, _ := record.HandoffPending(w, c.sess)
			if key != c.want || pending != (c.want != "") {
				t.Errorf("%s: pending %v key %q, want key %q", c.name, pending, key, c.want)
			}
		}
	}
}

// The same states through the old library: one answer for both.
func TestHandoffPendingAsTheOldLibrary(t *testing.T) {
	lib := inflightOldHook(t, "ai-dlc-handoff-pending"+".sh")
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("the old library needs jq")
	}
	w, _ := handoffWorld(t)
	schema, _ := record.OursPath(w, "core/schemas/pause-routing.json")
	asked := 0
	for _, c := range handoffCases() {
		handoffSeed(t, w, c)
		out := w.Run(base.Cmd{Argv: []string{"bash", "-c", `. "$1"; ai_dlc_handoff_pending "$2" "$3" "$4"; printf '%s %s' "$?" "$AI_DLC_HANDOFF_KEY"`, "x", lib, record.OutputDir(w), c.sess, schema}})
		if out.Err != nil || out.Exit != 0 {
			t.Fatalf("%s: the old library: %+v", c.name, out)
		}
		old := "1 "
		if c.want != "" {
			old = "0 " + c.want
		}
		if string(out.Stdout) != old {
			t.Errorf("%s: the old library answers %q, this test expects %q", c.name, out.Stdout, old)
		}
		asked++
	}
	if asked < 30 {
		t.Fatalf("only %d states were asked", asked)
	}
}

// What cannot be read arms nothing, and what is damaged does not stop the read.
func TestHandoffPendingUnreadable(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads everything")
	}
	w, _ := handoffWorld(t)
	hp := handoffHP()
	base0 := handoffCase{snap: "## " + hp + "\n", log: handoffRow("2030-01-02T03:00:01Z", handoffSess, "Prompt", "handoff"), sess: handoffSess}

	handoffSeed(t, w, base0)
	if _, key, _ := record.HandoffPending(w, handoffSess); key != record.HandoffKeySnapshot {
		t.Fatalf("control: key %q", key)
	}
	os.Chmod(record.InflightSnapshotPath(w), 0)
	if _, key, _ := record.HandoffPending(w, handoffSess); key != record.HandoffKeyLogRequest {
		t.Errorf("snapshot unreadable: key %q, want the log's request to be found still", key)
	}
	os.Chmod(record.HandoffLogPath(w), 0)
	if pending, key, _ := record.HandoffPending(w, handoffSess); pending {
		t.Errorf("snapshot and log unreadable: pending by %q", key)
	}
	os.Chmod(record.HandoffLogPath(w), 0o644)

	// no declaration, a declaration that is not JSON, one with an empty pattern: key 3 cannot be asked
	schema, _ := record.OursPath(w, "core/schemas/pause-routing.json")
	good, _ := os.ReadFile(schema)
	for _, bad := range []string{"{", `{"handoff_intent_pattern":"handoff","handoff_mention_exclusion_pattern":""}`, `{"handoff_intent_pattern":"(","handoff_mention_exclusion_pattern":"x"}`} {
		os.WriteFile(schema, []byte(bad), 0o644)
		if pending, key, _ := record.HandoffPending(w, handoffSess); pending {
			t.Errorf("declaration %q: pending by %q", bad, key)
		}
	}
	os.Remove(schema)
	if pending, key, _ := record.HandoffPending(w, handoffSess); pending {
		t.Errorf("no declaration: pending by %q", key)
	}
	os.WriteFile(schema, good, 0o644)
	if _, key, _ := record.HandoffPending(w, handoffSess); key != record.HandoffKeyLogRequest {
		t.Errorf("declaration back: key %q", key)
	}
}

// The declaration's two patterns are written for grep. They must compile here, or every typed request
// would read as none.
func TestHandoffRealPatternsCompile(t *testing.T) {
	w, _ := handoffWorld(t)
	handoffSeed(t, w, handoffCase{log: handoffRow("2030-01-02T03:00:01Z", handoffSess, "Prompt", "let's do a hand-off"), sess: handoffSess})
	if _, key, _ := record.HandoffPending(w, handoffSess); key != record.HandoffKeyLogRequest {
		t.Fatalf("the real declaration did not match a plain request: key %q", key)
	}
	// and the exclusion vetoes the same request when the row discusses the mechanism
	handoffSeed(t, w, handoffCase{log: handoffRow("2030-01-02T03:00:01Z", handoffSess, "Prompt", "let's do a hand-off, see the resume prompt"), sess: handoffSess})
	if pending, key, _ := record.HandoffPending(w, handoffSess); pending {
		t.Fatalf("the real exclusion did not veto: key %q", key)
	}
}

func TestHandoffStamp(t *testing.T) {
	hp := handoffHP()
	for _, opt := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, _ := basetest.World(t, opt...)
		if _, ok := record.HandoffStampRead(w); ok {
			t.Fatal("no stamp read as a stamp")
		}
		// no snapshot: the two lines alone
		if err := record.HandoffStampWrite(w, "2030-01-02T03:04:05Z", handoffSess); err != nil {
			t.Fatal(err)
		}
		got, _ := os.ReadFile(record.HandoffStampPath(w))
		if string(got) != "completed_at: 2030-01-02T03:04:05Z\nsession: "+handoffSess+"\n" {
			t.Fatalf("stamp with no snapshot: %q", got)
		}
		handoffPut(t, record.InflightSnapshotPath(w), "# S\n## "+hp+" one\ntext\n- **"+hp+"** two\n")
		if err := record.HandoffStampWrite(w, "2030-01-02T03:04:06Z", handoffSess); err != nil {
			t.Fatal(err)
		}
		s, ok := record.HandoffStampRead(w)
		want := record.HandoffStamp{CompletedAt: "2030-01-02T03:04:06Z", Session: handoffSess, Records: []string{"## " + hp + " one", "- **" + hp + "** two"}}
		if !ok || !reflect.DeepEqual(s, want) {
			t.Fatalf("stamp: %+v %v", s, ok)
		}
		// the stamp just written discharges the records it carries
		handoffPut(t, record.HandoffPauseFlagPath(w), "")
		if pending, key, _ := record.HandoffPending(w, handoffSess); pending {
			t.Errorf("after the stamp: pending by %q", key)
		}
		// nothing is left beside the stamp
		names, _ := os.ReadDir(record.OutputDir(w))
		for _, n := range names {
			if strings.Contains(n.Name(), ".tmp") {
				t.Errorf("a temporary file was left: %s", n.Name())
			}
		}
	}
	for _, bad := range []string{"", "\n", "completed_at: 2030-01-02T03:04:05\n", " completed_at: 2030-01-02T03:04:05Z\n", "completed_at: 2030-01-02T03:04:05Z \n", "session: x\ncompleted_at: 2030-01-02T03:04:05Z\n"} {
		if _, ok := record.HandoffStampParse([]byte(bad)); ok {
			t.Errorf("parsed as a stamp: %q", bad)
		}
	}
	if s, ok := record.HandoffStampParse([]byte("completed_at: 2030-01-02T03:04:05Z")); !ok || s.Session != "" || s.Records != nil {
		t.Errorf("one line, no newline: %+v %v", s, ok)
	}
}

func TestHandoffPathsAndMarkers(t *testing.T) {
	for _, opt := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, c := basetest.World(t, opt...)
		out := filepath.Join(w.Root, "_bmad-output")
		driverDir, err := record.HandoffDriverDir(w)
		if err != nil {
			t.Fatal(err)
		}
		for got, want := range map[string]string{
			record.HandoffPauseFlagPath(w):   filepath.Join(out, "pipeline-paused.flag"),
			record.HandoffEntryMarkerPath(w): filepath.Join(out, ".handoff-in-progress"),
			record.HandoffStampPath(w):       filepath.Join(out, ".handoff-complete"),
			record.HandoffLogPath(w):         filepath.Join(out, "pipeline-continuation-log.md"),
			driverDir:                        filepath.Join(out, ".driver"),
		} {
			if got != want {
				t.Errorf("path %s, want %s", got, want)
			}
		}
		if up, err := record.HandoffPaused(w); err != nil || up {
			t.Fatalf("paused before anything: %v %v", up, err)
		}
		if err := record.HandoffPauseClear(w); err != nil {
			t.Errorf("clearing a flag that is down: %v", err)
		}
		if err := record.HandoffPauseRaise(w); err != nil {
			t.Fatal(err)
		}
		if up, _ := record.HandoffPaused(w); !up {
			t.Error("the flag was raised and reads down")
		}
		record.HandoffPauseRaise(w)
		record.HandoffPauseClear(w)
		if up, _ := record.HandoffPaused(w); up {
			t.Error("the flag was cleared and reads up")
		}
		record.HandoffEnter(w)
		if in, _ := record.HandoffEntered(w); !in {
			t.Error("entered and reads not entered")
		}
		if st, err := os.Stat(record.HandoffEntryMarkerPath(w)); err != nil || st.Size() != 0 {
			t.Errorf("the entry marker is an empty file: %v", err)
		}
		record.HandoffEntryClear(w)
		if in, _ := record.HandoffEntered(w); in {
			t.Error("cleared and reads entered")
		}

		for _, name := range []string{record.HandoffDriverHandoff, record.HandoffDriverTurns, record.HandoffDriverIdle} {
			if on, err := record.HandoffDriverSignalled(w, name); err != nil || on {
				t.Fatalf("%s before anything: %v %v", name, on, err)
			}
			if err := record.HandoffDriverSignal(w, name); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(out, ".driver", name)); err != nil {
				t.Errorf("%s: %v", name, err)
			}
			record.HandoffDriverSignalClear(w, name)
			if on, _ := record.HandoffDriverSignalled(w, name); on {
				t.Errorf("%s cleared and still read", name)
			}
		}
		if _, err := record.HandoffDriverPath(w, "../x"); err == nil {
			t.Error("a name that is no signal was given a path")
		}
		if err := record.HandoffDriverSignal(w, "other"); err == nil {
			t.Error("a name that is no signal was written")
		}
		// the override moves every reader and writer together
		// The directory as the system resolves it: the temporary directory is reached through a link here.
		tmp, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		elsewhere := filepath.Join(tmp, "drv")
		c.SetEnv("AI_DLC_DRIVER_DIR", elsewhere)
		if got, err := record.HandoffDriverDir(w); err != nil || got != elsewhere {
			t.Errorf("driver dir %s %v under the override", got, err)
		}
		// The override through a link and a "..": the directory the system resolves. One that does not
		// resolve is an error, and no signal is written anywhere.
		if err := os.MkdirAll(filepath.Join(tmp, "far", "deep"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(tmp, "far", "deep"), filepath.Join(tmp, "lnk")); err != nil {
			t.Fatal(err)
		}
		c.SetEnv("AI_DLC_DRIVER_DIR", tmp+"/lnk/../drv")
		if got, err := record.HandoffDriverDir(w); err != nil || got != filepath.Join(tmp, "far", "drv") {
			t.Errorf("driver dir %s %v through a link", got, err)
		}
		// Directories that are not there yet are made by the first signal, under where the link leads.
		c.SetEnv("AI_DLC_DRIVER_DIR", tmp+"/lnk/../new/deeper/drv")
		if err := record.HandoffDriverSignal(w, record.HandoffDriverHandoff); err != nil {
			t.Errorf("a signal under directories not there yet: %v", err)
		}
		if _, err := os.Lstat(filepath.Join(tmp, "far", "new", "deeper", "drv", record.HandoffDriverHandoff)); err != nil {
			t.Errorf("the signal is not where the link leads: %v", err)
		}
		c.SetEnv("AI_DLC_DRIVER_DIR", "/")
		if got, err := record.HandoffDriverDir(w); err != nil || got != "/" {
			t.Errorf("driver dir %q %v for the root directory", got, err)
		}
		c.SetEnv("AI_DLC_DRIVER_DIR", tmp+"/nope/../drv")
		if got, err := record.HandoffDriverDir(w); err == nil {
			t.Errorf("driver dir %s for a path that does not resolve", got)
		}
		if err := record.HandoffDriverSignal(w, record.HandoffDriverHandoff); err == nil {
			t.Error("a signal was written under a directory that does not resolve")
		}
		if _, err := os.Lstat(elsewhere); err == nil {
			t.Error("the directory the path is as text was made")
		}
		c.SetEnv("AI_DLC_DRIVER_DIR", elsewhere)
		record.HandoffDriverSignal(w, record.HandoffDriverHandoff)
		if _, err := os.Stat(filepath.Join(elsewhere, "handoff")); err != nil {
			t.Errorf("the override was not written to: %v", err)
		}
		if _, err := os.Stat(filepath.Join(out, ".driver", "handoff")); err == nil {
			t.Error("the signal was written to the default directory under the override")
		}
	}
}

func TestHandoffLogPauseProse(t *testing.T) {
	log := handoffRow("2030-01-02T03:00:01Z", "s1", "Prompt", "first: a | b") +
		"- Answer  (first  120  chars) :second\n" +
		handoffRow("2030-01-02T03:00:02Z", "s2", "Prompt", "not mine") +
		"## 2030-01-02T03:00:03Z -- BLOCKED\n- Session: s1\n- Prompt (first 120 chars): not a pause\n" +
		"##\t2030-01-02T03:00:04Z\t--\tUSER_PAUSE \r\n- Session: s1\n- Prompt (first 120 chars):\n- Prompt (first 100 chars): no\n"
	if got := record.HandoffLogPauseProse([]byte(log), "s1", ""); !reflect.DeepEqual(got, []string{"first: a | b", "second", ""}) {
		t.Errorf("rows %q", got)
	}
	if got := record.HandoffLogPauseProse([]byte(log), "s1", "2030-01-02T03:00:02Z"); !reflect.DeepEqual(got, []string{""}) {
		t.Errorf("since: rows %q", got)
	}
	if got := record.HandoffLogPauseProse(nil, "s1", ""); got != nil {
		t.Errorf("empty log: %q", got)
	}
}
