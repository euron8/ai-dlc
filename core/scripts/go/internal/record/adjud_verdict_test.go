package record

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

const (
	adjudNonce = "planning-20300102T030405Z"
	adjudGood  = `{"schema_id":"S","gate_type":"planning","gate_series_id":"planning-s4-20300102T030000Z",
"gate_nonce":"planning-20300102T030405Z","generated_at":"2030-01-02T03:10:00Z","adjudicator_agent_id":"a","catalog":"core",
"verdicts":[{"check_id":"5","verdict":"PASS","evidence":"e"},{"check_id":"6","verdict":"FAIL_WAIVED","waiver_id":"S4 x","evidence":"e"}],
"carried":{"10":"n1","5":"n0"}}`
)

func TestAdjudVerdictParse(t *testing.T) {
	v, err := AdjudVerdictParse([]byte(adjudGood + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !v.SchemaID.Is("S") || !v.GateNonce.Is(adjudNonce) || !v.Catalog.Is("core") || len(v.Verdicts) != 2 ||
		!v.Verdicts[1].WaiverID.Is("S4 x") || v.Verdicts[0].WaiverID.Has() || v.VerdictsKind != AdjudList {
		t.Errorf("read as %+v", v)
	}
	if !reflect.DeepEqual(v.Carried.Checks, []string{"5", "10"}) || !v.Carried.Origins["10"].Is("n1") {
		t.Errorf("carried: %+v", v.Carried)
	}
}

// What is absent, empty, null and of another kind stay apart, and only text has a Text.
func TestAdjudVerdictKinds(t *testing.T) {
	for in, want := range map[string]AdjudKind{
		`{}`: AdjudAbsent, `{"catalog":null}`: AdjudNull, `{"catalog":""}`: AdjudText, `{"catalog": "x"}`: AdjudText,
		`{"catalog":5}`: AdjudOther, `{"catalog":true}`: AdjudOther, `{"catalog":["x"]}`: AdjudList, `{"catalog":{"x":1}}`: AdjudObject,
		`{"Catalog":"x"}`: AdjudAbsent,
	} {
		v, err := AdjudVerdictParse([]byte(in))
		if err != nil || v.Catalog.Kind != want || (v.Catalog.Text != "") != strings.HasSuffix(in, `"catalog": "x"}`) {
			t.Errorf("%s: %v %q %v, want %v", in, v.Catalog.Kind, v.Catalog.Text, err, want)
		}
	}
	v, err := AdjudVerdictParse([]byte(`{"verdicts":[7,{"check_id":7,"waiver_id":null}],"carried":[]}`))
	if err != nil || v.Verdicts[0].IsObject || !v.Verdicts[1].IsObject || v.Verdicts[1].CheckID.Kind != AdjudOther ||
		v.Verdicts[1].CheckID.Text != "" || !v.Verdicts[1].WaiverID.Has() || v.Carried.Kind != AdjudList {
		t.Errorf("rows: %+v %v", v, err)
	}
	if v, _ := AdjudVerdictParse([]byte(`{"verdicts":{}}`)); v.VerdictsKind != AdjudObject || v.Verdicts != nil {
		t.Errorf("a list that is an object: %+v", v)
	}
}

func TestAdjudVerdictRefused(t *testing.T) {
	for in, want := range map[string]error{
		"": ErrAdjudNotJSON, " \n": ErrAdjudNotJSON, "{": ErrAdjudNotJSON, `{}{}`: ErrAdjudNotJSON, "{}\n{}\n": ErrAdjudNotJSON,
		"{\"a\":\"\xff\"}": ErrAdjudNotJSON, `{"a":"\ud800"}`: ErrAdjudNotJSON, `{"a":"\ud800\u0041"}`: ErrAdjudNotJSON,
		`{"a":"\udc00"}`: ErrAdjudNotJSON, `{"a":NaN}`: ErrAdjudNotJSON, "\ufeff{}": ErrAdjudNotJSON,
		`[]`: ErrAdjudNotObject, `null`: ErrAdjudNotObject, ` "x"`: ErrAdjudNotObject,
	} {
		if _, err := AdjudVerdictParse([]byte(in)); !errors.Is(err, want) {
			t.Errorf("%q: %v, want %v", in, err, want)
		}
	}
	for _, in := range []string{`{}`, " {}\r\n", `{"a":"\ud83d\ude00"}`, `{"a":"\\ud800"}`, `{"a":"\u00e9\n"}`} {
		if _, err := AdjudVerdictParse([]byte(in)); err != nil {
			t.Errorf("%q is refused: %v", in, err)
		}
	}
}

func TestAdjudVerdictEncode(t *testing.T) {
	v, err := AdjudVerdictParse([]byte(strings.Replace(adjudGood, `"evidence":"e"}]`, `"evidence":"é <\"> \u2028"}]`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	want := `{
  "schema_id": "S",
  "gate_type": "planning",
  "gate_series_id": "planning-s4-20300102T030000Z",
  "gate_nonce": "planning-20300102T030405Z",
  "generated_at": "2030-01-02T03:10:00Z",
  "adjudicator_agent_id": "a",
  "catalog": "core",
  "verdicts": [
    {
      "check_id": "5",
      "verdict": "PASS",
      "evidence": "e"
    },
    {
      "check_id": "6",
      "verdict": "FAIL_WAIVED",
      "waiver_id": "S4 x",
      "evidence": "\u00e9 <\"> \u2028"
    }
  ],
  "carried": {
    "5": "n0",
    "10": "n1"
  }
}
`
	if got := string(AdjudVerdictEncode(v)); got != want {
		t.Errorf("written as\n%s", got)
	}
	v.Carried, v.Verdicts = AdjudCarried{}, nil
	if got := string(AdjudVerdictEncode(v)); !strings.HasSuffix(got, "\"core\",\n  \"verdicts\": []\n}\n") {
		t.Errorf("with no row and nothing carried:\n%s", got)
	}
}

func TestAdjudVerdictRead(t *testing.T) {
	w, _ := basetest.World(t)
	path := AdjudVerdictPath(w, adjudNonce)
	if _, err := AdjudVerdictRead(w, path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing verdict: %v", err)
	}
	transcriptWrite(t, path, "")
	if _, err := AdjudVerdictRead(w, path); !errors.Is(err, ErrAdjudNotJSON) {
		t.Errorf("an empty verdict: %v", err)
	}
	transcriptWrite(t, path, adjudGood)
	v, err := AdjudVerdictRead(w, OutputName+"/"+adjudDirName+"/"+adjudNonce+".verdict.json")
	if err != nil || v.Stem != adjudNonce || string(v.Data) != adjudGood {
		t.Errorf("read as %+v, %v", v, err)
	}
	if _, err := AdjudVerdictRead(w, AdjudDir(w)); err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a directory: %v", err)
	}
	transcriptUnreadable(t, path)
	if _, err := AdjudVerdictRead(w, path); err == nil || errors.Is(err, ErrAdjudNotJSON) {
		t.Errorf("an unreadable verdict: %v", err)
	}
	for in, want := range map[string]string{"/a/x.verdict.json": "x", "x.json": "x", "a.b/x": "x", "x.verdict.json.bak": "x.verdict.json.bak"} {
		if got := AdjudVerdictStem(in); got != want {
			t.Errorf("stem of %s: %q", in, got)
		}
	}
}

func TestAdjudWriteOnce(t *testing.T) {
	w, _ := basetest.World(t)
	dir := w.Root + "/d"
	if err := AdjudWriteOnce(w, dir+"/x", []byte("1")); err == nil {
		t.Error("written into a directory that is not there")
	}
	os.Mkdir(dir, 0o755)
	if err := AdjudWriteOnce(w, dir+"/x", []byte("1")); err != nil {
		t.Fatal(err)
	}
	os.Symlink("nowhere", dir+"/link")
	for _, p := range []string{dir + "/x", dir + "/link"} {
		if err := AdjudWriteOnce(w, p, []byte("2")); !errors.Is(err, ErrAdjudExists) {
			t.Errorf("%s, a name that is taken: %v", p, err)
		}
	}
	if b, _ := os.ReadFile(dir + "/x"); string(b) != "1" {
		t.Errorf("the first bytes did not stay: %q", b)
	}
}

func adjudRunText(edit ...string) string {
	return strings.NewReplacer(edit...).Replace(`{"gate": "story-gate", "gate_type": "planning", "sprint": "4", "step": "planning.md",
 "nonce": "` + adjudNonce + `", "ts": "2030-01-02T03:04:05Z", "judgment": ["5"], "stories": ["a.md"], "arms": "x"}`)
}

func TestAdjudRun(t *testing.T) {
	r, err := AdjudRunParse([]byte(adjudRunText()))
	if err != nil || r.Gate != "story-gate" || r.GateType != "planning" || r.Sprint != "4" || r.Nonce != adjudNonce ||
		!reflect.DeepEqual(r.Stories, []string{"a.md"}) || !reflect.DeepEqual(r.Judgment, []string{"5"}) || r.Fields["arms"] == nil {
		t.Fatalf("read as %+v, %v", r, err)
	}
	if r, err := AdjudRunParse([]byte(adjudRunText(`["a.md"]`, `[]`))); err != nil || len(r.Stories) != 0 {
		t.Errorf("no story: %+v %v", r, err)
	}
	for _, e := range [][]string{{`"4"`, `4`}, {`"4"`, `"4a"`}, {`"4"`, `"٤"`}, {`"4"`, `""`}, {`"gate"`, `"gates"`}, {`"planning",`, `null,`},
		{`["a.md"]`, `"a.md"`}, {`["a.md"]`, `[1]`}, {`["5"]`, `null`}, {`{`, `[{`, `}`, `}]`}} {
		if _, err := AdjudRunParse([]byte(adjudRunText(e...))); err == nil {
			t.Errorf("accepted with %v", e)
		}
	}

	w, _ := basetest.World(t)
	if _, err := AdjudRunRead(w, adjudNonce); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing record: %v", err)
	}
	if n, err := AdjudRunNonces(w); n != nil || err != nil {
		t.Errorf("no directory: %v %v", n, err)
	}
	path := AdjudRunPath(w, adjudNonce)
	transcriptWrite(t, path, adjudRunText())
	if r, err := AdjudRunRead(w, adjudNonce); err != nil || r.Path != path {
		t.Errorf("read as %+v, %v", r, err)
	}
	transcriptWrite(t, AdjudRunPath(w, "other"), adjudRunText())
	if _, err := AdjudRunRead(w, "other"); err == nil {
		t.Error("another pass's record is accepted")
	}
	transcriptWrite(t, AdjudRunDir(w)+"/notes.txt", "")
	if n, err := AdjudRunNonces(w); err != nil || !reflect.DeepEqual(n, []string{"other", adjudNonce}) {
		t.Errorf("the passes: %v %v", n, err)
	}
	for _, n := range []string{"", "a/b", "../x"} {
		if _, err := AdjudRunRead(w, n); err == nil || errors.Is(err, fs.ErrNotExist) {
			t.Errorf("the nonce %q: %v", n, err)
		}
	}
	transcriptWrite(t, path, "")
	if _, err := AdjudRunRead(w, adjudNonce); !errors.Is(err, ErrAdjudNotJSON) {
		t.Errorf("an empty record: %v", err)
	}
	transcriptUnreadable(t, path)
	if _, err := AdjudRunRead(w, adjudNonce); err == nil || errors.Is(err, ErrAdjudNotJSON) {
		t.Errorf("an unreadable record: %v", err)
	}
}

const adjudLine = `{"gate_nonce":"n","gate_series_id":"s","catalog":"core","adjudicator_agent_id":"a","check_id":"5","verdict":"PASS","evidence":"e"}`

func TestAdjudPart(t *testing.T) {
	for in, want := range map[string]AdjudPartName{
		"/d/n.part-1of2.jsonl": {"n", 1, 2}, "n.part-1of1.part-10of12.jsonl": {"n.part-1of1", 10, 12},
	} {
		if got, ok := AdjudPartNameOf(in); !ok || got != want {
			t.Errorf("%s: %+v %v", in, got, ok)
		}
	}
	for _, in := range []string{"n.part-0of2.jsonl", "n.part-01of2.jsonl", "n.part-1of2.json", ".part-1of2.jsonl", "n.part-1of2.jsonl\n",
		"n.part-1of99999999999999999999.jsonl", "n.part-١of2.jsonl"} {
		if got, ok := AdjudPartNameOf(in); ok {
			t.Errorf("%q is a part: %+v", in, got)
		}
	}
	rows, err := AdjudPartParse([]byte(adjudLine + "\r\n\n  \n" + adjudLine))
	if err != nil || len(rows) != 2 || rows[0].Wrong != nil || rows[1].Wrong != nil || rows[1].Line != 4 || !rows[0].CheckID.Is("5") ||
		len(rows[0].Keys) != 7 || rows[0].WaiverID.Has() {
		t.Errorf("read as %+v, %v", rows, err)
	}
	for _, in := range []string{"[]", "{", adjudLine + adjudLine, "{\"a\":\r1}", "{\"a\":\"\u2028\"}", "{\"a\":\"\u0085\"}", "\u00a0"} {
		if rows, err := AdjudPartParse([]byte(in)); err != nil || len(rows) != 1 || rows[0].Wrong == nil {
			t.Errorf("%q: %+v %v", in, rows, err)
		}
	}
	if _, err := AdjudPartParse([]byte("\xff")); err == nil {
		t.Error("bytes that are not text are accepted")
	}
	if rows, err := AdjudPartParse(nil); rows != nil || err != nil {
		t.Errorf("no byte: %v %v", rows, err)
	}

	w, _ := basetest.World(t)
	if f, err := AdjudPartFiles(w, "n"); f != nil || err != nil {
		t.Errorf("no directory: %v %v", f, err)
	}
	one, two := AdjudDir(w)+"/n.part-1of2.jsonl", AdjudDir(w)+"/n.part-2of2.jsonl"
	if _, err := AdjudPartRead(w, one); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing part: %v", err)
	}
	transcriptWrite(t, one, adjudLine)
	transcriptWrite(t, two, adjudLine)
	transcriptWrite(t, AdjudDir(w)+"/nn.part-1of2.jsonl", adjudLine)
	if f, err := AdjudPartFiles(w, "n"); err != nil || !reflect.DeepEqual(f, []string{one, two}) {
		t.Errorf("the parts: %v %v", f, err)
	}
	if p, err := AdjudPartRead(w, one); err != nil || !p.NameOK || p.Name != (AdjudPartName{"n", 1, 2}) || len(p.Rows) != 1 {
		t.Errorf("read as %+v, %v", p, err)
	}
	transcriptUnreadable(t, one)
	if _, err := AdjudPartRead(w, one); err == nil {
		t.Error("an unreadable part is accepted")
	}
	if !AdjudPartsWhole("n", []string{two, one}) {
		t.Error("the two parts are not whole")
	}
	for _, f := range [][]string{nil, {one}, {one, one}, {one, two, "n.part-3of3.jsonl"}, {one, "n.part-2of2.jsonl.bak"}, {one, "m.part-2of2.jsonl"}, {one, "n.part-3of2.jsonl"}} {
		if AdjudPartsWhole("n", f) {
			t.Errorf("%v are whole", f)
		}
	}
}

func TestAdjudSubjectsAndCarry(t *testing.T) {
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	s := AdjudSubjects{Files: []AdjudSubjectFile{{"docs/x y", a}}, Combined: map[string]string{"10": b, "5": AdjudEmptySubject}}
	text, err := AdjudSubjectsEncode(s)
	if err != nil || string(text) != "@\tdocs/x y\t"+a+"\n5\t*\tEMPTY\n10\t*\t"+b+"\n" {
		t.Errorf("written as %q, %v", text, err)
	}
	if got, err := AdjudSubjectsParse(text); err != nil || !reflect.DeepEqual(got, s) {
		t.Errorf("read back as %+v, %v", got, err)
	}
	if got, err := AdjudSubjectsParse([]byte("5\tx\t" + a + "\n5\t*\t" + b + "\n")); err != nil || got.Files != nil || got.Combined["5"] != b {
		t.Errorf("the older form: %+v %v", got, err)
	}
	for _, in := range []string{"5\t*\n", "5\t*\t" + b + "\n5\t*\t" + b, "5\t*\tempty", "@\tx\tEMPTY", "\t*\t" + b, "5\t*\t" + b + "\tx", "5\t*\t" + b + "\r"} {
		if _, err := AdjudSubjectsParse([]byte(in)); err == nil {
			t.Errorf("%q is accepted", in)
		}
	}
	for _, p := range []string{"", "a\tb", "a\n5\t*\t" + b} {
		if _, err := AdjudSubjectsEncode(AdjudSubjects{Files: []AdjudSubjectFile{{p, a}}}); err == nil {
			t.Errorf("the path %q is written", p)
		}
	}

	c := AdjudCarry{{"10", "n0", b}, {"5", "n0", a}}
	text, err = AdjudCarryEncode(c)
	if err != nil || string(text) != "5\tn0\t"+a+"\n10\tn0\t"+b+"\n" {
		t.Errorf("written as %q, %v", text, err)
	}
	for _, in := range []string{"", "\n", "5\tn0\n", "5\tn0\tEMPTY\n", "5\tn0\t" + a + "\n5\tn1\t" + a + "\n"} {
		if _, err := AdjudCarryParse([]byte(in)); err == nil {
			t.Errorf("the plan %q is accepted", in)
		}
	}
	if _, err := AdjudCarryEncode(AdjudCarry{{"5\t", "n0", a}}); err == nil {
		t.Error("an id holding a tab is written")
	}

	w, _ := basetest.World(t)
	if _, err := AdjudCarryRead(w, "n"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing plan: %v", err)
	}
	transcriptWrite(t, AdjudCarryPath(w, "n"), string(text))
	if got, err := AdjudCarryRead(w, "n"); err != nil || len(got) != 2 {
		t.Errorf("read as %v, %v", got, err)
	}
	if r, ok := c.Row("5"); !ok || r.SHA != a {
		t.Errorf("row 5: %+v %v", r, ok)
	}
	transcriptUnreadable(t, AdjudCarryPath(w, "n"))
	if _, err := AdjudCarryRead(w, "n"); err == nil {
		t.Error("an unreadable plan is accepted")
	}
	if _, err := AdjudSubjectsRead(w, AdjudSubjectsPath(w, "n")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing record: %v", err)
	}
	transcriptWrite(t, AdjudMergeSubjectsPath(w, "n"), "")
	if got, err := AdjudSubjectsRead(w, AdjudMergeSubjectsPath(w, "n")); err != nil || len(got.Combined) != 0 {
		t.Errorf("an empty record: %+v %v", got, err)
	}
}

// The schema this tree ships is read; one that lacks a declaration is refused.
func TestAdjudSchema(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "schemas", "gate-adjudication-verdict.json"))
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("the schema is not beside this module")
	}
	if err != nil {
		t.Fatal(err)
	}
	s, err := AdjudSchemaParse(data)
	if err != nil || s.Escalated != "llm" || len(s.Classes) != 4 || len(s.Rows) != 4 || s.Marker == "" {
		t.Fatalf("read as %+v, %v", s, err)
	}
	for _, r := range s.Rows {
		if r.Required == (r.Name == "waiver_id") {
			t.Errorf("field %s: required %v", r.Name, r.Required)
		}
	}
	for n, want := range map[string]bool{adjudNonce: true, adjudNonce + "\n": false, "x" + adjudNonce: false, "planning-٢٠٣٠٠١٠٢T030405Z": false} {
		if s.Nonce.MatchString(n) != want {
			t.Errorf("the nonce %q: %v", n, !want)
		}
	}
	good := `{"envelope":{"marker":"M"},"patterns":{"gate_nonce":"a","iso8601_utc":"b"},"derivation":{"adjudication_classes":["llm"],"escalated_class":"llm"},"fields":[{"name":"verdicts","item_fields":[{"name":"check_id"}]}]}`
	if _, err := AdjudSchemaParse([]byte(good)); err != nil {
		t.Fatal(err)
	}
	for _, e := range [][2]string{{`"M"`, `""`}, {`"a"`, `""`}, {`"a"`, `"("`}, {`["llm"]`, `["x"]`}, {`"verdicts"`, `"v"`}, {`"patterns"`, `"p"`}} {
		if _, err := AdjudSchemaParse([]byte(strings.Replace(good, e[0], e[1], 1))); err == nil {
			t.Errorf("accepted with %v", e)
		}
	}
	w, _ := basetest.World(t)
	if _, err := AdjudSchemaRead(w, ""); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("no schema: %v", err)
	}
}
