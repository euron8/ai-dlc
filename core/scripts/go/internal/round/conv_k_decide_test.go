package round

import (
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

const (
	convKTestID  = "toolu_abcdefghijklmnopqrstuvwx"
	convKTestCut = "2026-03-01T00:00:00Z"
)

func TestConvKLogParse(t *testing.T) {
	log := "C 1767225600\n\ndiff --git a/x b/x\n+++ b/x\n+version: 0.663.0\n+skill_version: 9.9.9\n" +
		"C 1769904000\n-version: 0.663.0\n+version:\t\v0.700.0\r\n version: 8.0.0\n+ version: 8.0.0\n+Version: 8.0.0\n+version:\n" +
		"C x\n+version: 0.701.0\u00a0b c\n"
	want := []convKStampRow{{"2026-01-01T00:00:00Z", "0.663.0"}, {"2026-02-01T00:00:00Z", "0.700.0"}, {"2026-02-01T00:00:00Z", "0.701.0\u00a0b"}}
	if got := convKLogParse(log); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q", got)
	}
	if got := convKLogParse("+version: 1.0.0\nC 99999999999999999999\n+version: 1.0.0\n"); got != nil {
		t.Fatalf("a version no commit dates: %q", got)
	}
}

func TestConvKAtLeast(t *testing.T) {
	for _, c := range []struct {
		v, rel string
		want   bool
	}{
		{"0.663.0", "0.663.0", true}, {"0.662.9", "0.663.0", false}, {"0.663.1", "0.663.0", true},
		{"0.1000.0", "0.663.0", true}, {"1.0.0", "0.663.0", true}, {"0.0663.0", "0.663.0", true},
		{"0.663", "0.663.0", true}, {"0.663", "0.663.1", false}, {"0.663.0-rc1", "0.663.0", true},
		{"é.663.0", "0.663.0", true}, {"0.é663.0", "0.663.0", false}, {"main", "0.663.0", false},
		{"0.1436.0", "1.0.0", false}, {"9998.99999.99999", "1.0.0", true}, {"9999.0.0", "1.0.0", true},
	} {
		if got := convKAtLeast(c.v, c.rel); got != c.want {
			t.Errorf("%s against %s: %v", c.v, c.rel, got)
		}
	}
}

func TestConvKFirst(t *testing.T) {
	rows := []convKStampRow{{"2026-05-01T00:00:00Z", "0.700.0"}, {"2026-03-01T00:00:00Z", "0.664.0"}, {"2026-04-01T00:00:00Z", "0.665.0"}, {"2026-01-01T00:00:00Z", "0.600.0"}}
	for rel, want := range map[string]string{"0.663.0": "2026-03-01T00:00:00Z", "0.665.0": "2026-04-01T00:00:00Z", "0.700.0": "2026-05-01T00:00:00Z", "0.701.0": ""} {
		if got := convKFirst(rows, rel); got != want {
			t.Errorf("%s: %q", rel, got)
		}
	}
}

func TestConvKOpened(t *testing.T) {
	for _, c := range []struct{ at, stamp, want string }{
		{"2026-03-01T00:00:00Z", convKTestCut, ""},
		{"2026-03-01T00:00:01Z", convKTestCut, ""},
		{"2026-02-28T23:59:59Z", convKTestCut, convWhyLegacy},
		{"2026-04-01T00:00:00Z", "", convWhyNoStamp},
		{"", convKTestCut, convWhyUndated},
		{"2026-04-01T00:00:00.5Z", convKTestCut, convWhyUndated},
		{"2026-04-01t00:00:00Z", convKTestCut, convWhyUndated},
		{"2026-04-01T00:00:00Z\v", convKTestCut, convWhyUndated},
		{"2026-04-01T00:00:00Z\u00a0", convKTestCut, convWhyUndated},
		{"2026-04-01T00:00:00Z\r", convKTestCut, convWhyUndated},
		{"é2026-04-01T00:00:00Z", convKTestCut, convWhyUndated},
	} {
		if got := convKOpened(c.at, c.stamp); got != c.want {
			t.Errorf("%q against %q: %q, want %q", c.at, c.stamp, got, c.want)
		}
		if got := convKOwesRecord(c.at, c.stamp); got != (c.want == "") {
			t.Errorf("%q against %q owes a record: %v", c.at, c.stamp, got)
		}
	}
}

func TestConvKMapName(t *testing.T) {
	for _, c := range []struct{ artifact, pass, want string }{
		{"prd.md", "prd-adversarial-p2.md", "prd-p2"},
		{convKManifestName, "requirements-adversarial-p10.md", "requirements-p10"},
		{convKManifestName, "prd-adversarial-p1.md", "requirements-p1"},
		{"carry-over-evaluation.md", "coe-adversarial-p1.md", "coe-p1"},
		{"é.md", "é-adversarial-p08.md", "é-p8"},
		{"a.md", "a-adversarial-pass3.md", "a-p3"},
		{"a.md", "notes.md", ""},
	} {
		if got := convKMapName(c.artifact, c.pass); got != c.want {
			t.Errorf("%s %s: %q", c.artifact, c.pass, got)
		}
	}
}

func TestConvKIDKeys(t *testing.T) {
	for _, c := range []struct {
		ids, want string
		has       bool
	}{
		{"01=" + convKTestID + " 1=" + convKTestID + " 10=call_x\tcross=toolu_y", "1 10 cross", true},
		{"00=toolu_x cross-1=toolu_x", "0 cross-1", true},
		{"=toolu_x", "", false},
		{"1=toolu_", "", false}, {"1@toolu_x", "", false}, {"1=Toolu_x", "", false}, {"1=x=toolu_x", "", false}, {"none", "", false},
		{"1=toolu_=x", "", false}, {"1=toolu_a=x", "1", true},
		{"é=toolu_x", "é", true},
		{"1=toolu_a\u00a02=toolu_b", "1", true}, {"1=toolu_a\v2=toolu_b", "1", true}, {"\f1=toolu_a", "\f1", true},
	} {
		if got := strings.Join(convKIDKeys(c.ids), " "); got != c.want || convKHasIDs(c.ids) != c.has {
			t.Errorf("%q: %q %v", c.ids, got, convKHasIDs(c.ids))
		}
	}
	if got := convKIDKeys("=toolu_x"); len(got) != 1 {
		t.Errorf("an id with no key is a key of its own: %q", got)
	}
}

func TestConvKShaReaders(t *testing.T) {
	a, b := strings.Repeat("a1", 32), strings.Repeat("b2", 32)
	for v, want := range map[string]string{
		a: a, base.UpperASCII(a) + " x": a, a + "\r": a, a[:63]: "", a + "0": "", "x=" + a: "", a[:62] + "é": "", a + "\u00a0": "", "": "",
	} {
		if got := convKOneSHA(v); got != want {
			t.Errorf("%q: %q", v, got)
		}
	}
	got := convKPairs("SPEC=" + base.UpperASCII(a) + " prd@" + b + "\tSPEC=" + b + " x é=1 q=2=3")
	if want := map[string]string{"SPEC": a, "prd": b, "é": "1", "q": "2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("pairs %v", got)
	}
}

func convKTestSubject(rows, cross int) record.PartMapRecord {
	r := record.PartMapRecord{Kind: record.PartMapSubject, Sprint: "1", Pass: 1, Answer: record.PartMapMapped, Files: []record.PartMapFile{
		{Stem: "SPEC", Path: "a", SHA256: strings.Repeat("a", 64)}, {Stem: "prd", Path: "b", SHA256: strings.Repeat("b", 64)}}}
	for i := 1; i <= rows; i++ {
		r.Rows = append(r.Rows, "0"+convItoa(i)+"\ta\t1\t2\tprd ## a\tb")
	}
	for i := 1; i <= cross; i++ {
		r.Cross = append(r.Cross, convItoa(i)+"\t1,2")
	}
	return r
}

func TestConvKRecordFault(t *testing.T) {
	doc := func(files ...record.PartMapFile) record.PartMapRecord {
		return record.PartMapRecord{Kind: record.PartMapDocument, Answer: record.PartMapSerial, Files: files}
	}
	good := record.PartMapFile{Path: "/d", SHA256: strings.Repeat("a", 64)}
	for name, c := range map[string]struct {
		rec record.PartMapRecord
		bad bool
	}{
		"one file":     {doc(good), false},
		"no file":      {doc(), true},
		"two files":    {doc(good, good), true},
		"no sha":       {doc(record.PartMapFile{Path: "/d"}), true},
		"a subject":    {convKTestSubject(3, 3), false},
		"unread":       {record.PartMapRecord{Kind: record.PartMapDocument, Answer: record.PartMapUnread}, false},
		"unmapped":     {record.PartMapRecord{Kind: record.PartMapSubject, Answer: record.PartMapUnmapped}, false},
		"subject bare": {record.PartMapRecord{Kind: record.PartMapSubject, Answer: record.PartMapSerial}, true},
		"subject with no stem": {record.PartMapRecord{Kind: record.PartMapSubject, Answer: record.PartMapSerial,
			Files: []record.PartMapFile{good}}, true},
		"a row with no ordinal":   {func() record.PartMapRecord { r := convKTestSubject(2, 1); r.Rows[1] = "é\tx"; return r }(), true},
		"a group with no ordinal": {func() record.PartMapRecord { r := convKTestSubject(2, 1); r.Cross[0] = "1 1,2"; return r }(), true},
	} {
		if got := convKRecordFault(c.rec); (got != "") != c.bad {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestConvKRecordSkip(t *testing.T) {
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	doc := record.PartMapRecord{Kind: record.PartMapDocument, Answer: record.PartMapSerial, Files: []record.PartMapFile{{Path: "/d", SHA256: a}}}
	as := func(answer string) record.PartMapRecord { r := doc; r.Answer = answer; return r }
	for name, c := range map[string]struct {
		rec       record.PartMapRecord
		kind, sha string
		want      string
	}{
		"document":            {doc, record.PartMapDocument, a, ""},
		"document, upper":     {doc, record.PartMapDocument, base.UpperASCII(a), ""},
		"document moved":      {doc, record.PartMapDocument, b, convWhyBytesMoved},
		"document, no sha":    {doc, record.PartMapDocument, "x=" + a, convWhyUnreadable},
		"unread":              {as(record.PartMapUnread), record.PartMapDocument, a, convWhyUnreadable},
		"unmapped":            {record.PartMapRecord{Kind: record.PartMapSubject, Answer: record.PartMapUnmapped}, record.PartMapSubject, "", convWhyUnreadable},
		"the other kind":      {doc, record.PartMapSubject, a, convWhyAmbiguous},
		"subject":             {convKTestSubject(2, 1), record.PartMapSubject, "prd@" + b + " SPEC=" + a, ""},
		"subject, one moved":  {convKTestSubject(2, 1), record.PartMapSubject, "prd=" + a + " SPEC=" + a, convWhyBytesMoved},
		"subject, one absent": {convKTestSubject(2, 1), record.PartMapSubject, "SPEC=" + a, convWhyBytesMoved},
		"subject, stem case":  {convKTestSubject(2, 1), record.PartMapSubject, "prd=" + b + " spec=" + a, convWhyBytesMoved},
	} {
		if got, _ := convKRecordSkip(c.rec, c.kind, c.sha); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestConvKShapeOf(t *testing.T) {
	serial := record.PartMapRecord{Kind: record.PartMapSubject, Answer: record.PartMapSerial}
	keys := func(words ...string) string {
		var ids []string
		for _, w := range words {
			ids = append(ids, w+"="+convKTestID)
		}
		return strings.Join(ids, " ")
	}
	for name, c := range map[string]struct {
		rec  record.PartMapRecord
		ids  string
		want convKShape
	}{
		"serial":                    {serial, "", convKShapeRight},
		"serial with an id":         {serial, keys("1"), convKShapeSerial},
		"two parts":                 {convKTestSubject(2, 1), keys("2", "01", "cross"), convKShapeRight},
		"two parts, unpadded":       {convKTestSubject(2, 1), keys("1", "2", "cross"), convKShapeRight},
		"two parts, numbered cross": {convKTestSubject(2, 1), keys("1", "2", "cross-1"), convKShapeOther},
		"three parts, groups":       {convKTestSubject(3, 3), keys("1", "2", "3", "cross-1", "cross-2", "cross-3"), convKShapeRight},
		"three parts, one cross":    {convKTestSubject(3, 3), keys("1", "2", "3", "cross"), convKShapeLone},
		"three parts, a group less": {convKTestSubject(3, 3), keys("1", "2", "3", "cross-1", "cross-2"), convKShapeOther},
		"a part less":               {convKTestSubject(3, 3), keys("1", "2", "cross"), convKShapeOther},
		"another part":              {convKTestSubject(2, 1), keys("1", "3", "cross"), convKShapeOther},
		"no cross":                  {convKTestSubject(2, 1), keys("1", "2"), convKShapeOther},
		"none":                      {convKTestSubject(2, 1), "", convKShapeOther},
		"cross in another case":     {convKTestSubject(2, 1), keys("1", "2", "Cross"), convKShapeOther},
		"a key that is no number":   {convKTestSubject(2, 1), keys("1", "2", "é", "cross"), convKShapeOther},
		"an id with no key":         {convKTestSubject(2, 1), keys("1", "2", "", "cross"), convKShapeOther},
	} {
		if got, _ := convKShapeOf(c.rec, convKIDKeys(c.ids)); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
}

func TestConvKSmallReaders(t *testing.T) {
	for name, want := range map[string]bool{"coe-adversarial-p2.md": true, "coe-adversarial-p02.md": true, "coe-adversarial-p1.md": false,
		"coe-adversarial-p2b.md": false, "Coe-adversarial-p2.md": false, "xcoe-adversarial-p2.md": false} {
		if convKCarryOverLater(name) != want {
			t.Errorf("%s: %v", name, !want)
		}
	}
	block := string(convCoreBlock("artifact:", "artifact: \t", "artifact: a\u00a0b/\rx", "artifact: c"))
	if got := convKFirstArtifact([]byte("artifact: out\n" + block)); got != "a\u00a0b/" {
		t.Errorf("artifact %q", got)
	}
	if got := convKFirstArtifact([]byte(string(convCoreBlock("Artifact: a")) + "artifact: out\n")); got != "" {
		t.Errorf("artifact %q", got)
	}
	got := convKListed([]byte("file: SPEC a/b c.md \n  file:\tprd  d.md\nfile: lone\nFile: x y\nxfile: x y\nfile:\u00a0x y\n"))
	if want := []string{"a/b c.md", "d.md"}; !reflect.DeepEqual(got, want) {
		t.Errorf("listed %q", got)
	}
}

func TestConvKForDirectory(t *testing.T) {
	for _, c := range []struct {
		above, pass, series string
		want                bool
	}{
		{"/r/s7/stories", "/r/s7/stories-adversarial-p1.md", "stories", true},
		{"/r/s7/stories/epic", "stories-adversarial-p12.md", "stories", true},
		{"/r/s7/stories-2", "stories-adversarial-p1.md", "stories", false},
		{"/r/s7/Stories", "stories-adversarial-p1.md", "stories", false},
		{"/r/s7/stories", "stories-repair-p1.md", "stories-repair-p1.md", false},
		{"/r/s7", "-adversarial-p1.md", "", false},
	} {
		if series, ok := convKForDirectory(c.above, c.pass); series != c.series || ok != c.want {
			t.Errorf("%s by %s: %q %v", c.above, c.pass, series, ok)
		}
	}
}

// The words of an artifact line: a line whose first name is empty is passed over whole, and every byte that ends a word
// is one that is cut before the next, so the words end. A line is read up to a NUL.
func TestConvKArtifactWords(t *testing.T) {
	for line, want := range map[string]string{
		"a.md b.md": "a.md|b.md", " \ta.md\v\fb.md\r": "a.md|b.md", "a.md # b.md": "a.md|#|b.md", "\n": "c.md", "\fa.md b.md": "a.md|b.md", "a.md \fb.md": "a.md|b.md",
		"a.md\u00a0b.md": "a.md\u00a0b.md", "a.md \xff b.md\x00c": "a.md|\xff|b.md", "é.md É.md": "é.md|É.md", "a.md\nb.md": "a.md",
	} {
		if got := strings.Join(convKArtifactWords([]byte(convTestPass("artifact: "+line, "artifact: c.md"))), "|"); got != want {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
	for b := range 256 {
		if s := string([]byte{byte(b)}); (convKToken(s) == "") != (base.TrimLeftSpaceC(s) == "") {
			t.Errorf("byte %#x ends a word and is not cut, or is cut and ends none", b)
		}
	}
	for words, want := range map[string]string{"a.md b.md": "b.md", "a.md x/y": "x/y", "a.md VERSION 3": "", "a.md b.md # c.md": "b.md", "# a.md": "", "a.md": "", "a.md É.md b.MD": "É.md"} {
		if got := strings.Join(convKOtherArtifacts(strings.Split(words, " ")), "|"); got != want {
			t.Errorf("%q: %q, want %q", words, got, want)
		}
	}
}
