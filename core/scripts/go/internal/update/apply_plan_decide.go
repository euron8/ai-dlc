package update

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// applySide is one copy of a file. Blob is "" where there is none. Mode is "755" or "644".
type applySide struct{ Blob, Mode string }

// applyFile is one core file of the pull and what is known of it before the first write.
type applyFile struct {
	Core, Project, Bucket string
	Ours, Base, Theirs    applySide
	Sited                 bool     // it carries values filled in at setup
	Retired               []string // of a file to merge: what in it still uses something a release retired
	Site                  applySite
	Merged                []byte // with applySiteWrite: the project's copy with theirs merged in
}

// applyRetiredWay is what clears a file that is held for what it still uses.
const applyRetiredWay = "To clear it, merge the release's change into the file, change the file so that it names none of these, then run the " +
	"`pull finish` command that the NEXT line gives"

// applySite says how a file that carries values filled in at setup is merged.
type applySite int

const (
	applySiteNo    applySite = iota // it is not one, or its merge is for the session
	applySiteSame                   // everything theirs changed is in the project's copy already
	applySiteWrite                  // theirs merges in, with only the filled values the project's own
)

// applyScaffold is one file the contract gives to the project and an install or a pull makes once.
type applyScaffold struct {
	Word     string // of the contract's key: consumer_<word>_file
	Rel      string
	Template string // in the release
	Shipped  bool   // the release has that template, and it is not empty
	There    bool   // something stands at Rel in the project
}

// applyFacts is everything the plan is made from. Every reading that can stop the pull has been made.
type applyFacts struct {
	Refs      applyForms
	Same      bool // the marker that stands is of this pull
	Kept      applyMarker
	Files     []applyFile
	Scripts   []applyFile // core programs the project lacks and the pull does not change
	Drifted   []string    // core files, by their paths in the distribution, that the project changed in place
	Refile    *applyRefileOut
	List      applySide         // the project's list of skills the refile was decided on
	Prose     []applyMarkerFile // files made from a template that the pull changed
	Settings  *applyMarkerFile  // set when a merge would still change the project's settings
	Made      map[string]string // the template in the release of each file made from one
	Layers    []ClassifyLayer
	Passages  []ClassifyFinding
	Hits      []ClassifyHit
	Contract  bool // the release has a layer contract
	Crosswalk bool // and it names the crosswalk's file
	Scaffolds []applyScaffold
	GoTree    bool // the Go tree of the release is to be put in place
}

type applyStepKind int

const (
	applyStepPlace    applyStepKind = iota // theirs, whole
	applyStepText                          // Data
	applyStepMode                          // the file as it is, with theirs' mode
	applyStepDelete                        //
	applyStepScaffold                      // theirs' Core, where nothing stands
	applyStepRefile                        // Data into the project's list of skills, then theirs
	applyStepRelabel                       //
)

// applyStep is one write. Was is the project's copy the step was decided on: one that has changed since is not
// written over. Row, and Decision when it is set, are said once the step is done.
type applyStep struct {
	Kind          applyStepKind
	Core, Project string
	Was           applySide
	Bucket        string
	Mode          string
	Data          []byte
	List          applySide // of a refile: the project's list as it was read
	Edits         []applyRelabelEdit
	Row           ApplyRow
	Decision      *ApplyDecision
}

// applyPlan is what the apply writes, in order, and what it hands back.
type applyPlan struct {
	Marker applyMarker
	Steps  []applyStep
	Rows   []ApplyRow
	Left   []string // dropped files that stay, by their paths in the project
}

const applySkillSchema = "core/schemas/provenance-block.json"

// applyPlanOf decides every write but that of the Go tree, which comes last. The tests come after every other file.
func applyPlanOf(f applyFacts) (applyPlan, error) {
	var p applyPlan
	var late, deletes []applyStep
	add := func(s applyStep) {
		switch {
		case applyLate(s.Core):
			late = append(late, s)
		case s.Kind == applyStepDelete:
			deletes = append(deletes, s)
		default:
			p.Steps = append(p.Steps, s)
		}
	}
	row := func(kind, code, subject, format string, args ...any) {
		p.Rows = append(p.Rows, applyRowOf(kind, code, subject, format, args...))
	}
	done := func(file applyFile, kind applyStepKind, code, detail string) applyStep {
		return applyStep{Kind: kind, Core: file.Core, Project: file.Project, Was: file.Ours, Bucket: file.Bucket, Mode: file.Theirs.Mode,
			Row: applyRowOf(ApplyResolved, code, file.Core, "%s", detail)}
	}
	var merges, filled []applyMarkerFile
	type keptRow struct { // a kept copy's row: what it says rests on whether the marker holds the copy
		at   int
		file applyFile
	}
	var kept []keptRow
	refiled := f.Refile != nil && f.Refile.Reason == ""
	for _, file := range f.Files {
		act := applyActOf(file.Core, file.Bucket)
		if refiled && file.Core == applySkillSchema {
			continue // the refile below puts theirs in place
		}
		switch act {
		case applyActNone:
		case applyActWrite:
			add(done(file, applyStepPlace, "pure-apply", ""))
		case applyActTokens:
			add(done(file, applyStepPlace, "token-substitute", "its setup tokens are for setup to fill"))
		case applyActMerge:
			if file.Site != applySiteNo && len(file.Retired) == 0 {
				s := done(file, applyStepMode, "setup-site-merge", "")
				if file.Site == applySiteWrite {
					s.Kind, s.Data = applyStepText, file.Merged
				}
				s.Decision = &ApplyDecision{Kind: "setup-site-merge", Path: base.ShownName(file.Project), Digest: "", Decider: "script", Verdict: "merged",
					Evidence: "theirs taken outside the values filled in at setup"}
				add(s)
				continue
			}
			code := applyMergeCode
			switch file.Bucket {
			case ClassifyUpstreamDeletedMine, ClassifyOrphanedMine, ClassifyOrphanedUnknown:
				code = applyKeptCode
			}
			detail := ""
			switch {
			case code == applyKeptCode:
				kept = append(kept, keptRow{len(p.Rows), file})
			case len(file.Retired) > 0:
				detail = "the merged file must also stop using what a release retired: " + strings.Join(file.Retired, "; ") + ". " + applyRetiredWay
			}
			row(ApplyWorklist, code, file.Core, "%s", detail)
			if applyMergeRecorded(file) {
				to := &merges
				if file.Sited {
					to = &filled
				}
				*to = append(*to, applyMarkerFile{Blob: file.Ours.Blob, Mode: file.Ours.Mode, Path: file.Project})
			}
		case applyActDelete:
			if !applyMayDelete(file.Bucket, file.Ours.Blob, file.Base.Blob, file.Theirs.Blob) {
				row(ApplyDecide, "deletion", file.Core, "the pull removes %s and the project's copy is not one the engine wrote: it was left in place; say whether it goes", base.ShownName(file.Project))
				p.Left = append(p.Left, file.Project)
				continue
			}
			s := done(file, applyStepDelete, "pristine-delete", "")
			s.Decision = &ApplyDecision{Kind: "pristine-delete", Path: base.ShownName(file.Project), Digest: file.Ours.Blob, Decider: "script", Verdict: "deleted",
				Evidence: file.Bucket + ": its bytes are those the engine wrote"}
			add(s)
		case applyActGoTree:
		case applyActUnplaced:
			row(ApplyDecide, "unmapped-path", file.Core, "an install has no place for this file, so it was not written")
		default:
			row(ApplyDecide, "unhandled-bucket", file.Core, "this release does not know the word %s, so the file was left as it is", base.ShownName(file.Bucket))
		}
	}
	for _, core := range f.Drifted {
		if core != applySkillSchema {
			detail := "the project changed this core file in place: move the change into an override, or take the release's file"
			if cost := classifyRevertCost(core); cost != "" {
				detail += "." + cost + classifyTakeOut(core)
			}
			row(ApplyDecide, "drift", core, "%s", detail)
			continue
		}
		if f.Refile == nil {
			return applyPlan{}, fmt.Errorf("%s was changed in place and that change was not judged", base.ShownName(core))
		}
		if !refiled {
			row(ApplyDecide, "drift", core, "%s: move the change out of core, or take the release's file", f.Refile.Reason)
			continue
		}
		file, ok := applyFind(f.Files, core)
		if !ok {
			return applyPlan{}, fmt.Errorf("%s was changed in place and its copies were not read", base.ShownName(core))
		}
		s := done(file, applyStepRefile, "drift-refile", "-> extensions/known-skills.json ("+strings.Join(f.Refile.Names, " ")+")")
		s.Data, s.List = f.Refile.Extension, f.List
		add(s)
	}
	for _, file := range f.Scripts {
		add(done(file, applyStepPlace, "relocate", "this pull does not change it, and the project lacked it"))
	}
	if err := applyScaffoldPlan(f, add, row); err != nil {
		return applyPlan{}, err
	}
	edits, unlabelled := applyRelabelEdits(applyNewHits(f.Hits))
	if len(edits) > 0 {
		add(applyStep{Kind: applyStepRelabel, Edits: edits})
	}
	for _, r := range unlabelled {
		r.Advisory = false
		p.Rows = append(p.Rows, r)
	}
	for _, t := range f.Prose {
		row(ApplyWorklist, "template-prose-merge", t.Path, "the template it was made from changed: merge that change in and keep what the project wrote, as .claude/skills/ai-dlc-update/mask-reinject.md says, then run %s", f.Refs.next(applyNextFinish))
	}
	if f.Settings != nil {
		merge := "`" + NextStep(SettingsMergeVerb, "--base", f.Refs.Base, "--theirs", f.Refs.Theirs) + "`"
		row(ApplyWorklist, "template-json-merge", f.Settings.Path, "the release's settings are not all in it: run %s, then %s, which records what the merge changed",
			merge, f.Refs.next(applyNextFinish))
	}
	p.Rows = append(p.Rows, applyLayerRows(f.Layers, f.Refs)...)
	p.Rows = append(p.Rows, applyPassageRows(f.Passages)...)
	p.Steps = slices.Concat(p.Steps, deletes, late)
	templates := slices.Clone(f.Prose)
	if f.Settings != nil {
		templates = append(templates, *f.Settings)
	}
	p.Marker = applyMarkerNew(f, merges, templates, filled)
	for _, k := range kept {
		p.Rows[k.at] = applyRowOf(ApplyWorklist, applyKeptCode, k.file.Core, "%s", applyKeptDetail(k.file, p.Marker.Classify, f.Refs))
	}
	return p, nil
}

// applyKeptCopy says whether a bucket is that of a copy the project keeps at a place where the release has the file no more.
func applyKeptCopy(bucket string) bool {
	switch bucket {
	case ClassifyUpstreamDeletedMine, ClassifyOrphanedMine, ClassifyOrphanedUnknown:
		return true
	}
	return false
}

// applyKeptSame says whether a kept copy's core file is the same in both releases, mode too: nothing of the release is to
// be merged.
func applyKeptSame(f applyFile) bool {
	return applyKeptCopy(f.Bucket) && f.Theirs.Blob != "" && f.Base == f.Theirs
}

// applyKeptIdle is a kept copy that holds nothing: the release did not change it, and it uses nothing retired.
func applyKeptIdle(f applyFile) bool { return applyKeptSame(f) && len(f.Retired) == 0 }

// applyMergeRecorded says whether the finish asks after a merge: of a file both sides hold, but for an idle kept copy.
func applyMergeRecorded(f applyFile) bool {
	return f.Ours.Blob != "" && f.Theirs.Blob != "" && !applyKeptIdle(f)
}

// applyKeptDetail is what the row of a kept copy says. classify is that set of the marker of this run. A copy whose release
// side is empty, as one the release deleted is, is never recorded.
func applyKeptDetail(f applyFile, classify applyMarkerSet, refs applyForms) string {
	const stays = "the release has it here no more and the project changed it: it stays"
	recorded := slices.ContainsFunc(classify.Files, func(m applyMarkerFile) bool { return m.Path == f.Project })
	same, used := applyKeptSame(f), strings.Join(f.Retired, "; ")
	switch {
	case recorded && used != "" && same:
		return stays + ", and the release did not change it in this pull. The finish asks after it, for it still uses " + used +
			", which a release retired: change the file so that it names none of these and run " + refs.next(applyNextFinish) + ". " +
			applyKeepAsItIs(applyMarkerClassify, refs)
	case recorded && used != "":
		return "the merged file must also stop using what a release retired: " + used + ". " + applyRetiredWay
	case recorded:
		return stays + ", and the finish asks after it: merge the release's change into it, its mode too. " + applyKeepAsItIs(applyMarkerClassify, refs)
	case applyMergeRecorded(f): // an older engine wrote the marker, and it records nothing of this pull
		older := stays + ". An older engine wrote " + applyMarkerRel + ", so the finish does not check this file: "
		switch {
		case used != "" && same:
			return older + "the release did not change it in this pull, and it still uses " + used +
				", which a release retired: change the file so that it names none of these, or keep it as it is"
		case used != "":
			return older + "merge the release's change into it by hand, its mode too, or keep it as it is. It uses what a release retired (" +
				used + "): in a merge, change the file so that it names none of these"
		}
		return older + "merge the release's change into it by hand, its mode too, or keep it as it is"
	case same:
		return "the release has it here no more, the project changed it, and the release did not change it in this pull: it stays, and nothing is to be done"
	case used != "":
		return stays + ", and nothing is to be done, though it still uses " + used
	}
	return stays + ", and nothing is to be done"
}

// applyMarkerNew is the marker of this run. A file that an earlier run of the same pull recorded keeps its line, so
// that a second run does not take the session's half-made merge for the start.
func applyMarkerNew(f applyFacts, merges, templates, filled []applyMarkerFile) applyMarker {
	m := applyMarker{Base: f.Refs.Base, Theirs: f.Refs.Theirs, Open: []applyMarkerOpen{{Word: applyOpenApply}}}
	set := func(kept applyMarkerSet, found []applyMarkerFile) applyMarkerSet {
		out := applyMarkerSet{State: applyMarkerRecorded}
		if f.Same && kept.State == applyMarkerUnrecorded {
			return kept // an older engine wrote it: what was owed then is not known now
		}
		if !f.Same || kept.State != applyMarkerRecorded {
			kept.Files = nil
		}
		out.Files = applyMarkerFiles(kept.Files, found)
		return out
	}
	// An earlier run, or an older engine, can have recorded a kept copy that holds nothing: its line goes.
	idle := map[string]bool{}
	for _, file := range f.Files {
		if applyKeptIdle(file) {
			idle[file.Project] = true
		}
	}
	f.Kept.Classify.Files = slices.DeleteFunc(slices.Clone(f.Kept.Classify.Files), func(m applyMarkerFile) bool { return idle[m.Path] })
	m.Classify, m.Template = set(f.Kept.Classify, merges), set(f.Kept.Template, templates)
	if f.Kept.Filled.State == applyMarkerUnrecorded { // recorded now: of these files the finish can tell one that is merged
		f.Kept.Filled.State = applyMarkerRecorded
	}
	m.Filled = set(f.Kept.Filled, filled)
	return m
}

func applyScaffoldPlan(f applyFacts, add func(applyStep), row func(kind, code, subject, format string, args ...any)) error {
	if !f.Contract {
		return nil
	}
	if !f.Crosswalk {
		row(ApplyDecide, "crosswalk-undeclared", applyContractCore, "the release names no consumer_crosswalk_file, so where the project keeps its crosswalk cannot be told; this is a fault of the release")
	}
	for _, s := range f.Scaffolds {
		word := strings.ReplaceAll(s.Word, "_", "-")
		switch {
		case s.There:
		case !s.Shipped:
			row(ApplyDecide, word+"-template-missing", s.Template, "the release names %s and ships no template to make it from; this is a fault of the release", base.ShownName(s.Rel))
		default:
			add(applyStep{Kind: applyStepScaffold, Core: s.Template, Project: s.Rel, Mode: "644",
				Row: applyRowOf(ApplyResolved, word+"-scaffold", s.Rel, "made from %s; it is the project's from now on, and no pull writes it again", s.Template)})
		}
	}
	return nil
}

func applyPassageRows(found []ClassifyFinding) []ApplyRow {
	if len(found) == 0 {
		return nil
	}
	var files []string
	for _, f := range found {
		if name := base.ShownName(f.Path); !slices.Contains(files, name) {
			files = append(files, name)
		}
	}
	return []ApplyRow{applyRowOf(ApplyWorklist, "retired-layer-passage", applyLayersRel,
		"%d line(s) of %d file(s) repeat core text that the release no longer has: point each at the wording core has now, which often moved to another file, and do not just delete it. Files: %s",
		len(found), len(files), strings.Join(files, " "))}
}

// applyNewHits is the headings the pull labels: those that share a number with the release and carry no label.
func applyNewHits(hits []ClassifyHit) (out []ClassifyHit) {
	for _, h := range hits {
		if !h.Labelled {
			out = append(out, h)
		}
	}
	return out
}

// from is the file of the release that a file of the project comes from, "" when the pull changes none for it.
func (f applyFacts) from(project string) string {
	for _, x := range f.Files {
		if x.Project == project {
			return x.Core
		}
	}
	return f.Made[project]
}

func applyFind(files []applyFile, core string) (applyFile, bool) {
	for _, f := range files {
		if f.Core == core {
			return f, true
		}
	}
	return applyFile{}, false
}

func applyRowOf(kind, code, subject, format string, args ...any) ApplyRow {
	return ApplyRow{Kind: kind, Code: code, Subject: base.ShownName(subject), Detail: applyOneLine(fmt.Sprintf(format, args...))}
}

var applyToFill = regexp.MustCompile(`(^|[^$])[{][A-Za-z0-9_]+[}]`)

// applyNewTokens says whether a line that theirs brought holds a token for setup to fill. What stands in a comment
// explains a token.
func applyNewTokens(theirs []byte, blocks []ClassifyBlock) bool {
	brought := map[int]bool{}
	for _, b := range blocks {
		for i := range b.B {
			brought[b.BFirst+i] = true
		}
	}
	comment := false
	for i, l := range strings.Split(string(theirs), "\n") {
		var out strings.Builder
		for l != "" {
			mark := "<!--"
			if comment {
				mark = "-->"
			}
			before, after, found := strings.Cut(l, mark)
			if !comment {
				out.WriteString(before)
			}
			if l = after; !found {
				break
			}
			comment = !comment
		}
		if brought[i+1] && applyToFill.MatchString(out.String()) {
			return true
		}
	}
	return false
}
