package update

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"ai-dlc/internal/base"
)

const (
	ledgerExtDir     = ".claude/skills/ai-dlc/extensions"
	ledgerRefusalRec = "core/skills/ai-dlc-update/reconcile/push-refusals.tsv"
)

// LedgerDrain returns one row per block of every extension the project offers upstream. On an error nothing
// may be drained.
func LedgerDrain(w base.World, dist, theirs string) ([]LedgerBlock, error) {
	rows, _, err := ledgerDrain(w, DistOpen(w, dist), Proj{}, theirs)
	return rows, err
}

// ledgerDrain reads the release through d. proj is as projShared takes it.
func ledgerDrain(w base.World, d *Dist, proj Proj, theirs string) (rows []LedgerBlock, notes []string, err error) {
	id, err := d.Commit(theirs)
	if err != nil {
		return nil, nil, fmt.Errorf("theirs does not resolve in the clone: %w", err)
	}
	rec, had, err := d.Show(id, ledgerRefusalRec)
	if err != nil {
		return nil, nil, err
	}
	if !had {
		return nil, nil, fmt.Errorf("%s is not at %s, so no refusal can be honoured", ledgerRefusalRec, base.ShownName(theirs))
	}
	refused, err := ledgerRefusals(rec)
	if err != nil {
		return nil, nil, fmt.Errorf("%s at %s: %w", ledgerRefusalRec, base.ShownName(theirs), err)
	}
	p, err := projShared(w, proj, w.Root)
	if err != nil {
		return nil, nil, err
	}
	if _, err := p.OwnGit(); err != nil {
		return nil, nil, err
	}
	files, err := ledgerExtFiles(w, p, ledgerExtDir)
	if err != nil {
		return nil, nil, err
	}
	offered := false
	for _, f := range files {
		doc, err := w.FS.ReadFile(p.Root() + "/" + f)
		if err != nil {
			return nil, nil, fmt.Errorf("%s cannot be read: %w", base.ShownName(f), err)
		}
		ext, err := ledgerExtensionRead(doc)
		if err != nil {
			return nil, nil, fmt.Errorf("%s %w", base.ShownName(f), err)
		}
		offered = offered || ext.Candidate
		for _, n := range ext.Notes {
			notes = append(notes, base.ShownName(f)+" "+n)
		}
		rows = append(rows, ledgerJudgeBlocks(base.ShownName(f), ext.Blocks, refused)...)
	}
	if !offered {
		notes = append(notes, ledgerExtDir+" holds no extension with push_candidate: true, so there is nothing to drain")
	}
	return rows, notes, nil
}

// ledgerExtFiles lists the extensions below dir, in the order of their names. A directory that is a link is
// refused, and so is an extension that leads out of the project or to nothing: what it offers would be
// missed without a word.
func ledgerExtFiles(w base.World, p Proj, dir string) ([]string, error) {
	info, err := w.FS.Lstat(p.Root() + "/" + dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("%s is not there, so no candidate can be found; is this the project's root?", dir)
	case err != nil:
		return nil, fmt.Errorf("%s cannot be read: %w", dir, err)
	case info.IsLink:
		return nil, fmt.Errorf("%s is a symbolic link; it must be a directory of the project", dir)
	case !info.IsDir:
		return nil, fmt.Errorf("%s is not a directory", dir)
	}
	var out []string
	if err := ledgerExtWalk(w, p, dir, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func ledgerExtWalk(w base.World, p Proj, dir string, out *[]string) error {
	names, err := w.FS.ReadDir(p.Root() + "/" + dir)
	if err != nil {
		return fmt.Errorf("%s cannot be listed: %w", base.ShownName(dir), err)
	}
	for _, n := range names {
		rel := dir + "/" + n
		shown := base.ShownName(rel)
		info, err := w.FS.Lstat(p.Root() + "/" + rel)
		if err != nil {
			return fmt.Errorf("%s cannot be read: %w", shown, err)
		}
		mine := path.Ext(n) == ".md" && n != "README.md"
		if info.IsLink {
			to, err := w.FS.Stat(p.Root() + "/" + rel)
			switch {
			case errors.Is(err, fs.ErrNotExist) && !mine:
				continue
			case err != nil:
				return fmt.Errorf("%s is a symbolic link that leads to nothing that can be read", shown)
			case to.IsDir:
				return fmt.Errorf("%s is a symbolic link to a directory; it must be a directory of the project", shown)
			case !mine:
				continue
			}
			real, err := base.PhysicalPath(w.FS, w.Root, p.Root()+"/"+rel)
			if err != nil {
				return fmt.Errorf("%s cannot be resolved: %w", shown, err)
			}
			if !strings.HasPrefix(real, p.Root()+"/") {
				return fmt.Errorf("%s is a symbolic link that leads out of the project", shown)
			}
			info = to
		}
		switch {
		case info.IsDir:
			if err := ledgerExtWalk(w, p, rel, out); err != nil {
				return err
			}
		case !mine:
		case !info.IsRegular:
			return fmt.Errorf("%s is not a plain file", shown)
		default:
			*out = append(*out, rel)
		}
	}
	return nil
}
