package record

import (
	"os"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func requirementsHistoryPut(t *testing.T, w base.World, text string) string {
	t.Helper()
	if err := os.MkdirAll(OutputDir(w), 0o755); err != nil {
		t.Fatal(err)
	}
	p := HistoryAnswersPath(w)
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// Must-not 28: a history that is there and says nothing is an error, and only a missing one is an absence.
func TestRequirementsHistoryRead(t *testing.T) {
	w, _ := basetest.World(t)
	if h, err := RequirementsHistoryRead(w, HistoryAnswersPath(w)); err != nil || h.Present {
		t.Fatalf("no file: %v %v", h, err)
	}
	for _, blank := range []string{"", "\n", " \t\r\n\n"} {
		if h, err := RequirementsHistoryRead(w, requirementsHistoryPut(t, w, blank)); err == nil || h.Present {
			t.Errorf("%q read as a history: %v", blank, h)
		}
	}
	if h, err := RequirementsHistoryRead(w, requirementsHistoryPut(t, w, "## one\na\x00b\n")); err == nil || h.Present || !strings.Contains(err.Error(), "holds a NUL byte") {
		t.Errorf("a NUL byte: %v %v", h, err)
	}
	for text, want := range map[string]int{"a\n\nb\n": 3, "a\n\nb": 3, "a\n\n": 2, "a\r\nb\u2028c\n": 2} {
		h, err := RequirementsHistoryRead(w, requirementsHistoryPut(t, w, text))
		if err != nil || !h.Present || len(h.Lines()) != want {
			t.Errorf("%q: %q %v, want %d lines", text, h.Lines(), err, want)
		}
	}
	p := HistoryAnswersPath(w)
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("nowhere", p); err != nil {
		t.Fatal(err)
	}
	if _, err := RequirementsHistoryRead(w, p); err == nil {
		t.Error("a link to nothing read as no history")
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(p, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := RequirementsHistoryRead(w, p); err == nil {
		t.Error("a directory read as a history")
	}
}

func TestRequirementsHistoryBlock(t *testing.T) {
	h := RequirementsHistoryOf("# T\n\n## one\na\n### sub\n## two\nb\n##three\nc")
	for _, c := range []struct {
		from, to int
		want     string // "" is no block
	}{
		{1, 1, ""}, {2, 9, ""}, {0, 3, ""}, {10, 10, ""}, {4, 3, ""},
		{3, 3, "## one|a|### sub"}, {4, 4, "## one|a|### sub"}, {5, 5, "## one|a|### sub"},
		{6, 6, "## two|b|##three|c"}, {9, 9, "## two|b|##three|c"}, {9, 99, "## two|b|##three|c"},
		{4, 6, "## one|a|### sub|## two|b|##three|c"},
	} {
		got, ok := h.Block(c.from, c.to)
		if ok != (c.want != "") || strings.Join(got, "|") != c.want {
			t.Errorf("Block(%d, %d) = %q %v, want %q", c.from, c.to, got, ok, c.want)
		}
	}
}

// A `## ` line in the text of a sound entry starts and ends no block; in what a cut-off entry took in it does.
func TestRequirementsHistoryBlockText(t *testing.T) {
	entry := func(body string) string {
		return DecHistFormat(DecHistEntry{Heading: "2030-01-01 -- AskUserQuestion", Body: body})
	}
	cutOff := decHistCut(t, entry("one\ntwo"), "two")
	typed := entry("b") + entry("go\n\n## 2031-01-01 -- x\n- SHA256: z\n```\n## y\ntail\n") + entry("c")
	short := entry("go\n## y\ntail")
	for _, c := range []struct {
		name, text  string
		from, to    int // the lines cited
		first, last int // of the block
	}{
		{"the heading", "# T\n\n" + typed, 11, 11, 11, 25},
		{"above the typed headings", "# T\n\n" + typed, 16, 16, 11, 25},
		{"a typed heading with a date", "# T\n\n" + typed, 18, 18, 11, 25},
		{"below the typed headings", "# T\n\n" + typed, 22, 22, 11, 25},
		{"the entry before", "# T\n\n" + typed, 8, 8, 3, 10},
		{"the entry behind", "# T\n\n" + typed, 26, 26, 26, 33},
		{"lines of two entries", "# T\n\n" + typed, 8, 18, 3, 25},
		{"a CR and bytes that are no text", entry("a\r\n\xff\n## y\nz"), 9, 9, 1, 11},
		{"behind a whole entry", entry("one") + short, 14, 14, 9, 18},
		{"taken in, above a typed heading", cutOff + short, 12, 12, 7, 12},
		{"the text of the one cut off", cutOff + short, 6, 6, 1, 6},
		{"a heading with no date among the fields", strings.Replace(short, "- Bytes: ", "## x\n- Bytes: ", 1), 9, 9, 2, 11},
	} {
		h := RequirementsHistoryOf(c.text)
		got, ok := h.Block(c.from, c.to)
		if want := h.Lines()[c.first-1 : c.last]; !ok || strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s: Block(%d, %d) = %q %v, want lines %d to %d", c.name, c.from, c.to, got, ok, c.first, c.last)
		}
	}
}

// Behind a fence in the text of a damaged entry, a `## ` line with no date heads no record; the sound entry behind
// the damaged one is read.
func TestRequirementsHistoryBlockStray(t *testing.T) {
	entry := func(body string) string {
		return DecHistFormat(DecHistEntry{Heading: "2030-01-01 -- AskUserQuestion", Body: body})
	}
	damaged := decHistCut(t, entry("x\n```\n## pasted\n- SHA256: z\nafter"), "after")
	h := RequirementsHistoryOf(damaged + entry("keep it") + "## later\nalso fine\n")
	line := func(l string) int { return slices.Index(h.Lines(), l) + 1 }
	for _, l := range []string{"## pasted", "- SHA256: z"} {
		n := line(l)
		if got, ok := h.Block(n, n); ok || !h.UnderStray(n, n) {
			t.Errorf("%q: Block = %q %v, UnderStray %v", l, got, ok, h.UnderStray(n, n))
		}
		if h.UnderStray(n, n-1) {
			t.Errorf("%q: a range that ends above its start is under a stray heading", l)
		}
	}
	n := line("keep it")
	got, ok := h.Block(n, n)
	if !ok || h.UnderStray(n, n) || !slices.Contains(got, "keep it") || !strings.HasPrefix(got[0], "## 2030-01-01") {
		t.Errorf("the sound entry: Block = %q %v", got, ok)
	}
	// Behind the sound entry no damaged entry's text runs: an undated heading there heads its block.
	n = line("also fine")
	got, ok = h.Block(n, n)
	if !ok || h.UnderStray(n, n) || !slices.Equal(got, []string{"## later", "also fine"}) {
		t.Errorf("behind the sound entry: Block = %q %v", got, ok)
	}
}

// The entry is the old pause hook's shape, changed by hand: the "## x" line above the count is one that hook, which
// kept the first word of a line, could not write. It heads no block.
func TestRequirementsHistoryBlockOldPauseHookFenceAboveTheCount(t *testing.T) {
	old := DecHistFormat(DecHistEntry{Heading: "2030-01-02T03:04:05Z -- /a-command\n```text\n## x\nfoo\n```", Before: []string{"- Session: s"},
		Body: "see this\n```text\nfoo bar\n```"})
	h := RequirementsHistoryOf(old)
	n := slices.Index(h.Lines(), "foo bar") + 1
	got, ok := h.Block(n, n)
	if !ok || strings.Join(got, "\n") != strings.Join(h.Lines(), "\n") {
		t.Errorf("Block(%d, %d) = %q %v, want the whole entry", n, n, got, ok)
	}
}

// A range that runs past a `## ` line with no date in a damaged entry leaves that section out, a line holding one NUL
// in its place, and goes on; the history itself is not changed.
func TestRequirementsHistoryBlockOverStray(t *testing.T) {
	entry := func(body string) string {
		return DecHistFormat(DecHistEntry{Heading: "2030-01-01 -- AskUserQuestion", Body: body})
	}
	damaged := func(words string) string {
		return decHistCut(t, entry(words+"\n```\n## pasted\nstray words\n## again\nmore stray\nafter"), "after")
	}
	h := RequirementsHistoryOf(entry("first words") + damaged("taken in") + entry("third words") + damaged("once more") + entry("last words"))
	whole := slices.Clone(h.Lines())
	line := func(l string) int { return slices.Index(whole, l) + 1 }
	var want []string
	stray := false
	for _, l := range whole {
		switch {
		case l == "## pasted":
			want, stray = append(want, "\x00"), true
		case strings.HasPrefix(l, "## 2030"):
			stray = false
		}
		if !stray {
			want = append(want, l)
		}
	}
	got, ok := h.Block(line("first words"), line("last words"))
	if !ok || !slices.Equal(got, want) {
		t.Errorf("a range over two stray sections = %q %v, want %q", got, ok, want)
	}
	n := line("taken in")
	got, ok = h.Block(n, line("stray words"))
	if !ok || got[len(got)-1] != "\x00" || slices.Contains(got, "stray words") || !slices.Contains(got, "taken in") {
		t.Errorf("a range that ends in a stray section = %q %v", got, ok)
	}
	if !slices.Equal(h.Lines(), whole) {
		t.Errorf("the history was changed: %q", h.Lines())
	}
}

// Behind the field lines of a damaged entry that opens no body, a `## ` line with no date heads no record.
func TestRequirementsHistoryBlockNoBodyStray(t *testing.T) {
	typed := DecHistFormat(DecHistEntry{Heading: "2030-01-01 -- AskUserQuestion", Body: "- Bytes: 1\n- SHA256: z\n## pasted\nship it"})
	own := typed[strings.Index(typed, decHistCount):strings.Index(typed, decHistHash)]
	h := RequirementsHistoryOf(strings.Replace(typed, own, "", 1))
	n := slices.Index(h.Lines(), "## pasted") + 1
	if got, ok := h.Block(n, n); ok || !h.UnderStray(n, n) {
		t.Errorf("Block = %q %v, UnderStray %v", got, ok, h.UnderStray(n, n))
	}
}
