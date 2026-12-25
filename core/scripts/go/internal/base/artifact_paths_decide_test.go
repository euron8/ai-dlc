package base

import (
	"reflect"
	"strings"
	"testing"
)

func TestArtifactBlock(t *testing.T) {
	for _, c := range []struct {
		name, text string
		want       []string
	}{
		{"entries in order", "x\nareas:\n  b\n  a\n", []string{"b", "a"}},
		{"no final newline", "areas:\n  a", []string{"a"}},
		{"header with an inline value", "areas: a\n  b\n", nil},
		{"header indented", " areas:\n  b\n", nil},
		{"three spaces passed over", "areas:\n   a\n  b\n", []string{"b"}},
		{"one space passed over", "areas:\n a\n  b\n", []string{"b"}},
		{"blank line passed over", "areas:\n  a\n\n  b\n", []string{"a", "b"}},
		{"tab ends it", "areas:\n  a\n\tb\n  c\n", []string{"a"}},
		{"column 0 ends it", "areas:\n  a\nother:\n  b\n", []string{"a"}},
		{"empty block", "areas:\nother:\n  b\n", nil},
		{"empty text", "", nil},
	} {
		if got := artifactBlock(c.text, "areas"); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestArtifactScanRootsOf(t *testing.T) {
	const f = "```"
	for _, c := range []struct {
		name, text string
		want       []string
	}{
		{"the block", "p\n" + f + "scan-roots\na\n\nb\n" + f + "\nc\n", []string{"a", "b"}},
		{"another fence", f + "text\na\n" + f + "\n", nil},
		{"a longer word", f + "scan-roots-old\na\n" + f + "\n", nil},
		{"an empty block", f + "scan-roots\n\n" + f + "\na\n", nil},
	} {
		if got := artifactScanRootsOf(c.text); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestArtifactConsumerPath(t *testing.T) {
	for text, want := range map[string]string{
		"a: b\nconsumer_artifact_paths_file: x/y.md\n":                               "x/y.md",
		"consumer_artifact_paths_file:   \"x/y.md\"  \r\n":                           "x/y.md",
		"consumer_artifact_paths_file: one\nconsumer_artifact_paths_file: two\n":     "one",
		"consumer_artifact_paths_file:\n":                                            "",
		"  consumer_artifact_paths_file: indented\n":                                 "",
		"# consumer_artifact_paths_file: x\nconsumer_artifact_paths_file_2: other\n": "",
	} {
		if got := artifactConsumerPath(text); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

func TestParseArtifactArgs(t *testing.T) {
	a, ok := parseArtifactArgs([]string{"--root", "r", "areas", "--grammar", "g"})
	if !ok || a != (artifactArgs{What: "areas", Root: "r", Grammar: "g"}) {
		t.Errorf("got %+v %v", a, ok)
	}
	for _, bad := range [][]string{
		nil, {"--root", "r"}, {"areas", "scan-roots"}, {"areas", "areas"}, {"areas", "--root"},
		{"areas", "--root", ""}, {"areas", "--grammar"}, {"--areas"}, {"areas", "x"},
	} {
		if _, ok := parseArtifactArgs(bad); ok {
			t.Errorf("%q was taken", bad)
		}
	}
}

func TestPickArtifactFile(t *testing.T) {
	absent := ArtifactFile{Path: "a"}
	unread := ArtifactFile{Path: "b", State: ArtifactFileUnread}
	read := ArtifactFile{Path: "c", State: ArtifactFileRead}
	if got := pickArtifactFile([]ArtifactFile{absent, read}); got != read {
		t.Errorf("absent first: got %+v", got)
	}
	if got := pickArtifactFile([]ArtifactFile{unread, read}); got != unread {
		t.Errorf("an unreadable file was passed over: got %+v", got)
	}
	if got := pickArtifactFile([]ArtifactFile{absent, absent}); got != (ArtifactFile{}) {
		t.Errorf("none: got %+v", got)
	}
}

func TestArtifactFileFrom(t *testing.T) {
	for _, c := range []struct {
		absent, failed bool
		data           string
		want           ArtifactFileState
	}{
		{true, false, "", ArtifactFileAbsent},
		{false, true, "part", ArtifactFileUnread},
		{false, false, "caf\xe9", ArtifactFileUnread},
		{false, false, "café", ArtifactFileRead},
		{false, false, "", ArtifactFileRead},
	} {
		if got := artifactFileFrom("p", c.absent, c.failed, []byte(c.data)); got.State != c.want {
			t.Errorf("%+v: got %+v", c, got)
		}
	}
}

func artifactGood() artifactFiles {
	return artifactFiles{
		Contract: ArtifactFile{Path: "contract", State: ArtifactFileRead, Text: "consumer_artifact_paths_file: mine\n"},
		Grammar:  ArtifactFile{Path: "grammar", State: ArtifactFileRead, Text: "```scan-roots\nr\n```\nareas:\n  b\n  a\n"},
		Consumer: ArtifactFile{Path: "mine", State: ArtifactFileRead, Text: "areas:\n  c\n  a\n\nnot-sprint-ids:\n  S93-2\n  adr-s162\n  s93-2\n  plain\n"},
	}
}

// artifactAsk puts one question to the decision that answers it.
func artifactAsk(what string, f artifactFiles) (string, error) {
	var l []string
	var s string
	var err error
	switch what {
	case "scan-roots":
		l, err = decideArtifactScanRoots(f)
	case "areas":
		l, err = decideArtifactAreas(f)
	case "not-sprint-ids":
		l, err = decideArtifactNotSprintIDs(f)
	case "consumer-syntax":
		l, err = decideArtifactConsumerSyntax(f)
	case "grammar-file":
		s, err = decideArtifactGrammarFile(f)
		return s, err
	case "consumer-file":
		s, err = decideArtifactConsumerFile(f)
		return s, err
	}
	return strings.Join(l, " "), err
}

func TestArtifactAnswers(t *testing.T) {
	for what, want := range map[string]string{
		"scan-roots": "r", "areas": "a b c", "not-sprint-ids": "s93-2 adr-s162",
		"grammar-file": "grammar", "consumer-file": "mine",
	} {
		if got, err := artifactAsk(what, artifactGood()); err != nil || got != want {
			t.Errorf("%s: got %q, %v; want %q", what, got, err, want)
		}
	}
}

// Which question refuses for which file, both ways: every question not listed answers.
func TestArtifactRefusals(t *testing.T) {
	all := []string{"scan-roots", "areas", "not-sprint-ids", "consumer-syntax", "grammar-file", "consumer-file"}
	for _, c := range []struct {
		name    string
		change  func(f *artifactFiles)
		refuses string
	}{
		{"nothing wrong", func(f *artifactFiles) {}, ""},
		{"contract unread", func(f *artifactFiles) {
			f.Contract = ArtifactFile{Path: "contract", State: ArtifactFileUnread}
			f.Consumer = ArtifactFile{}
		}, "areas not-sprint-ids consumer-file"},
		{"contract absent", func(f *artifactFiles) { f.Contract, f.Consumer = ArtifactFile{}, ArtifactFile{} }, "consumer-file"},
		{"contract names none", func(f *artifactFiles) { f.Contract.Text, f.Consumer = "x: y\n", ArtifactFile{} }, "consumer-file"},
		{"grammar unread", func(f *artifactFiles) { f.Grammar.State, f.Grammar.Text = ArtifactFileUnread, "" }, "scan-roots areas"},
		{"grammar absent", func(f *artifactFiles) { f.Grammar = ArtifactFile{} }, "scan-roots areas consumer-syntax grammar-file"},
		{"no areas", func(f *artifactFiles) { f.Grammar.Text = "```scan-roots\nr\n```\nareas:\n" }, "areas"},
		{"no scan roots", func(f *artifactFiles) { f.Grammar.Text = "```scan-roots\n```\nareas:\n  a\n" }, "scan-roots"},
		{"consumer unread", func(f *artifactFiles) { f.Consumer.State, f.Consumer.Text = ArtifactFileUnread, "" }, "areas not-sprint-ids"},
		{"consumer absent", func(f *artifactFiles) { f.Consumer = ArtifactFile{Path: "mine"} }, ""},
	} {
		f := artifactGood()
		c.change(&f)
		for _, what := range all {
			got, err := artifactAsk(what, f)
			want := strings.Contains(" "+c.refuses+" ", " "+what+" ")
			if (err != nil) != want {
				t.Errorf("%s: %s: got %q, %v; want a refusal: %v", c.name, what, got, err, want)
			}
		}
	}
}

func TestArtifactConsumerSyntax(t *testing.T) {
	for _, c := range []struct {
		name, text string
		want       []string // what each line must hold, in order
	}{
		{"readable", "areas:\n  a\nnot-sprint-ids:\n  s93-2\n\n", nil},
		{"nothing declared", "# prose\n", nil},
		{"area lines, no block", "area: a\narea: b\n", []string{"2 'area:'"}},
		{"area lines beside a readable block", "area: a\nareas:\n  b\n", nil},
		{"area line with no value", "area:\n", nil},
		{"area line indented", "  area: a\n", nil},
		{"header with a value", "not-sprint-ids: s93-2\n", []string{"'not-sprint-ids: s93-2'"}},
		{"header with a carriage return", "not-sprint-ids:\r\n", []string{`'not-sprint-ids:\r'`}},
		{"tab line", "not-sprint-ids:\n  s93-2\n\ts94-1\n", []string{`'\ts94-1'`}},
		{"three spaces", "not-sprint-ids:\n  s93-2\n   s94-1\n", []string{"'   s94-1'"}},
		{"after the block", "not-sprint-ids:\n  s93-2\nother:\n   s94-1\n", nil},
		{"no entry", "not-sprint-ids:\nother:\n", []string{"no readable entry"}},
		{"entry with no token", "not-sprint-ids:\n  s93-2\n  plain\n", []string{"'plain'"}},
		{"entry with a slash", "not-sprint-ids:\n  a/s93-2\n", []string{"'a/s93-2'"}},
		{"entry with a space", "not-sprint-ids:\n  s93-2 x\n", []string{"'s93-2 x'"}},
	} {
		f := artifactGood()
		f.Consumer.Text = c.text
		got, err := decideArtifactConsumerSyntax(f)
		if err != nil || len(got) != len(c.want) {
			t.Errorf("%s: got %q, %v; want %d line(s)", c.name, got, err, len(c.want))
			continue
		}
		for i := range got {
			if !strings.Contains(got[i], c.want[i]) || !strings.Contains(got[i], "mine") || strings.Contains(got[i], "\n") {
				t.Errorf("%s: line %q does not name %q in the file", c.name, got[i], c.want[i])
			}
		}
	}
	for _, name := range []string{"contract", "mine"} {
		f := artifactGood()
		if name == "contract" {
			f.Contract.State = ArtifactFileUnread
		} else {
			f.Consumer.State = ArtifactFileUnread
		}
		got, err := decideArtifactConsumerSyntax(f)
		if err != nil || len(got) != 1 || !strings.Contains(got[0], name+" could not be read") {
			t.Errorf("%s unread: got %q, %v", name, got, err)
		}
	}
}

func TestSprintTokenRules(t *testing.T) {
	for _, c := range []struct {
		name string
		f    func(string) bool
		yes  []string
		no   []string
	}{
		{"SprintToken", SprintToken,
			[]string{"architecture-adversarial-s288-pass2.md", "s288", "S292-1.md", "sprint-7.md", "x-s7", "x-sprint-7-y"},
			[]string{"architecture-adversarial-pass2.md", "s<N>-carry-over-evaluation.md", "s", "s7x", "class7.md", "xs7.md", "x_s7.md", "Sprint-7.md"}},
		{"SprintTokenPrescribed", SprintTokenPrescribed,
			[]string{"s<N>-carry-over-evaluation.md", "config-integrity-snapshot-s<N>.json", "sN", "x-s*.md", "s288-x.md", "sprint-<N>.md"},
			[]string{"<story-id>-review.md", "s<M>-x.md", "sNx.md", "carry-over-evaluation.md", "configs<N>.json"}},
		{"SprintSlot", SprintSlot,
			[]string{"s294", "s0"},
			[]string{"s<N>", "sN", "s*", "S294", "s294-x", "s", "sprint-294", "retro.md"}},
		{"SprintSlotPrescribed", SprintSlotPrescribed,
			[]string{"s294", "s<N>", "sN", "s*"},
			[]string{"s<M>", "s<N>-x", "S<N>", "sprint-<N>", "retro.md"}},
		{"ConcealsSprint", ConcealsSprint,
			[]string{"<story-id>-review.md", "<id>.md", "<id-list>.md", "x-<N>.md", "<sprint>.md", "sprint-<N>.md"},
			[]string{"<candidate>.md", "<identifier>.md", "<slug>.md", "<M>.md", "<story-index>.md", "story-id.md"}},
		{"ConcealsSprintID", ConcealsSprintID,
			[]string{"<story-id>-review.md", "<id>.md"},
			[]string{"<N>.md", "<sprint>.md", "<candidate>.md", "<identifier>.md"}},
		{"CarriesVar", CarriesVar,
			[]string{"${ID}-review.md", "x-$id.md", "s${N}"},
			[]string{"$1.md", "${1}.md", "cost$.md", "review.md"}},
		{"SprintSlotVar", SprintSlotVar,
			[]string{"s${N}", "s$N", "s${SPRINT_2}"},
			[]string{"s${N}-dev-x", "s$N-dev", "${N}", "S${N}", "s${1}", "s294", "s${N"}},
		{"SprintTokenVar", SprintTokenVar,
			[]string{"s${N}-dev-x", "x-s$N.md", "sprint-${N}.md", "s${N}"},
			[]string{"${N}-dev-x", "xs${N}-dev", "s${N}x", "s294-dev-x"}},
	} {
		for _, s := range c.yes {
			if !c.f(s) {
				t.Errorf("%s(%q) is false", c.name, s)
			}
		}
		for _, s := range c.no {
			if c.f(s) {
				t.Errorf("%s(%q) is true", c.name, s)
			}
		}
	}
}

func TestArtifactMask(t *testing.T) {
	ids := []string{"s93-2", "adr-s162"}
	for _, c := range []struct {
		in    string
		token bool // the masked component still carries a sprint token
		same  bool // nothing was masked
	}{
		{"s93-2-review.md", false, false},
		{"S93-2.md", false, false},
		{"x-s93-2", false, false},
		{"s93-2-and-ADR-s162.md", false, false},
		{"s93-2-s93-2.md", false, false},
		{"s93-2-s288.md", true, false},
		{"s93-21-review.md", true, true},
		{"xs93-2-s7.md", true, true},
		{"s93-2_x-s7.md", true, true},
		{"adr-s1620-x.md", true, true},
		{"s93", true, true},
		{"plain.md", false, true},
		{"", false, true},
		{"\x01a\x01-s93-2.md", false, false},
	} {
		masked, restore := ArtifactMask(ids, c.in)
		if SprintToken(masked) != c.token || (masked == c.in) != c.same {
			t.Errorf("%q: masked %q", c.in, masked)
		}
		if got := restore("<" + masked + ">"); got != "<"+c.in+">" {
			t.Errorf("%q: restored %q", c.in, got)
		}
	}
	// A component that is wholly a sprint token is never hidden, even by an id that spells it.
	for _, slot := range []string{"s7", "S7", "Sprint-7"} {
		if masked, _ := ArtifactMask([]string{"s7", "sprint-7"}, slot); masked != slot {
			t.Errorf("slot %q was masked: %q", slot, masked)
		}
	}
	if masked, _ := ArtifactMask([]string{"s7"}, "s7-x"); masked == "s7-x" {
		t.Error("the same id beside other text was not masked")
	}
	if masked, restore := ArtifactMask(nil, "s93-2.md"); masked != "s93-2.md" || restore(masked) != masked {
		t.Errorf("no ids: %q", masked)
	}
	// What is cut out of the masked component restores too.
	masked, restore := ArtifactMask(ids, "s288-s93-2.md")
	if got := restore(strings.TrimPrefix(masked, "s288-")); got != "s93-2.md" {
		t.Errorf("a part restored to %q", got)
	}
}
