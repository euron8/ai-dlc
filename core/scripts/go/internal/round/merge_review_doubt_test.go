package round

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// Nothing takes a verdict from a file in doubt: not the check of a serial file, not the merge's look at its own output,
// which names the shard the doubt is in, and not the start of gate 3.
func TestMergeReviewDoubt(t *testing.T) {
	gate, _ := mergeReviewGateOf("qa")
	l := mergeReviewLifts{Gate: gate, Pattern: mergeReviewTestPattern(t)}
	w, _ := basetest.World(t)
	const ok = "Verdict: PASS\n"
	for _, c := range []struct{ name, text, want string }{
		{"sound", ok, ""},
		{"a NUL byte", ok + "\x00\n", "holds a NUL byte"},
		{"a verdict line but for a blank", ok + "\u00a0Verdict\n", "a character outside ASCII"},
	} {
		_, r := mergeReviewSerialVerdict(l, []byte(c.text), "f")
		mergeReviewTestRefused(t, "serial, "+c.name, r, c.want)

		if c.want != "holds a NUL byte" { // the merge cuts a line of a shard at such a byte, so its output holds none
			// Shard 02 holds the line up to a NUL byte; shard 03 one that the merge cuts before it is such a line.
			body := []byte(strings.ReplaceAll(c.text[len(ok):], "\n", "\x00junk\n"))
			o := mergeReviewOut{Verdict: "PASS", Shards: []mergeReviewShardFile{{Key: "01", Data: []byte("x \x00\n")}, {Key: "02", Data: body}, {Key: "03", Data: []byte("\x00\u00a0Verdict: PASS\n")}}}
			r = mergeReviewOutCheck([]byte(c.text), o, l)
			mergeReviewTestRefused(t, "merged, "+c.name, r, c.want)
			if r != nil && r.Owner != "02" {
				t.Errorf("merged, %s: owner %q", c.name, r.Owner)
			}
			o.Shards = o.Shards[:1]
			if r = mergeReviewOutCheck([]byte(c.text), o, l); r != nil && r.Owner != "lead" {
				t.Errorf("merged, %s, in no shard: owner %q", c.name, r.Owner)
			}
		}

		mergeReviewTestTree{t, w}.write("q.md", c.text)
		if got, r := mergeGate3Reads(w, l.Pattern, mergeFreezeTree{}, "q.md", "PASS"); r != nil || got != (c.want == "") {
			t.Errorf("gate 3, %s: %v %v", c.name, got, r)
		}
	}
}
