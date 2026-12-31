package state

import (
	"fmt"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestRetroLabelEntries(t *testing.T) {
	basetest.Beside(t)
	text := strings.Join([]string{
		"# Backlog",                                         // 1
		"**Status:** none of an item",                       // 2
		"## CO-7 first",                                     // 3
		"operator-held until June",                          // 4
		"**Filed:** s3 **Status:** `in  sprint` now",        // 5
		"### Notes with **Status:** no",                     // 6
		"**Status:** second",                                // 7
		"### CO-8 a child item",                             // 8
		"**Status:** **Deferred**, see",                     // 9
		"## Plain words",                                    // 10
		"**Filed:** by operator directive **Status:** open", // 11
		"## ",              // 12
		"**Status:** lost", // 13
		"## CO-9 an operator directive on the line of its filer", // 14
		"**Filed:** operator-directive",                          // 15
		"held by OPERATOR",                                       // 16
	}, "\n")
	var got []string
	for _, e := range RetroLabelEntries([]byte(text)) {
		got = append(got, fmt.Sprintf("%d|%d|%s|%s|%v|%s", e.Heading, e.Status, e.Token, e.ID, e.Operator[0], e.Text[0]))
		if e.Text[0] != e.Text[1] || e.Operator[0] != e.Operator[1] {
			t.Errorf("plain text reads differently by locale: %+v", e)
		}
	}
	want := []string{
		"3|5|IN-SPRINT|CO-7|true|**Status:** `in sprint` now operator-held until June",
		"8|9|DEFERRED|CO-8|false|**Status:** **Deferred**, see",
		"10|11|OPEN|Plain|false|**Status:** open",
		"12|0|||false|",
		"14|0||CO-9|true| held by OPERATOR",
	}
	if line := "OPERATOR D\u0130RECTIVE"; retroLocales[0].operatorLine(line, "") || !retroLocales[1].operatorLine(line, "") {
		t.Error("a capital that only some locales fold")
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestRetroLabelCheck(t *testing.T) {
	basetest.Beside(t)
	req, ans := record.HistoryRequestsName, record.HistoryAnswersName
	sha := strings.Repeat("ab", 32)
	f := func(backlog string) retroLabelFiles {
		return retroLabelFiles{backlog: []byte(backlog),
			histories: map[string]record.DecHistPlaces{
				req: record.DecHistPlacesOf([]byte("# R\n\n## 2030 -- text\n\nkeep it  held\tplease\r\n\n## 2031 -- text\nzwölf Zeichen\n")),
				ans: record.DecHistPlacesOf([]byte("- SHA256: " + sha + "\n")),
			},
			escalations: [][]byte{[]byte("**Veto window:** closed — DP-7-1 — " + req + ":3\n" + "**Veto window:** closed — DP-7-2 — " + req + ":99\n" + "**Veto window:** open — DP-7-3" + "\n")}}
	}
	for _, c := range []struct{ name, status, want string }{
		{"no label", "open", "unlabelled"},
		{"a word that holds a label", "withheld, household", "unlabelled"},
		{"a label beside a letter that is not ASCII", "é held", "unbacked"},
		{"no locator", "held", "unbacked"},
		{"a label before a letter that only some locales fold", "OPERATOR-HELD\u212a", "unbacked"},
		{"a capital that only some locales fold", "OPERATOR D\u0130RECTIVE", "unbacked"},
		{"the line", `held ` + req + `:5 "keep it held please"`, "backed"},
		{"the entry of a heading", `held ` + req + `:3 "it held please"`, "backed"},
		{"the entry ends at the next heading", `held ` + req + `:3 "zwölf Zeichen"`, "stale"},
		{"another line", `held ` + req + `:4 "keep it held please"`, "stale"},
		{"words that are not there", `held ` + req + `:5 "drop it, please"`, "stale"},
		{"a quote of eleven", `held ` + req + `:5 "keep it hel"`, "stale"},
		{"a quote of twelve", `held ` + req + `:5 "keep it held"`, "backed"},
		{"characters are counted, not bytes", `held ` + req + `:8 "zwölf Zeich"`, "stale"},
		{"twelve characters, one not ASCII", `held ` + req + `:8 "zwölf Zeiche"`, "backed"},
		{"no such line", `held ` + req + `:99 "keep it held please"`, "stale"},
		{"line zero", `held ` + req + `:0 "keep it held please"`, "stale"},
		{"a line past every number", `held ` + req + `:99999999999999999999 "keep it held please"`, "stale"},
		{"the hash", "held " + ans + " SHA256 " + sha, "backed"},
		{"another hash", "held " + ans + " SHA256 " + strings.Repeat("ac", 32), "stale"},
		{"a file whose hash is elsewhere", "held " + req + " SHA256 " + sha, "stale"},
		{"a closed decision", "held DP-7-1", "backed"},
		{"a closed decision that points nowhere", "held DP-7-2", "stale"},
		{"an open decision", "held DP-7-3", "stale"},
		{"one of two is stale", `held DP-7-1 DP-7-3`, "stale"},
	} {
		r := retroLabelCheck(f("## CO-1 x\n**Status:** "+c.status+"\n"), "CO-1")
		got := map[string]int{"unlabelled": r.unlabelled, "unbacked": r.unbacked, "backed": r.backed, "stale": r.stale}
		if r.checked != 1 || got[c.want] != 1 || len(r.notFound) != 0 {
			t.Errorf("%s: %+v, want %s", c.name, r, c.want)
		}
	}
	// The line pointed at is read as the shell reads it: up to its first NUL, and with every space of either locale
	// as one plain space, which a quote keeps as it stands.
	const quote = ` "keep it held please"`
	for _, c := range []struct{ name, line, status, want string }{
		{"a quote below a NUL", "abc\x00 keep it held please\n", ans + ":1" + quote, "stale"},
		{"a quote before a NUL", "keep it held please\x00 abc\n", ans + ":1" + quote, "backed"},
		{"a quote below a NUL inside an entry", "## x\na\x00 keep it held please\n", ans + ":1" + quote, "stale"},
		{"a quote below a line with a NUL", "## x\na\x00b\nkeep it held please\n", ans + ":1" + quote, "backed"},
		{"a decision that points at a NUL", "\x00zz\n", "DP-7-4", "stale"},
		{"a decision that points at a carriage return", "\r\n", "DP-7-4", "stale"},
		{"a decision that points at a wide space", "\u00a0\n", "DP-7-4", "stale"},
		{"a decision that points at a word", "go\r\n", "DP-7-4", "backed"},
		{"a vertical tab in both", "keep\vit held please\n", ans + ":1 \"keep\vit held please\"", "stale"},
		{"a carriage return in both", "keep\rit held please\n", ans + ":1 \"keep\rit held please\"", "stale"},
		{"a wide space in both", "keep\u00a0it held please\n", ans + ":1 \"keep\u00a0it held please\"", "stale"},
		{"a vertical tab in the line alone", "keep\vit held please\n", ans + ":1" + quote, "backed"},
		{"a wide space in the line alone", "keep\u00a0it held please\n", ans + ":1" + quote, "stale"},
		{"bytes that are no text", "keep it held please \xff\n", ans + ":1" + quote, "stale"},
		{"bytes that are no text inside an entry", "## x\nkeep it held please\n\xff\n", ans + ":1" + quote, "stale"},
		{"a letter cut in two by a line end", "## x\xe2\x80\n\x94y\nkeep it held please\n", ans + ":1" + quote, "stale"},
		{"bytes that are no text on another line", "\xff\nkeep it held please\n", ans + ":2" + quote, "backed"},
		{"a decision that points at bytes that are no text", "\xff\n", "DP-7-4", "stale"},
	} {
		files := f("## CO-1 x\n**Status:** held " + c.status + "\n")
		files.histories[ans] = record.DecHistPlacesOf([]byte(c.line))
		files.escalations = append(files.escalations, []byte("**Veto window:** closed — DP-7-4 — "+ans+":1\n"))
		r := retroLabelCheck(files, "CO-1")
		if got := map[string]int{"backed": r.backed, "stale": r.stale}; got[c.want] != 1 || r.checked != 1 {
			t.Errorf("%s: %+v, want %s", c.name, r, c.want)
		}
	}
	gone := f("## CO-1 x\n**Status:** held " + ans + ":1 \"keep it held please\"\n")
	delete(gone.histories, ans)
	if r := retroLabelCheck(gone, "CO-1"); r.stale != 1 || !strings.Contains(r.lines[0], "(no such file)") {
		t.Errorf("a missing history: %+v", r)
	}
	snap := f("")
	snap.haveSnapshot = true
	snap.snapshot = []byte("- CO-3 is operator-held  until June\n- operator source: for \"CO-3 is operator-held until\" " + req + ":5 \"keep it held please\"\n- CO-4 is operator-deferred\n- OPERATOR D\u0130RECTIVE: do x\n")
	r := retroLabelCheck(snap, "pipeline-snapshot,CO-77,CO-7")
	if r.backed != 1 || r.unbacked != 2 || strings.Join(r.notFound, " ") != "CO-77 CO-7" || !strings.Contains(r.lines[0], "pipeline-snapshot:3 ") {
		t.Errorf("the snapshot: %+v", r)
	}
}

// What stands in the text of a message is no heading and no hash of an entry. In a row, @ stands for the number of the
// line cited and # for the hash cited.
func TestRetroLabelText(t *testing.T) {
	basetest.Beside(t)
	req := record.HistoryRequestsName
	entry := func(second, body string) string {
		return record.DecHistFormat(record.DecHistEntry{Heading: "2030-01-02T03:04:" + second + "Z -- text", Before: []string{"- Session: s"}, Body: body})
	}
	own := func(second string) string { return "## 2030-01-02T03:04:" + second + "Z -- text" }
	hash := func(entry string) string {
		_, rest, _ := strings.Cut(entry, "- SHA256: ")
		return rest[:64]
	}
	const pasted = "## 2031-01-01 -- a new plan"
	first := "# R\n\n" + entry("01", "some other words\n\n")
	typedHash := strings.Repeat("ab", 32)
	typed := entry("05", "go on then\n\n- SHA256: "+typedHash+"\n"+pasted+"\nkeep it held please\n```\n## Heading\nlast of the words\n")
	next := entry("06", "words of the next one")
	headed := entry("05", "go on then\n## Heading\nkeep it held please")
	whole := entry("04", "one\ntwo")
	cutOff, _, _ := strings.Cut(whole, "two")
	damaged, _, _ := strings.Cut(entry("04", "x\n```\n## keep it held please\n- SHA256: "+typedHash+"\nafter"), "after")
	old := record.DecHistFormat(record.DecHistEntry{Heading: "2030-01-02T03:04:07Z -- /a-command\n```text\nfoo\n```",
		Before: []string{"- Session: s"}, Body: "keep it held please\n```text\nfoo bar\n```"})
	oldHash := strings.Replace(old, "\n- Session: s", "\n- SHA256: "+typedHash+"\n- Session: s", 1)
	counted := entry("05", "- Bytes: 1\n- SHA256: "+typedHash)
	uncounted := strings.Replace(counted, counted[strings.Index(counted, "- Bytes: "):strings.Index(counted, "- SHA256: ")], "", 1)
	for _, c := range []struct{ name, hist, cited, locator, want string }{
		{"below a pasted heading", first + typed + next, own("05"), `:@ "keep it held please"`, "backed"},
		{"below every typed heading", first + typed + next, own("05"), `:@ "last of the words"`, "backed"},
		{"the words of the next entry", first + typed + next, own("05"), `:@ "words of the next one"`, "stale"},
		{"a pasted heading, for the words below it", first + typed + next, pasted, `:@ "keep it held please"`, "stale"},
		{"a pasted heading, for its own words", first + typed + next, pasted, `:@ "2031-01-01 -- a new plan"`, "backed"},
		{"a typed line", first + typed + next, "keep it held please", `:@ "keep it held please"`, "backed"},
		{"behind a whole entry", first + whole + headed, own("05"), `:@ "keep it held please"`, "backed"},
		{"taken in, below a typed heading", first + cutOff + headed, own("05"), `:@ "keep it held please"`, "stale"},
		{"taken in, a typed heading itself", first + cutOff + headed, "## Heading", `:@ "keep it held please"`, "stale"},
		{"taken in, a plain text", first + cutOff + entry("05", "keep it held please"), own("05"), `:@ "keep it held please"`, "backed"},
		{"below a line with a NUL and a CR", first + entry("05", "a\x00b\r\n## y\nkeep it held please"), own("05"), `:@ "keep it held please"`, "backed"},
		{"above a typed heading and bytes that are no text", first + entry("05", "keep it held please\n## y\n\xff"), own("05"), `:@ "keep it held please"`, "stale"},
		{"above a typed heading and other text", first + entry("05", "keep it held please\n## y\nz"), own("05"), `:@ "keep it held please"`, "backed"},

		{"the hash of an entry", first + typed + next, hash(typed), " SHA256 #", "backed"},
		{"a hash typed in a text", first + typed + next, typedHash, " SHA256 #", "stale"},
		{"that hash in no entry", first + typed + next + "- SHA256: " + typedHash + "\n", typedHash, " SHA256 #", "backed"},
		{"the hash of an entry behind a whole one", first + whole + headed, hash(headed), " SHA256 #", "backed"},
		{"the hash of an entry taken in", first + cutOff + headed, hash(headed), " SHA256 #", "stale"},
		{"the hash of the entry cut off", first + cutOff + headed, hash(whole), " SHA256 #", "backed"},

		{"a heading behind a damaged entry's fence", first + damaged + next, "## keep it held please", `:@ "keep it held please"`, "stale"},
		{"a hash behind that fence", first + damaged + next, typedHash, " SHA256 #", "stale"},
		{"the words of the sound entry behind it", first + damaged + next, own("06"), `:@ "words of the next one"`, "backed"},
		{"the hash of the sound entry behind it", first + damaged + next, hash(next), " SHA256 #", "backed"},

		{"an entry the old pause hook wrote, with a fence word above its count", first + old + next, "## 2030-01-02T03:04:07Z -- /a-command", `:@ "keep it held please"`, "backed"},
		{"the hash of that entry", first + old + next, hash(old), " SHA256 #", "backed"},
		{"a hash among the lines that are no field lines", first + oldHash + next, typedHash, " SHA256 #", "stale"},
		{"an empty hash line", first + strings.Replace(headed, hash(headed), "", 1), own("05"), `:@ "keep it held please"`, "stale"},
		{"a hash typed in an entry that lost its count", first + uncounted + next, typedHash, " SHA256 #", "stale"},
	} {
		locator := strings.Replace(c.locator, "#", c.cited, 1)
		if strings.Contains(locator, "@") {
			at := strings.Index("\n"+c.hist, "\n"+c.cited+"\n")
			if at < 0 {
				t.Fatalf("%s: the history holds no line %q", c.name, c.cited)
			}
			locator = strings.Replace(locator, "@", fmt.Sprint(strings.Count(c.hist[:at], "\n")+1), 1)
		} else if !strings.Contains(c.hist, "- SHA256: "+c.cited+"\n") {
			t.Fatalf("%s: the history holds no hash %q", c.name, c.cited)
		}
		r := retroLabelCheck(retroLabelFiles{backlog: []byte("## CO-1 x\n**Status:** held " + req + locator + "\n"),
			histories: map[string]record.DecHistPlaces{req: record.DecHistPlacesOf([]byte(c.hist))}}, "CO-1")
		if got := map[string]int{"backed": r.backed, "stale": r.stale}; got[c.want] != 1 || r.checked != 1 {
			t.Errorf("%s: %+v, want %s", c.name, r, c.want)
		}
	}
}

// What the shell reads differently under its two locales, or only from more than one line or file at once.
func TestRetroLabelReadings(t *testing.T) {
	basetest.Beside(t)
	req := record.HistoryRequestsName
	const quote = ` "keep it held please"`
	closed := func(at string) string { return "**Veto window:** closed — DP-7-1 — " + req + ":" + at }
	history := "keep it held please\nx keep it held please x\nyes\n"
	for _, c := range []struct {
		name, status, snapshot string
		escalations            []string
		want                   string
	}{
		{"a quote", "held " + req + ":2" + quote, "", nil, "backed"},
		{"a quote that is one only when characters are counted", "held " + req + ":2 \"äöüäöü\"keep it held please\"x\"", "", nil, "stale"},
		{"a quote that is one only when bytes are counted", "held " + req + ":3 \"äöüäöü\"", "", nil, "stale"},
		{"a record", "", "- CO-3 is operator-held\n- operator source: for \"CO-3 is operator-held\" " + req + ":1" + quote + "\n", nil, "backed"},
		{"a record of another row", "", "- CO-3 is operator-held\n- operator source: for \"CO-4 is operator-held\" " + req + ":1" + quote + "\n", nil, "unbacked"},
		{"a record that quotes the one before it", "", "- CO-3 is operator-held\n- operator source: for \"CO-3 is operator-held\" " + req + ":1" + quote + "\n- operator source: for" + quote + " " + req + ":9 \"some other words\"\n", nil, "stale"},
		{"a record whose first quote is one only when bytes are counted", "", "- CO-3 is operator-held\n- operator source: for \"äöüäöü\" for \"CO-3 is operator-held\" " + req + ":1" + quote + "\n", nil, "unbacked"},
		{"a decision closed twice", "held DP-7-1", "", []string{closed("1") + "\n", closed("2") + "\n"}, "backed"},
		{"a decision closed twice, once at no line", "held DP-7-1", "", []string{closed("1") + "\n", closed("99") + "\n"}, "stale"},
		{"a file that runs into the next", "held DP-7-1", "", []string{"x\nsee " + req + ":99", closed("1") + "\n"}, "stale"},
		{"a file that runs into the one before", "held DP-7-1", "", []string{closed("1") + "\n", "x\nsee " + req + ":99"}, "stale"},
		{"a file that runs into the next with no locator", "held DP-7-1", "", []string{"x\nsee ", closed("1") + "\n"}, "backed"},
		{"an operator line", "open\nOPERATOR DIRECTIVE " + req + ":1" + quote, "", nil, "backed"},
		{"a locator on a line that only some locales take for an operator line", "held\nOPERATOR D\u0130RECTIVE " + req + ":1" + quote, "", nil, "unbacked"},
		{"a quote on a line that only some locales take for an operator line", "held " + req + ":1\nOPERATOR D\u0130RECTIVE" + quote, "", nil, "stale"},
		{"a file of one line that runs on", "held DP-7-1", "", []string{"x", closed("1") + "\n"}, "stale"},
		{"one file with no line end", "held DP-7-1", "", []string{closed("1")}, "backed"},
		{"an empty file beside it", "held DP-7-1", "", []string{"", closed("1") + "\n"}, "backed"},
	} {
		f := retroLabelFiles{histories: map[string]record.DecHistPlaces{req: record.DecHistPlacesOf([]byte(history))}, snapshot: []byte(c.snapshot), haveSnapshot: c.snapshot != ""}
		if c.status != "" {
			f.backlog = []byte("## CO-1 x\n**Status:** " + c.status + "\n")
		}
		for _, e := range c.escalations {
			f.escalations = append(f.escalations, []byte(e))
		}
		r := retroLabelCheck(f, "CO-1,"+retroSnapshotItem)
		if got := map[string]int{"unbacked": r.unbacked, "backed": r.backed, "stale": r.stale}; got[c.want] != 1 || r.checked != 1 {
			t.Errorf("%s: %+v, want %s", c.name, r, c.want)
		}
	}
	named := retroLabelFiles{backlog: []byte("## " + retroSnapshotItem + ":5 x\n**Status:** held\n")}
	if r := retroLabelCheck(named, retroSnapshotItem); r.unbacked != 1 {
		t.Errorf("an item named as a line of the snapshot: %+v", r)
	}
	named.haveSnapshot, named.histories = true, map[string]record.DecHistPlaces{req: record.DecHistPlacesOf([]byte(history))}
	named.backlog = []byte("## " + retroSnapshotItem + ":5 x\n**Status:** held by hand\n")
	named.snapshot = []byte("- operator source: for \"held by hand\" " + req + ":1" + quote + "\n")
	if r := retroLabelCheck(named, retroSnapshotItem); r.backed != 1 {
		t.Errorf("an item named as a line of the snapshot, with a record: %+v", r)
	}
	runsOn := retroLabelFiles{backlog: []byte("## CO-1 x\n**Status:** held DP-7-1\n"), escalations: [][]byte{[]byte("x"), []byte("y\n")}}
	if r := retroLabelCheck(runsOn, "CO-1"); r.stale != 1 || !strings.Contains(r.lines[0], "DP-7-1(an escalation file of one line has no line end)") {
		t.Errorf("the reason a one-line file gives: %+v", r)
	}
	comma := retroLabelFiles{backlog: []byte("## a,b x\n**Status:** held\n## a x\n**Status:** open\n")}
	if r := retroLabelCheck(comma, "a,b"); r.unbacked != 1 || r.unlabelled != 1 || strings.Join(r.notFound, " ") != "b" {
		t.Errorf("an id with a comma: %+v", r)
	}
}

func TestRetroLabelSourcesVerb(t *testing.T) {
	basetest.Beside(t)
	k := retroNew(t, basetest.In("deep"))
	k.want("nothing to read", 0, "nothing", RetroLabelSources, []string{"--items", "CO-1"}, "LABEL-SOURCE: SKIPPED -- no backlog", "notfound=1 ( CO-1 )")
	k.put(retroBacklogRel(), "## CO-1 a\n**Status:** held\n## CO-2 b\n**Status:** open\n")
	out := k.want("unbacked", 0, "surface", RetroLabelSources, []string{"--items", "CO-1,CO-2,CO-5", "--sprint", "7"},
		"LABEL-SOURCE: checked=2 labelled=1 backed=0 stale=0 unbacked=1 unlabelled=1 notfound=1 ( CO-5 )\n",
		"  unbacked  CO-1  (no operator locator", "LABEL-SOURCE: DECISION to surface -- 0 stale and 1 unbacked label(s)", "DP-7-<n>", `     Header: "Operator source for held/deferred labels".`+"\n")
	if strings.Contains(out, "%!") {
		t.Error(out)
	}
	k.want("nothing to ask", 0, "clean", RetroLabelSources, []string{"--items", "CO-2"})
	k.put(retroStateRel(record.HistoryRequestsName), "keep it held please\n")
	k.put(retroBacklogRel(), "## CO-1 a\n**Status:** held "+record.HistoryRequestsName+":1 \"keep it held please\"\n")
	k.want("backed", 0, "clean", RetroLabelSources, []string{"--items", "CO-1"}, "backed=1")
	k.put("docs/escalations/a"+".md", "**Veto window:** closed — DP-7-4 — "+record.HistoryRequestsName+":1\n")
	k.put(retroBacklogRel(), "## CO-1 a\n**Status:** held DP-7-4\n")
	k.want("backed by a decision", 0, "clean", RetroLabelSources, []string{"--items", "CO-1"}, "backed=1")
	for name, args := range map[string][]string{"no items": nil, "a blank list": {"--items", " , "}, "no value": {"--items"}, "a sprint word": {"--items", "CO-1", "--sprint", "x"}, "a flag of the old program": {"--all", "x"}} {
		k.want(name, 2, "", RetroLabelSources, args)
	}
	k.want("an id with a blank beside it", 0, "clean", RetroLabelSources, []string{"--items", "CO-1 "}, "notfound=1")
	for _, bad := range []string{"\xff", "\x00"} {
		k.put(retroStateRel(record.HistoryRequestsName), "keep it held please\n"+bad+"\n")
		k.want("a message that is no text", 0, "clean", RetroLabelSources, []string{"--items", "CO-1"}, "backed=1")
		k.put(retroBacklogRel(), "## CO-1 a\n**Status:** held DP-7-4\n"+bad)
		k.want("a backlog that is no text", 2, "", RetroLabelSources, []string{"--items", "CO-1"}, "line 3 holds")
		k.put(retroBacklogRel(), "## CO-1 a\n**Status:** held DP-7-4\n")
	}
	syncTestChmod(t, k.w, retroBacklogRel(), 0)
	k.want("a backlog that cannot be read", 2, "", RetroLabelSources, []string{"--items", "CO-1"})
	syncTestChmod(t, k.w, retroBacklogRel(), 0o644)
}
