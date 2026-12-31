package update

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

const (
	applyContractCore  = "core/skills/ai-dlc/layer-contract.yaml"
	applyTemplatesCore = "core/skills/ai-dlc/templates/"
	applyScriptsCore   = "core/scripts/"
	applySkillsRel     = ".claude/skills/ai-dlc/extensions/known-skills.json"
	applySiteOK        = "SETUP-SITE-OK"
	applyDrifted       = "HARD-UNREGISTERED-CORE-DRIFT"
)

// applyRelease is the files of one commit by path.
func applyRelease(d *Dist, ref string) (map[string]DistFile, error) {
	files, err := d.Files(ref)
	out := make(map[string]DistFile, len(files))
	for _, f := range files {
		out[f.Path] = f
	}
	return out, err
}

func applyReleaseSide(files map[string]DistFile, core string) applySide {
	f, ok := files[core]
	switch {
	case !ok:
		return applySide{}
	case f.Mode == "100755":
		return applySide{Blob: f.Blob, Mode: "755"}
	case f.Mode == "100644":
		return applySide{Blob: f.Blob, Mode: "644"}
	}
	return applySide{Blob: f.Blob}
}

// applyProjectSide is the project's copy. One that is there and is no plain file has the blob "-".
func applyProjectSide(p Proj, rel string) (applySide, error) {
	info, present, err := p.Lstat(rel)
	if err != nil || !present {
		return applySide{}, err
	}
	if !info.IsRegular {
		return applySide{Blob: "-"}, nil
	}
	id, present, err := p.Hash(rel)
	if err != nil {
		return applySide{}, err
	}
	if !present {
		return applySide{}, fmt.Errorf("%s went away while it was read", base.ShownName(rel))
	}
	mode := "644"
	if info.Mode&0o100 != 0 {
		mode = "755"
	}
	return applySide{Blob: id, Mode: mode}, nil
}

// facts makes every reading the plan rests on. now is the files of theirs. An error is a reading that failed, and then nothing is written.
func (a *applyPull) facts(now map[string]DistFile) (applyFacts, error) {
	none := applyFacts{}
	f := applyFacts{Refs: applyForms{Base: a.refs.Base, Theirs: a.refs.Theirs, Carried: a.req.Carried}}
	d := a.refs.Dist
	// The project's copies are read before they are classified, and each write asks for the copy read here: an edit made
	// at any time after this is seen by the classifier, or refuses the write.
	first, err := a.sides()
	if err != nil {
		return none, err
	}
	buckets := ClassifyBuckets(a.w, a.refs)
	if err := buckets.Err(); err != nil {
		return none, fmt.Errorf("the files of the pull were not classified: %w", err)
	}
	if err := a.classified(buckets.Rows); err != nil {
		return none, err
	}
	was, err := applyRelease(d, a.refs.Base)
	if err != nil {
		return none, err
	}
	read := func(c ClassifyFile) (applyFile, error) {
		x := applyFile{Core: c.Core, Project: c.Project, Bucket: c.Bucket, Base: applyReleaseSide(was, c.Core), Theirs: applyReleaseSide(now, c.Core)}
		if c.Rendered != "" {
			x.Base.Blob = c.Rendered
		}
		if c.Project == "" {
			return x, nil
		}
		var known bool
		if x.Ours, known = first[c.Project]; known {
			return x, nil
		}
		var err error
		x.Ours, err = applyProjectSide(a.refs.Proj, c.Project)
		return x, err
	}
	sited := ClassifySited()
	for _, c := range buckets.Rows {
		x, err := read(c)
		if err != nil {
			return none, err
		}
		x.Sited = slices.Contains(sited, x.Core)
		switch applyActOf(x.Core, x.Bucket) {
		case applyActWrite, applyActTokens:
			if err := applyMayPlace(x); err != nil {
				return none, err
			}
		case applyActMerge:
			if err := a.mergeFacts(&x); err != nil {
				return none, err
			}
		}
		f.Files = append(f.Files, x)
	}
	if f.Files, err = a.respelledFacts(f.Files, now); err != nil {
		return none, err
	}
	if err := a.templateFacts(&f); err != nil {
		return none, err
	}
	if err := a.driftFacts(&f, &buckets, read); err != nil {
		return none, err
	}
	for _, core := range applyScripts(now) {
		listed, isListed := applyFind(f.Files, core)
		if act := applyActOf(listed.Core, listed.Bucket); isListed && (act == applyActWrite || act == applyActTokens || act == applyActUnplaced) {
			continue
		}
		rel, ok := base.MapToInstalled(core)
		if !ok {
			f.Files = append(f.Files, applyFile{Core: core, Bucket: ClassifyNotPlaced})
			continue
		}
		x, err := read(ClassifyFile{Core: core, Project: rel, Bucket: ClassifyUpstreamAdd})
		if err != nil {
			return none, err
		}
		if x.Ours.Blob != "" {
			continue
		}
		if err := applyMayPlace(x); err != nil {
			return none, err
		}
		f.Scripts = append(f.Scripts, x)
	}
	layers := ClassifyLayers(a.w, a.refs)
	passages := ClassifyRetiredPassage(a.w, a.refs)
	hits := ClassifyCollisions(a.w, a.refs, ClassifySides{Theirs: true})
	if err := errors.Join(layers.Err(), passages.Err(), hits.Err()); err != nil {
		return none, fmt.Errorf("the project's own layer was not judged: %w", err)
	}
	if f.Hits, err = applyRelabelOwn(a.refs.Proj, hits.Rows); err != nil {
		return none, err
	}
	f.Layers, f.Passages = layers.Rows, passages.Rows
	if err := a.scaffoldFacts(&f, now); err != nil {
		return none, err
	}
	return f, nil
}

// sides is the project's copy of each core file the pull changes, and of the list of skills, by its path there.
func (a *applyPull) sides() (map[string]applySide, error) {
	changes, err := a.refs.Dist.Changes(a.refs.Base, a.refs.Theirs, "core")
	if err != nil {
		return nil, err
	}
	cores := []string{applySkillSchema}
	for _, c := range changes {
		cores = append(cores, c.Path)
	}
	out := map[string]applySide{}
	for _, core := range cores {
		if rel, placed := base.MapToInstalled(core); placed {
			if out[rel], err = applyProjectSide(a.refs.Proj, rel); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// applyMayPlace says why theirs cannot be put at its place.
func applyMayPlace(f applyFile) error {
	switch {
	case f.Theirs.Blob == "":
		return fmt.Errorf("%s is to be written and the release does not hold it", base.ShownName(f.Core))
	case f.Theirs.Mode == "":
		return fmt.Errorf("%s is no plain file in the release", base.ShownName(f.Core))
	case f.Ours.Blob == "-":
		return fmt.Errorf("%s is no plain file, so the release's is not written there", base.ShownName(f.Project))
	}
	return nil
}

// applyScripts is the programs of a release that stand under core/scripts, less the Go tree, in order.
func applyScripts(files map[string]DistFile) (out []string) {
	for core := range files {
		if strings.HasPrefix(core, applyScriptsCore) && !strings.HasPrefix(core, applyGoTreeCore) {
			out = append(out, core)
		}
	}
	slices.Sort(out)
	return out
}

// mergeFacts reads what a file that both sides changed owes, and whether its merge can be made here.
func (a *applyPull) mergeFacts(x *applyFile) error {
	if x.Project == "" {
		return nil
	}
	retired := ClassifyRetiredNamesIn(a.w, a.refs, x.Core)
	if err := retired.Err(); err != nil {
		return fmt.Errorf("whether %s still uses something retired was not told: %w", base.ShownName(x.Core), err)
	}
	for _, r := range retired.Rows {
		said := r.Detail // a retired place is a matter of the whole file, and has no line
		if r.Line > 0 {
			said = fmt.Sprintf("line %d, %s", r.Line, r.Detail)
		}
		x.Retired = append(x.Retired, said)
	}
	if !x.Sited || len(x.Retired) > 0 || x.Ours.Mode == "" || x.Base.Mode == "" || x.Theirs.Mode == "" {
		return nil
	}
	ours, present, err := a.refs.Proj.Read(x.Project)
	if err != nil || !present {
		return errors.Join(fmt.Errorf("%s could not be read", base.ShownName(x.Project)), err)
	}
	was, _, err := a.refs.Dist.Show(a.refs.Base, x.Core)
	if err != nil {
		return err
	}
	theirs, _, err := a.refs.Dist.Show(a.refs.Theirs, x.Core)
	if err != nil {
		return err
	}
	merged, conflict, err := OvrMergeText(a.refs.Proj, ours, was, theirs, [3]string{})
	if err != nil {
		return err
	}
	// A comparison that could not be made leaves the merge to the session: nothing is written on its account.
	same := func(ref string, text []byte) bool {
		return applySitesMatch(ClassifySiteText(a.w, a.refs, x.Core, ref, text))
	}
	if same(a.refs.Theirs, ours) {
		if !conflict && bytes.Equal(merged, ours) {
			x.Site = applySiteSame
			return nil
		}
		before, there, err := ClassifySiteSpans(a.w, a.refs, x.Core, a.refs.Base)
		if err != nil {
			return err
		}
		after, here, err := ClassifySiteSpans(a.w, a.refs, x.Core, a.refs.Theirs)
		if err != nil {
			return err
		}
		if there && here && before == after {
			x.Site = applySiteSame
			return nil
		}
	}
	if conflict || !same(a.refs.Base, ours) {
		return nil
	}
	blocks, err := ClassifyBlocks(a.w, was, theirs)
	if err != nil {
		return err
	}
	if !applyNewTokens(theirs, blocks) && same(a.refs.Theirs, merged) {
		x.Site, x.Merged = applySiteWrite, merged
	}
	return nil
}

func (a *applyPull) driftFacts(f *applyFacts, buckets *ClassifyAnswer[ClassifyFile], read func(ClassifyFile) (applyFile, error)) error {
	drift := ClassifyCoreDrift(a.w, a.refs, buckets)
	if err := drift.Err(); err != nil {
		return fmt.Errorf("whether the project changed core files in place was not told: %w", err)
	}
	for _, r := range drift.Rows {
		if r.Status == applyDrifted && !slices.Contains(f.Drifted, r.Core) {
			f.Drifted = append(f.Drifted, r.Core)
		}
	}
	if !slices.Contains(f.Drifted, applySkillSchema) {
		return nil
	}
	x, listed := applyFind(f.Files, applySkillSchema)
	if !listed {
		rel, _ := base.MapToInstalled(applySkillSchema)
		var err error
		if x, err = read(ClassifyFile{Core: applySkillSchema, Project: rel, Bucket: ClassifyAtTheirs}); err != nil {
			return err
		}
		f.Files = append(f.Files, x)
	}
	if err := applyMayPlace(x); err != nil {
		return err
	}
	var in applyRefileIn
	var err error
	if in.Base, _, err = a.refs.Dist.Show(a.refs.Base, applySkillSchema); err != nil {
		return err
	}
	if in.Theirs, _, err = a.refs.Dist.Show(a.refs.Theirs, applySkillSchema); err != nil {
		return err
	}
	if in.Project, _, err = a.refs.Proj.Read(x.Project); err != nil {
		return err
	}
	if f.List, err = applyProjectSide(a.refs.Proj, applySkillsRel); err != nil {
		return err
	}
	if in.Extension, in.HasExtension, err = a.refs.Proj.Read(applySkillsRel); err != nil {
		return err
	}
	if in.HasExtension != (f.List.Blob != "") || in.HasExtension && projBlobID(in.Extension) != f.List.Blob {
		return fmt.Errorf("%s changed while it was read, or is no plain file. Run the same command again", applySkillsRel)
	}
	out := applyRefile(in)
	f.Refile = &out
	return nil
}

// templateFacts reads what the files made from a template at setup owe.
func (a *applyPull) templateFacts(f *applyFacts) error {
	found := ClassifyTemplates(a.w, a.refs)
	if err := found.Err(); err != nil {
		return fmt.Errorf("the files made from a template were not judged: %w", err)
	}
	f.Made = map[string]string{settingsPath: settingsTemplatePath}
	for _, t := range found.Rows {
		if t.Bucket != ClassifyTemplateProse {
			continue
		}
		s, err := applyProjectSide(a.refs.Proj, t.Project)
		if err != nil {
			return err
		}
		f.Prose = append(f.Prose, applyMarkerFile{Blob: s.Blob, Mode: s.Mode, Path: t.Project})
		f.Made[t.Project] = t.Template
	}
	owed, err := applySettingsOwed(a.refs)
	if err != nil || !owed {
		return err
	}
	s, err := applyProjectSide(a.refs.Proj, settingsPath)
	f.Settings = &applyMarkerFile{Blob: s.Blob, Mode: s.Mode, Path: settingsPath}
	return err
}

// applySettingsOwed says whether a merge would still change the project's settings. It writes nothing. A project
// without settings, or a release without the template, owes none.
func applySettingsOwed(r ClassifyRefs) (bool, error) {
	template, shipped, err := r.Dist.Show(r.Theirs, settingsTemplatePath)
	if err != nil || !shipped {
		return false, err
	}
	var prior, ours settingsFile
	if prior.Data, prior.Present, err = r.Dist.Show(r.Base, settingsTemplatePath); err != nil {
		return false, err
	}
	if ours.Data, ours.Present, err = r.Proj.Read(settingsPath); err != nil || !ours.Present {
		return false, err
	}
	m, err := settingsMerge(ours, template, prior)
	return m.Changed, err
}

func (a *applyPull) scaffoldFacts(f *applyFacts, now map[string]DistFile) error {
	contract, there, err := a.refs.Dist.Show(a.refs.Theirs, applyContractCore)
	if err != nil || !there {
		return err
	}
	f.Contract = true
	keys, err := ignoreKeys(contract)
	if err != nil {
		return fmt.Errorf("the release's %s: %w", applyContractCore, err)
	}
	for _, k := range keys {
		s := applyScaffold{Word: k.Word, Rel: k.Path, Template: applyTemplatesCore + k.Path[strings.LastIndex(k.Path, "/")+1:]}
		f.Crosswalk = f.Crosswalk || k.Word == "crosswalk"
		if _, s.There, err = a.refs.Proj.Lstat(k.Path); err != nil {
			return err
		}
		if _, ok := now[s.Template]; ok {
			text, _, err := a.refs.Dist.Show(a.refs.Theirs, s.Template)
			if err != nil {
				return err
			}
			s.Shipped = len(text) > 0
		}
		f.Scaffolds = append(f.Scaffolds, s)
	}
	return nil
}

// applySitesMatch says whether a file is the release's outside the values filled in at setup.
func applySitesMatch(a ClassifyAnswer[ClassifySite]) bool {
	ok := false
	for _, s := range a.Rows {
		if s.Failing {
			return false
		}
		ok = ok || s.Status == applySiteOK
	}
	return ok && a.Err() == nil
}

// classified refuses an empty answer about a pull that changes something: that is a reading that failed.
func (a *applyPull) classified(rows []ClassifyFile) error {
	if len(rows) > 0 {
		return nil
	}
	moved, err := a.refs.Dist.Changes(a.refs.Base, a.refs.Theirs, "core")
	if err == nil && len(moved) > 0 {
		err = fmt.Errorf("no file was classified and the release changes %d", len(moved))
	}
	return err
}
