package round

import (
	"reflect"
	"slices"
	"testing"
)

func TestJoinPartLaneFiled(t *testing.T) {
	for path, want := range map[string]bool{
		"a/stories-serial-repair-p1/lane-1.md":                 true,
		"a/stories-serial-repair-p12/lane-10.md":               true,
		"stories-serial-repair-p1/lane-3.md":                   true,
		"a/x-serial-repair-p1-serial-repair-p2/lane-1.md":      true,
		"a/stories-serial-repair-p1/lane-0.md":                 false,
		"a/stories-serial-repair-p1/lane-01.md":                false,
		"a/stories-serial-repair-p1/lane-1a.md":                false,
		"a/stories-serial-repair-p1/lane-.md":                  false,
		"a/stories-serial-repair-p1/lane-1.txt":                false,
		"a/stories-serial-repair-p1/Lane-1.md":                 false,
		"a/stories-serial-repair-p1/1.md":                      false,
		"a/stories-serial-repair-p1/sub/lane-1.md":             false,
		"a/-serial-repair-p1/lane-1.md":                        false,
		"a/stories-serial-repair-p/lane-1.md":                  false,
		"a/stories-serial-repair-p1x/lane-1.md":                false,
		"a/stories-serial-repair-p1-serial-repair-p/lane-1.md": false,
		"a/stories-repair-p1/lane-1.md":                        false,
		"a/stories-SERIAL-repair-p1/lane-1.md":                 false,
		"lane-1.md":                                            false,
		"a/stories-serial-repair-p\xd9\xa1/lane-1.md":          false, // a digit that is not 0-9
		"a/stories-serial-repair-p1/lane-\xd9\xa1.md":          false,
	} {
		if got := joinPartLaneFiled(path); got != want {
			t.Errorf("%q: got %v, want %v", path, got, want)
		}
	}
}

func TestJoinPartFields(t *testing.T) {
	has := func(want ...string) func(string, []byte) bool {
		return func(label string, _ []byte) bool {
			for _, w := range want {
				if w == label {
					return true
				}
			}
			return false
		}
	}
	const lane = "s/planning-artifacts/s7/shards/stories-serial-repair-p1/lane-1.md"
	const part = "s/planning-artifacts/s7/shards/stories-repair-p1/1.md"
	prose := []byte("# Lane 1\n\nNothing in this lane needed a change.\n")
	entry := []byte("# Lane 1\n\n- fixed the heading\n")
	text := func(l string) string {
		return "P.md has no '" + l + ":' field as arm H reads it; the joined record would read structured on another part's labels"
	}
	all := []string{text("disposition"), text("edit"), text("derivation")}
	cases := []struct {
		name  string
		filed string
		data  []byte
		has   func(string, []byte) bool
		want  []string
	}{
		{"an entry-less lane part with none of the three", lane, prose, has(), nil},
		{"the same bytes filed as a round-one part", part, prose, has(), all},
		{"a lane part holding a list item", lane, entry, has(), all},
		{"a lane part with one label of three is judged for the other two", lane, prose, has("edit"), []string{text("disposition"), text("derivation")}},
		{"only the middle label missing", part, prose, has("disposition", "derivation"), []string{text("edit")}},
		{"all three carried", part, prose, has("disposition", "edit", "derivation"), nil},
	}
	for _, c := range cases {
		got := joinPartFields("P.md", c.filed, c.data, true, c.has)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
	// The check fields follow the three labels, under the caller's deferral.
	withEntry := []byte("### F-1\n- disposition: repaired\n- edit: a.md\n- derivation: none\n")
	got := joinPartFields("P.md", part, withEntry, true, has("disposition", "edit", "derivation"))
	want := JoinChecksField(withEntry, false, true).Refusals("P.md")
	if len(want) == 0 {
		t.Fatal("the seeded entry carries no advisor or derivations line and must be refused for it")
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("check fields: got %q, want %q", got, want)
	}

	// A fence that nothing closes is refused first, with the line that opened it, a lane part with no entry too.
	open := func(line string) []string {
		return []string{"P.md: line " + line + " opens a code fence that nothing closes, so every line below it is read as quoted text; close the fence"}
	}
	quoted := "- derivation:\n\n```derived\n$ cmd\nout\n```\n\n- claim now asserted: x\n"
	all3 := has("disposition", "edit", "derivation")
	for _, c := range []struct {
		name, filed, data string
		has               func(string, []byte) bool
		fence             []string
	}{
		{"an open fence", part, "# Part\n\n```\ntext\n", all3, open("3")},
		{"the same fence closed", part, "# Part\n\n```\ntext\n```\n", all3, nil},
		{"a lane part with no entry and an open fence", lane, "# Lane 1\n\n```\nNothing in this lane needed a change.\n", has(), open("3")},
		{"a record block quoted whole", part, "```\n" + quoted + "```\n", all3, open("10")},
		{"the record block standing alone", part, quoted, all3, nil},
	} {
		got := joinPartFields("P.md", c.filed, []byte(c.data), true, c.has)
		want := append(slices.Clone(c.fence), JoinChecksField([]byte(c.data), false, true).Refusals("P.md")...)
		if !slices.Equal(got, want) {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, want)
		}
	}
}

func TestJoinPartFieldsWithTheConvergenceReading(t *testing.T) {
	const part = "s/planning-artifacts/s7/shards/stories-repair-p1/1.md"
	full := []byte("### F-1\n- disposition: repaired\n- edit: a.md\n- derivation: none\n- advisor: none\n- derivations: none\n")
	for _, r := range joinPartFields("1.md", part, full, true, ConvRepairField) {
		if joinHasPrefix(r, "1.md has no '") {
			t.Errorf("a part carrying all three labels is refused for one: %q", r)
		}
	}
	for _, drop := range joinPartLabels {
		var kept []byte
		for _, l := range joinLines(full) {
			if !joinHasPrefix(l, "- "+drop+":") {
				kept = append(kept, l+"\n"...)
			}
		}
		got := joinPartFields("1.md", part, kept, true, ConvRepairField)
		found := false
		for _, r := range got {
			if joinHasPrefix(r, "1.md has no '"+drop+":' field") {
				found = true
			}
		}
		if !found {
			t.Errorf("without its %s line the part is not refused for it: %q", drop, got)
		}
	}
}

func TestJoinPartPlaceOf(t *testing.T) {
	in := func(state, sprint, dir, artifact string, party bool) joinPartPlace {
		return joinPartPlace{InTree: true, State: state, Sprint: sprint, Dir: dir, Artifact: artifact, Party: party}
	}
	const pa = "/planning-artifacts/"
	cases := []struct {
		path string
		want joinPartPlace
	}{
		{"/r/out" + pa + "s7/shards/stories-repair-p2/1.md", in("/r/out", "7", "stories-repair-p2", "stories", false)},
		{"out" + pa + "s07/shards/stories-repair-p2/1.md", in("out", "07", "stories-repair-p2", "stories", false)},
		{"planning-artifacts/s7/shards/stories-repair-p2/1.md", in(".", "7", "stories-repair-p2", "stories", false)},
		{"/r/out" + pa + "s7/shards/a-repair-p1-repair-p2/1.md", in("/r/out", "7", "a-repair-p1-repair-p2", "a-repair-p1", false)},
		{"/r/out" + pa + "s7/shards/notes/1.md", in("/r/out", "7", "notes", "", false)},
		{"/r/out" + pa + "s7/shards/stories-repair-px/1.md", in("/r/out", "7", "stories-repair-px", "", false)},
		{"/r/out" + pa + "7/shards/stories-repair-p2/1.md", joinPartPlace{}},
		{"/r/out" + pa + "s/shards/stories-repair-p2/1.md", joinPartPlace{}},
		{"/r/out" + pa + "s7a/shards/stories-repair-p2/1.md", joinPartPlace{}},
		{"/r/out" + pa + "s7/parts/stories-repair-p2/1.md", joinPartPlace{}},
		{"/r/out/planning/s7/shards/stories-repair-p2/1.md", joinPartPlace{}},
		{"/r/out" + pa + "s7/shards/1.md", joinPartPlace{}},
		{"1.md", joinPartPlace{}},
	}
	for _, c := range cases {
		if got := joinPartPlaceOf(c.path); got != c.want {
			t.Errorf("%q:\n got %+v\nwant %+v", c.path, got, c.want)
		}
	}
}

func TestJoinPartUnwritten(t *testing.T) {
	written := []string{"out/planning-artifacts/s7/stories/a.md", "b.md", ""}
	cases := []struct {
		name  string
		cited []string
		want  []string
	}{
		{"equal", []string{"b.md"}, nil},
		{"the token is the path's ending after a slash", []string{"stories/a.md", "a.md"}, nil},
		{"the path is the token's ending after a slash", []string{"/abs/b.md"}, nil},
		{"an ending with no slash before it", []string{"ories/a.md", "xb.md"}, []string{"ories/a.md", "xb.md"}},
		{"no such file, named once", []string{"c.md", "c.md"}, []string{"c.md"}},
		{"an empty written path answers to nothing", []string{"dir/"}, []string{"dir/"}},
	}
	for _, c := range cases {
		if got := joinPartUnwritten(written, c.cited); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
