package record

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestRetroAnchorsDrop(t *testing.T) {
	basetest.Beside(t)
	const label = "audit-anchors-schema"
	head := CloseAnchorsRender(label)
	six, seven, eight := CloseAnchorsCloseRecord("6", "aaaaaaa", "phased"), CloseAnchorsCloseRecord("7", "bbbbbbb", "phased"), "- sprint: 8\n  sha: PENDING\n"
	for _, c := range []struct{ name, text, want, refused string }{
		{"the last", head + six + seven, head + six, ""},
		{"alone", seven, "", ""},
		{"between two", head + six + seven + eight, head + six + eight, ""},
		{"inside a fence", "```yaml\n" + six + seven + "```\n\nbelow\n", "```yaml\n" + six + "```\n\nbelow\n", ""},
		{"no line end at the end", six + strings.TrimSuffix(seven, "\n"), six, ""},
		{"line ends of two bytes", strings.ReplaceAll(six+seven+"\n"+eight, "\n", "\r\n"), strings.ReplaceAll(six+"\n"+eight, "\n", "\r\n"), ""},
		{"a zero before the number", strings.Replace(seven, "7", "07", 1) + "x\n", "x\n", ""},
		{"text that is no field below", seven + "a\u00a0b: c\n", "a\u00a0b: c\n", ""},
		{"another sprint", head + six + eight, "", ""},
		{"seventeen", strings.Replace(seven, "7", "17", 1), "", ""},
		{"another reason", strings.Replace(seven, "phased", "reset", 1), "", ""},
		{"no reason", "- sprint: 7\n  sha: bbbbbbb\n", "", ""},
		{"no file", "", "", ""},
		{"two entries", six + seven + seven, "", "more than one"},
		{"a field apart", six + seven + "\n  note: x\n", "", "one piece"},
	} {
		got, dropped, err := RetroAnchorsDrop(c.text, label, "7", "phased")
		if c.refused != "" {
			if err == nil || !strings.Contains(err.Error(), c.refused) {
				t.Errorf("%s: %q %v", c.name, got, err)
			}
			continue
		}
		want, drops := c.want, c.want != "" || c.name == "alone"
		if !drops {
			want = c.text
		}
		if err != nil || dropped != drops || got != want {
			t.Errorf("%s: dropped %v, %v\n%q\nwant\n%q", c.name, dropped, err, got, want)
		}
	}
}
