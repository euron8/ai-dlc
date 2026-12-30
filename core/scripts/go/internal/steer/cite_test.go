package steer

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const quote = "ship the blue widget now"

// corpus writes the named members into a new directory.
func corpus(t *testing.T, members map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	for name, data := range members {
		put(t, filepath.Join(dir, name), data)
	}
	return dir
}

// oneFile is a corpus of one member holding the lines.
func oneFile(t *testing.T, lines ...any) string {
	return corpus(t, map[string][]byte{"s.jsonl": jsonl(t, lines...)})
}

func cited(w base.World, dir, q string) CiteAnswer {
	return Cite(w, CiteQuery{Corpus: Corpus{Dir: dir}, Quote: q})
}

func question(s int, id string) obj {
	return assistant(s, "m-"+id, toolUse(id, "AskUserQuestion", obj{"questions": []obj{{"question": "Which one?"}}}))
}

func answered(s int, id, pairs string) obj {
	return userBlocks(s, toolResult(id, "User has answered your questions: "+pairs+". You can now continue."))
}

func TestCiteRecordShapes(t *testing.T) {
	w, _ := world(t)
	o := declared(t)
	cases := []struct {
		name  string
		quote string
		lines []any
		match bool
	}{
		{"typed words", quote, []any{userText(5, "ok, "+quote+" please")}, true},
		{"typed words in other case and spacing", quote, []any{userText(5, "Ship  the BLUE\twidget\n now")}, true},
		{"typed words with a reminder block beside them", quote, []any{userText(5, "<system-reminder>x</system-reminder>"+quote)}, true},
		{"an answer to a question", quote, []any{question(4, "q1"), answered(5, "q1", `"Which one?"="`+quote+`"`)}, true},
		{"an answer in a list of text blocks", quote, []any{question(4, "q1"),
			userBlocks(5, toolResult("q1", []obj{textBlock(`"Which one?"="` + quote + `"`)}))}, true},
		{"a slash command's arguments", quote, []any{typedCommand(5, "status", quote)}, true},
		{"a queued message a person typed", quote, []any{attachment(5, obj{"type": "queued_command", "prompt": quote, "origin": obj{"kind": "human"}})}, true},

		{"the question's own text", quote, []any{question(4, "q1"), answered(5, "q1", `"`+quote+`?"="yes, that one please"`)}, false},
		{"a command's name", "ship-the-blue-widget", []any{typedCommand(5, "ship-the-blue-widget", "")}, false},
		{"an answer block that replies to no question", quote, []any{assistant(4, "m1", bash("b1", "cat x")), userBlocks(5, toolResult("b1", `"Which one?"="`+quote+`"`))}, false},
		{"an answer block with no call at all", quote, []any{answered(5, "q9", `"Which one?"="`+quote+`"`)}, false},
		{"tool output", quote, []any{assistant(4, "m1", bash("b1", "cat x")), userBlocks(5, toolResult("b1", quote))}, false},
		{"the lead's own text", quote, []any{said(5, "m1", quote)}, false},
		{"a subagent's text", quote, []any{userText(5, quote).with("isSidechain", true)}, false},
		{"a record the harness marked its own", quote, []any{userText(5, quote).with("isMeta", true)}, false},
		{"a teammate's message", quote, []any{userText(5, "fwd "+realOrigin(t).TeammateTag+">"+quote)}, false},
		{"the compaction prompt", quote, []any{userText(5, CompactResumeOpening+". "+quote)}, false},
		{"a queued message from a task", quote, []any{attachment(5, obj{"type": "queued_command", "prompt": quote, "origin": obj{"kind": "task-notification"}})}, false},
		{"a queued message of no stated origin", quote, []any{attachment(5, obj{"type": "queued_command", "prompt": quote})}, false},
		{"another attachment", quote, []any{attachment(5, obj{"type": "hook_success", "prompt": quote, "origin": obj{"kind": "human"}})}, false},
		{"typed words with no time", quote, []any{userText(5, quote).with("timestamp", nil)}, false},
		{"a system record", quote, []any{obj{"type": "system", "timestamp": at(5), "content": quote}}, false},
	}
	for _, p := range o.Prefixes {
		if strings.HasPrefix(p, commandOpen) {
			continue
		}
		cases = append(cases, struct {
			name  string
			quote string
			lines []any
			match bool
		}{"a prompt the harness raised, prefix " + p[:3], quote, []any{userText(5, p+" "+quote)}, false})
	}
	if len(cases) < 30 {
		t.Fatalf("the declaration gave too few prefixes: %d cases", len(cases))
	}
	for _, c := range cases {
		// A sound record of another kind stands beside every refused one, so the answer is about the record.
		dir := oneFile(t, append([]any{userText(1, "good morning to you all")}, c.lines...)...)
		a := cited(w, dir, c.quote)
		if c.match && (a.Exit != 0 || a.Answer != CiteMatch+" "+at(5) || a.MatchedAt != at(5) || a.Route != RouteTranscript) {
			t.Errorf("%s: refused: %+v", c.name, a)
		}
		if !c.match && (a.Exit != 1 || a.Answer != CiteNoMatch || a.MatchedAt != "" || a.Route != "") {
			t.Errorf("%s: not a plain no: %+v", c.name, a)
		}
	}
	// An answer whose question stands in another member of the corpus.
	dir := corpus(t, map[string][]byte{
		"a.jsonl": jsonl(t, question(4, "q1")),
		"b.jsonl": jsonl(t, answered(5, "q1", `"Which one?"="`+quote+`"`)),
	})
	if a := cited(w, dir, quote); a.Exit != 0 || a.Report != "cite: scanned 2 transcript(s) from "+dir {
		t.Errorf("a question in another member: %+v", a)
	}
	if a := Cite(w, CiteQuery{Corpus: Corpus{Transcript: filepath.Join(dir, "b.jsonl")}, Quote: quote}); a.Exit != 1 || a.Answer != CiteNoMatch {
		t.Errorf("the answer's member alone: %+v", a)
	}
}

func TestQuoteNormalAndFloor(t *testing.T) {
	spaces := "\t\n\v\f\r \u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000\ufeff"
	if n := len([]rune(spaces)); n != 25 {
		t.Fatalf("%d white-space members listed", n)
	}
	for _, s := range spaces {
		x := string(s)
		if got := QuoteNormal(x + "Abc" + x + x + "dEf" + x); got != "abc def" {
			t.Errorf("U+%04X: %q", s, got)
		}
	}
	for _, s := range "\u0085\u200b\u180e" {
		x := string(s)
		if got := QuoteNormal(x + "abc" + x + "def" + x); got != x+"abc"+x+"def"+x {
			t.Errorf("U+%04X is no white space: %q", s, got)
		}
	}
	if QuoteLength("ab\U0001F600") != 4 || QuoteLength("") != 0 || QuoteLength("é") != 1 {
		t.Error("QuoteLength does not count UTF-16 units")
	}
	w, _ := world(t)
	astral := "\U0001F600"
	dir := oneFile(t, userText(5, "aaaaaaaaaaaa bbbbbbbbbbb aaaaaaaaaa"+astral+" "+quote))
	for q, short := range map[string]bool{
		"aaaaaaaaaaaa":           false,
		"bbbbbbbbbbb":            true,
		"  bbbbbbbbbbb \u3000\t": true,
		"aaaaaaaaaa" + astral:    false,
		"aaaaaaaaa" + astral:     true,
		"":                       true,
		" \n ":                   true,
	} {
		a := cited(w, dir, q)
		if short && (a.Exit != 1 || a.Answer != CiteShort || a.Report != "") {
			t.Errorf("%q verified or was read against the corpus: %+v", q, a)
		}
		if !short && a.Exit != 0 {
			t.Errorf("%q refused: %+v", q, a)
		}
	}
	// The floor is decided before any record is read: a corpus that cannot be read still answers it.
	if a := cited(w, corpus(t, nil), "short"); a.Answer != CiteShort {
		t.Errorf("a short quote over an empty corpus: %+v", a)
	}
}

func TestCiteWindowAndSince(t *testing.T) {
	w, c := world(t)
	const said = 20000
	dir := oneFile(t, userText(said, quote))
	written(t, filepath.Join(dir, "s.jsonl"), t0.Add(said*time.Second))
	ask := func(since, authorized string) CiteAnswer {
		return Cite(w, CiteQuery{Corpus: Corpus{Dir: dir}, Quote: quote, Since: since, AuthorizedAt: authorized})
	}
	check := func(name string, a CiteAnswer, match bool) {
		t.Helper()
		if match != (a.Exit == 0) || match != (a.Answer == CiteMatch+" "+at(said)) || !match && a.Answer != CiteNoMatch {
			t.Errorf("%s: %+v", name, a)
		}
	}
	for _, env := range []bool{false, true} {
		if env {
			for _, name := range []string{"AI_DLC_CITE_TOLERANCE", "AI_DLC_CITE_TOLERANCE_SECONDS", "AI_DLC_CITE_FLOOR", "AI_DLC_STEERING_TOLERANCE", "AI_DLC_ACCEPT_CAPTURED"} {
				c.SetEnv(name, "999999")
			}
		}
		check("7200 s before the cited time", ask("", at(said+CiteToleranceSeconds)), true)
		check("7201 s before", ask("", at(said+CiteToleranceSeconds+1)), false)
		check("7200 s after", ask("", at(said-CiteToleranceSeconds)), true)
		check("7201 s after", ask("", at(said-CiteToleranceSeconds-1)), false)
		check("at the lower bound", ask(at(said), ""), true)
		check("before the lower bound", ask(at(said+1), ""), false)
		check("no bound", ask("", ""), true)
	}
	if a := ask("", at(said+CiteToleranceSeconds+1)); !strings.Contains(a.Report, "1 operator turn(s) carried it outside the +/-7200s window") {
		t.Errorf("the report does not say the words were said outside the window: %q", a.Report)
	}
	// A cited time with no zone is UTC whatever the runner's zone; a lower bound with none is the runner's.
	bare := strings.TrimSuffix(at(said+CiteToleranceSeconds), "Z")
	c.SetEnv("TZ", "America/New_York")
	check("a zone-less cited time, runner west of UTC", ask("", bare), true)
	check("a zone-less lower bound, runner west of UTC", ask(strings.TrimSuffix(at(said), "Z"), ""), false)
	check("a zone-less lower bound five hours earlier", ask(strings.TrimSuffix(at(said-5*3600), "Z"), ""), true)
	c.SetEnv("TZ", "UTC")

	// A bound that cannot be read denies; it is never dropped and never "could not run".
	for _, bad := range []string{"yesterday", "2030-13-01T00:00:00Z", "2030-01-02 01:00:00", "1893456000", "2030-02-30"} {
		if a := ask("", bad); a.Exit != 1 || a.Answer != CiteUnparseableAt {
			t.Errorf("--authorized-at %q: %+v", bad, a)
		}
		if a := ask(bad, ""); a.Exit != 1 || a.Answer != CiteNoMatch {
			t.Errorf("--since %q: %+v", bad, a)
		}
	}
}

func TestCiteDisposition(t *testing.T) {
	w, _ := world(t)
	const id = "LR-S12-3"
	for name, c := range map[string]struct {
		quote string
		lines []any
		match bool
	}{
		"one whole answer":             {"strike " + id, []any{question(4, "q1"), answered(5, "q1", `"Residue?"="Strike `+id+`"`)}, true},
		"the answer with its badge":    {"strike " + id, []any{question(4, "q1"), answered(5, "q1", `"Residue?"="strike `+id+` (Recommended)"`)}, true},
		"the quote with the badge":     {"Strike " + id + " (Recommended)", []any{question(4, "q1"), answered(5, "q1", `"Residue?"="strike `+id+`"`)}, true},
		"the second answer of a block": {"confirm " + id, []any{question(4, "q1"), answered(5, "q1", `"A?"="reword LR-S12-1", "B?"="confirm `+id+`"`)}, true},
		"typed words":                  {"strike " + id, []any{userText(5, "strike "+id)}, false},
		"an answer that says more":     {"strike " + id, []any{question(4, "q1"), answered(5, "q1", `"Residue?"="strike `+id+` and the next"`)}, false},
		"an answer for a longer id":    {"strike " + id, []any{question(4, "q1"), answered(5, "q1", `"Residue?"="strike `+id+`1"`)}, false},
		"another disposition":          {"strike " + id, []any{question(4, "q1"), answered(5, "q1", `"Residue?"="reword `+id+`"`)}, false},
		"two answers that join to it":  {"strike " + id, []any{question(4, "q1"), answered(5, "q1", `"A?"="strike", "B?"="`+id+`"`)}, false},
		"a slash command's arguments":  {"strike " + id, []any{typedCommand(5, "status", "strike "+id)}, false},
		"the question names it":        {"strike " + id, []any{question(4, "q1"), answered(5, "q1", `"strike `+id+`?"="yes, strike it now"`)}, false},
		// A quote that only resembles a disposition is an ordinary quote.
		"words about a strike": {"strike " + id + " today", []any{userText(5, "please strike "+id+" today")}, true},
	} {
		a := cited(w, oneFile(t, c.lines...), c.quote)
		if c.match != (a.Exit == 0) || !c.match && a.Answer != CiteNoMatch {
			t.Errorf("%s: %+v", name, a)
		}
	}
}

func TestCiteCorpusAnswers(t *testing.T) {
	w, _ := world(t)
	empty := corpus(t, nil)
	if a := cited(w, empty, quote); a.Exit != 1 || a.Answer != CiteNoMatch || a.Report != "cite: 0 records across 0 transcript(s) from "+empty {
		t.Errorf("an empty directory: %+v", a)
	}
	// A lower bound after every member leaves an empty list, which is a fact about the bound.
	dir := oneFile(t, userText(5, quote))
	if a := Cite(w, CiteQuery{Corpus: Corpus{Dir: dir}, Quote: quote, Since: "2031-01-01T00:00:00Z"}); a.Exit != 1 || a.Answer != CiteNoMatch {
		t.Errorf("a future lower bound: %+v", a)
	}
	// Files that hold no record of the lead are a fact about the corpus.
	for name, lines := range map[string][]any{
		"an empty file":           nil,
		"a subagent's lines only": {userText(5, quote).with("isSidechain", true)},
		"damaged lines only":      {`{"type":"user","message":{"content":"` + quote},
	} {
		if a := cited(w, oneFile(t, lines...), quote); a.Exit != 1 || a.Answer != CiteNoRecords {
			t.Errorf("%s: %+v", name, a)
		}
	}
	// A damaged line beside a sound one neither ends the read nor is a record.
	if a := cited(w, oneFile(t, `{"type":"user","message":{"content":"`+quote, userText(5, quote)), quote); a.Exit != 0 {
		t.Errorf("a damaged line before the carrier: %+v", a)
	}
	if a := cited(w, oneFile(t, userText(4, "good morning to you all"), `{"type":"user","timestamp":"`+at(5)+`","message":{"content":"`+quote+`"`), quote); a.Answer != CiteNoMatch {
		t.Errorf("a damaged carrier: %+v", a)
	}
}

// A refusal says how many damaged lines it was taken without, and its answer and exit are what they were. A match says
// nothing of them.
func TestCiteDamagedLines(t *testing.T) {
	w, _ := world(t)
	hello := userText(4, "good morning to you all")
	carrier := cutLine(t, userText(5, quote), quote)
	for _, c := range []struct {
		name, answer, left string
		lines              []any
	}{
		{"the carrier", CiteNoMatch, "1 damaged line(s) left out, the first is line 2 of ", []any{hello, carrier}},
		{"the question, with its answer whole", CiteNoMatch, "1 damaged line(s) left out, the first is line 1 of ", []any{cutAsk, answered(5, "q1", `"Which one?"="`+quote+`"`)}},
		{"every line", CiteNoRecords, "2 damaged line(s) left out, the first is line 1 of ", []any{carrier, cutReply}},
		{"none", CiteNoMatch, "", []any{hello}},
	} {
		dir := oneFile(t, c.lines...)
		a := cited(w, dir, quote)
		want := "cite: scanned 1 transcript(s) from " + dir + ", no genuine operator message carried it"
		if c.answer == CiteNoRecords {
			want = "cite: 0 records across 1 transcript(s) from " + dir
		}
		if c.left != "" {
			want += "; " + c.left + dir + "/s.jsonl"
		}
		if a.Exit != 1 || a.Answer != c.answer || a.Route != "" || a.Report != want || !reflect.DeepEqual(a.Notes, []string{want}) {
			t.Errorf("%s: %+v, want the report %q", c.name, a, want)
		}
	}
	// Over a directory the lines are added up, and the first is named with its own file.
	dir := corpus(t, map[string][]byte{"a.jsonl": jsonl(t, hello), "b.jsonl": jsonl(t, hello, cutReply), "c.jsonl": jsonl(t, cutReply, cutReply)})
	if a := cited(w, dir, quote); !strings.HasSuffix(a.Report, "; 3 damaged line(s) left out, the first is line 2 of "+dir+"/b.jsonl") {
		t.Errorf("a directory: %+v", a)
	}
	// A last line with no line end may still be being written: it is not counted.
	dir = corpus(t, map[string][]byte{"s.jsonl": append(jsonl(t, hello, cutReply), cutReply...)})
	if a := cited(w, dir, quote); !strings.HasSuffix(a.Report, "; 1 damaged line(s) left out, the first is line 2 of "+dir+"/s.jsonl") {
		t.Errorf("a line still being written: %+v", a)
	}
	dir = oneFile(t, cutReply, userText(5, quote))
	if a := cited(w, dir, quote); a.Exit != 0 || a.Answer != CiteMatch+" "+at(5) || a.Report != "cite: scanned 1 transcript(s) from "+dir {
		t.Errorf("a carrier beside a damaged line: %+v", a)
	}
	// The accepted capture is a match too; the same capture not asked for is a refusal.
	dir = oneFile(t, hello, cutReply)
	history(t, w, entry(strings.Replace(at(10), ".000Z", "Z", 1)+" -- AskUserQuestion", "5e55-gone", true, quote))
	for _, accept := range []bool{true, false} {
		a := Cite(w, CiteQuery{Corpus: Corpus{Dir: dir}, Quote: quote, AuthorizedAt: at(10), AcceptCaptured: accept})
		if (a.Route == RouteCaptured) != accept || strings.Contains(strings.Join(a.Notes, "\n")+a.Report, "damaged") == accept {
			t.Errorf("a captured answer, accepted %v: %+v", accept, a)
		}
	}
}

func TestCiteWindowPrePass(t *testing.T) {
	w, _ := world(t)
	const said = 20000
	early := t0.Add((said - 3*CiteToleranceSeconds) * time.Second)
	members := func(inEarly, inLate []any) string {
		dir := corpus(t, map[string][]byte{"early.jsonl": jsonl(t, inEarly...), "late.jsonl": jsonl(t, inLate...)})
		written(t, filepath.Join(dir, "early.jsonl"), early)
		written(t, filepath.Join(dir, "late.jsonl"), t0.Add(said*time.Second))
		return dir
	}
	ask := func(dir string) CiteAnswer {
		return Cite(w, CiteQuery{Corpus: Corpus{Dir: dir}, Quote: quote, AuthorizedAt: at(said)})
	}
	other := userText(said, "good morning to you all")
	// The carrier in the member that can hold the cited moment: answered from that member alone.
	dir := members([]any{other}, []any{userText(said, quote)})
	if a := ask(dir); a.Exit != 0 || a.Report != "cite: scanned 1 transcript(s) from "+dir+", of 2" {
		t.Errorf("a carrier inside the window set: %+v", a)
	}
	// The carrier in a member last written before the window: the whole corpus answers.
	dir = members([]any{userText(said, quote)}, []any{other})
	if a := ask(dir); a.Exit != 0 || a.Report != "cite: scanned 2 transcript(s) from "+dir {
		t.Errorf("a carrier outside the window set: %+v", a)
	}
	// No carrier: the no is taken over the whole corpus, and says so.
	dir = members([]any{other}, []any{other})
	if a := ask(dir); a.Exit != 1 || a.Answer != CiteNoMatch || !strings.HasPrefix(a.Report, "cite: scanned 2 transcript(s) from "+dir+", no genuine") {
		t.Errorf("no carrier: %+v", a)
	}
	// The window set alone would say "no records"; the corpus does not.
	dir = members([]any{other}, nil)
	if a := ask(dir); a.Answer != CiteNoMatch {
		t.Errorf("an empty window set: %+v", a)
	}
	// An answer whose question is outside the window set is not read without its question: the question's
	// own text must not verify from the window set, and the answer verifies from the whole corpus.
	dir = members([]any{question(said-1, "q1")}, []any{answered(said, "q1", `"Which one?"="`+quote+`"`)})
	if a := ask(dir); a.Exit != 0 || a.Report != "cite: scanned 2 transcript(s) from "+dir {
		t.Errorf("a question outside the window set: %+v", a)
	}
	// Three answers in one record, the middle one's question outside the window set: the window set alone
	// would join the first and the third into words the operator never gave side by side.
	three := userBlocks(said, toolResult("q1", `"A?"="paint the fence"`), toolResult("q2", `"B?"="bright red"`), toolResult("q3", `"C?"="green today"`))
	dir = members([]any{question(said-2, "q2")}, []any{question(said-3, "q1"), question(said-1, "q3"), three})
	if a := Cite(w, CiteQuery{Corpus: Corpus{Dir: dir}, Quote: "paint the fence green today", AuthorizedAt: at(said)}); a.Exit != 1 || a.Answer != CiteNoMatch {
		t.Errorf("words joined across a missing answer: %+v", a)
	}
	if a := Cite(w, CiteQuery{Corpus: Corpus{Dir: dir}, Quote: "fence bright red green", AuthorizedAt: at(said)}); a.Exit != 0 {
		t.Errorf("the three answers as the corpus gives them: %+v", a)
	}
	// A typed carrier in the same record as an unresolved answer block waits for the whole corpus too.
	dir = members([]any{question(said-1, "q1")}, []any{userBlocks(said, toolResult("q1", `"Which one?"="no"`), textBlock(quote))})
	if a := ask(dir); a.Exit != 1 {
		t.Errorf("text beside a tool result is no typed message: %+v", a)
	}
}

// history writes the answers history of the World.
func history(t *testing.T, w base.World, entries ...string) {
	t.Helper()
	put(t, record.HistoryAnswersPath(w), []byte(strings.Join(entries, "")))
}

func entry(heading, session string, tool bool, body string) string {
	e := record.DecHistEntry{Heading: heading, Before: []string{"- Session: " + session}, Body: body}
	if tool {
		e.Before = append(e.Before, "- Tool-use: toolu_01AbCdEf")
	}
	return record.DecHistFormat(e)
}

// wrongHash is the entry with the first digit of its hash changed: still 64 digits, no longer the body's.
func wrongHash(t *testing.T, e string) string {
	t.Helper()
	const label = "- SHA256: "
	i := strings.Index(e, label)
	if i < 0 {
		t.Fatal("the entry has no hash line")
	}
	i += len(label)
	d := byte('0')
	if e[i] == '0' {
		d = '1'
	}
	return e[:i] + string(d) + e[i+1:]
}

func TestCitePrunedAndCaptured(t *testing.T) {
	const gone = "5e55-gone"
	stamp := strings.Replace(at(10), ".000Z", "Z", 1)
	good := entry(stamp+" -- AskUserQuestion", gone, true, quote)
	earlier := entry(strings.Replace(at(2), ".000Z", "Z", 1)+" -- AskUserQuestion", "5e55-other", true, "something else entirely")
	later := entry(strings.Replace(at(900), ".000Z", "Z", 1)+" -- AskUserQuestion", "5e55-other", true, "something else entirely")
	cases := []struct {
		name    string
		entries []string
		at      string
		accept  bool
		onDisk  bool
		want    string
	}{
		{"captured, not asked for", []string{earlier, good}, at(10), false, false, CitePruned},
		{"captured and accepted", []string{earlier, good}, at(10), true, false, CiteMatch + " " + stamp},
		{"accepted at the window's edge", []string{good}, at(10 + CiteToleranceSeconds), true, false, CiteMatch + " " + stamp},
		{"one second outside the window", []string{good}, at(10 + CiteToleranceSeconds + 1), true, false, CitePruned},
		{"no tool-use line", []string{entry(stamp+" -- AskUserQuestion", gone, false, quote)}, at(10), true, false, CitePruned},
		{"a typed request, not an answer", []string{entry(stamp+" -- /status", gone, true, quote)}, at(10), true, false, CitePruned},
		{"a body that says more", []string{entry(stamp+" -- AskUserQuestion", gone, true, quote+" and the red one")}, at(10), true, false, CitePruned},
		{"a hash that is not the body's", []string{wrongHash(t, good)}, at(10), true, false, CitePruned},
		{"a time before the entry above it", []string{later, good}, at(10), true, false, CitePruned},
		{"its transcript on disk", []string{good}, at(10), true, true, CiteNoMatch},
		{"its transcript on disk, not asked for", []string{good}, at(10), false, true, CiteNoMatch},
		{"the guards met by two entries", []string{
			entry(stamp+" -- AskUserQuestion", gone, false, quote),
			entry(stamp+" -- AskUserQuestion", gone, true, "noted: "+quote)}, at(10), true, false, CitePruned},
		{"an equal entry on disk beside one that is gone", []string{
			entry(stamp+" -- AskUserQuestion", "5e55-here", true, quote), good}, at(10), true, false, CiteMatch + " " + stamp},
		{"no history entry carries it", []string{earlier}, at(10), true, false, CiteNoMatch},
		{"no history", nil, at(10), true, false, CiteNoMatch},
	}
	for _, opt := range [][]basetest.Option{nil, {basetest.Installed()}} {
		for _, c := range cases {
			w, ctl := world(t, opt...)
			ctl.SetEnv("AI_DLC_ACCEPT_CAPTURED", "1")
			dir := oneFile(t, userText(5, "good morning to you all"))
			if c.entries != nil {
				history(t, w, c.entries...)
			}
			if c.onDisk {
				put(t, filepath.Join(dir, gone+".jsonl"), jsonl(t, userText(5, "nothing of note here")))
			}
			if c.name == "an equal entry on disk beside one that is gone" {
				// The entry whose transcript is on disk was read and lacked the words: the route is refused.
				put(t, filepath.Join(dir, "5e55-here.jsonl"), jsonl(t, userText(5, "nothing of note here")))
				c.want = CitePruned
			}
			a := Cite(w, CiteQuery{Corpus: Corpus{Dir: dir}, Quote: quote, AuthorizedAt: c.at, AcceptCaptured: c.accept})
			wantExit := 1
			if strings.HasPrefix(c.want, CiteMatch) {
				wantExit = 0
			}
			if a.Answer != c.want || a.Exit != wantExit {
				t.Errorf("%s: %q exit %d, want %q: %v", c.name, a.Answer, a.Exit, c.want, a.Notes)
			}
			if wantExit == 0 && (a.Route != RouteCaptured || a.MatchedAt != stamp || !strings.Contains(strings.Join(a.Notes, "\n"), "accepted as captured")) {
				t.Errorf("%s: the route is not named: %+v", c.name, a)
			}
		}
	}
	// The route needs a time of day, and says so as a refusal to run.
	w, _ := world(t)
	dir := oneFile(t, userText(5, "good morning to you all"))
	for _, at := range []string{"", "2030-01-02", "soon"} {
		if a := Cite(w, CiteQuery{Corpus: Corpus{Dir: dir}, Quote: quote, AuthorizedAt: at, AcceptCaptured: true}); a.Exit != 2 || a.Answer != "" {
			t.Errorf("--accept-captured with %q: %+v", at, a)
		}
	}
}

func TestCiteBatch(t *testing.T) {
	w, _ := world(t)
	dir := oneFile(t, userText(5, quote), userText(9000, "paint the fence green today"))
	pairs := []CitePair{
		{Quote: quote, AuthorizedAt: at(5)},
		{Quote: "too short"},
		{Quote: "paint the fence green", AuthorizedAt: at(5)},
		{Quote: "paint the fence green", AuthorizedAt: "soon"},
		{Quote: "paint the fence green"},
		{Quote: "never said by anyone at all"},
	}
	got, err := CiteBatch(w, Corpus{Dir: dir}, "", pairs)
	if err != nil || len(got) != len(pairs) {
		t.Fatalf("%v, %d answers", err, len(got))
	}
	want := []string{CiteMatch + " " + at(5), CiteShort, CiteNoMatch, CiteUnparseableAt, CiteMatch + " " + at(9000), CiteNoMatch}
	for i, p := range pairs {
		if got[i].Answer != want[i] {
			t.Errorf("pair %d: %q, want %q", i, got[i].Answer, want[i])
		}
		// Each pair answers as a single citation does, its report included.
		single := Cite(w, CiteQuery{Corpus: Corpus{Dir: dir}, Quote: p.Quote, AuthorizedAt: p.AuthorizedAt})
		if !reflect.DeepEqual(got[i], single) {
			t.Errorf("pair %d: the batch says %+v, a single citation %+v", i, got[i], single)
		}
		if got[i].Report != "" && !strings.Contains(got[i].Report, dir) {
			t.Errorf("pair %d: the report names another corpus: %q", i, got[i].Report)
		}
	}
	if got[0].Report == "" || got[2].Report == "" || got[1].Report != "" {
		t.Errorf("the reports: %q %q %q", got[0].Report, got[1].Report, got[2].Report)
	}
	// A batch that cannot be put at all is an error, never six refusals.
	if _, err := CiteBatch(w, Corpus{Dir: filepath.Join(dir, "none")}, "", pairs); err == nil {
		t.Error("a missing corpus gave answers")
	}
	if _, err := CiteBatch(w, Corpus{}, "", pairs); err == nil {
		t.Error("no corpus gave answers")
	}
	// A lower bound applies to every pair.
	got, err = CiteBatch(w, Corpus{Dir: dir}, at(6), pairs)
	if err != nil || got[0].Answer != CiteNoMatch || got[4].Answer != CiteMatch+" "+at(9000) {
		t.Errorf("a lower bound: %v %+v", err, got)
	}
}

func TestCiteVerb(t *testing.T) {
	const id = "0a1b2c3d-session"
	for _, opt := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, c := world(t, opt...)
		dir := oneFile(t, userText(5, quote))
		res := CiteVerb(w, []string{"--dir", dir, quote, "--authorized-at", at(5)})
		if res.Exit != 0 || c.Stdout() != CiteMatch+" "+at(5)+"\n" || c.Stderr() != "cite: scanned 1 transcript(s) from "+dir+", of 1\n" ||
			res.Values["answer"] != CiteMatch+" "+at(5) || res.Values["matched_at"] != at(5) || res.Values["route"] != RouteTranscript ||
			res.Values["report"] != "cite: scanned 1 transcript(s) from "+dir+", of 1" {
			t.Fatalf("a match: exit %d stdout %q stderr %q %v", res.Exit, c.Stdout(), c.Stderr(), res.Values)
		}
		w, c = world(t, opt...)
		res = CiteVerb(w, []string{"--transcript", filepath.Join(dir, "s.jsonl"), "never said by anyone at all"})
		if res.Exit != 1 || c.Stdout() != CiteNoMatch+"\n" || res.Values["answer"] != CiteNoMatch || res.Values["matched_at"] != "" || res.Values["route"] != "" {
			t.Fatalf("no match: exit %d stdout %q %v", res.Exit, c.Stdout(), res.Values)
		}
		w, c = world(t, opt...)
		if res := CiteVerb(w, []string{"--dir", dir, quote, "--authorized-at", "soon"}); res.Exit != 1 || c.Stdout() != CiteUnparseableAt+"\n" {
			t.Fatalf("an unreadable cited time: exit %d stdout %q", res.Exit, c.Stdout())
		}

		// What cannot be asked is exit 2 with nothing on standard output: never "the operator did not say it".
		broken := oneFile(t, userText(5, quote))
		if err := os.Symlink(filepath.Join(broken, "gone"), filepath.Join(broken, "link.jsonl")); err != nil {
			t.Fatal(err)
		}
		for name, args := range map[string][]string{
			"an unreadable member":     {"--dir", broken, quote},
			"a missing directory":      {"--dir", filepath.Join(dir, "none"), quote},
			"a missing file":           {"--transcript", filepath.Join(dir, "none.jsonl"), quote},
			"both corpus flags":        {"--dir", dir, "--transcript", filepath.Join(dir, "s.jsonl"), quote},
			"no quote":                 {"--dir", dir},
			"two quotes":               {"--dir", dir, quote, quote},
			"an unknown flag":          {"--dir", dir, quote, "--tolerance", "99999"},
			"the cited time twice":     {"--dir", dir, quote, "--authorized-at", at(5), "--authorized-at", at(6)},
			"capture with no time":     {"--dir", dir, quote, "--accept-captured"},
			"no corpus and no session": {quote},
		} {
			w, c = world(t, opt...)
			if res := CiteVerb(w, args); res.Exit != 2 || c.Stdout() != "" || c.Stderr() == "" || res.Values["answer"] != "" {
				t.Errorf("%s: exit %d stdout %q stderr %q", name, res.Exit, c.Stdout(), c.Stderr())
			}
		}
		// The declaration: missing, and present but wrong.
		bare, bc := basetest.World(t, opt...)
		if res := CiteVerb(bare, []string{"--dir", dir, quote}); res.Exit != 2 || bc.Stdout() != "" || !strings.Contains(bc.Stderr(), "declaration") {
			t.Errorf("no declaration: exit %d stdout %q stderr %q", res.Exit, bc.Stdout(), bc.Stderr())
		}
		p, err := record.StatefileOriginPath(bare)
		if err != nil {
			t.Fatal(err)
		}
		put(t, p, []byte(`{"prefixes":["<x-y"],"handback":{"frame":"[a]","agent_message_from":"<b"}}`))
		if res := CiteVerb(bare, []string{"--dir", dir, quote}); res.Exit != 2 || bc.Stdout() != "" {
			t.Errorf("a declaration with no teammate tag: exit %d stdout %q stderr %q", res.Exit, bc.Stdout(), bc.Stderr())
		}

		// No corpus flag: this session's directory, every member of it.
		w, c = world(t, opt...)
		c.SetEnv(SessionEnv, id)
		put(t, filepath.Join(sessionDir(t, w), id+".jsonl"), jsonl(t, userText(5, "good morning to you all")))
		put(t, filepath.Join(sessionDir(t, w), "earlier.jsonl"), jsonl(t, userText(5, quote)))
		if res := CiteVerb(w, []string{quote}); res.Exit != 0 || !strings.HasSuffix(res.Values["report"], "from "+sessionDir(t, w)) {
			t.Errorf("this session's directory: exit %d %v %q", res.Exit, res.Values, c.Stderr())
		}
	}
}

func TestAuthRow(t *testing.T) {
	row := `**Operator authorization:** 2030-01-02T01:00:05Z | "ok" then "` + quote + `" and "another long quoted part"`
	if got := AuthRowSegments(row); !reflect.DeepEqual(got, []string{"ok", quote, "another long quoted part"}) {
		t.Errorf("segments: %q", got)
	}
	if got := AuthRowQuote(row); got != quote {
		t.Errorf("the first segment long enough: %q", got)
	}
	if got := AuthRowTime(row); got != "2030-01-02T01:00:05Z" {
		t.Errorf("the time: %q", got)
	}
	for row, want := range map[string]string{
		`**Operator authorization:** x | "ok" "fine by me"`:       "fine by me",
		`**Operator authorization:** x |   plain words here   `:   "plain words here",
		`**Operator authorization:** no bar and no quote`:         "**Operator authorization:** no bar and no quote",
		`**Operator authorization:** x | "an odd quote mark here`: "an odd quote mark here",
		`**Operator authorization:** x | "" ""`:                   `"" ""`,
	} {
		if got := AuthRowQuote(row); got != want {
			t.Errorf("AuthRowQuote(%q) = %q, want %q", row, got, want)
		}
	}
	for row, want := range map[string]string{
		"at 2030-01-02T01:00:05.250+02:00 and 2031-01-01T00:00:00Z": "2030-01-02T01:00:05.250+02:00",
		"at 2030-01-02T01:00:05-0500":                               "2030-01-02T01:00:05-0500",
		"at 2030-01-02T01:00:05":                                    "2030-01-02T01:00:05",
		"at 2030-01-02T01:00 or 2030-01-02":                         "2030-01-02T01:00",
		"at 2030-01-02T01:00Z, sent 2030-01-02T01:00:05Z":           "2030-01-02T01:00Z",
		"at 2030-01-02T01:00+02:00":                                 "2030-01-02T01:00+02:00",
		"on 2030-01-02, at 01:00":                                   "",
		"none\nthen 2030-01-02T01:00:05Z":                           "2030-01-02T01:00:05Z",
	} {
		if got := AuthRowTime(row); got != want {
			t.Errorf("AuthRowTime(%q) = %q, want %q", row, got, want)
		}
	}
}
