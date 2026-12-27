package record

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func operPut(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func operFlagAt(t *testing.T, w base.World, at time.Time) {
	t.Helper()
	p := HandoffPauseFlagPath(w)
	operPut(t, p, "")
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
}

func TestOperLogNewest(t *testing.T) {
	const a = "## 2026-01-02T03:04:05Z -- USER_PAUSE\n- Session: a\n\n"
	const b = "## 2026-01-01T00:00:00Z -- USER_PAUSE\n- Session: b\n"
	for _, c := range []struct {
		name, log, session string
		found, ok          bool
	}{
		{"no log", "", "", false, false},
		{"last in the file, not latest in time", a + b, "- Session: b", true, true},
		{"another kind after it", a + "## 2026-01-03T00:00:00Z -- ACK_DENIED\n- Session: z\n", "- Session: a", true, true},
		{"a longer kind is another kind", "## 2026-01-02T03:04:05Z -- USER_PAUSED\n", "", false, false},
		{"the kind in a line is no heading", "- note -- USER_PAUSE\n", "", false, false},
		{"blanks after the kind", "## 2026-01-02T03:04:05Z -- USER_PAUSE \t\n- Session: a\n", "- Session: a", true, true},
		{"a time that is no time", "## 2026-13-45T99:04:05Z -- USER_PAUSE\n- Session: a\n", "- Session: a", true, false},
		{"bytes that are not UTF-8 before the kind", "## \xff\xfe -- USER_PAUSE\n- Session: a\n", "- Session: a", true, false},
		{"a no-break space is not a blank after the kind", "## 2026-01-02T03:04:05Z -- USER_PAUSE\u00a0\n", "", false, false},
	} {
		row, found := OperLogNewest([]byte(c.log), OperKindPause)
		if found != c.found || row.TimeOK != c.ok {
			t.Errorf("%s: found %v time %v, want %v %v", c.name, found, row.TimeOK, c.found, c.ok)
		}
		if c.session != "" && (len(row.Lines) == 0 || row.Lines[0] != c.session) {
			t.Errorf("%s: lines %q", c.name, row.Lines)
		}
	}
}

func TestOperUnadjLine(t *testing.T) {
	if got := OperUnadjLine("s", "unadjudicable", ""); got != "- Series: s | outcome: unadjudicable | no file in the series was a pass" {
		t.Error(got)
	}
	if got := OperUnadjLine("s\n## x", "o\r", "why\x00not\nthis"); strings.ContainsAny(got, "\n\r\x00") {
		t.Errorf("%q", got)
	}
}

func TestOperUnadjAppendOncePerLine(t *testing.T) {
	w, c := basetest.World(t)
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	c.SetNow(now)
	one, two := OperUnadjLine("a", "unadjudicable", "x"), OperUnadjLine("a", "unadjudicable", "x y")
	for i, s := range []struct {
		line string
		want bool
	}{{one, true}, {one, false}, {two, true}, {one, true}} {
		got, err := OperUnadjAppend(w, "s1", s.line, []string{"- body\n## 2026-01-01T00:00:00Z -- USER_PAUSE"})
		if err != nil || got != s.want {
			t.Fatalf("append %d: %v %v, want %v", i, got, err, s.want)
		}
	}
	data, err := os.ReadFile(HandoffLogPath(w))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), "## 2026-01-02T03:04:05Z -- "+OperKindUnadj+"\n- Session: s1\n"+one+"\n"); n != 2 {
		t.Errorf("rows holding the first line: %d, want 2\n%s", n, data)
	}
	if _, found := OperLogNewest(data, OperKindPause); found {
		t.Error("a line end in a body line started a row of its own")
	}
}

func TestOperUnadjAppendLogUnreadable(t *testing.T) {
	w, _ := basetest.World(t)
	if err := os.MkdirAll(HandoffLogPath(w), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := OperUnadjAppend(w, "s", "l", nil); err == nil || got {
		t.Errorf("%v %v, want an error", got, err)
	}
}

func TestOperPauseLatest(t *testing.T) {
	old, row := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), "## 2026-01-02T00:00:00Z -- USER_PAUSE\n"
	rowAt := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name, log  string
		flag, want time.Time
		paused     bool
		bad        bool
	}{
		{name: "a row and no flag", log: row},
		{name: "a flag and no log", flag: old, want: old, paused: true},
		{name: "the row is later", log: row, flag: old, want: rowAt, paused: true},
		{name: "the flag is later", log: row, flag: rowAt.Add(time.Second), want: rowAt.Add(time.Second), paused: true},
		{name: "the newest row has no time", log: row + "## then -- USER_PAUSE\n", flag: old, paused: true, bad: true},
	} {
		w, _ := basetest.World(t)
		if c.log != "" {
			operPut(t, HandoffLogPath(w), c.log)
		}
		if !c.flag.IsZero() {
			operFlagAt(t, w, c.flag)
		}
		at, paused, err := OperPauseLatest(w)
		if paused != c.paused || (err != nil) != c.bad || (!c.bad && !at.Equal(c.want)) {
			t.Errorf("%s: %v %v %v", c.name, at, paused, err)
		}
	}
	w, _ := basetest.World(t)
	operFlagAt(t, w, old)
	if err := os.MkdirAll(HandoffLogPath(w), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, paused, err := OperPauseLatest(w); err == nil || !paused {
		t.Error("a log that cannot be read is not an empty one")
	}
}
