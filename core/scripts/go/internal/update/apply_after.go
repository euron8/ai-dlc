package update

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
	"ai-dlc/internal/state"
)

func init() {
	base.Register(base.Verb{Name: ApplyAfterVerb, Usage: applyRefsUsage, Run: applyAfterWrite})
}

// applyAfterWrite judges the tree a pull has written and prints a row for each thing still owed, then a line that
// counts them. It writes nothing, and no row of it holds the stamp. Exit 0: no row; 1: rows; 2: a check could not
// tell, with its row and all others printed, or the arguments or the releases cannot be read, with nothing printed.
func applyAfterWrite(w base.World, args []string) base.Result {
	refuse := func(why any) base.Result { return base.Refuse(w, "%s: %v", ApplyAfterVerb, why) }
	a, bad := applyRefsOf(args)
	if bad != "" {
		refuse(bad)
		return base.Usage(w, ApplyAfterVerb)
	}
	r, err := applyRefsOpen(w, a)
	if err != nil {
		return refuse(err)
	}
	p := applyAfterPull{Dist: r.Dist.Dir(), Given: a.Dist != "", Base: r.Base, Theirs: r.Theirs, Hooks: map[string]bool{}}
	files, err := r.Dist.Files(r.Theirs)
	if err != nil {
		return refuse(err)
	}
	for _, f := range files {
		if name, is := strings.CutPrefix(f.Path, "core/hooks/"); is {
			p.Hooks[name] = true
		}
	}
	marker, inFlight, markerErr := applyMarkerRead(w)
	p.InFlight = inFlight || markerErr != nil
	owed := func(path string) (bool, error) {
		if markerErr != nil {
			return false, markerErr
		}
		return applyAfterOwes(w, r.Proj, marker, path)
	}
	rows := applyAfterHooks(base.Call(w, checks.HookregVerb, "--root", w.Root), p)
	rows = append(rows, applyAfterIgnore(base.Call(w, state.SyncIgnoreVerb, "--check"), p)...)
	rows = append(rows, applyAfterTracked(applyAfterTrackedAsk(w, r.Proj))...)
	rows = append(rows, applyAfterAgents(base.Call(w, state.SyncAgentsVerb, "--check"), p)...)
	rows = append(rows, applyAfterTaught(base.Call(w, state.SyncTaughtSchemaVerb, "--check"), p, owed)...)
	text, err := applyAfterPrint(rows)
	if err != nil {
		return refuse(err)
	}
	if _, err := fmt.Fprint(w.Stdout, text); err != nil {
		return refuse(fmt.Errorf("the answer could not be printed: %w", err))
	}
	return base.Result{Exit: applyAfterExit(rows)}
}

// applyAfterOwes says whether a merge handed back for the file is still to be done: the marker names the file, and
// it is byte for byte, and in its mode, what the pull found. One whose bytes were not read then, or cannot be read now, owes it.
func applyAfterOwes(w base.World, p Proj, m applyMarker, path string) (bool, error) {
	for _, f := range slices.Concat(m.Classify.Files, m.Filled.Files) {
		_, there, err := p.Stat(f.Path)
		if err != nil {
			return false, err
		}
		if !there {
			continue
		}
		if same, err := w.FS.SameFile(p.Root()+"/"+f.Path, p.Root()+"/"+path); err != nil {
			return false, fmt.Errorf("%s and %s cannot be compared: %w", base.ShownName(f.Path), base.ShownName(path), err)
		} else if !same {
			continue
		}
		untouched, unknown := applyOwed(f, applyNowOf(p, f.Path))
		return untouched || unknown, nil
	}
	return false, nil
}

// applyAfterTrackedAsk asks git which per-run state it tracks: once for all of it, and for each pattern only when
// there is some.
func applyAfterTrackedAsk(w base.World, p Proj) (tracked []applyAfterTrack, err error) {
	schema, err := record.StatefileSchemaRead(w)
	if err != nil {
		return nil, err
	}
	count := func(what string, specs ...string) (int, error) {
		out := p.Git(nil, append([]string{"ls-files", "-z", "--"}, specs...)...)
		if out.Err != nil || out.Exit != 0 {
			return 0, fmt.Errorf("git could not list what it tracks of %s%s", what, distSaid(out))
		}
		return bytes.Count(out.Stdout, []byte{0}), nil
	}
	var patterns, all []string
	for _, e := range schema.Entries {
		if e.Ignore != "" {
			patterns = append(patterns, e.Ignore)
			all = append(all, e.Ignore, strings.TrimSuffix(e.Ignore, "/"))
		}
	}
	if len(all) == 0 { // with no path git lists every file
		return nil, nil
	}
	if n, err := count("the state paths", all...); err != nil || n == 0 {
		return nil, err
	}
	for _, pat := range patterns {
		n, err := count(base.ShownName(pat), pat, strings.TrimSuffix(pat, "/"))
		if err != nil {
			return nil, err
		}
		if n > 0 {
			tracked = append(tracked, applyAfterTrack{pat, n})
		}
	}
	return tracked, nil
}
