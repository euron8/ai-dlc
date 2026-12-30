package state

import (
	"bytes"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The words a file's line opens with.
const (
	reviewVerdictsPass = "PASS"
	reviewVerdictsFail = "FAIL"
)

// reviewVerdictsSets is, for each gate, the value a review file must hold to pass it.
var reviewVerdictsSets = map[string][]string{
	"1": {"APPROVED"},
	"2": {"PASS"},
}

// reviewVerdictsInGate says whether a value passes a gate; for "both" it must pass the two.
func reviewVerdictsInGate(value, gate string) bool {
	if gate == "both" {
		return reviewVerdictsInGate(value, "1") && reviewVerdictsInGate(value, "2")
	}
	for _, v := range reviewVerdictsSets[gate] {
		if v == value {
			return true
		}
	}
	return false
}

// reviewVerdictsArgs reads a call. problem says what is wrong with it.
func reviewVerdictsArgs(args []string) (gate string, files []string, problem string) {
	gate = "1"
options:
	for len(args) > 0 {
		switch a := args[0]; {
		case a == "--gate":
			if len(args) == 1 {
				return "", nil, "--gate takes 1, 2 or both"
			}
			gate, args = args[1], args[2:]
		case a == "--":
			args = args[1:]
			break options
		case strings.HasPrefix(a, "-"):
			return "", nil, fmt.Sprintf("unknown option %q", a)
		default:
			break options
		}
	}
	if gate != "1" && gate != "2" && gate != "both" {
		return "", nil, "--gate takes 1, 2 or both"
	}
	if len(args) == 0 {
		return "", nil, "no review file given"
	}
	if problem = reviewHyphen(args); problem != "" {
		return "", nil, problem
	}
	return gate, args, ""
}

// reviewVerdictsSpaced says whether a path holds white space. The printed line has a space between its parts, so
// such a path is refused.
func reviewVerdictsSpaced(path string) bool { return strings.ContainsAny(path, base.SpacesC) }

// The verdict line's grammar: marks and blanks, at most one word, `verdict` or `decision` in any letter case, marks
// and blanks, then the end or a colon and anything. Blanks and letters are ASCII.
//
// reviewVerdictsWide is the same line with the blanks and the case twins outside ASCII let in. A line only it
// matches looks like a verdict line and is none; a file that holds one fails, so it cannot hide a second verdict.
var (
	reviewVerdictsLine = reviewVerdictsPattern("", "", "", "")
	reviewVerdictsWide = reviewVerdictsPattern(`\x{85}\x{A0}\x{1680}\x{180E}\x{2000}-\x{200A}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}`,
		`\x{130}\x{131}\x{17F}\x{212A}`, `\x{130}\x{131}`, `\x{17F}`)
)

func reviewVerdictsPattern(blank, letter, i, s string) *regexp.Regexp {
	b := ` \t\v\f\r` + blank
	is := `[iI` + i + `]`
	return regexp.MustCompile(`^[-#*` + b + `]*([A-Za-z` + letter + `][A-Za-z` + letter + `-]*[` + b + `]+)?` +
		`([vV][eE][rR][dD]` + is + `[cC][tT]|[dD][eE][cC]` + is + `[sS` + s + `]` + is + `[oO][nN])[*` + b + `]*(:.*)?$`)
}

// reviewVerdictsValue is the value a text opens with, after spaces and stars: its run of capital letters and
// underscores when a space, one of . , ( ) * or the end follows, otherwise the whole text up to the first blank.
func reviewVerdictsValue(text string) string {
	text = strings.TrimLeft(text, " *")
	run := len(text) - len(strings.TrimLeft(text, "ABCDEFGHIJKLMNOPQRSTUVWXYZ_"))
	if run > 0 && (run == len(text) || strings.IndexByte(" .,()*", text[run]) >= 0) {
		return text[:run]
	}
	if i := strings.IndexAny(text, base.SpacesC); i >= 0 {
		return text[:i]
	}
	return text
}

// reviewVerdictsRead is the value of every verdict line, in order: what follows the line's first colon, or, with
// nothing there, the next line that is not blank. An empty value is a verdict line that gives none. problem names
// the first line that is a verdict line but for a character outside ASCII, or that a verdict is read from and is not
// valid UTF-8.
func reviewVerdictsRead(data []byte) (values []string, problem string) {
	lines := strings.Split(string(data), "\n")
	for n, line := range lines {
		if !reviewVerdictsLine.MatchString(line) {
			if reviewVerdictsWide.MatchString(line) {
				return nil, fmt.Sprintf("line %d is a verdict line but for a character outside ASCII", n+1)
			}
			continue
		}
		at := n // the line the value stands on
		_, rest, _ := strings.Cut(line, ":")
		if strings.TrimLeft(rest, " *") == "" {
			rest = ""
			for i := n + 1; i < len(lines); i++ {
				if base.TrimSpaceC(lines[i]) != "" {
					at, rest = i, lines[i]
					break
				}
			}
		}
		if !utf8.ValidString(rest) {
			return nil, fmt.Sprintf("line %d gives a verdict and is not valid UTF-8", at+1)
		}
		values = append(values, reviewVerdictsValue(rest))
	}
	return values, ""
}

// reviewVerdictsJudge reads a review file's one verdict against a gate. reason is empty when it passes.
func reviewVerdictsJudge(data []byte, gate string) (value, reason string) {
	if bytes.IndexByte(data, 0) >= 0 {
		return "", "holds a NUL byte and is not text"
	}
	values, problem := reviewVerdictsRead(data)
	if problem != "" {
		return "", problem
	}
	if len(values) == 0 {
		return "", "zero verdict lines"
	}
	for _, v := range values {
		if v == "" {
			return "", "a verdict line gives no value"
		}
	}
	for _, v := range values[1:] {
		if v != values[0] {
			return "", "two verdict lines read different values"
		}
	}
	if !reviewVerdictsInGate(values[0], gate) {
		return "", fmt.Sprintf("value '%s' is not in the gate %s set", values[0], gate)
	}
	return values[0], ""
}

// reviewVerdictsPassFile is one pass of a review: its file and its number. Unnumbered is a file beside the one named that
// has no "-p<M>": it is the pass before pass 2, and is never read in place of another file.
type reviewVerdictsPassFile struct {
	Path       string
	Number     *big.Int
	Unnumbered bool
}

// reviewVerdictsSplit is a path's directory and last name.
func reviewVerdictsSplit(path string) (dir, name string) {
	i := strings.LastIndexByte(path, '/')
	if i < 0 {
		return ".", path
	}
	if dir = strings.TrimRight(path[:i], "/"); dir == "" {
		dir = "/"
	}
	return dir, path[i+1:]
}

// reviewVerdictsNumber is the number a name without its .md ends in after its last "-p", and where that "-p" is.
func reviewVerdictsNumber(stem string) (n *big.Int, at int, ok bool) {
	at = strings.LastIndex(stem, "-p")
	if at < 0 || at+2 == len(stem) || strings.Trim(stem[at+2:], "0123456789") != "" {
		return nil, 0, false
	}
	n, ok = new(big.Int).SetString(stem[at+2:], 10)
	return n, at, ok
}

// reviewVerdictsUnclear says whether a path's name can be read as two passes: its number has a leading zero, or it ends
// in a "-p" with no number after an earlier "-p<digit>".
func reviewVerdictsUnclear(path string) bool {
	_, name := reviewVerdictsSplit(path)
	stem := strings.TrimSuffix(name, ".md")
	_, at, ok := reviewVerdictsNumber(stem)
	if before, bare := strings.CutSuffix(stem, "-p"); bare {
		for i := 0; i+2 < len(before); i++ {
			if before[i:i+2] == "-p" && before[i+2] >= '0' && before[i+2] <= '9' {
				return true
			}
		}
	}
	return ok && len(stem) > at+len("-p0") && stem[at+len("-p")] == '0'
}

// reviewVerdictsListed says whether the names a directory holds have the last name of a path, byte for byte.
func reviewVerdictsListed(path string, names []string) bool {
	_, name := reviewVerdictsSplit(path)
	return slices.Contains(names, name)
}

// reviewVerdictsUnlisted is every path another pass of the review could have that the directory does not list byte for
// byte: the one with no number, and one for each number a listed name ends in. A volume that takes two spellings for
// one name answers for such a path.
func reviewVerdictsUnlisted(path string, names []string) (out []string) {
	dir, name := reviewVerdictsSplit(path)
	stem := name
	if name != ".md" {
		stem = strings.TrimSuffix(name, ".md")
	}
	if _, at, ok := reviewVerdictsNumber(stem); ok {
		stem = stem[:at]
	}
	try := []string{stem + ".md"}
	for _, n := range names {
		i := len(n) - len(".md")
		if i < 0 || !base.EqualFoldASCII(n[i:], ".md") {
			continue
		}
		if digits := n[len(strings.TrimRight(n[:i], "0123456789")):i]; digits != "" {
			try = append(try, stem+"-p"+digits+".md")
		}
	}
	for _, t := range try {
		if p := dir + "/" + t; !slices.Contains(names, t) && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// reviewVerdictsPasses is every pass of the review a path names: the path itself first, then the others among the
// names its directory holds, in their order. The file with no "-p<M>" is pass 1.
func reviewVerdictsPasses(path string, names []string) []reviewVerdictsPassFile {
	dir, name := reviewVerdictsSplit(path)
	stem := name
	if name != ".md" {
		stem = strings.TrimSuffix(name, ".md")
	}
	number := big.NewInt(1)
	if n, at, ok := reviewVerdictsNumber(stem); ok {
		stem, number = stem[:at], n
	}
	out := []reviewVerdictsPassFile{{Path: path, Number: number}}
	for _, other := range names {
		if other == name {
			continue
		}
		if other == stem+".md" {
			out = append(out, reviewVerdictsPassFile{Path: dir + "/" + other, Number: big.NewInt(1), Unnumbered: true})
			continue
		}
		after, opens := strings.CutPrefix(other, stem+"-p")
		body, md := strings.CutSuffix(other, ".md")
		if !opens || !md || after[0] < '0' || after[0] > '9' {
			continue
		}
		if n, _, ok := reviewVerdictsNumber(body); ok {
			out = append(out, reviewVerdictsPassFile{Path: dir + "/" + other, Number: n})
		}
	}
	return out
}

// reviewVerdictsPick is the pass to read, the one with the highest number, the first of equals; and, when that is
// pass 2 or later, every file that holds the pass before it. problem names a pass whose number, its leading zeros
// aside, does not fit a signed 64-bit integer: no pass is then picked.
func reviewVerdictsPick(passes []reviewVerdictsPassFile) (read string, previous []string, problem string) {
	for _, p := range passes {
		if !p.Number.IsInt64() {
			return "", nil, fmt.Sprintf("the pass number of %s is too large", base.ShownName(p.Path))
		}
	}
	best := passes[0]
	for _, p := range passes[1:] {
		if !p.Unnumbered && p.Number.Cmp(best.Number) > 0 {
			best = p
		}
	}
	if best.Number.Cmp(big.NewInt(2)) >= 0 {
		before := new(big.Int).Sub(best.Number, big.NewInt(1))
		for _, p := range passes {
			if p.Number.Cmp(before) == 0 {
				previous = append(previous, p.Path)
			}
		}
	}
	return best.Path, previous, ""
}

// reviewVerdictsReport is a file's line. When a later pass was read in its place, the line names both.
func reviewVerdictsReport(file, read, value, reason string) string {
	label := base.ShownName(file)
	if read != file {
		label += " -> " + base.ShownName(read)
	}
	if reason != "" {
		return reviewVerdictsFail + " " + label + " " + base.ShownName(reason)
	}
	return reviewVerdictsPass + " " + label + " " + value
}

// reviewVerdictsFirstLine is the first line of what a check printed, or fallback when it printed nothing.
func reviewVerdictsFirstLine(printed, fallback string) string {
	if line, _, _ := strings.Cut(printed, "\n"); line != "" {
		return line
	}
	return fallback
}
