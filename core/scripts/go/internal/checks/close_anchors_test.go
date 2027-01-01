package checks

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const closeAnchorsTestSchema = `{
  "region_label": "audit-anchors-header",
  "fields": {
    "sprint": {"required": true, "pattern": "^[0-9]+$"},
    "sha": {"required": true, "pattern": "^\\S+$"},
    "closed_at": {},
    "close_reason": {"enum": ["reset", "abandoned"]}
  },
  "backfill_commit": {
    "subject_pattern": "^chore\\(s[0-9]+\\): backfill audit-anchor SHA after retro PR #[0-9]+ merge$",
    "subject_example": "chore(s9): backfill audit-anchor SHA after retro PR #8 merge",
    "paths": ["out/anchors.md"]
  },
  "header_lines": ["# Audit Anchors", "", "Entries follow."]
}`

func closeAnchorsTestParsed(t *testing.T) record.CloseAnchorsSchema {
	t.Helper()
	s, err := record.CloseAnchorsParseSchema([]byte(closeAnchorsTestSchema))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// closeAnchorsTestWorld is a World whose tree holds the test schema.
func closeAnchorsTestWorld(t *testing.T, opts ...basetest.Option) (base.World, *basetest.Control) {
	t.Helper()
	w, c := basetest.World(t, opts...)
	closeAnchorsTestPutSchema(t, w)
	return w, c
}

// closeAnchorsTestWorldToChange is closeAnchorsTestWorld for a test that then changes the repository with git itself.
func closeAnchorsTestWorldToChange(t *testing.T, why basetest.WhyChange, opts ...basetest.Option) (base.World, *basetest.Control) {
	t.Helper()
	w, c := basetest.WorldToChange(t, why, opts...)
	closeAnchorsTestPutSchema(t, w)
	return w, c
}

func closeAnchorsTestPutSchema(t *testing.T, w base.World) {
	t.Helper()
	p, err := record.CloseAnchorsSchemaPath(w)
	if err != nil {
		t.Fatal(err)
	}
	closeTestPut(t, p, closeAnchorsTestSchema)
}

// closeAnchorsTestCommits is a World whose tree holds the test schema, committed, with a second commit after that one
// and a branch at the first whose name begins like a placeholder. It answers both commits.
func closeAnchorsTestCommits(t *testing.T, opts ...basetest.Option) (w base.World, first, second string) {
	t.Helper()
	w, _ = basetest.World(t, opts...)
	made := closeSeeded(t, w, "anchors", nil, func(w base.World, _ []string) []string {
		closeAnchorsTestPutSchema(t, w)
		first := closeTestCommit(t, w, "one", "f.txt", "1")
		second := closeTestCommit(t, w, "two", "f.txt", "2")
		closeTestGit(t, w, "branch", "pending-work", first)
		return []string{first, second}
	})
	return w, made[0], made[1]
}

func closeTestPut(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func closeTestRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// closeTestGit runs git in the World's root and returns what it printed, trimmed of its last newline.
func closeTestGit(t *testing.T, w base.World, args ...string) string {
	t.Helper()
	out := closeGit(w, w.Root, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
	if out.Err != nil || out.Exit != 0 {
		t.Fatalf("git %v: exit %d %v: %s", args, out.Exit, out.Err, out.Stderr)
	}
	return strings.TrimRight(string(out.Stdout), "\n")
}

// closeTestCommit writes the files (path under the root, text), commits them all and returns the commit id.
func closeTestCommit(t *testing.T, w base.World, subject string, files ...string) string {
	t.Helper()
	for i := 0; i+1 < len(files); i += 2 {
		closeTestPut(t, filepath.Join(w.Root, files[i]), files[i+1])
	}
	closeTestGit(t, w, "add", "-A")
	closeTestGit(t, w, "commit", "-q", "--allow-empty", "-m", subject)
	return closeHead(t, w.Root)
}

func closeAnchorsTestEntries(text string) []record.CloseAnchorsEntry {
	return record.CloseAnchorsParse(text, "audit-anchors-header").Entries
}

func TestCloseAnchorsRegionProblem(t *testing.T) {
	s := closeAnchorsTestParsed(t)
	now, before := record.CloseAnchorsRender(s.Label), record.CloseAnchorsRenderBefore(s)
	unphased := record.CloseAnchorsRenderUnphased(s.Label)
	body := "- sprint: 1\n  sha: abc\n"
	for name, c := range map[string]struct {
		text string
		bad  bool
		line int
	}{
		"this module's render":                      {now + body, false, 0},
		"this module's render before phased":        {unphased + body, false, 0},
		"that render, one byte changed":             {strings.Replace(unphased, "# Audit Anchors", "# Audit anchors", 1) + body, true, 1},
		"a render with another set of reasons":      {strings.Replace(now, "|phased", "|paused", 1) + body, true, 1},
		"the earlier render":                        {before + body, false, 0},
		"after a first line":                        {"\n" + now + body, false, 0},
		"no region":                                 {body, true, 0},
		"one byte changed":                          {strings.Replace(now, "# Audit Anchors", "# Audit anchors", 1) + body, true, 1},
		"earlier, a line added":                     {"x\n" + strings.Replace(before, "Entries follow.", "Entries follow.\nAnd more.", 1) + body, true, 2},
		"earlier header under this module's marker": {strings.Replace(before, strings.SplitN(before, "\n", 2)[0], strings.SplitN(now, "\n", 2)[0], 1) + body, true, 1},
		"a blank line dropped":                      {strings.Replace(now, "\n\n", "\n", 1) + body, true, 1},
		"this render, then the earlier whole":       {now + before + body, false, 0},
		"this render, then the earlier edited":      {now + strings.Replace(before, "Entries follow.", "Entries follow.\n- sprint: 7", 1) + body, true, 1 + strings.Count(now, "\n")},
		"text after the earlier opening line":       {strings.Replace(before, "\n", " x\n", 1) + body, true, 1},
		"this render, the earlier never closed":     {now + strings.SplitN(before, "\n", 2)[0] + "\n" + body, true, 0}} {
		p, bad := closeAnchorsRegionProblem(record.CloseAnchorsParse(c.text, s.Label), s)
		if bad && !strings.Contains(p.Text, "scripts/ai-dlc/go/ai-dlc check audit-render") {
			t.Errorf("%s: the problem does not name the command: %q", name, p.Text)
		}
		if bad != c.bad || p.Line != c.line || bad == (p.Text == "") {
			t.Errorf("%s: %v %+v", name, bad, p)
		}
	}
}

func TestCloseAnchorsEntryProblems(t *testing.T) {
	s := closeAnchorsTestParsed(t)
	patterns, err := closeAnchorsPatterns(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, text string
		want       []string // a piece of each problem's text, in order
	}{
		{"whole", "- sprint: 1\n  sha: abc\n- sprint: 2\n  sha: PENDING\n  closed_at: any text at all\n  close_reason: reset\n", nil},
		{"no entries", "# only prose\n", []string{"no entry"}},
		{"no sha", "- sprint: 1\n", []string{`sprint=1: required field "sha"`}},
		{"empty sha", "- sprint: 1\n  sha:\n", []string{`required field "sha"`}},
		{"no sprint", "- sha: abc\n", []string{`sprint=#0: required field "sprint"`}},
		{"sprint not a number", "- sprint: 1a\n  sha: abc\n", []string{`field "sprint" is "1a"`}},
		{"sprint in other digits", "- sprint: \uff11\n  sha: abc\n", []string{`field "sprint"`}},
		{"sprint with a sign", "- sprint: +1\n  sha: abc\n", []string{`field "sprint"`}},
		{"sha with a space", "- sprint: 1\n  sha: abc def\n", []string{`field "sha"`}},
		{"sha with a no-break space", "- sprint: 1\n  sha: abc\u00a0def\n", []string{`field "sha"`}},
		{"sha with a comment", "- sprint: 1\n  sha: abc # merged\n", nil},
		{"unknown reason", "- sprint: 1\n  sha: abc\n  close_reason: paused\n", []string{`"close_reason" is "paused", not one of reset, abandoned`}},
		{"reason in capitals", "- sprint: 1\n  sha: abc\n  close_reason: Reset\n", []string{`"close_reason"`}},
		{"empty reason", "- sprint: 1\n  sha: abc\n  close_reason:\n", nil},
		{"undeclared field", "- sprint: 1\n  sha: abc\n  other: x\n", nil},
		{"two bad entries", "- sprint: x\n  sha: abc\n- sprint: 2\n", []string{`sprint=x: field "sprint"`, `sprint=2: required field "sha"`}},
		{"schema order", "- sha: a b\n  sprint: z\n", []string{`field "sprint"`, `field "sha"`}},
	} {
		got := closeAnchorsEntryProblems(closeAnchorsTestEntries(c.text), s, patterns)
		if len(got) != len(c.want) {
			t.Errorf("%s: %+v", c.name, got)
			continue
		}
		for i := range got {
			if !strings.Contains(got[i].Text, c.want[i]) {
				t.Errorf("%s: problem %d is %q, want %q in it", c.name, i, got[i].Text, c.want[i])
			}
		}
	}
	if got := closeAnchorsEntryProblems(closeAnchorsTestEntries("x\n- sprint: 1\n- sprint: 2\n  sha: ok\n- sha: z\n"), s, patterns); len(got) != 2 || got[0].Line != 2 || got[1].Line != 5 {
		t.Errorf("lines: %+v", got)
	}
}

func TestCloseAnchorsHasPending(t *testing.T) {
	for s, want := range map[string]bool{
		"PENDING": true, "pending": true, "Pending-merge": true, "xPeNdInGx": true, "pend\u0131ng": true,
		"PENDIN": false, "PEND ING": false, "abc123": false, "\uff30ENDING": false, "p\u00e9nding": false, "PENDİNG": false, "": false,
	} {
		if got := closeAnchorsHasPending(s); got != want {
			t.Errorf("%q: %v", s, got)
		}
	}
}

func TestCloseAnchorsInt(t *testing.T) {
	for _, c := range []struct {
		s  string
		n  int
		ok bool
	}{
		{"7", 7, true}, {"007", 7, true}, {"+7", 7, true}, {"-7", -7, true}, {"1_0", 10, true}, {"0", 0, true},
		{"", 0, false}, {"+", 0, false}, {"_1", 0, false}, {"1_", 0, false}, {"1__0", 0, false}, {"1 0", 0, false},
		{"7a", 0, false}, {"\uff17", 0, false}, {"7.0", 0, false}, {"99999999999999999999999", 0, false}, {"--7", 0, false},
	} {
		if n, ok := closeAnchorsInt(c.s); n != c.n || ok != c.ok {
			t.Errorf("%q: %d %v", c.s, n, ok)
		}
	}
}

func TestCloseAnchorsPriorDecide(t *testing.T) {
	for _, c := range []struct {
		name, text string
		current    int
		raw, fail  string
		reason     string
		notes      int
	}{
		{"resolves", "- sprint: 4\n  sha: abc\n- sprint: 5\n  sha: def\n", 5, "abc", "", "", 0},
		{"no entries", "prose\n", 5, "", "holds no entry", "", 0},
		{"no prior", "- sprint: 3\n  sha: abc\n- sha: x\n", 5, "", "no entry for sprint 4 among the 2 read (last sprints seen: 3, ?)", "", 0},
		{"the current sprint's own entry is not the prior", "- sprint: 5\n  sha: abc\n", 5, "", "no entry for sprint 4", "", 0},
		{"a leading zero is another text", "- sprint: 04\n  sha: abc\n", 5, "", "no entry for sprint 4", "", 0},
		{"no sha", "- sprint: 4\n", 5, "", "has no sha", "", 0},
		{"placeholder", "- sprint: 4\n  sha: PENDING\n", 5, "PENDING", "placeholder", "", 0},
		{"placeholder in small letters", "- sprint: 4\n  sha: pending-merge\n", 5, "pending-merge", "placeholder", "", 0},
		{"near a placeholder", "- sprint: 4\n  sha: pendin9\n", 5, "pendin9", "", "", 0},
		{"hyphen first", "- sprint: 4\n  sha: --all\n", 5, "--all", "opens with a hyphen", "", 0},
		{"two entries, the last wins", "- sprint: 4\n  sha: old\n- sprint: 4\n  sha: new\n", 5, "new", "", "", 1},
		{"two entries, the last is pending", "- sprint: 4\n  sha: old\n- sprint: 4\n  sha: PENDING\n", 5, "PENDING", "placeholder", "", 1},
		{"close record", "- sprint: 4\n  sha: abc\n  close_reason: reset\n", 5, "abc", "", "reset", 0},
		{"sprint one looks for sprint zero", "- sprint: 0\n  sha: root\n", 1, "root", "", "", 0},
	} {
		d := closeAnchorsPriorDecide(closeAnchorsTestEntries(c.text), c.current)
		if d.Raw != c.raw || (c.fail == "") != (d.Fail == "") || !strings.Contains(d.Fail, c.fail) || d.CloseReason != c.reason || len(d.Notes) != c.notes {
			t.Errorf("%s: %+v", c.name, d)
		}
	}
}

func TestCloseAnchorsGaps(t *testing.T) {
	list := func(ns ...int) string {
		var b strings.Builder
		for _, n := range ns {
			b.WriteString("- sprint: " + strconv.Itoa(n) + "\n  sha: s\n")
		}
		return b.String()
	}
	for _, c := range []struct {
		name       string
		text       string
		prior      int
		archiveMax int
		hasArchive bool
		floor      int
		count      int
		shown      []int
	}{
		{"contiguous", list(3, 4, 5), 5, 0, false, 3, 0, nil},
		{"one hole", list(3, 5), 5, 0, false, 3, 1, []int{4}},
		{"out of order is no hole", list(5, 3, 4), 5, 0, false, 3, 0, nil},
		{"only the prior", list(5), 5, 0, false, 5, 0, nil},
		{"entries above the prior do not count", list(5, 6, 9), 5, 0, false, 5, 0, nil},
		{"archive seam whole", list(4, 5), 5, 3, true, 4, 0, nil},
		{"archive seam with a hole", list(4, 5), 5, 1, true, 2, 2, []int{2, 3}},
		{"archive above the live floor changes nothing", list(2, 4, 5), 5, 3, true, 2, 1, []int{3}},
		{"no archive, same file", list(4, 5), 5, 1, false, 4, 0, nil},
		{"the largest archive number changes nothing", list(2, 4, 5), 5, math.MaxInt, true, 2, 1, []int{3}},
		{"a floor too far to count from is still a hole", list(-math.MaxInt, 1-math.MaxInt, 5), 5, 0, false, -math.MaxInt, math.MaxInt, []int{2 - math.MaxInt, 3 - math.MaxInt, 4 - math.MaxInt, 5 - math.MaxInt, 6 - math.MaxInt, 7 - math.MaxInt, 8 - math.MaxInt, 9 - math.MaxInt, 10 - math.MaxInt, 11 - math.MaxInt, 12 - math.MaxInt, 13 - math.MaxInt}},
		{"more than twelve", list(1, 20), 20, 0, false, 1, 18, []int{2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13}},
		{"a value that is no number is not present", "- sprint: 3\n- sprint: four\n- sprint: 5\n", 5, 0, false, 3, 1, []int{4}},
		{"a far floor is counted, not walked", list(-2000000000, 5), 5, 0, false, -2000000000, 2000000004, []int{-1999999999, -1999999998, -1999999997, -1999999996, -1999999995, -1999999994, -1999999993, -1999999992, -1999999991, -1999999990, -1999999989, -1999999988}},
	} {
		floor, count, shown := closeAnchorsGaps(closeAnchorsTestEntries(c.text), c.prior, c.archiveMax, c.hasArchive)
		if floor != c.floor || count != c.count || !reflect.DeepEqual(shown, c.shown) {
			t.Errorf("%s: floor %d count %d shown %v", c.name, floor, count, shown)
		}
	}
}

func TestCloseAnchorsCloseDecide(t *testing.T) {
	s := closeAnchorsTestParsed(t)
	bare := s
	bare.Fields = bare.Fields[:3]
	for _, c := range []struct {
		name        string
		schema      record.CloseAnchorsSchema
		reason, sha string
		fail        string
	}{
		{"reset", s, "reset", "abc", ""},
		{"abandoned", s, "abandoned", "HEAD~1", ""},
		{"outside the set", s, "paused", "abc", "not one of"},
		{"another letter case", s, "RESET", "abc", "not one of"},
		{"with a space", s, "reset ", "abc", "not one of"},
		{"no closed set", bare, "reset", "abc", "no closed set"},
		{"hyphen first", s, "reset", "-abc", "hyphen"},
	} {
		if got := closeAnchorsCloseBefore(c.schema, c.reason, c.sha); (c.fail == "") != (got == "") || !strings.Contains(got, c.fail) {
			t.Errorf("%s: %q", c.name, got)
		}
	}
	full := strings.Repeat("a1", 20)
	entries := closeAnchorsTestEntries("- sprint: 6\n  sha: x\n- sprint: 007\n  sha: y\n- sprint: n8\n")
	for _, c := range []struct {
		name, sprint, sha string
		gitOK             bool
		resolved          string
		fail              string
	}{
		{"new sprint", "9", "abc", true, full, ""},
		{"sha256 id", "9", "abc", true, strings.Repeat("0f", 32), ""},
		{"git said no", "9", "abc", false, "", "does not resolve"},
		{"git printed nothing", "9", "abc", true, "", "does not resolve"},
		{"git printed a short id", "9", "abc", true, full[:12], "does not resolve"},
		{"git printed two ids", "9", "abc", true, full + "\n" + full, "does not resolve"},
		{"a ref named like the placeholder", "9", "pending-fix", true, full, "placeholder"},
		{"sprint has an entry", "6", "abc", true, full, "already has an entry (line 1)"},
		{"same number, other digits", "7", "abc", true, full, "already has an entry (line 3)"},
		{"same number, more zeros", "06", "abc", true, full, "already has an entry"},
		{"a neighbouring number", "60", "abc", true, full, ""},
		{"an entry that is no number", "8", "abc", true, full, ""},
	} {
		if got := closeAnchorsCloseAfter(entries, c.sprint, c.sha, c.gitOK, c.resolved); (c.fail == "") != (got == "") || !strings.Contains(got, c.fail) {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}

func TestCloseAnchorsRefs(t *testing.T) {
	a, b, z := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("0", 40)
	in := strings.Join([]string{
		"refs/heads/main " + a + " refs/heads/main " + b,
		"",
		"refs/heads/x " + a + " refs/heads/other " + b,
		"refs/heads/main\t" + z + "\u00a0refs/heads/main " + b,
		"refs/heads/main " + a + " refs/heads/main " + z,
		"refs/heads/main " + a + " refs/heads/main",
		"refs/heads/main " + a + " refs/heads/main " + b[:39],
		"refs/heads/main " + closeTestUpperHex(a) + " refs/heads/main " + b,
		"refs/heads/main " + a + " refs/heads/mainx " + b,
		"refs/heads/main " + a + " refs/heads/Main " + b,
		"   \u3000",
		"HEAD@{1 day ago} " + a + " refs/heads/main " + b,
		b + " refs/heads/main " + a,
		"refs/heads/main " + b,
	}, "\n")
	lines, refs := closeAnchorsRefs(in, "main")
	want := []closeAnchorsRef{{"range", a, b}, {"delete", z, b}, {"create", a, z}, {"malformed", a, b[:39]}, {"malformed", closeTestUpperHex(a), b}, {"range", a, b}, {"range", b, a}}
	if lines != 12 || !reflect.DeepEqual(refs, want) {
		t.Errorf("%d lines, refs %+v", lines, refs)
	}
	if lines, refs := closeAnchorsRefs("\n \n", "main"); lines != 0 || refs != nil {
		t.Errorf("blank input: %d %v", lines, refs)
	}
	if _, refs := closeAnchorsRefs(in, "trunk"); refs != nil {
		t.Errorf("another trunk: %v", refs)
	}
}

func TestCloseAnchorsBackfill(t *testing.T) {
	allowed := []string{"out/anchors.md"}
	for _, c := range []struct {
		name    string
		claims  bool
		paths   []string
		kind    string
		outside []string
	}{
		{"the licensed commit", true, []string{"out/anchors.md"}, "", nil},
		{"an ordinary commit", false, []string{"src/a.go", "out/anchors.md"}, "", nil},
		{"an ordinary commit elsewhere", false, []string{"src/a.go"}, "", nil},
		{"claims and carries more", true, []string{"out/anchors.md", "src/b.go", "src/a.go"}, "claims", []string{"src/a.go", "src/b.go"}},
		{"claims and touches another file only", true, []string{"src/a.go"}, "claims", []string{"src/a.go"}},
		{"claims and changes nothing", true, nil, "claims", nil},
		{"the file alone, another subject", false, []string{"out/anchors.md"}, "unlicensed", nil},
		{"a path that differs by letter case", true, []string{"out/Anchors.md"}, "claims", []string{"out/Anchors.md"}},
		{"no change, another subject", false, nil, "", nil},
	} {
		kind, outside := closeAnchorsBackfill(c.claims, c.paths, allowed)
		if kind != c.kind || !reflect.DeepEqual(outside, c.outside) {
			t.Errorf("%s: %q %v", c.name, kind, outside)
		}
	}
}

func TestCloseAnchorsResolved(t *testing.T) {
	full := strings.Repeat("a1", 20)
	for _, c := range []struct {
		ok      bool
		printed string
		want    bool
	}{
		{true, full, true}, {true, strings.Repeat("0f", 32), true}, {false, full, false}, {true, "", false},
		{true, full[:39], false}, {true, full + "0", false}, {true, closeTestUpperHex(full), false}, {true, full + "\n" + full, false}, {true, "HEAD", false},
	} {
		if got := closeAnchorsResolved(c.ok, c.printed); got != c.want {
			t.Errorf("%v %q: %v", c.ok, c.printed, got)
		}
	}
}

func TestCloseAnchorsWideFields(t *testing.T) {
	if got := closeAnchorsWideFields(" a\u00a0b\t\tc\u200bd\u3000"); !reflect.DeepEqual(got, []string{"a", "b", "c\u200bd"}) {
		t.Errorf("%q", got)
	}
	if got := closeAnchorsWideFields(" \n"); got != nil {
		t.Errorf("%q", got)
	}
}

func TestCloseAuditAnchorsVerbs(t *testing.T) {
	basetest.Beside(t)
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}, {basetest.In("sub")}} {
		w, _ := closeAnchorsTestWorld(t, opts...)
		s := closeAnchorsTestParsed(t)
		body := "- sprint: 1\n  sha: abc\n- sprint: 2\n  sha: PENDING\n"
		closeTestPut(t, filepath.Join(w.Cwd, "a.md"), record.CloseAnchorsRender(s.Label)+"\n```yaml\n"+body+"```\n")
		closeTestPut(t, filepath.Join(w.Cwd, "before.md"), record.CloseAnchorsRenderBefore(s)+body)
		closeTestPut(t, filepath.Join(w.Cwd, "bare.md"), body)
		closeTestPut(t, filepath.Join(w.Cwd, "drift.md"), strings.Replace(record.CloseAnchorsRender(s.Label), "Audit", "audit", 1)+body)
		closeTestPut(t, filepath.Join(w.Cwd, "badentry.md"), record.CloseAnchorsRender(s.Label)+"- sprint: one\n  sha: abc\n")
		closeTestPut(t, filepath.Join(w.Cwd, "empty.md"), "")
		closeTestPut(t, filepath.Join(w.Cwd, "nottext.md"), "- sprint: 1\n  sha: \xff\n")
		if err := os.Mkdir(filepath.Join(w.Cwd, "dir.md"), 0o755); err != nil {
			t.Fatal(err)
		}
		// A file of the same name at the root must not be the one a relative path reads.
		if w.Cwd != w.Root {
			closeTestPut(t, filepath.Join(w.Root, "a.md"), "nothing here\n")
		}
		for _, k := range []struct {
			verb     func(base.World, []string) base.Result
			args     []string
			exit     int
			findings int
			examined string
		}{
			{CloseAuditAnchors, []string{"a.md"}, 0, 0, "2"},
			{CloseAuditAnchors, []string{filepath.Join(w.Cwd, "a.md")}, 0, 0, "2"},
			{CloseAuditAnchors, []string{"before.md"}, 0, 0, "2"},
			{CloseAuditAnchors, []string{"bare.md"}, 1, 1, "2"},
			{CloseAuditAnchors, []string{"drift.md"}, 1, 1, "2"},
			{CloseAuditAnchors, []string{"badentry.md"}, 1, 1, "1"},
			{CloseAuditAnchors, []string{"empty.md"}, 1, 2, "0"},
			{CloseAuditAnchors, []string{"none.md"}, 1, 1, "0"},
			{CloseAuditAnchors, []string{"nottext.md"}, 2, 0, ""},
			{CloseAuditAnchors, []string{"dir.md"}, 2, 0, ""},
			{CloseAuditAnchors, nil, 2, 0, ""},
			{CloseAuditAnchors, []string{"a.md", "b.md"}, 2, 0, ""},
			{CloseAuditAnchors, []string{""}, 2, 0, ""},
			{CloseAuditAnchors, []string{"--entries"}, 2, 0, ""},
			{CloseAuditEntries, []string{"a.md"}, 0, 0, "2"},
			{CloseAuditEntries, []string{"bare.md"}, 0, 0, "2"},
			{CloseAuditEntries, []string{"drift.md"}, 0, 0, "2"},
			{CloseAuditEntries, []string{"badentry.md"}, 1, 1, "1"},
			{CloseAuditEntries, []string{"empty.md"}, 1, 1, "0"},
			{CloseAuditEntries, []string{"none.md"}, 1, 1, "0"},
			{CloseAuditEntries, []string{"nottext.md"}, 2, 0, ""},
			{CloseAuditEntries, nil, 2, 0, ""},
		} {
			res := closeCallOwn(w, k.verb, k.args...)
			if res.Exit != k.exit || len(res.Findings) != k.findings || res.Values["examined"] != k.examined || res.Status != "" {
				t.Errorf("%v %v: exit %d, %d findings, values %v: %s", opts, k.args, res.Exit, len(res.Findings), res.Values, res.PrintedErr)
			}
			if (k.exit == 0) != strings.Contains(string(res.Printed), "PASS") {
				t.Errorf("%v: exit %d with Stdout %q", k.args, res.Exit, res.Printed)
			}
			if k.exit == 2 && len(res.PrintedErr) == 0 {
				t.Errorf("%v: exit 2 with nothing on Stderr", k.args)
			}
		}
		// Render prints exactly what the full check accepts, and nothing else.
		res := closeCallOwn(w, CloseAuditRender)
		if res.Exit != 0 || string(res.Printed) != record.CloseAnchorsRender(s.Label) {
			t.Errorf("render: %d %q", res.Exit, res.Printed)
		}
		closeTestPut(t, filepath.Join(w.Cwd, "rendered.md"), string(res.Printed)+"- sprint: 1\n  sha: abc\n")
		if res := closeCallOwn(w, CloseAuditAnchors, "rendered.md"); res.Exit != 0 {
			t.Errorf("the render does not pass the check: %s", res.PrintedErr)
		}
		if res := closeCallOwn(w, CloseAuditRender, "x"); res.Exit != 2 {
			t.Errorf("render with an argument: %d", res.Exit)
		}
	}
}

func TestCloseAuditVerbsWithoutASchema(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t)
	closeTestPut(t, filepath.Join(w.Root, "a.md"), "- sprint: 1\n  sha: abc\n")
	c.SetStdin([]byte("refs/heads/main " + strings.Repeat("a", 40) + " refs/heads/main " + strings.Repeat("b", 40) + "\n"))
	for name, res := range map[string]base.Result{
		"anchors":  closeCallOwn(w, CloseAuditAnchors, "a.md"),
		"entries":  closeCallOwn(w, CloseAuditEntries, "a.md"),
		"render":   closeCallOwn(w, CloseAuditRender),
		"prior":    closeCallOwn(w, ClosePriorAnchor, "a.md", "2"),
		"close":    closeCallOwn(w, CloseAuditClose, "a.md", "2", "reset", "HEAD"),
		"backfill": closeCallOwn(w, CloseAuditBackfill),
	} {
		if res.Exit != 2 || len(res.PrintedErr) == 0 || len(res.Printed) != 0 {
			t.Errorf("%s: exit %d, Stdout %q, Stderr %q", name, res.Exit, res.Printed, res.PrintedErr)
		}
	}
	if got := closeTestRead(t, filepath.Join(w.Root, "a.md")); got != "- sprint: 1\n  sha: abc\n" {
		t.Errorf("the file changed: %q", got)
	}
	// A schema whose pattern this module cannot hold is "could not run", never a pass.
	p, _ := record.CloseAnchorsSchemaPath(w)
	closeTestPut(t, p, strings.Replace(closeAnchorsTestSchema, `^\\S+$`, `^(?=a)\\S+$`, 1))
	if res := closeCallOwn(w, CloseAuditEntries, "a.md"); res.Exit != 2 {
		t.Errorf("a pattern that cannot be held: exit %d", res.Exit)
	}
	closeTestPut(t, p, strings.Replace(closeAnchorsTestSchema, `^chore`, "(?"+"i)^chore", 1))
	if res := closeCallOwn(w, CloseAuditBackfill); res.Exit != 2 {
		t.Errorf("a subject pattern that cannot be held: exit %d", res.Exit)
	}
	closeTestPut(t, p, strings.Replace(closeAnchorsTestSchema, `"backfill_commit"`, `"other"`, 1))
	if res := closeCallOwn(w, CloseAuditBackfill); res.Exit != 2 {
		t.Errorf("no backfill block: exit %d", res.Exit)
	}
}

func TestClosePriorAnchorVerb(t *testing.T) {
	basetest.Beside(t)
	w, first, second := closeAnchorsTestCommits(t, basetest.In("sub"))
	put := func(name, text string) { closeTestPut(t, filepath.Join(w.Cwd, name), text) }
	put("a.md", "- sprint: 3\n  sha: "+first[:10]+"\n- sprint: 4\n  sha: "+second+"   # merged\n- sprint: 5\n  sha: PENDING\n")
	for _, c := range []struct {
		name   string
		args   []string
		exit   int
		sha    string
		stderr string
	}{
		{"a short sha gives the full id", []string{"a.md", "4"}, 0, first, "resolved"},
		{"a full sha", []string{"a.md", "5"}, 0, second, "resolved"},
		{"an absolute path", []string{filepath.Join(w.Cwd, "a.md"), "5"}, 0, second, ""},
		{"placeholder", []string{"a.md", "6"}, 1, "", "placeholder"},
		{"no entry", []string{"a.md", "9"}, 1, "", "no entry for sprint 8"},
		{"no entry for sprint zero", []string{"a.md", "1"}, 1, "", "no entry for sprint 0"},
		{"no file", []string{"none.md", "4"}, 1, "", "no such file"},
		{"sprint zero", []string{"a.md", "0"}, 2, "", "usage"},
		{"sprint not a number", []string{"a.md", "four"}, 2, "", "usage"},
		{"sprint with a sign", []string{"a.md", "+4"}, 2, "", "usage"},
		{"sprint in other digits", []string{"a.md", "\uff14"}, 2, "", "usage"},
		{"sprint too long", []string{"a.md", "99999999999999999999999"}, 2, "", "usage"},
		{"no sprint", []string{"a.md"}, 2, "", "usage"},
		{"three arguments", []string{"a.md", "4", "x"}, 2, "", "usage"},
		{"empty file name", []string{"", "4"}, 2, "", "usage"},
	} {
		res := closeCallOwn(w, ClosePriorAnchor, c.args...)
		want := ""
		if c.sha != "" {
			want = c.sha + "\n"
		}
		if res.Exit != c.exit || string(res.Printed) != want || res.Values["sha"] != c.sha || !strings.Contains(string(res.PrintedErr), c.stderr) || len(res.Findings) != 0 {
			t.Errorf("%s: exit %d, Stdout %q, values %v, Stderr %q", c.name, res.Exit, res.Printed, res.Values, res.PrintedErr)
		}
	}
	for name, c := range map[string]struct {
		text   string
		exit   int
		stderr string
	}{
		"a sha that names no commit":        {"- sprint: 4\n  sha: 0123456789abcdef\n", 1, "does not resolve"},
		"a sha that names a tree":           {"- sprint: 4\n  sha: " + closeTestGit(t, w, "rev-parse", first+"^{tree}") + "\n", 1, "does not resolve"},
		"a ref named like the placeholder":  {"- sprint: 4\n  sha: pending-work\n", 1, "placeholder"},
		"a ref resolves to its commit":      {"- sprint: 4\n  sha: HEAD~1\n", 0, "resolved"},
		"an option in the sha's place":      {"- sprint: 4\n  sha: --all\n", 1, "hyphen"},
		"no entries":                        {"only prose\n", 1, "no entry"},
		"empty":                             {"", 1, "no entry"},
		"a close record resolves, and says": {"- sprint: 4\n  sha: " + first + "\n  close_reason: abandoned\n", 0, "closed without a retro merge (close_reason: abandoned)"},
		"two entries, the last is taken":    {"- sprint: 4\n  sha: " + second + "\n- sprint: 4\n  sha: " + first + "\n", 0, "2 entries declare sprint 4"},
		"a hole below the prior is named":   {"- sprint: 1\n  sha: x\n- sprint: 4\n  sha: " + first + "\n", 0, "PENDING: no entry for 2 sprint(s) between 1 and prior 4: 2, 3. The prior anchor resolved and the answer stands; record each with scripts/ai-dlc/go/ai-dlc check audit-close <file> <sprint> <reason> <sha> if"},
		"no hole, no such line":             {"- sprint: 3\n  sha: x\n- sprint: 4\n  sha: " + first + "\n", 0, "resolved"},
		"a file that is not text":           {"- sprint: 4\n  sha: \xff\n", 2, "cannot be read"},
	} {
		put("case.md", c.text)
		res := closeCallOwn(w, ClosePriorAnchor, "case.md", "5")
		if res.Exit != c.exit || !strings.Contains(string(res.PrintedErr), c.stderr) {
			t.Errorf("%s: exit %d, Stderr %q", name, res.Exit, res.PrintedErr)
		}
		if res.Exit == 0 != (res.Values["sha"] == first) || res.Exit == 0 != (string(res.Printed) == first+"\n") {
			t.Errorf("%s: exit %d with Stdout %q, values %v", name, res.Exit, res.Printed, res.Values)
		}
		if name == "no hole, no such line" && strings.Contains(string(res.PrintedErr), "PENDING") {
			t.Errorf("%s: %q", name, res.PrintedErr)
		}
	}
	// The archive beside the file sets the floor: its highest sprint, plus one.
	put("live.md", "- sprint: 7\n  sha: x\n- sprint: 8\n  sha: "+first+"\n")
	put("live-archive.md", "- sprint: 2\n  sha: x\n- sprint: 4\n  sha: y\n")
	res := closeCallOwn(w, ClosePriorAnchor, "live.md", "9")
	if res.Exit != 0 || res.Values["sha"] != first || !strings.Contains(string(res.PrintedErr), "no entry for 2 sprint(s) between 5 and prior 8: 5, 6.") {
		t.Errorf("archive seam: %d %q", res.Exit, res.PrintedErr)
	}
	put("live-archive.md", "- sprint: 6\n  sha: y\n")
	if res := closeCallOwn(w, ClosePriorAnchor, "live.md", "9"); res.Exit != 0 || strings.Contains(string(res.PrintedErr), "PENDING") {
		t.Errorf("whole seam: %d %q", res.Exit, res.PrintedErr)
	}
	put("live-archive.md", "- sprint: \xff\n")
	if res := closeCallOwn(w, ClosePriorAnchor, "live.md", "9"); res.Exit != 2 || len(res.Printed) != 0 {
		t.Errorf("an archive that is not text: %d %q", res.Exit, res.Printed)
	}
	// Outside any repository git cannot answer.
	out := t.TempDir()
	closeTestPut(t, filepath.Join(out, "a.md"), "- sprint: 4\n  sha: "+first+"\n")
	away := w
	away.Cwd = out
	if res := closeCallOwn(away, ClosePriorAnchor, "a.md", "5"); res.Exit != 2 || len(res.Printed) != 0 {
		t.Errorf("outside a repository: %d %q %q", res.Exit, res.Printed, res.PrintedErr)
	}
}

func TestCloseAuditCloseVerb(t *testing.T) {
	basetest.Beside(t)
	w, first, _ := closeAnchorsTestCommits(t, basetest.In("sub"))
	file := filepath.Join(w.Cwd, "a.md")
	start := "- sprint: 3\n  sha: abc\n- sprint: 007\n  sha: def"
	closeTestPut(t, file, start)
	for _, c := range []struct {
		name   string
		args   []string
		exit   int
		stderr string
	}{
		{"a reason outside the set", []string{"a.md", "4", "paused", "HEAD"}, 1, "not one of reset, abandoned"},
		{"a sha that names no commit", []string{"a.md", "4", "reset", "0123456789abcdef"}, 1, "does not resolve"},
		{"a placeholder", []string{"a.md", "4", "reset", "PENDING"}, 1, "does not resolve"},
		{"a ref named like the placeholder", []string{"a.md", "4", "reset", "pending-work"}, 1, "placeholder"},
		{"an option in the sha's place", []string{"a.md", "4", "reset", "--all"}, 1, "hyphen"},
		{"the sprint has an entry", []string{"a.md", "3", "reset", "HEAD"}, 1, "already has an entry"},
		{"the sprint has an entry in other digits", []string{"a.md", "7", "reset", "HEAD"}, 1, "already has an entry"},
		{"no file", []string{"none.md", "4", "reset", "HEAD"}, 1, "no such file"},
		{"a sprint that is no number", []string{"a.md", "four", "reset", "HEAD"}, 2, "usage"},
		{"no reason", []string{"a.md", "4", "", "HEAD"}, 2, "usage"},
		{"no sha", []string{"a.md", "4", "reset", ""}, 2, "usage"},
		{"three arguments", []string{"a.md", "4", "reset"}, 2, "usage"},
		{"five arguments", []string{"a.md", "4", "reset", "HEAD", "x"}, 2, "usage"},
	} {
		res := closeCallOwn(w, CloseAuditClose, c.args...)
		if res.Exit != c.exit || !strings.Contains(string(res.PrintedErr), c.stderr) || len(res.Printed) != 0 || res.Values["sha"] != "" {
			t.Errorf("%s: exit %d, Stdout %q, Stderr %q", c.name, res.Exit, res.Printed, res.PrintedErr)
		}
		if got := closeTestRead(t, file); got != start {
			t.Fatalf("%s: the file changed: %q", c.name, got)
		}
	}
	if _, err := os.Stat(filepath.Join(w.Cwd, "none.md")); err == nil {
		t.Error("a refused close record made the file")
	}
	res := closeCallOwn(w, CloseAuditClose, "a.md", "4", "abandoned", first[:8])
	want := start + "\n- sprint: 4\n  sha: " + first + "\n  close_reason: abandoned\n"
	if res.Exit != 0 || string(res.Printed) != first+"\n" || res.Values["sha"] != first || closeTestRead(t, file) != want {
		t.Fatalf("the close record: exit %d, Stdout %q, file %q, Stderr %q", res.Exit, res.Printed, closeTestRead(t, file), res.PrintedErr)
	}
	// A second record for the sprint is refused and the file stays whole.
	if res := closeCallOwn(w, CloseAuditClose, "a.md", "4", "reset", "HEAD"); res.Exit != 1 || closeTestRead(t, file) != want {
		t.Errorf("a second record: exit %d, file %q", res.Exit, closeTestRead(t, file))
	}
	// What was written reads back: the entries check passes and the next sprint's anchor is that commit.
	if res := closeCallOwn(w, CloseAuditEntries, "a.md"); res.Exit != 0 || res.Values["examined"] != "3" {
		t.Errorf("entries after the close: %d %v %s", res.Exit, res.Values, res.PrintedErr)
	}
	if res := closeCallOwn(w, ClosePriorAnchor, "a.md", "5"); res.Exit != 0 || res.Values["sha"] != first {
		t.Errorf("prior after the close: %d %v %s", res.Exit, res.Values, res.PrintedErr)
	}
	// Nothing else under the tree was written.
	if got := closeTestGit(t, w, "status", "--porcelain", "--untracked-files=all"); !closeAnchorsOnly(got, "a.md") {
		t.Errorf("other files changed: %q", got)
	}
}

// closeAnchorsOnly reports whether every line of a porcelain status names a file whose last element is name
// or belongs to the test's own setup (the schema).
func closeAnchorsOnly(status, name string) bool {
	for _, ln := range strings.Split(status, "\n") {
		if ln == "" {
			continue
		}
		p := ln[3:]
		if !strings.HasSuffix(p, "/"+name) && !strings.HasSuffix(p, "audit-anchors.json") {
			return false
		}
	}
	return true
}

func TestCloseAuditBackfillVerb(t *testing.T) {
	basetest.Beside(t)
	w, c := closeAnchorsTestWorldToChange(t, basetest.OnlyThisTest)
	const licensed = "chore(s9): backfill audit-anchor SHA after retro PR #8 merge"
	base0 := closeTestCommit(t, w, "start", "out/anchors.md", "0", "src/a.go", "0")
	good := closeTestCommit(t, w, licensed, "out/anchors.md", "1")
	ordinary := closeTestCommit(t, w, "feat: a change", "src/a.go", "1", "out/anchors.md", "2")
	carries := closeTestCommit(t, w, licensed, "out/anchors.md", "3", "src/a.go", "2")
	alone := closeTestCommit(t, w, "fix the anchors", "out/anchors.md", "4")
	empty := closeTestCommit(t, w, licensed)
	closeTestGit(t, w, "checkout", "-q", "-b", "side", base0)
	side := closeTestCommit(t, w, "side work", "src/b.go", "1")
	closeTestGit(t, w, "checkout", "-q", "main")
	closeTestGit(t, w, "merge", "-q", "--no-ff", "-m", licensed, "side")
	merge := closeTestGit(t, w, "rev-parse", "HEAD")
	zero := strings.Repeat("0", 40)
	line := func(local, remoteRef, remote string) string {
		return "refs/heads/main " + local + " " + remoteRef + " " + remote + "\n"
	}
	for _, k := range []struct {
		name     string
		stdin    string
		exit     int
		status   string
		findings []string
		examined string
		stdout   string
	}{
		{"no lines", "", 0, "SKIP", nil, "", "nothing was judged"},
		{"blank lines only", "\n  \n", 0, "SKIP", nil, "", "nothing was judged"},
		{"the licensed commit", line(good, "refs/heads/main", base0), 0, "", nil, "1", "PASS: 1 commit(s) judged"},
		{"an ordinary commit that also touches the file", line(ordinary, "refs/heads/main", good), 0, "", nil, "1", "PASS: 1 commit(s)"},
		{"the subject with another path", line(carries, "refs/heads/main", ordinary), 1, "", []string{carries[:9] + ":0: carries the backfill subject and changes 1 path(s) outside out/anchors.md: src/a.go"}, "1", ""},
		{"the file alone under another subject", line(alone, "refs/heads/main", carries), 1, "", []string{alone[:9] + ":0: changes out/anchors.md alone"}, "1", ""},
		{"the subject on a commit that changes nothing", line(empty, "refs/heads/main", alone), 1, "", []string{empty[:9]}, "1", ""},
		{"a merge commit under the subject", line(merge, "refs/heads/main", empty), 1, "", []string{merge[:9]}, "2", ""},
		{"every commit of the range is judged", line(merge, "refs/heads/main", base0), 1, "", []string{merge[:9], empty[:9], alone[:9], carries[:9]}, "7", ""},
		{"a deletion", line(zero, "refs/heads/main", base0), 0, "", nil, "0", "being deleted"},
		{"a new remote branch", line(alone, "refs/heads/main", zero), 0, "", nil, "0", "being created"},
		{"another branch", line(alone, "refs/heads/feature", carries), 0, "", nil, "0", "does not target main"},
		{"a remote tip this repository lacks", line(alone, "refs/heads/main", strings.Repeat("c", 40)), 0, "", nil, "0", "was not judged"},
		{"a line cut short", "refs/heads/main " + alone + " refs/heads/main\n", 0, "", nil, "0", "does not target main"},
		{"an id that is not one", line("HEAD", "refs/heads/main", base0), 2, "", nil, "", ""},
		{"an option in an id's place", line("--all", "refs/heads/main", base0), 2, "", nil, "", ""},
		{"two lines, the trunk's is judged", line(side, "refs/heads/side", zero) + line(alone, "refs/heads/main", carries), 1, "", []string{alone[:9]}, "1", ""},
		{"bytes that are not text", "refs/heads/main \xff\n", 2, "", nil, "", ""},
	} {
		c.SetStdin([]byte(k.stdin))
		res := closeCallOwn(w, CloseAuditBackfill)
		if res.Exit != k.exit || res.Status != k.status || len(res.Findings) != len(k.findings) || res.Values["examined"] != k.examined || !strings.Contains(string(res.Printed), k.stdout) {
			t.Errorf("%s: exit %d status %q values %v findings %v\nStdout %q\nStderr %q", k.name, res.Exit, res.Status, res.Values, res.Findings, res.Printed, res.PrintedErr)
			continue
		}
		for i, f := range res.Findings {
			if !strings.Contains(base.FindingLine(f), k.findings[i]) {
				t.Errorf("%s: finding %d is %q, want %q in it", k.name, i, base.FindingLine(f), k.findings[i])
			}
		}
		if k.status == "SKIP" && res.Reason != "empty" {
			t.Errorf("%s: reason %q", k.name, res.Reason)
		}
		if (k.exit == 0 && k.status == "") != strings.Contains(string(res.Printed), "PASS") {
			t.Errorf("%s: exit %d with Stdout %q", k.name, res.Exit, res.Printed)
		}
	}
	// The refusal names the schema's paths and its example. Each that holds a line end is quoted; the plain schema's
	// are printed as they stand. The plain schema comes last and is what the rows below it read.
	schemaPath, err := record.CloseAnchorsSchemaPath(w)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []struct{ name, schema, paths, example string }{
		{"a schema with a line end in a path and in the example",
			strings.NewReplacer(`"paths": ["`, `"paths": ["out/anch\rors.md", "`, `"subject_example": "chore(s9): `, `"subject_example": "chore(s9):\r`).Replace(closeAnchorsTestSchema),
			`"out/anch\rors.md, out/anchors.md"`, `"chore(s9):\rbackfill audit-anchor SHA after retro PR #8 merge"`},
		{"the plain schema", closeAnchorsTestSchema, "out/anchors.md", licensed},
	} {
		closeTestPut(t, schemaPath, k.schema)
		c.SetStdin([]byte(line(carries, "refs/heads/main", ordinary)))
		res := closeCallOwn(w, CloseAuditBackfill)
		said := string(res.PrintedErr)
		if res.Exit != 1 || len(res.Findings) != 1 || strings.Contains(said, "\r") {
			t.Errorf("%s: exit %d, findings %v, Stderr %q", k.name, res.Exit, res.Findings, said)
		}
		for _, want := range []string{" changes " + k.paths + " and nothing else, ", " under a subject like:\n    " + k.example + "\n"} {
			if !strings.Contains(said, want) {
				t.Errorf("%s: Stderr %q, want %q in it", k.name, said, want)
			}
		}
	}
	// The trunk's name comes from the environment.
	c.SetEnv("AI_DLC_TRUNK", "trunk")
	c.SetStdin([]byte(line(alone, "refs/heads/main", carries)))
	if res := closeCallOwn(w, CloseAuditBackfill); res.Exit != 0 || !strings.Contains(string(res.Printed), "does not target trunk") {
		t.Errorf("another trunk: %d %q", res.Exit, res.Printed)
	}
	c.SetStdin([]byte("refs/heads/main " + alone + " refs/heads/trunk " + carries + "\n"))
	if res := closeCallOwn(w, CloseAuditBackfill); res.Exit != 1 || len(res.Findings) != 1 {
		t.Errorf("the named trunk: %d %v", res.Exit, res.Findings)
	}
	if res := closeCallOwn(w, CloseAuditBackfill, "x"); res.Exit != 2 {
		t.Errorf("an argument: %d", res.Exit)
	}
}
