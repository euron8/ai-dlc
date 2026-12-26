package round

import (
	"fmt"
	"testing"
)

// Must-not 4: one defect filed twice is counted once, and two defects are never read as one.
func TestMergeAdvPairCriticals(t *testing.T) {
	const quote = "quote: S1: the text both of them read"
	const title = "login token never expires after logout request"
	shard := func(key string, critical, prior int, findings ...string) mergeAdvPairShard {
		text := []byte(mergeAdvDeriveTestPass([]string{fmt.Sprintf("findings_critical: %d", critical),
			fmt.Sprintf("findings_critical_prior_scope: %d", prior)}, nil, findings...))
		return mergeAdvPairShard{Key: key, Data: text, Parsed: MergeAdvFindings(text, "stories", "")}
	}
	part := func(prior int, body string) mergeAdvPairShard {
		return shard("02", 1, prior, "### F-1 CRITICAL "+title+"\nstories: 2\n"+body)
	}
	cross := func(prior int, cites, title, body string) mergeAdvPairShard {
		return shard("cross-1", 1, prior, "### X-1 CRITICAL "+title+"\nstories: "+cites+"\n"+body)
	}
	other := quote + "\nquote: S2: a second span of text"
	for _, c := range []struct {
		name   string
		shards []mergeAdvPairShard
		want   int
	}{
		{"one defect twice", []mergeAdvPairShard{part(1, quote), cross(1, "1, 2", title, other)}, 1},
		{"no cross shard", []mergeAdvPairShard{part(1, quote)}, 0},
		{"no quote", []mergeAdvPairShard{part(1, ""), cross(1, "1,2", title, other)}, 0},
		{"a quote the cross finding lacks", []mergeAdvPairShard{part(1, other), cross(1, "1,2", title, quote)}, 0},
		{"another part", []mergeAdvPairShard{part(1, quote), cross(1, "1,3", title, other)}, 0},
		{"four common words", []mergeAdvPairShard{part(1, quote), cross(1, "1,2", "login token never expires", other)}, 0},
		{"five words in a long heading", []mergeAdvPairShard{part(1, quote), cross(1, "1,2",
			"login token never expires after word1 word2 word3 word4 word5 word6 word7 word8 word9 word10 word11 word12 word13 word14", other)}, 0},
		{"a part shard with new scope", []mergeAdvPairShard{part(0, quote), cross(1, "1,2", title, other)}, 0},
		{"a cross shard with new scope", []mergeAdvPairShard{part(1, quote), cross(0, "1,2", title, other)}, 0},
		{"a cross finding pairs once", []mergeAdvPairShard{part(1, quote), part(1, quote), cross(1, "1,2", title, other)}, 1},
	} {
		n, notes := mergeAdvPairCriticals(c.shards)
		if n != c.want || len(notes) != c.want {
			t.Errorf("%s: %d paired, want %d (%q)", c.name, n, c.want, notes)
		}
	}

	// The closest heading is taken, not the first.
	n, notes := mergeAdvPairCriticals([]mergeAdvPairShard{part(1, quote), shard("cross-2", 2, 2,
		"### X-1 CRITICAL login token never expires after something else entirely\nstories: 2\n"+quote,
		"### X-2 CRITICAL "+title+"\nstories: 2\n"+quote)})
	want := `NOTE: one CRITICAL filed twice is counted once: shard 02 "F-1 CRITICAL ` + title + `" and shard cross-2 "X-2 CRITICAL ` + title + `"`
	if n != 1 || notes[0] != want {
		t.Errorf("%d %q\nwant %q", n, notes, want)
	}
}
