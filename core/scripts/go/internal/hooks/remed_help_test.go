package hooks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// The passes of the test projects. The clock of a test World stands at 03:04:05 on 2 January 2030.
const (
	remedOld   = "planning-20300102T010000Z"
	remedPass1 = "planning-20300102T020000Z"
	remedPass2 = "story-20300102T023000Z"
	remedWho   = "remediator-s7-gate3"
	remedSaid  = "go on past the planning gate"
	remedAt    = "2030-01-02T01:30:00Z"
)

// remedBox is a project with a pipeline in it, a session's transcript and a home of its own.
type remedBox struct {
	t          *testing.T
	w          base.World
	c          *basetest.Control
	transcript string
}

func remedNew(t *testing.T, opts ...basetest.Option) *remedBox {
	t.Helper()
	w, c := basetest.World(t, opts...)
	return remedOver(t, w, c)
}

// remedTrees is the box over a copy of a repository with linked worktrees, and their places.
func remedTrees(t *testing.T, made *basetest.Prepared) (*remedBox, basetest.Places) {
	t.Helper()
	w, c, places := made.Copy(t)
	return remedOver(t, w, c), places
}

func remedOver(t *testing.T, w base.World, c *basetest.Control) *remedBox {
	t.Helper()
	b := &remedBox{t: t, w: w, c: c, transcript: filepath.Join(t.TempDir(), "session.jsonl")}
	b.put(remedState+record.SnapshotName, "# snapshot\n")
	origin, err := record.StatefileOriginPath(w)
	if err != nil {
		t.Fatal(err)
	}
	b.put(origin, string(remedShipped(t, "harness-origin.json")))
	dir := "core/skills/ai-" + "dlc/"
	if w.Layout == base.Installed {
		dir = ".claude/skills/ai-" + "dlc/"
	}
	b.put(dir+"enforcement-map.yaml", "catalog: core\nchecks:\n  - id: \"3\"\n    title: three\n  - id: 3a\n    title: three a\n  - id: 4\n    title: four\n")
	b.put(remedState+record.GatelogMetricsRel, "") // a lifetime is counted in gates: with no file none is in force
	c.SetEnv("TZ", "UTC")
	c.SetEnv("HOME", t.TempDir())
	b.put(b.transcript, remedUser(remedAt, remedSaid)+remedUser("2030-01-02T01:40:00Z", "dispatched "+remedWho))
	return b
}

// remedShipped is a schema file of the tree the test stands in.
func remedShipped(t *testing.T, name string) []byte {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for ; ; d = filepath.Dir(d) {
		for _, rel := range []string{"core/schemas/", ".claude/schemas/"} {
			if data, err := os.ReadFile(filepath.Join(d, rel, name)); err == nil {
				return data
			}
		}
		if filepath.Dir(d) == d {
			t.Fatal(name + " is in neither layout above the test")
		}
	}
}

func remedUser(at, text string) string {
	b, _ := json.Marshal(map[string]any{"type": "user", "timestamp": at, "message": map[string]any{"role": "user", "content": text}})
	return string(b) + "\n"
}

func (b *remedBox) path(p string) string {
	if strings.HasPrefix(p, "/") {
		return p
	}
	return filepath.Join(b.w.Root, p)
}

func (b *remedBox) put(p, text string) {
	b.t.Helper()
	p = b.path(p)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		b.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		b.t.Fatal(err)
	}
	if err := os.Chtimes(p, basetest.Start, basetest.Start); err != nil {
		b.t.Fatal(err)
	}
}

func (b *remedBox) read(p string) string {
	b.t.Helper()
	data, err := os.ReadFile(b.path(p))
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		b.t.Fatal(err)
	}
	return string(data)
}

func (b *remedBox) flow() string {
	return strings.TrimPrefix(b.read(record.HandoffLogPath(b.w)), record.HandoffLogHeader)
}

// remedFail is a verdict document; each check is an id, or an id and "=waiver id" for a waived one.
func remedFail(catalog string, ids ...string) string {
	rows := []map[string]string{}
	for _, id := range ids {
		if at := strings.Index(id, "="); at >= 0 {
			rows = append(rows, map[string]string{"check_id": id[:at], "verdict": "FAIL_WAIVED", "waiver_id": id[at+1:]})
			continue
		}
		rows = append(rows, map[string]string{"check_id": id, "verdict": "FAIL"})
	}
	rows = append(rows, map[string]string{"check_id": "9", "verdict": "PASS"})
	b, _ := json.Marshal(map[string]any{"catalog": catalog, "gate_series_id": "planning-s7-1", "verdicts": rows})
	return string(b)
}

// verdict puts a pass's file; bound also leaves the row of the teammate that wrote it.
func (b *remedBox) verdict(stem, text string, bound bool) {
	b.t.Helper()
	b.put(remedState+remedGateDir+stem+remedVerdictSuffix, text)
	b.writes("2030-01-01T00:00:00Z", "older-20300101T000000Z")
	if bound {
		b.writes("2030-01-02T02:59:00Z", stem)
	}
}

func (b *remedBox) writes(ts, stem string) {
	b.t.Helper()
	if err := record.StatefileVerdictAppend(b.w, record.StatefileVerdictWrite{V: 1, TS: ts, Stem: stem, AgentID: "a1b2c3d4e"}); err != nil {
		b.t.Fatal(err)
	}
}

// call runs the check on one Edit by the lead; more changes the payload.
func (b *remedBox) call(file string, more ...func(p *Payload)) Answer {
	b.t.Helper()
	in, _ := json.Marshal(map[string]string{"file_path": file, "old_string": "a", "new_string": "b"})
	p := Payload{Event: evPre, SessionID: "s-1", TranscriptPath: b.transcript, ToolName: "Edit", ToolUseID: "toolu_1", ToolInput: in}
	for _, f := range more {
		f(&p)
	}
	return remedCheck(b.w, p)
}

func remedAgentCallOf(id string) func(p *Payload) { return func(p *Payload) { p.AgentID = id } }

func remedLeft(b *remedBox, d time.Duration) func(p *Payload) {
	return func(p *Payload) { p.Deadline = b.w.Now().Add(d) }
}

// allow and deny hold one answer; a deny must hold every one of the words.
func (b *remedBox) allow(name, file string, more ...func(p *Payload)) {
	b.t.Helper()
	if a := b.call(file, more...); a.Deny != "" {
		b.t.Errorf("%s: %s is refused: %.300s", name, file, a.Deny)
	}
}

func (b *remedBox) deny(name, file string, words []string, more ...func(p *Payload)) string {
	b.t.Helper()
	a := b.call(file, more...)
	if a.Deny == "" {
		b.t.Errorf("%s: %s is allowed", name, file)
	}
	for _, x := range words {
		if !strings.Contains(a.Deny, x) {
			b.t.Errorf("%s: the refusal does not say %q: %.600s", name, x, a.Deny)
		}
	}
	return a.Deny
}

// escalate writes the escalation file: each entry is a header, a status and what it suppresses.
func (b *remedBox) escalate(entries ...string) { b.put(remedPending, strings.Join(entries, "\n")) }

func remedEntryText(head, status, target, auth string) string {
	s := "## " + head + "\n**S" + "tatus:** " + status + " (operator)\n"
	if target != "" {
		s += "**Suppresses:** " + target + " — why\n**Expires after:** 2\n"
	}
	return s + "**Operator authorization:** " + auth + "\n"
}

func remedQuoted(at, quote string) string { return at + " | \"" + quote + "\"" }

func remedRepairText(nonce, who, checks string) string {
	return "# repair\n- gate_nonce: " + nonce + "\n- remediator_agent_id: " + who + "\n- repaired_checks: " + checks + "\n"
}
