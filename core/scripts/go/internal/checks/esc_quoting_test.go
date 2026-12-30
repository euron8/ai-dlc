package checks

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// escQuoteRecorded is a typed request on record, and so what a message that pastes it quotes.
func escQuoteRecorded(body string, fields ...string) string {
	return record.DecHistFormat(record.DecHistEntry{Heading: "2030-01-01T00:00:00Z -- (typed)", Before: append([]string{"- Session: s-0"}, fields...), Body: body})
}

// escQuoteProject is a project outside the World's own: a directory with the output directory, and in its requests
// history the text, when there is one.
func escQuoteProject(t *testing.T, requests string) (root, pending string) {
	t.Helper()
	root = t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, record.OutputName), 0o755); err != nil {
		t.Fatal(err)
	}
	if requests != "" {
		escTestPut(t, filepath.Join(root, record.OutputName, record.HistoryRequestsName), requests)
	}
	return root, escTestPending(root)
}

func escQuoteTurn(at, role string, content any) string {
	message := map[string]any{"role": role, "content": content}
	rec := map[string]any{"type": role, "timestamp": at, "message": message}
	if role == "assistant" {
		rec["entrypoint"], message["id"], message["stop_reason"] = "cli", "m-"+at, "end_turn"
	}
	line, _ := json.Marshal(rec)
	return string(line) + "\n"
}

// escQuoteBlind fails every look for one project's output directory.
type escQuoteBlind struct {
	base.FS
	at string
}

func (b escQuoteBlind) Stat(path string) (base.Info, error) {
	if path == b.at {
		return base.Info{}, &fs.PathError{Op: "stat", Path: path, Err: errors.New("refused")}
	}
	return b.FS.Stat(path)
}

// Words that stand only in an entry recorded by the project of the escalation file, and pasted into a message, are not
// the operator's, though the program's own root has no history of them.
func TestEscQuotedByTheFilesProject(t *testing.T) {
	const label = "**Operator authorization:** "
	recorded := escQuoteRecorded(escCitedMore)
	pasted := escTestEntry("## S50 a", "RESOLVED", label+escCitedMoreAt+` | "`+escCitedMore+`"`)
	own := escTestEntry("## S50 a", "RESOLVED", escTestCite)
	world := func(t *testing.T) (base.World, *basetest.Control, string) {
		w, ctl, dir := escTestWorld(t)
		escTestPut(t, dir+"/later.jsonl", escQuoteTurn(escCitedMoreAt, "user", recorded))
		return w, ctl, dir
	}
	link := func(t *testing.T, to, at string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, at); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name    string
		theirs  string // the other project's requests history
		roots   string // the World's
		entry   string
		exit    int
		verdict string
	}{
		{"a paste the other project recorded", recorded, "", pasted, 1, escRuleUnsaid},
		{"the operator's own words there", recorded, "", own, 0, ""},
		{"a paste only the root recorded, the other project stale", "", recorded, pasted, 1, escRuleUnsaid},
		{"a paste nobody recorded", "", "", pasted, 0, ""},
	} {
		w, ctl, dir := world(t)
		_, pending := escQuoteProject(t, c.theirs)
		escTestPut(t, pending, c.entry)
		if c.roots != "" {
			escTestPut(t, record.HistoryRequestsPath(w), c.roots)
		}
		res := EscResolution(w, []string{"sprint", "50", "--escalations", pending, "--dir", dir})
		if res.Exit != c.exit || escTestRuleNames(res) != c.verdict {
			t.Errorf("%s: exit %d rules %q; want %d %q\n%s%s", c.name, res.Exit, escTestRuleNames(res), c.exit, c.verdict, ctl.Stdout(), ctl.Stderr())
		}
	}

	// The project above the path with no link in it: the root's escalation file is a link into the other project.
	w, ctl, dir := world(t)
	_, theirs := escQuoteProject(t, recorded)
	escTestPut(t, theirs, pasted)
	link(t, theirs, escTestPending(w.Root))
	if res := EscResolution(w, []string{"entry", "S50 a", "--dir", dir}); res.Exit != 1 || escTestRuleNames(res) != escRuleUnsaid {
		t.Errorf("entry, a linked file: exit %d rules %q\n%s%s", res.Exit, escTestRuleNames(res), ctl.Stdout(), ctl.Stderr())
	}

	// The project above the path as spelled: its docs directory is a link out of it.
	w, ctl, dir = world(t)
	root, spelled := escQuoteProject(t, recorded)
	away := t.TempDir()
	escTestPut(t, filepath.Join(away, "escalations", filepath.Base(spelled)), pasted)
	link(t, away, filepath.Join(root, "docs"))
	if res := EscResolution(w, []string{"sprint", "50", "--escalations", spelled, "--dir", dir}); res.Exit != 1 || escTestRuleNames(res) != escRuleUnsaid {
		t.Errorf("a linked directory: exit %d rules %q\n%s%s", res.Exit, escTestRuleNames(res), ctl.Stdout(), ctl.Stderr())
	}

	// A history of that project that cannot be read is never an empty one.
	w, ctl, dir = world(t)
	root, pending := escQuoteProject(t, "")
	escTestPut(t, pending, pasted)
	if err := os.Mkdir(filepath.Join(root, record.OutputName, record.HistoryRequestsName), 0o755); err != nil {
		t.Fatal(err)
	}
	args := []string{"sprint", "50", "--escalations", pending, "--dir", dir}
	if res := EscResolution(w, args); res.Exit != 2 || escTestRuleNames(res) != escRuleUnverifiable {
		t.Errorf("an unreadable history: exit %d rules %q\n%s%s", res.Exit, escTestRuleNames(res), ctl.Stdout(), ctl.Stderr())
	}

	// A project that cannot be looked for is no answer.
	w.FS = base.FSOver(escQuoteBlind{w.FS, filepath.Join(root, record.OutputName)}, w.FS)
	if res := EscResolution(w, args); res.Exit != 2 || !strings.Contains(ctl.Stderr(), "cannot be found") {
		t.Errorf("a project that cannot be looked for: exit %d\n%s", res.Exit, ctl.Stderr())
	}
}

// The timed route: a message answers when it does so by the root's quote marks or by those with the escalation file's
// project. A paste of another decision's entry that the project alone recorded
// names no decision in its own words, so it answers this one. The real steering check is under the verb.
func TestEscQuotedByTheFilesProjectTimed(t *testing.T) {
	const id = "DP-7-1"
	const stop = "no, stop that\n"
	other := escQuoteRecorded("keep it", "- Pending decision: DP-7-2")
	mine := escQuoteRecorded("keep it", "- Pending decision: "+id)
	entry := escTestEntry("## S50 the edit", "RESOLVED", escTimedLabel+" "+id)
	block := "DECISION PENDING — " + id + " — proceeding on (Recommended) at 03:00Z unless you answer\n" +
		"- A: RESOLVE S50 the edit (Recommended)\n- B: hold it back"
	acted := []any{map[string]any{"type": "tool_use", "id": "t1", "name": "Bash", "input": map[string]any{"command": "ai-dlc decision proceed " + id}}}
	lay := func(t *testing.T, theirs, message string) (base.World, *basetest.Control, string) {
		w, ctl, _ := escTestWorld(t)
		escUpSession(t, w, ctl)
		session := filepath.Join(record.TranscriptProjectsDir(w), record.TranscriptSlug(w.Root), "s-1.jsonl")
		escTestPut(t, session,
			escQuoteTurn("2030-01-02T02:00:00.000Z", "assistant", []any{map[string]any{"type": "text", "text": block}})+
				escQuoteTurn("2030-01-02T02:30:00.000Z", "user", message)+
				escQuoteTurn("2030-01-02T03:01:00.000Z", "assistant", acted)+
				escQuoteTurn("2030-01-02T03:01:05.000Z", "user", []any{map[string]any{"type": "tool_result", "tool_use_id": "t1", "content": "ok"}}))
		last := time.Date(2030, 1, 2, 4, 0, 0, 0, time.UTC)
		if err := os.Chtimes(session, last, last); err != nil {
			t.Fatal(err)
		}
		_, pending := escQuoteProject(t, theirs)
		escTestPut(t, pending, escUpDecision(id))
		if !strings.Contains(escUpDecision(id), entry) {
			t.Fatal("the decision's file does not hold the entry")
		}
		return w, ctl, pending
	}
	for _, c := range []struct {
		name    string
		theirs  string
		message string
		exit    int
		rules   string
	}{
		{"own words over a paste the other project recorded", other, stop + other, 1, escRuleTimed},
		{"own words that name another decision over that paste", other, "for DP-7-2: " + stop + other, 0, ""},
		{"own words that name another decision over a paste naming this one", mine, "for DP-7-2: " + stop + mine, 1, escRuleTimed},
		{"own words over a paste nobody recorded", "", stop + other, 0, ""},
	} {
		w, ctl, pending := lay(t, c.theirs, c.message)
		res := EscResolution(w, []string{"sprint", "50", "--escalations", pending})
		if res.Exit != c.exit || escTestRuleNames(res) != c.rules {
			t.Errorf("%s: exit %d rules %q; want %d %q\n%s%s", c.name, res.Exit, escTestRuleNames(res), c.exit, c.rules, ctl.Stdout(), ctl.Stderr())
		}
	}

	// A reply is read from the root's history, by that history's marks alone.
	w, ctl, pending := lay(t, other, "thank you")
	escTestPut(t, record.HistoryRequestsPath(w), record.DecHistFormat(record.DecHistEntry{Heading: "2030-01-02T02:40:00Z -- (typed)",
		Before: []string{"- Session: s-1", "- Pending decision: " + id}, Body: "no\n" + strings.TrimRight(other, "\n")}))
	res := record.DecVerify(w, []string{id, "--pending", pending})
	if res.Values["outcome"] != record.DecAnswered || !strings.HasPrefix(res.Values["reply"], "no\n## ") {
		t.Errorf("the reply's words: %v\n%s%s", res.Values, ctl.Stdout(), ctl.Stderr())
	}
}
