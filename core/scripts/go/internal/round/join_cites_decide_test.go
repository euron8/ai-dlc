package round

import (
	"slices"
	"testing"
)

func TestJoinCiteParts(t *testing.T) {
	at := joinCitePlace{Parent: "/w/proj/", ParentPhysical: "/real/proj/", StateName: "out"}
	sub := at
	sub.Subject, sub.SubjectRel = true, "nested/out"
	for _, c := range []struct {
		name, text string
		at         joinCitePlace
		want       []string
	}{
		{"one token, its line number dropped", "### F\n- disposition: repaired\n- edit: `out/a_B.md:3`\n", at, []string{"out/a_B.md"}},
		{"every extension, the longest", "- edit: a.md b.json c.jsonl d.yaml e.yml f.txt g.csv h.go i.markdown j.MD\n", at,
			[]string{"a.md", "b.json", "c.jsonl", "d.yaml", "e.yml", "f.txt", "g.csv"}},
		{"an escalated entry", "### F\n- edit: a.md\n- disposition: **Escalated** (x)\n### G\n- edit: b.md\n", at, []string{"b.md"}},
		{"no edit", "### F\n- edit: n/a (part 01.md's edits)\n- edit: `None`, see c.md\n", at, nil},
		{"an insertion is an edit", "### F\n- edit: n/a (insertion) in d.md\n", at, []string{"d.md"}},
		{"sorted, each once", "- edit: b.md, a.md\n- edit: a.md\n", at, []string{"a.md", "b.md"}},
		{"both spellings of the parent", "- edit: /w//proj/out/a.md /real/proj/out/b.md /other/out/c.md\n", at, []string{"/other/out/c.md", "out/b.md", "out/a.md"}},
		{"from the project root", "- edit: nested/out/a.md nested/outer/b.md\n", sub, []string{"out/a.md", "nested/outer/b.md"}},
		{"from the project root in another mode", "- edit: nested/out/a.md\n", at, []string{"nested/out/a.md"}},
	} {
		got := joinCiteParts([]joinFile{{Name: "01.md", Data: []byte(c.text)}}, c.at)
		if len(got) != 1 || got[0].Part != "01.md" || !slices.Equal(got[0].Tokens, c.want) {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}

func TestJoinCiteEscalated(t *testing.T) {
	for _, c := range []struct {
		name, text string
		want       []joinCiteEsc
	}{
		{"names two", "### `F-1` a\tb \r\n- edit: x//y.md z.json\n- disposition: escalated\n", []joinCiteEsc{{"01.md F-1` a b", "x/y.md"}, {"01.md F-1` a b", "z.json"}}},
		{"names none", "### F-1\n- disposition: escalated (why)\n### F-2\n- disposition: repaired\n- edit: a.md\n", []joinCiteEsc{{"01.md F-1", "-"}}},
		{"in a fence", "### F-1\n- disposition: escalated\n~~~\n- edit: a.md\n~~~\n- edit: b.md\n", []joinCiteEsc{{"01.md F-1", "b.md"}}},
		{"repaired", "### F-1\n- disposition: repaired\n- edit: a.md\n", nil},
	} {
		if got := joinCiteEscalated("d/01.md", []byte(c.text)); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}
