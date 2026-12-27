package update

import (
	"bytes"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/state"
)

// The record of what the pull itself wrote, as its last step left it.

// pullMoved is each file that no longer holds what the pull's last step left: those the record names, then those edited
// since that it does not name. late adds the files that were changed before the pull too.
func pullMoved(p Proj, g pullGathered, snap pullSnapshot, rows []pullWrite, ask pullEditsFor) ([]pullAbsorbed, error) {
	held := func(path string) (string, error) { return pullHeld(p, path) }
	out, err := pullMovedOf(rows, held)
	if err != nil {
		return nil, err
	}
	asked := pullEditedOf(g.own(snap, rows), ask)
	if len(asked) == 0 {
		return out, nil
	}
	head, err := pullTree(p, "HEAD")
	if err != nil {
		return nil, err
	}
	var differs map[string]bool
	for _, e := range asked {
		if e.Sure {
			made, err := pullAgentMade(p, e, head[e.Path])
			if err != nil {
				return nil, err
			}
			if made {
				continue
			}
			now, err := held(e.Path)
			if err != nil {
				return nil, err
			}
			out = append(out, pullAbsorbed{Path: e.Path, Now: now})
			continue
		}
		now, err := held(e.Path)
		if err != nil {
			return nil, err
		}
		moved := (pullIsID(now) || now == "-") && head[e.Path].Mode != "" && now != e.Was
		if !e.Dirty {
			if differs == nil {
				if differs, err = pullWorkDiffers(p); err != nil {
					return nil, err
				}
			}
			moved = differs[e.Path]
		}
		if moved {
			out = append(out, pullAbsorbed{Path: e.Path, Now: now})
		}
	}
	return out, nil
}

// pullShips is the blob of each core file of the release, by its place in the project.
func pullShips(w base.World, pair pullPair) (map[string]applySide, error) {
	files, err := applyRelease(DistOpen(w, pair.dist), pair.theirs)
	if err != nil {
		return nil, err
	}
	ships := map[string]applySide{}
	for path := range files {
		if to, ok := base.MapToInstalled(path); ok && strings.HasPrefix(path, "core/") {
			ships[to] = applyReleaseSide(files, path)
		}
	}
	return ships, nil
}

// pullAsShipped: the project's file is there and is the release's, its mode too.
func pullAsShipped(p Proj, ships map[string]applySide, path string) (bool, error) {
	want, ok := ships[path]
	if !ok {
		return false, nil
	}
	is, err := applyProjectSide(p, path)
	return err == nil && is == want, err
}

// pullShippedNow is the files of before that now hold what the release ships: the operator put them back, or had the same. One with a staged
// version is left to the operator.
func pullShippedNow(w base.World, p Proj, pair pullPair, before, now []pullStatusRow) (map[string]bool, error) {
	was, staged, out := pullPaths(before), map[string]bool{}, map[string]bool{}
	for _, r := range now {
		staged[r.Path] = staged[r.Path] || r.XY[0] != ' ' && r.XY[0] != '?'
	}
	var ships map[string]applySide
	for _, r := range now {
		if !was[r.Path] || staged[r.Path] {
			continue
		}
		if ships == nil {
			var err error
			if ships, err = pullShips(w, pair); err != nil {
				return nil, err
			}
		}
		same, err := pullAsShipped(p, ships, r.Path)
		if err != nil {
			return nil, err
		}
		if same {
			out[r.Path] = true
		}
	}
	return out, nil
}

// pullNotShipped is moved, for an apply, less the files that hold exactly what the release ships, which an apply that was killed left, and
// less back: those in which git shows no change. They are as the project's commit has them, a new one gone or ignored, and the apply decides
// about them anew, told by pullArm.
func pullNotShipped(p Proj, pair pullPair, now []pullStatusRow, all []pullAbsorbed) (left []pullAbsorbed, back []string, err error) {
	changed, moved := pullPaths(now), []pullAbsorbed(nil)
	for _, m := range all {
		if changed[m.Path] {
			moved = append(moved, m)
		} else {
			back = append(back, m.Path)
		}
	}
	if len(moved) == 0 {
		return nil, back, nil
	}
	ships, err := pullShips(p.w, pair)
	if err != nil {
		return nil, nil, err
	}
	for _, m := range moved {
		same, err := pullAsShipped(p, ships, m.Path)
		if err != nil {
			return nil, nil, err
		}
		if !same {
			left = append(left, m)
		}
	}
	return left, back, nil
}

// pullWorkDiffers is the files that differ from the index in what a commit would hold of them: the content in the repository's form, the
// kind, the mode, the target of a link. The status also lists one that differs in its line ends alone.
func pullWorkDiffers(p Proj) (map[string]bool, error) {
	return pullDiffersFrom(p.Git(nil, pullDiffersArgs...))
}

var pullDiffersArgs = []string{"diff", "--name-only", "-z", "--no-renames", "--no-relative", "--no-ext-diff", "--no-textconv", "--ignore-submodules=dirty"}

func pullDiffersFrom(out base.Out) (map[string]bool, error) {
	if out.Err != nil || out.Exit != 0 {
		return nil, fmt.Errorf("the project's changed files could not be listed%s", distSaid(out))
	}
	paths, err := pullZeroSplit(out.Stdout)
	return pullSet(paths), err
}

// pullBelowLink: a directory of the path is a link.
func pullBelowLink(p Proj, path string) (bool, error) {
	for i := range path {
		if path[i] == '/' {
			if info, there, err := p.Lstat(path[:i]); err != nil || !there || !info.IsDir {
				return there && !info.IsDir, err
			}
		}
	}
	return false, nil
}

// pullAgentStart is how the marker of a rendered agent definition starts, whatever program rendered it.
const pullAgentStart = "<!-- " + state.SyncAgentsMarker

// pullAgentMade: an agent definition that the program renders, new or taken away. was is the entry of the project's commit. A row of finish
// asks for the rendering, after the last step. One that changed is named like any edited file.
func pullAgentMade(p Proj, e pullEdited, was pullEntry) (bool, error) {
	if !e.Came || !strings.HasPrefix(e.Path, applyAgentsAt) {
		return false, nil
	}
	info, there, err := p.Lstat(e.Path)
	if err != nil || there && !info.IsRegular {
		return false, err
	}
	if there {
		text, _, err := p.Read(e.Path)
		return err == nil && bytes.Contains(text, []byte(pullAgentStart)), err
	}
	if was.Mode == "" {
		return false, nil
	}
	out := p.Git(nil, "cat-file", "blob", was.Blob)
	if out.Err != nil || out.Exit != 0 {
		return false, pullGitFailed("cat-file", out)
	}
	return bytes.Contains(out.Stdout, []byte(pullAgentStart)), nil
}

// pullWritesSave writes the record whole. A new one is of a pull that is not delivered yet. named is what a person gave by name:
// with what the record has named before, the only way an edit of the operator's comes into it.
func pullWritesSave(w base.World, p Proj, gitDir string, g pullGathered, snap pullSnapshot, named map[string]bool) (int, error) {
	file := pullRunsFile(gitDir, "pull-writes")
	text, there, err := pullReadThere(w, file)
	if err != nil {
		return 0, err
	}
	var was pullWrites
	if there {
		if was, err = pullWritesParse(text); err != nil {
			return 0, fmt.Errorf("%s: %w", file, err)
		}
	}
	if was.Theirs != g.Theirs {
		was.Rows = nil
	}
	in := g.own(snap, was.Rows)
	for path := range named {
		in.Named[path] = true
	}
	r := pullWrites{Theirs: g.Theirs}
	for _, path := range pullOwnPaths(in) {
		id, err := pullHeld(p, path)
		if err != nil {
			return 0, err
		}
		r.Rows = append(r.Rows, pullWrite{Path: path, Blob: id})
	}
	if err := w.FS.WriteFile(file, pullWritesFormat(r), 0o644); err != nil {
		return 0, fmt.Errorf("%s could not be written: %w", file, err)
	}
	return len(r.Rows), w.FS.Remove(file + ".delivered")
}

// pullRetake adds the files a step took as the pull's own to those deliver tells of.
func pullRetake(w base.World, gitDir string, k pullKept, theirs, step string, moved []pullAbsorbed) error {
	if len(moved) == 0 {
		return nil
	}
	var rows []pullRerecorded
	seen := map[pullRerecorded]bool{}
	if k.RetakenFor == theirs {
		rows = append(rows, k.Retaken...)
	}
	for _, r := range rows {
		seen[r] = true
	}
	for _, m := range moved {
		if r := (pullRerecorded{Path: m.Path, Step: step}); !seen[r] {
			seen[r] = true
			rows = append(rows, r)
		}
	}
	return w.FS.WriteFile(pullRunsFile(gitDir, "pull-writes.rerecorded"), pullRerecordedFormat(theirs, rows), 0o644)
}
