package update

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// ClassifyRegister moves the project's edits of one core file, named by its distribution path, into an override and an
// extension and puts the base release's copy back. With write false it changes nothing and says what it would do. The
// override is written first, then the extension, core last, so a stop between two leaves every edit in some file, and
// a second run finishes. Beside an error the answer names what was written before it.
func ClassifyRegister(w base.World, r ClassifyRefs, core string, write bool) (ClassifyRegistered, error) {
	no := func(outcome, format string, args ...any) (ClassifyRegistered, error) {
		return ClassifyRegistered{Outcome: outcome, Lines: []string{fmt.Sprintf(format, args...)}}, nil
	}
	installed, placed := base.MapToInstalled(core)
	if !placed || !strings.HasPrefix(core, "core/") || base.ShownName(core) != core {
		return ClassifyRegistered{}, fmt.Errorf("%s is not the distribution's path of a core file (core/team-roles/dev.md is one)", base.ShownName(core))
	}
	if err := projGuard(installed); err != nil {
		return ClassifyRegistered{}, err
	}
	p, ok := classifyRegisterPlaces(core)
	if !ok {
		return no(ClassifyNoLayerGrain, "%s: a layer file replaces or adds a section of the ai-dlc skill's files and of the roles, and of nothing else. "+
			"Keep the project's version, which every pull reports again, or take the change upstream. When the release already holds the change, put its copy back.", core)
	}
	theirs, present, err := r.Dist.Show(r.Base, core)
	if err != nil {
		return ClassifyRegistered{}, err
	}
	if !present {
		return no(ClassifyRegisterNotThere, "%s is not in the base release %s", core, r.Base)
	}
	info, present, err := r.Proj.Lstat(installed)
	if err != nil {
		return ClassifyRegistered{}, err
	}
	if !present {
		return no(ClassifyRegisterNotThere, "the project has no %s", installed)
	}
	if !info.IsRegular {
		return ClassifyRegistered{}, fmt.Errorf("%s is a link or a directory, and only a plain file can be put back", installed)
	}
	ours, _, err := r.Proj.Read(installed)
	if err != nil {
		return ClassifyRegistered{}, err
	}
	next := "Then ask again: " + applyRun(ClassifyRegisterVerb, "--base", r.Base, "--theirs", r.Theirs, "--dist", r.Dist.Dir(), core)
	plan, err := classifyRegisterRead(p, r.Base, theirs, ours, func(a, b []byte) ([]ClassifyBlock, error) { return ClassifyBlocks(w, a, b) })
	if err != nil {
		return ClassifyRegistered{}, err
	}
	out := ClassifyRegistered{Outcome: plan.outcome, Lines: plan.lines}
	if plan.outcome != ClassifyWouldRegister {
		if plan.outcome == ClassifyNotConserved {
			out.Lines = append(out.Lines, next)
		}
		return out, nil
	}

	type layer struct {
		rel  string
		text []byte
		done *string
		held bool
	}
	layers := []layer{{rel: p.override, text: plan.override, done: &out.Override}}
	if plan.extension != nil {
		layers = append(layers, layer{rel: p.extension, text: plan.extension, done: &out.Extension})
	}
	for i := range layers {
		l := &layers[i]
		info, there, err := r.Proj.Lstat(l.rel)
		if err != nil {
			return ClassifyRegistered{}, err
		}
		if there && info.IsRegular {
			was, _, err := r.Proj.Read(l.rel)
			if err != nil {
				return ClassifyRegistered{}, err
			}
			l.held = bytes.Equal(was, l.text)
		}
		if there && !l.held {
			out.Outcome = ClassifyLayerExists
			by := "Put the edit into it by hand and take it out of " + installed
			if l.rel == p.override {
				by = "Put the whole section that holds the edit into it by hand, as your copy has it, name that section in shadows: there, and give that section the base release's text again in " + installed
			}
			out.Lines = append(out.Lines, l.rel+" is there already and is not what this would write. "+by+", or move the layer file away and ask again")
		}
	}
	if out.Outcome == ClassifyLayerExists {
		if slices.Contains(ClassifySited(), core) {
			out.Lines = append(out.Lines, "Setup filled values into "+installed+", and the base release's text has {token}s in their place: where you give a section that text again, keep each value in it")
		}
		out.Lines = append(out.Lines, next)
		return out, nil
	}
	if slices.Contains(ClassifySited(), core) {
		out.Lines = append(out.Lines, installed+" is a file that setup fills values into, and the base release's copy that takes its place has {token}s there: "+
			"put each value back in its place, as .claude/skills/ai-dlc-update/mask-reinject.md says. Your values are in the project's history, if they were committed")
	}
	if !write {
		for _, l := range layers {
			*l.done = l.rel
		}
		out.Reverted = installed
		out.Lines = append(out.Lines, string(plan.override))
		if plan.extension != nil {
			out.Lines = append(out.Lines, string(plan.extension))
		}
		return out, nil
	}

	fail := func(err error) (ClassifyRegistered, error) {
		out.Outcome = ""
		return out, fmt.Errorf("%s was not put back and the edit is still in it: %w. %s", installed, err, next)
	}
	for _, l := range layers {
		if !l.held {
			at, err := r.Proj.Path(l.rel)
			if err != nil {
				return fail(err)
			}
			if err := w.FS.Mkdir(at[:strings.LastIndex(at, "/")], 0o755); err != nil {
				return fail(err)
			}
			if err := w.FS.WriteFile(at, l.text, 0o644); err != nil {
				return fail(err)
			}
		}
		*l.done = l.rel
	}
	if now, _, err := r.Proj.Read(installed); err != nil {
		return fail(err)
	} else if !bytes.Equal(now, ours) {
		return fail(fmt.Errorf("%s changed while this ran", installed))
	}
	at, err := r.Proj.Path(installed)
	if err != nil {
		return fail(err)
	}
	if err := w.FS.WriteFile(at, theirs, info.Mode); err != nil {
		return fail(err)
	}
	out.Outcome, out.Reverted = ClassifyRegisterDone, installed
	return out, nil
}
