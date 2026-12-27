package gate

import (
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

const (
	rotateT1 = "20300101T000000Z"
	rotateT2 = "20300102T000000Z"
	rotateT3 = "20300103T000000Z"
	rotateT4 = "20300104T000000Z"
)

func TestRotateArgs(t *testing.T) {
	for in, want := range map[string]rotateAsk{
		"--sprint s3":                               {Sprint: "s3"},
		"--apply --sprint s03 --state-dir ../x":     {Sprint: "s03", Apply: true, StateDir: "../x"},
		"--sprint s3 --series story-s3":             {Sprint: "s3", Series: "story-s3"},
		"--sprint s3 --series a\tb":                 {Sprint: "s3", Series: "a\tb"},
		"--legacy-through " + rotateT1 + " --apply": {Through: rotateT1, Apply: true},
	} {
		if got, why := rotateArgs(strings.Split(in, " ")); why != "" || got != want {
			t.Errorf("%q: %+v, %q", in, got, why)
		}
	}
	for _, in := range []string{"", "--apply", "--sprint", "--sprint  --apply", "--sprint 3", "--sprint s", "--sprint s3x", "--sprint s3/../x",
		"--sprint s1234567890", "--sprint s٣", "--sprint s3 --sprint s4", "--sprint=s3", "--sprint s3 --series", "--series a", "--sprint s3 --series a-s3-b",
		"--sprint s3 --series a\nb", "--sprint s3 --series a\xffb", "--legacy-through 2030", "--legacy-through x-" + rotateT1,
		"--legacy-through " + rotateT1 + "\n", "--legacy-through " + rotateT1 + " --sprint s3", "--legacy-through " + rotateT1 + " --series a", "--sprint s3 more", "--help"} {
		if got, why := rotateArgs(strings.Split(in, " ")); why == "" {
			t.Errorf("%q is taken as %+v", in, got)
		}
	}
}

func TestRotateUnmovable(t *testing.T) {
	for id, want := range map[string]bool{
		"planning-s3-" + rotateT1: false, "a-s03-b": false, "-s3-": false,
		"": true, "s3-planning": true, "story-s3": true, "planning-" + rotateT1: true, "a-s3x-b": true, "a-s3 -b": true, "a-S3-b": true, "a-s-b": true,
		"a-s1234567890-b": true, "a-s٣-b": true,
	} {
		if got := rotateUnmovable(id); got != want {
			t.Errorf("%q: %v", id, got)
		}
	}
}

func TestRotateRead(t *testing.T) {
	read := func(in string) (rotateVerdict, string) {
		v, err := record.AdjudVerdictParse([]byte(in))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		return rotateRead("p-"+rotateT1, v)
	}
	for in, want := range map[string]rotateVerdict{
		`{"verdicts":[]}`: {},
		`{"gate_series_id":null,"verdicts":[{"check_id":"1","verdict":"PASS"}]}`:                                               {},
		`{"gate_series_id":"","verdicts":[{"check_id":"1","verdict":"FAIL"}]}`:                                                 {Fails: []string{"1"}},
		`{"gate_series_id":"é 'x'\t","verdicts":[{"check_id":"1","verdict":"FAIL_WAIVED"},{"check_id":"2","verdict":"PASS"}]}`: {Series: "é 'x'\t", Fails: []string{"1"}},
		`{"verdicts":[{"check_id":"1","verdict":"pass"}]}`:                                                                     {Fails: []string{"1 (its verdict is no known word)"}},
		`{"verdicts":[{"check_id":7,"verdict":"FAIL"}]}`:                                                                       {Fails: []string{`(a row with check id "7")`}},
		`{"verdicts":[null]}`: {Fails: []string{`(a row with check id "") (its verdict is no known word)`}},
	} {
		want.Stem, want.Stamp = "p-"+rotateT1, rotateT1
		if got, why := read(in); why != "" || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, %q", in, got, why)
		}
	}
	for _, in := range []string{`{}`, `{"verdicts":null}`, `{"verdicts":{}}`, `{"gate_series_id":5,"verdicts":[]}`, `{"gate_series_id":false,"verdicts":[]}`,
		`{"gate_series_id":["a"],"verdicts":[]}`, `{"gate_series_id":"a\u0000b","verdicts":[]}`, `{"gate_series_id":"a\nb","verdicts":[]}`} {
		if got, why := read(in); why == "" {
			t.Errorf("%s is read as %+v", in, got)
		}
	}
}

func rotateOne(stem, series string, fails ...string) rotateVerdict {
	return rotateVerdict{Stem: stem, Stamp: rotateStamp(stem), Series: series, Fails: fails}
}

func TestRotateSelect(t *testing.T) {
	live := []rotateVerdict{rotateOne("a-"+rotateT1, ""), rotateOne("b-"+rotateT2, ""), rotateOne("c-"+rotateT3, ""), rotateOne("odd", ""),
		rotateOne("d-"+rotateT1, "p-s3-x"), rotateOne("e-"+rotateT1, "p-s30-x"), rotateOne("f-"+rotateT1, "p-x"), rotateOne("g-"+rotateT1, "p-x-2"), rotateOne("h-"+rotateT1, "story-s3")}
	for _, c := range []struct {
		ask  rotateAsk
		want string
	}{
		{rotateAsk{Sprint: "s3"}, "d"}, {rotateAsk{Sprint: "s30"}, "e"}, {rotateAsk{Sprint: "s4"}, ""},
		{rotateAsk{Sprint: "s3", Series: "p-x"}, "f"}, {rotateAsk{Sprint: "s3", Series: "p"}, ""},
		{rotateAsk{Through: rotateT2}, "ab"}, {rotateAsk{Through: "20300101T235959Z"}, "a"},
	} {
		move, stay := rotateSelect(c.ask, live)
		got := ""
		for _, v := range move {
			got += v.Stem[:1]
		}
		if got != c.want || len(move)+len(stay) != len(live) {
			t.Errorf("%+v moves %q, want %q; %d stay", c.ask, got, c.want, len(stay))
		}
	}
}

// A sidecar goes with the verdict whose stem it carries, and another verdict is nobody's sidecar.
func TestRotateSidecars(t *testing.T) {
	move, stay := []rotateVerdict{rotateOne("a", "")}, []rotateVerdict{rotateOne("a.b", ""), rotateOne("ab", "")}
	names := []string{".a.verdict.json", ".verdict-writes.jsonl", "a", "a.b.repair.md", "a.b.verdict.json", "a.repair.md", "a.repair2.x.md", "a.verdict.json", "ab.repair.md", "b.md"}
	if got := rotateSidecars(names, move, stay); !reflect.DeepEqual(got, []string{"a.repair.md", "a.repair2.x.md"}) {
		t.Errorf("moves %q", got)
	}
	if got := rotateSidecars(names, stay, move); !reflect.DeepEqual(got, []string{"a.b.repair.md", "ab.repair.md"}) {
		t.Errorf("moves %q", got)
	}
}

func TestRotateSurvivor(t *testing.T) {
	pass, fail, tagged := rotateOne("a-"+rotateT2, "x"), rotateOne("b-"+rotateT2, "", "7"), rotateOne("c-"+rotateT2, "p-s3-x", "7")
	for _, c := range []struct {
		stay []rotateVerdict
		want string
	}{
		{nil, ""}, {[]rotateVerdict{rotateOne("odd", "", "7")}, ""},
		{[]rotateVerdict{rotateOne("z-"+rotateT1, "", "7"), pass}, pass.Stem},
		{[]rotateVerdict{pass, tagged, fail}, fail.Stem}, {[]rotateVerdict{fail, pass}, fail.Stem},
		{[]rotateVerdict{fail, rotateOne("z-"+rotateT3, "x")}, "z-" + rotateT3},
	} {
		got, ok := rotateSurvivor(c.stay)
		if got.Stem != c.want || ok != (c.want != "") {
			t.Errorf("%+v: %q %v", c.stay, got.Stem, ok)
		}
	}
}

func TestRotateJudge(t *testing.T) {
	sprint, series, legacy := rotateAsk{Sprint: "s3"}, rotateAsk{Sprint: "s3", Series: "x"}, rotateAsk{Through: rotateT4}
	at := func(stamp string, fails ...string) []rotateVerdict {
		return []rotateVerdict{rotateOne("m-"+stamp, "x", fails...)}
	}
	left := rotateOne("l-"+rotateT2, "", "7")
	for i, c := range []struct {
		ask  rotateAsk
		move []rotateVerdict
		left rotateVerdict
		want rotateStrand
	}{
		{sprint, at(rotateT1), left, rotateStrands}, // the close is refused though the live pass stays the same one
		{sprint, at(rotateT3), rotateOne("l-"+rotateT2, ""), rotateFree},
		{sprint, at(rotateT3), rotateOne("l-"+rotateT2, "p-s4-x", "7"), rotateFree},
		{sprint, at(rotateT3), rotateOne("l-"+rotateT2, "story-s4", "7"), rotateStrands},
		{series, at(rotateT1), left, rotateFree}, {series, at(rotateT2), left, rotateStrands}, {series, at(rotateT3), left, rotateStrands},
		{legacy, at(rotateT1), left, rotateFree}, {legacy, at(rotateT2), left, rotateStrands},
		{series, at("odd"), left, rotateFree},
		{series, at(rotateT2, "7"), left, rotateTied}, {series, at(rotateT3, "7"), left, rotateStrands},
		{series, append(at(rotateT3), at(rotateT2, "7")...), left, rotateStrands},
	} {
		if got := rotateJudge(c.ask, c.move, c.left); got != c.want {
			t.Errorf("%d: %v, want %v", i, got, c.want)
		}
	}
}

func TestRotateGroups(t *testing.T) {
	got := rotateGroups([]rotateVerdict{
		rotateOne("a-"+rotateT3, "new", "7"), rotateOne("b-"+rotateT1, "retried", "7"), rotateOne("c-"+rotateT2, "retried"),
		rotateOne("d-"+rotateT1, "old"), rotateOne("e-"+rotateT1, "old", "7"), rotateOne("odd", "none"), rotateOne("odd2", "none", "7"),
		rotateOne("f-"+rotateT4, "mixed", "7"), rotateOne("odd3", "mixed"), rotateOne("g-"+rotateT1, "p-s3-x", "7"), rotateOne("h-"+rotateT1, "", "7")})
	want := []rotateSeries{
		{"none", "", "", true, []string{"odd.verdict.json", "odd2.verdict.json"}},
		{"old", rotateT1, rotateT1, true, []string{"d-" + rotateT1 + ".verdict.json", "e-" + rotateT1 + ".verdict.json"}},
		{"retried", rotateT2, rotateT1, false, []string{"b-" + rotateT1 + ".verdict.json", "c-" + rotateT2 + ".verdict.json"}},
		{"new", rotateT3, rotateT3, true, []string{"a-" + rotateT3 + ".verdict.json"}},
		{"mixed", rotateT4, "", true, []string{"f-" + rotateT4 + ".verdict.json", "odd3.verdict.json"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

// A sprint is named only when one is possible.
func TestRotateHint(t *testing.T) {
	r := func(n int, min, max string) rotateRange {
		return rotateRange{Name: "s" + string(rune('0'+n)), N: n, Min: min, Max: max}
	}
	two := []rotateRange{r(3, rotateT2, rotateT2)}
	for _, c := range []struct {
		id, oldest string
		ranges     []rotateRange
		closing    string
		sprint     string
		why        string
	}{
		{"s7-x", rotateT1, two, "s9", "s7", "the id itself"}, {"x-s7", "", nil, "s9", "s7", "the id itself"},
		{"s7-x-s8", rotateT1, two, "s9", "", "(s7, s8)"}, {"s7x", "", two, "s9", "", "(no stamp)"},
		{"x", rotateT1, nil, "s9", "", "(..s9)"}, {"x", rotateT1, two, "s9", "", "(below s3)"}, {"x", rotateT2, two, "s9", "s3", "falls inside s3's"},
		{"x", rotateT3, two, "s4", "s4", "the only sprint"}, {"x", rotateT3, two, "s5", "", "(s4..s5)"}, {"x", rotateT3, two, "s3", "", "(backfill below s4)"},
		{"x", rotateT3, append(two, r(5, rotateT4, rotateT4)), "s9", "s4", "between s3's archive and s5's"},
		{"x", rotateT3, append(two, r(6, rotateT4, rotateT4)), "s9", "", "(s4..s5)"}, {"x", rotateT3, append(two, r(4, rotateT4, rotateT4)), "s9", "", "(s3..s4)"},
		{"x", rotateT3, []rotateRange{r(3, rotateT1, rotateT4), r(4, rotateT2, rotateT4)}, "s9", "", "(s3, s4)"},
		{"x", rotateT3, []rotateRange{r(3, rotateT1, rotateT4), r(4, rotateT2, rotateT2)}, "s9", "", "(s3)"},
	} {
		if sprint, why := rotateHint(c.id, c.oldest, c.ranges, c.closing); sprint != c.sprint || !strings.Contains(why, c.why) {
			t.Errorf("%s at %s closing %s: %q, %q; want %q, %q", c.id, c.oldest, c.closing, sprint, why, c.sprint, c.why)
		}
	}
}

func TestRotateCommand(t *testing.T) {
	got := rotateSteps(rotateAsk{Sprint: "s4", StateDir: "/a b"}, []rotateSeries{{ID: "it's é", Newest: rotateT1, Oldest: rotateT1}}, nil)
	if want := "    " + gateProgram + ` gate rotate-adjudication --sprint s<N> --series 'it'\''s é' --state-dir '/a b'`; got[0] != want || !strings.HasPrefix(got[1], "        NO HINT (..s4)") {
		t.Errorf("got %q", got)
	}
}
