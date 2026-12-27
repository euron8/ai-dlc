package update

import (
	"slices"

	"ai-dlc/internal/base"
)

// ClassifyMachinery is every distribution path either commit holds that belongs to the update's own machinery,
// sorted, the Go tree included. An error is never an empty list.
func ClassifyMachinery(d *Dist, from, theirs string) ([]string, error) {
	var out []string
	for _, ref := range []string{from, theirs} {
		files, err := d.Files(ref)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			if classifyIsMachinery(f.Path) {
				out = append(out, f.Path)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// ClassifyMachineryChanged is those of them that differ between the two commits.
func ClassifyMachineryChanged(d *Dist, from, theirs string) ([]string, error) {
	changes, err := d.Changes(from, theirs)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, c := range changes {
		if classifyIsMachinery(c.Path) {
			out = append(out, c.Path)
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// classifyWorld is w as if the program had been started in r's project: what the packages below read and write
// is that project's, and every command they start has the variables of DistGitVars dropped.
func classifyWorld(w base.World, r ClassifyRefs) base.World {
	w.Root, w.Cwd, w.Layout = r.Proj.Root(), r.Proj.Root(), base.Installed
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		if c.Dir == "" {
			c.Dir = r.Proj.Root()
		}
		c.Unset = append(slices.Clone(c.Unset), DistGitVars()...)
		return run(c)
	}
	return w
}
