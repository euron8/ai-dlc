package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// mergeAdvPairShard is one shard as the pairing reads it. The shards come in merge order, the part shards
// first. Key is the part's ordinal, or `cross` or `cross-<g>`.
type mergeAdvPairShard struct {
	Key    string
	Data   []byte
	Parsed MergeAdvParsed // Data read by MergeAdvFindings on the pass's own axis
}

// mergeAdvPairFinding is one CRITICAL of a shard.
type mergeAdvPairFinding struct {
	Key, Title string
	Cited      []string
	Quotes     []string
}

var mergeAdvPairWord = regexp.MustCompile(`[a-z0-9.-]+`)

// mergeAdvPairWords is the set of words of four bytes or more after the severity word of a heading.
func mergeAdvPairWords(title string) map[string]bool {
	set := map[string]bool{}
	for _, t := range mergeAdvPairWord.FindAllString(base.LowerASCII(title[strings.Index(title, "CRITICAL")+len("CRITICAL"):]), -1) {
		if len(t) >= 4 {
			set[t] = true
		}
	}
	return set
}

// mergeAdvPairOverlap is the share of their words two headings have in common; 0 below five common words or
// a quarter of all of them.
func mergeAdvPairOverlap(a, b string) float64 {
	wa, wb := mergeAdvPairWords(a), mergeAdvPairWords(b)
	common := 0
	for t := range wb {
		if wa[t] {
			common++
		}
	}
	all := len(wa) + len(wb) - common
	if common < 5 || common*4 < all {
		return 0
	}
	return float64(common) / float64(all)
}

// mergeAdvPairSame says whether a cross finding may be the part finding filed again: it cites the part, and
// carries every quote the part finding carries.
func mergeAdvPairSame(part, cross mergeAdvPairFinding) bool {
	cites := false
	for _, c := range cross.Cited {
		cites = cites || c != "" && mergeAdvDeriveNumber(c) == mergeAdvDeriveNumber(part.Key)
	}
	has := map[string]bool{}
	for _, q := range cross.Quotes {
		has[q] = true
	}
	for _, q := range part.Quotes {
		cites = cites && has[q]
	}
	return cites
}

// mergeAdvPairCriticals counts the defects a part shard and a cross shard both filed as a CRITICAL, one note
// for each: the merged counts of CRITICAL and of prior-scope CRITICAL are each this much lower than the sums.
// A shard takes part only when all its CRITICALs are in prior scope. A finding is in one pair at most; a part
// finding takes the unpaired cross finding whose heading is closest, the first of equals.
func mergeAdvPairCriticals(shards []mergeAdvPairShard) (paired int, notes []string) {
	var parts, cross []mergeAdvPairFinding
	for _, s := range shards {
		c, _ := s.Parsed.Field("findings_critical")
		prior, _ := s.Parsed.Field("findings_critical_prior_scope")
		if n, ok := convNumber(c); !convDigits(c) || !ok || n == 0 || c != prior {
			continue
		}
		lines := mergeAdvLines(s.Data)
		for _, f := range s.Parsed.Findings {
			if f.Severity != "CRITICAL" {
				continue
			}
			x := mergeAdvPairFinding{Key: s.Key, Title: lines[f.Line-1], Cited: strings.Split(f.Cited, ","), Quotes: f.Quotes}
			if strings.HasPrefix(s.Key, "cross") {
				cross = append(cross, x)
			} else {
				parts = append(parts, x)
			}
		}
	}
	used := make([]bool, len(cross))
	for _, p := range parts {
		if len(p.Quotes) == 0 {
			continue
		}
		best, closest := -1, 0.0
		for i, x := range cross {
			if used[i] || !mergeAdvPairSame(p, x) {
				continue
			}
			if o := mergeAdvPairOverlap(p.Title, x.Title); o > closest {
				best, closest = i, o
			}
		}
		if best < 0 {
			continue
		}
		used[best] = true
		notes = append(notes, fmt.Sprintf(`NOTE: one CRITICAL filed twice is counted once: shard %s "%s" and shard %s "%s"`,
			p.Key, strings.TrimPrefix(p.Title, "### "), cross[best].Key, strings.TrimPrefix(cross[best].Title, "### ")))
	}
	return len(notes), notes
}
