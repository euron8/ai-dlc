package release

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// repoStatusSpan is how many lines after its anchor a text still speaks of the In-Flight table.
const repoStatusSpan = 6

var (
	repoStatusWord = regexp.MustCompile("`[a-z][a-z0-9-]*`")
	repoRowSchema  = regexp.MustCompile("`[a-z][a-z0-9 |-]*\\|[a-z0-9 |-]*`")
	// repoOtherName is a word that names something else than a status: one of our programs, or a story by its key.
	repoOtherName = regexp.MustCompile(`^(?:ai-dlc(?:-(?:hook|push|release|update))?|s[0-9]+-[0-9]+-[0-9]+)$`)
)

// repoColumns is the In-Flight table's column names: the first span with pipes that the step which writes the
// table's rows has on a line naming the table, or on one of the five lines after it.
func repoColumns(step string) (out []string) {
	left := 0
	for _, l := range repoLines(step) {
		if strings.Contains(l, "In-Flight") {
			left = repoStatusSpan
		}
		if left--; left < 0 {
			continue
		}
		if m := repoRowSchema.FindString(l); m != "" {
			for _, c := range strings.Split(strings.Trim(m, "`"), "|") {
				if c = base.TrimBlank(c); c != "" {
					out = append(out, c)
				}
			}
			return out
		}
	}
	return nil
}

// repoTaught holds the status words that prose teaches for the In-Flight table to the set the snapshot takes,
// both ways. A word is taught when it stands in backticks near a line that names the table; the table's own
// column names, the name of one of our programs and a story key are no status.
func repoTaught(files []repoFile, columns, set []string) ([]base.Finding, error) {
	if len(columns) < 2 {
		return nil, fmt.Errorf("%s gives no row schema of the In-Flight table", repoRouteStep)
	}
	taught := map[string]bool{}
	var out []base.Finding
	for _, f := range files {
		lines := repoLines(strings.ReplaceAll(f.Text, `\`, ""))
		anchor := -repoStatusSpan - 1
		for i, l := range lines {
			if repoStatusAnchor(lines, i) {
				anchor = i
			}
			if i-anchor > repoStatusSpan {
				continue
			}
			for _, m := range repoStatusWord.FindAllString(l, -1) {
				word := strings.Trim(m, "`")
				taught[word] = true
				if !slices.Contains(columns, word) && !slices.Contains(set, word) && !repoOtherName.MatchString(word) {
					out = append(out, repoFind("I110", f.Path, i+1, "the In-Flight status %q is taught, and the snapshot does not take it", word))
				}
			}
		}
	}
	for _, s := range set {
		if !taught[s] {
			out = append(out, repoFind("I110", repoSkillDir, 0, "the snapshot takes the In-Flight status %q, and no prose teaches it", s))
		}
	}
	return out, nil
}

// repoStatusAnchor says whether a line names the In-Flight table: with the word Teammates after it, on this
// line or opening the next, or with the word status anywhere on the line.
func repoStatusAnchor(lines []string, i int) bool {
	names := strings.Split(lines[i], "In-Flight")[1:]
	if len(names) > 0 && strings.Contains(lines[i], "tatus") {
		return true
	}
	for _, after := range names {
		after = strings.TrimLeft(after, "`*")
		if after != "" && base.IsBlank(after[0]) && strings.HasPrefix(base.TrimSpaceC(after), "Teammates") {
			return true
		}
	}
	return len(names) > 0 && repoBlank(strings.TrimLeft(names[len(names)-1], "`*")) &&
		i+1 < len(lines) && strings.HasPrefix(strings.TrimLeft(lines[i+1], base.Blanks+"`*"), "Teammates")
}

var (
	repoPassCount = regexp.MustCompile(`[0-9]\+?` + base.SpaceEitherClass + `+pass(es)?([^a-z]|$)`)
	repoCycleName = regexp.MustCompile(`adversarial review|adversarial convergence|convergence cycle|rule 8|adversarial pass`)
	repoArchive   = regexp.MustCompile(`(to|into) a dated archive`)
	repoOneGo     = regexp.MustCompile(`(^|[^a-z])in (one|a single) message([^a-z]|$)`)
)

// repoBanned finds the phrases no shipped prose holds. Letters are read without case; the phrases that are
// words of a sentence are read without emphasis marks and across one line end.
func repoBanned(f repoFile) (out []base.Finding) {
	before := ""
	for i, l := range repoLines(f.Text) {
		low := base.LowerASCII(l)
		if repoPassCount.MatchString(low) && repoCycleName.MatchString(low) {
			out = append(out, repoFind("I96", f.Path, i+1, "a count of passes stands beside the adversarial cycle, which ends on its verdict alone"))
		}
		if strings.Contains(l, "(`git push`)") {
			out = append(out, repoFind("I100", f.Path, i+1, "a bare push is prescribed, which fails on a branch never pushed; write `git push -u origin HEAD`"))
		}
		plain := strings.Join(base.FieldsBlank(strings.NewReplacer("*", "", "_", "", "`", "").Replace(low)), " ")
		for _, b := range []struct {
			re        *regexp.Regexp
			id, wrong string
		}{
			{repoArchive, "I102", "a rotation's destination is a dated archive; name the file the artifact path grammar gives"},
			{repoOneGo, "I119", "a whole fan-out is asked for in one message, and spawns past the limit are refused; cite Rule 28"},
		} {
			if b.re.MatchString(plain) || !b.re.MatchString(before) && b.re.MatchString(before+" "+plain) {
				out = append(out, repoFind(b.id, f.Path, i+1, "%s", b.wrong))
			}
		}
		before = plain
	}
	return out
}

const (
	repoFixVerb   = `(?:[Aa]pply|[Ff]ix|[Rr]epair|[Cc]orrect|[Rr]emediate|[Rr]esolve|[Aa]ddress)`
	repoFixObject = `(?:gap|finding|improvement|fix|issue|mismatch|misalignment|defect|error|ERROR|problem|violation)(?:e?s)?`
)

var (
	// repoFixFinding is a sentence that opens with a verb of repair whose object is a finding, not a file.
	repoFixFinding = regexp.MustCompile(`^(?:(?:Just|Simply|Then|Also) )?` + repoFixVerb +
		` (?:(?:all|any|the|every|each|its|those|these) )?(?:[^ ]+ ){0,2}` + repoFixObject + `\b`)
	// repoFixJust is the same with a pronoun, where the opening word waves the question of who does it away.
	repoFixJust   = regexp.MustCompile(`^(?:Just|Simply) ` + repoFixVerb + ` (?:it|them|these|those)\b`)
	repoFixRouted = regexp.MustCompile(`dispatch|teammate|route (?:it |them )?back to|delegat|sub-routine`)
)

// repoBareFixes finds each imperative to repair a finding in a block that names no one to do it. A block
// answers by naming a role or a dispatch, by citing Rule 28(a), or by an inline-ok comment with a reason.
func repoBareFixes(f repoFile, roles []string) (out []base.Finding) {
	for _, b := range repoBlocks(f.Text) {
		low := base.LowerASCII(b.Text)
		named := repoFixRouted.MatchString(low) || strings.Contains(b.Text, "Rule 28(a)")
		for _, r := range roles {
			named = named || strings.Contains(low, "`"+base.LowerASCII(r)+"`")
		}
		for rest := b.Text; ; {
			_, after, ok := strings.Cut(rest, "<!--")
			if !ok {
				break
			}
			note, next, _ := strings.Cut(after, "-->")
			rest = next
			if reason, ok := strings.CutPrefix(base.TrimSpaceC(note), "inline-ok:"); ok {
				if base.TrimSpaceC(reason) == "" {
					out = append(out, repoFind("I90", f.Path, b.Line, "an inline-ok comment gives no reason"))
				} else {
					named = true
				}
			}
		}
		if named {
			continue
		}
		for _, s := range repoSentences(b.Text) {
			if repoFixFinding.MatchString(s) || repoFixJust.MatchString(s) {
				out = append(out, repoFind("I90", f.Path, b.Line, "no one is named to do this repair: %q", s))
			}
		}
	}
	return out
}

// repoBlock is a list item or a paragraph on one line, its spaces single, with the line it starts on.
type repoBlock struct {
	Line int
	Text string
}

// repoBlocks cuts a text into its blocks. Headings and fenced code are left out.
func repoBlocks(text string) (out []repoBlock) {
	open, fence := false, false
	for i, l := range repoLines(text) {
		words := strings.Join(strings.FieldsFunc(l, base.IsSpaceEither), " ")
		spaced := strings.Map(func(r rune) rune {
			if base.IsSpaceEither(r) {
				return ' '
			}
			return r
		}, l)
		switch item, ok := repoItem(spaced); {
		case strings.HasPrefix(words, "```"):
			fence = !fence
		case fence:
		case words == "" || l[0] == '#':
			open = false
		case ok:
			out = append(out, repoBlock{i + 1, strings.Join(strings.FieldsFunc(item, base.IsSpaceEither), " ")})
			open = true
		case open:
			out[len(out)-1].Text += " " + words
		default:
			out = append(out, repoBlock{i + 1, words})
			open = true
		}
	}
	return out
}

// repoSentences cuts a block after each stop that a space or the end follows, closing quotes and brackets
// between them allowed, but not after a capital or a digit: that is an abbreviation or a number. Emphasis
// marks that open a sentence are left out.
func repoSentences(s string) (out []string) {
	from := 0
	add := func(to int) {
		if t := strings.TrimLeft(s[from:to], "*_ "); t != "" {
			out = append(out, t)
		}
		from = to
	}
	for i := 0; i < len(s); i++ {
		if strings.IndexByte(".!?", s[i]) < 0 || i > 0 && (base.IsUpperC(s[i-1]) || base.IsDigitC(s[i-1])) {
			continue
		}
		rest := strings.TrimLeft(s[i+1:], "\"'”’)]")
		if rest == "" || rest[0] == ' ' {
			add(len(s) - len(rest))
		}
	}
	add(len(s))
	return out
}

// repoSessionKeys finds each key of a skill's frontmatter that is none of the five that only describe it: a
// skill runs in the session that invokes it, and any other key may set something there.
func repoSessionKeys(f repoFile) (out []base.Finding) {
	lines := repoLines(f.Text)
	if len(lines) == 0 || base.TrimRightSpaceC(lines[0]) != "---" {
		return nil
	}
	for i, l := range lines[1:] {
		if base.TrimRightSpaceC(l) == "---" {
			return out
		}
		key, _, ok := strings.Cut(l, ":")
		if !ok || key == "" || repoBlank(key[:1]) || key[0] == '#' {
			continue
		}
		if !slices.Contains([]string{"name", "description", "argument-hint", "disable-model-invocation", "user-invocable"}, key) {
			out = append(out, repoFind("I114", f.Path, i+2, "the frontmatter sets %q on the session that invokes the skill", key))
		}
	}
	return append(out, repoFind("I114", f.Path, 1, "the frontmatter has no end"))
}
