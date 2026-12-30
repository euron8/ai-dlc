package state

import (
	"fmt"
	"math/big"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/round"
)

// The words a file's line opens with.
const (
	reviewVerdictsPass = "PASS"
	reviewVerdictsFail = "FAIL"
)

// reviewVerdictsRule is what the verdicts of one gate are read by.
type reviewVerdictsRule struct {
	Gate string // 1 or 2
	round.MergeVerdictRules
}

// reviewVerdictsGates is the gates a call asks for, each with the name package round has for it.
func reviewVerdictsGates(gate string) [][2]string {
	one, two := [2]string{"1", "code-review"}, [2]string{"2", "qa"}
	switch gate {
	case "1":
		return [][2]string{one}
	case "2":
		return [][2]string{two}
	}
	return [][2]string{one, two}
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

// reviewVerdictsJudge reads a review file's one verdict and holds it to every rule given. reason is empty when it passes.
func reviewVerdictsJudge(rules []reviewVerdictsRule, data []byte, path string) (value, reason string) {
	for _, r := range rules {
		if value, reason = r.Read(data, path); reason != "" {
			return "", reason
		}
		if !r.Passes(value) {
			return "", fmt.Sprintf("value '%s' does not pass gate %s", value, r.Gate)
		}
	}
	return value, ""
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
