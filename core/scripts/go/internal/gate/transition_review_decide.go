package gate

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"

	"ai-dlc/internal/base"
)

// The two kinds of review file a gate reads.
const (
	transitionCode = "code-review"
	transitionQA   = "qa-validation"
)

func transitionReviewDir(sprint string) string { return "docs/reviews/s" + sprint }

// transitionReviewName is the review file of one pass; the first pass is not named.
func transitionReviewName(index, kind string, pass int) string {
	if pass < 2 {
		return index + "-" + kind + ".md"
	}
	return index + "-" + kind + "-p" + strconv.Itoa(pass) + ".md"
}

// transitionReviewPass is the pass a gate-1 review file's name gives, 0 for a name that is no review of the index.
func transitionReviewPass(name, index string) (int, error) {
	if name == transitionReviewName(index, transitionCode, 1) {
		return 1, nil
	}
	n, ok := strings.CutPrefix(name, index+"-"+transitionCode+"-p")
	if n, ok2 := strings.CutSuffix(n, ".md"); ok && ok2 && isDigits(n) && n[0] != '0' && n != "1" {
		pass, err := strconv.Atoi(n)
		if err != nil || pass == math.MaxInt { // the pass after it is asked for too
			return 0, fmt.Errorf("the pass of %s is too large to read", base.ShownName(name))
		}
		return pass, nil
	}
	return 0, nil
}

// transitionForms is the ways a story's index is written: as given, with its first "-" as a ".", and with its
// first "." as a "-"; each once.
func transitionForms(index string) []string {
	out := []string{index}
	for _, r := range [][2]string{{"-", "."}, {".", "-"}} {
		if f := strings.Replace(index, r[0], r[1], 1); !contains(out, f) {
			out = append(out, f)
		}
	}
	return out
}

// transitionGate1 is what the gate-1 review files of a story say: the forms of its index that have any, and of
// the first of them the highest pass, 0 with none.
type transitionGate1 struct {
	Forms []string
	Index string
	Pass  int
}

// transitionScan reads the names in the review directories.
func transitionScan(index string, names []string) (g transitionGate1, err error) {
	g.Index = index
	for _, form := range transitionForms(index) {
		top := 0
		for _, n := range names {
			pass, err := transitionReviewPass(n, form)
			if err != nil {
				return g, err
			}
			top = max(top, pass)
		}
		if top == 0 {
			continue
		}
		if len(g.Forms) == 0 {
			g.Index, g.Pass = form, top
		}
		g.Forms = append(g.Forms, form)
	}
	return g, nil
}

var (
	transitionFenceOpen  = regexp.MustCompile("^[ \t]*(?:```|~~~)")
	transitionFenceClose = regexp.MustCompile("^[ \t]*(?:```+|~~~+)[ \t]*$")
	transitionHex        = regexp.MustCompile(`\A[0-9a-f]{7,64}\z`)
)

const transitionShaLabel = "reviewed-sha:"

// transitionReviewedSha is the one commit a review says it read: every `reviewed-sha:` line at a line's start and
// outside a fence names it. A merged review has one such line for each shard. fault says why there is no answer.
func transitionReviewedSha(text []byte) (sha, fault string) {
	if strings.Contains(string(text), "\x00") {
		return "", "a NUL byte, so it is no text to read"
	}
	seen := map[string]bool{}
	fenced, hidden := false, false
	for _, l := range strings.Split(string(text), "\n") {
		v, labelled := strings.CutPrefix(l, transitionShaLabel)
		switch {
		case fenced:
			hidden = hidden || labelled
			if transitionFenceClose.MatchString(l) {
				fenced = false
			}
		case transitionFenceOpen.MatchString(l):
			fenced, hidden = true, false
		case labelled:
			sha = strings.NewReplacer("`", "", "\r", "", " ", "", "\t", "").Replace(v)
			seen[sha] = true
		}
	}
	switch {
	case fenced && hidden:
		return "", "a reviewed-sha line inside a fence that is never closed"
	case len(seen) == 0:
		return "", "no column-0 reviewed-sha line outside a fence"
	case len(seen) > 1:
		return "", fmt.Sprintf("%d distinct column-0 reviewed-sha values outside a fence, where every line must name the one reviewed sha", len(seen))
	case !transitionHex.MatchString(sha):
		return "", fmt.Sprintf("a column-0 reviewed-sha value that is not a hex object name (%s)", oneLine(sha))
	}
	return sha, ""
}

const transitionSpaces = base.SpacesC

func transitionIsSpace(c byte) bool { return strings.IndexByte(transitionSpaces, c) >= 0 }

// transitionWideSpaces are the spaces outside ASCII.
const transitionWideSpaces = "\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000"

// transitionSpaceFirst says whether a text opens with a space; wide counts those outside ASCII.
func transitionSpaceFirst(s string, wide bool) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return s != "" && (transitionIsSpace(s[0]) || wide && strings.ContainsRune(transitionWideSpaces, r))
}

// transitionRecords is a story's Dev Agent Record read twice: a heading's space is an ASCII one, and any one.
func transitionRecords(text []byte) [2]string {
	return [2]string{transitionRecord(text, false), transitionRecord(text, true)}
}

// transitionNoText says whether a story file holds a NUL or bytes that are not UTF-8. Where its record begins and
// ends is then not the same to every reader, wherever in the file they stand.
func transitionNoText(text []byte) bool {
	return strings.Contains(string(text), "\x00") || !utf8.Valid(text)
}

// transitionNoRecord says whether either reading of a record is empty.
func transitionNoRecord(read [2]string) bool {
	return transitionEmpty(read[0]) || transitionEmpty(read[1])
}

// transitionRecord is a story's Dev Agent Record: the lines from its level-2 heading to the next heading of level
// 1 or 2 with another text, each without its last carriage return.
func transitionRecord(text []byte, wide bool) string {
	const heading = "## Dev Agent Record"
	var b strings.Builder
	on := false
	for _, l := range linesOf(string(text)) {
		if rest, ok := strings.CutPrefix(l, heading); ok && (rest == "" || transitionSpaceFirst(rest, wide)) {
			on = true
			continue
		}
		if !on {
			continue
		}
		if rest := strings.TrimPrefix(strings.TrimPrefix(l, "#"), "#"); rest != l && transitionSpaceFirst(rest, wide) {
			break
		}
		b.WriteString(strings.TrimSuffix(l, "\r") + "\n")
	}
	return b.String()
}

// transitionEmpty says whether a text holds nothing but spaces, those outside ASCII included.
func transitionEmpty(s string) bool {
	return strings.Trim(s, transitionSpaces+transitionWideSpaces) == ""
}

// transitionNamesStory says whether a one-shot review names the story as its artifact: an `artifact:` line whose
// value, in quotes or not, ends in the story's file name. A match asks for one check more, so whatever may be a match
// is one: the name is a pattern as well as itself, so a '.' in it stands for any character; spaces outside ASCII are
// blanks; and a NUL ends the line or is not there.
func transitionNamesStory(text []byte, story string) bool {
	want := story[strings.LastIndexByte(story, '/')+1:]
	pattern, noPattern := regexp.Compile(`\A(?s:(?:.*/)?(?:` + want + `))\z`)
	var lines []string
	for _, l := range strings.Split(string(text), "\n") {
		cut, _, _ := strings.Cut(l, "\x00")
		lines = append(lines, cut, strings.ReplaceAll(l, "\x00", ""))
	}
	for _, l := range lines {
		v, ok := strings.CutPrefix(strings.Trim(l, transitionSpaces+transitionWideSpaces), "artifact:")
		if !ok {
			continue
		}
		v = strings.Trim(v, transitionSpaces+transitionWideSpaces+`'"`)
		if v[strings.LastIndexByte(v, '/')+1:] == want || noPattern == nil && pattern.MatchString(v) {
			return true
		}
	}
	return false
}

// transitionJudged is what a story's newest gate 3 judged.
type transitionJudged struct {
	Path       string
	Pass       int
	Sha, Nonce string
	Aside      bool // the plan was put aside, and no new one stands in its place
}

// transitionNewer says whether an aside is newer than what was found so far: at a higher pass, or at the same
// one and a later nonce where no plan stands.
func transitionNewer(a record.GatePlanAside, than transitionJudged) bool {
	return a.Pass > than.Pass || a.Pass == than.Pass && than.Aside && a.Nonce > than.Nonce
}

// next is the pass gate 3 runs next, "" for the first: the one past its newest plan, or the one whose plan was put
// aside and not replaced.
func (j transitionJudged) next() string {
	pass := j.Pass
	if !j.Aside {
		pass++
	}
	if pass == 1 {
		return ""
	}
	return strconv.Itoa(pass)
}
