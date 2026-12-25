package record

import (
	"fmt"
	"strings"
	"testing"
)

func TestPartMapRecord(t *testing.T) {
	doc := PartMapRecord{Kind: PartMapDocument, Sprint: "3", Pass: 2, Files: []PartMapFile{{Path: "/r/a.md", SHA256: "ab"}}}
	with := func(f func(r *PartMapRecord)) PartMapRecord { r := doc; f(&r); return r }
	for _, r := range []PartMapRecord{
		with(func(r *PartMapRecord) { r.Answer, r.Reason = PartMapSerial, "one part" }),
		with(func(r *PartMapRecord) {
			r.Answer, r.Rows, r.Cross = PartMapMapped, []string{"1\t1\t2\t## A", "2\t3\t4\t## B  "}, []string{"1\t1,2"}
		}),
		with(func(r *PartMapRecord) { r.Kind, r.Files, r.Answer = PartMapSubject, nil, PartMapUnmapped }),
		with(func(r *PartMapRecord) {
			r.Kind, r.Files, r.Base = PartMapSubject, []PartMapFile{{"SPEC", "s", "ab"}, {"prd", "p", ""}}, "cd"
			r.Answer, r.Reason = PartMapUnread, "why"
		}),
	} {
		text := PartMapEncode(r)
		back, err := PartMapParse(text)
		if err != nil || fmt.Sprintf("%+v", back) != fmt.Sprintf("%+v", r) {
			t.Errorf("%s: %+v %v", text, back, err)
		}
	}
	odd := with(func(r *PartMapRecord) { r.Answer, r.Reason = PartMapUnread, "two\nlines\tand a tab" })
	if back, err := PartMapParse(PartMapEncode(odd)); err != nil || back.Reason != "two lines and a tab" {
		t.Errorf("%+v %v", back, err)
	}

	good := "map\tv1\nkind\tdocument\nsprint\t3\npass\t1\nfile\t-\t/a\tab\nanswer\tmap\t2\nrow\t1\t1\t1\tA\nrow\t2\t2\t2\tB\ncross\t1\t1,2\n"
	if _, err := PartMapParse([]byte(good)); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][2]string{
		{"map\tv1", "map\tv2"}, {"kind\tdocument", "kind\tother"}, {"sprint\t3\n", ""}, {"pass\t1", "pass\t0"}, {"pass\t1", "pass\tx"},
		{"file\t-\t/a\tab", "file\t/a\tab"}, {"answer\tmap\t2", "answer\tmap\t3"}, {"answer\tmap\t2", "answer\tserial\twhy"},
		{"answer\tmap\t2\n", ""}, {"row\t2\t2\t2\tB\n", ""}, {"cross\t1\t1,2\n", ""}, {"kind\tdocument", "kind\tdocument\nkind\tsubject"},
		{"pass\t1", "pass\t1\nwhat\tx"},
	} {
		if r, err := PartMapParse([]byte(strings.Replace(good, c[0], c[1], 1))); err == nil {
			t.Errorf("%q for %q was read: %+v", c[1], c[0], r)
		}
	}
	if _, err := PartMapParse(nil); err == nil {
		t.Error("an empty file was read")
	}
}

func TestPartSectionManifest(t *testing.T) {
	text := "document\t/d\nsha256\taa\npart\t1\t1\t2\t## A\ngap\t3\t4\tbb\npart\t2\t5\t6\t## B\n"
	m, err := PartSectionManifestParse([]byte(text))
	if err != nil || string(PartSectionManifestEncode(m)) != text || len(m.Parts()) != 2 || m.Assembled != "" {
		t.Fatalf("%+v %v", m, err)
	}
	text += string(PartSectionAssembledRow("cc"))
	once := PartSectionManifestReassembled([]byte(text), []PartSectionCopy{{"1", "x1"}, {"2", "x2"}}, "cc", "dd")
	want := strings.Replace(text, "assembled\tcc\n", "copy\t1\tx1\ncopy\t2\tx2\nreassembled_from\tcc\nassembled\tdd\n", 1)
	if string(once) != want {
		t.Errorf("%s", once)
	}
	again := PartSectionManifestReassembled(once, []PartSectionCopy{{"1", "y1"}}, "dd", "ee")
	if m, err = PartSectionManifestParse(again); err != nil || m.Assembled != "ee" || m.ReassembledFrom != "dd" || len(m.Copies) != 1 || len(m.Tiles) != 3 {
		t.Errorf("%+v %v", m, err)
	}
	for _, bad := range []string{"part\t1\t1\t2\n", "part\t../x\t1\t2\t## A\n", "part\t1\t0\t2\t## A\n", "part\t1\tx\t2\t## A\n", "gap\t5\t2\tbb\n", "copy\t1\n"} {
		if m, err := PartSectionManifestParse([]byte("document\t/d\nsha256\taa\n" + bad)); err == nil {
			t.Errorf("%q was read: %+v", bad, m)
		}
	}
}

func TestPartSubjectRecords(t *testing.T) {
	m := PartSubjectManifest{Sprint: "3", Trunk: "main", Base: "ab", Files: []PartSubjectFile{{"SPEC", "specs/a b/SPEC.md"}, {"prd", "prd.md"}}}
	text := string(PartSubjectManifestEncode(m))
	if back := PartSubjectManifestParse([]byte(text)); fmt.Sprint(back) != fmt.Sprint(m) {
		t.Errorf("%+v", back)
	}
	// Only the block is read, and the first value of a key.
	noisy := "base: zz\nfile: x y\n" + strings.Replace(text, "base: ab\n", "base: ab\nbase: cd\n", 1) + "sprint: 9\nfile: x y\n"
	if back := PartSubjectManifestParse([]byte(noisy)); fmt.Sprint(back) != fmt.Sprint(m) {
		t.Errorf("%+v", back)
	}
	row := PartSubjectRow{"02", "prd.md", 3, 9, "prd", "## Part B"}
	if back, ok := PartSubjectRowParse(row.Line()); !ok || back != row || row.Line() != "02\tprd.md\t3\t9\tprd ## Part B" {
		t.Errorf("%+v %v", back, ok)
	}
	for _, bad := range []string{"", "x\tf\t1\t2\tprd h", "1\tf\t1\tprd h", "1\tf\t1\t2\tprd", "1\tf\t0\t2\tprd h"} {
		if r, ok := PartSubjectRowParse(bad); ok {
			t.Errorf("%q was read: %+v", bad, r)
		}
	}
	s := PartSubjectSplit{Sprint: "3", Base: "ab", Manifest: "m", SHAs: []PartSubjectSHA{{"SPEC", "a"}},
		Parts: []PartSubjectPart{{PartSubjectRow{"1", "s", 1, 2, "SPEC", PartSubjectWhole}, "-"}, {row, "r/1.md"}}}
	back, err := PartSubjectSplitParse(PartSubjectSplitEncode(s))
	if err != nil || fmt.Sprint(back) != fmt.Sprint(s) {
		t.Errorf("%+v %v", back, err)
	}
	if _, err := PartSubjectSplitParse([]byte("part\t1\tSPEC\n")); err == nil {
		t.Error("a short part row was read")
	}
}
