package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// ledgerIDsRun prints every entry id of one ledger and whether its entry is open or closed. It needs no
// project.
func ledgerIDsRun(w base.World, args []string) base.Result {
	cannot := func(format string, a ...any) base.Result {
		fmt.Fprintf(w.Stderr, "%s: %s\n", LedgerIdsVerb, fmt.Sprintf(format, a...))
		return base.Result{Exit: 2}
	}
	if len(args) != 1 || args[0] == "" || strings.HasPrefix(args[0], "-") {
		return cannot("it takes one file")
	}
	shown := base.ShownName(args[0])
	path, err := base.PhysicalFile(w.FS, w.Cwd, args[0])
	if err != nil {
		return cannot("%s cannot be resolved: %v", shown, err)
	}
	if info, err := w.FS.Stat(path); err != nil {
		return cannot("%s cannot be read: %v", shown, err)
	} else if !info.IsRegular {
		return cannot("%s is not a file", shown)
	}
	doc, err := w.FS.ReadFile(path)
	if err != nil {
		return cannot("%s cannot be read: %v", shown, err)
	}
	if err := ledgerTextOK(doc); err != nil {
		return cannot("%s %v", shown, err)
	}
	ids := ledgerIDs(doc, ledgerGrammarSays(doc))
	for _, e := range ids.Listed {
		state := "open"
		if e.Closed {
			state = "closed"
		}
		fmt.Fprintf(w.Stdout, "%s\t%s\n", e.ID, state)
	}
	for _, s := range ids.Stray {
		fmt.Fprintf(w.Stderr, "%s: line %d: %s leads the line and opens no entry of that id\n", LedgerIdsVerb, s.Line, s.ID)
	}
	for _, e := range ids.NoID {
		fmt.Fprintf(w.Stderr, "%s: line %d: the entry %s has no id\n", LedgerIdsVerb, e.Line, base.ShownName(e.Text))
	}
	fmt.Fprintf(w.Stderr, "%s: entries with no id: %d\n", LedgerIdsVerb, len(ids.NoID))
	fmt.Fprintf(w.Stderr, "%s: lines that lead with an id and open no entry of that id: %d\n", LedgerIdsVerb, len(ids.Stray))
	return base.Result{}
}
