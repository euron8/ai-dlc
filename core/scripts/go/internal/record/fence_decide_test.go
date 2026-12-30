package record

import "testing"

func TestFenceLines(t *testing.T) {
	for text, want := range map[string]struct {
		show string
		open int
	}{
		"":                              {"", 0},
		"\n":                            {".", 0},
		"a\n```\nb\n```\nc":             {".xxx.", 0},
		"````\n```\n~~~~\n \t````` \nc": {"xxxx.", 0},
		"~~~ a`b\n~~\n~~~\nc\n":         {"xxx.", 0},
		"```a`b\nc\n":                   {"..", 0},
		"```\n```\r\nc\n":               {"xx.", 0},
		"```\n```\r\r\nc\n":             {"xxx", 1},
		"```\n``` \t\r\nc\n":            {"xx.", 0},
		"```\r\nb\n":                    {"xx", 1},
		"```\r\nb\n```\nc\n":            {"xxx.", 0},
		"a\n```\nb\n```\n~~~\nc\n":      {".xxxxx", 5},
		"a\n```\x00`\nb\n":              {".xx", 2}, // the line ends at its NUL
		"a\n\x00":                       {".", 0},
		"\u00a0```\nb\n":                {"..", 0},
		"```\xff\nb\n```\u00a0\n":       {"xxx", 1},
	} {
		fenced, open := FenceLines([]byte(text))
		got := ""
		for _, in := range fenced {
			got += map[bool]string{true: "x", false: "."}[in]
		}
		if got != want.show || open != want.open {
			t.Errorf("%q: %s open %d, want %s open %d", text, got, open, want.show, want.open)
		}
	}
}
