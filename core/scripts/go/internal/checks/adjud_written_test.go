package checks

import (
	"os"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A verdict word counts only as it is spelled between its quotes.
func TestAdjudWordWritten(t *testing.T) {
	said := `"` + adjudQuote + `" 2030-01-02T02:00:00Z`
	for _, k := range []struct {
		name, row, status string
		exit              int
		says              string
	}{
		{"a failure that is suppressed", `"FAIL"`, "SUPPRESSED (operator)", 0, "PASS"},
		{"with its first letter escaped", `"\u0046AIL"`, "SUPPRESSED (operator)", 1, adjudRuleCoverage},
		{"a failure that is waived", `"FAIL_WAIVED","waiver_id":"S4 five"`, "OVERRIDDEN", 0, "PASS"},
		{"with its line escaped", `"FAIL\u005fWAIVED","waiver_id":"S4 five"`, "OVERRIDDEN", 1, adjudRuleCoverage},
	} {
		a := newAdjudTree(t)
		a.put(suppressLedger, "")
		a.put(suppressEsc, adjudEntry("S4 five", k.status, "5", said))
		text := strings.Replace(adjudVerdictText(adjudNow, adjudSeries4, adjudFailed("5")), `"FAIL"`, k.row, 1)
		r := a.run("verdict", "planning", a.verdict(adjudNow, text), "--transcript-dir", a.operator("2030-01-02T02:00:05Z", adjudQuote))
		if a.want(r, k.exit, k.says); t.Failed() {
			t.Fatalf("at: %s", k.name)
		}
	}
	for word, exit := range map[string]int{"FAIL_WAIVED": 0, `FAIL\u005fWAIVED`: 1} {
		a := newAdjudTree(t)
		a.put(suppressLedger, "")
		a.put(suppressEsc, adjudEntry("S4 five", "OVERRIDDEN", "5", said))
		for h := 1; h <= 3; h++ {
			a.verdict(adjudHour(h), adjudVerdictText(adjudHour(h), "planning-s4-A", map[string]string{"5": adjudRowText("5", word, "S4 five")}))
		}
		a.want(a.run("series", record.AdjudDir(a.w)), exit, map[int]string{0: "PASS", 1: "verdicts[1]"}[exit])

		v, err := record.AdjudVerdictParse([]byte(adjudVerdictText(adjudNow, adjudSeries4, map[string]string{"5": adjudRowText("5", word, "S4 five")})))
		if err != nil {
			t.Fatal(err)
		}
		if got := AdjudWaivedChecks(v, []SuppressWaiverRow{{Key: "S4 five", Status: "OVERRIDDEN"}}); slices.Contains(got, "5") != (exit == 0) {
			t.Errorf("%s lifts %q", word, got)
		}
	}
	for word, exit := range map[string]int{"PASS": 0, `P\u0041SS`: 1} {
		a := newAdjudTree(t)
		p := a.part(adjudNow, 1, 1, adjudPartLine("3", "PASS"), adjudPartLine("5", word), adjudPartLine("6", "PASS"), adjudPartLine("7", "PASS"))
		if r := a.run("check-part", p); (r.Exit == 0) != (exit == 0) || exit != 0 && !strings.Contains(string(r.PrintedErr)+string(r.Printed), "plain word") {
			t.Errorf("a part with %s: %+v", word, r)
		}
		if r := a.run("merge", a.mergeArgs(adjudNow, p)...); r.Exit != 2*exit {
			t.Errorf("a merge with %s: %+v", word, r)
		}
	}
}

// The tree a verdict's path names is the tree its directory is in.
func TestAdjudPlaceLinked(t *testing.T) {
	for _, k := range []struct {
		name string
		link func(out, other string) (at, to string) // the link that is made
		via  func(out string) string                 // the directory the verdict is named in; nil: its own
		exit int
	}{
		{"no link", nil, nil, 0},
		{"a way round, by the text", nil, func(out string) string { return out + "/gate-adjudication/../gate-adjudication" }, 0},
		{"the whole tree by another name", func(out, other string) (string, string) {
			return out[:strings.LastIndexByte(out, '/')] + "/alias", other[:strings.LastIndexByte(other, '/')]
		}, func(out string) string {
			return out[:strings.LastIndexByte(out, '/')] + "/alias" + out[strings.LastIndexByte(out, '/'):] + "/gate-adjudication"
		}, 0},
		{"the whole output directory of another tree", func(out, other string) (string, string) { return out, other }, nil, 2},
		{"the directory of another tree", func(out, other string) (string, string) {
			return out + "/gate-adjudication", other + "/gate-adjudication"
		}, nil, 2},
		{"another directory of the same tree", func(out, other string) (string, string) {
			return out + "-2/gate-adjudication", out + "/gate-adjudication"
		},
			func(out string) string { return out + "-2/gate-adjudication" }, 2},
		{"a way round, through a link", func(out, other string) (string, string) { return out + "/way", other + "/sub" },
			func(out string) string { return out + "/way/../gate-adjudication" }, 2},
	} {
		a := newAdjudTree(t)
		away := a.w
		away.Root = a.w.Root + "/other"
		out, other := record.OutputDir(a.w), record.OutputDir(away)
		for _, d := range []string{out + "/gate-adjudication", out + "-2", other + "/gate-adjudication", other + "/sub"} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		at := other // the tree that dispatched an adjudicator for the pass; the other one did for none
		if k.link == nil {
			at = out
		}
		quiet := `{"ts":"2030-01-01T00:00:00Z","role":"dev"}`
		a.adds(out+"/spawn-ledger.jsonl", quiet)
		a.adds(other+"/spawn-ledger.jsonl", quiet)
		a.adds(at+"/spawn-ledger.jsonl", `{"ts":"2030-01-02T03:01:00Z","role":"gate-adjudicator"}`)
		if k.link != nil {
			from, to := k.link(out, other)
			if err := os.RemoveAll(from); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(to, from); err != nil {
				t.Fatal(err)
			}
		}
		dir := out + "/gate-adjudication"
		if k.via != nil {
			dir = k.via(out)
		}
		path := dir + "/" + adjudNow + record.AdjudVerdictSuffix
		if err := os.WriteFile(path, []byte(adjudVerdictText(adjudNow, adjudSeries4, nil)), 0o644); err != nil {
			t.Fatal(err)
		}
		a.want(a.run("verdict", "planning", path), k.exit, map[int]string{0: "PASS", 2: "link into another tree"}[k.exit])
		if t.Failed() {
			t.Fatalf("at: %s", k.name)
		}
	}
}

// A path from the working directory is one from the directory itself, whatever name the caller came there by.
func TestAdjudPlaceWorkingDirectory(t *testing.T) {
	a := newAdjudTree(t)
	away := a.w
	away.Root = a.w.Root + "/other"
	out, other := record.OutputDir(a.w), record.OutputDir(away)
	name := adjudNow + record.AdjudVerdictSuffix
	in := out[strings.LastIndexByte(out, '/')+1:] + "/gate-adjudication/"
	at := t.TempDir()
	for _, d := range []string{out + "/gate-adjudication", a.w.Root + "/sub/deep", other, away.Root + "/sub"} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for from, to := range map[string]string{other + "/gate-adjudication": out + "/gate-adjudication", a.w.Root + "/w": away.Root + "/sub",
		at + "/tree": a.w.Root, at + "/out": out, at + "/dir": out + "/gate-adjudication", at + "/deep": a.w.Root + "/sub/deep"} {
		if err := os.Symlink(to, from); err != nil {
			t.Fatal(err)
		}
	}
	a.adds(out+"/spawn-ledger.jsonl", `{"ts":"2030-01-02T03:01:00Z","role":"gate-adjudicator"}`)
	a.adds(other+"/spawn-ledger.jsonl", `{"ts":"2030-01-01T00:00:00Z","role":"dev"}`)
	a.verdict(adjudNow, adjudVerdictText(adjudNow, adjudSeries4, nil))
	for _, k := range []struct {
		cwd, path string
		exit      int
	}{
		{a.w.Root, in + name, 0}, {at + "/tree", in + name, 0}, {at + "/tree/sub", "../" + in + name, 0},
		{at + "/out", "gate-adjudication/" + name, 0}, {at + "/dir", name, 0}, {at + "/dir", "./" + name, 0}, {at + "/deep", "../../" + in + name, 0},
		{away.Root + "/sub", "../" + in + name, 2}, {a.w.Root + "/w", "../" + in + name, 2}, {a.w.Root + "/w", away.Root + "/" + in + name, 2},
	} {
		b := a
		b.w.Cwd, b.w.FS = k.cwd, base.OSFS(k.cwd)
		b.want(b.run("verdict", "planning", k.path), k.exit, map[int]string{0: "PASS", 2: "link into another tree"}[k.exit])
		if t.Failed() {
			t.Fatalf("from %s: %s", k.cwd, k.path)
		}
	}
}

// What stands behind a blank of another kind in a derivation is a file it may read.
func TestAdjudCarryOperandBlank(t *testing.T) {
	basetest.Beside(t)
	carries := "ADJUDICATE 3 CARRY-REFUSED-CHECK\nCARRY 5 " + adjudPrior + "\nCARRY 6 " + adjudPrior + "\nADJUDICATE 7 NOT-DECLARED\nUNCARRIED-COUNT 2\n"
	for _, blank := range []string{" ", "\u00a0", "\u2003", "\v", "\f", "\x1c"} {
		for _, moved := range []bool{false, true} {
			a := newAdjudTree(t)
			a.put("notes/n.txt", "1\n")
			a.put("notes/m.txt", "1\n")
			a.put("notes/plan-4/a.md", "```derived\n$ cat notes/n.txt # it's"+blank+"notes/m.txt\n1\n```\n")
			a.judged()
			want := carries
			if moved {
				a.put("notes/m.txt", "2\n")
				want = adjudAllJudged("CARRY-SUBJECT-MOVED")
			}
			a.plans(want)
		}
	}
}

// A nonce but for its line end or a digit of another script is no old file's name, whatever gate type it is of.
func TestAdjudSeriesNonceNear(t *testing.T) {
	const series = "planning-s4-A"
	for _, k := range []struct {
		name, id, nonce string // id "": no series id
		exit            int
		says            string
	}{
		{"no nonce", "", "planning-x", 0, "made before every series"},
		{"one of its gate type and a line end", "", `planning-20300102T020000Z\n`, 1, "in order"},
		{"one of another and a line end", "", `story-20300102T020000Z\n`, 1, "in order"},
		{"one of another with another digit", "", "story-20300102T02000\u0660Z", 1, "in order"},
		{"another gate type's, in another sprint", "planning-s5-A", `story-20300102T020000Z\n`, 0, "1 pass"},
		{"its own gate type's, in another sprint", "planning-s5-A", `planning-20300102T020000Z\n`, 1, "cannot be told"},
	} {
		a := newAdjudTree(t)
		a.passes(adjudSeriesPass{1, series, ""})
		id := ""
		if k.id != "" {
			id = `"gate_series_id":"` + k.id + `",`
		}
		a.verdict(adjudHour(2), strings.NewReplacer(`"gate_series_id":"`+series+`",`, id, `"gate_nonce":"`+adjudHour(2), `"gate_nonce":"`+k.nonce,
			"2030-01-02T03:03:00Z", "2029-01-02T03:03:00Z").Replace(adjudVerdictText(adjudHour(2), series, nil)))
		if a.want(a.run("series", "--sprint", "4", record.AdjudDir(a.w)), k.exit, k.says); t.Failed() {
			t.Fatalf("at: %s", k.name)
		}
	}
}

func TestAdjudMapIDBlank(t *testing.T) {
	const head = "checks:\n  - id: a\nnon_catalog_units:\n"
	for text, ok := range map[string]bool{
		"checks:\n  - id: 5\n":                                     true,
		"checks:\n  - id: a\u00a0b\n":                              true,
		"checks:\n  - id: 5\u00a0\n":                               false,
		"checks:\n  - id: \u00a05\n":                               false,
		"checks:\n  - id: 5\u2003\n":                               false,
		"checks:\n  - id: \"5\u00a0\"\n":                           false,
		head + "  - id: u\n":                                       true,
		head + "  - id: u\u00a0\n":                                 false,
		head + "  - id: u\n    checks:\n      - id: c\n":           true,
		head + "  - id: u\n    checks:\n      - id: \"c\u00a0\"\n": false,
	} {
		if _, err := AdjudParseMap([]byte(text)); (err == nil) != ok || !ok && !strings.Contains(err.Error(), "with a blank") {
			t.Errorf("%q: %v", text, err)
		}
	}
}

func TestAdjudNamedUnread(t *testing.T) {
	for _, k := range []struct {
		id, line string
		named    bool
	}{
		{"u\u00e9", "u\u00e9", true}, {"u\u00e9", `u\u00e9`, true}, {"u\u00e9", `u\u00E9`, true}, {"u\u00e9", `u\u00e8`, false}, {"u1", `\u00751`, true},
		{"u\U0001f600", `u\ud83d\ude00`, true}, {"u\U0001f600", `u\ud83d\ude01`, false}, {"u/1", `u\/1`, true}, {"u1", `\\u00751`, false},
		{"u1", `\n\"\t z`, false}, {"u1", `z\u00`, true}, {"u1", `z\q`, true}, {"u1", `z\`, true}, {"u1", `z\ud83d`, true}, {"u1", `z\ud83d\u0041`, true},
		{"u1", `z\ude00`, true}, {"u1", `z\u00g1`, true},
	} {
		if n := adjudNamedUnread([]byte("ok\n"+k.line), []record.SpawnRow{{Line: 1}}, k.id); n != map[bool]int{true: 2}[k.named] {
			t.Errorf("%q on %q: line %d", k.id, k.line, n)
		}
	}
	if n := adjudNamedUnread([]byte(`u1 \q`), []record.SpawnRow{{Line: 1}}, "u1"); n != 0 {
		t.Errorf("a row that was read: line %d", n)
	}
}

// An origin with a check that is not named by text carries nothing.
func TestAdjudCarryOriginRow(t *testing.T) {
	basetest.Beside(t)
	carries := "ADJUDICATE 3 CARRY-REFUSED-CHECK\nCARRY 5 " + adjudPrior + "\nCARRY 6 " + adjudPrior + "\nADJUDICATE 7 NOT-DECLARED\nUNCARRIED-COUNT 2\n"
	for _, k := range []struct{ name, row, want string }{
		{"the rows it was merged with", "", carries},
		{"a row more of another check", `{"check_id": "8", "verdict": "FAIL", "evidence": "no"},`, carries},
		{"a row whose check is a number", `{"check_id": 5, "verdict": "FAIL", "evidence": "no"},`, adjudAllJudged("CARRY-PRIOR-ROW-MISMATCH")},
		{"a row that is no object", `5,`, adjudAllJudged("CARRY-PRIOR-ROW-MISMATCH")},
	} {
		a := newAdjudTree(t)
		a.judged()
		p := record.AdjudVerdictPath(a.w, adjudPrior)
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.Replace(string(b), `"verdicts": [`, `"verdicts": [`+k.row, 1)
		a.putAbs(p, text)
		(&adjudCase{w: a.w, state: a.w}).seals(adjudSealVerdict, p, []byte(text))
		if a.plans(k.want); t.Failed() {
			t.Fatalf("at: %s", k.name)
		}
	}
}

// A plain file where the directory of extensions would be holds none; what cannot be looked into is an error.
func TestAdjudReadRootsNoDirectory(t *testing.T) {
	a := newAdjudTree(t)
	rel := "core/skills/ai-dlc/" + manifestRootsName
	a.put(adjudMapAt, adjudMapTxt+"read_roots:\n  story: [map.md]\n")
	a.put(rel, `{"story": ["own.md"]}`)
	a.want(a.run("read-roots", "story"), 0, "own.md")
	file := a.w.Root + "/" + rel
	dir := file[:strings.LastIndexByte(file, '/')]
	if os.Getuid() != 0 {
		os.Chmod(dir, 0)
		a.want(a.run("read-roots", "story"), 2, "READ-ROOTS-EXTENSION")
		os.Chmod(dir, 0o755)
	}
	a.drop(file)
	os.Mkdir(file, 0o755)
	a.want(a.run("read-roots", "story"), 2, "READ-ROOTS-EXTENSION")
	a.drop(file)
	a.drop(dir)
	if err := os.WriteFile(dir, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	a.want(a.run("read-roots", "story"), 0, "map.md")
	a.want(a.run("read-roots", "planning"), 0, "NONE: planning")
}
