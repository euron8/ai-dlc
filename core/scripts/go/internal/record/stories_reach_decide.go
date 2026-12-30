package record

import (
	"slices"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// A path as a command writes it can reach a story without naming it: a step can be a pattern of file names. Reaches
// judges such a path against the place of the stories and against nothing else that is protected.

// storiesShipped is where the stories lie when no schema says another place.
var storiesShipped = StoriesPlace{OutputName + "/planning-artifacts/s{sprint}/stories", "{sprint}"}

// storiesSprintDigits is how many digits of a sprint's number a pattern may give one by one. A number that is written
// out is of any length.
const storiesSprintDigits = 6

// PathSteps are the steps of a path as text: no empty step and no dot, and a step up takes the one before it off. A
// step up with nothing before it stays, and a path from the disk's root keeps its first, empty step.
func PathSteps(path string) (steps []string) {
	for i, s := range strings.Split(path, "/") {
		last := len(steps) - 1
		switch {
		case s == "" && i == 0 && path != "":
			steps = append(steps, "")
		case s == "" || s == ".":
		case s == ".." && last >= 0 && steps[last] != ".." && steps[last] != "":
			steps = steps[:last]
		case s == ".." && last >= 0 && steps[last] == "": // above the disk's root is the root
		default:
			steps = append(steps, s)
		}
	}
	return steps
}

// Reaches says whether a path from the project root, whose steps may be patterns of file names, can be a story's: a
// `.md` file below a directory named stories, or one in the place of the stories. With spread the last step is a
// pattern that the shell itself reads, so `*` is every name that it can be. What the set excludes is no story.
func (s ProtectedSet) Reaches(path string, spread bool) bool {
	steps := PathSteps(s.inProject(strings.Join(PathSteps(path), "/")))
	last := len(steps) - 1
	if last < 1 {
		return false
	}
	if spread && storiesCanEndMD(steps[last]) && !strings.HasSuffix(steps[last], ".md") {
		if s.excluded(s.Normalize(strings.Join(steps, "/"))) {
			return false // `*.archive.*`
		}
		steps[last] = "x.md"
	}
	if !strings.HasSuffix(steps[last], ".md") || s.excluded(s.Normalize(strings.Join(steps, "/"))) {
		return false
	}
	if at := slices.Index(steps, "stories"); at > 0 && at < last {
		return true
	}
	if !s.Stories.slotted() {
		return false
	}
	place := strings.Split(s.Stories.Template, "/")
	for i := range steps {
		// In the middle of a path the place begins only where its first directory is written.
		if (i == 0 || steps[i] == place[0]) && s.Stories.holds(place, steps[i:], false) {
			return true
		}
	}
	return false
}

// Near says whether a directory, from the project root, may be one from which a command reaches a story that it does not
// reach from everywhere: the root, or one below the first directory of the place or below a stories directory. A
// path from elsewhere that writes that first directory by its name is a story from everywhere. One that writes it by a
// pattern, or a place whose first directory names the sprint, is seen only while the directory it starts from is kept.
func (s ProtectedSet) Near(dir string) bool {
	steps := PathSteps(s.inProject(dir))
	if len(steps) == 0 || dir == s.Root || slices.Contains(steps, "stories") {
		return true
	}
	if !s.Stories.slotted() {
		return false
	}
	first, _, _ := strings.Cut(s.Stories.Template, "/")
	return slices.Contains(steps, first) || s.Stories.canBe(steps[0], first)
}

// holds says whether steps can go through the directories of place to something below them. deep says that a
// directory of the place is behind already: only then is `**` any number of steps, or `**/*.md` would be a story.
func (p StoriesPlace) holds(place, steps []string, deep bool) bool {
	switch {
	case len(place) == 0 || len(steps) == 0:
		return len(place) == 0 && len(steps) > 0
	case steps[0] == "**" && deep:
		for len(steps) > 1 && steps[1] == "**" {
			steps = steps[1:]
		}
		return p.holds(place[1:], steps, true) || p.holds(place, steps[1:], true)
	}
	return p.canBe(steps[0], place[0]) && p.holds(place[1:], steps[1:], true)
}

// storiesSet is a set of characters in a step, which stands for one, and storiesDigit a number written out.
var (
	storiesSet   = regexp.MustCompile(`\[[!^]?\]?(?:\[:[a-z]+:\]|[^]])*\]`)
	storiesDigit = regexp.MustCompile(`[0-9]+`)
)

// canBe says whether a step, which may be a pattern, can be the directory that one step of the place names.
func (p StoriesPlace) canBe(step, name string) bool {
	if !strings.Contains(name, p.Slot) {
		return step == name || strings.ContainsAny(step, "*?[") && protectedGlob(step, name)
	}
	wide := storiesDigit.ReplaceAllString(storiesSet.ReplaceAllString(step, "?"), "?")
	name = storiesDigit.ReplaceAllString(strings.ReplaceAll(name, p.Slot, "\x00"), "0")
	for n := 1; n <= storiesSprintDigits; n++ {
		if protectedGlob(wide, strings.ReplaceAll(name, "\x00", strings.Repeat("0", n))) {
			return true
		}
	}
	return false
}

// storiesCanEndMD says whether a step is a pattern that a name ending in `.md` can match.
func storiesCanEndMD(step string) bool {
	if !strings.ContainsAny(step, "*?[") {
		return false
	}
	step = storiesSet.ReplaceAllString(step, "?")
	tail := step[strings.LastIndex(step, "*")+1:]
	for i := 1; i <= min(len(tail), len(".md")); i++ {
		if c := tail[len(tail)-i]; c != '?' && c != ".md"[len(".md")-i] {
			return false
		}
	}
	return true
}
