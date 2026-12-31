package checks

import (
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

func init() {
	base.Register(base.Verb{Name: FalsifyVerb, Usage: "[--stories-dir <dir>] [--list-defers] <story-file>...", Run: Falsify})
}

// falsifyLexiconDist is the step file that owns the term list, by its path in the distribution.
const falsifyLexiconDist = "core/skills/ai-dlc/steps/stories-test-strategy.md"

// falsifyDisarmed prints why no verdict is given and answers Exit 2.
func falsifyDisarmed(w base.World, format string, a ...any) base.Result {
	return base.Refuse(w, FalsifyVerb+": DISARMED — "+format, a...)
}

// falsifyLexicon reads the term list of this tree.
func falsifyLexicon(w base.World) (path string, terms []string, problem string) {
	rel, ok := base.InLayout(w.Layout, falsifyLexiconDist)
	if !ok {
		return "", nil, "no place for the step file in this layout"
	}
	path = w.Root + "/" + rel
	if st, err := w.FS.Stat(path); err != nil || !st.IsRegular {
		return path, nil, "could not locate the step file to read the AC_UNBOUNDED_TERMS list from (" + rel + "). With no term list every story reads clean, which cannot be told from a real pass."
	}
	text, err := anchorText(w, path)
	if err != nil {
		return path, nil, fmt.Sprintf("the step file %s could not be read: %v", rel, err)
	}
	terms, problem = FalsifyTerms(text)
	if problem != "" {
		return path, nil, "EXAMINED NOTHING — the AC_UNBOUNDED_TERMS block in " + rel + " gives no term list: " + problem + ". A scan with no terms passes every story and prints the same shape of output as a full one."
	}
	return path, terms, ""
}

// falsifyRun is one run's state.
type falsifyRun struct {
	w        base.World
	list     bool
	terms    []string
	rc       int
	waivers  int
	checked  int
	unclosed bool
	windows  []FalsifyWindow
	deferIDs []string
	stop     *base.Result // set when the run cannot go on
}

func (r *falsifyRun) fail(format string, a ...any) {
	fmt.Fprintf(r.w.Stderr, format+"\n", a...)
	r.rc = 1
}

func (r *falsifyRun) disarm(format string, a ...any) {
	res := falsifyDisarmed(r.w, format, a...)
	r.stop = &res
}

// story reads one story file.
func (r *falsifyRun) story(story string) {
	shown := base.ShownName(story)
	w := r.w
	st, err := w.FS.Stat(story)
	if err != nil || !st.IsRegular {
		r.disarm("no such story file: %s", shown)
		return
	}
	data, err := w.FS.ReadFile(story)
	if err != nil {
		r.disarm("the story %s could not be read: %v. A story that could not be read is not a story that passed.", shown, err)
		return
	}
	if n := falsifyNul(string(data)); n != 0 {
		r.disarm("%s holds a NUL byte at line %d; it is not read as text.", shown, n)
		return
	}
	if !utf8.Valid(data) {
		r.disarm("%s is not UTF-8 text; it is not read in part.", shown)
		return
	}
	phys, err := base.PhysicalFile(w.FS, w.Cwd, story)
	if err != nil {
		r.disarm("the directory of %s could not be resolved: %v", shown, err)
		return
	}
	storyDir := anchorParent(phys)

	fenced, open := round.MergeReviewFenceLines(data)
	var lines []string
	if len(data) > 0 {
		lines = strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	}
	if len(lines) != len(fenced) {
		r.disarm("the fence reading of %s gave %d line(s) for %d", shown, len(fenced), len(lines))
		return
	}
	blocks, trigger, doubt := FalsifySegment(lines, fenced)
	if doubt != nil {
		r.disarm("%s line(s) %s cannot be told from an AC header or a heading: a blank outside ASCII stands where a blank would decide. Write a space there.", shown, anchorNumbers(doubt))
		return
	}
	if open != 0 {
		r.fail("FAIL: %s: a fence opened at line %d is never closed — every line after it reads as fenced, so no AC block below it is judged. Close the fence.", shown, open)
		r.unclosed = true
	}
	if blocks == nil && trigger {
		r.disarm("%s presents acceptance criteria that are not in the mandated form ('- **AC<n> (<tags>).**' or '- **AC<n> — <title>.**'). An AC that cannot be read is not an AC that passed. Given/When/Then blocks must be re-authored into numbered ACs when the story file is created.", shown)
		return
	}

	for _, b := range blocks {
		r.checked++
		body := lines[b.Start-1 : b.End]
		var keyed []string // the block without its fenced lines
		var keyedAt []int
		for i, l := range body {
			if !b.Fenced[b.Start+i] {
				keyed, keyedAt = append(keyed, l), append(keyedAt, b.Start+i)
			}
		}
		// The four keys, each: whether a line carries it, and the first such line's value.
		type keyRead struct {
			has   bool
			first string
			all   []string
		}
		read := map[string]*keyRead{"falsifiability_waiver": {}, "prior_evidence": {}, "run_not_before": {}, "defers_to": {}}
		for i, l := range keyed {
			for key, kr := range read {
				v, has, doubt := FalsifyKey(l, key)
				if doubt {
					r.disarm("%s line %d cannot be told from a `%s:` line: a blank outside ASCII stands where a blank would decide. Write a space there.", shown, keyedAt[i], key)
					return
				}
				if has {
					if !kr.has {
						kr.has, kr.first = true, v
					}
					kr.all = append(kr.all, v)
				}
			}
		}

		if r.list {
			if dto := read["defers_to"]; dto.has {
				fmt.Fprintf(w.Stdout, "%s\t%s\t%s\n", shown, b.ID, base.ShownLine(FalsifyClean(dto.first)))
				r.deferIDs = append(r.deferIDs, b.ID)
			}
			continue
		}

		waived := false
		for _, v := range read["falsifiability_waiver"].all {
			waived = waived || v != ""
		}
		for _, term := range r.terms {
			line, found := FalsifyTermLine(body, term)
			if !found {
				continue
			}
			if waived {
				fmt.Fprintf(w.Stdout, "  waiver  %s %s '%s' — %s\n", shown, b.ID, term, base.ShownLine(read["falsifiability_waiver"].first))
				r.waivers++
			} else {
				r.fail("FAIL: %s %s states its predicate with '%s', which names no bounded set — no run of this AC can come back red, so a gate reading it records PASS for a verification never performed. Replace the term with the enumerated members, their count, and an EQUALS assertion against the observed set; or add 'falsifiability_waiver: <what is unbounded, and why>' inside this AC. Line: %s", shown, b.ID, term, base.ShownLine(falsifyExcerpt(line)))
			}
			break
		}

		for _, raw := range read["prior_evidence"].all {
			cite := strings.ReplaceAll(raw, "`", "")
			if cite == "" {
				continue
			}
			cpath, anchor := cite, ""
			if i := strings.LastIndex(cite, ":"); i >= 0 {
				cpath, anchor = cite[:i], cite[i+1:]
			}
			resolved := ""
			for _, dir := range []string{w.Cwd, storyDir} {
				there, err := specFile(w, dir+"/"+cpath)
				if err != nil {
					r.disarm("the cited file %s could not be looked at: %v", base.ShownName(dir+"/"+cpath), err)
					return
				}
				if there {
					resolved = dir + "/" + cpath
					break
				}
			}
			if resolved == "" {
				r.fail("FAIL: %s %s cites 'prior_evidence: %s' and that path is not on disk. An AC consuming a value it cannot retrieve is a promissory note against evidence that may never have existed. Correct the path, or produce the artifact in this story.", shown, b.ID, base.ShownName(cite))
				continue
			}
			if anchor == "" {
				continue
			}
			text, err := w.FS.ReadFile(resolved)
			if err != nil {
				r.disarm("the cited file %s could not be read: %v", base.ShownName(resolved), err)
				return
			}
			if !FalsifyHolds(text, anchor) {
				r.fail("FAIL: %s %s cites 'prior_evidence: %s' but '%s' is absent from %s. The file resolves and the anchor does not, so the citation points into a document that no longer says what the AC assumes.", shown, b.ID, base.ShownName(cite), base.ShownName(anchor), base.ShownName(resolved))
			}
		}

		deferred := false
		if dto := read["defers_to"]; dto.has {
			if FalsifyCarryOverOK(FalsifyClean(dto.first)) {
				deferred = true
			} else {
				r.fail("REFUSED defers-to-malformed %s %s — 'defers_to: %s' is not a carry-over id CO-S<sprint>-<descriptor>. A free-text deferral is an exemption anyone can write.", shown, b.ID, base.ShownLine(dto.first))
			}
		}
		if rnb := read["run_not_before"]; rnb.has {
			if v := FalsifyClean(rnb.first); record.SprintTimeOK(v) {
				r.windows = append(r.windows, FalsifyWindow{Story: story, AC: b.ID, NotBefore: v, Deferred: deferred})
			} else {
				r.fail("REFUSED run-window-malformed %s %s — 'run_not_before: %s' is not YYYY-MM-DDTHH:MM:SSZ (UTC, Z suffix, in-range fields).", shown, b.ID, base.ShownLine(rnb.first))
			}
		}
	}
}

// judge compares each run window with the sprint's planned close, once the floor is in force.
func (r *falsifyRun) judge() {
	w := r.w
	type view struct {
		path string
		file record.SprintFile
	}
	var views []view
	for _, v := range record.SprintViews {
		p := record.SprintViewPath(w.Root, v)
		st, err := w.FS.Stat(p)
		if errors.Is(err, fs.ErrNotExist) || err == nil && !st.IsRegular {
			continue
		}
		if err != nil {
			r.disarm("%s could not be looked at: %v", base.ShownName(p), err)
			return
		}
		f, found, err := record.SprintRead(w, w.Root, v)
		if err == nil {
			err = errors.New("it was there and is gone")
			if found {
				err = falsifyViewText(f.Raw)
			}
		}
		if err != nil {
			why := err.Error()
			var answers *record.SprintError
			if errors.As(err, &answers) && answers.Unanswered != nil {
				why = answers.Unanswered.Error() // the error itself names the path again
			}
			r.disarm("%s could not be read: %s", base.ShownName(p), base.ShownName(why))
			return
		}
		views = append(views, view{p, f})
	}
	if views == nil {
		r.disarm("an AC carries run_not_before and no sprint-status file exists under %s; the window has nothing to be compared against.", base.ShownName(w.Root+"/"+record.OutputName))
		return
	}
	first, sprint := views[0].file, ""
	if first.HasSprint {
		sprint = strconv.Itoa(first.Sprint)
	}
	if FalsifySprintDoubt(string(first.Raw), sprint) {
		r.disarm("%s has a 'sprint:' line that can be read in two ways, so which sprint this is cannot be told: a blank that is no space or tab, a lone carriage return or a long run of zeros stands there. Write `sprint: <number>` on a line of its own.", base.ShownName(views[0].path))
		return
	}
	if sprint == "" {
		r.disarm("%s has no top-level integer 'sprint:' line, so the spec-adoption floor cannot be asked about this sprint.", base.ShownName(views[0].path))
		return
	}
	if !record.AdoptFileNumber(sprint) {
		r.disarm("%s names sprint %s, which is no sprint number the spec-adoption floor reads.", base.ShownName(views[0].path), sprint)
		return
	}
	a := AdoptState(w, sprint)
	state := ""
	switch {
	case a.Err != nil:
		r.disarm("the spec-adoption floor could not be read for sprint %s: %v", sprint, a.Err)
		return
	case a.State == AdoptInForce:
	case a.State == AdoptPreAdoption:
		state = "below floor"
	case a.State == AdoptUndeclared:
		state = "floor undeclared"
	case a.State == AdoptMalformed && a.Problem.Odd:
		r.disarm("the spec-adoption declaration does not read, and it holds a byte outside ASCII or a NUL byte, so whether the floor is in force for sprint %s cannot be told. Write the declaration in ASCII.", sprint)
		return
	case a.State == AdoptMalformed:
		state = "floor malformed"
	default:
		r.disarm("the spec-adoption floor answered '%s' for sprint %s, which is none of its four states.", a.State, sprint)
		return
	}
	if state != "" {
		fmt.Fprintf(w.Stdout, "SKIP RUN-WINDOW (%s) s%s — clause (c) not judged\n", state, sprint)
		return
	}
	planned, source := "", ""
	for _, v := range views {
		c, twoWays := FalsifyPlannedClose(string(v.file.Raw), v.file.Text, v.file.PlannedClose)
		if twoWays {
			r.fail("REFUSED planned-close-two-ways — the 'planned_close:' of %s reads in two ways, so no window is compared with it. Leave one 'planned_close: <time>' line in that file, ended like the others.", base.ShownName(v.path))
			return
		}
		if c != "" {
			planned, source = c, v.path
			break
		}
	}
	plannedOK := false
	if planned != "" {
		if plannedOK = record.SprintTimeOK(planned); !plannedOK {
			r.fail("REFUSED planned-close-malformed — 'planned_close: %s' in %s is not YYYY-MM-DDTHH:MM:SSZ (UTC, Z suffix, in-range fields).", base.ShownName(planned), base.ShownName(source))
		}
	}
	lastMissing, any := "", false
	for _, win := range r.windows {
		if planned == "" {
			if !any || win.Story != lastMissing {
				r.fail("REFUSED planned-close-missing %s — %s carries run_not_before: %s and no sprint-status file carries planned_close for s%s (floor in force). The lead writes planned_close at sprint planning.", base.ShownName(win.Story), win.AC, win.NotBefore, sprint)
				lastMissing, any = win.Story, true
			}
			continue
		}
		if !plannedOK || win.Deferred {
			continue
		}
		if win.NotBefore > planned {
			r.fail("REFUSED run-window-after-close %s %s — run_not_before %s is later than planned_close %s and the AC names no defers_to. Move the window, move the close, or add 'defers_to: CO-S<N>-<descriptor>' inside the AC.", base.ShownName(win.Story), win.AC, win.NotBefore, planned)
		}
	}
}

// Falsify is `check ac-falsifiability [--stories-dir <dir>] [--list-defers] <story-file>...`: every
// acceptance criterion states a predicate a run can fail. Exit 0 with a PASS line; Exit 1 with the
// findings; Exit 2, DISARMED, when a story, the term list, the sprint-status file or the floor could not
// be read. With --stories-dir every `*.md` of the directory is read too and one `EARLIEST-CLOSE` line is
// printed by a run that reached its end. With --list-defers nothing is judged: one line
// `<story>\t<AC id>\t<carry-over id>` per criterion carrying `defers_to`, and Values["defer_ids"] holds
// the criterion ids, newline-joined, each once.
func Falsify(w base.World, args []string) base.Result {
	var files []string
	dir, hasDir, list := "", false, false
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--stories-dir":
			if i+1 >= len(args) || args[i+1] == "" {
				return base.Refuse(w, "%s: --stories-dir needs a directory", FalsifyVerb)
			}
			dir, hasDir = args[i+1], true
			i++
		case a == "--list-defers":
			list = true
		case a == "-h" || a == "--help":
			return base.Usage(w, FalsifyVerb)
		case strings.HasPrefix(a, "-"):
			return base.Refuse(w, "%s: unknown option %s", FalsifyVerb, base.ShownName(a))
		case a == "":
			return base.Usage(w, FalsifyVerb)
		default:
			files = append(files, a)
		}
	}
	if hasDir {
		st, err := w.FS.Stat(dir)
		if err != nil || !st.IsDir {
			return falsifyDisarmed(w, "--stories-dir %s is not a directory", base.ShownName(dir))
		}
		names, err := w.FS.ReadDir(dir)
		if err != nil {
			return falsifyDisarmed(w, "--stories-dir %s could not be listed: %v", base.ShownName(dir), err)
		}
		sort.Strings(names)
		n := 0
		for _, name := range names {
			if strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".md") {
				continue
			}
			there, err := specFile(w, dir+"/"+name)
			if err != nil {
				return falsifyDisarmed(w, "%s could not be looked at: %v", base.ShownName(dir+"/"+name), err)
			}
			if there {
				files = append(files, dir+"/"+name)
				n++
			}
		}
		if n == 0 {
			return falsifyDisarmed(w, "--stories-dir %s holds no *.md story file; EARLIEST-CLOSE none would read as a sprint with no windows", base.ShownName(dir))
		}
	}
	if files == nil {
		return base.Usage(w, FalsifyVerb)
	}

	r := &falsifyRun{w: w, list: list}
	lexicon := ""
	if !list {
		var problem string
		if lexicon, r.terms, problem = falsifyLexicon(w); problem != "" {
			return falsifyDisarmed(w, "%s", problem)
		}
	}
	for _, story := range files {
		if r.story(story); r.stop != nil {
			return *r.stop
		}
	}
	if list {
		seen := map[string]bool{}
		var ids []string
		for _, id := range r.deferIDs {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
		return base.Result{Exit: r.rc, Values: map[string]string{"defer_ids": strings.Join(ids, "\n")}}
	}
	if r.windows != nil {
		if r.judge(); r.stop != nil {
			return *r.stop
		}
	}
	if hasDir {
		if r.unclosed {
			fmt.Fprintln(w.Stdout, "EARLIEST-CLOSE unknown")
		} else {
			fmt.Fprintln(w.Stdout, "EARLIEST-CLOSE "+FalsifyEarliest(r.windows))
		}
	}
	if r.rc == 0 {
		fmt.Fprintf(w.Stdout, "%s: PASS (%d story file(s), %d AC block(s), %d term(s) loaded, %d waiver(s))\n", FalsifyVerb, len(files), r.checked, len(r.terms), r.waivers)
		fmt.Fprintf(w.Stdout, "  lexicon:     %s\n", base.ShownName(lexicon))
		fmt.Fprintf(w.Stdout, "  story files: %s\n", specShownAll(files))
	}
	return base.Result{Exit: r.rc}
}
