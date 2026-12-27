package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// pullStatusNow is every changed path of the project. store: what each tracked file holds is written to the object store, raw, and
// named in Work, so that a later step can tell the project's edit from the pull's.
func pullStatusNow(p Proj, store bool) ([]pullStatusRow, error) {
	status := p.Git(nil, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if status.Err != nil || status.Exit != 0 {
		return nil, fmt.Errorf("the project's changes could not be listed%s", distSaid(status))
	}
	index := p.Git(nil, "ls-files", "-s", "-z")
	if index.Err != nil || index.Exit != 0 {
		return nil, fmt.Errorf("the project's index could not be listed%s", distSaid(index))
	}
	rows, err := pullStatusParse(status.Stdout, index.Stdout)
	if err != nil || !store {
		return rows, err
	}
	var at []int
	for i, r := range rows {
		if r.XY == "??" {
			continue
		}
		info, there, err := p.Lstat(r.Path)
		if err != nil {
			return nil, err
		}
		if there && info.IsRegular {
			at = append(at, i)
		}
	}
	for len(at) > 0 {
		n := pullBatch(rows, at)
		args := []string{"hash-object", "-w", "--no-filters", "--"}
		for _, i := range at[:n] {
			args = append(args, rows[i].Path)
		}
		out := p.Git(nil, args...)
		ids := strings.Split(strings.TrimSuffix(string(out.Stdout), "\n"), "\n")
		if out.Err != nil || out.Exit != 0 || len(ids) != n {
			return nil, fmt.Errorf("the changed files could not be stored%s", distSaid(out))
		}
		for k, i := range at[:n] {
			if !pullIsID(ids[k]) {
				return nil, fmt.Errorf("git gave no id for %s", base.ShownName(rows[i].Path))
			}
			rows[i].Work = ids[k]
		}
		at = at[n:]
	}
	return rows, nil
}

// pullIgnoredNow is what git ignores in the project; a whole directory ends in "/".
func pullIgnoredNow(p Proj) ([]string, error) {
	out := p.Git(nil, "status", "--porcelain=v1", "-z", "--ignored=matching", "--untracked-files=normal")
	if out.Err != nil || out.Exit != 0 {
		return nil, fmt.Errorf("the ignored files could not be listed%s", distSaid(out))
	}
	return pullIgnoredParse(out.Stdout)
}

// pullHeld is what a path holds, for the record of the pull's writes: the raw blob, "-" for nothing there,
// "L:<target>" for a link, "?" for a thing that is neither.
func pullHeld(p Proj, rel string) (string, error) {
	info, there, err := p.Lstat(rel)
	switch {
	case err != nil:
		return "", err
	case !there:
		return "-", nil
	case info.IsLink:
		at, err := p.Path(rel)
		if err != nil {
			return "", err
		}
		target, err := p.w.FS.Readlink(at)
		return "L:" + target, err
	case !info.IsRegular:
		return "?", nil
	}
	id, there, err := p.Hash(rel)
	if err == nil && !there {
		id = "-"
	}
	return id, err
}
