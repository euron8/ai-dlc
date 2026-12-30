package update

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// StampShowVerb prints the stamp that a commit of the project holds.
const StampShowVerb = "stamp show"

func init() {
	base.Register(base.Verb{Name: StampShowVerb, Usage: "<ref>", Run: stampShowRun})
}

// stampShowRun prints the versions and commits the stamp at <ref> gives, a line each. Exit 1: the commit holds no stamp.
func stampShowRun(w base.World, args []string) base.Result {
	if len(args) != 1 || args[0] == "" || strings.HasPrefix(args[0], "-") {
		fmt.Fprintf(w.Stderr, "%s: it takes one branch, tag or commit\n", StampShowVerb)
		return base.Result{Exit: 2}
	}
	s, present, err := stampAt(w, args[0])
	switch {
	case err != nil:
		fmt.Fprintf(w.Stderr, "%s: %v\n", StampShowVerb, err)
		return base.Result{Exit: 2}
	case !present:
		fmt.Fprintf(w.Stderr, "%s: %s holds no %s\n", StampShowVerb, base.ShownName(args[0]), StampRel)
		return base.Result{Exit: 1}
	}
	for _, l := range []struct {
		name string
		f    StampField
	}{{"version", s.Version}, {"commit", s.Commit}, {"skill_version", s.SkillVersion}, {"skill_commit", s.SkillCommit}} {
		if l.f.Present {
			fmt.Fprintf(w.Stdout, "%s: %s\n", l.name, l.f.Value)
		}
	}
	return base.Result{}
}

func stampAt(w base.World, ref string) (s Stamp, present bool, err error) {
	p, err := ProjOpen(w, w.Root)
	if err != nil {
		return s, false, err
	}
	if _, err := p.OwnGit(); err != nil {
		return s, false, err
	}
	out := p.Git(nil, "rev-parse", "--verify", "--quiet", "--end-of-options", ref+"^{commit}")
	id := strings.TrimSuffix(string(out.Stdout), "\n")
	if out.Err != nil || out.Exit != 0 || id == "" {
		return s, false, errors.New(base.ShownName(ref) + " names no commit of the project" + distSaid(out))
	}
	blob, present, err := p.in(id, StampRel)
	if err != nil || !present {
		return s, false, err
	}
	if out = p.Git(nil, "cat-file", "blob", blob); out.Err != nil || out.Exit != 0 {
		return s, false, fmt.Errorf("the stamp at %s could not be read%s", base.ShownName(ref), distSaid(out))
	}
	if s, err = StampParse(out.Stdout); err != nil {
		return s, false, fmt.Errorf("%s at %s: %w", StampRel, base.ShownName(ref), err)
	}
	return s, true, nil
}
