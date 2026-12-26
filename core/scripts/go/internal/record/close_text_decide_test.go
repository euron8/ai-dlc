package record

import (
	"reflect"
	"testing"

	"ai-dlc/internal/base"
)

func TestCloseTextSpaceSets(t *testing.T) {
	wide := []rune{'\t', '\n', 0x0b, 0x0c, '\r', 0x1c, 0x1d, 0x1e, 0x1f, ' ', 0x85, 0xa0, 0x1680, 0x2000, 0x200a, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000}
	for _, r := range wide {
		if !CloseTextIsSpace(r) {
			t.Errorf("%U is in the wide set", r)
		}
	}
	// Near misses: the zero-width space, the Mongolian vowel separator, the byte-order mark, a letter.
	for _, r := range []rune{0x200b, 0x180e, 0xfeff, 0x1b, 0x08, 0x0e, 0x21, 'a', 0x200c} {
		if CloseTextIsSpace(r) {
			t.Errorf("%U is not in the wide set", r)
		}
	}
	if !base.IsBlank(' ') || !base.IsBlank('\t') || base.IsBlank('\n') || base.IsBlank(0xa0) {
		t.Error("the narrow set is space and tab")
	}
}

func TestCloseTextStrip(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"\u00a0 a b\u3000\x1f", "a b"},
		{"\u200ba ", "\u200ba"},
		{"", ""},
		{" \t\n", ""},
	} {
		if got := CloseTextStrip(c.in); got != c.want {
			t.Errorf("strip %q = %q, want %q", c.in, got, c.want)
		}
	}
	if got := base.TrimBlank("\u00a0 a\t "); got != "\u00a0 a" {
		t.Errorf("the narrow trim took a no-break space: %q", got)
	}
	if got := base.TrimBlank(" \ta\n"); got != "a\n" {
		t.Errorf("the narrow trim took a newline: %q", got)
	}
}

func TestCloseTextSplitLines(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"a", []string{"a"}},
		{"a\n", []string{"a"}},
		{"a\n\nb", []string{"a", "", "b"}},
		{"a\r\nb\rc", []string{"a", "b", "c"}},
		{"a\x0bb\x0cc\x1cd\x1de\x1ef", []string{"a", "b", "c", "d", "e", "f"}},
		{"a\u0085b\u2028c\u2029d", []string{"a", "b", "c", "d"}},
		{"a\x1fb\u00a0c", []string{"a\x1fb\u00a0c"}}, // the unit separator and a no-break space end no line
		{"\n", []string{""}},
	} {
		if got := CloseTextSplitLines(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("split %q = %q, want %q", c.in, got, c.want)
		}
	}
	if got := CloseTextLines("a\rb\x0bc\n\nd"); !reflect.DeepEqual(got, []string{"a\rb\x0bc", "", "d"}) {
		t.Errorf("the newline-only split = %q", got)
	}
	if got := CloseTextLines("a\n"); !reflect.DeepEqual(got, []string{"a"}) {
		t.Errorf("a final newline made a line: %q", got)
	}
}

func TestCloseTextUniversalFieldsDigits(t *testing.T) {
	if got := CloseTextUniversal("a\r\nb\rc\n\r"); got != "a\nb\nc\n\n" {
		t.Errorf("universal = %q", got)
	}
	if got := CloseTextUniversal("plain\n"); got != "plain\n" {
		t.Errorf("universal changed a text with no carriage return: %q", got)
	}
	if got := base.FieldsAwk(" a\tb\u00a0c \n d "); !reflect.DeepEqual(got, []string{"a", "b\u00a0c", "d"}) {
		t.Errorf("fields = %q", got)
	}
	if got := base.FieldsAwk("a\rb\x0bc"); !reflect.DeepEqual(got, []string{"a\rb\x0bc"}) {
		t.Errorf("fields split on a carriage return or a vertical tab: %q", got)
	}
	for s, want := range map[string]bool{"0": true, "0129": true, "": false, "1a": false, "１２": false, " 1": false, "-1": false} {
		if got := CloseTextAllDigits(s); got != want {
			t.Errorf("digits %q = %v", s, got)
		}
	}
	if CloseTextValid([]byte{'a', 0xff}) || !CloseTextValid([]byte("é")) {
		t.Error("validity")
	}
}
