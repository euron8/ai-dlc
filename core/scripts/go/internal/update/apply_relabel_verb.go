package update

import (
	"fmt"

	"ai-dlc/internal/base"
)

func init() {
	base.Register(base.Verb{Name: ApplyTokensVerb, Run: applyLeftoverTokens})
	base.Register(base.Verb{Name: ApplyAdoptVerb, Usage: "[--gate-types <list>] [--entry <path> --gate-types <list>]... [--write]", Run: applyAdopt})
	base.Register(base.Verb{Name: ApplyRelabelVerb, Usage: "[--dist <dir>] [--theirs <ref>] [--write]", Run: applyRelabel})
}

// applyRelabel labels the extension headings that share a number with core: with the installed core, and with the
// release's when --theirs names one.
func applyRelabel(w base.World, args []string) base.Result {
	refuse := func(why any) base.Result { return base.Refuse(w, "%s: %v", ApplyRelabelVerb, why) }
	var dist, theirs string
	var write bool
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--write":
			write = true
		case "--dist", "--theirs":
			if i+1 == len(args) || args[i+1] == "" {
				return refuse(args[i] + " needs a value")
			}
			if args[i] == "--dist" {
				dist = args[i+1]
			} else {
				theirs = args[i+1]
			}
			i++
		default:
			return refuse("not an argument: " + base.ShownName(args[i]))
		}
	}
	if dist != "" && theirs == "" {
		return refuse("--dist goes with --theirs")
	}
	p, err := applyProj(w, Proj{})
	if err != nil {
		return refuse(err)
	}
	r, sides, words := ClassifyRefs{Proj: p}, ClassifySides{Installed: true}, []string{}
	if theirs != "" {
		if r.Dist, err = applyDistOf(w, p, dist); err == nil {
			r.Theirs, err = r.Dist.Commit(theirs)
		}
		if err != nil {
			return refuse(err)
		}
		r.Base, sides.Theirs, words = r.Theirs, true, append(words, "--theirs", r.Theirs)
		if dist != "" {
			words = append([]string{"--dist", r.Dist.Dir()}, words...)
		}
	}
	hits := ClassifyCollisions(w, r, sides)
	if err := hits.Err(); err != nil {
		return refuse(err)
	}
	own, err := applyRelabelOwn(p, hits.Rows)
	if err != nil {
		return refuse(err)
	}
	edits, rows := applyRelabelEdits(own)
	for _, n := range hits.Notes {
		rows = append(rows, ApplyRow{Kind: ApplyNote, Code: "relabel-not-compared", Subject: classifyLayerExtensions, Detail: applyOneLine(n)})
	}
	for _, row := range rows {
		line, err := ApplyRowLine(row)
		if err != nil {
			return refuse(err)
		}
		fmt.Fprintln(w.Stdout, line)
	}
	if len(edits) == 0 && len(rows) > 0 {
		return base.Result{} // the rows say all there is
	}
	return applyRelabelRun(w, edits, write, NextStep(ApplyRelabelVerb, append(words, "--write")...))
}
