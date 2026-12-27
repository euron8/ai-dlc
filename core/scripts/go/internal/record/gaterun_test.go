package record

import (
	"errors"
	"io/fs"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

func gateRunToy() GateRun {
	return GateRun{AdjudRun: AdjudRun{Gate: "story", GateType: "story", Sprint: "7", Step: "s.md", Nonce: "story-20270101T000000Z",
		TS: "2027-01-01T00:00:00Z", Judgment: []string{"1"}, Stories: []string{"docs/a b.md"}},
		Rows: []GateRunRow{{ID: "9", Kind: "script", Result: "PASS", Examined: "2", Evidence: "f:1", Message: "a <b> & \"c\"\té"},
			{ID: "1", Kind: "judgment", Result: "PENDING", Examined: "-", Evidence: "-"}},
		Ext: []GateRunExt{{ID: "EXT-1", Entry: "extensions/ours.md"}}}
}

// TestGateRunWrittenAndRead: a record reads back as it was written, row order kept, and the reader of the
// adjudication rules reads the same file.
func TestGateRunWrittenAndRead(t *testing.T) {
	w, _ := basetest.World(t)
	want := gateRunToy()
	path, err := GateRunWrite(w, want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := GateRunRead(w, want.Nonce)
	if err != nil || got.Path != path || !reflect.DeepEqual(got.Rows, want.Rows) || !reflect.DeepEqual(got.Ext, want.Ext) {
		t.Errorf("%+v %v", got, err)
	}
	known, err := AdjudRunRead(w, want.Nonce)
	if err != nil || known.Gate != "story" || known.GateType != "story" || known.Sprint != "7" || known.Step != "s.md" || known.TS != want.TS ||
		!reflect.DeepEqual(known.Judgment, want.Judgment) || !reflect.DeepEqual(known.Stories, want.Stories) {
		t.Errorf("%+v %v", known, err)
	}
	if _, err := GateRunRead(w, "story-20270101T000001Z"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a pass with no record: %v", err)
	}
	if err := w.FS.Mkdir(AdjudRunPath(w, "story-dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := GateRunRead(w, "story-dir"); err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a record that cannot be read: %v", err)
	}
	away := gateRunToy()
	away.Nonce = "../x"
	if _, err := GateRunWrite(w, away); err == nil {
		t.Error("a nonce that leaves the directory was taken")
	}
}

// TestGateRunNotWritten: what would not read back as itself is refused; the nearest record that does is not.
func TestGateRunNotWritten(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*GateRun)
		ok     bool
	}{
		"as it is":                   {func(*GateRun) {}, true},
		"no extension":               {func(r *GateRun) { r.Ext = nil }, true},
		"no story, no judgment":      {func(r *GateRun) { r.Stories, r.Judgment = nil, nil }, true},
		"a line end in a story":      {func(r *GateRun) { r.Stories[0] = "a\nb" }, true},
		"a message that is not text": {func(r *GateRun) { r.Rows[0].Message = "x\xff" }, true},
		"a story that is not text":   {func(r *GateRun) { r.Stories[0] = "a\xff" }, false},
		"an entry that is not text":  {func(r *GateRun) { r.Ext[0].Entry = "a\xff" }, false},
		"a step that is not text":    {func(r *GateRun) { r.Step = "a\xff" }, false},
		"an id that is not text":     {func(r *GateRun) { r.Rows[0].ID = "a\xff" }, false},
		"a row twice":                {func(r *GateRun) { r.Rows[1].ID = "9" }, false},
		"a row with no id":           {func(r *GateRun) { r.Rows[0].ID = "" }, false},
		"a row with no kind":         {func(r *GateRun) { r.Rows[0].Kind = "" }, false},
		"a row with no result":       {func(r *GateRun) { r.Rows[0].Result = "" }, false},
		"no row":                     {func(r *GateRun) { r.Rows = nil }, false},
		"an extension with no id":    {func(r *GateRun) { r.Ext[0].ID = "" }, false},
		"no gate":                    {func(r *GateRun) { r.Gate = "" }, false},
	} {
		r := gateRunToy()
		c.change(&r)
		if _, err := GateRunEncode(r); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestGateRunDamaged(t *testing.T) {
	data, err := GateRunEncode(gateRunToy())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range [][2]string{{`"order"`, `"other"`}, {`"kinds"`, `"kind"`}, {`"ext"`, `"exts"`}, {`"results"`, `"result"`},
		{`"f:1",`, ``}, {`"ext": [
  [
   "EXT-1",
   "extensions/ours.md"
  ]
 ]`, `"ext": null`}, {`"9": "script"`, `"8": "script"`}, {`"extensions/ours.md"`, `"extensions/ours.md", "x"`}} {
		bad := strings.Replace(string(data), c[0], c[1], 1)
		if bad == string(data) {
			t.Fatalf("%s is not in\n%s", c[0], data)
		}
		if r, err := GateRunParse([]byte(bad)); err == nil {
			t.Errorf("%s for %s was read as %+v", c[1], c[0], r)
		}
	}
	if _, err := GateRunParse(data[:len(data)/2]); err == nil {
		t.Error("half a record was read")
	}
}
