package checks

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// closeMandPlace is where one sprint's story files are, cut from the schema's template at its own slot.
type closeMandPlace struct {
	Dir      string // the sprint's own directory, from the root
	Area     string // the directory the slot's component stands in
	Pfx, Sfx string // the slot component's fixed text on either side of the sprint
}

// closeMandPlaceOf reads the template. ok is false when it names no directory above its slot.
func closeMandPlaceOf(template, slot string, sprint int) (p closeMandPlace, ok bool) {
	if slot == "" {
		return p, false
	}
	at := strings.Index(template, slot)
	if at < 0 {
		return p, false
	}
	cut := strings.LastIndex(template[:at], "/")
	if cut <= 0 {
		return p, false
	}
	comp, _, _ := strings.Cut(template[cut+1:], "/")
	pfx, sfx, _ := strings.Cut(comp, slot)
	return closeMandPlace{
		Dir:  strings.ReplaceAll(template, slot, strconv.Itoa(sprint)),
		Area: template[:cut],
		Pfx:  pfx,
		Sfx:  sfx,
	}, true
}

// isSlot says whether a directory's name is some sprint's slot: the fixed text around one or more digits.
func (p closeMandPlace) isSlot(name string) bool {
	return len(name) > len(p.Pfx)+len(p.Sfx) &&
		strings.HasPrefix(name, p.Pfx) && strings.HasSuffix(name, p.Sfx) &&
		record.CloseTextAllDigits(name[len(p.Pfx):len(name)-len(p.Sfx)])
}

// closeMandIsStory says whether a name in a sprint's directory is a story file's.
func closeMandIsStory(name string) bool {
	return strings.HasSuffix(name, ".md") && !strings.HasPrefix(name, ".")
}

// closeMandStory is one story file.
type closeMandStory struct{ Path, Name, Text string }

// closeMandStoryIDs is the two spellings an escalation names a story by. A file name that carries no story
// number is its own id.
func closeMandStoryIDs(sprint int, name string) (id, display string) {
	id = strings.TrimSuffix(name, ".md")
	const word = "story-"
	if rest, ok := strings.CutPrefix(id, word); ok {
		n := 0
		for n < len(rest) && rest[n] >= '0' && rest[n] <= '9' {
			n++
		}
		if n > 0 {
			id = word + strconv.Itoa(sprint) + "-" + rest[:n]
		}
	}
	if rest, ok := strings.CutPrefix(id, word); ok {
		return id, "Story " + rest
	}
	return id, id
}

const closeMandSelf = "lead (self-executed"

// closeMandSelfLine is the line, from 1, on which a story's Dev Agent Record says the lead did the work
// itself; 0 when it does not. The rest of the story may quote the words.
func closeMandSelfLine(text string) int {
	const head = "## Dev Agent Record"
	in := false
	for i, l := range record.CloseTextLines(text) {
		switch {
		case strings.HasPrefix(l, head):
			in = true
		case !in:
		case len(l) > 3 && strings.HasPrefix(l, "## ") && (l[3] >= 'A' && l[3] <= 'Z' || l[3] >= 'a' && l[3] <= 'z'):
			return 0
		case strings.Contains(l, closeMandSelf):
			return i + 1
		}
	}
	return 0
}

// closeMandNamed says whether a line holds an id that is not the start of a longer number. unclear says a
// character outside ASCII stands straight after it, so whether the id ends there cannot be told.
func closeMandNamed(line, id string) (named, unclear bool) {
	if id == "" {
		return false, false
	}
	for {
		at := strings.Index(line, id)
		if at < 0 {
			return false, false
		}
		end := at + len(id)
		switch {
		case end == len(line):
			return true, false
		case line[end] >= utf8.RuneSelf:
			return false, true
		case line[end] < '0' || line[end] > '9':
			return true, false
		}
		line = line[at+1:]
	}
}

// closeMandWaived says whether an escalation waives a story: its token stands on a line that names the
// story or on one of the five after it, inside the same entry. A line whose name for it is unclear ends the
// search: nothing after it waives. A story whose file name holds a backslash is waived by nothing: the escape
// it opens may be read as another name.
func closeMandWaived(pending, id, display string) bool {
	if strings.Contains(id, `\`) {
		return false
	}
	window := 0
	for _, l := range record.CloseTextLines(pending) {
		if strings.HasPrefix(l, "## ") {
			window = 0
		}
		named, unclear := closeMandNamed(l, id)
		if !named && !unclear {
			named, unclear = closeMandNamed(l, display)
		}
		if unclear {
			return false
		}
		if named {
			window = 6
		}
		if window > 0 {
			if strings.Contains(l, "DECIDED_AUTONOMOUSLY") || strings.Contains(l, "HARD_BLOCK") {
				return true
			}
			window--
		}
	}
	return false
}

// closeMandCorpus is what check 6 is given.
type closeMandCorpus struct {
	Sprint     int
	Unresolved string // why the schema gives no story directory
	Place      closeMandPlace
	Stories    []closeMandStory // the sprint's own
	ReadPath   string           // what could not be read, and why
	ReadErr    string
	Flat       int // story files in a stories directory that is in no sprint's slot; read when Stories is empty
	Pending    closeMandText
}

// closeMandRecords is check 6.
func closeMandRecords(in closeMandCorpus) closeMandCheck {
	c := closeMandCheck{N: 6, Title: "Dev Agent Record compliance (no lead self-execution without waiver)", Rule: "Check6_DEV_AGENT_RECORD"}
	matched, flat := strconv.Itoa(len(in.Stories)), strconv.Itoa(in.Flat)
	switch {
	case in.Unresolved != "":
		c.Rule = "Check6_STORIES_DIR_UNRESOLVED"
		c = c.broken("", "the story corpus location could not be resolved from the sprint status schema: "+in.Unresolved+". This check has no directory to read, so it verified NOTHING; that fails rather than skips.")
		c.Note = "the corpus location did not resolve"
		return c
	case in.ReadErr != "":
		return c.broken(in.ReadPath, "cannot be read: "+in.ReadErr)
	case len(in.Stories) == 0 && in.Flat == 0:
		return c.skip("the story corpus is empty (0 story files in '" + in.Place.Dir + "', and 0 in any stories/ directory under " + in.Place.Area + " outside a sprint slot; other sprints' slots are not counted)")
	case len(in.Stories) == 0:
		c.Rule = "Check6_GLOB_MATCHED_NOTHING"
		return c.fail("0 of "+flat+" story file(s) sit in this sprint's directory", closeMandWhy{Path: in.Place.Dir, Text: "no story file sits here, but " + flat + " story file(s) sit in a stories/ directory under '" + in.Place.Area + "' that is in NO sprint slot -- the flat layout, shared across sprints. Other sprints' slot directories are not counted: their stories are not this sprint's. The tree has not been migrated to one directory a sprint; until it is, the sprint's Dev Agent Record compliance is unverified."})
	}
	var whys []closeMandWhy
	for _, s := range in.Stories {
		line := closeMandSelfLine(s.Text)
		if line == 0 {
			continue
		}
		if in.Pending.Kind == closeMandUnreadable {
			return c.broken(in.Pending.Path, "cannot be read, and "+s.Path+" needs a waiver from it: "+in.Pending.Err)
		}
		id, display := closeMandStoryIDs(in.Sprint, s.Name)
		if in.Pending.Kind == closeMandFile && closeMandWaived(in.Pending.Data, id, display) {
			continue
		}
		whys = append(whys, closeMandWhy{Path: s.Path, Line: line, Text: "the Dev Agent Record contains '" + closeMandSelf + "' but no DECIDED_AUTONOMOUSLY or HARD_BLOCK waiver for '" + base.ShownName(display) + "' (or '" + base.ShownName(id) + "') is in " + in.Pending.Path + ". A name with a character outside ASCII straight after it does not count, and nothing below it does. The waiver must be the '## ' entry that NAMES this story: the token has to sit on the naming line or within the 5 lines after it, inside that same entry. A token in a neighbouring entry does not waive this story, and neither does an entry naming a longer id this one is a prefix of."})
	}
	if len(whys) > 0 {
		return c.fail("", whys...)
	}
	return c.pass(matched + " story file(s) verified")
}
