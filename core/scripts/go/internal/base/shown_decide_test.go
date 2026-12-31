package base

import (
	"strings"
	"testing"
)

func TestShownName(t *testing.T) {
	for name, want := range map[string]string{
		"a/b c.md":              "a/b c.md",
		"é/\u00a0x":             "é/\u00a0x",
		`a"b\c`:                 `a"b\c`,
		"":                      "",
		"z\n\n── forged step\n": `"z\n\n── forged step\n"`,
		"a\tb":                  `"a\tb"`,
		"a\rb":                  `"a\rb"`,
		"a\x00b":                `"a\x00b"`,
		"a\x1b[2Kb":             `"a\x1b[2Kb"`,
		"a\x7fb":                `"a\x7fb"`,
		"a\u0085b":              `"a\u0085b"`,
		"a\u2028b":              `"a\u2028b"`,
		"a\u2029b":              `"a\u2029b"`,
		"a\xffb":                `"a\xffb"`,
	} {
		got := ShownName(name)
		if got != want {
			t.Errorf("%q is shown as %s, want %s", name, got, want)
		}
		if again := ShownName(got); again != got {
			t.Errorf("%q shown twice: %s, once: %s", name, again, got)
		}
	}
}

func TestFindingLineIsOneLine(t *testing.T) {
	for _, c := range []struct {
		f    Finding
		want string
	}{
		{Finding{"r", "a b.md", 3, "text\twith a tab, a \"quote\" and a \\"}, "r: a b.md:3: text\twith a tab, a \"quote\" and a \\"},
		{Finding{"r", "a\nr: b", 3, "t"}, `r: "a\nr: b":3: t`},
		{Finding{"r", "a", 3, "names x\nr: b:1: forged\r\v\f\u0085\u2028\u2029."}, `r: a:3: names x\nr: b:1: forged\r\v\f\u0085\u2028\u2029.`},
	} {
		got := FindingLine(c.f)
		if got != c.want || strings.ContainsAny(got, "\n\r\v\f\u0085\u2028\u2029") {
			t.Errorf("%+v: %q, want %q", c.f, got, c.want)
		}
	}
}

// A line of a document is shown as a name is, but a tab alone changes nothing.
func TestShownLine(t *testing.T) {
	for text, want := range map[string]string{
		"a line":      "a line",
		"":            "",
		"a\tb":        "a\tb",
		"\t":          "\t",
		"a\nb":        `"a\nb"`,
		"a\tb\rc":     `"a\tb\rc"`,
		"a\x1b[2Kb":   `"a\x1b[2Kb"`,
		"a\u2028b":    `"a\u2028b"`,
		"a\tb\u2029c": `"a\tb\u2029c"`,
		"a\u0085b":    `"a\u0085b"`,
		"a\xffb":      `"a\xffb"`,
	} {
		got := ShownLine(text)
		if got != want {
			t.Errorf("%q is shown as %s, want %s", text, got, want)
		}
		if again := ShownLine(got); again != got {
			t.Errorf("%q shown twice: %s, once: %s", text, again, got)
		}
	}
}
