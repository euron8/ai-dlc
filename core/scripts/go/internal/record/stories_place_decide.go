package record

import (
	"regexp"
	"strings"
)

// StoriesPlace is the declared stories directory from the project root, with Slot standing for the sprint.
type StoriesPlace struct{ Template, Slot string }

// StoriesPlace is where a schema declares the stories to lie. A directory with a step that is empty, `.` or `..` is an
// error: no path from git is spelled that way, so nothing would be found under it.
func (s *SprintSchema) StoriesPlace() (StoriesPlace, error) {
	if !PlainSteps(s.StoriesDirT) {
		return StoriesPlace{}, sprintBroken("the schema declares the stories in %q, a path with an empty step, `.` or `..`", s.StoriesDirT)
	}
	return StoriesPlace{s.StoriesDirT, s.SprintSlot}, nil
}

// Dir is one sprint's directory. The sprint goes in as it was given, a leading zero included.
func (p StoriesPlace) Dir(sprint string) string {
	return strings.ReplaceAll(p.Template, p.Slot, sprint)
}

// step is where the last steps of the declared directory begin that tell a sprint's stories from any other's: the
// step that names the sprint, or the step above when that one is the bare number.
func (p StoriesPlace) step() int {
	pre, post, _ := strings.Cut(p.Template, p.Slot)
	from := strings.LastIndex(pre, "/") + 1
	if from == len(pre) && (post == "" || post[0] == '/') && from > 0 {
		from = strings.LastIndex(pre[:from-1], "/") + 1
	}
	return from
}

// Tail is one sprint's directory from that step on: what every spelling of it ends in.
func (p StoriesPlace) Tail(sprint string) string {
	return strings.ReplaceAll(p.Template[p.step():], p.Slot, sprint)
}

// SprintOf is the sprint whose stories directory a path lies under, "" for none. The path may be spelled from
// anywhere.
func (p StoriesPlace) SprintOf(path string) string { return p.sprint(path, "") }

// SprintAt is the sprint whose stories directory holds the file itself, "" for none.
func (p StoriesPlace) SprintAt(file string) string { return p.sprint(file, `[^/]+$`) }

func (p StoriesPlace) sprint(path, rest string) string {
	tail := strings.ReplaceAll(regexp.QuoteMeta(p.Template[p.step():]), regexp.QuoteMeta(p.Slot), `([0-9]+)`)
	m := regexp.MustCompile(`(?:^|/)` + tail + `/` + rest).FindStringSubmatch(path)
	if m == nil {
		return ""
	}
	for _, n := range m[1:] { // a directory that names the sprint twice
		if n != m[1] {
			return ""
		}
	}
	return m[1]
}

// PlainSteps says that no step of a path is empty, `.` or `..`.
func PlainSteps(path string) bool {
	for _, s := range strings.Split(path, "/") {
		if s == "" || s == "." || s == ".." {
			return false
		}
	}
	return true
}
