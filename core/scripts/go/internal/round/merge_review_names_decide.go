package round

import (
	"fmt"
	"strconv"
	"strings"
)

// mergeReviewDigits says whether s is one or more decimal digits.
func mergeReviewDigits(s string) bool { return s != "" && strings.Trim(s, "0123456789") == "" }

// mergeReviewStoryIndexNamed says whether a story file's base name carries the story index: `story-<idx>.md`,
// or `story-<idx>-<slug>.md` whose slug does not open with a digit. The index is compared as it is spelled.
func mergeReviewStoryIndexNamed(base, idx string) bool {
	stem := "story-" + idx
	if base == stem+".md" {
		return true
	}
	slug, ok := strings.CutPrefix(base, stem+"-")
	if !ok || slug == "" || slug[0] >= '0' && slug[0] <= '9' {
		return false
	}
	return len(slug) > len(".md") && strings.HasSuffix(slug, ".md")
}

// mergeReviewIndexOK says whether idx is a story index: components joined by "-", each digits with at most one
// small letter after them; or, opening with a letter, any text with no "/", "." or white space.
func mergeReviewIndexOK(idx string) bool {
	if idx == "" {
		return false
	}
	if c := idx[0]; c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' {
		return !strings.ContainsAny(idx, "/. \t\n\v\f\r")
	}
	for _, c := range strings.Split(idx, "-") {
		if n := len(c); n > 0 && c[n-1] >= 'a' && c[n-1] <= 'z' {
			c = c[:n-1]
		}
		if !mergeReviewDigits(c) {
			return false
		}
	}
	return true
}

// mergeReviewSprintOf is the sprint number a slot directory names: its last component is `s` and digits.
func mergeReviewSprintOf(dir string) (sprint string, ok bool) {
	dir = strings.TrimSuffix(dir, "/")
	n, ok := strings.CutPrefix(dir[strings.LastIndexByte(dir, '/')+1:], "s")
	if !ok || !mergeReviewDigits(n) {
		return "", false
	}
	return n, true
}

// mergeReviewPassOK says whether s is a pass marker's number: 2 or more, with no leading zero.
func mergeReviewPassOK(s string) bool { return mergeReviewDigits(s) && s[0] != '0' && s != "1" }

// mergeReviewPassName is how a refusal names a pass; "" is the first one.
func mergeReviewPassName(pass string) string {
	if pass == "" {
		return "pass 1 (no marker)"
	}
	return "pass " + pass
}

// mergeReviewOrdinals is the ordinal range of one partition: 1 to Parts, written Width digits wide.
type mergeReviewOrdinals struct{ Parts, Width int }

// Norm is s as the partition writes that ordinal, "" for anything that is not digits within the range.
func (o mergeReviewOrdinals) Norm(s string) string {
	if !mergeReviewDigits(s) {
		return ""
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > o.Parts {
		return ""
	}
	return fmt.Sprintf("%0*d", o.Width, n)
}

// mergeReviewCross is the shape of the cross shards a set delivered. Keys names every cross shard in group
// order; First is the one that runs the suite and the replays; Groups is how many there are.
type mergeReviewCross struct {
	Keys   []string
	First  string
	Groups int
}

// mergeReviewCrossShape is the delivered shape: one cross shard whatever the group table says, or the table's
// own keys.
func mergeReviewCrossShape(lone bool, table []string) mergeReviewCross {
	if lone {
		return mergeReviewCross{Keys: []string{"cross"}, First: "cross", Groups: 1}
	}
	c := mergeReviewCross{Keys: table, Groups: len(table)}
	if len(table) > 0 {
		c.First = table[0]
	}
	return c
}

// mergeReviewIsCross says whether a shard key is a cross shard's.
func mergeReviewIsCross(key string) bool { return key == "cross" || strings.HasPrefix(key, "cross-") }

// Why a file name has no shard key.
const (
	mergeReviewKeyOK      = 0
	mergeReviewKeyNoShard = 1 // it is not a shard's name
	mergeReviewKeyOutside = 2 // its ordinal is outside the partition
)

// mergeReviewKeyOf is the shard key a base name spells: `<ordinal>.md`, `cross.md` or `cross-<g>.md`.
func mergeReviewKeyOf(base string, o mergeReviewOrdinals) (key string, why int) {
	name, ok := strings.CutSuffix(base, ".md")
	if !ok {
		return "", mergeReviewKeyNoShard
	}
	if name == "cross" {
		return "cross", mergeReviewKeyOK
	}
	if g, ok := strings.CutPrefix(name, "cross-"); ok {
		if !mergeReviewDigits(g) || len(g) > 9 {
			return "", mergeReviewKeyNoShard
		}
		return "cross-" + mergeAdvNumber(g), mergeReviewKeyOK
	}
	if !mergeReviewDigits(name) {
		return "", mergeReviewKeyNoShard
	}
	if key = o.Norm(name); key == "" {
		return "", mergeReviewKeyOutside
	}
	return key, mergeReviewKeyOK
}

// mergeReviewKeyRefusal is the refusal for a path mergeReviewKeyOf gave no key.
func mergeReviewKeyRefusal(why int, path string, o mergeReviewOrdinals) *mergeReviewRefusal {
	if why == mergeReviewKeyOutside {
		name := strings.TrimSuffix(path[strings.LastIndexByte(path, '/')+1:], ".md")
		return mergeReviewRefuse("lead", fmt.Sprintf("%s names ordinal %s, outside 1..%d", path, name, o.Parts))
	}
	return mergeReviewRefuse("lead", path+" is not a shard name (<ordinal>.md, cross.md or cross-<g>.md)")
}
