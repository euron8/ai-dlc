package derive

import (
	"strconv"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// The line-shift witness. A `grep -n` derivation whose matched text is unchanged goes stale when lines
// above the match move. The pull holds both trees, and for such a derivation it records one SHIFTED row:
// the digest of the recorded output and the digest of the matched text, numbers removed. A stale
// derivation is accepted as a pure line shift only when the latest such row for its file, its command and
// its recorded output carries the digest of the text the command matches NOW. A line range,
// `sed -n '<N>,<M>p' <file>`, prints no number, so its witness is the recorded text itself: its lines stand
// whole, in order, exactly once in the file.

// The forms a command's output can take that a shift can be read from.
const (
	shiftPlain   = "plain"   // <number>:<text>, or <file>:<number>:<text>
	shiftContext = "context" // -A, -B, -C: the marker after the number is : or -, and -- separates groups
	shiftCut     = "cut"     // `| cut -d: -f1`: the numbers alone; the text is the first segment's
	shiftLines   = "lines"   // a line range of one file
)

// A shiftShape is what the walk read of a command that a shift can be read from.
type shiftShape struct {
	Form string
	Seg  string // the segment whose output carries the text (plain, context, cut)
	File string // lines: the file
	From int    // lines: the first line asked for
	Want int    // lines: how many lines are asked for
}

var shiftRange = regexp.MustCompile(`^([0-9]{1,9})(,([0-9]{1,9}))?p$`)

// The options that change what a line carries or how lines are separated, and the colour options, whose
// escapes hide the number.
var shiftExcluded = []string{
	"-z", "--null", "--null-data", "-a", "--text", "-U", "--binary", "--binary-files", "-b", "--byte-offset",
	"-c", "--count", "-l", "--files-with-matches", "--name-only", "-L", "--files-without-match", "--heading",
	"--break", "-p", "--show-function", "-W", "--function-context", "--column", "--color", "--colour",
}

var shiftContextOpts = []string{"-A", "-B", "-C", "--after-context", "--before-context", "--context"}

func hasAny(have []string, want ...string) bool {
	for _, h := range have {
		if inList(want, h) {
			return true
		}
	}
	return false
}

// shiftForm reads the segments the walk just admitted: is this a command whose output is line numbers plus
// matched text, or a line range? It reads the option tokens the walk recorded, so a -n that is a value, or
// a word after --, is not the option.
func shiftForm(walks []segWalk) (shiftShape, bool) {
	var none shiftShape
	if len(walks) == 1 && walks[0].Cmd == "sed" {
		a := walks[0].Argv
		if len(a) != 4 || a[1] != "-n" || a[3] == "" || strings.HasPrefix(a[3], "-") {
			return none, false
		}
		// A glob character anywhere in it: the pattern can name another file in the other tree.
		if strings.ContainsAny(walks[0].Seg, "*?[") {
			return none, false
		}
		m := shiftRange.FindStringSubmatch(a[2])
		if m == nil {
			return none, false
		}
		from, _ := strconv.Atoi(m[1])
		to := from
		if m[3] != "" {
			to, _ = strconv.Atoi(m[3])
		}
		return shiftShape{Form: shiftLines, File: a[3], From: from, Want: to - from + 1}, true
	}
	if len(walks) != 1 && len(walks) != 2 {
		return none, false
	}
	first := walks[0]
	if !(first.Cmd == "grep" && first.Sub == "") && !(first.Cmd == "git" && first.Sub == "grep") {
		return none, false
	}
	if !hasAny(first.Opts, "-n", "--line-number") || hasAny(first.Opts, shiftExcluded...) {
		return none, false
	}
	form := shiftPlain
	if hasAny(first.Opts, shiftContextOpts...) {
		// Without file names two files read as one.
		if hasAny(first.Opts, "-h", "--no-filename") {
			return none, false
		}
		form = shiftContext
	}
	if len(walks) == 2 {
		cut := walks[1]
		if form != shiftPlain || cut.Cmd != "cut" || cut.Sub != "" || cut.Nops != 0 || len(cut.Vals) != 2 {
			return none, false
		}
		if !(cut.Vals[0] == "-d:" && cut.Vals[1] == "-f1") && !(cut.Vals[0] == "-f1" && cut.Vals[1] == "-d:") {
			return none, false
		}
		form = shiftCut
	}
	return shiftShape{Form: form, Seg: first.Seg}, true
}

var (
	shiftNumMark  = regexp.MustCompile(`^[0-9]+[:-]`)
	shiftNumFirst = regexp.MustCompile(`^[0-9]+:`)
	shiftNumIn    = regexp.MustCompile(`:[0-9]+:`)
)

// shiftStrip is the lines with each line's number removed. ok is false when a line carries none, or there
// is no line. Context output keeps its marker and its -- separators; a context line that opens with
// anything but a number (a file name, so several files) is refused.
func shiftStrip(form string, lines []string) (out []string, ok bool) {
	if len(lines) == 0 {
		return nil, false
	}
	for _, l := range lines {
		if form == shiftContext {
			if l == "--" {
				out = append(out, l)
				continue
			}
			m := shiftNumMark.FindString(l)
			if m == "" {
				return nil, false
			}
			out = append(out, l[len(m)-1:])
			continue
		}
		if m := shiftNumFirst.FindString(l); m != "" {
			out = append(out, l[len(m):])
			continue
		}
		loc := shiftNumIn.FindStringIndex(l)
		if loc == nil {
			return nil, false
		}
		out = append(out, l[:loc[0]+1]+l[loc[1]:])
	}
	return out, true
}

// shiftRows reads the record for one derivation: file is its path under the shift root, command its text
// with each tab a space, digest the digest of its recorded output, joined its recorded lines joined with a
// slash, each tab a space. shifted is the matched-text digest of the LATEST SHIFTED row for this file,
// this command and this recorded output; the row's own line number is not read. owed says an OWED row
// holds this very output as its recorded one, which proves the derivation once reproduced: a row cut at
// 160 columns is one of at least 160 bytes that opens the joined text.
func shiftRows(rows []record.OwedRow, file, command, digest, joined string) (shifted string, owed bool) {
	for _, r := range rows {
		if r.Kind != record.OwedKindShifted && r.Kind != record.OwedKindOwed {
			continue
		}
		if r.Command != command {
			continue
		}
		k := r.Key
		if i := strings.LastIndexByte(k, ':'); i >= 0 {
			k = k[:i]
		}
		if k != file {
			continue
		}
		if r.Kind == record.OwedKindShifted {
			if r.Recorded == digest {
				shifted = r.Actual
			}
		} else if r.Recorded == joined || (len(r.Recorded) >= 160 && strings.HasPrefix(joined, r.Recorded)) {
			owed = true
		}
	}
	return shifted, owed
}

// standsOnce says whether the lines stand together, whole and in order, exactly once in the file's lines.
func standsOnce(lines, file []string) bool {
	k := len(lines)
	hits := 0
	for i := 0; k > 0 && i+k <= len(file); i++ {
		j := 0
		for j < k && file[i+j] == lines[j] {
			j++
		}
		if j == k {
			hits++
		}
	}
	return hits == 1
}

var shiftHunk = regexp.MustCompile(`^([0-9]+)(,([0-9]+))?([acd])[0-9]+(,[0-9]+)?$`)

// shiftCarried reads a plain `diff` of the base tree's file against this tree's: true when the cited lines,
// from..to of the base file, are in no deleted or changed hunk and no hunk adds a line between two of them.
// A diff with no hunk is not a diff of two files that differ.
func shiftCarried(diff string, from, to int) bool {
	hunks, lost := 0, false
	for _, l := range textLines(diff) {
		m := shiftHunk.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		hunks++
		lo, _ := strconv.Atoi(m[1])
		hi := lo
		if m[3] != "" {
			hi, _ = strconv.Atoi(m[3])
		}
		if m[4] == "a" {
			if lo >= from && lo < to {
				lost = true
			}
		} else if lo <= to && hi >= from {
			lost = true
		}
	}
	return hunks > 0 && !lost
}
