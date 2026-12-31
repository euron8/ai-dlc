package shard

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/record"

	"ai-dlc/internal/base"
)

// PartDefaultMinFiles is the number of counted files a diff must have to be partitioned when neither the option
// nor the environment says otherwise.
const PartDefaultMinFiles = 8

const (
	partDiffDefaultMaxParts = 4
	partDiffMostParts       = 64
	partDiffMinFilesEnv     = "AI_DLC_REVIEW_SHARD_MIN_FILES"
	partDiffMapUsage        = "<worktree> <base> <sha> [--min-files N] [--max-parts K] [--shard-dir <d>] [--exclude-captures <f>] [--narrow-from <f>]"
)

// PartDiffOptions is what the diff map is asked. The numbers are text because a bad one is refused by its text.
type PartDiffOptions struct {
	Worktree, Base, Sha string
	MinFiles            string // "" with MinFilesSet false: the environment, then PartDefaultMinFiles
	MinFilesSet         bool
	MaxParts            string // "": 4
	ShardDir            string // "": no manifest is written
	Captures            string // the captures list, when CapturesSet
	CapturesSet         bool
	NarrowFrom          string // "": not narrowed
}

// partDiffArgs reads the verb's arguments. refusal is "" when they are complete.
func partDiffArgs(args []string) (o PartDiffOptions, refusal string) {
	for len(args) > 0 {
		a := args[0]
		args = args[1:]
		if !strings.HasPrefix(a, "--") {
			switch {
			case o.Worktree == "":
				o.Worktree = a
			case o.Base == "":
				o.Base = a
			case o.Sha == "":
				o.Sha = a
			default:
				return o, "unexpected argument " + a
			}
			continue
		}
		value, given := "", len(args) > 0
		if given {
			value = args[0]
		}
		need := "a value"
		switch a {
		case "--narrow-from":
			need = "the pass M-1 review file"
			given = given && value != ""
			o.NarrowFrom = value
		case "--min-files":
			o.MinFiles, o.MinFilesSet = value, true
		case "--max-parts":
			o.MaxParts = value
		case "--shard-dir":
			o.ShardDir = value
		case "--exclude-captures":
			need = "a file"
			o.Captures, o.CapturesSet = value, true
		default:
			return o, "unknown flag " + a
		}
		if !given {
			return o, a + " needs " + need
		}
		args = args[1:]
	}
	if o.Worktree == "" || o.Base == "" || o.Sha == "" {
		return o, "usage: " + PartDiffMapVerb + " " + partDiffMapUsage
	}
	return o, ""
}

// partDiffLimits is the two numbers a map is made with, and where the threshold came from.
type partDiffLimits struct {
	MinFiles, MaxParts int
	Source             string
}

// partDiffLimitsOf reads the threshold (the option, else the environment, else the default) and the part cap.
func partDiffLimitsOf(o PartDiffOptions, env string) (l partDiffLimits, refusal string) {
	text := strconv.Itoa(PartDefaultMinFiles)
	l.Source = "the built-in default; " + partDiffMinFilesEnv + " overrides it, 0 turns sharding off"
	switch {
	case o.MinFilesSet:
		text, l.Source = o.MinFiles, "--min-files"
	case env != "":
		text, l.Source = env, partDiffMinFilesEnv
	}
	if !partDiffDigits(text) {
		return l, fmt.Sprintf("%s '%s' is not a non-negative integer (0 turns review sharding off)", l.Source, text)
	}
	if len(text) > 9 {
		return l, fmt.Sprintf("%s '%s' is longer than 9 digits; shell arithmetic would wrap it", l.Source, text)
	}
	l.MinFiles, _ = strconv.Atoi(text)
	most := o.MaxParts
	if most == "" {
		most = strconv.Itoa(partDiffDefaultMaxParts)
	}
	if !partDiffDigits(most) {
		return l, fmt.Sprintf("--max-parts '%s' is not an integer", most)
	}
	if len(most) > 9 {
		return l, fmt.Sprintf("--max-parts '%s' is longer than 9 digits; shell arithmetic would wrap it", most)
	}
	l.MaxParts, _ = strconv.Atoi(most)
	if l.MaxParts < 2 {
		return l, fmt.Sprintf("--max-parts %d is below 2; a one-part review is SERIAL, not a partition", l.MaxParts)
	}
	if l.MaxParts > partDiffMostParts {
		return l, fmt.Sprintf("--max-parts %d is above %d; the packer loops to K", l.MaxParts, partDiffMostParts)
	}
	return l, ""
}

func partDiffDigits(s string) bool { return s != "" && strings.Trim(s, "0123456789") == "" }

// partDiffHex says whether s holds lowercase hex digits and nothing else; "" does.
func partDiffHex(s string) bool { return strings.Trim(s, "0123456789abcdef") == "" }

// partDiffShaFault is why a frozen sha is not a full object name; "" when it is one.
func partDiffShaFault(sha string) string {
	if !partDiffHex(sha) {
		return fmt.Sprintf("frozen sha '%s' is not a full lowercase hex object name", sha)
	}
	if len(sha) != 40 && len(sha) != 64 {
		return fmt.Sprintf("frozen sha '%s' is %d characters; the freeze is pinned to a FULL object name (40 or 64)", sha, len(sha))
	}
	return ""
}

// partDiffLines is a text's lines without their newlines. A last line with no newline is a line.
func partDiffLines(data []byte) []string {
	s := strings.TrimSuffix(string(data), "\n")
	if s == "" && len(data) == 0 {
		return nil
	}
	return strings.Split(s, "\n")
}

// partDiffFilled is how many of the lines are not empty.
func partDiffFilled(lines []string) (n int) {
	for _, l := range lines {
		if l != "" {
			n++
		}
	}
	return n
}

func partDiffFirstLine(b []byte) string {
	l, _, _ := strings.Cut(string(b), "\n")
	return l
}

// partDiffUnderRoot says whether a path is a pipeline artifact: a scan root or anything below one.
func partDiffUnderRoot(roots []string, p string) bool {
	for _, r := range roots {
		if r == "" {
			continue
		}
		r = strings.TrimRight(r, "/")
		if p == r || strings.HasPrefix(p, r+"/") {
			return true
		}
	}
	return false
}

// partDiffReviewable reads `git diff --numstat` output: the reviewable files, how many files the diff has, and
// the first path git had to quote, which is never read as a path.
func partDiffReviewable(numstat []byte, roots []string) (files []partDiffFile, all int, quoted string) {
	lines := partDiffLines(numstat)
	for _, l := range lines {
		f := strings.SplitN(l, "\t", 3)
		if len(f) < 3 || f[2] == "" {
			continue
		}
		if f[2][0] == '"' {
			return nil, 0, f[2]
		}
		if partDiffUnderRoot(roots, f[2]) {
			continue
		}
		n := 0
		for _, c := range f[:2] {
			if partDiffDigits(c) { // a binary file has `-`
				v, _ := strconv.Atoi(c)
				n += v
			}
		}
		files = append(files, partDiffFile{Path: f[2], Weight: max(n, 1)})
	}
	return files, partDiffFilled(lines), ""
}

// partDiffCaptures is the captures list as a set.
func partDiffCaptures(data []byte) map[string]bool {
	set := map[string]bool{}
	for _, l := range partDiffLines(data) {
		if l = strings.TrimSuffix(l, "\r"); l != "" {
			set[l] = true
		}
	}
	return set
}

// partDiffCited is how many of the files the captures list names. It lowers the count held to the threshold and
// nothing else: a merge makes the map again without the list, so the files stay in the map.
func partDiffCited(files []partDiffFile, captures map[string]bool) (n int) {
	for _, f := range files {
		if captures[f.Path] {
			n++
		}
	}
	return n
}

// partDiffThreshold is why a diff is too small to partition; "" when it is not.
func partDiffThreshold(l partDiffLimits, reviewable, all, cited int, listed bool) string {
	if l.MinFiles == 0 {
		return fmt.Sprintf("review sharding is disabled -- %s is 0", l.Source)
	}
	counted, note := reviewable, ""
	if listed {
		counted -= cited
		note = fmt.Sprintf(", %d cited capture(s) not counted", cited)
	}
	have := fmt.Sprintf("%d reviewable file(s) (%d in the diff, scan roots excluded%s)", counted, all, note)
	if listed && counted <= 1 {
		return have + "; a review of at most one counted file is never sharded, whatever the threshold"
	}
	if counted < l.MinFiles {
		return fmt.Sprintf("%s, below the threshold of %d (%s)", have, l.MinFiles, l.Source)
	}
	return ""
}

// partDiffFiles is the files of a diff that a map is made of. With stopped true there is no map and stop is the
// answer: a path git had to quote, or a diff the threshold keeps whole. listed says that a captures list was given.
func partDiffFiles(numstat []byte, roots []string, l partDiffLimits, captures map[string]bool, listed bool) (files []partDiffFile, stop PartDiffAnswer, stopped bool) {
	files, all, quoted := partDiffReviewable(numstat, roots)
	if quoted != "" {
		return nil, partDiffNo(1, "the diff names a path git had to quote (%s); a quoted path is never parsed", base.ShownName(quoted)), true
	}
	if why := partDiffThreshold(l, len(files), all, partDiffCited(files, captures), listed); why != "" {
		return nil, PartDiffAnswer{Serial: why}, true
	}
	return files, PartDiffAnswer{}, false
}

// partDiffPartition is the map of the files in at most k parts, or why one reviewer takes them whole: they do not
// partition, or no shard line can carry a key.
func partDiffPartition(files []partDiffFile, residue []string, k int) (rows []record.PartDiffRow, serial string) {
	if rows, serial = partDiffSet(files, residue, k); serial == "" {
		serial = partDiffKeyFault(rows)
	}
	return rows, serial
}

// partDiffNarrow splits the reviewable files into the named ones and the residue. ok is false when some file
// would be in neither or in both, or a named path is not a reviewable file.
func partDiffNarrow(files []partDiffFile, named []string) (in []partDiffFile, residue []string, ok bool) {
	want := map[string]bool{}
	for _, p := range named {
		want[p] = true
	}
	var all, inPaths []string
	for _, f := range files {
		all = append(all, f.Path)
		if want[f.Path] {
			in, inPaths = append(in, f), append(inPaths, f.Path)
		} else {
			residue = append(residue, f.Path)
		}
	}
	return in, residue, len(in) == len(named) && partRouteConserved(inPaths, residue, all)
}

// partDiffNarrowTooWide is why a narrowed map is refused for needing more reviewers than the whole delta, where
// a map that does not partition needs one; "" when it does not.
func partDiffNarrowTooWide(prior string, narrowed, whole int, wholeSerial bool) string {
	if wholeSerial {
		whole = 1
	}
	if narrowed <= whole {
		return ""
	}
	return fmt.Sprintf("--narrow-from %s: the narrowed map would need more reviewers than the full delta map (%d parts against %d); run the un-narrowed partition", base.ShownName(prior), narrowed, whole)
}
