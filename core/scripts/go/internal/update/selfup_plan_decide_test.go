package update

import (
	"strings"
	"testing"
)

func TestSelfupPlanMake(t *testing.T) {
	goFile := selfupGoDir + "x.go"
	machinery := []string{"core/m", goFile}
	for bucket, want := range map[string]string{
		ClassifyUpstreamOnly: "write", ClassifyUpstreamAdd: "write",
		ClassifyBothChanged: "carry", ClassifyBothAdded: "carry", ClassifyConsumerDeleted: "carry",
		ClassifyUpstreamDeletedMine: "carry", ClassifyOrphanedMine: "carry", ClassifyOrphanedUnknown: "carry",
		ClassifyRelocateMoveMine: "carry", ClassifyRelocateMove: "carry", ClassifyOrphanedRelocated: "carry",
		ClassifyUpstreamAddTokens: "carry",
		ClassifyAtTheirs:          "", ClassifyAlreadyPresent: "", ClassifyUpstreamDeleted: "", ClassifyUpstreamDeletedNoop: "",
		ClassifyPreRelocationNoop: "", ClassifyDistOnly: "", ClassifyConsumerMissing: "",
	} {
		// A file that is no machinery, and a file of the Go tree, are never planned, whatever their bucket.
		p, err := selfupPlanMake([]ClassifyFile{{Core: "core/m", Bucket: bucket}, {Core: "core/other", Bucket: bucket}, {Core: goFile, Bucket: bucket}}, machinery)
		got := strings.Repeat("write", len(p.Write)) + strings.Repeat("carry", len(p.Carried))
		if err != nil || got != want {
			t.Errorf("%s: %q, %v, want %q", bucket, got, err, want)
		}
	}
	if _, err := selfupPlanMake([]ClassifyFile{{Core: "core/m"}}, machinery); err == nil {
		t.Error("a row with no bucket was passed over")
	}
}

func TestSelfupHookWhy(t *testing.T) {
	for out, want := range map[string]string{
		"── one\n   ok\n── two\n   FAIL a\n── three\n   FAIL b\nend\n": "two; three",
		"some\nlast\tword\r\n\n \n": "last word ",
		"":                          "<no output>",
		"\n\n":                      "<no output>",
	} {
		if got := selfupHookWhy([]byte(out)); got != want {
			t.Errorf("%q: %q, want %q", out, got, want)
		}
	}
}

func TestSelfupProbeText(t *testing.T) {
	got := string(selfupProbeText("h", "the\tcommand", []byte(strings.Repeat("x\n", 70)+"end\n")))
	if strings.Count(got, "\n# probe: x") != 59 || !strings.HasSuffix(got, "# probe: end\n") || !strings.Contains(got, "(h)\n# probe: the command\n") {
		t.Errorf("%s", got)
	}
	// A pre-push file that says nothing leaves the probe line alone, and a probe that ends its line leaves no blank.
	if got := string(selfupProbeText("h", "the command\n", nil)); !strings.HasSuffix(got, "(h)\n# probe: the command\n") {
		t.Errorf("%q", got)
	}
}

// The next release's program reads a note this one wrote, so the text is held here letter by letter.
func TestSelfupNoteStaysReadable(t *testing.T) {
	commit := strings.Repeat("a", 40)
	text := "ai-dlc-self-update 1\nmain\nai-dlc-update/self-update-1.2.0-20300102T030405Z\n" + commit + "\nreports/gate.md\npush again\nmake whole\nnone\n"
	want := selfupNote{"main", "ai-dlc-update/self-update-1.2.0-20300102T030405Z", commit, "reports/gate.md", "push again", "make whole", "none"}
	if got, err := selfupNoteParse([]byte(text)); err != nil || got != want {
		t.Errorf("%+v, %v", got, err)
	}
	if got, err := selfupNoteText(want); err != nil || string(got) != text {
		t.Errorf("%q, %v", got, err)
	}
}
