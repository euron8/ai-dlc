package update

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// ready looks at every place the plan writes, before the first write: each still holds what the plan was made
// from, and none leads out of the project.
func (a *applyPull) ready(steps []applyStep) error {
	for _, s := range steps {
		if s.Kind == applyStepRelabel {
			if _, err := applyRelabelRead(a.w, s.Edits, true); err != nil {
				return err
			}
			continue
		}
		if _, err := a.place(s.Project, s.Was); err != nil {
			return err
		}
		if s.Kind == applyStepRefile {
			if _, err := a.place(applySkillsRel, s.List); err != nil {
				return err
			}
		}
	}
	return nil
}

// place is where a file of the project is to be written. What stands there must be what was read, and the
// directory it goes into must be the project's own.
func (a *applyPull) place(rel string, was applySide) (string, error) {
	p := a.refs.Proj
	at, err := p.Path(rel)
	if err != nil {
		return "", err
	}
	for up := rel; ; {
		cut := strings.LastIndex(up, "/")
		if cut < 0 {
			break
		}
		up = up[:cut]
		info, there, err := p.Stat(up)
		if err != nil {
			return "", err
		}
		if !there {
			if _, link, err := p.Lstat(up); err != nil || link {
				return "", errors.Join(fmt.Errorf("%s is a link to nothing, so nothing is written below it", base.ShownName(up)), err)
			}
			continue
		}
		if !info.IsDir {
			return "", fmt.Errorf("%s is no directory, so %s cannot be written", base.ShownName(up), base.ShownName(rel))
		}
		real, err := base.PhysicalPath(a.w.FS, a.w.Cwd, p.Root()+"/"+up)
		if err != nil {
			return "", err
		}
		if !strings.HasPrefix(real+"/", strings.TrimRight(p.Root(), "/")+"/") {
			return "", fmt.Errorf("%s leads out of the project, so nothing is written below it", base.ShownName(up))
		}
		break
	}
	now, err := applyProjectSide(p, rel)
	if err != nil {
		return "", err
	}
	if now != was {
		return "", fmt.Errorf("%s changed while the pull was at work, so it was not written. Run the same command again", base.ShownName(rel))
	}
	return at, nil
}

// put writes one file and reads it back.
func (a *applyPull) put(rel string, was applySide, data []byte, mode string) error {
	at, err := a.place(rel, was)
	if err != nil {
		return err
	}
	bits := uint32(0o644)
	if mode == "755" {
		bits = 0o755
	}
	a.rep.Wrote = true
	if err := a.w.FS.Mkdir(at[:strings.LastIndex(at, "/")], 0o755); err != nil {
		return fmt.Errorf("the directory of %s was not made: %w", base.ShownName(rel), err)
	}
	if err := a.w.FS.WriteFile(at, data, bits); err != nil {
		return fmt.Errorf("%s was not written: %w", base.ShownName(rel), err)
	}
	got, err := applyProjectSide(a.refs.Proj, rel)
	if err != nil {
		return fmt.Errorf("%s was written and cannot be read back: %w", base.ShownName(rel), err)
	}
	if got != (applySide{Blob: projBlobID(data), Mode: mode}) {
		return fmt.Errorf("%s does not hold what was written", base.ShownName(rel))
	}
	return nil
}

// write does the plan's steps in order, each with its rows once it is done. It ends at the first that fails: what
// was written stays, the marker stands, and a second run goes on from there.
func (a *applyPull) write(steps []applyStep) error {
	for _, s := range steps {
		rows, err := a.step(s)
		a.rep.Rows = append(a.rep.Rows, rows...)
		if err != nil {
			return err
		}
	}
	return nil
}

func (a *applyPull) step(s applyStep) ([]ApplyRow, error) {
	theirs := func() ([]byte, error) {
		data, there, err := a.refs.Dist.Show(a.refs.Theirs, s.Core)
		if err == nil && !there {
			err = fmt.Errorf("the release does not hold %s", base.ShownName(s.Core))
		}
		return data, err
	}
	var err error
	switch s.Kind {
	case applyStepPlace, applyStepScaffold:
		var data []byte
		if data, err = theirs(); err == nil {
			err = a.put(s.Project, s.Was, data, s.Mode)
		}
	case applyStepText:
		err = a.put(s.Project, s.Was, s.Data, s.Mode)
	case applyStepMode:
		if s.Was.Mode == s.Mode {
			_, err = a.place(s.Project, s.Was)
			break
		}
		var data []byte
		if data, _, err = a.refs.Proj.Read(s.Project); err == nil {
			err = a.put(s.Project, s.Was, data, s.Mode)
		}
	case applyStepRefile:
		err = a.refile(s, theirs)
	case applyStepDelete:
		return a.remove(s)
	case applyStepRelabel:
		a.rep.Wrote = true
		words := []string{"--theirs", a.refs.Theirs, "--write"}
		return applyRelabelWrite(a.w, s.Edits, true, NextStep(ApplyRelabelVerb, words...))
	default:
		return nil, fmt.Errorf("a step of the apply is not known: %d", s.Kind)
	}
	if err != nil {
		return nil, err
	}
	if s.Decision != nil {
		a.rep.Decisions = append(a.rep.Decisions, *s.Decision)
	}
	return []ApplyRow{s.Row}, nil
}

// refile moves the project's own skills out of core: first into its list, then the release's file goes in place. A
// run cut short between the two finds the names in both, and does the same again.
func (a *applyPull) refile(s applyStep, theirs func() ([]byte, error)) error {
	data, err := theirs()
	if err != nil {
		return err
	}
	if _, err := a.place(s.Project, s.Was); err != nil {
		return err
	}
	mode := s.List.Mode
	if mode == "" {
		mode = "644"
	}
	if s.List.Blob != projBlobID(s.Data) {
		if err := a.put(applySkillsRel, s.List, s.Data, mode); err != nil {
			return err
		}
	}
	return a.put(s.Project, s.Was, data, s.Mode)
}

// remove takes away a file whose bytes are the engine's own. What git will not remove by itself stays, for the
// operator to say.
func (a *applyPull) remove(s applyStep) ([]ApplyRow, error) {
	if _, err := a.place(s.Project, s.Was); err != nil {
		return nil, err
	}
	a.rep.Wrote = true
	out := a.refs.Proj.Git(nil, "--no-optional-locks", "--literal-pathspecs", "rm", "-q", "--", s.Project)
	if out.Err != nil {
		return nil, fmt.Errorf("git rm did not run: %w", shownErr(out.Err))
	}
	_, there, err := a.refs.Proj.Lstat(s.Project)
	switch {
	case err != nil:
		return nil, err
	case out.Exit != 0 && !there:
		return nil, fmt.Errorf("git rm exited %d and %s is gone%s", out.Exit, base.ShownName(s.Project), distSaid(out))
	case out.Exit != 0:
		a.left = append(a.left, s.Project)
		return []ApplyRow{applyRowOf(ApplyDecide, "deletion", s.Core, "the pull removes %s and git would not (exit %d)%s: it was left in place; say whether it goes",
			base.ShownName(s.Project), out.Exit, distSaid(out))}, nil
	case there:
		return nil, fmt.Errorf("git rm answered 0 and %s is still there", base.ShownName(s.Project))
	}
	if s.Decision != nil {
		a.rep.Decisions = append(a.rep.Decisions, *s.Decision)
	}
	return []ApplyRow{s.Row}, nil
}

// respell gives a file that the release drops and ships under another spelling its new name, where the volume takes the two for one: written
// and then deleted, it would be gone. It comes before the writes, which find the text they were decided on. steps are given back without
// its deletion. A run cut short between any two of these does the same again.
func (a *applyPull) respell(ships map[string]bool, steps []applyStep) (rest []applyStep, err error) {
	for _, s := range steps {
		to := ""
		if s.Kind == applyStepDelete {
			if to, err = a.shippedName(ships, s.Project); err != nil {
				return nil, err
			}
		}
		if to == "" {
			rest = append(rest, s)
			continue
		}
		if _, err := a.place(s.Project, s.Was); err != nil {
			return nil, err
		}
		a.rep.Wrote = true
		root, dir := a.refs.Proj.Root()+"/", s.Project[:strings.LastIndex(s.Project, "/")+1]
		if strings.HasPrefix(to, dir) { // else a directory is spelled another way, and its other files keep it as it is
			// Git's entry of the old name goes, or git keeps that spelling. Exit 1 is one that it will not drop, for it holds a staged version of
			// the operator's: the delivery tells of the name.
			if out := a.refs.Proj.Git(nil, "-c", "core.precomposeunicode=false", "--no-optional-locks", "--literal-pathspecs", "rm", "-q", "--cached", "--ignore-unmatch", "--", s.Project); out.Err != nil || out.Exit != 0 && out.Exit != 1 {
				return nil, fmt.Errorf("the old name %s was not taken out of the index%s", base.ShownName(s.Project), distSaid(out))
			}
			if err := a.w.FS.Rename(root+s.Project, root+to); err != nil {
				return nil, fmt.Errorf("%s was not renamed to %s: %w", base.ShownName(s.Project), base.ShownName(to), err)
			}
		}
		a.rep.Rows = append(a.rep.Rows, applyRowOf(ApplyResolved, "respelled", s.Core, "the release spells its name %s, and this volume takes the two for one file", base.ShownName(to)))
	}
	return rest, nil
}

// respelledFacts: a file that the release ships under the new spelling of a dropped one is there already, with the dropped one's text. The
// classifier takes it for one that the project added too. Where that text is the engine's own, the release's goes over it. Once it has, the old
// name reads as a dropped file that the project changed: that one is left out.
func (a *applyPull) respelledFacts(files []applyFile, now map[string]DistFile) ([]applyFile, error) {
	ships, blobs, written := applyShips(now), map[string]string{}, map[string]bool{}
	for core := range now {
		if at, ok := base.MapToInstalled(core); ok && strings.HasPrefix(core, "core/") {
			blobs[at] = applyReleaseSide(now, core).Blob
		}
	}
	for _, old := range files {
		gone := applyActOf(old.Core, old.Bucket) == applyActDelete && applyMayDelete(old.Bucket, old.Ours.Blob, old.Base.Blob, old.Theirs.Blob)
		kept := applyActOf(old.Core, old.Bucket) == applyActMerge && old.Theirs.Blob == "" && old.Ours.Blob != ""
		if !gone && !kept {
			continue
		}
		to, err := a.shippedName(ships, old.Project)
		if err != nil {
			return nil, err
		}
		if to == "" {
			continue
		}
		if kept {
			written[old.Core] = blobs[to] == old.Ours.Blob
			continue
		}
		for i, x := range files {
			if x.Project == to && x.Bucket == ClassifyBothAdded && x.Ours == old.Ours && !x.Sited {
				files[i].Bucket = ClassifyUpstreamAdd
			}
		}
	}
	return slices.DeleteFunc(files, func(f applyFile) bool { return written[f.Core] }), nil
}
