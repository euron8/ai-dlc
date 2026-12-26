package checks

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"sort"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

// AdjudSeries judges the passes of a gate as series: a check that keeps failing, a new series id that hides it,
// and a repair nobody recorded.
func AdjudSeries(w base.World, args []string) base.Result {
	var (
		paths  []string
		sprint string
	)
	for i := 0; i < len(args); i++ {
		if args[i] != "--sprint" {
			paths = append(paths, args[i])
			continue
		}
		i++
		if i >= len(args) || sprint != "" || !adjudSprintRE.MatchString(args[i]) {
			return adjudUsage(w, "series")
		}
		sprint = args[i]
	}
	if len(paths) == 0 || !adjudPlain(paths...) {
		return adjudUsage(w, "series")
	}
	cannot := func(format string, a ...any) base.Result {
		return adjudOutcome(checksRefuse(w, format, a...), "invalid")
	}
	s, m, err := adjudOpenMap(w)
	if err != nil {
		return cannot("%v", err)
	}
	if _, err := AdjudEscalated(m, s, ""); err != nil {
		return cannot("%v", err)
	}
	files, spelled, err := adjudSeriesFiles(w, paths)
	if err != nil {
		return cannot("%v", err)
	}
	var (
		all    []record.AdjudVerdict
		waived bool
	)
	for _, f := range files {
		v, err := record.AdjudVerdictRead(w, f)
		if err != nil {
			return cannot("a pass that cannot be read cannot be counted: %v", err)
		}
		if !v.SchemaID.Is(s.Marker) {
			return cannot("%s is not a verdict, and a pass that cannot be read cannot be counted", f)
		}
		waived = waived || slices.ContainsFunc(v.Verdicts, func(r record.AdjudVerdictRow) bool { return r.Verdict.Is(record.AdjudWaived) })
		all = append(all, v)
	}
	var waivers []SuppressWaiverRow
	if waived {
		c := &adjudCase{w: w, m: m}
		if waivers, err = SuppressWaivers(w, c.suppressions()); err != nil {
			waivers = nil
			checksSay(w.Stderr, "NOTE: no waiver could be listed (%v), so every FAIL_WAIVED counts as a FAIL\n", err)
		}
	}
	found, bad := adjudSeries(all, s, sprint, waivers)
	if bad != nil {
		return adjudSeriesAnswer(nil, []adjudSeriesDefect{*bad})
	}
	for _, r := range found.repairs {
		d, err := adjudRepaired(w, r, spelled[r.pass.path])
		if err != nil {
			return cannot("%v", err)
		}
		if d != nil {
			found.defects = append(found.defects, *d)
		}
	}
	for _, o := range found.outside {
		checksSay(w.Stdout, "not counted: %s\n", o)
	}
	if len(found.defects) > 0 {
		return adjudSeriesAnswer(found, found.defects)
	}
	n := 0
	for _, p := range found.series {
		n += len(p)
	}
	r := adjudSeriesAnswer(found, nil)
	if n == 0 {
		fmt.Fprintf(w.Stdout, "EXAMINED NOTHING: %d files hold no series%s\n", len(files), adjudOfSprint(sprint))
		r.Status, r.Reason = "SKIP", "empty"
		return r
	}
	fmt.Fprintf(w.Stdout, "PASS %d series, %d passes%s: no check failed at %d consecutive passes\n", len(found.series), n, adjudOfSprint(sprint), adjudStallRun)
	return r
}

func adjudOfSprint(sprint string) string {
	if sprint == "" {
		return ""
	}
	return " of sprint " + sprint
}

func adjudSeriesAnswer(f *adjudSeriesFound, defects []adjudSeriesDefect) base.Result {
	r := base.Result{Values: map[string]string{"outcome": "pass", "series": "0"}}
	if f != nil {
		r.Values["series"] = fmt.Sprint(len(f.series))
		if len(f.series) == 0 {
			r.Values["outcome"] = "empty"
		}
	}
	for _, d := range defects {
		r.Exit, r.Values["outcome"] = 1, "blocked"
		r.Findings = append(r.Findings, base.Finding{Rule: adjudRuleSeries, Path: d.path, Text: d.text})
	}
	return r
}

// suppressions names the files the escalation entries are listed from.
func (c *adjudCase) suppressions() SuppressOptions {
	esc := c.w.Env(adjudEscalationsEnv)
	if esc == "" {
		esc = strings.TrimRight(c.w.Root, "/") + "/docs/" + "escalations/pending.md"
	}
	return SuppressOptions{Escalations: esc, GateMetrics: c.w.Env(adjudMetricsEnv), EnforcementMap: c.m.Path}
}

// adjudSeriesFiles is every .json file under the directories and every file named, in path order: once for each
// spelling the arguments give it, so a file reached by two is there twice. A path that is not there or cannot be
// listed is an error: it is no series without a stall. as gives each file the first path that named it.
func adjudSeriesFiles(w base.World, paths []string) (out []string, as map[string]string, err error) {
	var found []string
	spelled := map[string]bool{}
	as = map[string]string{}
	add := func(spelling, path string) {
		if !spelled[spelling] {
			spelled[spelling] = true
			out = append(out, path)
			if _, ok := as[path]; !ok {
				as[path] = spelling
			}
		}
	}
	var walk func(dir string) error
	walk = func(dir string) error {
		names, err := w.FS.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, n := range names {
			p := dir + "/" + n
			st, err := w.FS.Lstat(p)
			if err != nil {
				return err
			}
			if st.IsDir {
				if err := walk(p); err != nil {
					return err
				}
			} else if strings.HasSuffix(n, ".json") {
				found = append(found, p)
			}
		}
		return nil
	}
	for _, p := range paths {
		phys, err := base.PhysicalPath(w.FS, w.Cwd, p)
		if err != nil {
			return nil, nil, checksErrorf("%s cannot be read: %v", p, err)
		}
		st, err := w.FS.Stat(phys)
		switch {
		case err != nil:
			return nil, nil, checksErrorf("%s cannot be read: %v", p, err)
		case !st.IsDir:
			add(p, phys)
		default:
			found = nil
			if err := walk(phys); err != nil {
				return nil, nil, err
			}
			for _, f := range found {
				add(strings.TrimSuffix(p, "/")+strings.TrimPrefix(f, phys), f)
			}
		}
	}
	sort.Strings(out)
	return out, as, nil
}

// adjudAbove is a path less its last name, by the text alone: "." when it has one name only.
func adjudAbove(path string) string {
	above := path[:strings.LastIndexByte(path, '/')+1]
	switch cut := strings.TrimRight(above, "/"); {
	case cut != "":
		return cut
	case above != "":
		return "/"
	}
	return "."
}

// adjudRepaired looks for the record of a repair: in a sprint's directory of the tree the verdict is in, named
// for a gate and the pass, with a disposition, an edit and a derivation. nil: there is one. The tree is the one the
// verdict was named in, two names up from the file; where that is not the one it is in, the answer is an error, and
// so it is where that path holds a `*`, a `?` or a `[`: the program this replaces reads the path as a pattern, and may look
// in another directory or in none.
func adjudRepaired(w base.World, r adjudRepairAsk, spelled string) (*adjudSeriesDefect, error) {
	const planning = "planning-artifacts"
	dir := r.pass.path[:strings.LastIndexByte(r.pass.path, '/')]
	state := dir[:strings.LastIndexByte(dir, '/')+1]
	above := adjudAbove(adjudAbove(spelled))
	if adjudMagic(above) {
		return nil, checksErrorf("the path %q of a verdict has a `*`, a `?` or a `[` in the part that leads to its tree, and no repair record is looked for there: name its directory by a path without one", spelled)
	}
	named, err := base.PhysicalPath(w.FS, w.Cwd, above+"/.")
	if err != nil {
		return nil, err
	}
	if same, err := w.FS.SameFile(named, state); err != nil || !same {
		return nil, checksErrorf("the tree of %s cannot be told from the path %q: name its directory by its whole path, with no link into another tree", r.pass.path, spelled)
	}
	sprints, err := w.FS.ReadDir(state + planning)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var own, others []string
	for _, sp := range sprints {
		at := state + planning + "/" + sp
		if strings.HasPrefix(sp, ".") {
			continue
		}
		if st, err := w.FS.Stat(at); err != nil && !base.NothingThere(err) {
			return nil, err
		} else if err != nil || !st.IsDir {
			continue
		}
		names, err := w.FS.ReadDir(at)
		if err != nil {
			return nil, err
		}
		for _, n := range names {
			mine, match := adjudRepairNames(n, r.pass.gate, r.number)
			switch {
			case mine:
				own = append(own, at+"/"+n)
			case match:
				others = append(others, at+"/"+n)
			}
		}
	}
	unstructured := ""
	for _, f := range append(own, others...) {
		if st, err := w.FS.Stat(f); err != nil && !base.NothingThere(err) {
			return nil, err
		} else if err != nil || !st.IsRegular || st.Size == 0 {
			continue
		}
		text, err := w.FS.ReadFile(f)
		if err != nil {
			return nil, err
		}
		whole := true
		for _, label := range []string{"disposition", "edit", "derivation"} {
			whole = whole && round.ConvRepairField(label, text)
		}
		if whole {
			return nil, nil
		}
		unstructured = f
	}
	fell := fmt.Sprintf("the series %q had %d failed checks at pass %d and %d at the next", r.pass.series, r.from, r.number, r.to)
	if unstructured != "" {
		return &adjudSeriesDefect{r.pass.path, "UNSTRUCTURED REPAIR RECORD: " + fell + ", and " + unstructured +
			" lacks one of the lines `disposition:`, `edit:` and `derivation:`"}, nil
	}
	return &adjudSeriesDefect{r.pass.path, fmt.Sprintf("MISSING REPAIR RECORD: %s, and no sprint directory under %s holds gate-%s-repair-p%d.md, nor gate-%s-resolution-p%d.md for a failure the lead closed by a resolution",
		fell, state+planning, r.pass.gate, r.number, r.pass.gate, r.number)}, nil
}
