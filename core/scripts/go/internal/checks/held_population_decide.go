package checks

import (
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// heldMember is one held story as the gate population reads it.
type heldMember struct {
	ID    string // the id of its first hold line
	Story int    // -1 when the id names no story
}

// heldMembers is every held story once, in snapshot order, and the hold lines outside the grammar.
func heldMembers(items []heldItem, stories []heldStory) (members []heldMember, malformed []string) {
	seen := map[heldMember]bool{}
	for _, it := range items {
		if !it.OK {
			malformed = append(malformed, it.Text)
			continue
		}
		m := heldMember{ID: it.Hold.ID, Story: heldResolve(stories, it.Hold.ID)}
		as := m
		if m.Story >= 0 {
			as.ID = "" // two ids of one story are one
		}
		if !seen[as] {
			seen[as] = true
			members = append(members, m)
		}
	}
	return members, malformed
}

var (
	heldAuthRE  = regexp.MustCompile(`^[ \t]*(?:[->][ \t]*)?(?:\*\*)?Operator authorization:`)
	heldTimedRE = regexp.MustCompile(`^\*\*Timed decision:\*\*.*?(DP-[0-9]+-[0-9]+)`)
)

// heldRuling is what one escalation entry can rule a hold by.
type heldRuling struct {
	Header string
	Auth   []string // its operator authorization lines
	Timed  string   // its timed decision, "" for none and for an entry that names two
}

// heldRulingOf reads an entry. A `# ` heading ends it: what stands under one rules nothing.
func heldRulingOf(e record.SuppressEntry) heldRuling {
	r := heldRuling{Header: e.Header, Timed: e.TimedID}
	named := false
	for _, l := range e.Body {
		l = strings.TrimSuffix(l, "\r")
		if strings.HasPrefix(l, "# ") {
			break
		}
		if heldAuthRE.MatchString(l) {
			r.Auth = append(r.Auth, l)
		}
		if m := heldTimedRE.FindStringSubmatch(l); m != nil {
			named = true
			if m[1] != e.TimedID {
				r.Timed = ""
			}
		}
	}
	if !named {
		r.Timed = ""
	}
	return r
}

// heldAuthorizes says whether one of an entry's authorization lines names the story, by the id its hold gives or
// by a name of its own.
func heldAuthorizes(r heldRuling, stories []heldStory, m heldMember) bool {
	s := stories[m.Story]
	longer := heldOtherNames(stories, m.Story)
	for _, l := range r.Auth {
		for _, token := range []string{m.ID, s.Key, s.Dotted, s.Stem} {
			if HeldNames(l, token, longer) {
				return true
			}
		}
	}
	return false
}

// heldFirstLine is the first line of a text, less the blanks at its end.
func heldFirstLine(s string) string {
	first, _, _ := strings.Cut(s, "\n")
	return base.TrimBlank(first)
}
