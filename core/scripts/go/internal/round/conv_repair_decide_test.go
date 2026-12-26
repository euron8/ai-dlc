package round

import (
	"slices"
	"testing"

	"ai-dlc/internal/basetest"
)

// What the three readers of a record's fields give for a record that reads two ways by locale, beside its nearest
// plain neighbour.
func TestConvRepairTwoReadings(t *testing.T) {
	basetest.Beside(t)
	const bad = "\xff"
	one := []string{"a"}
	for name, c := range map[string]struct {
		text  string
		field bool
		value string
		list  []string
	}{
		"plain":                                  {"edit: a\n", true, "a", one},
		"a lone byte at the colon":               {"edit:\xff a\n", false, "", nil},
		"a character cut off at the colon":       {"edit:\xe2\x82 a\n", false, "", nil},
		"an overlong form at the colon":          {"edit:\xc0\x80 a\n", false, "", nil},
		"a surrogate at the colon":               {"edit:\xed\xa0\x80 a\n", false, "", nil},
		"past the last character at the colon":   {"edit:\xf4\x90\x80\x80 a\n", false, "", nil},
		"a bad byte alone after the colon":       {"edit:" + bad, false, "", nil},
		"a bad byte after a wrapped label":       {"- **edit**:" + bad + " a\n", false, "", nil},
		"the replacement character at the colon": {"edit:\uFFFD a\n", true, "\uFFFD", []string{"\uFFFD", "a"}},
		"a letter outside ASCII at the colon":    {"edit:é a\n", true, "é", []string{"é", "a"}},
		"a colon at the end of the line":         {"edit:\n", true, "", nil},
		"a bad byte, then a plain line":          {"edit:" + bad + "\nedit: a\n", true, "", nil},
		"a plain line, then a bad byte":          {"edit: a\nedit:" + bad + "\n", true, "a", one},
		"a bad byte after the blank":             {"edit: " + bad + "a\n", true, "", nil},
		"a bad byte after the value":             {"edit: a " + bad + "\n", true, "", nil},
		"a bad byte on a line before":            {bad + "\nedit: a\n", true, "", nil},
		"a bad byte ahead of the label":          {bad + "edit: a\n", false, "", nil},
		"a NUL in the value":                     {"edit: a\x00 b\n", true, "", nil},
		"a NUL on a line before":                 {"\x00\nedit: a\n", true, "", nil},
		"a NUL on a line after":                  {"edit: a\n\x00\n", true, "a", one},
		"a wide blank ahead of a first label":    {"\u00a0edit: b\nedit: a\n", true, "", nil},
		"a wide blank ahead of a second label":   {"x\n\u00a0edit: b\nedit: a\n", true, "", nil},
		"a wide blank on another line":           {"\u00a0edits: b\nedit: a\n", true, "a", one},
		"a wide blank at the head of the value":  {"edit:\u00a0a\n", true, "", nil},
		"a wide blank inside the first word":     {"edit: a\u00a0b\n", true, "", nil},
		"a wide blank past the first word":       {"edit: a, b\u00a0c\n", true, "a,", []string{"a", "b\u00a0c"}},
	} {
		text := []byte(c.text)
		if got := ConvRepairField("edit", text); got != c.field {
			t.Errorf("%s: field %v", name, got)
		}
		if got := ConvRepairValue("edit", text); got != c.value {
			t.Errorf("%s: value %q", name, got)
		}
		if got := ConvRepairList("edit", text); !slices.Equal(got, c.list) {
			t.Errorf("%s: list %q", name, got)
		}
	}
}

// A label is taken as written or not at all: one the shell would read as a pattern names no field.
func TestConvRepairPlainLabel(t *testing.T) {
	basetest.Beside(t)
	for label, want := range map[string]bool{
		"edit": true, "artifact_sha_before": true, "deferred-to": true, "K9": true,
		"": false, "a+b": false, "a.b": false, "a b": false, "é": false, "[a]": false,
	} {
		text := []byte(label + ": v w\n")
		value, list := ConvRepairValue(label, text), ConvRepairList(label, text)
		if ConvRepairField(label, text) != want || (value == "v") != want || (len(list) == 2) != want || !want && (value != "" || list != nil) {
			t.Errorf("%q: field %v value %q list %q", label, ConvRepairField(label, text), value, list)
		}
	}
}
