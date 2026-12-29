package update

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

// The statuses of ClassifyCoreDrift. A file that is the base's own gives no row.
const (
	ClassifyCoreAtTheirs    = "CORE-AT-THEIRS"
	ClassifyCoreAtSelf      = "CORE-AT-SELF-UPDATE"
	ClassifyCoreSubstituted = "CORE-TEMPLATE-SUBSTITUTED"
	ClassifyCoreCarried     = "CORE-MACHINERY-CARRIED"
	ClassifyCoreAbsorbed    = "HARD-CORE-DRIFT-ABSORBED"
	ClassifyCoreBehind      = "HARD-CORE-BEHIND"
	ClassifyCoreDrifted     = "HARD-UNREGISTERED-CORE-DRIFT"
)

// classifyDriftScans says whether a core file is one whose installed copy the project never edits in place.
func classifyDriftScans(core string) bool {
	under, kind := false, false
	for _, dir := range []string{"core/skills/ai-dlc/", "core/skills/ai-dlc-setup/", "core/team-roles/", "core/hooks/", "core/schemas/"} {
		under = under || strings.HasPrefix(core, dir)
	}
	for _, end := range []string{".md", ".sh", ".json"} {
		kind = kind || strings.HasSuffix(core, end)
	}
	return under && kind
}

// classifyNoText says one of the texts holds a NUL byte or a byte that is no UTF-8. The shell compares no lines of
// the first and, in a UTF-8 locale, stops at the second.
func classifyNoText(texts ...[]byte) bool {
	return slices.ContainsFunc(texts, func(t []byte) bool { return bytes.IndexByte(t, 0) >= 0 || !utf8.Valid(t) })
}

// classifyOnlySetup says every changed place is one setup fills in: inside a sited range of the base's text, or a
// place the token rule lets pass.
func classifyOnlySetup(blocks []ClassifyBlock, ranges [][2]int) bool {
	if len(blocks) == 0 {
		return false
	}
	return !slices.ContainsFunc(blocks, func(b ClassifyBlock) bool {
		return !classifySitedBlock(b, ranges) && !classifyTokenExempt([]ClassifyBlock{b})
	})
}

func classifySitedBlock(b ClassifyBlock, ranges [][2]int) bool {
	last := b.AFirst + max(len(b.A), 1) - 1
	return slices.ContainsFunc(ranges, func(r [2]int) bool { return b.AFirst >= r[0] && last <= r[1] })
}

// classifyUnexplained is the sentence on the project's lines that stand where setup fills in a value and are more than
// the values explain; "" for none. Such a place passes, so this is the last word on them before a write. Which line of
// a place is the project's own cannot be told, so all of the place is named.
func classifyUnexplained(blocks []ClassifyBlock, ranges [][2]int) string {
	var at, gone []string
	for _, b := range blocks {
		switch {
		case len(b.B) == 0 && !classifySitedBlock(b, ranges):
			gone = append(gone, fmt.Sprint(b.AFirst))
		case len(b.B) == 0 || classifySitedBlock(b, ranges) || classifyTokenStrict([]ClassifyBlock{b}):
		case len(b.B) == 1:
			at = append(at, fmt.Sprint(b.BFirst))
		default:
			at = append(at, fmt.Sprintf("%d-%d", b.BFirst, b.BFirst+len(b.B)-1))
		}
	}
	said := ""
	if gone != nil {
		said = ". Your copy has none of what the release holds from its line " + strings.Join(gone, ", ") + ", and an update that writes " +
			"this file puts it back. If you took it away on purpose, refile that as an overrides/ entry first"
	}
	if at == nil {
		return said
	}
	return said + ". Your copy holds more than setup's values at line " + strings.Join(at, ", ") + ", and an update that writes this file " +
		"overwrites it. If any of that is yours, refile it as an overrides/ entry first"
}

// classifyAbsorbed says whether theirs took over the lines the project added: 3 of them or more, and a tenth.
// Of a carried file, which another row already hands over, it must be all of them. Only lines longer than 24
// count; where bytes and characters disagree on that, both counts must say so, because the row says "revert".
func classifyAbsorbed(ours, from, theirs []byte, carried bool) (hits, total int, yes bool) {
	in, there := map[string]bool{}, map[string]bool{}
	for _, l := range classifyTrimmed(from) {
		in[l] = true
	}
	for _, l := range classifyTrimmed(theirs) {
		there[l] = true
	}
	count := func(size func(string) int) (hits, total int, yes bool) {
		seen := map[string]bool{}
		for _, l := range classifyTrimmed(ours) {
			if size(l) <= 24 || in[l] || seen[l] {
				continue
			}
			seen[l] = true
			total++
			if there[l] {
				hits++
			}
		}
		return hits, total, hits >= 3 && hits*100/total >= 10 && (!carried || hits == total)
	}
	_, _, byBytes := count(func(l string) int { return len(l) })
	hits, total, yes = count(utf8.RuneCountInString)
	return hits, total, yes && byBytes
}

func classifyTrimmed(text []byte) (out []string) {
	for _, l := range strings.Split(string(text), "\n") {
		out = append(out, base.TrimSpaceC(l))
	}
	return out
}

// classifyLines is the lines of a text, each with its newline, so that a last line without one is another line.
func classifyLines(text []byte) []string {
	lines := strings.SplitAfter(string(text), "\n")
	if lines[len(lines)-1] == "" {
		return lines[:len(lines)-1]
	}
	return lines
}

// classifyDistance is the least number of lines to take away and to add to make b of a: as many as the blocks of
// ClassifyBlocks hold, counted without a process. When it is below or more, the answer is below.
func classifyDistance(a, b []string, below int) int {
	for len(a) > 0 && len(b) > 0 && a[0] == b[0] {
		a, b = a[1:], b[1:]
	}
	for len(a) > 0 && len(b) > 0 && a[len(a)-1] == b[len(b)-1] {
		a, b = a[:len(a)-1], b[:len(b)-1]
	}
	n, m := len(a), len(b)
	if below = min(below, n+m); below <= 0 {
		return 0
	}
	// far[k+below] is the furthest line of a reached after d changes, on the diagonal where the line of a less the
	// line of b is k (Myers).
	far := make([]int, 2*below+1)
	for d := 0; d < below; d++ {
		for k := -d; k <= d; k += 2 {
			i, x := k+below, 0
			switch {
			case d == 0:
			case k == -d || k != d && far[i-1] < far[i+1]:
				x = far[i+1]
			default:
				x = far[i-1] + 1
			}
			for x < n && x-k < m && a[x] == b[x-k] {
				x++
			}
			if far[i] = x; x >= n && x-k >= m {
				return d
			}
		}
	}
	return below
}

// classifyPast is one commit before the base that touched a file.
type classifyPast struct{ Commit, Short, Date string }

func classifyPastParse(out string) (past []classifyPast, ok bool) {
	for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		if line == "" {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 3 || !distIsID(f[0]) || f[1] == "" || f[2] == "" {
			return nil, false
		}
		past = append(past, classifyPast{f[0], f[1], f[2]})
	}
	return past, true
}

// classifyBatchParse reads n answers of git cat-file --batch: a file's bytes, or nil for one that is not there.
func classifyBatchParse(out []byte, n int) (texts [][]byte, ok bool) {
	for ; n > 0; n-- {
		head, rest, found := bytes.Cut(out, []byte("\n"))
		if !found {
			return nil, false
		}
		if bytes.HasSuffix(head, []byte(" missing")) {
			texts, out = append(texts, nil), rest
			continue
		}
		f := strings.Split(string(head), " ")
		if len(f) != 3 || !distIsID(f[0]) || f[1] != "blob" {
			return nil, false
		}
		size, err := strconv.Atoi(f[2])
		if err != nil || size < 0 || len(rest) <= size || rest[size] != '\n' {
			return nil, false
		}
		texts, out = append(texts, rest[:size:size]), rest[size+1:]
	}
	return texts, len(out) == 0
}

// classifyShowTo is the command that writes one release's copy of a file over the project's.
func classifyShowTo(r ClassifyRefs, core, project string) string {
	return "git -C " + nextQuote(r.Dist.Dir()) + " show " + nextQuote(r.Theirs+":"+core) + " > " + nextQuote(project)
}

// classifyRevertCost is what a remedy that writes a release's copy over the project's takes with it, for a file that
// setup fills values into; "" for any other.
func classifyRevertCost(core string) string {
	if !slices.Contains(ClassifySited(), core) {
		return ""
	}
	return " A REVERT HERE ALSO DELETES THE VALUES THAT SETUP FILLED IN: a release's copy has {token}s in their place. Note each value before " +
		"it, and put each back in its place right after it, as .claude/skills/ai-dlc-update/mask-reinject.md says."
}

// classifyTakeOut is the way to lose no value, for a file whose text is a release's but for a few lines.
func classifyTakeOut(core string) string {
	if !slices.Contains(ClassifySited(), core) {
		return ""
	}
	return " To lose none: when only a few lines of it are neither the release's nor values, deal with those lines by hand and write no copy over the file."
}

func classifyAbsorbedText(r ClassifyRefs, core, project string, hits, total int) string {
	return fmt.Sprintf("UPSTREAM ABSORBED THIS. %d of %d lines this project added (absent from core at %s) are PRESENT in core at %s. "+
		"The remedy is a REVERT, not an override: core now carries it.%s Confirm the upstream version covers your delta, then, from the "+
		"project root: `%s`. This still blocks because a revert DELETES text and only you can confirm nothing was lost.",
		hits, total, r.Base, r.Theirs, classifyRevertCost(core)+classifyTakeOut(core), classifyShowTo(r, core, project))
}

func classifyBehindText(r ClassifyRefs, core, project string, p classifyPast, near, far int, there bool) string {
	remedy := "TAKE THEIRS, from the project root: `" + classifyShowTo(r, core, project) + "`."
	cost := classifyRevertCost(core)
	if !there { // the command would empty the file and write nothing
		remedy = "to delete it: core at " + r.Theirs + " no longer has this file."
		cost = ""
	}
	read := "git -C " + nextQuote(r.Dist.Dir()) + " show " + nextQuote(p.Short+":"+core) + " | diff - " + nextQuote(project)
	return fmt.Sprintf("NOT A FORK: THIS COPY IS STALE. It differs from core@%s by %d lines, but from %s (%s), an ancestor of your own "+
		"base, by only %d. The gap is upstream's change since %s, which this file never took: a file excluded from apply freezes while the "+
		"stamp advances.%s The remedy is %s This still blocks because the %d-line residual against %s "+
		"IS yours: read it first (`%s`) and confirm nothing in it is still wanted.",
		r.Base, far, p.Short, p.Date, near, p.Date, cost, remedy, near, p.Short, read)
}
