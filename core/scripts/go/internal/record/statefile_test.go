package record_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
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

// statefileUp finds the nearest of the given paths, walking up from the test's directory; "" when none is.
func statefileUp(t *testing.T, rels ...string) string {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		for _, rel := range rels {
			if p := filepath.Join(d, rel); statefileThere(p) {
				return p
			}
		}
		if filepath.Dir(d) == d {
			return ""
		}
		d = filepath.Dir(d)
	}
}

func statefileThere(p string) bool { _, err := os.Stat(p); return err == nil }

func statefilePut(t *testing.T, p, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func statefileGet(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// statefileUnreadable runs f while p cannot be read; not as root, who can read anything.
func statefileUnreadable(t *testing.T, p string, f func()) {
	t.Helper()
	if os.Getuid() == 0 {
		return
	}
	if err := os.Chmod(p, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(p, 0o644)
	f()
}

func statefileBoth(t *testing.T, f func(t *testing.T, w base.World)) {
	for name, opt := range map[string][]basetest.Option{"distribution": nil, "installed": {basetest.Installed()}} {
		t.Run(name, func(t *testing.T) { w, _ := basetest.World(t, opt...); f(t, w) })
	}
}

// The real declaration, read by our reader and by plain maps: the same paths in the same classes.
func TestStatefileSchemaReal(t *testing.T) {
	p := statefileUp(t, "core/schemas/pipeline-state-paths.json", ".claude/schemas/pipeline-state-paths.json")
	if p == "" {
		t.Fatal("the declaration of the state paths is in no directory above this test")
	}
	data := []byte(statefileGet(t, p))
	got, err := record.StatefileSchemaParse(data)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	want, have := map[string]int{}, map[string]int{}
	paths, outside := m["paths"].([]any), m["out_of_root"].([]any)
	for i, x := range paths {
		e := x.(map[string]any)
		class := "tracked"
		if e["transient"].(bool) {
			class = "untracked"
		}
		want[class]++
		if l, ok := e["ledgers"].([]any); ok {
			want["ledgers"] += len(l)
		}
		g := got.Entries[i]
		ignore, _ := e["ignore"].(string)
		if g.Name != e["name"] || g.Producer != e["producer"] || g.Reason != e["reason"] || g.Ignore != ignore || g.Path != m["root"].(string)+"/"+g.Name {
			t.Errorf("entry %d: %+v, want %v", i, g, e)
		}
	}
	want["outside"] = len(outside)
	for _, e := range got.Entries {
		switch {
		case !e.Inside:
			have["outside"]++
		case e.Tracked:
			have["tracked"]++
		default:
			have["untracked"]++
		}
		if len(e.Ledgers) > 0 {
			have["ledgers"] += len(e.Ledgers)
		}
	}
	if !reflect.DeepEqual(want, have) || want["tracked"] == 0 || want["untracked"] == 0 || want["outside"] == 0 {
		t.Errorf("classes %v, want %v and none of them empty", have, want)
	}
	if got.Root != record.OutputName || got.BlockBegin != m["block_begin"] || got.BlockEnd != m["block_end"] {
		t.Errorf("root and markers: %q %q %q", got.Root, got.BlockBegin, got.BlockEnd)
	}
}

const statefileSchemaGood = `{"root":"outdir","block_begin":"# B","block_end":"# E",` +
	`"out_of_root":[{"pattern":".claude/worktrees/","reason":"r"}],"paths":[` +
	`{"name":".a","transient":true,"producer":"p","ignore":"outdir/.a/","reason":"r"},` +
	`{"name":"b.md","transient":false,"producer":"p","reason":"r","ledgers":[{"name":"l","producer":"p","reason":"r"}]}]}`

func TestStatefileSchemaParse(t *testing.T) {
	s, err := record.StatefileSchemaParse([]byte(statefileSchemaGood))
	if err != nil || len(s.Entries) != 3 {
		t.Fatalf("%v %+v", err, s)
	}
	if a := s.Entries[0]; a.Tracked || !a.Inside || a.Path != "outdir/.a" || a.Ignore != "outdir/.a/" {
		t.Errorf("%+v", a)
	}
	if b := s.Entries[1]; !b.Tracked || !b.Inside || len(b.Ledgers) != 1 || b.Ledgers[0].Name != "l" {
		t.Errorf("%+v", b)
	}
	if o := s.Entries[2]; o.Tracked || o.Inside || o.Path != ".claude/worktrees/" {
		t.Errorf("%+v", o)
	}
	for _, c := range []struct{ label, from, to string }{
		{"cut short", `"r"}]}]}`, `"r"`},
		{"text after it", `"r"}]}]}`, `"r"}]}]} x`},
		{"no root", `"outdir",`, `"",`},
		{"an empty marker", `"# E"`, `""`},
		{"not classified", `"transient":false,`, ``},
		{"a class that is a word", `"transient":false`, `"transient":"no"`},
		{"untracked with no pattern", `"ignore":"outdir/.a/",`, ``},
		{"a pattern outside the root", `"outdir/.a/"`, `".a/"`},
		{"tracked with a pattern", `"name":"b.md",`, `"name":"b.md","ignore":"outdir/b.md",`},
		{"declared twice", `"b.md"`, `".a"`},
		{"a name with a slash", `"b.md"`, `"b/c.md"`},
		{"no producer", `"name":"b.md","transient":false,"producer":"p"`, `"name":"b.md","transient":false`},
		{"a ledger with no name", `"name":"l"`, `"name":""`},
		{"nothing kept out of git", `{"name":".a","transient":true,"producer":"p","ignore":"outdir/.a/","reason":"r"},`, ``},
		{"an outside pattern under the root", `".claude/worktrees/"`, `"outdir/x"`},
	} {
		bad := strings.Replace(statefileSchemaGood, c.from, c.to, 1)
		if bad == statefileSchemaGood {
			t.Fatalf("%s: the case changes nothing", c.label)
		}
		if _, err := record.StatefileSchemaParse([]byte(bad)); !errors.Is(err, record.StatefileMalformed) {
			t.Errorf("%s: accepted (%v)", c.label, err)
		}
	}
}

// A pattern under the state directory stands in out_of_root in one form alone, beside each nearest one that is refused.
func TestStatefileOutOfRootUnderTheRoot(t *testing.T) {
	for _, c := range []struct{ pattern, want string }{ // want: words of the refusal; "" for none
		{"outdir/**/*.lock.break", ""},
		{"/outdir/**/*.lock.break", ""},
		{"*.lock.break", ""},
		{"outdir2/x", ""},
		{"sub/outdir/x", ""},
		{"outdir/x", "no name at any depth"},
		{"/outdir/x", "no name at any depth"},
		{"//outdir/x", "no name at any depth"},
		{"outdir", "no name at any depth"},
		{"outdir/", "no name at any depth"},
		{"outdir/*.lock.break", "no name at any depth"},
		{"outdir/**/x.lock.break", "no name at any depth"},
		{"outdir/**/.x", "no name at any depth"},
		{"outdir/**/*", "a dot and plain text"},
		{"outdir/**/*.", "a dot and plain text"},
		{"outdir/**/*lock", "a dot and plain text"},
		{"outdir/**/*.lock/", "a dot and plain text"},
		{"outdir/**/*.lock/x", "a dot and plain text"},
		{"outdir/**/*.lock*", "a dot and plain text"},
		{"outdir/**/*.loc?", "a dot and plain text"},
		{"outdir/**/*.loc[k]", "a dot and plain text"},
		{"outdir/**/*.loc\\\\k", "a dot and plain text"},
		{"outdir/**/*.md", "the declared name b.md"}, // tracked
		{"outdir/**/*.MD", "the declared name b.md"}, // on a disk that takes either case
		{"outdir/**/*.a", "the declared name .a"},    // kept out of git already
		{"outdir/**/*.amd", ""},
		{"outdir/**/*.up", "the declared name B.UP"},                  // declared in upper case
		{"outdir/**/*.rows.jsonl", "the declared name .x.rows.jsonl"}, // a ledger
		{"outdir/**/*.srows.jsonl", ""},
		{"outdir/**/*.md ", "a dot and plain text"}, // git drops the space
		{"outdir/**/*.md\\t", "a dot and plain text"},
		{"outdir/**/*.md\\n", "a dot and plain text"},
		{"outdir/**/*.md\\r", "a dot and plain text"},
		{"outdir/**/*.md\\u0000", "a dot and plain text"},
		{"outdir/**/*.m\\u007fd", "a dot and plain text"},
		{"outdir/**/*.m d", "a dot and plain text"},
		{"outdir/**/*.\u00e9", ""},
		{"outdir/**/*.m\u2003d", ""},              // git drops only the space of ASCII
		{"outdir/**/*.m\xffd", "it is not UTF-8"}, // the whole list is refused
	} {
		text := strings.NewReplacer(`.claude/worktrees/`, c.pattern, `"name":"l"`, `"name":".x.rows.jsonl"`,
			`"paths":[`, `"paths":[{"name":"B.UP","transient":false,"producer":"p","reason":"r"},`).Replace(statefileSchemaGood)
		s, err := record.StatefileSchemaParse([]byte(text))
		if c.want == "" {
			if err != nil || len(s.Entries) != 4 || s.Entries[3].Inside || s.Entries[3].Ignore != c.pattern {
				t.Errorf("%s: %v %+v", c.pattern, err, s.Entries)
			}
			continue
		}
		if !errors.Is(err, record.StatefileMalformed) || !strings.Contains(err.Error(), c.want) ||
			!strings.Contains(err.Error(), "declare it in paths") && c.want != "it is not UTF-8" {
			t.Errorf("%s: %v, want %q", c.pattern, err, c.want)
		}
	}
}

func TestStatefileSchemaRead(t *testing.T) {
	statefileBoth(t, func(t *testing.T, w base.World) {
		dir := "core/schemas"
		if w.Layout == base.Installed {
			dir = ".claude/schemas"
		}
		p, err := record.StatefileSchemaPath(w)
		if err != nil || p != filepath.Join(w.Root, dir, "pipeline-state-paths.json") {
			t.Fatalf("path %s, %v", p, err)
		}
		if _, err := record.StatefileSchemaRead(w); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("no file: %v", err)
		}
		statefilePut(t, p, "")
		if _, err := record.StatefileSchemaRead(w); !errors.Is(err, record.StatefileMalformed) {
			t.Errorf("an empty file: %v", err)
		}
		statefilePut(t, p, statefileSchemaGood)
		if s, err := record.StatefileSchemaRead(w); err != nil || len(s.Entries) != 3 {
			t.Errorf("%+v %v", s, err)
		}
		statefileUnreadable(t, p, func() {
			if _, err := record.StatefileSchemaRead(w); err == nil || errors.Is(err, record.StatefileMalformed) || errors.Is(err, fs.ErrNotExist) {
				t.Errorf("unreadable: %v", err)
			}
		})
	})
}

const statefileStampText = "version: 0.1421.0\ncommit: 86e485e-dirty\nskill_version: 0.1420.0\nskill_commit: d615e5f\ninstalled_at: 2030-01-02T03:04:05Z\nupstream: https://example.invalid/x\n"

func TestStatefileStamp(t *testing.T) {
	full := record.StatefileStamp{Version: "0.1421.0", Commit: "86e485e-dirty", SkillVersion: "0.1420.0", SkillCommit: "d615e5f", InstalledAt: "2030-01-02T03:04:05Z", Upstream: "https://example.invalid/x"}
	for _, c := range []struct {
		label, text string
		want        record.StatefileStamp
		bad         bool
	}{
		{"as installed", statefileStampText, full, false},
		{"line ends of another system", strings.ReplaceAll(statefileStampText, "\n", "\r\n"), full, false},
		{"the first of a field counts", statefileStampText + "commit: zzz\nupstream: y\n", full, false},
		{"older than the tool's own version", "version: 0.9.0\ncommit:  abc # note\n", record.StatefileStamp{Version: "0.9.0", Commit: "abc"}, false},
		{"the first form, one line", "0.8.1 @ abc1234\n", record.StatefileStamp{Version: "0.8.1", Commit: "abc1234"}, false},
		{"empty", "", record.StatefileStamp{}, true},
		{"no commit", "version: 0.9.0\nskill_commit: abc\n", record.StatefileStamp{}, true},
		{"a commit with no value", "version: 0.9.0\ncommit:\nupstream: x\n", record.StatefileStamp{}, true},
		{"no version", "commit: abc\nskill_version: 1.0.0\n", record.StatefileStamp{}, true},
		{"prose", "installed by hand @ home\n", record.StatefileStamp{}, true},
	} {
		got, err := record.StatefileStampParse([]byte(c.text))
		if got != c.want || errors.Is(err, record.StatefileMalformed) != c.bad {
			t.Errorf("%s: %+v, %v", c.label, got, err)
		}
	}
	statefileBoth(t, func(t *testing.T, w base.World) {
		p := record.StatefileStampPath(w)
		if p != filepath.Join(w.Root, ".claude", ".ai-dlc-version") {
			t.Fatal(p)
		}
		if _, err := record.StatefileStampRead(w); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("absent: %v", err)
		}
		statefilePut(t, p, "")
		if _, err := record.StatefileStampRead(w); !errors.Is(err, record.StatefileMalformed) {
			t.Errorf("empty: %v", err)
		}
		statefilePut(t, p, statefileStampText)
		if s, err := record.StatefileStampRead(w); err != nil || s != full {
			t.Errorf("%+v %v", s, err)
		}
		statefileUnreadable(t, p, func() {
			if _, err := record.StatefileStampRead(w); err == nil || errors.Is(err, fs.ErrNotExist) || errors.Is(err, record.StatefileMalformed) {
				t.Errorf("unreadable: %v", err)
			}
		})
	})
}

func TestStatefileApplying(t *testing.T) {
	statefileBoth(t, func(t *testing.T, w base.World) {
		p := record.StatefileApplyingPath(w)
		if on, err := record.StatefileApplying(w); on || err != nil {
			t.Errorf("no marker: %v %v", on, err)
		}
		statefilePut(t, p, "")
		if on, err := record.StatefileApplying(w); !on || err != nil {
			t.Errorf("an empty marker: %v %v", on, err)
		}
		os.Remove(p)
		if err := os.Symlink("nowhere", p); err != nil {
			t.Fatal(err)
		}
		if on, err := record.StatefileApplying(w); !on || err != nil {
			t.Errorf("a link that leads nowhere: %v %v", on, err)
		}
		if os.Getuid() != 0 {
			os.Chmod(filepath.Dir(p), 0)
			defer os.Chmod(filepath.Dir(p), 0o755)
			if on, err := record.StatefileApplying(w); on || err == nil {
				t.Errorf("a marker that cannot be looked for: %v %v", on, err)
			}
		}
	})
}

// The ten lines the sensor hook prints, in its order. The gate runner cuts each at its first "=" and copies
// last_level, last_fire_tokens and last_fire_turn from them.
const statefileSensorText = "last_level=red\nlast_fire_tokens=200000\nlast_fire_turn=41\nturn_counter=44\nlast_measured=201500\n" +
	"last_read_size=8123456\nmodel_family=OPUS\nwindow_declared=1\neffective_window=400000\nwindow_source=env AI_DLC_X=400k\n"

func TestStatefileSensor(t *testing.T) {
	k := record.StatefileKnown
	full := record.StatefileSensor{LastLevel: "red", LastFireTokens: k(200000), LastFireTurn: k(41), TurnCounter: k(44), LastMeasured: k(201500),
		LastReadSize: k(8123456), ModelFamily: "OPUS", WindowDeclared: true, EffectiveWindow: k(400000), WindowSource: "env AI_DLC_X=400k"}
	if b, err := record.StatefileSensorRender(full); err != nil || string(b) != statefileSensorText {
		t.Errorf("render: %v\n%s", err, b)
	}
	if got := record.StatefileSensorParse([]byte(statefileSensorText + "last_level=none\n")); got != full {
		t.Errorf("parse (the first of a key counts): %+v", got)
	}
	odd := record.StatefileSensorParse([]byte("last_level=orange\nlast_fire_tokens=\nlast_fire_turn=-3\nturn_counter=0\nlast_measured=99999999999999999999\nnonsense\n"))
	if odd != (record.StatefileSensor{TurnCounter: k(0)}) {
		t.Errorf("a level or a count that is not one is not known, and 0 is: %+v", odd)
	}
	for label, s := range map[string]record.StatefileSensor{
		"no level":                {},
		"a level nobody reads":    {LastLevel: "orange"},
		"a line break in a value": {LastLevel: "none", WindowSource: "a\nlast_level=red"},
	} {
		if b, err := record.StatefileSensorRender(s); err == nil {
			t.Errorf("%s: written as %q", label, b)
		}
	}
	if b, err := record.StatefileSensorRender(record.StatefileSensor{LastLevel: "none"}); err != nil || record.StatefileSensorParse(b) != (record.StatefileSensor{LastLevel: "none"}) {
		t.Errorf("counts that are not known do not come back so: %q %v", b, err)
	}
	statefileBoth(t, func(t *testing.T, w base.World) {
		p := record.StatefileSensorPath(w)
		if p != filepath.Join(w.Root, "_bmad-output", ".context-sensor-state") {
			t.Fatal(p)
		}
		if _, ok, err := record.StatefileSensorRead(w); ok || err != nil {
			t.Errorf("no file: %v %v", ok, err)
		}
		if err := record.StatefileSensorWrite(w, full); err != nil {
			t.Fatal(err)
		}
		if statefileGet(t, p) != statefileSensorText {
			t.Errorf("on disk: %s", statefileGet(t, p))
		}
		if err := record.StatefileSensorWrite(w, record.StatefileSensor{}); err == nil || statefileGet(t, p) != statefileSensorText {
			t.Error("a refused write moved the file, or was not refused")
		}
		if s, ok, err := record.StatefileSensorRead(w); !ok || err != nil || s != full {
			t.Errorf("%+v %v %v", s, ok, err)
		}
		statefileUnreadable(t, p, func() {
			if _, _, err := record.StatefileSensorRead(w); err == nil {
				t.Error("unreadable was answered as a state")
			}
		})
		statefilePut(t, p, "")
		if s, ok, err := record.StatefileSensorRead(w); !ok || err != nil || s != (record.StatefileSensor{}) {
			t.Errorf("an empty file: %+v %v %v", s, ok, err)
		}
	})
}

// The text is copied by hand from the hook's here-document and format strings.
func TestStatefileCompaction(t *testing.T) {
	head := "# Compaction Log\n\nEvery conversation compaction during an AI/DLC sprint, written by\nthe `ai-dlc-hook` program.\n\n" +
		"`recovery_injected: no` on an auto trigger means the lead resumed from the\nsummary alone -- the snapshot was never re-injected. That is the failure this\n" +
		"machinery exists to prevent; investigate before trusting the sprint's output.\n\nAppend-only. Rotates at sprint boundaries per Rule 25(c).\n\n---\n"
	first := "\n## 2030-01-02T03:04:05Z\n\n- trigger: auto\n- recovery_injected: yes\n- injected_bytes: 9000\n- summary_bytes: 12\n- branch: feature/x\n"
	second := "\n## 2030-01-02T04:04:05Z\n\n- trigger: a b\n- recovery_injected: no\n- summary_bytes: 0\n- branch: \n"
	a := record.StatefileCompaction{At: record.StatefileStampTime(basetest.Start), Trigger: "auto", Recovery: "yes", InjectedBytes: "9000", SummaryBytes: "12", Branch: "feature/x"}
	b := record.StatefileCompaction{At: record.StatefileStampTime(basetest.Start.Add(time.Hour).In(time.FixedZone("x", 3600))), Trigger: "a\nb", Recovery: "no", SummaryBytes: "0"}
	statefileBoth(t, func(t *testing.T, w base.World) {
		p := record.StatefileCompactionPath(w)
		if p != filepath.Join(w.Root, "_bmad-output", "compaction-log.md") {
			t.Fatal(p)
		}
		if got, err := record.StatefileCompactionRead(w); got != nil || err != nil {
			t.Errorf("no log: %v %v", got, err)
		}
		for i, c := range []record.StatefileCompaction{a, b} {
			if err := record.StatefileCompactionAppend(w, c); err != nil {
				t.Fatal(i, err)
			}
		}
		if got := statefileGet(t, p); got != head+first+second {
			t.Errorf("on disk:\n%s", got)
		}
		b := b
		b.Trigger = "a b"
		got, err := record.StatefileCompactionRead(w)
		if err != nil || !reflect.DeepEqual(got, []record.StatefileCompaction{a, b}) {
			t.Errorf("%+v %v", got, err)
		}
		statefileUnreadable(t, p, func() {
			if _, err := record.StatefileCompactionRead(w); err == nil {
				t.Error("unreadable was answered as no compaction")
			}
		})
		// The rotation leaves an empty log: it gets the opening again, and no entry is read out of the opening.
		statefilePut(t, p, "")
		if got, err := record.StatefileCompactionRead(w); len(got) != 0 || err != nil {
			t.Errorf("an empty log: %v %v", got, err)
		}
		if err := record.StatefileCompactionAppend(w, a); err != nil || statefileGet(t, p) != head+first {
			t.Errorf("after rotation: %v\n%s", err, statefileGet(t, p))
		}
		statefilePut(t, p, head+"- trigger: x\n## 2030-01-02T03:04:05Z\nprose: y\n- recovery_injected no\n")
		if got, _ := record.StatefileCompactionRead(w); !reflect.DeepEqual(got, []record.StatefileCompaction{{At: "2030-01-02T03:04:05Z"}}) {
			t.Errorf("odd lines: %+v", got)
		}
	})
}

const statefileVerdictText = `{"v":1,"ts":"2030-01-02T03:04:05Z","stem":"story-20300102T030405Z","agent_id":"a1","session":"s <&> é","tool":"Write","tool_use_id":"toolu_1","transcript_path":"/t/\"q\"\n\\.jsonl","agent_transcript":true}` + "\n"

func TestStatefileVerdict(t *testing.T) {
	row := record.StatefileVerdictWrite{V: 1, TS: "2030-01-02T03:04:05Z", Stem: "story-20300102T030405Z", AgentID: "a1", Session: "s <&> é", Tool: "Write",
		ToolUseID: "toolu_1", TranscriptPath: "/t/\"q\"\n\\.jsonl", AgentHasOwn: true}
	if got := string(record.StatefileVerdictLine(row)); got != statefileVerdictText {
		t.Errorf("line:\n%s", got)
	}
	odd := `{"ts":"2029-01-01T00:00:00Z","agent_id":7,"session":null}`
	rows, skipped := record.StatefileVerdictParse([]byte("null\n" + statefileVerdictText + "\n{\"v\":1} x\n[1]\n" + odd + "\n{\"v\":1,"))
	if skipped != 4 || len(rows) != 2 || rows[0] != row || rows[1] != (record.StatefileVerdictWrite{TS: "2029-01-01T00:00:00Z", AgentID: "7"}) {
		t.Errorf("%d skipped, %+v", skipped, rows)
	}
	statefileBoth(t, func(t *testing.T, w base.World) {
		p := record.StatefileVerdictPath(w)
		if p != filepath.Join(w.Root, "_bmad-output", "gate-adjudication", ".verdict-writes.jsonl") {
			t.Fatal(p)
		}
		if rows, _, err := record.StatefileVerdictRead(w); rows != nil || err != nil {
			t.Errorf("no ledger: %v %v", rows, err)
		}
		second := row
		second.AgentID, second.AgentHasOwn = "", false
		for _, r := range []record.StatefileVerdictWrite{row, second} {
			if err := record.StatefileVerdictAppend(w, r); err != nil {
				t.Fatal(err)
			}
		}
		if rows, skipped, err := record.StatefileVerdictRead(w); err != nil || skipped != 0 || !reflect.DeepEqual(rows, []record.StatefileVerdictWrite{row, second}) {
			t.Errorf("%+v %d %v", rows, skipped, err)
		}
		statefileUnreadable(t, p, func() {
			if _, _, err := record.StatefileVerdictRead(w); err == nil {
				t.Error("unreadable was answered as no rows")
			}
		})
		statefilePut(t, p, "")
		if rows, skipped, err := record.StatefileVerdictRead(w); len(rows) != 0 || skipped != 0 || err != nil {
			t.Errorf("an empty ledger: %v %d %v", rows, skipped, err)
		}
	})
}

// Twenty processes add one row each, every row far longer than a pipe's or a page's worth, and all twenty are
// whole.
func TestStatefileVerdictManyProcesses(t *testing.T) {
	if dir := os.Getenv("AI_DLC_STATEFILE_CONTENDER"); dir != "" {
		w := base.World{Root: dir, Cwd: dir, FS: base.OSFS(dir)}
		err := record.StatefileVerdictAppend(w, record.StatefileVerdictWrite{V: 1, AgentID: os.Getenv("AI_DLC_STATEFILE_ID"), Session: strings.Repeat("s\n", 20000)})
		if err != nil {
			fmt.Fprintln(os.Stderr, "contender:", err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	dir := t.TempDir()
	const n = 20
	cmds := make([]*exec.Cmd, n)
	for i := range cmds {
		cmds[i] = exec.Command(os.Args[0], "-test.run=^TestStatefileVerdictManyProcesses$")
		cmds[i].Dir = dir
		cmds[i].Env = append(os.Environ(), "AI_DLC_STATEFILE_CONTENDER="+dir, fmt.Sprintf("AI_DLC_STATEFILE_ID=a%d", i))
		cmds[i].Stderr = os.Stderr
		if err := cmds[i].Start(); err != nil {
			t.Fatal(err)
		}
	}
	for i, c := range cmds {
		if err := c.Wait(); err != nil {
			t.Errorf("contender %d: %v", i, err)
		}
	}
	rows, skipped, err := record.StatefileVerdictRead(base.World{Root: dir, Cwd: dir, FS: base.OSFS(dir)})
	ids := map[string]bool{}
	for _, r := range rows {
		if len(r.Session) != 40000 {
			t.Errorf("row %s was cut", r.AgentID)
		}
		ids[r.AgentID] = true
	}
	if err != nil || skipped != 0 || len(rows) != n || len(ids) != n {
		t.Errorf("%d rows from %d writers, %d lines skipped, %v", len(rows), len(ids), skipped, err)
	}
}
