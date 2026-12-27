package release

import (
	"fmt"

	"ai-dlc/internal/base"
)

// RenderDoc is a rendered file as it should stand: its path from the root and its whole text. Findings are
// what kept it from being rendered; with any, Text is not to be written.
type RenderDoc struct {
	Rule, Path, Text, Verb string
	Findings               []base.Finding
}

type renderer func(w base.World) (RenderDoc, error)

// renderWrite writes a document. Nothing is written when its source gave less than a whole document.
func renderWrite(w base.World, render renderer) base.Result {
	d, err := render(w)
	if err != nil {
		return base.Refuse(w, "render: %s", repoShown(err.Error()))
	}
	if len(d.Findings) > 0 {
		return base.Result{Exit: 1, Findings: d.Findings}
	}
	mode := uint32(0o644)
	in, err := w.FS.Lstat(repoAt(w, d.Path))
	switch {
	case base.NothingThere(err):
	case err != nil:
		return base.Refuse(w, "%s: %s cannot be read: %v", d.Verb, d.Path, err)
	case !in.IsRegular:
		return base.Refuse(w, "%s: %s is no plain file", d.Verb, d.Path)
	default:
		mode = in.Mode & 0o777
	}
	if err := w.FS.WriteFile(repoAt(w, d.Path), []byte(d.Text), mode); err != nil {
		return base.Refuse(w, "%s: %s was not written: %v", d.Verb, d.Path, err)
	}
	fmt.Fprintf(w.Stdout, "%s: wrote %s\n", d.Verb, d.Path)
	return base.Result{}
}

// renderCheck compares a document with what stands in the tree and writes nothing.
func renderCheck(w base.World, render renderer) base.Result {
	d, err := render(w)
	if err != nil {
		return base.Refuse(w, "check: %s", repoShown(err.Error()))
	}
	if len(d.Findings) > 0 {
		return base.Result{Exit: 1, Findings: d.Findings}
	}
	have, err := w.FS.ReadFile(repoAt(w, d.Path))
	if base.NothingThere(err) {
		return base.Result{Exit: 1, Findings: []base.Finding{repoFind(d.Rule, d.Path, 0, "the file is not there; run `ai-dlc-release %s`", d.Verb)}}
	}
	if err != nil {
		return base.Refuse(w, "check: %s cannot be read: %v", d.Path, err)
	}
	if line := renderDiffers(string(have), d.Text); line > 0 {
		return base.Result{Exit: 1, Findings: []base.Finding{repoFind(d.Rule, d.Path, line,
			"the file is not what its source renders, from this line on; run `ai-dlc-release %s`", d.Verb)}}
	}
	return base.Result{}
}
