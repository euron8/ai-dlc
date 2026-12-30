package round

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func joinRulingTestPut(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

const joinRulingTestWords = "the operator's words ('- ruling: <ISO>' or '- ruling: <sha256>')"

func TestJoinRulingHistories(t *testing.T) {
	w, _ := basetest.World(t)
	hex := strings.Repeat("0a", 32)
	iso := "2030-01-01T00:00:00Z"
	requests, answers := record.HistoryRequestsPath(w), record.HistoryAnswersPath(w)
	head := "5.md: the F-1 entry's ruling cite '"
	none := func(cite, path string) string {
		return head + cite + "' resolves to nothing in " + path + "; an operator-ruling applies an answer the operator gave, and the cite is how the join finds it"
	}
	neither := func(cite string) string {
		return head + cite + "' is neither an ISO stamp nor 64 lowercase hex characters, and is no DP-<s>-<n> id"
	}
	ask := func(cite string) []string {
		t.Helper()
		refusals, notes, fault := joinRulingCheck(w, []joinRulingCite{{File: "5.md", Part: "5.md", Entry: "F-1", Cite: cite, ID: "F-1"}}, "/r/planning-artifacts/s7/shards/x", "")
		if fault != "" || notes != nil {
			t.Errorf("%q: fault %q notes %q", cite, fault, notes)
		}
		return refusals
	}
	// With no history on disk nothing resolves.
	if got := ask(iso); !reflect.DeepEqual(got, []string{none(iso, requests)}) {
		t.Errorf("no requests history: %q", got)
	}
	if got := ask(hex); !reflect.DeepEqual(got, []string{none(hex, answers)}) {
		t.Errorf("no answers history: %q", got)
	}
	joinRulingTestPut(t, requests, "# H\n\n"+record.DecHistFormat(record.DecHistEntry{Heading: iso + " -- (typed)", Body: "words"})+
		record.DecHistFormat(record.DecHistEntry{Heading: "2030-01-01T00:00:01Z -- /a-command", After: []string{"- SHA256: " + strings.Repeat("0b", 32)}, Body: "x"}))
	joinRulingTestPut(t, answers, "# H\n\n"+record.DecHistFormat(record.DecHistEntry{Heading: iso + " -- q", After: []string{"- SHA256: " + hex}, Body: "yes"}))
	for _, c := range []struct{ label, cite, want string }{
		{"a typed request", iso, ""},
		{"an answer", hex, ""},
		{"an answer with its label", "SHA256:  " + hex, ""},
		{"a request that was a command", "2030-01-01T00:00:01Z", none("2030-01-01T00:00:01Z", requests)},
		{"a request never made", "2030-01-01T00:00:02Z", none("2030-01-01T00:00:02Z", requests)},
		{"a request's hash", strings.Repeat("0b", 32), none(strings.Repeat("0b", 32), answers)},
		{"a hash in capitals", strings.Repeat("0A", 32), neither(strings.Repeat("0A", 32))},
		{"a hash one short", hex[1:], neither(hex[1:])},
		{"a time and more", iso + " -- (typed)", neither(iso + " -- (typed)")},
		{"a line number", "12", neither("12")},
		{"an id with a tail", "DP-7-1x", neither("DP-7-1x")},
		{"an id under a hash's label", "SHA256: DP-7-1", neither("SHA256: DP-7-1")},
		{"a label alone", "SHA256: ", "5.md: the F-1 entry is dispositioned operator-ruling and carries no '- ruling:' cite; name the operator's answer as '- ruling: <ISO>' (an operator-requests-history.md heading) or '- ruling: <sha256>' (an operator-answers-history.md SHA256 line), or a released decision as '- ruling: DP-<s>-<n>'"},
	} {
		if got := strings.Join(ask(c.cite), "\n"); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.label, got, c.want)
		}
	}
}

// A time or a hash that stands only inside a message's body resolves nothing; the same line of a real entry does.
func TestJoinRulingQuoted(t *testing.T) {
	w, _ := basetest.World(t)
	requests, answers := record.HistoryRequestsPath(w), record.HistoryAnswersPath(w)
	const realAt, quotedAt = "2030-01-01T00:00:00Z", "2030-01-01T00:00:09Z"
	realHex, quotedHex := strings.Repeat("0a", 32), strings.Repeat("0c", 32)
	// An entry of another tree, pasted whole into a message: it is on record in neither history.
	quoted := "see\n" + record.DecHistFormat(record.DecHistEntry{Heading: quotedAt + " -- (typed)", After: []string{"- SHA256: " + quotedHex}, Body: "other words"})
	joinRulingTestPut(t, requests, "# H\n\n"+record.DecHistFormat(record.DecHistEntry{Heading: realAt + " -- (typed)", Body: quoted}))
	joinRulingTestPut(t, answers, "# H\n\n"+record.DecHistFormat(record.DecHistEntry{Heading: realAt + " -- q", After: []string{"- SHA256: " + realHex}, Body: "yes"})+record.DecHistFormat(record.DecHistEntry{Heading: realAt + " -- AskUserQuestion", Body: quoted}))
	none := func(cite, path string) string {
		return "5.md: the F-1 entry's ruling cite '" + cite + "' resolves to nothing in " + path + "; an operator-ruling applies an answer the operator gave, and the cite is how the join finds it"
	}
	for _, c := range []struct{ label, cite, want string }{
		{"a time inside a message", quotedAt, none(quotedAt, requests)},
		{"a time of a real entry", realAt, ""},
		{"a hash inside a message", quotedHex, none(quotedHex, answers)},
		{"a hash of a real entry", realHex, ""},
	} {
		refusals, _, fault := joinRulingCheck(w, []joinRulingCite{{File: "5.md", Part: "5.md", Entry: "F-1", ID: "F-1", Cite: c.cite}}, "/r/planning-artifacts/s7/shards/x", "")
		if got := strings.Join(refusals, "\n"); got != c.want || fault != "" {
			t.Errorf("%s: %q, fault %q, want %q", c.label, got, fault, c.want)
		}
	}
}

// An entry cut off before its closing fence holds the entry after it, whose time then resolves no cite.
func TestJoinRulingAfterCutOff(t *testing.T) {
	w, _ := basetest.World(t)
	requests := record.HistoryRequestsPath(w)
	const at = "2030-01-01T00:00:05Z"
	next := record.DecHistFormat(record.DecHistEntry{Heading: at + " -- (typed)", Body: "yes"})
	ask := func(history string) string {
		t.Helper()
		joinRulingTestPut(t, requests, "# H\n\n"+history+next)
		refusals, _, fault := joinRulingCheck(w, []joinRulingCite{{File: "5.md", Part: "5.md", Entry: "F-1", ID: "F-1", Cite: at}}, "/r/planning-artifacts/s7/shards/x", "")
		if fault != "" {
			t.Errorf("fault %q", fault)
		}
		return strings.Join(refusals, "\n")
	}
	if got := ask("## 2030-01-01T00:00:00Z -- (typed)\n- Bytes: 40\n\n```text\nshort\n"); !strings.Contains(got, "'"+at+"' resolves to nothing in "+requests+";") {
		t.Errorf("behind a cut-off entry: %q", got)
	}
	if got := ask(record.DecHistFormat(record.DecHistEntry{Heading: "2030-01-01T00:00:00Z -- (typed)", Body: "short"})); got != "" {
		t.Errorf("behind a whole entry: %q", got)
	}
}

// The history beside the one a cite names is read too: one that cannot be read is a fault that names it.
func TestJoinRulingOtherHistoryUnreadable(t *testing.T) {
	for _, c := range []struct {
		cite  string
		other func(base.World) string
	}{
		{"2030-01-01T00:00:00Z", record.HistoryAnswersPath},
		{strings.Repeat("0a", 32), record.HistoryRequestsPath},
	} {
		w, _ := basetest.World(t)
		if err := os.MkdirAll(c.other(w), 0o755); err != nil {
			t.Fatal(err)
		}
		refusals, _, fault := joinRulingCheck(w, []joinRulingCite{{File: "5.md", Part: "5.md", Entry: "F-1", ID: "F-1", Cite: c.cite}}, "/r/planning-artifacts/s7/shards/x", "")
		if refusals != nil || !strings.Contains(fault, c.other(w)+" cannot be read") {
			t.Errorf("%s: refusals %q fault %q", c.cite, refusals, fault)
		}
	}
}

// A history that is there and cannot be read is a fault, never an unresolved cite.
func TestJoinRulingHistoryUnreadable(t *testing.T) {
	for _, cite := range []string{"2030-01-01T00:00:00Z", "DP-7-1"} {
		w, _ := basetest.World(t)
		if err := os.MkdirAll(record.HistoryRequestsPath(w), 0o755); err != nil {
			t.Fatal(err)
		}
		cites := []joinRulingCite{{File: "5.md", Entry: "F-1", ID: "F-1"}, {File: "5.md", Part: "5.md", Entry: "F-1", ID: "F-1", Cite: cite}}
		refusals, _, fault := joinRulingCheck(w, cites, "/r/planning-artifacts/s7/shards/x", "")
		if len(refusals) != 1 || !strings.Contains(fault, record.HistoryRequestsPath(w)+" cannot be read") {
			t.Errorf("%s: refusals %q fault %q", cite, refusals, fault)
		}
	}
}

func TestJoinRulingWhere(t *testing.T) {
	const dir = "/r/planning-artifacts/s7/shards/prd-repair-p1"
	part := joinRulingCite{File: "5.md", Part: "5.md", Entry: "F-1 — x", ID: "F-1", Cite: "DP-7-1"}
	rec := part
	rec.File, rec.Part, rec.Record = "prd-repair-p1.md", "5.md", true
	bare := rec
	bare.Part = bare.File
	twin := part
	twin.Other = "F-1 -- more"
	const head = "the F-1 — x entry's ruling cite 'DP-7-1' "
	for _, c := range []struct {
		label       string
		cite        joinRulingCite
		dir, sprint string
		where, want string
	}{
		{"a part, its sprint from its directory", part, dir, "", "prd-repair-p1/5.md", ""},
		{"a part, the sprint named", part, "/r/x", "7", "x/5.md", ""},
		{"a record's part", rec, "", "7", "prd-repair-p1/5.md", ""},
		{"a record under no marker", bare, "", "7", "prd-repair-p1.md", ""},
		{"a part in no slot", part, "/r/x", "", "", "5.md: " + head + "is a decision of sprint 7, and this record's sprint is unknown: the part lies under no planning-artifacts/s<N>/shards/ directory; move it there"},
		{"a part one directory deeper", part, dir + "/y", "0", "", "5.md: " + head + "is a decision of sprint 7, and this record's sprint is unknown: the part lies under no planning-artifacts/s<N>/shards/ directory; move it there"},
		{"a record, no sprint named", rec, dir, "", "", "prd-repair-p1.md: " + head + "is a decision of sprint 7, and this record's sprint is unknown: pass --sprint <N>"},
		{"another sprint", part, dir, "8", "", "5.md: " + head + "is a decision of sprint 7, and this record is sprint 8's; cite " + joinRulingTestWords + " or a decision of sprint 8"},
		{"two entries with the id", twin, dir, "", "", "5.md: " + head + "cannot name it alone: 'F-1 -- more' in the same part has the finding id F-1 too. Give the entries distinct ids, or cite " + joinRulingTestWords},
	} {
		where, refusal := joinRulingWhere(c.cite, c.dir, c.sprint)
		if refusal != c.want || (refusal == "" && where != c.where) {
			t.Errorf("%s: %q, %q", c.label, where, refusal)
		}
	}
}

// joinRulingTestScene is a World with one timed decision, DP-7-1, proceeded, and this session's transcript.
// answer stands in for the check that reads the transcript; asked is what it was asked.
type joinRulingTestScene struct {
	w      base.World
	answer base.Result
	asked  [][]string
}

func joinRulingTestTimed(t *testing.T, extra string) *joinRulingTestScene {
	w, c := basetest.World(t)
	s := &joinRulingTestScene{w: w, answer: base.Result{Values: map[string]string{
		"answer": "MATCH 2030-01-02T02:00:00Z 2030-01-02T03:00:00Z 2030-01-02T03:01:00Z"}}}
	basetest.Stub(t, record.DecSteeringVerb, func(_ base.World, args []string) base.Result {
		s.asked = append(s.asked, args)
		return s.answer
	})
	home := t.TempDir()
	c.SetEnv("HOME", home)
	c.SetEnv("CLAUDE_CODE_SESSION_ID", "s1")
	joinRulingTestPut(t, filepath.Join(home, ".claude", "projects", record.TranscriptSlug(w.Root), "s1.jsonl"), "{}\n")
	joinRulingTestPut(t, record.DecPendingPaths(w)[0], "# Pending\n\n## E-1 2030-01-02T02:00:00Z which way\n**Status:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation; which way\n**Veto window:** open — DP-7-1\n**Filed at step:** requirements.md\n**Proceeds at:** 2030-01-02T03:00:00Z\n**Proceeded:** 2030-01-02T03:01:00Z\n"+extra)
	return s
}

func (s *joinRulingTestScene) check() (refusals, notes []string, fault string) {
	return joinRulingCheck(s.w, []joinRulingCite{{File: "5.md", Part: "5.md", Entry: "F-1 — x", ID: "F-1", Cite: "DP-7-1"}}, "/r/planning-artifacts/s7/shards/prd-repair-p1", "")
}

func TestJoinRulingTimed(t *testing.T) {
	const bound = "RULING F-1 in prd-repair-p1/5.md"
	const head = "5.md: the F-1 — x entry's ruling cite 'DP-7-1' "

	s := joinRulingTestTimed(t, "")
	if refusals, notes, fault := s.check(); refusals != nil || notes != nil || fault != "" {
		t.Errorf("released: %q %q %q", refusals, notes, fault)
	}
	if len(s.asked) != 1 || !strings.Contains(strings.Join(s.asked[0], "|"), "--binds-badged|"+bound+"|") {
		t.Errorf("asked: %q", s.asked)
	}

	s = joinRulingTestTimed(t, "")
	s.answer.Values["late"] = "2030-01-02T03:02:00Z"
	want := "NOTE: 5.md: DP-7-1: LATE-OPERATOR-RECORD 2030-01-02T03:02:00Z -- read that message; when it answers this decision write **Reversed:** in its entry"
	if refusals, notes, fault := s.check(); refusals != nil || !reflect.DeepEqual(notes, []string{want}) || fault != "" {
		t.Errorf("a late message: %q %q %q", refusals, notes, fault)
	}

	s = joinRulingTestTimed(t, "")
	joinRulingTestPut(t, record.HistoryRequestsPath(s.w), "# H\n\n## 2030-01-02T02:30:00Z -- (typed)\n- Pending decision: DP-7-1\n\nno\n")
	if refusals, _, fault := s.check(); fault != "" || len(refusals) != 1 ||
		refusals[0] != head+"was answered by the operator; cite that answer's own heading in place of the decision, as '- ruling: <ISO>': 2030-01-02T02:30:00Z -- (typed)" {
		t.Errorf("answered: %q %q", refusals, fault)
	}

	s = joinRulingTestTimed(t, "")
	s.answer = base.Result{Exit: 1, Values: map[string]string{"answer": "NOMATCH-UNBOUND x"}}
	if refusals, _, fault := s.check(); fault != "" || len(refusals) != 1 || !strings.HasPrefix(refusals[0], head+"does not release it (NOMATCH-UNBOUND x") ||
		!strings.HasSuffix(refusals[0], "); its (Recommended) line must carry '"+bound+"'. Cite "+joinRulingTestWords+" or a decision released for this entry") {
		t.Errorf("bound to another entry: %q %q", refusals, fault)
	}

	s = joinRulingTestTimed(t, "**Reversed:** by the operator\n")
	if refusals, _, fault := s.check(); fault != "" || len(refusals) != 1 ||
		refusals[0] != head+"does not release it (TIMED-REVERSED DP-7-1 was reversed and releases nothing again; only the operator's own words do); cite "+joinRulingTestWords+" or a decision released for this entry" {
		t.Errorf("reversed: %q %q", refusals, fault)
	}
	if out := s.w.Stdout.(interface{ String() string }); out.String() != "" {
		t.Errorf("printed %q", out.String())
	}
}

// A check that could not be asked at all releases nothing and refuses nothing.
func TestJoinRulingTimedFault(t *testing.T) {
	s := joinRulingTestTimed(t, "")
	refusals, _, fault := joinRulingCheck(s.w, []joinRulingCite{{File: "5.md", Part: "5.md", Entry: "--x", ID: "--x", Cite: "DP-7-1"}}, "/r/planning-artifacts/s7/shards/p", "")
	if refusals != nil || !strings.HasPrefix(fault, "5.md: the timed-decision check of DP-7-1 could not run (exit 2): ") {
		t.Errorf("%q %q", refusals, fault)
	}
}

// An entry with no byte count, or a wrong one, is not read. The refusal of a cite of it says so and what to do, and the
// same cite of a sound entry resolves.
func TestJoinRulingDamaged(t *testing.T) {
	w, _ := basetest.World(t)
	requests, answers := record.HistoryRequestsPath(w), record.HistoryAnswersPath(w)
	const soundAt, handAt, wrongAt, noneAt = "2030-01-01T00:00:00Z", "2030-01-01T00:00:01Z", "2030-01-01T00:00:02Z", "2030-01-01T00:00:03Z"
	soundHex, handHex := strings.Repeat("0a", 32), strings.Repeat("0b", 32)
	sound := func(heading, hash, body string) string {
		e := record.DecHistEntry{Heading: heading, Body: body}
		if hash != "" {
			e.After = []string{"- SHA256: " + hash}
		}
		return record.DecHistFormat(e)
	}
	wrong := strings.Replace(sound(wrongAt+" -- (typed)", "", "words"), "- Bytes: 5", "- Bytes: 6", 1)
	joinRulingTestPut(t, requests, "# H\n\n"+sound(soundAt+" -- (typed)", "", "words")+"## "+handAt+" -- (typed)\nwords\n\n"+wrong)
	joinRulingTestPut(t, answers, "# H\n\n## "+handAt+" -- q\n- SHA256: "+soundHex+"\n\n## "+handAt+" -- q\n- SHA256: "+handHex+"\n\n"+sound(soundAt+" -- q", soundHex, "yes"))
	damaged := func(cite, path string) string {
		return "5.md: the F-1 entry's ruling cite '" + cite + "' names a damaged entry of " + path + " (no byte count, or one that does not match its body), and a damaged entry is not read; the operator gives the ruling again, and the new time or hash is cited"
	}
	for _, c := range []struct{ label, cite, want string }{
		{"a sound request", soundAt, ""},
		{"a request with no count", handAt, damaged(handAt, requests)},
		{"a request with a wrong count", wrongAt, damaged(wrongAt, requests)},
		{"a request never made", noneAt, "5.md: the F-1 entry's ruling cite '" + noneAt + "' resolves to nothing in " + requests + "; an operator-ruling applies an answer the operator gave, and the cite is how the join finds it"},
		{"an answer with no count", handHex, damaged(handHex, answers)},
		{"a hash in a sound entry and in a damaged one", soundHex, ""},
	} {
		refusals, _, fault := joinRulingCheck(w, []joinRulingCite{{File: "5.md", Part: "5.md", Entry: "F-1", Cite: c.cite, ID: "F-1"}}, "/r/planning-artifacts/s7/shards/x", "")
		if got := strings.Join(refusals, "\n"); got != c.want || fault != "" {
			t.Errorf("%s: fault %q\n got %q\nwant %q", c.label, fault, got, c.want)
		}
	}
}
