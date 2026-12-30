package update

import (
	"fmt"
	"maps"
	"strings"

	"ai-dlc/internal/base"
)

// pullLeftoversTell says on stderr which files stand in the project that the release its stamp names, or one before it, took out of core. No
// pull tells them: its range begins at that release. It changes no answer and no exit.
func pullLeftoversTell(w base.World, p Proj, d *Dist, f pullRefFacts) {
	w.Root = p.Root()
	lines, err := pullLeftovers(w, p, d, f.Base, f.Theirs)
	for _, l := range lines {
		fmt.Fprintf(w.Stderr, "%s: %s\n", PullResolveVerb, l)
	}
	if err != nil {
		fmt.Fprintf(w.Stderr, "%s: whether a file that core no longer ships still stands here could not be told: %v\n", PullResolveVerb, err)
	}
}

// pullLeftovers is a line for each such file, and one for all tests together. Only a file with the bytes of a release is one: any other is the
// project's own, or its own edit of core's, and the two cannot be told apart.
func pullLeftovers(w base.World, p Proj, d *Dist, stamped, theirs string) (lines []string, err error) {
	cut := d.Git(nil, "rev-parse", "--is-shallow-repository")
	if cut.Err != nil || cut.Exit != 0 || strings.TrimSuffix(string(cut.Stdout), "\n") != "false" {
		return nil, fmt.Errorf("%s may hold only a part of the history%s", base.ShownName(d.Dir()), distSaid(cut))
	}
	a, err := applyOpen(w, ApplyRequest{Dist: d, Base: stamped, Theirs: stamped, proj: p})
	if err != nil {
		return nil, err
	}
	ships := map[string]bool{}
	for _, release := range []string{stamped, theirs} {
		files, err := applyRelease(d, release)
		if err != nil {
			return nil, err
		}
		maps.Copy(ships, applyShips(files))
	}
	gone := d.Git(nil, "log", "--format=", "--no-show-signature", "--no-follow", "--no-renames", "--diff-filter=D", "--name-only", "-z", stamped, "--", "core")
	if gone.Err != nil || gone.Exit != 0 {
		return nil, fmt.Errorf("the history of core could not be read%s", distSaid(gone))
	}
	keeps, tests := pullKeeps{a: a}, false
	for _, f := range pullDroppedPlaces(string(gone.Stdout), ships) {
		if info, there, err := p.Lstat(f.At); err != nil {
			return lines, err
		} else if !there || !info.IsRegular {
			continue
		}
		test := f.test(ships)
		if test && tests {
			continue
		}
		if one, err := a.shippedAs(ships, f.At); err != nil {
			return lines, err
		} else if one {
			continue
		}
		if ours, err := pullShipped(p, d, stamped, f.At, f.Core); err != nil {
			return lines, err
		} else if !ours {
			continue
		}
		if kept, err := keeps.has(f); err != nil {
			return lines, err
		} else if kept {
			continue
		}
		if test {
			tests = true
			lines = append(lines, pullLeftoverTests(f, stamped))
			continue
		}
		if len(lines) >= pullLeftoverMost {
			return append(lines, "there are more: settle these, then run this again"), nil
		}
		unsaved, err := a.unsaved(f.At)
		if err != nil {
			return lines, err
		}
		digest, err := a.dropDigest(f.At, applyDropFamily+"\t"+strings.TrimPrefix(f.Core, "core/"))
		if err != nil {
			return lines, err
		}
		named, err := pullSettingsName(p, f.At)
		if err != nil {
			return lines, err
		}
		lines = append(lines, pullLeftoverLine(f, unsaved, named, digest))
	}
	return lines, nil
}

// pullSettingsName is the settings file of the project that names the file at rel, "" for none.
func pullSettingsName(p Proj, rel string) (string, error) {
	for _, at := range []string{settingsPath, applySettingsLocal} {
		text, _, err := p.Read(at)
		if err != nil {
			return "", err
		}
		if strings.Contains(string(text), rel) {
			return at, nil
		}
	}
	return "", nil
}

// pullKeeps finds a file that is to stay: by the operator's answer, or by the decision of an update. What it reads, it reads once.
type pullKeeps struct {
	a        *applyPull
	read     bool
	releases []string
	decided  map[string]bool
}

func (k *pullKeeps) open() error {
	if k.read {
		return nil
	}
	list := k.a.refs.Dist.Git(nil, "rev-list", k.a.refs.Theirs)
	if list.Err != nil || list.Exit != 0 {
		return fmt.Errorf("the releases could not be listed%s", distSaid(list))
	}
	k.releases = strings.Split(strings.TrimSuffix(string(list.Stdout), "\n"), "\n")
	now, _, err := k.a.refs.Proj.Read(KeyDecisionsRel)
	if err != nil {
		return err
	}
	k.decided = applyKeptDigests(now)
	if !k.a.noCommit() { // the next update begins the file anew
		was := k.a.refs.Proj.Git(nil, "log", "-p", "--format=", "--no-show-signature", "--no-follow", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", "--", KeyDecisionsRel)
		if was.Err != nil || was.Exit != 0 {
			return pullGitFailed("log", was)
		}
		maps.Copy(k.decided, applyKeptDigests(was.Stdout))
	}
	if err := k.a.answers.history(); err != nil {
		return err
	}
	k.read = true
	return nil
}

func (k *pullKeeps) has(f pullGoneFile) (bool, error) {
	if err := k.open(); err != nil {
		return false, err
	}
	blobs := [2]string{"-", "-"}
	if !k.a.noCommit() {
		for i, rel := range []string{f.At, f.Core} {
			id, there, err := k.a.refs.Proj.Head(rel)
			if err != nil {
				return false, err
			}
			if there {
				blobs[i] = id
			}
		}
	}
	ours := pullKeepDigests(f, k.releases, blobs[0], blobs[1])
	verb, answered := "", false
	if k.a.answers.has {
		var err error
		if verb, answered, err = applyAnswerTo(k.a.answers.hist, func(d string) bool { return ours[d] }); err != nil {
			return false, err
		}
	}
	if answered { // the operator's word goes before the update's own
		return verb == applyPullKeep, nil
	}
	for digest := range k.decided {
		if ours[digest] {
			return true, nil
		}
	}
	return false, nil
}
