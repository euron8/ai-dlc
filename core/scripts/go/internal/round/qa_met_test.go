package round

import (
	"reflect"
	"strings"
	"testing"
)

func TestNamesAC(t *testing.T) {
	for _, tc := range []struct {
		text, id string
		want     bool
	}{
		{"see AC5.", "AC5", true}, {"(ac-5)", "AC5", true}, {"AC 5", "AC5", true}, {"AC5", "AC-5", true}, {"AC5b", "AC5B", true}, {"AC5.1", "AC5", true},
		{"AC50", "AC5", false}, {"AC5", "AC50", false}, {"XAC5", "AC5", false}, {"AC5a", "AC5", true}, {"AC5", "ac5.1", true}, {"AC5", "AC5-live", true}, {"AC5a", "AC5b", false}, {"AC5.10", "AC5.1", false},
		{"AC-5-b", "AC5b", true}, {"AC5-AC7", "AC5b", true}, {"AC5-AC7", "AC7", true}, {"AC5", "ST9-1.2-AC5", true}, {"ACs 5", "AC5", false}, {"AC3-AC7", "AC5", false}, {"5", "AC5", false}, {"", "AC5", false},
		{"AC50 and AC5", "AC5", true}, {"login-1", "LOGIN-1", true}, {"login 1", "login-1", false},
	} {
		if got := NamesAC(tc.text, tc.id); got != tc.want {
			t.Errorf("%q in %q: %v", tc.id, tc.text, got)
		}
	}
}

// Every row is read, and the FAIL reader keeps its own.
func TestMergeReviewRows(t *testing.T) {
	data := mergeReviewTestLines("## Acceptance Criteria", "| AC | Note | Result |", "|---|---|---|", "| **AC-1** ok | n | PASS |", "| AC-2 | FAIL |",
		"| AC-3 | n | FAIL | x |", "| - | n | `fail` |", "", "| AC | Note |", "| AC-4 | PASS |", "```", "| AC | Result |", "| AC-5 | PASS |", "```", "## Notes", "| AC | Result |", "| AC-6 | PASS |")
	want := []mergeReviewRow{{4, "AC-1", "AC-1 ok", "PASS", false}, {5, "AC-2", "AC-2", "", true}, {6, "AC-3", "AC-3", "FAIL", true}, {7, "", "-", "fail", false}}
	if got := mergeReviewRows(data); !reflect.DeepEqual(got, want) {
		t.Errorf("rows %+v, want %+v", got, want)
	}
	if got := mergeReviewFailRows(data); !reflect.DeepEqual(got, []mergeReviewFailRow{{6, "AC-3"}, {7, "-"}}) {
		t.Errorf("FAIL rows %v", got)
	}
}

func TestQAMetText(t *testing.T) {
	const head = "## Acceptance Criteria\n\n| AC | Result |\n|---|---|\n| AC5 | PASS |\n\n## Notes\n\n"
	for _, tc := range []struct {
		name, after string
		met         bool
	}{
		{"nothing deferred", "- AC5 holds", true},
		{"a number on the line", "ACs 5 and 6 are deferred", false},
		{"another number", "ACs 15 and 6 are deferred", true},
		{"a number, and no AC", "deferred 5 times", true},
		{"a number in a date", "AC6 is deferred until 2026-12-5", true},
		{"a whole date", "AC6 is deferred until 2026-05-05T05:05:05Z, by 3", true},
		{"a step", "## Deferred ACs\n\n- AC7: smoke probe at deploy-validate \u00a75b", true},
		{"a time", "## Deferred ACs\n\n- AC7: the probe answers 200 within 5s", true},
		{"a story", "## Deferred ACs\n\n- AC7: checked when story 3-12 is deployed", true},
		{"a dash and a number", "- AC3 \u2014 deferred, 200 within 5s\n- AC3 - 6 probes, deferred", true},
		{"a row of the table", "| AC7 | DEFERRED | 200 within 5s | - |", true},
		{"in a range", "ACs 3-6 are deferred", false},
		{"in a range with blanks", "ACs 3 - 6 are deferred", false},
		{"in a range, one AC", "AC3-6 deferred", false},
		{"in a range of written ids", "Deferred: AC3 \u2013 AC6", false},
		{"behind a colon", "Deferred ACs: 4, 5", false},
		{"behind a bold label", "**Deferred ACs:** 4 and 5", false},
		{"behind a slash", "AC4/5 deferred", false},
		{"through", "ACs 3 through 6 are deferred", false},
		{"an item of numbers", "## Deferred ACs\n\n- 4, 5: why", false},
		{"an item of a range", "## Deferred ACs\n\n- 3-6", false},
		{"an item that begins with another number", "## Deferred ACs\n\n- 7: within 5s", true},
		{"an item of a list that speaks of no AC", "## Deferred\n\n- 5 probes", true},
		{"a first cell", "| Deferred AC | Why |\n|---|---|\n| 5 | x |", false},
		{"a second cell", "| Deferred AC | Why |\n|---|---|\n| 7 | 5 |", true},
		{"in a range of ids", "AC3 to AC6: deferred", false},
		{"beside a range", "ACs 6-9 are deferred", true},
		{"a case", "AC5b is deferred", false},
		{"a colon", "**Deferred ACs:**\n\n- AC5", false},
		{"a colon, numbers", "**Deferred ACs:**\n\n- 5", false},
		{"a bold label", "**Deferred ACs**\n\n- AC5", false},
		{"a bold label in a list", "- **Deferred**\n  - AC5", false},
		{"a line under it", "Deferred ACs\n------------\n- AC5", false},
		{"a table", "| Deferred | Why |\n|---|---|\n| AC5 | x |", false},
		{"a row of a table", "| AC | Why |\n|---|---|\n| AC6 | deferred |\n| AC5 | x |", true},
		{"a bold word in a line", "**AC6** is deferred.\n\n- AC5 holds", true},
		{"after the next heading", "**Deferred ACs**\n\n- AC6\n\n## More\n\n- AC5 holds", true},
	} {
		for ends, text := range map[string]string{"LF": head + tc.after + "\n", "CRLF": mergeReviewTestCRLF(head + tc.after + "\n")} {
			line, why := qaMetText(qaMetUnix([]byte(text)), "AC5")
			if (why == "") != tc.met || tc.met != (line == 5) {
				t.Errorf("%s, %s: line %d %q", tc.name, ends, line, why)
			}
		}
	}
}

func mergeReviewTestCRLF(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }
