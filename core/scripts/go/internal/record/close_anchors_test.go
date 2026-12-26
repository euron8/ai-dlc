package record

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

const closeAnchorsTestSchema = `{
  "region_label": "audit-anchors-header",
  "fields": {
    "sprint": {"required": true, "pattern": "^[0-9]+$", "desc": "the sprint"},
    "sha": {"required": true, "pattern": "^\\S+$"},
    "closed_at": {},
    "close_reason": {"enum": ["reset", "abandoned"]}
  },
  "backfill_commit": {
    "subject_pattern": "^chore\\(s[0-9]+\\): backfill audit-anchor SHA after retro PR #[0-9]+ merge$",
    "subject_example": "chore(s9): backfill audit-anchor SHA after retro PR #8 merge",
    "paths": ["out/anchors.md"]
  },
  "header_lines": ["# Audit Anchors", "", "- ` + "`sprint: <N>`" + ` is the sprint."]
}`

func closeAnchorsTestLoad(t *testing.T) CloseAnchorsSchema {
	t.Helper()
	s, err := CloseAnchorsParseSchema([]byte(closeAnchorsTestSchema))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCloseAnchorsSpaceClassIsTheWideSet(t *testing.T) {
	in := regexp.MustCompile(`^` + closeAnchorsSpace + `$`)
	for r := rune(0); r < 0x3100; r++ {
		if r >= 0xd800 && r <= 0xdfff {
			continue
		}
		if got, want := in.MatchString(string(r)), CloseTextIsSpace(r); got != want {
			t.Errorf("U+%04X: the class says %v, the predicate %v", r, got, want)
		}
	}
	for _, r := range []rune{0x1c, 0x1f, 0x85, 0xa0, 0x1680, 0x2000, 0x200a, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000} {
		if !CloseTextIsSpace(r) {
			t.Errorf("U+%04X is not in the wide set", r)
		}
	}
	for _, r := range []rune{0x1b, 0x200b, 0x180e, 0xfeff, 0x2060} {
		if CloseTextIsSpace(r) {
			t.Errorf("U+%04X is in the wide set", r)
		}
	}
}

func TestCloseAnchorsParseSchema(t *testing.T) {
	s := closeAnchorsTestLoad(t)
	var names []string
	for _, f := range s.Fields {
		names = append(names, f.Name)
	}
	if !reflect.DeepEqual(names, []string{"sprint", "sha", "closed_at", "close_reason"}) {
		t.Fatalf("field order %v", names)
	}
	if f, ok := s.Field("sprint"); !ok || !f.Required || f.Pattern != "^[0-9]+$" || f.Desc != "the sprint" {
		t.Errorf("sprint %+v", f)
	}
	if f, _ := s.Field("close_reason"); f.Required || !reflect.DeepEqual(f.Enum, []string{"reset", "abandoned"}) {
		t.Errorf("close_reason %+v", f)
	}
	if _, ok := s.Field("Sprint"); ok {
		t.Error("a field found under another letter case")
	}
	if !s.HasBackfill || len(s.BackfillPaths) != 1 || s.Label != "audit-anchors-header" || len(s.HeaderLines) != 3 {
		t.Errorf("schema %+v", s)
	}
	edit := func(old, new string) string {
		if !strings.Contains(closeAnchorsTestSchema, old) {
			t.Fatalf("the test schema has no %q", old)
		}
		return strings.Replace(closeAnchorsTestSchema, old, new, 1)
	}
	for name, text := range map[string]string{
		"not an object":           `[1]`,
		"not JSON":                `{`,
		"text after":              closeAnchorsTestSchema + "{}",
		"a brace after":           closeAnchorsTestSchema + "}",
		"a bracket after":         closeAnchorsTestSchema + "]",
		"a byte that is not text": edit(`"region_label"`, "\"x\xff\": 1, \"region_label\""),
		"no label":                edit(`"region_label": "audit-anchors-header",`, ``),
		"empty label":             edit(`"audit-anchors-header"`, `""`),
		"label not text":          edit(`"audit-anchors-header"`, `7`),
		"label with newline":      edit(`"audit-anchors-header"`, `"a\nb"`),
		"no fields":               edit(`"fields"`, `"fieldz"`),
		"fields a list":           edit(`"closed_at": {},`, `"closed_at": {}}, "fields": [1], "x": {`),
		"field not an object":     edit(`"closed_at": {}`, `"closed_at": "x"`),
		"a null in a list":        edit(`"enum": ["reset", "abandoned"]`, `"enum": ["reset", null]`),
		"required as text":        edit(`"required": true, "pattern": "^[0-9]+$"`, `"required": "yes", "pattern": "^[0-9]+$"`),
		"required null":           edit(`"required": true, "pattern": "^[0-9]+$"`, `"required": null, "pattern": "^[0-9]+$"`),
		"pattern a number":        edit(`"pattern": "^[0-9]+$"`, `"pattern": 5`),
		"enum of numbers":         edit(`["reset", "abandoned"]`, `[1, 2]`),
		"enum a text":             edit(`["reset", "abandoned"]`, `"reset"`),
		"no header lines":         edit(`"header_lines"`, `"header_linez"`),
		"header lines a text":     edit(`["# Audit Anchors", "", "- `+"`sprint: <N>`"+` is the sprint."]`, `"x"`),
		"backfill a list":         edit(`"backfill_commit": {`, `"backfill_commit": [], "y": {`),
		"subject a number":        edit(`"subject_pattern": "^chore\\(s[0-9]+\\): backfill audit-anchor SHA after retro PR #[0-9]+ merge$"`, `"subject_pattern": 1`),
		"paths a text":            edit(`["out/anchors.md"]`, `"out/anchors.md"`),
		"example a number":        edit(`"subject_example": "chore(s9): backfill audit-anchor SHA after retro PR #8 merge"`, `"subject_example": 3`),
	} {
		if _, err := CloseAnchorsParseSchema([]byte(text)); err == nil {
			t.Errorf("%s: read as a schema", name)
		}
	}
	// A schema with no backfill block, or one with no path, is a schema; it gives no backfill commit.
	for name, text := range map[string]string{
		"no block": edit(`"backfill_commit"`, `"other"`),
		"no path":  edit(`["out/anchors.md"]`, `[]`),
	} {
		got, err := CloseAnchorsParseSchema([]byte(text))
		if err != nil || got.HasBackfill {
			t.Errorf("%s: %v, HasBackfill %v", name, err, got.HasBackfill)
		}
	}
	// A field written twice keeps its first place and its last value.
	twice, err := CloseAnchorsParseSchema([]byte(edit(`"closed_at": {},`, `"closed_at": {}, "sprint": {"pattern": "^x$"},`)))
	if err != nil || twice.Fields[0].Name != "sprint" || twice.Fields[0].Pattern != "^x$" || twice.Fields[0].Required || len(twice.Fields) != 4 {
		t.Errorf("twice: %v %+v", err, twice.Fields)
	}
}

func TestCloseAnchorsCompile(t *testing.T) {
	for _, c := range []struct {
		pat, in string
		want    bool
	}{
		{`^\S+$`, "abc123", true},
		{`^\S+$`, "a b", false},
		{`^\S+$`, "a\u00a0b", false}, // a no-break space is a separator
		{`^\S+$`, "a\u3000b", false},
		{`^\S+$`, "a\u2028b", false},
		{`^\S+$`, "a\x1cb", false},
		{`^\S+$`, "a\u200bb", true}, // a zero-width space is not
		{`^\S+$`, "", false},
		{`^[0-9]+$`, "12", true},
		{`^[0-9]+$`, "\uff11\uff12", false}, // full-width digits are not 0-9
		{`^[0-9]+$`, "12 ", false},
		{`^\d+$`, "\uff11\uff12", true},
		{`^\d+$`, "12a", false},
		{`^\D+$`, "ab", true},
		{`^\D+$`, "a\u0663", false},
		{`^\w+$`, "caf\u00e9_1", true},
		{`^\w+$`, "a-b", false},
		{`^\W$`, "-", true},
		{`^\W$`, "\u00e9", false},
		{`^a\sb$`, "a\u0085b", true},
		{`^[\s,]+$`, ",\u00a0,", true},
		{`^[\w.]+$`, "\u00e9.x", true},
		{`^[\w.]+$`, "\u00e9 x", false},
		{`b`, "ba", true},
		{`b`, "ab", false}, // a pattern is matched at the start of the value
		{`a|b`, "xb", false},
		{`(?:a|b)c`, "bc", true},
		{`(?P<n>a)b`, "ab", true},
		{`[]a]+$`, "]a]", true},
		{`[^]a]+$`, "bc", true},
		{`[^]a]+$`, "b]", false},
		{`^[[a]+$`, "[a", true},
		{`^a\.b$`, "a.b", true},
		{`^a\.b$`, "axb", false},
		{`^\x41$`, "A", true},
		{`^a\tb$`, "a\tb", true},
		{`^chore\(s[0-9]+\): backfill audit-anchor SHA after retro PR #[0-9]+ merge$`, "chore(s299): backfill audit-anchor SHA after retro PR #828 merge", true},
		{`^chore\(s[0-9]+\): backfill audit-anchor SHA after retro PR #[0-9]+ merge$`, "chore(s299): backfill audit-anchor SHA after retro PR #828 merge and more", false},
		{`^chore\(s[0-9]+\): backfill audit-anchor SHA after retro PR #[0-9]+ merge$`, "Chore(s299): backfill audit-anchor SHA after retro PR #828 merge", false},
	} {
		p, err := CloseAnchorsCompile(c.pat)
		if err != nil {
			t.Errorf("%q: %v", c.pat, err)
			continue
		}
		if got := p.Match(c.in); got != c.want {
			t.Errorf("%q on %q: %v, want %v", c.pat, c.in, got, c.want)
		}
	}
	for _, pat := range []string{
		`\bx`, `x\B`, "(?" + "i)x", `(?=x)`, `(?!x)`, `(?<=x)y`, `(?P=n)`, `(?#c)x`, `\p{L}`, `\pL`, `\P{L}`,
		`[[:alpha:]]`, `[a[.x.]]`, `x{,3}`, `(a)\1`, `[\S]`, `[\W]`, `[\D]`, `x\Z`, `x\z`, `\Ax\G`, `x\`,
		`[abc`, `\x4`, `\x{41}`, `\u0041`, `\N{DASH}`, `\Qx\E`, `\é`, `a**`, `(`,
		`^*[0-9]+$`, `^+x`, `x$?`, `^{2}x`, `^[\w-z]+$`, `^[\d-z]+$`, `[a-\s]`, `[^a-\w]`,
	} {
		if _, err := CloseAnchorsCompile(pat); err == nil {
			t.Errorf("%q: made ready", pat)
		}
	}
	// A hyphen first or last in a bracket is itself, so a class escape beside it is no end of a range.
	for _, pat := range []string{`^[\w-]+$`, `^[-\w]+$`, `^[^-\d]$`, `^x*$`, `^(?:x+)$`} {
		p, err := CloseAnchorsCompile(pat)
		if err != nil {
			t.Errorf("%q: %v", pat, err)
		} else if p.Match("a-b") != (pat == `^[\w-]+$` || pat == `^[-\w]+$`) {
			t.Errorf("%q on a-b: %v", pat, p.Match("a-b"))
		}
	}
}

func TestCloseAnchorsRegion(t *testing.T) {
	s := closeAnchorsTestLoad(t)
	now, before := CloseAnchorsRender(s.Label), CloseAnchorsRenderBefore(s)
	if now == before {
		t.Fatal("the two renders are the same text")
	}
	start, tail, end := closeAnchorsMarkers(s.Label)
	for name, r := range map[string]string{"now": now, "before": before} {
		if !strings.HasPrefix(r, start) || !strings.HasSuffix(r, end+"\n") || !strings.Contains(strings.SplitN(r, "\n", 2)[0], tail) {
			t.Errorf("%s: markers missing: %q", name, r)
		}
		d := CloseAnchorsParse("intro\n"+r+"- sprint: 1\n  sha: abc\n", s.Label)
		if !d.HasRegion || d.Region() != r || d.RegionStart != 6 || len(d.Entries) != 1 {
			t.Errorf("%s: region %v %q, %d entries", name, d.HasRegion, d.Region(), len(d.Entries))
		}
	}
	if !strings.Contains(before, "# Audit Anchors\n\n- `sprint: <N>` is the sprint.\n") {
		t.Errorf("the earlier render does not carry the schema's header lines: %q", before)
	}
	if !strings.Contains(now, "check audit-render") || strings.Contains(now, "validate-audit-anchors") {
		t.Errorf("the render names the wrong renderer: %q", strings.SplitN(now, "\n", 2)[0])
	}
	// The opening marker is found whoever rendered it, and a region this reader does not know hides no
	// entry: its lines are read as the rest of the file is.
	other := start + "someone else" + tail + "\n- sprint: 7\n" + end + "\n- sprint: 8\n"
	if d := CloseAnchorsParse(other, s.Label); !d.HasRegion || len(d.Entries) != 2 || d.Entries[0].Get("sprint") != "7" || d.Entries[0].Line != 2 || d.Entries[1].Line != 4 {
		t.Errorf("another renderer: %+v", d)
	}
	// The earlier renderer's opening marker hides what runs to the closing marker after it, wherever the
	// marker stands and whatever follows it on its line; nothing else hides an entry.
	hid := strings.Replace(before, end+"\n", "- sprint: 7\n"+end+"\n", 1)
	for name, k := range map[string][2]string{
		"text after the earlier opening line": {strings.Replace(hid, tail+"\n", tail+" x\n", 1) + "- sprint: 2\n", "2"},
		"another renderer, then the earlier":  {start + "someone else" + tail + "\n" + end + "\n" + hid + "- sprint: 2\n", "2"},
		"this render, then the earlier":       {now + hid + "- sprint: 2\n", "2"},
		"this render, an entry, the earlier":  {now + "- sprint: 7\n" + before + "- sprint: 2\n", "2"},
		"an entry above this render":          {"- sprint: 7\n" + now + "- sprint: 2\n", "7 2"},
		"the earlier opening, never closed":   {strings.Replace(hid, end+"\n", "", 1) + "- sprint: 2\n", "7 2"},
	} {
		d, got := CloseAnchorsParse(k[0], s.Label), ""
		for _, e := range d.Entries {
			got += " " + e.Get("sprint")
		}
		if got != " "+k[1] {
			t.Errorf("%s: entries%s, want %s", name, got, k[1])
		}
	}
	// The earlier renderer's region hides its lines whatever they are; this module's own region hides none.
	beforeEdited := strings.Replace(before, "# Audit Anchors\n", "# Audit Anchors\n- sprint: 7\n", 1) + "- sprint: 8\n"
	if d := CloseAnchorsParse(beforeEdited, s.Label); !d.HasRegion || len(d.Entries) != 1 || d.Entries[0].Get("sprint") != "8" {
		t.Errorf("the earlier renderer's region, edited: %+v", d)
	}
	nowEdited := strings.Replace(now, end+"\n", "- sprint: 7\n"+end+"\n- sprint: 8\n", 1)
	if nowEdited == now {
		t.Fatal("the render was not edited")
	}
	if d := CloseAnchorsParse(nowEdited, s.Label); !d.HasRegion || len(d.Entries) != 2 {
		t.Errorf("this module's region, edited: %+v", d)
	}
	for name, text := range map[string]string{
		"no tail":         start + "someone else\n- sprint: 7\n" + end + "\n- sprint: 8\n",
		"text after tail": start + "x" + tail + " and more\n- sprint: 7\n" + end + "\n- sprint: 8\n",
		"no closing":      start + "x" + tail + "\n- sprint: 7\n- sprint: 8\n",
		"another label":   strings.ReplaceAll(other, s.Label, s.Label+"2"),
		"closing first":   end + "\n- sprint: 7\n" + start + "x" + tail + "\n- sprint: 8\n",
		"start cut short": strings.Replace(other, "rendered by ", "rendered by", 1),
	} {
		d := CloseAnchorsParse(text, s.Label)
		if d.HasRegion || d.Region() != "" {
			t.Errorf("%s: a region was found", name)
		}
		if len(d.Entries) != 2 {
			t.Errorf("%s: %d entries, want the whole text's 2", name, len(d.Entries))
		}
	}
	// A marker line that is not whole does not hide a whole one after it.
	late := start + "broken\n" + other
	if d := CloseAnchorsParse(late, s.Label); !d.HasRegion || d.RegionStart != len(start+"broken\n") {
		t.Errorf("late: %+v", d)
	}
}

func TestCloseAnchorsParse(t *testing.T) {
	text := strings.Join([]string{
		"# title",                        // 1
		"  sha: orphan",                  // 2: a field with no entry
		"- sprint: 1   # first",          // 3
		"  sha: abc#def",                 // 4: a hash with no separator before it is the value's
		"",                               // 5
		"```",                            // 6
		"  closed_at: 2026 \u00a0# note", // 7
		"- sprint:2",                     // 8: no separator after the colon
		"\u00a0\u00a0sha:\u3000xyz",      // 9
		"  sha: later",                   // 10: the last value wins
		"prose ends the entry",           // 11
		"  sha: lost",                    // 12
		"-\u00a0caf\u00e9_1: v",          // 13: a letter of any script continues a name
		"-sprint: 3",                     // 14: no separator after the hyphen
		"- 1sprint: 4",                   // 15: a digit cannot open a name
		"- \u00e9sprint: 5",              // 16: nor a letter outside A-Z a-z
		" - sprint: 6",                   // 17: the hyphen must open the line
		"- sprint : 7",                   // 18: the colon must follow the name
		"- sprint: 8\u2028  sha: s8",     // 19: a line separator ends a line
	}, "\n") + "\n"
	d := CloseAnchorsParse(text, "x")
	if d.HasRegion {
		t.Fatal("a region in a text with none")
	}
	type e struct {
		line   int
		keys   []string
		fields map[string]string
	}
	want := []e{
		{3, []string{"sprint", "sha", "closed_at"}, map[string]string{"sprint": "1", "sha": "abc#def", "closed_at": "2026"}},
		{8, []string{"sprint", "sha"}, map[string]string{"sprint": "2", "sha": "later"}},
		{13, []string{"caf\u00e9_1"}, map[string]string{"caf\u00e9_1": "v"}},
		{19, []string{"sprint", "sha"}, map[string]string{"sprint": "8", "sha": "s8"}},
	}
	if len(d.Entries) != len(want) {
		t.Fatalf("%d entries: %+v", len(d.Entries), d.Entries)
	}
	for i, w := range want {
		g := d.Entries[i]
		if g.Line != w.line || !reflect.DeepEqual(g.Keys, w.keys) || !reflect.DeepEqual(g.Fields, w.fields) {
			t.Errorf("entry %d: %+v, want %+v", i, g, w)
		}
	}
	if !d.Entries[0].Has("sha") || d.Entries[0].Has("Sha") || d.Entries[2].Get("sprint") != "" {
		t.Error("Has or Get")
	}
	if got := CloseAnchorsParse("", "x"); got.Entries != nil || got.HasRegion {
		t.Errorf("empty: %+v", got)
	}
	// A hash straight after the colon's separators is the value's own: only separators and then a hash open a comment.
	if got := CloseAnchorsParse("- sprint: 1\n  sha:  # none yet\n", "x"); got.Entries[0].Get("sha") != "# none yet" {
		t.Errorf("comment only: %+v", got.Entries)
	}
	lines, starts := closeAnchorsSplit(text)
	if !reflect.DeepEqual(lines, CloseTextSplitLines(text)) || len(starts) != len(lines) || starts[1] != len("# title\n") {
		t.Error("the two line splitters disagree")
	}
}

func TestCloseAnchorsText(t *testing.T) {
	if got, err := CloseAnchorsText([]byte("a\r\nb\rc\n")); err != nil || got != "a\nb\nc\n" {
		t.Errorf("%q %v", got, err)
	}
	if _, err := CloseAnchorsText([]byte("- sprint: 1\n  sha: \xff\n")); err == nil {
		t.Error("bytes that are not text were read")
	}
}

func TestCloseAnchorsArchive(t *testing.T) {
	for in, want := range map[string]string{
		"out/anchors.md":    "out/anchors-archive.md",
		"anchors":           "anchors-archive.md",
		"a.md.md":           "a.md-archive.md",
		"dir.md/anchors.MD": "dir.md/anchors.MD-archive.md",
	} {
		if got := CloseAnchorsArchiveName(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	for _, c := range []struct {
		text string
		max  int
		ok   bool
	}{
		{"- sprint: 3\n  sha: a\n- sprint: 12\n- sprint: 7\n", 12, true},
		{"-\n\u00a0sprint:\n9\n", 9, true}, // separators may be line ends
		{"- sprint: 9 x\n", 0, false},
		{"- sprint: \uff19\n", 0, false}, // a full-width digit is not 0-9
		{" - sprint: 9\n", 0, false},
		{"- Sprint: 9\n", 0, false},
		{"- sprint: 99999999999999999999999\n- sprint: 4\n", math.MaxInt, true},
		{"- sprint: 4\n- sprint: 9223372036854775808\n", math.MaxInt, true},
		{"", 0, false},
	} {
		if max, ok := CloseAnchorsArchiveMax(c.text); max != c.max || ok != c.ok {
			t.Errorf("%q: %d %v", c.text, max, ok)
		}
	}
}

func TestCloseAnchorsCloseRecord(t *testing.T) {
	rec := CloseAnchorsCloseRecord("7", "abc", "reset")
	if rec != "- sprint: 7\n  sha: abc\n  close_reason: reset\n" {
		t.Fatalf("%q", rec)
	}
	for existing, want := range map[string]string{"": "\n" + rec, "x\n": rec, "x\r": rec, "x": "\n" + rec, "x\n ": "\n" + rec} {
		if got := CloseAnchorsAppendText([]byte(existing), rec); got != want {
			t.Errorf("after %q: %q", existing, got)
		}
	}
	d := CloseAnchorsParse("- sprint: 6\n  sha: s6"+CloseAnchorsAppendText([]byte("x"), rec), "x")
	if len(d.Entries) != 2 || d.Entries[1].Get("close_reason") != "reset" || d.Entries[1].Get("sha") != "abc" {
		t.Errorf("the record does not read back: %+v", d.Entries)
	}
}

func TestCloseAnchorsReadAndAppend(t *testing.T) {
	w, _ := basetest.World(t, basetest.In("sub"))
	if _, found, err := CloseAnchorsRead(w, "none.md", "x"); found || err != nil {
		t.Fatalf("a missing file: %v %v", found, err)
	}
	here := filepath.Join(w.Cwd, "a.md")
	if err := os.WriteFile(here, []byte("- sprint: 1\r\n  sha: abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	d, found, err := CloseAnchorsRead(w, "a.md", "x")
	if err != nil || !found || len(d.Entries) != 1 || d.Entries[0].Get("sha") != "abc" {
		t.Fatalf("relative: %+v %v %v", d, found, err)
	}
	if err := os.WriteFile(filepath.Join(w.Cwd, "bad.md"), []byte("- sprint: \xff\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := CloseAnchorsRead(w, "bad.md", "x"); err == nil {
		t.Error("a file that is not text was read")
	}
	if err := os.Mkdir(filepath.Join(w.Cwd, "dir.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := CloseAnchorsRead(w, "dir.md", "x"); err == nil {
		t.Error("a directory was read")
	}
	if err := CloseAnchorsAppend(w, here, CloseAnchorsCloseRecord("2", "def", "abandoned")); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(here)
	if string(got) != "- sprint: 1\r\n  sha: abc\n- sprint: 2\n  sha: def\n  close_reason: abandoned\n" {
		t.Errorf("after the append: %q", got)
	}
	gone := filepath.Join(w.Cwd, "gone.md")
	if err := CloseAnchorsAppend(w, gone, "x\n"); err == nil {
		t.Error("an append to a missing file did not fail")
	}
	if _, err := os.Stat(gone); err == nil {
		t.Error("an append made the file")
	}
	if got := CloseAnchorsPath(w); got != OutputPath(w, CloseAnchorsName) || !strings.HasSuffix(got, "anchors.md") {
		t.Errorf("path %q", got)
	}
	for _, opt := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, _ := basetest.World(t, opt...)
		p, err := CloseAnchorsSchemaPath(w)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := CloseAnchorsLoadSchema(w); err == nil {
			t.Error("a schema that is not there was loaded")
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(closeAnchorsTestSchema), 0o644); err != nil {
			t.Fatal(err)
		}
		if s, err := CloseAnchorsLoadSchema(w); err != nil || s.Label != "audit-anchors-header" {
			t.Errorf("%s: %v", p, err)
		}
		if err := os.WriteFile(p, []byte(`{"region_label": 1}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := CloseAnchorsLoadSchema(w); err == nil || !strings.Contains(err.Error(), p) {
			t.Errorf("a malformed schema: %v", err)
		}
	}
}
