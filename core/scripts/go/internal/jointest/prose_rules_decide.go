package jointest

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

// A ProseSite is one instruction found in a file's text: its first line, counted from 1, its text on one line, and
// whether it names what the rule wants it to name.
type ProseSite struct {
	Line int
	Text string
	OK   bool
}

// The four shapes of an instruction to write to the lead, over one joined item in small letters: the verb with
// its object right behind it; "message the <words> and the lead"; SendMessage and, in the same sentence, "to the
// lead"; "hand <words> to the lead". A wider pattern takes in sentences on what the lead receives or judges.
var leadShapes = []*regexp.Regexp{
	regexp.MustCompile(`(^|[^a-z])(messag(e|es|ing)|escalate) +((to|with) +)?(the +)?\**lead\**([^a-z0-9_-]|$)`),
	regexp.MustCompile(`(^|[^a-z])messag(e|ing) the [a-z ]+ and (the +)?\**lead\**([^a-z0-9_-]|$)`),
	regexp.MustCompile(`(^|[^a-z])sendmessage[^.]*to +(the +)?\**lead\**([^a-z0-9_-]|$)`),
	regexp.MustCompile(`(^|[^a-z])hand(s|ed|ing)? +([a-z0-9-]+ +)*to +(the +)?\**lead\**([^a-z0-9_-]|$)`),
}

var (
	listItemRE = regexp.MustCompile(`^([-*+]|[0-9]+[.)]) `)
	blankRunRE = regexp.MustCompile(`[ \t]+`)
	leadAddrRE = regexp.MustCompile(`to: "[^"]*"`)
)

// LeadSites returns every item of the text that tells a reader to write to the lead, and whether it carries the
// address. An item is a paragraph or a list item with its wrapped lines joined; a blank line, a heading, a fence,
// a comment and the next list item end it. Fenced and commented text is not read.
func LeadSites(text, address string) []ProseSite {
	var sites []ProseSite
	item, first := "", 0
	flush := func() {
		if item == "" {
			return
		}
		one := blankRunRE.ReplaceAllString(item, " ")
		low := base.LowerASCII(one)
		for _, re := range leadShapes {
			if re.MatchString(low) {
				sites = append(sites, ProseSite{first, one, strings.Contains(one, address)})
				break
			}
		}
		item = ""
	}
	fence, comment := "", false
	for i, line := range strings.Split(text, "\n") {
		t := strings.TrimLeft(line, " \t")
		switch {
		case comment:
			comment = !strings.Contains(line, "-->")
		case fence != "":
			if strings.HasPrefix(t, fence) {
				fence = ""
			}
		case strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~"):
			flush()
			fence = t[:3]
		case strings.HasPrefix(t, "<!--"):
			flush()
			comment = !strings.Contains(t[4:], "-->")
		case t == "" || t[0] == '#':
			flush()
		default:
			if listItemRE.MatchString(t) {
				flush()
			}
			if item == "" {
				item, first = t, i+1
			} else {
				item += " " + t
			}
		}
	}
	flush()
	return sites
}

// LeadAddress is the address the text of Rule 28 gives in its own sentence on how a teammate reaches the lead,
// or nothing when that sentence or its address is not there.
func LeadAddress(rule string) string {
	for _, line := range strings.Split(rule, "\n") {
		if strings.HasPrefix(line, "**A dispatched teammate reaches the lead with") {
			if a := leadAddrRE.FindString(line); a != "" {
				return a
			}
		}
	}
	return ""
}

var (
	changelogRE     = regexp.MustCompile(`[Aa]ppend[a-z]*[^.]{0,48}changelog`)
	changelogHeadRE = regexp.MustCompile(`(?m)^#{2,3} Where a changelog is written`)
)

const (
	changelogSection = "Where a changelog is written"
	changelogSlot    = "s<N>/changelog-"
)

// ChangelogSites returns every instruction to append a changelog, read with the three lines after it, since the
// place often stands on the next line. It is well when it names the sprint's own path, the section that says
// where, or a story, whose file is the sprint's already.
func ChangelogSites(text string) []ProseSite {
	var sites []ProseSite
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if !changelogRE.MatchString(line) {
			continue
		}
		s := strings.Join(lines[i:min(i+4, len(lines))], " ")
		s = blankRunRE.ReplaceAllString(s, " ")
		ok := strings.Contains(s, changelogSlot) || strings.Contains(s, changelogSection) ||
			strings.Contains(base.LowerASCII(s), "story")
		sites = append(sites, ProseSite{i + 1, s, ok})
	}
	return sites
}

const fastTrackMarker = "<!-- FAST_TRACK_PREDICATE -->"

// FastTrackLine is the one command of the fenced block right under the text's one marker line.
func FastTrackLine(text string) (string, error) {
	lines := strings.Split(text, "\n")
	at := -1
	for i, line := range lines {
		if base.TrimBlank(line) != fastTrackMarker {
			continue
		}
		if at >= 0 {
			return "", errors.New("the marker " + fastTrackMarker + " stands there twice")
		}
		at = i
	}
	if at < 0 {
		return "", errors.New("the marker " + fastTrackMarker + " is not there")
	}
	if at+3 >= len(lines) || base.TrimBlank(lines[at+1]) != "```" || base.TrimBlank(lines[at+3]) != "```" ||
		base.TrimBlank(lines[at+2]) == "" {
		return "", errors.New("under the marker there must be a fenced block of one line")
	}
	return base.TrimBlank(lines[at+2]), nil
}

// OddBytes says why a text cannot be judged line by line, or nothing: a NUL or bytes that are no UTF-8 could hide
// an instruction from one reader and not from another.
func OddBytes(text string) string {
	if strings.IndexByte(text, 0) >= 0 {
		return "holds a NUL byte"
	}
	if !utf8.ValidString(text) {
		return "holds bytes that are no UTF-8"
	}
	return ""
}

// SectionBody is the text from the line that starts with the heading to the next heading of its level, or nothing.
func SectionBody(text, heading string) string {
	_, body, ok := strings.Cut("\n"+text, "\n"+heading)
	if !ok {
		return ""
	}
	level, _, _ := strings.Cut(heading, " ")
	body, _, _ = strings.Cut(body, "\n"+level+" ")
	return body + "\n" // the cut took the last line end
}

// FastTrackNames lists what is missing for the fast track to work across its three steps: section 4 of requirements
// tells to write the impact file and shows its line, architecture reads both and logs the skip, and gate check 20
// reads both and that log entry, by the predicate in architecture.md. A name counts with its closing code mark (the
// shown line: with its line end), so neither the predicate itself nor a longer name stands in for it.
func FastTrackNames(requirements, architecture, gate string) []string {
	const file, none, log = "architecture-impact.md`", "`architecture_impact: none`", "`fast_track: architecture-impact-none`"
	missing := []string{}
	for _, s := range []struct {
		where, text string
		names       []string
	}{
		{"requirements.md section 4", SectionBody(requirements, "### 4. "), []string{file, "architecture_impact: none\n"}},
		{"architecture.md", architecture, []string{file, none, log}},
		{"gate-validation.md check 20", SectionBody(gate, "### 20. "), []string{file, none, log, "`architecture.md`"}},
	} {
		for _, n := range s.names {
			if !strings.Contains(s.text, n) {
				missing = append(missing, s.where+": "+strings.TrimSuffix(n, "\n"))
			}
		}
	}
	return missing
}

// paragraphFrom is the paragraph whose first line starts, behind its blanks, with the mark: that line and the ones
// after it up to the next blank line, or nothing.
func paragraphFrom(text, mark string) string {
	out, in := "", false
	for _, line := range strings.Split(text, "\n") {
		t := base.TrimBlank(line)
		if !in && !strings.HasPrefix(t, mark) {
			continue
		}
		if t == "" {
			break
		}
		out, in = out+line+"\n", true
	}
	return out
}

// spineLint is the lint of the architecture spine as the steps write it, up to the directory it reads.
const spineLint = "uv run .claude/skills/bmad-architecture/scripts/lint_spine.py --workspace "

// SpinePathsNamed lists what is missing for the story gate's two fixed files to be written, linted and read: section 2
// of architecture, gate check 30 and the two spec-join paragraphs of stories-test-strategy each name both paths, and
// each give the whole lint command, which reads the spine's directory and writes the lint path. In the two paragraphs
// the command stands before the program that reads the lint. A name counts between blanks, line ends or code marks, so
// neither a bare file name nor a longer path stands in for it, and a path inside the lint command does not count as
// named. It holds the text only: whether a lead ran the lint is not seen here.
func SpinePathsNamed(architecture, gate, stories, spine, lint string) []string {
	command := spineLint + spine[:strings.LastIndex(spine, "/")+1] + " -o " + lint
	marks := strings.NewReplacer("`", " ", "\n", " ")
	missing := []string{}
	for _, s := range []struct{ where, text, reader string }{
		{"architecture.md section 2", SectionBody(architecture, "### 2. "), ""},
		{"gate-validation.md check 30", SectionBody(gate, "### 30. "), ""},
		{"stories-test-strategy.md authoring self-check", paragraphFrom(stories, "**Authoring self-check.**"), "strategy self-check"},
		{"stories-test-strategy.md spec-join check", paragraphFrom(stories, "**Spec-join check,"), "check spec-join"},
	} {
		flat := " " + marks.Replace(s.text) + " "
		rest := strings.ReplaceAll(flat, " "+command+" ", " ")
		for _, p := range []string{spine, lint} {
			if !strings.Contains(rest, " "+p+" ") {
				missing = append(missing, s.where+": "+p)
			}
		}
		at := strings.Index(flat, " "+command+" ")
		switch {
		case at < 0:
			missing = append(missing, s.where+": the lint command")
		case s.reader != "" && at > strings.Index(flat, " "+s.reader+" "):
			missing = append(missing, s.where+": the lint command before "+s.reader)
		}
	}
	return missing
}

// A log the text moves into the sprint's archive itself: the mv line and the line of its destination.
var rotationRE = regexp.MustCompile(`(?m)^[ \t]*mv _bmad-output/([a-z-]+)\.md \\\n[ \t]*_bmad-output/implementation-artifacts/s<N>/([a-z-]+)-archive\.md[ \t]*$`)

// How many logs the retro step moved when the floor was set.
const rotationFloor = 2

// ArchivesUnread lists what is missing for a retro to read what was archived between two sprints: for each log the
// text moves into the sprint's archive, the path of the ordinal archives in the slot of the sprint before. It holds
// the path's presence only, not that anyone reads the file.
func ArchivesUnread(retro string) []string {
	missing, logs := []string{}, 0
	for _, m := range rotationRE.FindAllStringSubmatch(retro, -1) {
		if m[1] != m[2] {
			continue
		}
		logs++
		p := "_bmad-output/implementation-artifacts/s<N-1>/" + m[1] + "-archive-*.md"
		if !strings.Contains(retro, p) {
			missing = append(missing, p)
		}
	}
	if logs < rotationFloor {
		missing = append(missing, fmt.Sprintf("found %d logs the step moves, want at least %d", logs, rotationFloor))
	}
	return missing
}

// The format of the line that prints the damaged lines of an audit and where the first stands.
var damagedFormatRE = regexp.MustCompile(`"([^"%:\n]+):[^"\n]*", rep\.Damaged, rep\.DamagedAt\)`)

// DamagedUnnamed lists what is missing for section 4b of the retro step to name the line the audit prints for
// damaged lines, by the label in the audit's own source.
func DamagedUnnamed(retro, audit string) []string {
	m := damagedFormatRE.FindStringSubmatch(audit)
	if m == nil {
		return []string{"the label of the damaged lines is not in the audit's source"}
	}
	name := "`" + base.TrimBlank(m[1]) + "`"
	if !strings.Contains(SectionBody(retro, "### 4b. "), name) {
		return []string{"section 4b: " + name}
	}
	return []string{}
}
