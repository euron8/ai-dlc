package base

import "fmt"

// The verbs that say where the project is.
const (
	PathsRootVerb   = "paths root"
	PathsLayoutVerb = "paths layout"
)

// PathsRoot prints the project root.
func PathsRoot(w World, args []string) Result {
	if len(args) != 0 {
		return Usage(w, PathsRootVerb)
	}
	fmt.Fprintln(w.Stdout, w.Root)
	return Result{}
}

// PathsLayout prints "distribution" or "installed".
func PathsLayout(w World, args []string) Result {
	if len(args) != 0 {
		return Usage(w, PathsLayoutVerb)
	}
	fmt.Fprintln(w.Stdout, LayoutName(w.Layout))
	return Result{}
}

func init() {
	Register(Verb{Name: PathsRootVerb, Usage: "", Run: PathsRoot})
	Register(Verb{Name: PathsLayoutVerb, Usage: "", Run: PathsLayout})
}
