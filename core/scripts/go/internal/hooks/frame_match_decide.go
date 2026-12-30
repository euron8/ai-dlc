package hooks

import (
	"sort"

	regexp "ai-dlc/internal/base/lazyre"
)

// frameMatchField is the payload field an event's matchers select on: the tool's name on the two tool
// events, the source on SessionStart, the trigger on the two compaction events, the notification's type on
// Notification. The other events have no matcher and the field is empty.
func frameMatchField(p Payload) string {
	switch p.Event {
	case evPre, evPost:
		return p.ToolName
	case evStart:
		return p.Source
	case evPreC, evPostC:
		return p.Trigger
	case evNotify:
		return p.NotificationType
	}
	return ""
}

// frameMatches says whether a row's Match takes a name. An empty Match and the one character "*" take every
// name. Any other is a pattern that must match the name whole, so "Edit" does not take "NotebookEdit".
func frameMatches(match, name string) (bool, error) {
	if match == "" || match == "*" {
		return true, nil
	}
	re, err := regexp.Compile("^(?:" + match + ")$")
	if err != nil {
		return false, err
	}
	return re.MatchString(name), nil
}

// frameSel is one row chosen for a payload. Broken is set when the row's Match cannot be compiled: such a
// row is not skipped, it is a row that could not run.
type frameSel struct {
	Row    Row
	Broken string
}

// frameSelect returns the rows of one event and phase whose Match takes the name, in Order.
func frameSelect(rows []Row, event, name string, phase int) []frameSel {
	var out []frameSel
	for _, r := range rows {
		if r.Event != event || r.Phase != phase {
			continue
		}
		ok, err := frameMatches(r.Match, name)
		switch {
		case err != nil:
			out = append(out, frameSel{Row: r, Broken: "its matcher is not a pattern: " + err.Error()})
		case ok:
			out = append(out, frameSel{Row: r})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Row.Order < out[j].Row.Order })
	return out
}
