package checks

import (
	"fmt"

	"ai-dlc/internal/base"
)

// checksLine is one line of what a verb says. A file name that holds a line end or a control character, or is not
// UTF-8, is in it quoted, as base.ShownName quotes it, so that it prints no line of its own; every other line is
// as fmt.Sprintf gives it.
func checksLine(format string, a ...any) string {
	s := fmt.Sprintf(format, a...)
	if base.ShownName(s) == s {
		return s
	}
	return base.ShownName(fmt.Sprintf(format, checksShown(a)...))
}

// checksShown is a format's arguments with each text among them as base.ShownName prints it. An error stays the
// error it is, so that it can still be asked for.
func checksShown(a []any) []any {
	out := make([]any, len(a))
	for i, v := range a {
		if s, ok := v.(string); ok {
			v = base.ShownName(s)
		}
		out[i] = v
	}
	return out
}

// checksErrorf is fmt.Errorf with the names in it quoted as checksLine quotes them.
func checksErrorf(format string, a ...any) error {
	err := fmt.Errorf(format, a...)
	if s := err.Error(); base.ShownName(s) == s {
		return err
	}
	return fmt.Errorf(format, checksShown(a)...)
}
