package checks

import (
	"slices"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// SuppressAside is an expired suppression of a core check that was set aside, and the failing row of the gate
// metrics behind it: its time and the type of the gate that wrote it. There is one for each such row: a story
// that holds the check has its own, with the sprint and the story; a row that names no story has neither.
type SuppressAside struct {
	Check, At, Gate string
	Sprint          int
	Story           string
}

// SuppressRepaired is the rule of SuppressVerb on the same words, with the finding SuppressRuleExpired of these
// core checks set aside and returned. Every other finding stands, that of a check not named too. No verb reaches
// it with a check named: the gate's first half does, for a check it has judged again.
func SuppressRepaired(w base.World, args, checks []string) (base.Result, []SuppressAside) {
	return suppressRuleRun(w, args, checks, suppressOwn{})
}

// SuppressRepairedStory is SuppressRepaired for the gate 3 of one story of a sprint: an expired suppression whose
// failing rows all hold other stories is passed over too. Those rows stay: this story's PASS clears none of them.
func SuppressRepairedStory(w base.World, args, checks []string, sprint int, story string) (base.Result, []SuppressAside) {
	return suppressRuleRun(w, args, checks, suppressOwn{Sprint: sprint, Story: story})
}

// suppressOwn is the story a gate 3 judges; the zero value for none.
type suppressOwn struct {
	Sprint int
	Story  string
}

// others says whether every one of these rows holds a story that is not this one.
func (o suppressOwn) others(rows []suppressGate) bool {
	return o.Story != "" && !slices.ContainsFunc(rows, func(g suppressGate) bool {
		return g.Story == "" || record.StoryKey(g.Story) == record.StoryKey(o.Story) && g.Sprint == o.Sprint
	})
}
