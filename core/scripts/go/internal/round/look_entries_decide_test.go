package round

import (
	"reflect"
	"slices"
	"testing"
)

// Must-not 9: a finished seat's or repair's last line, and nothing that only looks like one.
func TestLookMarked(t *testing.T) {
	const seat, repair = "seat-complete: review reviewer 1 findings=2", WaitRepairToken + "3"
	for text, want := range map[string]struct {
		nr     int
		marked bool
	}{
		"a\n" + seat + "\n":          {2, true},
		"a\n" + seat + "\n\n \t\n":   {2, true},
		"a\n" + repair:               {2, true},
		seat + "\nmore\n":            {2, false},
		repair + "\nmore\n":          {2, false},
		"```\n" + repair + "\n":      {2, false},
		"```\n```\n" + repair + "\n": {3, true},
		repair + "\r\n":              {1, false},
		" " + repair + "\n":          {1, false},
		"repair-complete: serial\n":  {1, false},
		"":                           {0, false},
		"\n \n":                      {0, false},
		"x " + seat + "\n":           {1, false},
		"seat-complete\n":            {1, false},
		"\xff" + repair + "\n":       {1, false},
		"a\x00b\n" + repair + "\n":   {2, true},
	} {
		if _, nr, marked := LookMarked([]byte(text)); nr != want.nr || marked != want.marked {
			t.Errorf("%q: line %d %v, want %d %v", text, nr, marked, want.nr, want.marked)
		}
	}
}

// Must-not 9: the record is named by the directory, never by the likeliest neighbour.
func TestLookRecordNames(t *testing.T) {
	for name, want := range map[string][]string{
		"stories-p1":          {"stories-adversarial-p1.md", "stories-p1.md"},
		"stories-p12":         {"stories-adversarial-p12.md", "stories-p12.md"},
		"stories-repair-p1":   {"stories-repair-p1.md"},
		"stories-repair":      {"stories-repair.md"},
		"stories-elicitation": {"stories-elicitation.md"},
		"other":               {"other.md"},
	} {
		if got := LookRecordNames(name); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

func TestLookEntriesOf(t *testing.T) {
	text := "# R\n\n<!-- shard: 1.md -->\n### F-1 MAJOR a\n- disposition: escalated \u2014 x\n- source: `S-3`\n" +
		"artifact_sha_before: 0123456789abcdef\nartifact_sha_before: 1123456789ab\nartifact_sha_after: 2123456789ab\n" +
		"<!-- shard: 2.md -->\n### F-2 MINOR b\n- disposition: repaired\n### F-9 no disposition\ntext\n```\n### F-3 c\n- disposition: repaired\n```\n" +
		"### F-4 d\n- disposition: repaired\n- closes: 1.md F-1 MAJOR a\n### F-6 f\n- disposition: repaired\n- closes: 1.md F-1 MAJOR a\n~~~\n### F-5 e\n- disposition: repaired\n"
	got := LookEntriesOf([]LookFile{{"r.md", []byte(text)}}, true)
	want := LookEntries{Entries: []LookEntry{
		{File: "r.md", Part: "1.md", Heading: "F-1 MAJOR a", Line: 4, Disposition: "escalated", Source: "S-3", ClosedBy: 19},
		{File: "r.md", Part: "2.md", Heading: "F-2 MINOR b", Line: 11, Disposition: "repaired"},
		{File: "r.md", Part: "2.md", Heading: "F-4 d", Line: 19, Disposition: "repaired", Closes: []string{"1.md F-1 MAJOR a"}},
		{File: "r.md", Part: "2.md", Heading: "F-6 f", Line: 22, Disposition: "repaired", Closes: []string{"1.md F-1 MAJOR a"}}},
		Parts:      []LookPart{{Name: "1.md", Before: "0123456789ab", After: "2123456789ab", Befores: 2}, {Name: "2.md"}},
		OpenFences: []LookOpenFence{{File: "r.md", Line: 25}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("\n got %+v\nwant %+v", got, want)
	}
	// A part closes nothing: the join has not taken it yet. Nor does an entry above the one it names.
	if got = LookEntriesOf([]LookFile{{"1.md", []byte(text)}}, false); got.Entries[0].ClosedBy != 0 {
		t.Errorf("a part closed an entry: %+v", got.Entries[0])
	}
	early := "<!-- shard: 1.md -->\n### B\n- disposition: repaired\n- closes: 1.md A\n### A\n- disposition: escalated\n"
	if got = LookEntriesOf([]LookFile{{"r.md", []byte(early)}}, true); len(got.Entries) != 2 || got.Entries[1].ClosedBy != 0 {
		t.Errorf("an entry above closed it: %+v", got.Entries)
	}
	if got = LookEntriesOf([]LookFile{{"1.md", []byte("- disposition: repaired\n")}}, false); len(got.Entries) != 1 || got.Entries[0].Line != 1 || got.Entries[0].Part != "1.md" {
		t.Errorf("an entry above any heading: %+v", got.Entries)
	}
}

func TestLookMergeArgs(t *testing.T) {
	for _, c := range []struct {
		args []string
		want LookMergeAsk
		ok   bool
	}{
		{[]string{"d"}, LookMergeAsk{Dir: "d"}, true},
		{[]string{"--dry-run", "d"}, LookMergeAsk{Dir: "d", DryRun: true}, true},
		{[]string{"--subject", "9", "--elicitation", "d"}, LookMergeAsk{Dir: "d", Elicitation: true}, true},
		{[]string{"--elicitation", "d"}, LookMergeAsk{}, false},
		{[]string{"--nope", "d"}, LookMergeAsk{}, false},
		{nil, LookMergeAsk{}, false},
	} {
		got, ok := LookMergeArgs(c.args)
		if ok != c.ok || ok && got != c.want {
			t.Errorf("%q: %+v %v", c.args, got, ok)
		}
	}
}
