package record

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// SprintCloseVerb marks the sprint done and writes the close block.
const SprintCloseVerb = "sprint close"

const sprintCloseUsage = "--evidence <text> [--sprint <N>] [--closed-at <date>] [--retro-doc <path>] [--root <dir>]"

// SprintClose is the verb. It is the only writer of the close block. A second close with the same inputs
// writes nothing.
func SprintClose(w base.World, args []string) base.Result {
	vals, ok := sprintArgs(args, map[string]bool{"--evidence": true, "--sprint": true, "--closed-at": true, "--retro-doc": true, "--root": true})
	if !ok || vals["--evidence"] == "" {
		return base.Usage(w, SprintCloseVerb)
	}
	// Each value is written on one line of the file: a line break in one would write keys of its own.
	for _, f := range []string{"--evidence", "--closed-at", "--retro-doc"} {
		if strings.ContainsAny(vals[f], "\r\n") {
			return base.Refuse(w, "sprint close: %s holds a line break; the value is written on one line of the file", f)
		}
	}
	want, hasWant := 0, false
	if v, given := vals["--sprint"]; given {
		n, err := strconv.Atoi(v)
		if err != nil || !sprintDigits.MatchString(v) {
			return base.Usage(w, SprintCloseVerb)
		}
		want, hasWant = n, true
	}
	s, err := SprintLoadSchema(w)
	if err != nil {
		return sprintResult(w, SprintCloseVerb, err)
	}
	tree, err := SprintTree(w, vals["--root"])
	if err != nil {
		return sprintResult(w, SprintCloseVerb, err)
	}
	var views []sprintCloseView
	var seen []sprintSeen
	for _, name := range SprintViews {
		got, err := sprintLook(w, SprintViewPath(tree, name))
		if err != nil {
			return sprintResult(w, SprintCloseVerb, err)
		}
		seen = append(seen, got)
		if got.Kind == sprintIsAFile {
			f, err := sprintParsed(s, got.Data, got.Path)
			if err != nil {
				return sprintResult(w, SprintCloseVerb, err)
			}
			views = append(views, sprintCloseView{View: name, Path: got.Path, Raw: string(got.Data), File: f})
		}
	}
	root := "" // for a printed command
	if _, given := vals["--root"]; given || tree != w.Root {
		root = tree
	}
	writes, refusal := sprintClosePlan(s, views, want, hasWant, vals["--evidence"], vals["--closed-at"], vals["--retro-doc"], root)
	if refusal != nil {
		fmt.Fprintf(w.Stderr, "sprint close: %s\n", base.ShownName(refusal[0]))
		for _, ln := range refusal[1:] {
			fmt.Fprintln(w.Stderr, base.ShownName(ln))
		}
		return base.Result{Exit: 1}
	}
	changes := false
	for _, wr := range writes {
		changes = changes || wr.Changed
	}
	if linked := sprintAliased(w, sprintSeenPaths(seen)); linked != "" && changes {
		fmt.Fprintf(w.Stderr, "sprint close: %s\n", base.ShownName(linked))
		return base.Result{Exit: 1}
	}
	if err := sprintUnchanged(w, seen); err != nil {
		return sprintResult(w, SprintCloseVerb, err)
	}
	var written []string
	for _, wr := range writes {
		if !wr.Changed {
			continue
		}
		err := sprintStill(w, seen, wr.Path)
		if err == nil {
			err = sprintWrite(w, wr.Path, []byte(wr.Data), wr.View+" close")
		}
		if err != nil {
			res := sprintResult(w, SprintCloseVerb, err)
			if len(written) > 0 {
				fmt.Fprintf(w.Stderr, "sprint close: the earlier writes are in place (%s); re-run to complete the close.\n", base.ShownName(strings.Join(written, "; ")))
			}
			return res
		}
		written = append(written, wr.Path)
	}
	if len(written) == 0 {
		fmt.Fprintln(w.Stdout, "sprint close: already closed (no-op)")
		return base.Result{}
	}
	fmt.Fprintln(w.Stdout, "sprint close: closed the sprint (status done and the close block)")
	for _, p := range written {
		fmt.Fprintf(w.Stdout, "  %s\n", base.ShownName(p))
	}
	return base.Result{}
}

func init() {
	base.Register(base.Verb{Name: SprintCloseVerb, Usage: sprintCloseUsage, Run: SprintClose})
}
