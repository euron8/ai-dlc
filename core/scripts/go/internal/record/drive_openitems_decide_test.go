package record

import (
	"slices"
	"testing"
)

// Must-not 21: only a line of Open Items that opens with a list mark is an open item, and it is closed only when no
// other line there would be taken with it or for it.
func TestDriveOpenItems(t *testing.T) {
	const p1 = DriveRoundItem + "stories-p1 since "
	for name, c := range map[string]struct {
		text string
		want []string
		shut bool
	}{
		"one":                       {"# S\n\n## Open Items\n\n- " + p1 + "1\n- " + DriveRoundItem + "stories-p10 since 2\n\n## Recent Activity\n", []string{"- " + p1 + "1"}, true},
		"a star":                    {"## Open Items\n* " + p1 + "1\n", []string{"* " + p1 + "1"}, true},
		"a plus":                    {"## Open Items\n+ " + p1 + "1\n", []string{"+ " + p1 + "1"}, true},
		"bold and in code marks":    {"## Open Items\n- **`" + p1 + "1`**\n", []string{"- **`" + p1 + "1`**"}, true},
		"an item that speaks of it": {"## Open Items\n- Ask why " + p1 + "1 was left open\n", []string{"- Ask why " + p1 + "1 was left open"}, false},
		"a paragraph":               {"## Open Items\nSeen: " + p1 + "1\n", []string{"Seen: " + p1 + "1"}, false},
		"a sub-heading":             {"## Open Items\n### " + p1 + "1\n", []string{"### " + p1 + "1"}, false},
		"below a star":              {"## Open Items\n* x\n  " + p1 + "1\n", []string{"  " + p1 + "1"}, false},
		"below a plus":              {"## Open Items\n+ x\n  " + p1 + "1\n", []string{"  " + p1 + "1"}, false},
		"below a number":            {"## Open Items\n1. x\n   " + p1 + "1\n", []string{"   " + p1 + "1"}, false},
		"a mark with no blank":      {"## Open Items\n-" + p1 + "1\n", []string{"-" + p1 + "1"}, false},
		"an item and a paragraph":   {"## Open Items\nSeen: " + p1 + "1\n\n- " + p1 + "1\n", []string{"Seen: " + p1 + "1", "- " + p1 + "1"}, false},
		"two":                       {"## Open Items\n- " + p1 + "1\n- " + p1 + "2\n", []string{"- " + p1 + "1", "- " + p1 + "2"}, false},
		"outside the section":       {"## Recent Activity\n- " + p1 + "1\n## Open Items\n- x\n## Learnings\n- " + p1 + "1\n", nil, false},
		"no section":                {"- " + p1 + "1\n", nil, false},
		"two sections":              {"## Open Items\n- " + p1 + "1\n## Open Items\n- x\n", nil, false},
		"a line below its bullet":   {"## Open Items\n- x\n  " + p1 + "1\n", nil, false},
		"another round's own text":  {"## Open Items\n- " + DriveRoundItem + "stories-p10 since 2\n", nil, false},
		"empty":                     {"", nil, false},
	} {
		if got, shut := DriveOpenItems([]byte(c.text), p1); !slices.Equal(got, c.want) || shut != c.shut {
			t.Errorf("%s: %q %v, want %q %v", name, got, shut, c.want, c.shut)
		}
	}
}
