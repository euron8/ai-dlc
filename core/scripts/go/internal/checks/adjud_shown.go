package checks

import (
	"fmt"
	"io"
	"strings"

	"ai-dlc/internal/base"
)

// checksRefuse is base.Refuse with one line, whatever the names in it hold.
func checksRefuse(w base.World, format string, a ...any) base.Result {
	return base.Refuse(w, "%s", checksLine(format, a...))
}

// checksSay prints one line, whatever the names in it hold. The line end the format closes with is the line's.
func checksSay(to io.Writer, format string, a ...any) {
	fmt.Fprintln(to, checksLine(strings.TrimSuffix(format, "\n"), a...))
}
