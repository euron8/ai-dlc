package round

import (
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

// Must-not 35, 36: the paths a freeze admits, by mode and place.
func TestMergeFreezeAccepted(t *testing.T) {
	impl, plan, rev := record.OutputName+"/implementation-artifacts/", record.OutputName+"/planning-artifacts/", mergePathReviews
	tests := "test-" + "results/"
	const file, gone = "100644", "000000"
	for _, c := range []struct {
		mode, path, idx string
		want            bool
	}{
		{file, rev + "s3/1-1-code-review.md", "", true},
		{gone, rev + "s3/1-1-code-review.md", "", true},
		{"120000", rev + "s3/1-1-code-review.md", "", false},
		{"160000", rev + "s3/sub", "", false},
		{file, rev + "s31/1-1-code-review.md", "", false},
		{file, rev + "s3/x/conftest.py", "", false},
		{file, rev + "s3/x/pytest.ini", "", false},
		{file, rev + "s3/run." + "sh", "", false},
		{file, rev + "s3/x.toml", "", false},
		{file, rev + "s3/x.cfg", "", false},
		{file, tests + "s3/a/b.txt", "", true},
		{file, tests + "s3-one", "", true},
		{file, tests + "s3-one/b.txt", "", true},
		{file, tests + "s3-", "", false},
		{file, tests + "s3-/b.txt", "", false},
		{file, tests + "s3-one/t.py", "", false},
		{file, tests + "s4/a.txt", "", false},
		{file, impl + "sprint-status.yaml", "", true},
		{file, plan + "sprint-status.yaml", "", true},
		{file, plan + "s3/sprint-status.yaml", "", false},
		{file, "dev-report.md", "", true},
		{file, "x/dev-report.md", "", false},
		{file, impl + "dev-s3-1-1.md", "1-1", true},
		{file, impl + "dev-s3-1-1.md", "1-2", false},
		{file, impl + "dev-s3-.md", "", false},
		{file, impl + "s3/dev-1-1.md", "", true},
		{file, impl + "s3/dev-.md", "", false},
		{file, impl + "s3/dev-a/b.md", "", false},
		{gone, impl + "s3/dev-1-1.md.draft", "", true},
		{file, impl + "s3/dev-1-1.md.draft", "", false},
		{gone, impl + "s3/dev-.md.draft", "", false},
		{file, plan + "s3/prd-repair-p2.md", "", true},
		{file, plan + "s3/-repair-p2.md", "", false},
		{file, plan + "s3/prd-repair-p.md", "", false},
		{file, plan + "s3/prd-repair-p2x.md", "", false},
		{file, plan + "s3/a/prd-repair-p2.md", "", false},
		{file, plan + "carry-over-backlog.md", "", false},
		{file, ".gitignore", "", false},
		{file, "src/a.go", "", false},
	} {
		if got := mergeFreezeAccepted("3", c.mode, c.path, c.idx); got != c.want {
			t.Errorf("%s %s idx %q: %v", c.mode, c.path, c.idx, got)
		}
	}
	reads := map[string]bool{"n.md": true, "x/carry-over-backlog.md": true}
	for _, c := range []struct {
		c    mergeFreezeChange
		want bool
	}{{mergeFreezeChange{file, "n.md"}, true}, {mergeFreezeChange{"120000", "n.md"}, false}, {mergeFreezeChange{file, "m.md"}, false}, {mergeFreezeChange{file, "x/carry-over-backlog.md"}, false}} {
		if got := mergeFreezeReadable(c.c, reads); got != c.want {
			t.Errorf("readable %+v: %v", c.c, got)
		}
	}
	got := mergeFreezeChanges(":100644 100755 aaa bbb M\ta b\n:100644 000000 aaa 000 D\tc")
	if !reflect.DeepEqual(got, []mergeFreezeChange{{"100755", "a b"}, {"000000", "c"}}) {
		t.Errorf("changes %+v", got)
	}
}

// Must-not 35, 36: what QA judged in a story file, and what may move beside it.
func TestMergeFreezeStorySame(t *testing.T) {
	const story = "---\nstatus: dev\ndeferred_acs:\n  - AC2\nowner: x\n---\n# S\nintro\n## Acceptance Criteria\n1. one\n```\n# not a heading\n```\n### Part\n2. two\n## Record\nr\n"
	for _, c := range []struct {
		name, from, to string
		want           bool
	}{
		{"nothing", "", "", true},
		{"the status", "status: dev", "status: done", true},
		{"after the section", "\nr\n", "\nrr\n", true},
		{"before it", "intro", "outro", true},
		{"a criterion", "1. one", "1. won", false},
		{"below a deeper heading", "2. two", "2. too", false},
		{"inside a fence", "# not a heading", "# no", false},
		{"a deferred one", "- AC2", "- AC3", false},
		{"the section's end moved", "## Record", "### Record", false},
	} {
		if got := mergeFreezeStorySame([]byte(story), []byte(strings.Replace(story, c.from, c.to, 1))); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
	for _, c := range []struct {
		name, text string
		want       bool
	}{
		{"no criteria at all", "# S\n", false},
		{"front matter alone", "---\ndeferred_acs: 1\n---\n", false},
		{"an open front matter", "---\n## Acceptance Criteria\n1\n", false},
		{"a bold label", "**Acceptance Criteria:**\n1\n", true},
		{"level seven", "####### Acceptance Criteria\n1\n", false},
		{"a longer heading", "## Acceptance Criteria (old)\n1\n", false},
	} {
		if got := mergeFreezeStorySame([]byte(c.text), []byte(c.text)); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

// Must-not 39: the plan resolution by data alone.
func TestMergeFreezeTop(t *testing.T) {
	mk := func(idx, gate string, pass int) record.MergePlan {
		return record.MergePlan{Path: idx + gate, Index: idx, Gate: gate, Pass: pass}
	}
	plans := []record.MergePlan{mk("1-1", "2", 2), mk("1-1", "2", 10), mk("1-1", "3", 11), mk("1.1", "2", 10), mk("1-2", "2", 12), mk("1-1", "2", 0)}
	if got := mergeFreezeTop(plans, "1-1"); !reflect.DeepEqual(got, []record.MergePlan{plans[1], plans[3]}) {
		t.Errorf("top %+v", got)
	}
	if got := mergeFreezeForms("1-2.3"); !reflect.DeepEqual(got, []string{"1-2.3", "1.2.3", "1-2-3"}) {
		t.Errorf("forms %v", got)
	}
	if got := mergeFreezeForms("DASH"); len(got) != 1 {
		t.Errorf("forms %v", got)
	}
	for _, c := range []struct {
		story                string
		ahead, behind, wants bool
	}{{"1-1", true, false, true}, {"1.1", false, true, false}, {"1.1", false, false, true}, {"1-1", false, false, false}} {
		if got := mergeFreezeTieWins(plans[3], c.story, c.ahead, c.behind); got != c.wants {
			t.Errorf("tie %+v: %v", c, got)
		}
	}
}

// Must-not 35, 36: a story file is read as bytes.
func TestMergeFreezeStoryBytes(t *testing.T) {
	const story = "# S\n## Acceptance Criteria\n1\n## Record\nr\n"
	for _, c := range []struct {
		name, pin, head string
		want            bool
	}{
		{"before the criteria", "\xff\n" + story, "\xff\n" + story, true},
		{"before them in the later version alone", story, "\xff\n" + story, true},
		{"after them", story + "\xff\n", story + "\xff\n", true},
		{"after them, and a criterion changed", story + "\xff\n", strings.Replace(story, "\n1\n", "\n2\n", 1) + "\xff\n", false},
		{"a criterion after it changed", story + "\xff\n## Acceptance Criteria\n1\n", story + "\xff\n## Acceptance Criteria\n2\n", false},
		{"text beyond ASCII", "\u00e9\n" + story, "\u00e8\n" + story, true},
	} {
		if got := mergeFreezeStorySame([]byte(c.pin), []byte(c.head)); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}
