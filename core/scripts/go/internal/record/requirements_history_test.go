package record

import (
	"os"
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
		if err != nil || !h.Present || len(h.Lines) != want {
			t.Errorf("%q: %q %v, want %d lines", text, h.Lines, err, want)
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
	h := RequirementsHistoryLines{Present: true, Lines: []string{"# T", "", "## one", "a", "### sub", "## two", "b", "##three", "c"}}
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
