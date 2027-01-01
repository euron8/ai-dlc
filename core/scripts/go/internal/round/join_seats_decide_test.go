package round

import (
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

const joinSeatTestMark = "seat-complete: requirements tea 1 findings=0"

func TestJoinSeatMarked(t *testing.T) {
	for _, c := range []struct {
		label, text, step string
		ok                bool
	}{
		{"last line", "x\n" + joinSeatTestMark + "\n", "requirements", true},
		{"no line end, blanks after", "x\n" + joinSeatTestMark + "\n \t\n\n", "requirements", true},
		{"no step", "seat-complete: ", "", true},
		{"tab before the step", "seat-complete: \trequirements", "requirements", true},
		{"text after", joinSeatTestMark + "\nmore\n", "", false},
		{"carriage return", joinSeatTestMark + "\r\n", "", false},
		{"a line holding a carriage return is not blank", joinSeatTestMark + "\n\r\n", "", false},
		{"indented", " " + joinSeatTestMark, "", false},
		{"upper case", "Seat-complete: requirements", "", false},
		{"no blank after the colon", "seat-complete:requirements", "", false},
		{"no-break space after the colon", "seat-complete:\u00a0requirements", "", false},
		{"inside an open fence", "```\n" + joinSeatTestMark, "", false},
		{"after a closed fence", "```\nx\n```\n" + joinSeatTestMark, "requirements", true},
		{"fence closed by a carriage return line", "```\nx\n```\r\n" + joinSeatTestMark, "requirements", true},
		{"fence not closed by a shorter one", "````\nx\n```\n" + joinSeatTestMark, "", false},
		{"fence not closed by the other character", "~~~\nx\n```\n" + joinSeatTestMark, "", false},
		{"backtick in the info string opens none", "```a`b\n" + joinSeatTestMark, "requirements", true},
		{"tilde fence with a backtick opens", "~~~a`b\n" + joinSeatTestMark, "", false},
		{"text after a NUL is not read", "```\x00`\n" + joinSeatTestMark, "", false},
		{"empty", "", "", false},
		{"blank", " \n\n", "", false},
	} {
		if step, ok := JoinSeatMarked([]byte(c.text)); step != c.step || ok != c.ok {
			t.Errorf("%s: %q %v", c.label, step, ok)
		}
	}
}

func TestJoinSeatTail(t *testing.T) {
	party := joinSeatParty
	for in, want := range map[string]string{
		"/r/st/" + party + "/s7/p-tea-1.md":         "s7/p-tea-1.md",
		party + "/s7/p-tea-1.md":                    "s7/p-tea-1.md",
		"/r b/" + party + "/s007/p-tea-1.md":        "s007/p-tea-1.md",
		`"/r/` + party + `/s7/p-tea-1.md"`:          "s7/p-tea-1.md",
		"'" + party + "/s7/p-tea-1.md'":             "s7/p-tea-1.md",
		`"` + party + "/s7/p-tea-1.md'":             "",
		party + "/s7/p-tea-1.md\"":                  "s7/p-tea-1.md\"",
		"/r/" + party + "/s7/" + party + "/s8/a.md": "s8/a.md",
		"/r/x" + party + "/s7/p-tea-1.md":           "",
		"/r/" + party + "/s7/x/p-tea-1.md":          "",
		"/r/" + party + "/s7/":                      "",
		"/r/" + party + "/s/p.md":                   "",
		"/r/" + party + "/s7a/p.md":                 "",
		"/r/" + party + "/S7/p.md":                  "",
		"/r/" + party + "/s\u0667/p.md":             "",
		"/r/" + party + "//p.md":                    "",
		"p-tea-1.md":                                "",
		"/Users/a/My":                               "",
		`"`:                                         "",
		`""`:                                        "",
		"":                                          "",
	} {
		if got := JoinSeatTail(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestJoinSeatParse(t *testing.T) {
	for in, want := range map[string]string{
		"p-tea-1.md":                   "p|tea|1",
		"p-tea-007":                    "p|tea|7",
		"p-tea-000.md":                 "p|tea|0",
		"p-tea-cross.md":               "p|tea|cross",
		"p-tea-cross-12.md":            "p|tea|cross",
		"p-cross-cross.md":             "p|cross|cross",
		"sprint-review-tech-lead-3.md": "sprint-review-tech|lead|3",
		"p-1-2.md":                     "p|1|2",
		"p-t\u00e9a-1.md":              "p|t\u00e9a|1",
		"p-tea.md":                     "",
		"p-cross-1.md":                 "",
		"p-tea-Cross.md":               "",
		"p-tea-cross-x.md":             "",
		"p-tea-1x.md":                  "",
		"p-tea-\u0661.md":              "",
		"p-tea-.md":                    "",
		"p--1.md":                      "",
		"-tea-1.md":                    "",
		"tea-1.md":                     "",
		"p-tea-1.MD":                   "",
		"cross.md":                     "",
		"":                             "",
	} {
		step, seat, ord, ok := JoinSeatParse(in)
		got := ""
		if ok {
			got = step + "|" + seat + "|" + ord
		}
		if got != want || !ok && step+seat+ord != "" {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestJoinSeatCited(t *testing.T) {
	recs := []joinFile{
		{Name: "a", Data: []byte("- source: party/s7/b-tea-1.md#A-1, a-tea-2.md#X b-tea-1.md#A-2\n" +
			"**source:** c-tea-1.md#1\n" +
			"text source: no-tea-1.md#1\n" +
			"Source: no-tea-2.md#1\n" +
			"\u00a0source: no-tea-3.md#1\n" +
			"- sources: no-tea-4.md#1\n" +
			"- source: no-tea-5.md, no-tea-6.MD#1\n" +
			"```\n- source: no-tea-7.md#1\n```\n" +
			"````\n```\n- source: no-tea-9.md#1\n````\n" +
			"```\n~~~\n- source: no-tea-10.md#1\n```\r\n" +
			"- source: d-tea-1.md#1\n" +
			"~~~\n- source: no-tea-8.md#1\n")},
		{Name: "b", Data: []byte("\t- _source_: \u00e9e-tea-1.md#1")},
	}
	got := strings.Join(joinSeatCited(recs), " ")
	if want := "a-tea-2.md b-tea-1.md c-tea-1.md d-tea-1.md e-tea-1.md"; got != want {
		t.Errorf("%q", got)
	}
	for _, c := range []struct{ name, closer, want string }{
		{"one carriage return closes", "```\r", "f-tea-1.md"},
		{"two carriage returns close nothing", "```\r\r", ""},
		{"a blank after the carriage return closes nothing", "```\r ", ""},
	} {
		rec := joinFile{Name: "c", Data: []byte("```\nx\n" + c.closer + "\n- source: f-tea-1.md#1\n")}
		if got := strings.Join(joinSeatCited([]joinFile{rec}), " "); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestJoinSeatEpoch(t *testing.T) {
	for in, want := range map[string]int64{
		"2026-01-02T03:04:05Z":   1767323045,
		"2026-1-2T3:4:5Z":        1767323045,
		"2026-02-31T03:04:05Z":   1772507045,
		"2026-01-00T03:04:05Z":   1767150245,
		"2026-01-02T03:04:60Z":   1767323100,
		"2026-01-02T03:04:05Z x": 1767323045,
		"2026-01-02T03:04:05Zx":  -1,
		"2026-01-02T03:04:05.5Z": -1,
		"2026-01-02T24:04:05Z":   -1,
		"2026-00-02T03:04:05Z":   -1,
		"2026-01-32T03:04:05Z":   -1,
		"2026-01-02t03:04:05Z":   -1,
		"26-01-02T03:04:05Z":     -1,
		"":                       -1,
	} {
		got, ok := joinSeatEpoch(in)
		if !ok {
			got = -1
		}
		if got != want {
			t.Errorf("%q: %d, want %d", in, got, want)
		}
	}
}

// joinSeatTestRow is a ledger line; mark "" is a row with no mark file.
func joinSeatTestRow(role, sprint, shard, mark, ts string) string {
	s := `{"role":"` + role + `","role_contract_cited":true,"sprint":` + sprint + `,"shard":"` + shard + `","ts":"` + ts + `"`
	if mark != "" {
		s += `,"mark_file":"` + mark + `"`
	}
	return s + "}\n"
}

func TestJoinSeatRows(t *testing.T) {
	const ts = "1970-01-01T00:02:30Z"
	m := "/r/" + joinSeatParty
	for _, c := range []struct {
		label, line string
		want        []joinSeatRow
	}{
		{"field-less", joinSeatTestRow("tea", "7", "01/02 g1", "", ts), []joinSeatRow{{Role: "tea", Ord: "1", K: "2", Bound: true, Dated: true, At: 150}}},
		{"cross", joinSeatTestRow("tea", "7.0", "cross/2", "", "x"), []joinSeatRow{{Role: "tea", Ord: "cross", K: "2", Bound: true}}},
		{"another sprint", joinSeatTestRow("tea", "8", "1/2", "", ts), nil},
		{"a sprint and a half", joinSeatTestRow("tea", "7.5", "1/2", "", ts), nil},
		{"sprint as text", joinSeatTestRow("tea", `"7"`, "1/2", "", ts), nil},
		{"no shard count", joinSeatTestRow("tea", "7", "1", "", ts), nil},
		{"group shard", joinSeatTestRow("tea", "7", "cross/2/3", "", ts), nil},
		{"not role-bound", strings.Replace(joinSeatTestRow("tea", "7", "1/2", "", ts), "true", `"true"`, 1), nil},
		{"names its file, whatever its sprint and shard", joinSeatTestRow("tea", "9", "", m+"/s7/p-tea-1.md", ts), []joinSeatRow{{File: "p-tea-1.md", Role: "tea", Bound: true, Dated: true, At: 150}}},
		{"names another sprint's file", joinSeatTestRow("tea", "7", "1/2", m+"/s8/p-tea-1.md", ts), nil},
		{"names the sprint in another spelling", joinSeatTestRow("tea", "7", "1/2", m+"/s07/p-tea-1.md", ts), nil},
		{"names no file", joinSeatTestRow("tea", "7", "1/2", "/r/My", ts), []joinSeatRow{{Role: "tea", Ord: "1", K: "2", Bound: true, Dated: true, At: 150}}},
		{"names a file with a tab", joinSeatTestRow("tea", "7", "1/2", m+`/s7/p-tea-1.md\tx`, ts), []joinSeatRow{{File: `p-tea-1.md\tx`, Role: "tea", Bound: true, Dated: true, At: 150}}},
	} {
		rows, _ := record.SpawnParse([]byte(c.line))
		if len(rows) != 1 {
			t.Fatalf("%s: the line is no row", c.label)
		}
		if got := joinSeatRows(rows, "7"); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v", c.label, got)
		}
	}
}

func TestJoinSeatScan(t *testing.T) {
	r := func(role, ord, k string, at int64) joinSeatRow {
		return joinSeatRow{Role: role, Ord: ord, K: k, Bound: true, Dated: true, At: at}
	}
	m := func(file, role string, at int64) joinSeatRow {
		return joinSeatRow{File: file, Role: role, Bound: true, Dated: true, At: at}
	}
	undated := func(r joinSeatRow) joinSeatRow { r.Dated, r.At = false, 0; return r }
	unbound := m("p-tea-1.md", "tea", 150)
	unbound.Bound = false
	for _, c := range []struct {
		label, cited, names string
		rows                []joinSeatRow
		want                string
	}{
		{"one seat covered by its file's row, one with no row, an unsharded file outside",
			"p-tea-01.md", "p-tea-01.md p-tea-02.md p-tea-cross-1.md p-tea.md",
			[]joinSeatRow{r("tea", "1", "2", 150), r("tea", "cross", "2", 150), m("p-tea-01.md", "tea", 150)},
			"p@150|miss p-tea-02.md tea 2/2|"},
		{"a step no record cites", "p-tea-1.md", "p-tea-1.md q-tea-1.md", []joinSeatRow{r("tea", "1", "1", 150)}, "p@150|"},
		{"a step that opens like the cited one", "p-x-1.md", "p-q-tea-1.md", nil, ""},
		{"no row at all", "p-tea-1.md", "p-tea-1.md", nil, "p@-|miss p-tea-1.md tea 1/K|"},
		{"another role's row", "p-tea-1.md", "p-tea-1.md", []joinSeatRow{r("dev", "1", "1", 150)}, "p@-|miss p-tea-1.md tea 1/K|"},
		{"another count's row does not cover", "p-tea-1.md", "p-pm-1.md p-tea-1.md",
			[]joinSeatRow{r("tea", "1", "2", 150), r("tea", "1", "3", 150), r("pm", "1", "2", 150)}, "p@150|"},
		{"counts disagree", "p-tea-1.md", "p-pm-1.md p-tea-1.md p-tea-2.md",
			[]joinSeatRow{r("tea", "1", "13", 150), r("pm", "1", "6", 150)}, "p@150|split 6 13|"},
		{"counts disagree beside a file's own uncovering row", "p-tea-1.md", "p-pm-1.md p-tea-1.md p-tea-2.md",
			[]joinSeatRow{r("tea", "1", "13", 150), r("pm", "1", "6", 150), m("p-tea-2.md", "dev", 150)},
			"p@150|split 6 13|miss p-tea-2.md tea 2/K split|"},
		{"the smallest common count", "p-tea-1.md", "p-tea-1.md",
			[]joinSeatRow{r("tea", "1", "13", 150), r("tea", "1", "6", 150)}, "p@150|"},
		{"one row covers one file", "p-tea-1.md", "p-tea-cross-1.md p-tea-cross-2.md", []joinSeatRow{r("tea", "cross", "2", 150)},
			"p@150|miss p-tea-cross-2.md tea cross/2|"},
		{"two rows cover two", "p-tea-1.md", "p-tea-cross-1.md p-tea-cross-2.md",
			[]joinSeatRow{r("tea", "cross", "2", 150), r("tea", "cross", "2", 150)}, "p@150|"},
		{"two rounds share no row", "p-tea-1.md q-tea-1.md", "p-tea-1.md q-tea-1.md", []joinSeatRow{r("tea", "1", "2", 150)},
			"p@150|q@150|miss q-tea-1.md tea 1/2|"},
		{"a row before the install dates, and neither covers nor counts", "p-tea-1.md", "p-tea-1.md", []joinSeatRow{r("tea", "1", "2", 99)},
			"p@99|miss p-tea-1.md tea 1/K|"},
		{"a row at the install covers", "p-tea-1.md", "p-tea-1.md", []joinSeatRow{r("tea", "1", "2", 100)}, "p@100|"},
		{"the latest row dates", "p-tea-1.md", "p-tea-1.md p-tea-2.md",
			[]joinSeatRow{r("tea", "1", "2", 160), r("tea", "1", "2", 90), r("tea", "2", "2", 120)}, "p@160|"},
		{"a row with no readable stamp counts and does not cover", "p-tea-1.md", "p-tea-1.md", []joinSeatRow{undated(r("tea", "1", "2", 0))},
			"p@-|miss p-tea-1.md tea 1/2|"},
		{"a file's own row, before the install", "p-tea-1.md", "p-tea-1.md", []joinSeatRow{m("p-tea-1.md", "tea", 99), r("tea", "1", "1", 150)},
			"p@99|miss p-tea-1.md tea 1/K|"},
		{"a file's own row, another role", "p-tea-1.md", "p-tea-1.md", []joinSeatRow{m("p-tea-1.md", "dev", 150), r("tea", "1", "1", 150)},
			"p@150|miss p-tea-1.md tea 1/K|"},
		{"a file's own row, not role-bound", "p-tea-1.md", "p-tea-1.md", []joinSeatRow{unbound}, "p@150|miss p-tea-1.md tea 1/K|"},
		{"a file's own row, no readable stamp", "p-tea-1.md", "p-tea-1.md", []joinSeatRow{undated(m("p-tea-1.md", "tea", 0))},
			"p@-|miss p-tea-1.md tea 1/K|"},
		{"a row that spells the ordinal otherwise", "p-tea-1.md", "p-tea-1.md", []joinSeatRow{m("p-tea-01.md", "tea", 150)}, "p@-|miss p-tea-1.md tea 1/K|"},
		{"rows of another seat, ordinal and step, and of the name without its end", "p-tea-1.md", "p-tea-1.md",
			[]joinSeatRow{m("p-dev-1.md", "dev", 150), m("p-tea-2.md", "tea", 150), m("q-tea-1.md", "tea", 150), m("p-tea-1", "tea", 150)},
			"p@-|miss p-tea-1.md tea 1/K|"},
		{"one of a file's rows covers", "p-tea-1.md", "p-tea-1.md", []joinSeatRow{m("p-tea-1.md", "dev", 150), m("p-tea-1.md", "tea", 140)}, "p@150|"},
	} {
		rounds, found := joinSeatScan(joinSeatFiles(strings.Split(c.names, " "), strings.Split(c.cited, " ")), c.rows, 100)
		got := ""
		for _, s := range rounds {
			at := "-"
			if s.Dated {
				at = joinSeatTestNumber(s.At)
			}
			got += s.Step + "@" + at + "|"
		}
		for _, f := range found {
			if f.File == "" {
				got += "split " + strings.Join(f.Ks, " ") + "|"
				continue
			}
			got += "miss " + f.File + " " + f.Seat + " " + f.Ord + "/" + f.K
			if f.Split {
				got += " split"
			}
			got += "|"
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.label, got, c.want)
		}
	}
}

func joinSeatTestNumber(n int64) string {
	out := ""
	for ; n > 0; n /= 10 {
		out = string(rune('0'+n%10)) + out
	}
	return out
}

func TestJoinSeatRefusals(t *testing.T) {
	found := []joinSeatFinding{
		{Step: "p", Ks: []string{"6", "13"}},
		{Step: "p", File: "p-tea-2.md", Seat: "tea", Ord: "2", K: "K", Split: true},
		{Step: "q", File: "q-tea-1.md", Seat: "tea", Ord: "1", K: "2"},
	}
	split := "the sharded party round p's spawn-ledger rows disagree on K: its seat files match role-bound rows (sprint 7) at shard counts 6 13 with no single K every row-bearing seat shares, so no seat of the round can be joined to its row. Re-dispatch the round as role-bound Agent spawns under one K"
	miss := func(file, shard string) string {
		return "seat file " + file + " is a sharded party seat (tea, shard " + shard + ") with no role-bound row in L (sprint 7, role tea, role_contract_cited true, shard " + shard + "); a seat spawned outside the dispatch guard or written by hand has no record, and Check 17 runs no arm on a seat file. Re-dispatch that seat as a role-bound Agent spawn"
	}
	if got := joinSeatRefusals(found, nil, "L", "7"); !reflect.DeepEqual(got, []string{split, miss("p-tea-2.md", "2/K"), miss("q-tea-1.md", "1/2")}) {
		t.Errorf("%q", got)
	}
	if got := joinSeatRefusals(found, map[string]bool{"p": true, "q": true}, "L", "7"); !reflect.DeepEqual(got, []string{miss("p-tea-2.md", "2/K")}) {
		t.Errorf("skipped: %q", got)
	}
}

func TestJoinSeatInstall(t *testing.T) {
	for _, c := range []struct {
		log, sha string
		at       int64
		ok       bool
	}{
		{"bb 200\naa 100\n", "aa", 100, true},
		{"", "", 0, false},
		{"zz 100\n", "", 0, false},
		{"aa 1x\n", "", 0, false},
		{"aa\n", "", 0, false},
	} {
		if sha, at, ok := joinSeatInstall(c.log); sha != c.sha || at != c.at || ok != c.ok {
			t.Errorf("%q: %q %d %v", c.log, sha, at, ok)
		}
	}
}

func TestJoinSeatDate(t *testing.T) {
	for _, c := range []struct {
		label string
		n     int
		clean bool
		log   string
		want  joinSeatEra
	}{
		{"both before", 2, true, "@99 aa\n\nd/x.md\nd/y.md\n", joinSeatLegacy},
		{"one after", 2, true, "@100 bb\n\nd/x.md\n@99 aa\n\nd/y.md\n", joinSeatJudged},
		{"added again after", 1, true, "@150 bb\n\nd/x.md\n@99 aa\n\nd/x.md\n", joinSeatJudged},
		{"added by the install", 1, true, "@100 ee\n\nd/x.md\n", joinSeatLegacy},
		{"added again before", 1, true, "@99 bb\n\nd/x.md\n@150 aa\n\nd/x.md\n", joinSeatLegacy},
		{"never committed", 2, true, "@150 bb\n\nd/x.md\n", joinSeatUndatable},
		{"not clean", 1, false, "@150 bb\n\nd/x.md\n", joinSeatUndatable},
		{"no seat", 0, true, "", joinSeatUndatable},
		{"a time that is no number", 1, true, "@x aa\n\nd/x.md\n", joinSeatJudged},
		{"a time past holding", 1, true, "@99999999999999999999 aa\n\nd/x.md\n", joinSeatJudged},
	} {
		if got := joinSeatDate(c.n, c.clean, c.log, "ee", 100); got != c.want {
			t.Errorf("%s: %d", c.label, got)
		}
	}
}

// Must-not 15: the marker era is one step's, read over the whole directory.
func TestJoinSeatUnfinished(t *testing.T) {
	files := []joinSeatMark{
		{Name: ".p-tea-9.md", Step: "h", Marked: true},
		{Name: "h-tea-1.md"},
		{Name: "p-dev-1.md", Step: "p", Marked: true},
		{Name: "p-pm-1.md", Step: "p", Marked: true},
		{Name: "p-tea-1.md"},
		{Name: "q-tea-1.md"},
		{Name: "r-tea-1.md", Marked: true},
	}
	want := []string{"seat file p-tea-1.md does not end in its 'seat-complete:' line while its step 'p' is in the marker era (p-dev-1.md p-pm-1.md); that seat had not finished, and a repair applying it applies unfinished findings"}
	if got := joinSeatUnfinished([]string{"h-tea-1.md", "p-dev-1.md", "p-tea-1.md", "p-tea-2.md", "q-tea-1.md"}, files); !reflect.DeepEqual(got, want) {
		t.Errorf("%q", got)
	}
}

func TestJoinSeatPlace(t *testing.T) {
	for in, want := range map[string]string{
		"/r/st/" + joinSeatParty + "/s7":  "/r/st|7",
		"/r/st/" + joinSeatParty + "/s":   "",
		"/r/st/" + joinSeatParty + "/x7":  "",
		"/r/st/other/s7":                  "",
		"/r/st/" + joinSeatParty + "/s7/": "",
	} {
		state, sprint, ok := joinSeatPlace(in)
		if got := state + "|" + sprint; ok != (want != "") || ok && got != want {
			t.Errorf("%q: %q %v", in, got, ok)
		}
	}
}

// A row whose role is not text still speaks of a seat: its role is its value as written, never no role.
func TestJoinSeatRoleNotText(t *testing.T) {
	for raw, want := range map[string]string{`"tea"`: "tea", `7`: "7", `true`: "true", `null`: "null", ``: "null"} {
		line := `{"ts":"2030-01-02T03:04:05Z","sprint":7,"role_contract_cited":true,"shard":"1/2"`
		if raw != "" {
			line += `,"role":` + raw
		}
		rows, skipped := record.SpawnParse([]byte(line + "}\n"))
		if skipped != 0 || len(rows) != 1 {
			t.Fatalf("%s: %d rows, %d skipped", raw, len(rows), skipped)
		}
		got := joinSeatRows(rows, "7")
		if len(got) != 1 || got[0].Role != want {
			t.Errorf("role %s: got %+v, want role %q", raw, got, want)
		}
	}
}
