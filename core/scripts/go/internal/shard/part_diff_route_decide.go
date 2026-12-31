package shard

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// PartRouteClasses is the classes of a finding that a record-only re-review may close, separated by one blank.
const PartRouteClasses = "EVIDENCE BOOKKEEPING"

// PartRouteWord is what a routing question was answered with.
type PartRouteWord string

const (
	PartRouteRoute   PartRouteWord = "ROUTE"       // the re-review is record-only
	PartRouteNarrow  PartRouteWord = "NARROW"      // the re-review is narrowed to the named files and a residue
	PartRouteFull    PartRouteWord = "FULL"        // the re-review is a full one
	PartRouteRerun   PartRouteWord = "GATE1-RERUN" // gate 1 runs again
	PartRouteSkip    PartRouteWord = "GATE1-SKIP"  // gate 1 does not run again
	PartRouteRefused PartRouteWord = "REFUSED"     // the question could not be asked
)

// PartRouteAnswer is the word and the whole line that says it. A caller acts only on the word it waits for:
// anything else is a full re-review, or gate 1 again.
type PartRouteAnswer struct {
	Word PartRouteWord
	Line string
}

func partRouteFull(format string, a ...any) PartRouteAnswer {
	return PartRouteAnswer{PartRouteFull, "FULL: " + fmt.Sprintf(format, a...)}
}

func partRouteRefuse(format string, a ...any) PartRouteAnswer {
	return PartRouteAnswer{PartRouteRefused, partDiffRefusedPrefix + fmt.Sprintf(format, a...)}
}

const partDiffRefusedPrefix = "partition-review-diff: REFUSED — "

// partRouteFinding is one Critical or Important finding of the prior review.
type partRouteFinding struct {
	Class, Carry, Files string
}

// partRouteFindings reads the rows `<class>\t<carry string>\t<files>`. A run of tabs is one separator, so a row
// with an empty carry string has no files either and cannot name one by accident.
func partRouteFindings(classes string) (out []partRouteFinding) {
	for _, l := range strings.Split(classes, "\n") {
		if l == "" {
			continue
		}
		var f [3]string
		rest := strings.Trim(l, "\t")
		for i := range f {
			if i == len(f)-1 {
				f[i] = rest
				break
			}
			f[i], rest, _ = strings.Cut(rest, "\t")
			rest = strings.TrimLeft(rest, "\t")
		}
		out = append(out, partRouteFinding{f[0], f[1], f[2]})
	}
	return out
}

func partRouteIsRecord(class string) bool {
	for _, c := range base.FieldsAwk(PartRouteClasses) {
		if class == c {
			return true
		}
	}
	return false
}

// partRouteUndecided is why a finding cannot be read; "" when it can. The reader of the findings writes `?` for a
// class or a file list it could not decide, and such a finding is in doubt whatever its other column says.
func partRouteUndecided(f partRouteFinding) string {
	what := ""
	switch {
	case f.Class == "?" && f.Files == "?":
		what = "class and files"
	case f.Class == "?":
		what = "class"
	case f.Files == "?":
		what = "files"
	default:
		return ""
	}
	return fmt.Sprintf("the %s of the prior finding '%s' could not be decided (?); a finding in doubt is re-reviewed in full", what, base.ShownName(f.Carry))
}

// partRouteClassFault is why the findings do not route record-only; "" when every one may.
func partRouteClassFault(fs []partRouteFinding) string {
	for _, f := range fs {
		switch {
		case partRouteUndecided(f) != "":
			return partRouteUndecided(f)
		case partRouteIsRecord(f.Class):
		case f.Class == "-":
			return fmt.Sprintf("the prior finding '%s' carries no Class line", base.ShownName(f.Carry))
		default:
			return fmt.Sprintf("the prior finding '%s' is Class %s, not one of %s", base.ShownName(f.Carry), base.ShownName(f.Class), PartRouteClasses)
		}
	}
	return ""
}

// partRouteNarrowFault is why the findings do not place their fixes; "" when they do.
func partRouteNarrowFault(fs []partRouteFinding) string {
	for _, f := range fs {
		switch {
		case partRouteUndecided(f) != "":
			return partRouteUndecided(f)
		case f.Class == "CODE" || f.Class == "TEST":
			if f.Files == "-" || f.Files == "" {
				return fmt.Sprintf("the prior %s finding '%s' carries no Files: line; a CODE or TEST finding that names no file is re-reviewed in full", f.Class, base.ShownName(f.Carry))
			}
		case partRouteIsRecord(f.Class):
		case f.Class == "-":
			return fmt.Sprintf("the prior finding '%s' is unclassed (no Class line), so its fix cannot be placed", base.ShownName(f.Carry))
		default:
			return fmt.Sprintf("the prior finding '%s' is Class %s, not one of CODE TEST %s", base.ShownName(f.Carry), base.ShownName(f.Class), PartRouteClasses)
		}
	}
	return ""
}

var partRouteBlanks = regexp.MustCompile("[ \t]+")

// partRouteOutside is a review file's lines outside its fences, by the rule the gate and the review merge follow. Those
// two ask package round, which imports this package; the rule itself is package record's.
func partRouteOutside(review []byte) (out []string) {
	fenced, _ := record.FenceLines(review)
	for i, l := range partDiffLines(review) {
		if i >= len(fenced) || !fenced[i] {
			out = append(out, l)
		}
	}
	return out
}

// partRouteBelow is the lines below a fence that nothing closes.
func partRouteBelow(review []byte) []string {
	if _, open := record.FenceLines(review); open > 0 {
		return partDiffLines(review)[open:]
	}
	return nil
}

// partRoutePriorText is the one sha a prior review says it read, or why its rework is not routed. Whether a line below a
// fence that nothing closes is an example cannot be told: a replay that is not RED or a sha there is a doubt.
func partRoutePriorText(name string, review []byte) (sha, why string) {
	outside, below := partRouteOutside(review), partRouteBelow(review)
	for _, lines := range [][]string{outside, below} {
		if run := partRouteReplay(lines); run != "" {
			return "", fmt.Sprintf("%s carries '%s', a hand-over replay whose result is not RED; a failed replay is re-validated in full", name, base.ShownLine(run))
		}
	}
	for _, l := range below {
		if strings.HasPrefix(l, "reviewed-sha:") {
			return "", name + " carries a reviewed-sha line inside a fence that is never closed"
		}
	}
	return partRouteReviewed(name, outside)
}

// partRouteReplay is the first hand-over replay line whose result is not RED; "" when there is none.
func partRouteReplay(outside []string) string {
	for _, l := range outside {
		if !strings.HasPrefix(l, "handover-run:") {
			continue
		}
		l = strings.TrimRight(l, " \t\r")
		if f := partRouteBlanks.Split(l, -1); len(f) < 4 || f[3] != "RED" {
			return l
		}
	}
	return ""
}

// partRouteReviewed is the one sha the prior reviewed, or why there is none.
func partRouteReviewed(name string, outside []string) (sha, fault string) {
	set := map[string]bool{}
	for _, l := range outside {
		if v, ok := strings.CutPrefix(l, "reviewed-sha:"); ok {
			set[strings.NewReplacer("`", "", "\r", "", " ", "", "\t", "").Replace(v)] = true
		}
	}
	var all []string
	for v := range set {
		all = append(all, v)
	}
	sort.Strings(all)
	if n := partDiffFilled(all); n != 1 {
		return "", fmt.Sprintf("%s carries %d distinct reviewed-sha value(s) outside a fence; the delta needs exactly one", name, n)
	}
	sha = strings.Join(all, "\n") // an empty value beside the sha stays in, and is not hex
	if !partDiffHex(sha) {
		return "", fmt.Sprintf("the prior reviewed-sha '%s' is not a hex object name", base.ShownName(sha))
	}
	if len(sha) < 7 {
		return "", fmt.Sprintf("the prior reviewed-sha '%s' is too short to resolve", sha)
	}
	return sha, ""
}

// partRouteChange is one row of `git diff --name-status`.
type partRouteChange struct {
	Status, Path string
}

var (
	partRouteOutputExt = regexp.MustCompile(`\.(txt|log|out)$`)
	partRouteTestDir   = regexp.MustCompile(`^(test|tests|__tests__|spec|specs|e2e|fixtures)$`)
)

// partRouteCode is THE CODE CLASS: the changed paths that are neither pipeline artifacts, nor Markdown, nor
// captured output. A .txt, .log or .out file under a test directory is a golden and counts, unless the story
// cites it as a capture.
func partRouteCode(delta []string, roots []string, captures map[string]bool) (code []partRouteChange) {
	for _, l := range delta {
		f := strings.Split(l, "\t")
		if len(f) < 2 || f[1] == "" {
			continue
		}
		p := f[1]
		if partDiffUnderRoot(roots, p) || strings.HasSuffix(p, ".md") {
			continue
		}
		if partRouteOutputExt.MatchString(p) {
			dirs := strings.Split(p, "/")
			golden := false
			for _, d := range dirs[:len(dirs)-1] {
				golden = golden || partRouteTestDir.MatchString(d)
			}
			if captures[p] || !golden {
				continue
			}
		}
		code = append(code, partRouteChange{f[0], p})
	}
	return code
}

// partRouteSplit places every code path of the delta: named when a CODE or TEST finding's files list it,
// residue otherwise. ok is false when the two do not hold every code path exactly once.
func partRouteSplit(classes string, code []partRouteChange) (named, residue []string, ok bool) {
	want := map[string]bool{}
	for _, l := range strings.Split(classes, "\n") {
		f := strings.Split(l, "\t")
		if len(f) < 3 || (f[0] != "CODE" && f[0] != "TEST") {
			continue
		}
		for _, p := range strings.Split(f[2], ",") {
			if p = strings.Trim(p, " \t"); p != "" {
				want[p] = true
			}
		}
	}
	var all []string
	for _, c := range code {
		all = append(all, c.Path)
		if want[c.Path] {
			named = append(named, c.Path)
		} else {
			residue = append(residue, c.Path)
		}
	}
	return named, residue, partRouteConserved(named, residue, all)
}

// partRouteConserved says whether two lists hold every path exactly once between them, and nothing else. It is
// the safety property of a narrowed pass.
func partRouteConserved(a, b, paths []string) bool {
	count := map[string]int{}
	for _, l := range [][]string{a, b} {
		for _, p := range l {
			count[p]++
		}
	}
	for _, p := range paths {
		if count[p] != 1 {
			return false
		}
	}
	return len(a)+len(b) == len(paths)
}

// partRouteListLine is a word and a sorted list of paths on one line.
func partRouteListLine(word string, paths []string) string {
	s := append([]string{word}, paths...)
	sort.Strings(s[1:])
	for i := 1; i < len(s); i++ { // a path that would end the line is quoted by itself
		s[i] = base.ShownName(s[i])
	}
	return strings.Join(s, "\t")
}

// partRouteAddedTest is the first test file a range adds; "" for none.
func partRouteAddedTest(code []partRouteChange) string {
	for _, c := range code {
		if _, test := partDiffTestStem(c.Path); test && c.Status == "A" {
			return c.Path
		}
	}
	return ""
}

// partRouteDoubt is the first change of a range that the line filter cannot read, and why; "" for none. raw is
// the lines of `git diff --raw`: `:<old mode> <new mode> <old id> <new id> <status>\t<path>`.
func partRouteDoubt(raw []string) string {
	const link = "160000"
	for _, l := range raw {
		head, p, _ := strings.Cut(l, "\t")
		modes := base.FieldsAwk(strings.TrimPrefix(head, ":"))
		switch {
		case p == "" || len(modes) < 2:
			continue
		case modes[0] == link || modes[1] == link:
			return fmt.Sprintf("the submodule %s, whose content is not in this repository", base.ShownName(p))
		case p[0] == '"':
			return fmt.Sprintf("%s, a path git had to quote, which is never parsed", base.ShownName(p))
		}
	}
	return ""
}

// partRouteLang is the comment grammar a file's lines are read with.
func partRouteLang(p string) string {
	i := strings.LastIndexByte(p, '.')
	if i < 0 {
		return "plain"
	}
	switch p[i+1:] {
	case "py":
		return "py"
	case "js", "jsx", "ts", "tsx", "mjs", "cjs", "sol", "go", "rs", "java", "kt", "swift", "c", "h", "cc", "cpp", "css", "scss":
		return "c"
	case "sh", "bash", "yml", "yaml", "toml", "rb":
		return "hash"
	}
	return "plain"
}

var partRoutePrefix = regexp.MustCompile(`^[rRuUbBfF]{1,2}`)

// partRouteCodeLines is THE LINE FILTER: the numbers of a file's lines that are not blank, not a comment and not
// a docstring. A triple-quoted string is a docstring only where it opens a statement; a value is code.
func partRouteCodeLines(lang string, blob []byte) map[int]bool {
	const dq, sq = `"""`, `'''`
	code := map[int]bool{}
	open, openIsCode := "", false // the triple quote a Python line is inside of, and whether that string is code
	last := ""                    // the last byte of the previous Python code line
	block := false                // inside a /* */ block
	for i, l := range partDiffLines(blob) {
		n := i + 1
		t := strings.TrimRight(strings.TrimLeft(l, " \t"), " \t\r")
		switch lang {
		case "py":
			if open != "" {
				closes := strings.Contains(t, open)
				if openIsCode {
					code[n] = true
					if closes {
						last = t[len(t)-1:]
					}
				}
				if closes {
					open = ""
				}
				continue
			}
			if t == "" || t[0] == '#' {
				continue
			}
			u := partRoutePrefix.ReplaceAllString(t, "")
			if (strings.HasPrefix(u, dq) || strings.HasPrefix(u, sq)) && (last == "" || !strings.Contains(`([{,=+%*\-`, last)) {
				if d := u[:3]; strings.Count(u, d) < 2 {
					open, openIsCode = d, false
				}
				continue
			}
			code[n] = true
			last = t[len(t)-1:]
			if strings.Count(t, dq)%2 == 1 {
				open, openIsCode = dq, true
			} else if strings.Count(t, sq)%2 == 1 {
				open, openIsCode = sq, true
			}
		case "c":
			if block {
				block = !strings.Contains(t, "*/")
				continue
			}
			if t == "" || strings.HasPrefix(t, "//") {
				continue
			}
			if rest, ok := strings.CutPrefix(t, "/*"); ok {
				block = !strings.Contains(rest, "*/")
				continue
			}
			code[n] = true
		case "hash":
			if t != "" && t[0] != '#' {
				code[n] = true
			}
		default:
			if t != "" {
				code[n] = true
			}
		}
	}
	return code
}

// partRouteHunks is the line numbers a `git diff -U0` changes on each side. binary: git compared no lines.
func partRouteHunks(diff []byte) (old, new []int, binary bool) {
	span := func(s string) (out []int) { // "-12,3" or "+7"
		at, count, many := strings.Cut(s, ",")
		if at == "" {
			return nil
		}
		from, _ := strconv.Atoi(at[1:])
		n := 1
		if many {
			n, _ = strconv.Atoi(count)
		}
		for i := 0; i < n; i++ {
			out = append(out, from+i)
		}
		return out
	}
	for _, l := range partDiffLines(diff) {
		if strings.HasPrefix(l, "Binary files ") {
			return nil, nil, true
		}
		if f := base.FieldsAwk(l); strings.HasPrefix(l, "@@ ") && len(f) >= 3 {
			old, new = append(old, span(f[1])...), append(new, span(f[2])...)
		}
	}
	return old, new, false
}

// partRouteTouched is how many of the changed line numbers are code lines.
func partRouteTouched(changed []int, code map[int]bool) (n int) {
	for _, c := range changed {
		if code[c] {
			n++
		}
	}
	return n
}

var (
	partRouteRecordHead = regexp.MustCompile(`^## Dev Agent Record([ \t\r\v\f]|$)`)
	partRouteAnyHead    = regexp.MustCompile(`^##?[ \t\r\v\f]`)
)

// partRouteStoryRest is a story file without the body of its Dev Agent Record section. The heading stays.
func partRouteStoryRest(story []byte) string {
	var b strings.Builder
	in := false
	for _, l := range partDiffLines(story) {
		if partRouteRecordHead.MatchString(l) {
			in = true
			b.WriteString(l + "\n")
			continue
		}
		if in && partRouteAnyHead.MatchString(l) {
			in = false
		}
		if !in {
			b.WriteString(l + "\n")
		}
	}
	return b.String()
}

// partRouteStoryMoved says whether a story file changed anywhere but in its Dev Agent Record.
func partRouteStoryMoved(before, after []byte) bool {
	return string(before) != string(after) && partRouteStoryRest(before) != partRouteStoryRest(after)
}
