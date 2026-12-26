package round

import (
	"fmt"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// Must-not 4, 13: a shard that holds a zero byte is refused by the merge, whether it ends in a marker or not
// and whichever bytes the marker was made from, and by both checks its adversary runs.
func TestMergeAdversarialZeroByte(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct{ name, old, text string }{
		{"in the header", "mode: sharded", "mode: sha\x00rded"},
		{"in a finding", "body of the finding", "body \x00of the finding"},
		{"in a fence", "## Notes", "```\na\x00b\n```\n## Notes"},
		{"before the end of a line", "text\n", "text\x00\n"},
		{"after the last line", "", "\x00\n"},
	} {
		for _, mark := range []string{"no marker", "a marker of these bytes", "a marker of the bytes without it"} {
			s := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 2)
			one := s.shard("1")
			put := func() {
				if c.old == "" {
					one.Text += c.text
				} else {
					s.edit(c.old, c.text, "1")
				}
			}
			if mark != "a marker of the bytes without it" {
				put()
			}
			if mark != "no marker" {
				s.marks()
			}
			if mark == "a marker of the bytes without it" {
				put()
			}
			s.save()
			name, path := c.name+", "+mark, s.dir()+"/1.md"
			above, _, there := strings.Cut(one.Text, "\x00")
			if !there {
				t.Fatalf("%s: the shard holds no zero byte", name)
			}
			want := fmt.Sprintf("%s:%d holds a zero byte; ", path, 1+strings.Count(above, "\n"))
			if r := s.refused(name, 1, want); r.Values["owners"] != "1" {
				t.Errorf("%s: owners %+v", name, r.Values)
			}
			if r := MergeAdvCheckShard(s.w, path, []byte(one.Text), 2); r.Exit != 1 || !strings.HasPrefix(r.Values["refused"], want) {
				t.Errorf("%s: the shard check: %+v", name, r)
			}
			if r := MergeAdvCheckHeader(s.w, path, []byte(one.Text), MergeAdvAxisConvergence); r.Exit != 1 || !strings.HasPrefix(r.Values["refused"], want) {
				t.Errorf("%s: the header check: %+v", name, r)
			}
		}
	}
}
