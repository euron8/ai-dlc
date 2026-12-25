package release

import (
	"reflect"
	"testing"
)

func TestBacklogCiteTokens(t *testing.T) {
	type c = BacklogCite
	cases := []struct {
		line string
		want []c
		sk   string
	}{
		{"see core/a/b.go:12 \"the phrase\" end", []c{{Path: "core/a/b.go", Span: "12", From: 12, To: 12, Phrase: "the phrase"}}, "see core/a/b.go:\x01 \"the phrase\" end"},
		{"`lib.x:3-9` \"p q\"", nil, "`lib.x:3-9` \"p q\""},
		{"`notes.md:3-9` \"p q\"", []c{{Path: "notes.md", Span: "3-9", From: 3, To: 9, Phrase: "p q"}}, "`notes.md:\x02` \"p q\""},
		{"a/b:1 and c/d:2-3", []c{{Path: "a/b", Span: "1", From: 1, To: 1}, {Path: "c/d", Span: "2-3", From: 2, To: 3}}, "a/b:\x01 and c/d:\x02"},
		{"a/b:7 (two \"x\" binds none)", []c{{Path: "a/b", Span: "7", From: 7, To: 7}}, "a/b:\x01 (two \"x\" binds none)"},
		{"a/b:7\t\"tab is no space\"", []c{{Path: "a/b", Span: "7", From: 7, To: 7}}, "a/b:\x01\t\"tab is no space\""},
		{"a/b:7\u00a0\"no-break space\"", []c{{Path: "a/b", Span: "7", From: 7, To: 7}}, "a/b:\x01\u00a0\"no-break space\""},
		{"a/b:7 \u201ccurly\u201d", []c{{Path: "a/b", Span: "7", From: 7, To: 7}}, "a/b:\x01 \u201ccurly\u201d"},
		{"a/b:7 \"\"", []c{{Path: "a/b", Span: "7", From: 7, To: 7}}, "a/b:\x01 \"\""},
		{"a/b:7   \"three spaces\"", []c{{Path: "a/b", Span: "7", From: 7, To: 7, Phrase: "three spaces"}}, "a/b:\x01   \"three spaces\""},
		{".githooks/pre-push:40 \"x\"", []c{{Path: ".githooks/pre-push", Span: "40", From: 40, To: 40, Phrase: "x"}}, ".githooks/pre-push:\x01 \"x\""},
		{"plain.txt:4 and word:5 and x.MD:6", nil, "plain.txt:4 and word:5 and x.MD:6"},
		{"caf\u00e9/b.go:3", nil, "caf\u00e9/b.go:3"},
		{"a/b:\u0663", nil, "a/b:\u0663"},
		{"a/b:12-", []c{{Path: "a/b", Span: "12", From: 12, To: 12}}, "a/b:\x01-"},
		{"x.json:1-2-3", []c{{Path: "x.json", Span: "1-2", From: 1, To: 2}}, "x.json:\x02-3"},
		{"", nil, ""},
	}
	for _, k := range cases {
		got := BacklogCiteTokens(k.line)
		for i := range got {
			got[i].tail = ""
		}
		if len(got) != len(k.want) || (len(got) > 0 && !reflect.DeepEqual(got, k.want)) {
			t.Errorf("%q: %+v, want %+v", k.line, got, k.want)
		}
		if sk := BacklogCiteSkeleton(k.line); sk != k.sk {
			t.Errorf("%q: skeleton %q, want %q", k.line, sk, k.sk)
		}
	}
	if BacklogCiteSkeleton("a/b:3 \"p\" x") != BacklogCiteSkeleton("a/b:99 \"p\" x") || BacklogCiteSkeleton("a/b:3 \"p\"") == BacklogCiteSkeleton("a/b:3-4 \"p\"") || BacklogCiteSkeleton("a/b:3 \"p\"") == BacklogCiteSkeleton("a/b:3 \"q\"") {
		t.Error("skeletons: equal but for the numbers, and only then")
	}
}

func TestBacklogCiteEvidence(t *testing.T) {
	lines := []string{
		"## BL-1 title",                       // 0
		"**LANDED (v1.0.0).** x",              // 1 evidence
		"text **PARTIAL (v1.0.0).** mid-line", // 2 evidence
		"a Failure caught: b",                 // 3 evidence
		"verify: sh grep 'Failure caught:' x", // 4 never
		"  verify: sh x **LANDED (v1",         // 5 never
		"failure caught: lower case",          // 6
		"Outcome measured: s1",                // 7 evidence
		"second line of the paragraph",        // 8 evidence
		"verify: manual",                      // 9 never, inside the paragraph
		" \t",                                 // 10 a blank line ends it
		"after the paragraph",                 // 11
		"<br>**Outcome measured: s2",          // 12 evidence
		"\u00a0",                              // 13 a no-break space is no blank: evidence
		"",                                    // 14
		"the Outcome measured: mid-line",      // 15
		"**LANDED\u00a0(v1.0.0).**",           // 16
	}
	want := []int{1, 2, 3, 7, 8, 12, 13}
	if got := BacklogCiteEvidence(lines); !reflect.DeepEqual(got, want) {
		t.Errorf("evidence lines %v, want %v", got, want)
	}
}

func TestBacklogCiteResolve(t *testing.T) {
	files := []string{"README.md", "core/a/one.go", "core/b/two" + backlogMD, "scripts/two" + backlogMD, "scripts/x/three.awk", backlogDocs + "/four" + backlogMD, "top.json"}
	prefix := BacklogCiteConsumerPrefixes
	if len(prefix) != 4 {
		t.Fatalf("consumer prefixes: %q", prefix)
	}
	cases := []struct{ path, want string }{
		{"core/a/one.go", "core/a/one.go"},
		{"README.md", "README.md"},
		{"one.go", "core/a/one.go"},
		{"three.awk", "scripts/x/three.awk"},
		{"two.md", BacklogCiteNoFile},  // two tracked files of that name
		{"four.md", BacklogCiteNoFile}, // not under the two searched trees
		{"top.json", "top.json"},       // a root file is itself
		{"core/a/none.go", BacklogCiteNoFile},
		{"a/one.go", BacklogCiteNoFile}, // a path is never searched by its last name
		{"One.go", BacklogCiteNoFile},   // letters are matched as written
		{prefix[0] + "x.txt", BacklogCiteConsumer},
		{prefix[1] + "x", BacklogCiteConsumer},
		{prefix[2] + "rules/x.md", BacklogCiteConsumer},
		{prefix[3] + "x", BacklogCiteConsumer},
		{"x/" + prefix[0] + "y", BacklogCiteNoFile}, // the prefix must open the path
	}
	for _, c := range cases {
		if got := BacklogCiteResolve(files, c.path); got != c.want {
			t.Errorf("%s: %s, want %s", c.path, got, c.want)
		}
	}
}

func TestBacklogCitePhraseIn(t *testing.T) {
	cases := []struct {
		line, phrase string
		want         bool
	}{
		{"  if x  then\ty  ", "x then y", true},
		{"if x then y", " x   then ", true},
		{"if x then y", "X then", false},
		{"if x\u00a0then y", "x then", false},
		{"if xthen y", "x then", false},
		{"anything", "", false},
		{"anything", " \t ", false},
		{"", "x", false},
		{"a  b", "a b", true},
	}
	for _, c := range cases {
		if got := BacklogCitePhraseIn(c.line, c.phrase); got != c.want {
			t.Errorf("%q in %q: %v, want %v", c.phrase, c.line, got, c.want)
		}
	}
}
