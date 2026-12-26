package state

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/derive"
	"ai-dlc/internal/record"
)

// RequirementsPrecheckVerb lists what is mechanically wrong in a sprint's requirements.
const RequirementsPrecheckVerb = "requirements precheck"

// requirementsPrecheckDeadline is how long the derivations of one document may take.
const requirementsPrecheckDeadline = 120 * time.Second

func init() {
	base.Register(base.Verb{Name: RequirementsPrecheckVerb, Usage: "<N>", Run: RequirementsPrecheck})
}

// requirementsPrecheckRead reads a document from its path under the output directory.
func requirementsPrecheckRead(w base.World, rel string) (requirementsPrecheckDoc, error) {
	d := requirementsPrecheckDoc{Path: record.OutputPath(w, rel), Rel: record.OutputName + "/" + rel}
	st, err := w.FS.Stat(d.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return d, fmt.Errorf("missing %s", base.ShownName(d.Rel))
	}
	if err != nil {
		return d, fmt.Errorf("%s cannot be read: %w", base.ShownName(d.Rel), err)
	}
	if !st.IsRegular {
		return d, fmt.Errorf("%s is not a regular file", base.ShownName(d.Rel))
	}
	b, err := w.FS.ReadFile(d.Path)
	if err != nil {
		return d, fmt.Errorf("%s cannot be read: %w", base.ShownName(d.Rel), err)
	}
	d.Text = string(b)
	if strings.IndexByte(d.Text, 0) >= 0 {
		return d, fmt.Errorf("%s holds a NUL byte", base.ShownName(d.Rel))
	}
	d.Lines = requirementsPrecheckLines(d.Text)
	return d, nil
}

// requirementsPrecheckPair reads the PRD and the sprint's slot; both must be there.
func requirementsPrecheckPair(w base.World, sprint string) (prd, slot requirementsPrecheckDoc, err error) {
	const planning = "planning-" + "artifacts/"
	if prd, err = requirementsPrecheckRead(w, planning+"prd.md"); err != nil {
		return prd, slot, err
	}
	slot, err = requirementsPrecheckRead(w, planning+"s"+sprint+"/locked-requirements.md")
	return prd, slot, err
}

// requirementsPrecheckSpec reads the sprint's SPEC, the last of several by requirementsPrecheckLast. ok is false when
// the sprint has none. Several are an error when a name among them is one whose place is not known.
func requirementsPrecheckSpec(w base.World, sprint string) (spec requirementsPrecheckDoc, ok bool, err error) {
	dir := "specs/s" + sprint
	names, err := w.FS.ReadDir(record.OutputPath(w, dir))
	if errors.Is(err, fs.ErrNotExist) {
		return spec, false, nil
	}
	if err != nil {
		return spec, false, fmt.Errorf("%s/%s cannot be listed: %w", record.OutputName, dir, err)
	}
	var found []string
	for _, n := range names {
		if strings.HasPrefix(n, ".") {
			continue
		}
		at := dir + "/" + n
		st, err := w.FS.Stat(record.OutputPath(w, at))
		if err == nil && !st.IsDir {
			continue
		}
		if err == nil {
			at += "/SPEC.md"
			st, err = w.FS.Stat(record.OutputPath(w, at))
		}
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return spec, false, fmt.Errorf("%s cannot be read: %w", base.ShownName(record.OutputName+"/"+at), err)
		}
		if st.IsRegular {
			found = append(found, at)
		}
	}
	if odd := requirementsPrecheckUnordered(found); odd != "" {
		return spec, false, fmt.Errorf("sprint %s has more than one SPEC, and which is the last by name is not known for %s; keep one", sprint, base.ShownName(record.OutputName+"/"+odd))
	}
	last := requirementsPrecheckLast(found)
	if last == "" {
		return spec, false, nil
	}
	spec, err = requirementsPrecheckRead(w, last)
	return spec, err == nil, err
}

// requirementsPrecheckLengths counts the lines of every file the cites name, each path taken from the project
// root and then from the output directory, as written. A path that names no file has no row.
func requirementsPrecheckLengths(w base.World, cites []requirementsPrecheckCite) (map[string]int, error) {
	lengths, asked := map[string]int{}, map[string]bool{}
	for _, c := range cites {
		if asked[c.Path] {
			continue
		}
		asked[c.Path] = true
		for _, p := range []string{w.Root + "/" + c.Path, record.OutputDir(w) + "/" + c.Path} {
			st, err := w.FS.Stat(p)
			if err != nil && !base.NothingThere(err) {
				return nil, fmt.Errorf("%s, which the PRD cites, cannot be read: %w", c.Path, err)
			}
			if err != nil || !st.IsRegular {
				continue
			}
			b, err := w.FS.ReadFile(p)
			if err != nil {
				return nil, fmt.Errorf("%s, which the PRD cites, cannot be read: %w", c.Path, err)
			}
			lengths[c.Path] = strings.Count(string(b), "\n")
			break
		}
	}
	return lengths, nil
}

// RequirementsPrecheck reads the PRD, the sprint's slot and its SPEC and prints one line for each thing that is
// mechanically wrong, or that they are clean. It changes nothing. Exit 1: findings. Exit 2: something it had to
// read or run gave no answer, and then nothing is printed but why.
func RequirementsPrecheck(w base.World, args []string) base.Result {
	sprint, ok := requirementsPrecheckSprint(args)
	if !ok {
		return base.Usage(w, RequirementsPrecheckVerb)
	}
	refuse := func(err error) base.Result {
		return storyRefuse(w, "%s: %v; no verdict", RequirementsPrecheckVerb, err)
	}
	prd, slot, err := requirementsPrecheckPair(w, sprint)
	if err != nil {
		return refuse(err)
	}
	spec, hasSpec, err := requirementsPrecheckSpec(w, sprint)
	if err != nil {
		return refuse(err)
	}
	answers, err := record.RequirementsHistoryRead(w, record.HistoryAnswersPath(w))
	if err != nil {
		return refuse(err)
	}
	requests, err := record.RequirementsHistoryRead(w, record.HistoryRequestsPath(w))
	if err != nil {
		return refuse(err)
	}
	cites := requirementsPrecheckCites(prd.Lines)
	lengths, err := requirementsPrecheckLengths(w, cites)
	if err != nil {
		return refuse(err)
	}

	docs := []requirementsPrecheckDoc{prd}
	if hasSpec {
		docs = append(docs, spec)
	}
	docs = append(docs, slot)
	var found []requirementsPrecheckFinding
	for _, d := range docs {
		stale, unrun := requirementsPrecheckFences(d.Rel, derive.Run(w, derive.Options{Targets: []string{d.Path}, Deadline: w.Now().Add(requirementsPrecheckDeadline)}))
		if unrun != "" {
			return refuse(fmt.Errorf("the derivations of %s could not be checked: %s", base.ShownName(d.Rel), unrun))
		}
		found = append(found, stale...)
	}
	mirrors, skip := requirementsPrecheckMirrors(sprint, slot, prd)
	found = append(found, mirrors...)
	if hasSpec {
		found = append(found, requirementsPrecheckCaps(sprint, prd, spec.Text)...)
	}
	found = append(found, requirementsPrecheckLocators(prd.Rel, cites, lengths)...)
	found = append(found, requirementsPrecheckWords(docs, slot.Rel, answers, requests)...)
	found = append(found, requirementsPrecheckAnswers(sprint, prd, slot)...)

	if skip {
		fmt.Fprintf(w.Stdout, "%s the PRD carries no LR-S%s bullet\n", requirementsPrecheckSkip, sprint)
	}
	for _, f := range found {
		fmt.Fprintln(w.Stdout, f)
	}
	if len(found) > 0 {
		return base.Result{Exit: 1}
	}
	fmt.Fprintln(w.Stdout, requirementsPrecheckClean)
	return base.Result{}
}
