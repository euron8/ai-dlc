package round

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

const (
	joinSpecTestRender = "- (event) Render p1: " + record.JoinMemlogPhrase + " a\n"
	joinSpecTestHand   = "- (event) Render (fold): ran no renderer; applied to SPEC.md by hand\n"
)

func joinSpecTestLog(s string) record.JoinMemlog { return record.JoinMemlogParse([]byte(s)) }

func TestJoinSpecStale(t *testing.T) {
	const r, a, b = joinSpecTestRender, "- (decision) a\n", "- (decision by pm) b\n"
	for _, c := range []struct {
		name, log            string
		render, after, first int
		check, join          string // the state; "" is a refusal
	}{
		{"a decision after the render", a + r + b, 2, 1, 3, "", "deferred"},
		{"a render after its decision", a + r, 2, 0, 0, "ok", "ok"},
		{"no render", a + a, 0, 0, 0, "skip", "skip"},
		{"a render that names no re-derivation", joinSpecTestHand + a, 0, 0, 0, "skip", "skip"},
		{"two decisions after, the first is named", r + a + "x\n" + b, 1, 2, 2, "", "deferred"},
		{"a second render covers", r + a + r, 3, 0, 0, "ok", "ok"},
		{"a hand edit after the decision does not cover", r + a + joinSpecTestHand, 1, 1, 2, "", "deferred"},
	} {
		m := joinSpecTestLog(c.log)
		if x, y, z := joinSpecScan(m); x != c.render || y != c.after || z != c.first {
			t.Errorf("%s: scan %d %d %d", c.name, x, y, z)
		}
		var rec, join joinSpecOut
		joinSpecStale(&rec, "M", m, false)
		joinSpecStale(&join, "M", m, true)
		if rec.State != c.check || (c.check == "") != (len(rec.Refusals) == 1) || len(rec.Lines)+len(rec.Refusals) != 1 {
			t.Errorf("%s: record check %+v", c.name, rec)
		}
		if join.State != c.join || len(join.Refusals) != 0 || len(join.Lines) != 1 {
			t.Errorf("%s: join %+v", c.name, join)
		}
	}
}

func TestJoinSpecStaleText(t *testing.T) {
	say := func(log string, join bool) string {
		var o joinSpecOut
		joinSpecStale(&o, "M", joinSpecTestLog(log), join)
		return strings.Join(append(o.Refusals, o.Lines...), "|")
	}
	stale := joinSpecTestRender + "- (decision) b\n"
	for _, c := range []struct{ got, want string }{
		{say("x\n", false), "SPEC-RENDER: SKIP -- M carries no '(event) Render ... re-derived from memlog through' line, so no render is recorded to compare against"},
		{say(joinSpecTestRender, true), "SPEC-RENDER: M -- rendered through its last decision (line 1)"},
		{say(stale, true), "SPEC-RENDER: DEFERRED -- M:2: 1 (decision) entry(ies) after the last render (line 1); the SPEC part marked without rendering: re-dispatch it, with its generated brief, as a NEW agent, to re-derive SPEC.md from .memlog.md and append its Render line before any serial remediator, which renders only what it appends; this join is not run again; --sources/--escalations refuse a stale SPEC"},
		{say(stale, false), "M:2: 1 (decision) entry(ies) after the last render (line 1), so SPEC.md does not carry them; re-derive SPEC.md whole from .memlog.md under the instructions Read from .claude/skills/bmad-spec/SKILL.md and append '- (event) Render <pass>: re-derived from memlog through <last decision>' (a change applied with Edit is '(event) Hand-edit', never Render)"},
	} {
		if c.got != c.want {
			t.Errorf("got  %s\nwant %s", c.got, c.want)
		}
	}
}

func TestJoinSpecUncorrected(t *testing.T) {
	const r = joinSpecTestRender
	fix := func(n int) string { return fmt.Sprintf("- (event) Correction p2: line %d \"x\" was a Hand-edit\n", n) }
	for _, c := range []struct {
		name, log string
		floor     int
		want      int
	}{
		{"none", "- (decision) a\n", 0, 0},
		{"two", r + r, 0, 2},
		{"one is committed", r + r, 1, 1},
		{"all are committed", r + r, 2, 0},
		{"an unphrased one never counts", joinSpecTestHand + r, 0, 1},
		{"corrected, then rendered", r + fix(1) + r, 0, 1},
		{"corrected and nothing rendered after", r + fix(1), 0, 1},
		{"corrected twice counts once", r + fix(1) + fix(1) + r, 0, 1},
		{"the first correction decides", r + fix(1) + r + fix(1), 0, 1},
		{"a correction of a committed line", r + fix(1) + r, 1, 1},
		{"a correction of a line that is no render", r + fix(2) + r, 0, 2},
		{"a correction above the line it names", fix(2) + r + r, 0, 2},
	} {
		if got := joinSpecUncorrected(joinSpecTestLog(c.log), c.floor); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

func TestJoinSpecFloor(t *testing.T) {
	const fm, fm2 = "---\nu: 1\n---\n", "---\nu: 2\nv: 3\n---\n"
	for _, c := range []struct {
		name, now, committed string
		floor                int
		ok                   bool
	}{
		{"a line was added and the frontmatter rewritten", fm2 + "a\nb\n", fm + "a\n", 5, true},
		{"unchanged", fm + "a\n", fm + "a\n", 4, true},
		{"a committed line was changed", fm + "A\nb\n", fm + "a\n", 0, false},
		{"a committed line was cut", fm + "a\n", fm + "a\nb\n", 0, false},
		{"a committed line grew", fm + "ab\n", fm + "a\n", 0, false},
		{"nothing committed", fm + "a\n", "", 3, true},
		{"the committed frontmatter never closed", "a\n", "---\nz\n", 0, true},
	} {
		if n, ok := joinSpecFloor(joinSpecTestLog(c.now), joinSpecTestLog(c.committed)); n != c.floor || ok != c.ok {
			t.Errorf("%s: got %d %v", c.name, n, ok)
		}
	}
}

func TestJoinSpecWrites(t *testing.T) {
	row := func(kind, ts, path, more string) string {
		return fmt.Sprintf(`{"kind":%q,"ts":%s,"path":%q%s}`, kind, ts, path, more)
	}
	const early, at, late = `"2030-01-01T00:00:00Z"`, `"2030-01-02T00:00:00Z"`, `"2030-01-03T00:00:00Z"`
	const floor, until = "2030-01-02T00:00:00Z", "2030-01-02T12:00:00Z"
	const agent = `,"agent_id":"a1","tool":"Write"`
	const lead = `,"actor":"session","tool":"Write"`
	for _, c := range []struct {
		name, row      string
		specs, memlogs int
	}{
		{"an agent's write at the floor", row("artifact-write", at, "S", agent), 1, 0},
		{"before the floor", row("artifact-write", early, "S", agent), 0, 0},
		{"after the window still counts for the SPEC", row("artifact-write", late, "S", agent), 1, 0},
		{"an edit", row("artifact-write", at, "S", `,"agent_id":"a1","tool":"Edit"`), 0, 0},
		{"no agent", row("artifact-write", at, "S", `,"tool":"Write"`), 0, 0},
		{"an empty agent", row("artifact-write", at, "S", `,"agent_id":"","tool":"Write"`), 0, 0},
		{"another path", row("artifact-write", at, "s", agent), 0, 0},
		{"a time that is no text", row("artifact-write", "5", "S", agent), 0, 0},
		{"the lead's sealed write", row("content-seal", at, "S", lead), 1, 0},
		{"the lead's sealed edit", row("content-seal", at, "S", `,"actor":"session","tool":"Edit"`), 0, 0},
		{"the lead's before the floor", row("content-seal", early, "S", lead), 0, 0},
		{"an agent's seal", row("content-seal", at, "S", `,"actor":"agent"`+agent), 0, 0},
		{"the memlog in the window", row("artifact-write", at, "M", `,"agent_id":"a1","tool":"Edit"`), 0, 1},
		{"the memlog after the window", row("artifact-write", late, "M", agent), 0, 0},
		{"the lead's memlog write", row("content-seal", at, "M", lead), 0, 0},
	} {
		rows, _, answer := record.ArtifactParse([]byte(c.row + "\n"))
		if answer != record.ArtifactOK {
			t.Fatalf("%s: %s", c.name, answer)
		}
		if s, m := joinSpecWrites(rows, "M", "S", floor, floor, until); s != c.specs || m != c.memlogs {
			t.Errorf("%s: got %d %d", c.name, s, m)
		}
	}
	rows, _, _ := record.ArtifactParse([]byte(row("artifact-write", early, "S", agent)))
	if s, _ := joinSpecWrites(rows, "M", "S", "", "", ""); s != 1 {
		t.Errorf("with no floor every row counts: %d", s)
	}
}

func TestJoinSpecUnwritten(t *testing.T) {
	for _, c := range []struct {
		name  string
		in    joinSpecCount
		state string // "" is a refusal
	}{
		{"no more renders than writes", joinSpecCount{Renders: 1, Specs: 1}, "ok"},
		{"one render too many", joinSpecCount{Renders: 2, Specs: 1}, ""},
		{"the same in a join", joinSpecCount{Renders: 2, Specs: 1, Join: true, Window: true, Memlogs: 1}, "deferred"},
		{"a join whose window wrote no memlog", joinSpecCount{Renders: 2, Specs: 1, Join: true, Window: true}, "ok"},
	} {
		var o joinSpecOut
		joinSpecUnwritten(&o, c.in)
		if o.State != c.state || (c.state == "") != (len(o.Refusals) == 1) {
			t.Errorf("%s: %+v", c.name, o)
		}
	}
	tail := "a Render line whose writer made no Write of SPEC.md is a Hand-edit. A lead re-render is sanctioned: Write SPEC.md whole with the Write tool, then append the Render line. Otherwise correct it (a remediator dispatched as a repair-single, or the lead): append '- (event) Correction <pass>: line <n> \"<false Render line>\" was a Hand-edit', walk every (decision) since the last true Render, Write SPEC.md whole, then append '- (event) Render <new pass label>: re-derived from memlog through <last decision>'"
	var rec, join, quiet, bare joinSpecOut
	joinSpecUnwritten(&rec, joinSpecCount{Name: "M", Spec: "S", Renders: 2, Specs: 1})
	joinSpecUnwritten(&join, joinSpecCount{Name: "M", Spec: "S", Floor: "T", Renders: 2, Specs: 1, Memlogs: 3, Window: true, Join: true})
	joinSpecUnwritten(&quiet, joinSpecCount{Name: "M", Spec: "S", Floor: "T", Renders: 1, Specs: 1, Memlogs: 3, Window: true, Join: true})
	joinSpecUnwritten(&bare, joinSpecCount{Name: "M", Spec: "S"})
	want := []string{
		"M: 2 uncorrected Render line(s) since its last commit and only 1 Write row(s) of S since then: " + tail,
		"SPEC-RENDER: DEFERRED -- M: 2 uncorrected Render line(s) since its last commit (T) and only 1 Write row(s) of S since then: " + tail + "; --sources/--escalations refuse an unwritten Render",
		"SPEC-RENDER: M -- 1 uncorrected Render line(s) since its last commit (T), 1 Write row(s) of SPEC.md since then; 3 write(s) of the memlog in this window",
		"SPEC-RENDER: M -- 0 uncorrected Render line(s) since its last commit, 0 Write row(s) of SPEC.md since then; 0 write(s) of the memlog",
	}
	got := []string{strings.Join(rec.Refusals, "|"), strings.Join(join.Lines, "|"), strings.Join(quiet.Lines, "|"), strings.Join(bare.Lines, "|")}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestJoinSpecRows(t *testing.T) {
	for _, c := range []struct {
		name, text string
		rows       int
		ok         bool
	}{
		{"values that are not objects", "5\n[1]\n{\"kind\":\"x\"}\nnull\n", 1, true},
		{"an object over two lines", "{\"kind\":\n\"x\"}\n", 1, true},
		{"two objects on a line", "{}{}\n", 2, true},
		{"a torn object", "{\"kind\":\"x\"}\n{\"kin", 0, false},
		{"no JSON", "{}\nhello\n", 0, false},
	} {
		if rows, ok := joinSpecRows([]byte(c.text)); ok != c.ok || len(rows) != c.rows {
			t.Errorf("%s: got %d %v", c.name, len(rows), ok)
		}
	}
}

func TestJoinSpecPick(t *testing.T) {
	name := "/k/" + record.JoinMemlogName
	for _, c := range []struct{ path, sprint, want string }{
		{"r/specs/s7" + name, "7", "r/specs/s7" + name},
		{"specs/s7" + name, "", "specs/s7" + name},
		{"r/specs/s70" + name, "7", ""},
		{"r/specs/s70" + name, "", "r/specs/s70" + name},
		{"r/myspecs/s7" + name, "7", ""},
		{"r/specs/s7/k" + name, "7", ""},
		{"r/specs/s7/k/SPEC.md", "7", ""},
		{"r/specs/s7" + name + "x", "7", ""},
	} {
		if got := joinSpecPick([]string{"a.md", c.path}, c.sprint); got != c.want {
			t.Errorf("%s for sprint %q: got %q", c.path, c.sprint, got)
		}
	}
}
