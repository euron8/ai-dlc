package round

import (
	"strconv"
	"unicode/utf8"
)

// The rules that read a path's own words: the step word of a remediator's part, the gate and key of a review
// shard, and the name a target's join state is kept under. Every letter and separator is matched as a byte.

// waitDigits says whether s is one or more ASCII digits.
func waitDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// waitShaPlaces says whether every byte of s can stand in a review shard directory's sha: a digit, a to f in
// either case, or a byte of a letter that is not ASCII. A name that may be a review's is held to a review's checks.
func waitShaPlaces(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' || c >= 0x80) {
			return false
		}
	}
	return true
}

// waitBaseName is the text after the last slash.
func waitBaseName(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' {
			return p[i+1:]
		}
	}
	return p
}

// waitDirName is the text before the last slash; "" when there is none.
func waitDirName(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' {
			return p[:i]
		}
	}
	return ""
}

// waitCutLast cuts s at the last place sep stands: what is before it and what is after it.
func waitCutLast(s, sep string) (before, after string, found bool) {
	for i := len(s) - len(sep); i >= 0; i-- {
		if s[i:i+len(sep)] == sep {
			return s[:i], s[i+len(sep):], true
		}
	}
	return s, "", false
}

// waitHasDigitAfter says whether sep stands somewhere in s with an ASCII digit right after it.
func waitHasDigitAfter(s, sep string) bool {
	for i := 0; i+len(sep) < len(s); i++ {
		if s[i:i+len(sep)] == sep && s[i+len(sep)] >= '0' && s[i+len(sep)] <= '9' {
			return true
		}
	}
	return false
}

// waitHasSuffix says whether s closes with tail.
func waitHasSuffix(s, tail string) bool {
	return len(s) >= len(tail) && s[len(s)-len(tail):] == tail
}

// waitRepairStem is the step word inside a shard directory's NAME: the name without a closing `-repair`, or
// without a closing `-repair-p<digits>`. ok is false for any other name.
func waitRepairStem(name string) (stem string, ok bool) {
	if waitHasDigitAfter(name, "-repair-p") {
		// the part number is what follows the LAST -repair-p: anything but digits there is no part directory
		before, after, _ := waitCutLast(name, "-repair-p")
		if after == "" || waitDigits(after) {
			return before, true
		}
		return "", false
	}
	const tail = "-repair"
	if waitHasSuffix(name, tail) {
		return name[:len(name)-len(tail)], true
	}
	return "", false
}

// WaitStepWord is the step word the mark gives a remediator's part in the shard directory dir: the
// directory's name without `-repair` or `-repair-p<M>`. Any other name is returned as it is spelled. Slashes
// that close dir are not part of the name.
func WaitStepWord(dir string) string {
	for len(dir) > 1 && dir[len(dir)-1] == '/' {
		dir = dir[:len(dir)-1]
	}
	name := waitBaseName(dir)
	if stem, ok := waitRepairStem(name); ok {
		return stem
	}
	return name
}

// waitUnderSprintShards says whether dir closes with `/shards` and holds, before that, `/planning-artifacts/s`
// and a digit: a sprint's shard directory, however many directories stand between the two.
func waitUnderSprintShards(dir string) bool {
	const open, shards = "/planning-artifacts/s", "/shards"
	if !waitHasSuffix(dir, shards) {
		return false
	}
	return waitHasDigitAfter(dir[:len(dir)-len(shards)], open)
}

// waitPartWords reads the absolute path of a file as a remediator's part: a file `<shard>.md` in a directory
// `<step>-repair` or `<step>-repair-p<M>` that stands in `…/planning-artifacts/s<digit>…/shards`. ok is false
// for any other path, and for a part whose step word or shard word would be empty.
func waitPartWords(path string) (step, shard string, ok bool) {
	dir := waitDirName(path)
	name, shards := waitBaseName(dir), waitDirName(dir)
	if !waitUnderSprintShards(shards) {
		return "", "", false
	}
	step, ok = waitRepairStem(name)
	if !ok || step == "" {
		return "", "", false
	}
	file := waitBaseName(path)
	const md = ".md"
	if len(file) <= len(md) || file[len(file)-len(md):] != md {
		return "", "", false
	}
	return step, file[:len(file)-len(md)], true
}

// The two gates a review shard belongs to.
const (
	WaitGateCodeReview = "code-review"
	WaitGateQA         = "qa"
)

// waitReviewGate reads a directory's NAME as a review shard directory: `<idx>-code-review-<sha12>` or
// `<idx>-qa-validation-<sha12>`, with or without a closing `-p<digits>`, the sha twelve places that
// waitShaPlaces takes.
func waitReviewGate(name string) (gate string, ok bool) {
	stem := name
	if waitHasDigitAfter(name, "-p") {
		// the part number is what follows the LAST -p: anything but digits there keeps the whole name
		if before, after, _ := waitCutLast(name, "-p"); after == "" || waitDigits(after) {
			stem = before
		}
	}
	if _, last, _ := waitCutLast(stem, "-"); !waitShaPlaces(last) {
		return "", false
	}
	// twelve places close the name. A place is a byte, or a whole UTF-8 letter: a name that is a review
	// shard directory under either count is one.
	for _, mid := range []string{waitDropBytes(stem, 12), waitDropRunes(stem, 12)} {
		for _, g := range [][2]string{{"-code-review-", WaitGateCodeReview}, {"-qa-validation-", WaitGateQA}} {
			if mid != "" && waitHasSuffix(mid, g[0]) {
				return g[1], true
			}
		}
	}
	return "", false
}

// waitDropBytes is s without its last n bytes; "" when it is shorter. A stem that is exactly n long gives
// "", which closes with no gate word.
func waitDropBytes(s string, n int) string {
	if len(s) < n {
		return ""
	}
	return s[:len(s)-n]
}

// waitDropRunes is s without its last n UTF-8 letters; "" when it holds fewer, or bytes that are no letter.
func waitDropRunes(s string, n int) string {
	for ; n > 0; n-- {
		r, size := utf8.DecodeLastRuneInString(s)
		if size == 0 || r == utf8.RuneError && size == 1 {
			return ""
		}
		s = s[:len(s)-size]
	}
	return s
}

// waitOrdinal reads s as an ordinal of at most nine digits and gives it without leading zeros.
func waitOrdinal(s string) (norm string, ok bool) {
	if !waitDigits(s) || len(s) > 9 {
		return "", false
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return "", false
	}
	return strconv.Itoa(n), true
}

// waitReviewKey is the key of a review shard's file NAME: `<ordinal>.md` gives the ordinal as spelled,
// `cross.md` gives cross, `cross-<g>.md` gives cross-<g> with g written without leading zeros. ok is false
// for any other name.
func waitReviewKey(file string) (key string, ok bool) {
	const md = ".md"
	if len(file) <= len(md) || file[len(file)-len(md):] != md {
		return "", false
	}
	stem := file[:len(file)-len(md)]
	if stem == "cross" {
		return "cross", true
	}
	const cross = "cross-"
	if len(stem) >= len(cross) && stem[:len(cross)] == cross {
		g, ok := waitOrdinal(stem[len(cross):])
		if !ok {
			return "", false
		}
		return cross + g, true
	}
	if _, ok := waitOrdinal(stem); !ok {
		return "", false
	}
	return stem, true
}

// waitReviewKeySame says whether the shard word a caller typed names the key: an ordinal equals an ordinal of
// the same number however many zeros lead it, cross equals cross, cross-<g> equals cross-<g> of the same number.
func waitReviewKeySame(typed, key string) bool {
	const cross = "cross-"
	switch {
	case key == "cross":
		return typed == "cross"
	case len(key) > len(cross) && key[:len(cross)] == cross:
		if len(typed) <= len(cross) || typed[:len(cross)] != cross {
			return false
		}
		g, ok := waitOrdinal(typed[len(cross):])
		return ok && g == key[len(cross):]
	}
	t, ok := waitOrdinal(typed)
	k, _ := waitOrdinal(key)
	return ok && t == k
}

// WaitReviewShardKey reads a deliverable's path as a review shard: a file in a directory named
// `<idx>-code-review-<sha12>[-p<M>]` or `<idx>-qa-validation-<sha12>[-p<M>]`. It gives the gate and the shard
// word the mark writes as the marker's key: the file's own name without `.md`, a cross group without leading
// zeros. The mark takes that word, or the same number with zeros before it. ok is false for a path that is
// no review shard, and for a file in such a directory whose name is no shard name.
func WaitReviewShardKey(path string) (gate, key string, ok bool) {
	dir := waitDirName(path)
	if dir == "" {
		return "", "", false
	}
	gate, ok = waitReviewGate(waitBaseName(dir))
	if !ok {
		return "", "", false
	}
	key, ok = waitReviewKey(waitBaseName(path))
	if !ok {
		return "", "", false
	}
	return gate, key, true
}

// waitCksumTable is the table of the POSIX cksum polynomial.
var waitCksumTable = func() (t [256]uint32) {
	for i := range t {
		c := uint32(i) << 24
		for k := 0; k < 8; k++ {
			if c&0x80000000 != 0 {
				c = c<<1 ^ 0x04C11DB7
			} else {
				c <<= 1
			}
		}
		t[i] = c
	}
	return t
}()

// waitCksum is what the POSIX cksum tool prints for bytes given on its standard input: the checksum and the
// byte count, both in decimal.
func waitCksum(data []byte) (sum uint32, length int) {
	var c uint32
	for _, b := range data {
		c = c<<8 ^ waitCksumTable[byte(c>>24)^b]
	}
	for n := len(data); n != 0; n >>= 8 {
		c = c<<8 ^ waitCksumTable[byte(c>>24)^byte(n)]
	}
	return ^c, len(data)
}

// waitKey is the name a target's join state is kept under: an absolute target as it is spelled, a relative
// one with prefix before it; the checksum and the length written one after the other, the first sixteen
// characters. A join already armed on disk is found under the same name.
func waitKey(prefix, target string) string {
	name := target
	if target == "" || target[0] != '/' {
		name = prefix + target
	}
	sum, length := waitCksum([]byte(name))
	key := strconv.FormatUint(uint64(sum), 10) + strconv.Itoa(length)
	if len(key) > 16 {
		key = key[:16]
	}
	return key
}

// waitKeyPrefix is what stands before a relative target in its key: nothing when the caller stands at the
// root, the caller's place under the root and a slash when it stands below it, and the caller's whole place
// and a slash anywhere else. Both are given with their links resolved.
func waitKeyPrefix(cwd, root string) string {
	switch {
	case cwd == root:
		return ""
	case len(cwd) > len(root) && cwd[:len(root)] == root && cwd[len(root)] == '/':
		return cwd[len(root)+1:] + "/"
	}
	return cwd + "/"
}
