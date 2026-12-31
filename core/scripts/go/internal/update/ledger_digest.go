package update

import (
	"fmt"

	"ai-dlc/internal/base"
)

// ledgerDigestRun prints the index, the digest and the heading of every block of one file, for writing a row
// of the refusal record.
func ledgerDigestRun(w base.World, args []string) base.Result {
	cannot := func(format string, a ...any) base.Result {
		fmt.Fprintf(w.Stderr, "%s: %s\n", LedgerDigestVerb, fmt.Sprintf(format, a...))
		return base.Result{Exit: 2}
	}
	if len(args) != 1 || args[0] == "" {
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
	blocks, dropped, err := ledgerBlocks(doc)
	if err != nil {
		return cannot("%s %v", shown, err)
	}
	if dropped {
		fmt.Fprintf(w.Stderr, "%s: %s has text above its first heading, which is in no block\n", LedgerDigestVerb, shown)
	}
	for _, b := range blocks {
		fmt.Fprintf(w.Stdout, "%d\t%s\t%s\n", b.Index, b.Digest, base.ShownLine(b.Heading))
	}
	if len(blocks) == 0 {
		return base.Result{Status: "SKIP", Reason: "empty"}
	}
	return base.Result{}
}
