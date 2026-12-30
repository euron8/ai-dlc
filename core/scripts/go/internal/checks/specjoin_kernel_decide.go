package checks

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The capabilities a spec's kernel declares. One is declared by its own bullet, `- **CAP-<n>** ...`, outside
// a fence and outside a comment; every other line that looks like a declaration and loses an id is refused.

var (
	specJoinCapDef     = regexp.MustCompile(`^` + specJoinB + `*[-*]` + specJoinB + `*\*\*(CAP-[0-9][^*]*)\*\*`)
	specJoinCapLead    = regexp.MustCompile("^(?:" + specJoinB + "|" + specJoinContainer + "|#+)*(?:\\*\\*|__|\\*|_|`)CAP-[0-9]")
	specJoinCapHeading = regexp.MustCompile(`^ {0,3}#+` + specJoinB + `*CAP-[0-9]`)
	specJoinCapMarked  = regexp.MustCompile("[*_`]CAP-[0-9]")
)

// specJoinProse is a kernel's lines less its fenced ones and its comments. A fence line ends what the last
// one opened, whichever of the two marks either is written with.
func specJoinProse(lines []string) []string {
	var out []string
	fence, comment := false, false
	for _, l := range lines {
		if specJoinFence.MatchString(l) {
			fence = !fence
			continue
		}
		if fence {
			continue
		}
		if comment {
			end := strings.LastIndex(l, "-->")
			if end < 0 {
				continue
			}
			l, comment = l[end+3:], false
		}
		for {
			open, end := strings.Index(l, "<!--"), strings.LastIndex(l, "-->")
			if open < 0 || end < open+4 {
				break
			}
			l = l[:open] + l[end+3:]
		}
		if open := strings.Index(l, "<!--"); open >= 0 {
			l, comment = l[:open], true
		}
		out = append(out, l)
	}
	return out
}

// specJoinDeclRun is the emphasised text by which an item declares a capability; open says that nothing
// closes it on the item. A text that is more than one id counts when it leads the item or, with strict,
// when it holds an id that is known; without strict it counts anywhere. A bare id counts when it leads.
func specJoinDeclRun(item string, strict bool, known map[string]bool) (run string, open, found bool) {
	rest, before := item, ""
	fallback, fallbackOpen, hasFallback := "", false, false
	for {
		at := strings.IndexAny(rest, "*_`")
		if at < 0 {
			break
		}
		before += rest[:at]
		mark := rest[at : at+1]
		if two := rest[at:]; strings.HasPrefix(two, "**") || strings.HasPrefix(two, "__") {
			mark = two[:2]
		}
		after := rest[at+len(mark):]
		end := strings.Index(after, mark)
		text := after
		rest = ""
		if end >= 0 {
			text, rest = after[:end], after[end+len(mark):]
		}
		if specJoinOpensCap.MatchString(after) {
			leads := specJoinOnlyMarks.MatchString(before)
			if !specJoinBareCap.MatchString(text) {
				if !strict || leads || specJoinHoldsKnown(text, known) {
					return text, end < 0, true
				}
			} else if leads && !hasFallback {
				fallback, fallbackOpen, hasFallback = text, end < 0, true
			}
		}
		before += mark + text + mark
	}
	return fallback, fallbackOpen, hasFallback
}

func specJoinHoldsKnown(text string, known map[string]bool) bool {
	for _, id := range specJoinWrittenCap.FindAllString(text, -1) {
		if known[id] {
			return true
		}
	}
	return false
}

// specJoinItems joins a line to the one before it while the declaring emphasis on that one is still open. at is
// the first line that ends an open one only when a wide blank in it is taken for a blank, "" for none.
func specJoinItems(prose []string) (items []string, at string) {
	item := ""
	for _, l := range prose {
		if item != "" {
			if _, open, found := specJoinDeclRun(item, false, nil); found && open {
				ends := specJoinEndsItem(l)
				if ends != specJoinEndsItem(specJoinPlain(l)) {
					return nil, l
				}
				if !ends {
					item += " " + base.TrimLeftSpaceC(l)
					continue
				}
			}
			items = append(items, item)
		}
		item = l
	}
	if item != "" {
		items = append(items, item)
	}
	return items, ""
}

func specJoinEndsItem(l string) bool {
	return specJoinBlankLine.MatchString(l) || l[0] == '#' || specJoinStart.MatchString(l)
}

// specJoinLosing lists the items that look like a declaration and name an id that was not declared.
func specJoinLosing(items []string, known map[string]bool) []string {
	var bad []string
	loses := func(text string) bool {
		for _, id := range specJoinWrittenCap.FindAllString(text, -1) {
			if !known[id] {
				return true
			}
		}
		return false
	}
	for _, item := range items {
		heading := specJoinCapHeading.MatchString(item)
		if !heading && !specJoinCapMarked.MatchString(item) {
			continue
		}
		if heading && loses(item) {
			bad = append(bad, item)
			continue
		}
		if run, _, found := specJoinDeclRun(item, true, known); found && loses(run) {
			bad = append(bad, item)
		}
	}
	return specJoinSorted(bad)
}

// SpecJoinCaps lists the capabilities a kernel declares, in order. A refusal says why they cannot be told;
// path is how it names the kernel.
func SpecJoinCaps(path, text string) (caps []string, refusal string) {
	lines := specJoinLines(text)
	for i, l := range lines {
		if specJoinDoubt(l, specJoinFence, specJoinCapDef, specJoinCapLead, specJoinCapHeading) {
			return nil, specJoinWideLine(path, i+1)
		}
	}
	prose := specJoinProse(lines)
	known := map[string]bool{}
	for _, l := range prose {
		if m := specJoinCapDef.FindStringSubmatch(l); m != nil && specJoinBareCap.MatchString(m[1]) {
			known[m[1]] = true
			caps = append(caps, m[1])
		}
	}
	caps = specJoinCapSorted(caps)
	items, at := specJoinItems(prose)
	if at != "" {
		for i, l := range lines {
			if strings.Contains(l, at) {
				return nil, specJoinWideLine(path, i+1)
			}
		}
		return nil, specJoinWideLine(path, 0)
	}
	if bad := specJoinLosing(items, known); len(bad) > 0 {
		var lost []string
		for _, item := range bad {
			for _, id := range specJoinWrittenCap.FindAllString(item, -1) {
				if !known[id] {
					lost = append(lost, id)
				}
			}
		}
		refusal = fmt.Sprintf("DISARMED — %s carries declaration-shaped lines that drop these capability ids: %s. A definition declares exactly ONE capability and its emphasised text must be exactly that id — CAP-<n> with an optional single lowercase suffix. A line naming two ids declares neither, and every id in it the reader could not take is absent from the capability set, exempt from every join below, and reported as nonexistent if a story cites it. Offending line(s):", path, strings.Join(specJoinSorted(lost), " "))
		for i, item := range bad {
			if i == 5 {
				break
			}
			refusal += "\n" + specJoinCut("  "+item, 140)
		}
		return nil, refusal
	}
	if len(caps) > 0 {
		return caps, ""
	}
	for _, l := range prose {
		if len(specJoinIDs(specJoinCapID, l, false)) > 0 {
			return nil, fmt.Sprintf("DISARMED — %s mentions CAP-<n> identifiers but DEFINES none in the '- **CAP-<n>** — <intent>' bullet shape this check reads. Either the kernel is malformed, or bmad-spec's definition grammar has changed and this reader must change with it. It is not a spec with zero capabilities, and it must not be scored as one.", path)
		}
	}
	return nil, fmt.Sprintf("DISARMED — EXAMINED NOTHING — %s defines ZERO capabilities (no CAP-<n> found). Every join below would close against an empty set and print the same PASS line as a spec that closes them for real.", path)
}

func specJoinWideLine(path string, line int) string {
	where := fmt.Sprintf("line %d", line)
	if line == 0 {
		where = "a line"
	}
	return fmt.Sprintf("DISARMED — %s of %s has a blank that is neither a space nor a tab where a marker is read, so it can be neither read as the marker nor passed over. Write a plain space there.", where, path)
}
