package checks

import (
	"reflect"
	"testing"
)

func TestRepoRuleBodyPointers(t *testing.T) {
	const p = "READ AND FOLLOW `rule-bodies/rule-"
	for _, c := range []struct {
		name, in string
		want     []string
	}{
		{"one", "Rule 4. " + p + "5.md` (native Read)", []string{"rule-5.md"}},
		{"two on a line", p + "5.md` and " + p + "12.md`.", []string{"rule-5.md", "rule-12.md"}},
		{"twice", p + "5.md`\n" + p + "5.md`\n", []string{"rule-5.md", "rule-5.md"}},
		{"a broken one before a whole one", p + p + "5.md`", []string{"rule-5.md"}},
		{"beside bytes that are no text", "\xff\x00" + p + "5.md`\xff", []string{"rule-5.md"}},
		{"empty", "", nil},
		{"no backticks", "READ AND FOLLOW rule-bodies/rule-5.md", nil},
		{"no digits", p + ".md`", nil},
		{"digits of another script", p + "\u0665.md`", nil},
		{"lower case", "read and follow `rule-bodies/rule-5.md`", nil},
		{"another directory", "READ AND FOLLOW `bodies/rule-5.md`", nil},
		{"two spaces", "READ AND FOLLOW  `rule-bodies/rule-5.md`", nil},
		{"over a line end", "READ AND FOLLOW\n`rule-bodies/rule-5.md`", nil},
		{"open at the end", p + "5.md", nil},
	} {
		if got := RepoRuleBodyPointers([]byte(c.in)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}
