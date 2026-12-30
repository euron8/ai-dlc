package checks

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestCoverageCite(t *testing.T) {
	for _, r := range []struct {
		in, want string
		ok       bool
	}{
		{"abc123", "abc123", true},
		{"", "", true},
		{"SHA256:abc123", "abc123", true},
		{"SHA256:", "", false},
		// one label, never two
		{"SHA256:SHA256:abc123", "SHA256:abc123", true},
		// no other label, no other spelling, no blank after it
		{"sha256:abc123", "sha256:abc123", true},
		{"Sha256:abc123", "Sha256:abc123", true},
		{"MD5:abc123", "MD5:abc123", true},
		{" SHA256:abc123", " SHA256:abc123", true},
		{"SHA256: abc123", " abc123", true},
	} {
		if got, ok := CoverageCite(r.in); got != r.want || ok != r.ok {
			t.Errorf("CoverageCite(%q) = %q, %v; want %q, %v", r.in, got, ok, r.want, r.ok)
		}
	}
}

func TestCoverageIdentifiers(t *testing.T) {
	raw := func(ws []CoverageWanted) (out []string) {
		for _, w := range ws {
			out = append(out, w.Raw+"="+w.Needle)
		}
		return out
	}
	for _, r := range []struct {
		name, ask string
		want      []string
		doubt     []int
	}{
		{"none", "please fix the rounding", nil, nil},
		{"each kind, kind by kind", "Epic-FVS first, then CAP-3, LR-S299-4 and CO-S293-ETH-REWARDS", []string{"CO-S293-ETH-REWARDS=CO-S293-ETH-REWARDS", "LR-S299-4=LR-S299-4", "CAP-3=CAP-3", "Epic-FVS=Epic-FVS"}, nil},
		{"a range is its series", "LR-S299-0..11 and CAP-1..10", []string{"LR-S299-0..11=LR-S299-", "CAP-1..10=CAP-"}, nil},
		{"named twice, listed once", "CAP-2, again CAP-2", []string{"CAP-2=CAP-2"}, nil},
		{"two dots and no number", "CAP-2.. and LR-S1-2..x", []string{"LR-S1-2=LR-S1-2", "CAP-2=CAP-2"}, nil},
		{"a word character before", "xCAP-2 x_CO-S1-A 9LR-S1-1 aEpic-AB", nil, nil},
		{"one underscore around", "do _CAP-1_, _LR-S9-0..3_ and\n_CO-S1-A_", []string{"CO-S1-A=CO-S1-A", "LR-S9-0..3=LR-S9-", "CAP-1=CAP-1"}, nil},
		{"two underscores around", "do __CAP-1__", []string{"CAP-1=CAP-1"}, nil},
		{"an epic in underscores", "do _Epic-QR_", []string{"Epic-QR=Epic-QR"}, nil},
		{"the line of a doubt behind an emphasis", "_a_\n__CAP-2__\nCAP-2\u0663", []string{"CAP-2=CAP-2"}, []int{3}},
		{"a mark before", "(CAP-2) `CO-S1-A` /LR-S1-1 \u2014Epic-AB", []string{"CO-S1-A=CO-S1-A", "LR-S1-1=LR-S1-1", "CAP-2=CAP-2", "Epic-AB=Epic-AB"}, nil},
		{"the descriptor", "CO-S12-a CO-S12- CO-S12-9A-B-. CO-S-X", []string{"CO-S12-9A-B-=CO-S12-9A-B-"}, nil},
		{"an epic needs two capitals and an end", "Epic-A Epic-ABc Epic-AB_c Epic-AB9 Epic-ABC.", []string{"Epic-ABC=Epic-ABC"}, nil},
		{"no number", "CAP- LR-S1- LR-S-1 LR-S1x-2 LR-S1x2", nil, nil},
		{"a letter before a number outside ASCII", "xCAP-\u0663", nil, nil},
		{"a letter outside ASCII before", "ok\n\u00e9CAP-2", nil, []int{2}},
		{"a letter outside ASCII before a non-identifier", "\u00e9CAP-x", nil, nil},
		{"a digit outside ASCII after the number", "CAP-2\u0663", nil, []int{1}},
		{"a digit outside ASCII where the number would stand", "x\ny\nLR-S\u0663-1", nil, []int{3}},
		{"a letter outside ASCII closing an epic", "Epic-AB\u00c9", nil, []int{1}},
		{"a wide blank closes an epic", "Epic-AB\u3000x", []string{"Epic-AB=Epic-AB"}, nil},
		{"a range closed by a digit outside ASCII", "LR-S1-2..3\u0663", nil, []int{1}},
		{"a capability keeps one lowercase letter", "CAP-1a, CAP-1 and _CAP-2b_", []string{"CAP-1a=CAP-1a", "CAP-1=CAP-1", "CAP-2b=CAP-2b"}, nil},
		{"a plural, two letters and a capital are no suffix", "CAP-1s CAP-2ab CAP-3A", []string{"CAP-1=CAP-1", "CAP-2=CAP-2", "CAP-3=CAP-3"}, nil},
		{"a letter or a dotted suffix is not part of the id", "LR-S9-9a and LR-S9-8.1", []string{"LR-S9-9=LR-S9-9", "LR-S9-8=LR-S9-8"}, nil},
	} {
		got, doubt := CoverageIdentifiers(r.ask)
		if !reflect.DeepEqual(raw(got), r.want) || !reflect.DeepEqual(doubt, r.doubt) {
			t.Errorf("%s: got %q doubt %v, want %q doubt %v", r.name, raw(got), doubt, r.want, r.doubt)
		}
	}
}

func TestCoverageScope(t *testing.T) {
	for _, r := range []struct {
		name   string
		blocks []string
		want   []string
		doubt  bool
	}{
		{"the header ends at the first colon and stars", []string{"- **LR-S7-0 (`CO-S6-A`, defect):** body cites LR-S5-1\n  more"}, []string{"- **LR-S7-0 (`CO-S6-A`, defect):**"}, false},
		{"no colon and stars: the first line", []string{"* LR-S7-1 plain\n  CO-S6-B below"}, []string{"* LR-S7-1 plain"}, false},
		{"the header may run over lines", []string{"- **LR-S7-2 (CO-S6-C,\n  CAP-4):** body"}, []string{"- **LR-S7-2 (CO-S6-C,\n  CAP-4):**"}, false},
		{"another sprint's bullet ends this one and gives nothing", []string{"- **LR-S7-0:** a\n- **LR-S6-3 (CAP-9):** b\ntail\n- LR-S7-1 c"}, []string{"- **LR-S7-0:**", "- LR-S7-1 c"}, false},
		{"lines before the first bullet give nothing", []string{"intro CAP-1\n- other bullet\n- **LR-S7-0:** a"}, []string{"- **LR-S7-0:**"}, false},
		{"each block starts anew", []string{"- **LR-S7-0:** a", "tail of nothing\n- **LR-S7-1:** b"}, []string{"- **LR-S7-0:**", "- **LR-S7-1:**"}, false},
		{"a bullet needs its blank", []string{"-LR-S7-0: a\n**LR-S7-1:** b\nLR-S7-2"}, nil, false},
		{"indented, starred, spaced", []string{"\t * ** LR-S7-0 x"}, []string{"\t * ** LR-S7-0 x"}, false},
		{"the sprint is compared as written", []string{"- LR-S07-0 x\n- LR-S70-1 y\n- LR-S7 z\n- LR-S7-x"}, nil, false},
		{"a line ends at a carriage return or a form feed", []string{"- LR-S6-0 x\r- LR-S7-0 y\f- LR-S6-1 z"}, []string{"- LR-S7-0 y"}, false},
		{"a blank line, another mark, no prefix, no dash", []string{"\n \n+ LR-S7-0 a\n- 7-1 b\n- LR-S7x1 c"}, nil, false},
		{"a digit outside ASCII in the sprint", []string{"- LR-S7\u0663-0 x"}, nil, true},
		{"a digit outside ASCII where the item number would stand", []string{"- LR-S7-\u0663 x"}, nil, true},
	} {
		got, doubt := CoverageScope(r.blocks, "7")
		if !reflect.DeepEqual(got, r.want) || doubt != r.doubt {
			t.Errorf("%s: got %q doubt %v, want %q doubt %v", r.name, got, doubt, r.want, r.doubt)
		}
	}
}

func TestCoverageJudge(t *testing.T) {
	own := []string{"- **LR-S7-0 (`CO-S6-A`, CAP-4):**"}
	blocks := []string{"x <!-- NOT-IN-SCOPE: Epic-FVS — later --> y <!--NOT-IN-SCOPE:CAP-9--> <!-- NOT-IN-SCOPE: a<!--NOT-IN-SCOPE:CAP-8 -->\n<!-- NOT-IN-SCOPE:\n -->"}
	wanted := []CoverageWanted{
		{"CO-S6-A", "CO-S6-A"}, {"CAP-1..10", "CAP-"}, {"LR-S7-0..3", "LR-S7-"}, {"Epic-FVS", "Epic-FVS"},
		{"CO-S6-B", "CO-S6-B"}, {"LR-S6-0..3", "LR-S6-"}, {"CAP-9", "CAP-9"}, {"CAP-8", "CAP-8"}, {"CAP-9--", "CAP-9--"},
	}
	covered, uncovered := CoverageJudge(wanted, own, blocks)
	if want := []string{"CO-S6-A", "CAP-1..10", "LR-S7-0..3", "Epic-FVS"}; !reflect.DeepEqual(covered, want) {
		t.Errorf("covered %q, want %q", covered, want)
	}
	// `CAP-9-->` is the word a disposition with no blank before its closer names, so CAP-9 is not named;
	// a disposition inside another's word names nothing.
	if want := []string{"CO-S6-B", "LR-S6-0..3", "CAP-9", "CAP-8", "CAP-9--"}; !reflect.DeepEqual(uncovered, want) {
		t.Errorf("uncovered %q, want %q", uncovered, want)
	}
	if got := CoverageDispositions("<!-- CAP-1 --> <!-- not-in-scope: CAP-2 -->"); len(got) != 0 {
		t.Errorf("a comment of another kind dispositions %v", got)
	}
	if got := CoverageDispositions(blocks[0]); len(got) != 4 || !got["Epic-FVS"] || !got["CAP-9-->"] || !got["a<!--NOT-IN-SCOPE:CAP-8"] || !got["-->"] {
		t.Errorf("dispositions %v", got)
	}
}

func TestCoveragePick(t *testing.T) {
	prefixes := []string{"[raised]"}
	e := func(time, sha string, body ...string) CoverageEntry {
		return CoverageEntry{Time: time, Heading: time + " -- (typed)", Sha: sha, Body: body}
	}
	raised := e("2026-01-03", "h3", " \t[raised] a task ended")
	quote := e("2026-01-04", "h4", "", " ")
	quote.Quotes = true
	mixed := e("2026-01-05", "h5", "and CAP-2 too")
	mixed.Quotes = true
	bad := e("2026-01-02", "h2", "cut")
	bad.Malformed = true
	first, second := e("2026-01-01", "h1", "CAP-1"), e("2026-01-02", "h1", "CAP-7")

	for _, r := range []struct {
		name    string
		entries []CoverageEntry
		cite    string
		want    string // the picked heading's time, or the refusal
	}{
		{"no entries", nil, "", CoverageNoEntries},
		{"the newest operator entry", []CoverageEntry{first, second, raised, quote}, "", "2026-01-02"},
		{"an entry that quotes and adds words is a request", []CoverageEntry{first, mixed}, "", "2026-01-05"},
		{"only the harness and quotes", []CoverageEntry{raised, quote}, "", CoverageNoOperator},
		{"an entry of blanks that quotes nothing is a request", []CoverageEntry{first, e("2026-01-07", "h8", " ")}, "", "2026-01-07"},
		{"a mention of the prefix is not the prefix", []CoverageEntry{first, e("2026-01-06", "h6", "about [raised] things")}, "", "2026-01-06"},
		{"the cite picks the last entry carrying it", []CoverageEntry{first, second, raised}, "h1", "2026-01-02"},
		{"the cite resolves to nothing", []CoverageEntry{first}, "h9", CoverageNoCite},
		{"the cite is compared whole", []CoverageEntry{first}, "h", CoverageNoCite},
		{"the cite names a harness entry", []CoverageEntry{first, raised}, "h3", CoverageHarnessCite},
		{"the cite names a quote", []CoverageEntry{first, quote}, "h4", CoverageQuoteCite},
		{"a malformed entry as new as the pick", []CoverageEntry{first, bad, e("2026-01-02", "h7", "CAP-3")}, "", CoverageMalformed},
		{"a malformed entry newer than the pick", []CoverageEntry{first, func() CoverageEntry { b := raised; b.Malformed = true; return b }()}, "", CoverageMalformed},
		{"a malformed entry older than the pick", []CoverageEntry{bad, e("2026-01-03", "h7", "CAP-3")}, "", "2026-01-03"},
		{"a malformed entry is the unpinned pick", []CoverageEntry{first, bad}, "", CoverageMalformed},
		{"a pinned pick beside a malformed entry", []CoverageEntry{first, bad}, "h1", "2026-01-01"},
		{"a pinned pick that is malformed", []CoverageEntry{first, bad}, "h2", CoverageMalformed},
	} {
		picked, refusal, _ := CoveragePick(r.entries, r.cite, prefixes)
		got := refusal
		if got == "" {
			got = picked.Time
		}
		if got != r.want {
			t.Errorf("%s: got %q, want %q", r.name, got, r.want)
		}
	}
}

func TestCoverageEntryOf(t *testing.T) {
	got := CoverageEntryOf(record.DecHistEntry{
		Heading: "2026-01-01T00:00:00Z -- /x -- y",
		Lines:   []record.DecHistLine{{Text: "mine"}, {Text: "theirs", Quoted: true}, {Text: "mine too"}},
		Fields:  []string{"- Session: abc", "- SHA256:  ", "- SHA256: h1 ", "- SHA256: h2", "- Session: def"},
	})
	want := CoverageEntry{Time: "2026-01-01T00:00:00Z", Command: "/x -- y", Heading: "2026-01-01T00:00:00Z -- /x -- y",
		Sha: "h1", Body: []string{"mine", "mine too"}, Quotes: true, Session: "abc", HasSession: true}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	mine, all := CoverageSessions([]CoverageEntry{got, {Session: "abcd", HasSession: true}, {Session: "xabc", HasSession: true}, {}}, "abc")
	if mine != 2 || all != 3 {
		t.Errorf("sessions: %d of %d", mine, all)
	}
}

// coverageWorld is a tree with the declaration of harness prefixes and a brief for sprint 7.
type coverageWorld struct {
	w        base.World
	ctl      *basetest.Control
	requests string
	brief    string
	snapshot string
}

const coverageBrief = "# Brief\n" + anchorOpen +
	"- **LR-S6-0 (CAP-5):** the sprint before\n" +
	"- **LR-S7-0 (`CO-S6-ROUNDING`, CAP-4):** this sprint; LR-S5-2 is background\n" +
	"<!-- NOT-IN-SCOPE: Epic-FVS — next quarter -->\n" + anchorShut

func coverageNew(t *testing.T, entries ...record.DecHistEntry) *coverageWorld {
	t.Helper()
	w, ctl := basetest.World(t)
	origin, err := record.StatefileOriginPath(w)
	if err != nil {
		t.Fatal(err)
	}
	mutatePut(t, origin, `{"prefixes": ["[raised]"]}`, 0o644)
	c := &coverageWorld{w: w, ctl: ctl,
		requests: filepath.Join(w.Root, "in", record.HistoryRequestsName),
		brief:    filepath.Join(w.Root, "in", "brief.md"),
		snapshot: filepath.Join(w.Root, "in", "snapshot.md"),
	}
	var text string
	for _, e := range entries {
		text += record.DecHistFormat(e)
	}
	mutatePut(t, c.requests, text, 0o644)
	mutatePut(t, c.brief, coverageBrief, 0o644)
	return c
}

func coverageAsk(time, body string) record.DecHistEntry {
	return record.DecHistEntry{Heading: time + " -- (typed)", Before: []string{"- Session: sess-" + time[:4]}, Body: body}
}

func coverageSum(body string) string {
	s := sha256.Sum256([]byte(body))
	return hex.EncodeToString(s[:])
}

func (c *coverageWorld) run(extra ...string) base.Result {
	return Coverage(c.w, append([]string{"--requests", c.requests, "--brief", c.brief, "--sprint", "7"}, extra...))
}

func TestCoverageVerb(t *testing.T) {
	covered := coverageAsk("2026-01-01T00:00:00Z", "do CO-S6-ROUNDING and CAP-1..10, park Epic-FVS")
	dropped := coverageAsk("2026-01-02T00:00:00Z", "do CAP-5 and CO-S6-OTHER")
	plain := coverageAsk("2026-01-03T00:00:00Z", "tidy the notes")
	raised := coverageAsk("2026-01-04T00:00:00Z", "[raised] a task ended")

	c := coverageNew(t, covered)
	if res := c.run(); res.Exit != 0 || res.Status != "" || c.ctl.Stdout() != "identifiers_scanned: 3\nidentifiers_covered: 3\nlocked_blocks: 1  committed_bullets_for_sprint_7: 1\nrequest: 2026-01-01T00:00:00Z ((typed))\nPASS: every identifier the operator named is covered or dispositioned.\n" {
		t.Errorf("covered: %+v %q %q", res, c.ctl.Stdout(), c.ctl.Stderr())
	}

	// The sprint before committed CAP-5; this sprint did not.
	c = coverageNew(t, covered, dropped, raised)
	res := c.run()
	if res.Exit != 1 || !strings.Contains(c.ctl.Stdout(), "identifiers_scanned: 2\nidentifiers_covered: 0\n") ||
		!strings.Contains(c.ctl.Stdout(), "FAIL: 2 identifier(s)") || !strings.Contains(c.ctl.Stdout(), "        CO-S6-OTHER\n        CAP-5\n") ||
		!strings.Contains(c.ctl.Stdout(), "<!-- NOT-IN-SCOPE: CO-S6-OTHER — <reason> -->") ||
		!strings.Contains(c.ctl.Stdout(), "a longer identifier that opens with it does not name it") || !strings.Contains(c.ctl.Stdout(), "any one identifier of its series is enough") ||
		!strings.Contains(c.ctl.Stdout(), "the head of an LR-S7- bullet of the LOCKED block must\n      name CO-S6-OTHER, before its first `:**`") {
		t.Errorf("dropped: %+v %q %q", res, c.ctl.Stdout(), c.ctl.Stderr())
	}

	// No identifier: examined nothing, and says so.
	c = coverageNew(t, covered, plain)
	if res := c.run(); res.Exit != 0 || res.Status != "SKIP" || res.Reason != "empty" || !strings.Contains(c.ctl.Stdout(), "identifiers_scanned: 0\n") || !strings.Contains(c.ctl.Stdout(), "NOT-APPLICABLE: EXAMINED NOTHING") {
		t.Errorf("no identifier: %+v %q", res, c.ctl.Stdout())
	}

	// The cite pins the request: bare, with its label, and from the snapshot.
	for name, args := range map[string][]string{
		"bare":     {"--cite-sha", coverageSum(dropped.Body)},
		"labelled": {"--cite-sha", "SHA256:" + coverageSum(dropped.Body)},
		"snapshot": {"--snapshot", "in/snapshot.md"},
		"both":     {"--cite-sha", coverageSum(dropped.Body), "--snapshot", "in/none.md"},
	} {
		c = coverageNew(t, dropped, covered, plain)
		mutatePut(t, c.snapshot, "## Routing\n- **user_request_cite:** `SHA256:"+coverageSum(dropped.Body)+"`.\n", 0o644)
		if res := c.run(args...); res.Exit != 1 || !strings.Contains(c.ctl.Stdout(), "request: 2026-01-02T00:00:00Z") {
			t.Errorf("cite, %s: %+v %q %q", name, res, c.ctl.Stdout(), c.ctl.Stderr())
		}
	}
	// A snapshot that cites nothing, or says none, or is not there, pins nothing.
	for name, text := range map[string]string{"no field": "## Routing\n", "none": "user_request_cite: none\n", "absent": ""} {
		c = coverageNew(t, dropped, covered)
		if text != "" {
			mutatePut(t, c.snapshot, text, 0o644)
		}
		if res := c.run("--snapshot", c.snapshot); res.Exit != 0 || !strings.Contains(c.ctl.Stdout(), "request: 2026-01-01T00:00:00Z") {
			t.Errorf("snapshot, %s: %+v %q %q", name, res, c.ctl.Stdout(), c.ctl.Stderr())
		}
	}

	// Refusals: nothing was compared.
	for _, r := range []struct {
		name  string
		setup func(c *coverageWorld)
		args  []string
		want  string
	}{
		{"a label with no digest", nil, []string{"--cite-sha", "SHA256:"}, "no digest after the label"},
		{"two labels", nil, []string{"--cite-sha", "SHA256:SHA256:" + coverageSum(covered.Body)}, "no captured request carries SHA256 SHA256:"},
		{"a cite that resolves to nothing", nil, []string{"--cite-sha", "0000"}, "no captured request carries SHA256 0000"},
		{"a cite of a harness entry", nil, []string{"--cite-sha", coverageSum(raised.Body)}, "an entry the harness raised"},
		{"a snapshot citing only the label", func(c *coverageWorld) { mutatePut(t, c.snapshot, "user_request_cite: SHA256:\n", 0o644) }, []string{"--snapshot", "in/snapshot.md"}, "no captured request carries SHA256 SHA256:"},
		{"a snapshot with a wide blank beside the field", func(c *coverageWorld) {
			mutatePut(t, c.snapshot, "user_request_cite:\u3000"+coverageSum(covered.Body)+"\n", 0o644)
		}, []string{"--snapshot", "in/snapshot.md"}, "a blank outside ASCII"},
		{"a snapshot that is a directory", func(c *coverageWorld) { os.MkdirAll(c.snapshot, 0o755) }, []string{"--snapshot", "in/snapshot.md"}, "the snapshot cannot be read"},
		{"no requests file", func(c *coverageWorld) { os.Remove(c.requests) }, nil, "the operator's requests cannot be read"},
		{"an empty requests file", func(c *coverageWorld) { mutatePut(t, c.requests, "", 0o644) }, nil, "carries no operator-request entries"},
		{"no brief", func(c *coverageWorld) { os.Remove(c.brief) }, nil, "the brief is not there"},
		{"a brief that is a directory", func(c *coverageWorld) { os.Remove(c.brief); os.MkdirAll(c.brief, 0o755) }, nil, "not a plain file"},
		{"a brief with an opener and no closer", func(c *coverageWorld) { mutatePut(t, c.brief, anchorOpen+"- **LR-S7-0:** x\n", 0o644) }, nil, "cannot be taken"},
		{"no bullet of this sprint", func(c *coverageWorld) { mutatePut(t, c.brief, anchorOpen+"- **LR-S6-0:** x\n"+anchorShut, 0o644) }, nil, "no LOCKED bullet in brief.md declares an LR-S7- id (1 block(s) scanned)"},
		{"no block at all", func(c *coverageWorld) { mutatePut(t, c.brief, "- **LR-S7-0:** x\n", 0o644) }, nil, "(0 block(s) scanned)"},
		{"no declaration of harness prefixes", func(c *coverageWorld) { p, _ := record.StatefileOriginPath(c.w); os.Remove(p) }, nil, "cannot be told from an operator's requests"},
		{"a declaration with no prefix", func(c *coverageWorld) {
			p, _ := record.StatefileOriginPath(c.w)
			mutatePut(t, p, `{"prefixes": []}`, 0o644)
		}, nil, "cannot be told from an operator's requests"},
		{"a request that is not text", func(c *coverageWorld) {
			mutatePut(t, c.requests, record.DecHistFormat(coverageAsk("2026-01-09T00:00:00Z", "CAP-1 \xff")), 0o644)
		}, nil, "not text in UTF-8"},
		{"a request with a NUL byte", func(c *coverageWorld) {
			mutatePut(t, c.requests, record.DecHistFormat(coverageAsk("2026-01-09T00:00:00Z", "CAP-\x001")), 0o644)
		}, nil, "holds a NUL byte"},
		{"a snapshot with a NUL byte", func(c *coverageWorld) { mutatePut(t, c.snapshot, "x\x00\n", 0o644) }, []string{"--snapshot", "in/snapshot.md"}, "holds a NUL byte"},
		{"a snapshot that is not text", func(c *coverageWorld) { mutatePut(t, c.snapshot, "x\xff\n", 0o644) }, []string{"--snapshot", "in/snapshot.md"}, "not UTF-8 text"},
		{"a brief with a NUL byte", func(c *coverageWorld) { mutatePut(t, c.brief, coverageBrief+"\x00\n", 0o644) }, nil, "holds a NUL byte"},
		{"a request that cannot be judged", func(c *coverageWorld) {
			mutatePut(t, c.requests, record.DecHistFormat(coverageAsk("2026-01-09T00:00:00Z", "ok\n\u00e9CAP-1")), 0o644)
		}, nil, "line(s) 2 of the request"},
		{"a bullet that cannot be judged", func(c *coverageWorld) {
			mutatePut(t, c.brief, anchorOpen+"- **LR-S7-0:** x\n- LR-S7\u0663-1\n"+anchorShut, 0o644)
		}, nil, "cannot be told from the head of an LR bullet"},
		{"a sprint that is no number", nil, []string{"--sprint", "7a"}, "--sprint must be a number"},
		{"a sprint in digits outside ASCII", nil, []string{"--sprint", "\u0667"}, "--sprint must be a number"},
		{"a step that is no step file's name", nil, []string{"--gate-step", "a/b.md"}, "--gate-step must be"},
		{"a step with no stem", nil, []string{"--gate-step", ".md"}, "--gate-step must be"},
		{"an unknown argument", nil, []string{"--nope", "x"}, "unknown argument: --nope"},
		{"a flag with no value", nil, []string{"--session"}, "--session needs a value"},
		{"an empty requests name", nil, []string{"--requests", ""}, "usage: "},
		{"help", nil, []string{"-h"}, "usage: "},
		{"a session with no transcript", nil, []string{"--session", "sess-2026"}, "cannot be tied to this project"},
		{"a session that is no id", nil, []string{"--session", "a b"}, "cannot be tied to this project"},
		{"a newer entry that is malformed", func(c *coverageWorld) { coveragePutBad(t, c, covered) }, nil, "Pin the sprint's ask with --cite-sha"},
		{"a cite of an entry that is malformed", func(c *coverageWorld) { coveragePutBad(t, c, covered) }, []string{"--cite-sha", coverageSum("CAP-1")}, "Have the operator send the request again and cite that entry."},
	} {
		c = coverageNew(t, covered, raised)
		if r.setup != nil {
			r.setup(c)
		}
		res := c.run(r.args...)
		if res.Exit != 2 || !strings.Contains(c.ctl.Stderr(), r.want) || c.ctl.Stdout() != "" {
			t.Errorf("%s: %+v %q %q", r.name, res, c.ctl.Stdout(), c.ctl.Stderr())
		}
	}
}

func TestCoverageNamedFromWhereTheCallerStands(t *testing.T) {
	w, ctl := basetest.World(t, basetest.In("work"))
	origin, _ := record.StatefileOriginPath(w)
	mutatePut(t, origin, `{"prefixes": ["[raised]"]}`, 0o644)
	mutatePut(t, filepath.Join(w.Cwd, record.HistoryRequestsName), record.DecHistFormat(coverageAsk("2026-01-01T00:00:00Z", "CAP-4")), 0o644)
	mutatePut(t, filepath.Join(w.Cwd, "brief.md"), coverageBrief, 0o644)
	// A brief of the same name at the root declares nothing: it is not the one read.
	mutatePut(t, filepath.Join(w.Root, "brief.md"), "nothing\n", 0o644)
	if res := Coverage(w, []string{"--requests", record.HistoryRequestsName, "--brief", "brief.md", "--sprint", "7"}); res.Exit != 0 || !strings.Contains(ctl.Stdout(), "identifiers_covered: 1\n") {
		t.Errorf("%+v %q %q", res, ctl.Stdout(), ctl.Stderr())
	}
}

func TestCoverageSession(t *testing.T) {
	const id = "0a1b2c3d-aaaa-bbbb-cccc-000000000001"
	put := func(c *coverageWorld) {
		home := t.TempDir()
		c.ctl.SetEnv("HOME", home)
		mutatePut(t, filepath.Join(home, ".claude", "projects", record.TranscriptSlug(c.w.Root), id+".jsonl"), "{}\n", 0o644)
	}
	mine := coverageAsk("2026-01-01T00:00:00Z", "CAP-4")
	mine.Before = []string{"- Session: " + id}
	other := coverageAsk("2026-01-02T00:00:00Z", "CAP-4")

	c := coverageNew(t, mine, other)
	put(c)
	if res := c.run("--session", id); res.Exit != 0 || !strings.Contains(c.ctl.Stdout(), "PASS:") {
		t.Errorf("a captured session: %+v %q %q", res, c.ctl.Stdout(), c.ctl.Stderr())
	}
	// The capture ran, and not for this session.
	c = coverageNew(t, other, coverageAsk("2026-01-03T00:00:00Z", "CAP-5"))
	put(c)
	if res := c.run("--session", id); res.Exit != 2 || !strings.Contains(c.ctl.Stderr(), "it holds 2 entr(ies) carrying a session id, and none is this one") {
		t.Errorf("an uncaptured session: %+v %q", res, c.ctl.Stderr())
	}
}

func TestCoverageBriefNotYetOwed(t *testing.T) {
	ask := coverageAsk("2026-01-01T00:00:00Z", "CAP-4")
	for _, r := range []struct {
		name    string
		step    string
		route   bool
		entries []record.DecHistEntry
		skip    bool
	}{
		{"an opening step", "carry-over-evaluation.md", true, []record.DecHistEntry{ask}, true},
		{"a later step", "stories.md", true, []record.DecHistEntry{ask}, false},
		{"an opening step and no request captured", "carry-over-evaluation.md", true, nil, false},
		{"an opening step and no route table", "carry-over-evaluation.md", false, []record.DecHistEntry{ask}, false},
	} {
		c := coverageNew(t, r.entries...)
		os.Remove(c.brief)
		if r.route {
			specShapeRoute(t, c.w)
		}
		res := c.run("--gate-step", r.step)
		if r.skip {
			if res.Exit != 0 || res.Status != "SKIP" || res.Reason != "not-yet-authored" || c.ctl.Stderr() != "" ||
				c.ctl.Stdout() != "NOT-YET-AUTHORED: "+c.brief+" is not owed at the opening planning gate ("+r.step+")\n" {
				t.Errorf("%s: %+v %q %q", r.name, res, c.ctl.Stdout(), c.ctl.Stderr())
			}
		} else if res.Exit != 2 || res.Status != "" || c.ctl.Stdout() != "" || !strings.Contains(c.ctl.Stderr(), "the brief is not there") {
			t.Errorf("%s: %+v %q %q", r.name, res, c.ctl.Stdout(), c.ctl.Stderr())
		}
	}
	// A brief that could not be looked at is not one that is not owed yet.
	shut := coverageNew(t, ask)
	specShapeRoute(t, shut.w)
	shut.brief = filepath.Join(shut.w.Root, "shut", "brief.md")
	closedDir(t, filepath.Dir(shut.brief))
	if res := shut.run("--gate-step", "carry-over-evaluation.md"); res.Exit != 2 || res.Status != "" || !strings.Contains(shut.ctl.Stderr(), "the brief cannot be read") {
		t.Errorf("a brief in a closed directory: %+v %q", res, shut.ctl.Stderr())
	}
	// With the brief there, the step changes nothing.
	c := coverageNew(t, ask)
	if res := c.run("--gate-step", "carry-over-evaluation.md"); res.Exit != 0 || res.Status != "" {
		t.Errorf("a brief that is there: %+v", res)
	}
}

func TestScopeField(t *testing.T) {
	for _, r := range []struct {
		name, text, want string
		doubt            bool
	}{
		{"plain", "scope_confirmed: yes\n", "yes", false},
		{"bold name", "- **scope_confirmed:** yes.\n", "yes", false},
		{"bold with underscores", "__scope_confirmed__ : `yes`;\n", "yes", false},
		{"stars that leave two underscores", "scope_**_confirmed: yes\n", "", false},
		{"anywhere in the line", "x | the scope_confirmed\t:\tyes, then more\n", "yes", false},
		{"the first line wins", "a\nscope_confirmed: one\nscope_confirmed: two\n", "one", false},
		{"a name with no value is passed over", "scope_confirmed:\nscope_confirmed: two\n", "two", false},
		{"a name with no colon is passed over", "scope_confirmed yes, scope_confirmed: late\n", "late", false},
		{"the value ends at a blank", "scope_confirmed: yes no\n", "yes", false},
		{"only the closing marks are cut", "scope_confirmed: a.b:c;,.\n", "a.b:c", false},
		{"a value of marks alone", "scope_confirmed: ...\n", "", false},
		{"the name again inside the value", "scope_confirmed: xscope_confirmed:y\n", "y", false},
		{"single stars stay", "*scope_confirmed*: yes\n", "", false},
		{"not there", "scope: yes\n", "", false},
		{"a carriage return closes the value", "scope_confirmed: yes\r\n", "yes", false},
		{"a wide blank after the colon", "scope_confirmed:\u3000yes\n", "\u3000yes", true},
		{"a wide blank before the colon", "scope_confirmed\u00a0: yes\n", "", true},
		{"a wide blank closing the value", "scope_confirmed: yes\u2003no\n", "yes\u2003no", true},
		{"a wide blank elsewhere", "x\u3000y scope_confirmed: yes\n", "yes", false},
	} {
		if got := ScopeField(r.text, "scope_confirmed"); got != r.want {
			t.Errorf("%s: got %q, want %q", r.name, got, r.want)
		}
		if got := ScopeFieldDoubt(r.text, "scope_confirmed"); got != r.doubt {
			t.Errorf("%s: doubt %v, want %v", r.name, got, r.doubt)
		}
	}
}

// coveragePutBad records good, then a newer entry whose byte count ends at no closing fence.
func coveragePutBad(t *testing.T, c *coverageWorld, good record.DecHistEntry) {
	t.Helper()
	bad := record.DecHistFormat(coverageAsk("2026-01-09T00:00:00Z", "CAP-1"))
	short := strings.Replace(bad, "- Bytes: 5\n", "- Bytes: 50\n", 1)
	if short == bad {
		t.Fatalf("no byte count in %q", bad)
	}
	mutatePut(t, c.requests, record.DecHistFormat(good)+short, 0o644)
}

// An identifier is covered by the same identifier in the scope, never by a longer one that opens with it.
func TestCoverageJudgeWholeIdentifiers(t *testing.T) {
	for _, r := range []struct {
		name, ask, scope string
		covered          bool
	}{
		{"the id itself", "LR-S9-1", "- **LR-S9-1 (x):**", true},
		{"a longer number", "LR-S9-1", "- **LR-S9-12 (x):**", false},
		{"a longer capability", "CAP-1", "- **LR-S9-0 (CAP-12):**", false},
		{"a longer descriptor", "CO-S6-ALPHA", "- **LR-S9-0 (CO-S6-ALPHABET):**", false},
		{"a descriptor with one more part", "CO-S6-ALPHA", "- **LR-S9-0 (CO-S6-ALPHA-BETA):**", false},
		{"a descriptor joined to a word in lowercase", "CO-S6-ALPHA", "- **LR-S9-0 (CO-S6-ALPHA-related):**", true},
		{"a descriptor before two dashes", "CO-S6-ALPHA", "- **LR-S9-0 CO-S6-ALPHA--x:**", true},
		{"one joined to a word, in underscores", "CO-S6-ALPHA", "- LR-S9-0 _CO-S6-ALPHA-related_", true},
		{"a descriptor before a dash and a space", "CO-S6-ALPHA", "- **LR-S9-0 CO-S6-ALPHA- x:**", false},
		{"a longer descriptor behind a dash and a space", "CO-S6-ALPHA", "- **LR-S9-0 (CO-S6-ALPHA- BETA):**", false},
		{"a longer descriptor cut at a space and a line's end", "CO-S6-ALPHA", "- **LR-S9-0 (CO-S6-ALPHA- \n  BETA):**", false},
		{"a longer descriptor half in underscores", "CO-S6-ALPHA", "- LR-S9-0 CO-S6-ALPHA-_BETA_", false},
		{"one cut at a line's end, a word that holds one joined", "CO-S6-ALPHA", "- **LR-S9-0 (xCO-S6-ALPHA-related, CO-S6-ALPHA-\n  BETA):**", false},
		{"a longer descriptor cut at a line's end", "CO-S6-ALPHA", "- **LR-S9-0 (CO-S6-ALPHA-\n  BETA):**", false},
		{"longer descriptors in braces", "CO-S6-ALPHA", "- **LR-S9-0 (CO-S6-ALPHA-{BETA,GAMMA}):**", false},
		{"longer descriptors behind a star", "CO-S6-ALPHA", "- **LR-S9-0 (CO-S6-ALPHA-*):**", false},
		{"one cut at a line's end, one joined to a word", "CO-S6-ALPHA", "- **LR-S9-0 (CO-S6-ALPHA-\n  BETA, CO-S6-ALPHA-related):**", true},
		{"a capability with a letter", "CAP-1", "- **LR-S9-0 (CAP-1a):**", false},
		{"the letter asked for, the bare number in scope", "CAP-1a", "- **LR-S9-0 (CAP-1):**", false},
		{"the letter asked for, another in scope", "CAP-1a", "- **LR-S9-0 (CAP-1b):**", false},
		{"the letter asked for, itself in scope", "CAP-1a", "- **LR-S9-0 (CAP-1a):**", true},
		{"a plural names its number", "CAP-1", "- **LR-S9-0 (the CAP-1s):**", true},
		{"a longer epic", "Epic-QR", "- **LR-S9-0 (Epic-QRS):**", false},
		{"the epic itself", "Epic-QR", "- **LR-S9-0 (Epic-QR):**", true},
		{"the longer one first, then the id", "CAP-1", "- **LR-S9-0 (CAP-12, CAP-1):**", true},
		{"the longer one asked for, the shorter in scope", "CAP-12", "- **LR-S9-0 (CAP-1):**", false},
		{"a dash outside ASCII after the id", "LR-S9-1", "- LR-S9-1\u2014x", true},
		{"a letter suffix folds into its parent", "LR-S9-9", "- LR-S9-9a x", true},
		{"a range covers the id it opens with", "LR-S9-1", "- LR-S9-1..4 x", true},
		{"a range does not cover a shorter id", "LR-S9-1", "- LR-S9-12..14 x", false},
		{"a digit outside ASCII after the number", "CAP-1", "- LR-S9-0 (CAP-1\u0663)", false},
		{"a word that ends in the id", "CAP-1", "- LR-S9-0 xCAP-1", false},
		{"a word joined by an underscore", "CAP-1", "- LR-S9-0 x_CAP-1", false},
		{"a letter outside ASCII before the emphasis", "CAP-1", "- LR-S9-0 \u00e9_CAP-1_", false},
		{"emphasis, one star", "CAP-1", "- LR-S9-0 *CAP-1*", true},
		{"emphasis, two stars", "CAP-1", "- LR-S9-0 **CAP-1**", true},
		{"emphasis, one underscore", "CAP-1", "- LR-S9-0 _CAP-1_", true},
		{"emphasis, two underscores", "CAP-1", "- LR-S9-0 __CAP-1__", true},
		{"code", "CAP-1", "- LR-S9-0 `CAP-1`", true},
		{"stars around underscores", "LR-S9-1", "- LR-S9-0 **_LR-S9-1_**", true},
		{"an epic in underscores", "Epic-QR", "- LR-S9-0 _Epic-QR_", true},
		{"a descriptor in underscores", "CO-S6-ALPHA", "- LR-S9-0 __CO-S6-ALPHA__", true},
		{"emphasis over several words", "CAP-1", "- LR-S9-0 _see CAP-2, CAP-1_", true},
		{"a longer number in underscores", "CAP-1", "- LR-S9-0 _CAP-12_", false},
		{"a range asked for takes its series", "CAP-1..10", "- LR-S9-0 (CAP-4)", true},
		{"a range asked for, another kind in scope", "CAP-1..10", "- LR-S9-0 x", false},
	} {
		wanted, doubt := CoverageIdentifiers(r.ask)
		if len(wanted) != 1 || doubt != nil {
			t.Fatalf("%s: the request reads as %v, doubt %v", r.name, wanted, doubt)
		}
		covered, uncovered := CoverageJudge(wanted, []string{r.scope}, nil)
		if got := len(covered) == 1; got != r.covered || len(covered)+len(uncovered) != 1 {
			t.Errorf("%s: covered %q, uncovered %q", r.name, covered, uncovered)
		}
	}
	// The longer id's own disposition does not name the shorter one, and the shorter one's does.
	for _, r := range []struct {
		ask, named string
		want       int
	}{
		{"CAP-1", "CAP-12", 0}, {"CAP-1", "CAP-1", 1}, {"CAP-1", "CAP-1a", 0},
		{"CAP-1a", "CAP-1a", 1}, {"CAP-1a", "CAP-1", 0}, {"CAP-1a", "CAP-1b", 0},
	} {
		wanted, _ := CoverageIdentifiers(r.ask)
		if covered, _ := CoverageJudge(wanted, []string{"- LR-S9-0 x"}, []string{"<!-- NOT-IN-SCOPE: " + r.named + " — x -->"}); len(covered) != r.want {
			t.Errorf("%s asked for, %s out of scope: covered %q", r.ask, r.named, covered)
		}
	}
}
