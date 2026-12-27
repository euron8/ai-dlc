package state

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// SessionResumeRangesRun is the verb over SessionResumeRanges. It prints the answer and nothing else on
// standard output; no ranges is exit 0 with nothing printed.
func SessionResumeRangesRun(w base.World, args []string) base.Result {
	if len(args) != 2 && (len(args) != 3 || args[2] != "--headings") {
		return base.Usage(w, SessionResumeRangesVerb)
	}
	value, file := args[0], args[1]
	name, _, ok := sessionValue(value)
	if !ok {
		return sessionCannot(w, "%s: '%s' is not <file>.md#<value>", SessionResumeRangesVerb, value)
	}
	if last := file[strings.LastIndex(file, "/")+1:]; name != last {
		return sessionCannot(w, "%s: '%s' does not name %s", SessionResumeRangesVerb, value, last)
	}
	st, err := w.FS.Stat(file)
	if err != nil {
		return sessionCannot(w, "%s: cannot read %s: %v", SessionResumeRangesVerb, file, err)
	}
	if !st.IsRegular {
		return sessionCannot(w, "%s: %s is not a plain file", SessionResumeRangesVerb, file)
	}
	data, err := w.FS.ReadFile(file)
	if err != nil {
		return sessionCannot(w, "%s: cannot read %s: %v", SessionResumeRangesVerb, file, err)
	}
	out, err := SessionResumeRanges(value, data, len(args) == 3)
	if err != nil {
		return sessionCannot(w, "%s: %s: %v", SessionResumeRangesVerb, file, err)
	}
	fmt.Fprint(w.Stdout, out)
	return base.Result{}
}
