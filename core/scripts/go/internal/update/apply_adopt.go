package update

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
)

// applyAdopt gives the checks that extensions define as headings what a gate needs to load them: an anchor under
// each heading and a gate_types: line, in one write for each extension. Without --write it says what is owed. Exit 0:
// nothing is owed, or not any more. Exit 1: something is. Exit 2: it could not be told, or an answer cannot be
// taken; nothing is written unless a row says so.
func applyAdopt(w base.World, args []string) base.Result {
	refuse := func(format string, a ...any) base.Result {
		return base.Refuse(w, ApplyAdoptVerb+": "+format, a...)
	}
	a, fault := applyAdoptParse(args)
	if fault != "" {
		return refuse("%s", fault)
	}
	run, err := applyAdoptGather(w)
	if err != nil {
		return refuse("%v", err)
	}
	if run == nil {
		if len(a.Entries) > 0 {
			return refuse("--entry %s: the project has no extensions", base.ShownName(a.Entries[0].Entry))
		}
		return applyAdoptEnd(w, nil, nil)
	}
	if err := run.answer(a); err != nil {
		return refuse("%v", err)
	}
	if !a.Write {
		return applyAdoptEnd(w, run.rows, nil)
	}
	for _, e := range run.ready {
		if err := applyAdoptPut(w, run.skill+"/"+e.rel, []byte(e.text), []byte(e.new)); err != nil {
			return applyAdoptEnd(w, run.rows, fmt.Errorf("%s is not written: %w", base.ShownName(e.rel), err))
		}
		done := "anchors for " + strings.Join(e.plan.IDs, " ")
		if !e.plan.Declared {
			done += ", and gate_types: [" + strings.Join(e.types, ", ") + "]"
		}
		run.rows = append(run.rows, ApplyRow{Kind: ApplyResolved, Code: "adopt-checks", Subject: base.ShownName(e.rel), Detail: done})
	}
	return applyAdoptEnd(w, run.rows, nil)
}

// applyAdoptEnd prints the rows and gives the exit they mean.
func applyAdoptEnd(w base.World, rows []ApplyRow, err error) base.Result {
	res := base.Result{}
	for _, r := range rows {
		line, lerr := ApplyRowLine(r)
		if lerr != nil {
			return base.Refuse(w, "%s: a row about %s cannot be printed: %v", ApplyAdoptVerb, base.ShownName(r.Subject), lerr)
		}
		if _, perr := fmt.Fprintln(w.Stdout, line); perr != nil {
			return base.Refuse(w, "%s: the answer could not be printed: %v", ApplyAdoptVerb, perr)
		}
		if r.Kind != ApplyResolved {
			res.Exit = 1
		}
	}
	if err != nil {
		return base.Refuse(w, "%s: %v", ApplyAdoptVerb, err)
	}
	if len(rows) == 0 {
		if _, perr := fmt.Fprintf(w.Stdout, "%s: every check an extension defines can load; nothing to adopt\n", ApplyAdoptVerb); perr != nil {
			return base.Refuse(w, "%s: the answer could not be printed: %v", ApplyAdoptVerb, perr)
		}
	}
	return res
}

// applyAdoptEntry is one extension.
type applyAdoptEntry struct {
	rel, text string // rel is from the skill directory
	hooked    bool   // its hooks: line leads to the gate file
	respelled bool
	plan      applyAdoptPlan
	types     []string
	new       string // the whole file as it is to be written
}

type applyAdoptRun struct {
	w           base.World
	skill, gate string
	entries     []*applyAdoptEntry
	legal       []string // the gate types
	rows        []ApplyRow
	ready       []*applyAdoptEntry
}

// applyAdoptGather reads the extensions, the gate file and what replaces parts of it. nil: there are no extensions.
func applyAdoptGather(w base.World) (*applyAdoptRun, error) {
	gate, ok := base.InLayout(base.Installed, "core/skills/ai-dlc/"+applyAdoptStep)
	if !ok {
		return nil, errors.New("where the gate file is installed is not known")
	}
	r := &applyAdoptRun{w: w, gate: strings.TrimRight(w.Root, "/") + "/" + gate}
	r.skill = strings.TrimSuffix(r.gate, "/"+applyAdoptStep)
	exts, links, there, err := applyAdoptWalk(w, r.skill, "extensions")
	if err != nil || !there {
		return nil, err
	}
	for _, l := range links {
		r.rows = append(r.rows, ApplyRow{Kind: ApplyDecide, Code: applyAdoptUndecided, Subject: base.ShownName(l),
			Detail: "is a link to a directory, and no gate looks for extensions behind one. Put the files themselves there"})
	}
	hooked := false
	for _, e := range exts {
		for i, name := range applyAdoptNames(e.text, "hooks") {
			if i == 0 && name == applyAdoptStep {
				e.hooked = true
			} else if name == applyAdoptStep {
				e.hooked, e.respelled = true, true
			} else if name != "" && !e.hooked {
				same, err := w.FS.SameFile(r.skill+"/"+name, r.gate)
				if err != nil && !base.NothingThere(err) {
					return nil, fmt.Errorf("what %s hooks cannot be looked for: %w", base.ShownName(e.rel), err)
				}
				e.hooked, e.respelled = same, same
			}
		}
		hooked = hooked || e.hooked
		r.entries = append(r.entries, e)
	}
	if !hooked {
		return r, nil
	}

	values, err := r.check("", "")
	if err != nil {
		return nil, err
	}
	r.legal = strings.Split(values["rows"], "\n")
	held, err := r.held(values["manifest_source"])
	if err != nil {
		return nil, err
	}
	for _, e := range r.entries {
		if !e.hooked {
			continue
		}
		e.plan = applyAdoptJudge(e.text, held, e.respelled)
		if e.plan.Code == "" && len(e.plan.IDs) > 0 && e.plan.Declared {
			if err := r.settle(e, nil); err != nil {
				return nil, err
			}
		}
	}
	return r, nil
}

// held is the anchor lines the lead reads in the gate file: an override named after the file stands in its place, and
// one that replaces a part of it adds its own. source is where the gate manifest check found the manifest.
func (r *applyAdoptRun) held(source string) (map[string]bool, error) {
	overrides, _, _, err := applyAdoptWalk(r.w, r.skill, "overrides")
	if err != nil {
		return nil, err
	}
	whole := "overrides/" + strings.ReplaceAll(applyAdoptStep, "/", "__")
	var texts []string
	replaced := false
	for _, o := range overrides {
		names := applyAdoptNames(o.text, "shadows")
		if o.rel == whole {
			replaced = true
			if source != whole && strings.Contains(o.text, "GATE_MANIFEST"+"_END") {
				return nil, fmt.Errorf("which gate manifest the lead reads cannot be told: %s holds one, and its shadows: line does not say that it replaces the one of %s", whole, applyAdoptStep)
			}
		} else if len(names) == 0 || names[0] != applyAdoptStep {
			continue
		}
		texts = append(texts, o.text)
	}
	if !replaced {
		data, err := r.w.FS.ReadFile(r.gate)
		if err != nil {
			return nil, fmt.Errorf("the gate file cannot be read: %w", err)
		}
		texts = append(texts, string(data))
	}
	return applyAdoptHeld(texts...), nil
}

// check is the answer of the gate manifest check, with the extension rel read as text where rel is not empty.
func (r *applyAdoptRun) check(rel, text string) (map[string]string, error) {
	w := r.w
	if rel != "" {
		w.FS = base.FSOver(applyAdoptFS{w.FS, r.skill + "/" + rel, []byte(text)}, w.FS)
	}
	var said bytes.Buffer
	w.Stdout, w.Stderr = io.Discard, &said
	res := checks.Manifest(w, []string{r.gate})
	if res.Exit == 2 || res.Values["rows"] == "" {
		return nil, fmt.Errorf("the gate manifest cannot be read: %s", base.ShownName(base.TrimSpaceC(said.String())))
	}
	return res.Values, nil
}

// applyAdoptFS is a file system in which one file already holds what is to be written.
type applyAdoptFS struct {
	base.FS
	path string
	data []byte
}

func (f applyAdoptFS) ReadFile(p string) ([]byte, error) {
	if p == f.path {
		return f.data, nil
	}
	return f.FS.ReadFile(p)
}

// settle makes the text of e with the types, and keeps it when the gate manifest check would then load its checks.
func (r *applyAdoptRun) settle(e *applyAdoptEntry, types []string) error {
	text := applyAdoptText(e.plan, types)
	values, err := r.check(e.rel, text)
	if err != nil {
		return err
	}
	got, why := applyAdoptLoads(values, e.rel, e.plan.IDs)
	if why != "" {
		e.plan.Code, e.plan.Why = applyAdoptUndecided, "it is not written: "+why+". Correct its frontmatter by hand"
		return nil
	}
	e.new, e.types = text, got
	return nil
}

// answer gives each extension that owes something its gate types, and leaves in rows what stays owed and in ready
// what can be written.
func (r *applyAdoptRun) answer(a applyAdoptArgs) error {
	own := map[*applyAdoptEntry][]string{}
	for _, x := range a.Entries {
		e, err := r.find(x.Entry)
		if err != nil {
			return err
		}
		if own[e] != nil {
			return fmt.Errorf("--entry names %s twice", base.ShownName(e.rel))
		}
		if own[e], err = r.types(x.Types); err != nil {
			return err
		}
	}
	var global []string
	if a.Global != "" {
		var err error
		if global, err = r.types(a.Global); err != nil {
			return err
		}
	}
	var open []*applyAdoptEntry
	for _, e := range r.entries {
		switch {
		case e.plan.Code != "":
			kind := ApplyDecide
			if e.plan.Code == applyAdoptUndeclared {
				kind = ApplyWorklist
			}
			r.rows = append(r.rows, ApplyRow{Kind: kind, Code: e.plan.Code, Subject: base.ShownName(e.rel), Detail: e.plan.Why})
		case len(e.plan.IDs) == 0:
		case own[e] == nil:
			open = append(open, e)
		default:
			if err := r.take(e, own[e], a.Write); err != nil {
				return err
			}
		}
	}
	if global != nil && len(open) > 1 {
		var names []string
		for _, e := range open {
			names = append(names, base.ShownName(e.rel))
		}
		return fmt.Errorf("one --gate-types for %d extensions: %s. Each needs its own answer. Run `%s`, with one --entry and its --gate-types for each",
			len(open), strings.Join(names, ", "), NextStep(ApplyAdoptVerb, "--entry", "<path>", "--gate-types", "<list>", "--write"))
	}
	for _, e := range open {
		if global == nil {
			r.rows = append(r.rows, applyAdoptOwed(e.rel, e.plan, e.types, r.legal))
		} else if err := r.take(e, global, a.Write); err != nil {
			return err
		}
	}
	return nil
}

func (r *applyAdoptRun) types(list string) ([]string, error) {
	types, bad := applyAdoptTypes(list, r.legal)
	if len(types) == 0 {
		return nil, errors.New("--gate-types names no gate type")
	}
	if len(bad) > 0 && len(r.legal) > 0 {
		return nil, fmt.Errorf("the gate manifest has no row for %s; its gate types are: %s", base.ShownName(strings.Join(bad, " ")), strings.Join(r.legal, " "))
	}
	return types, nil
}

// take settles an extension with the operator's answer. One that already says its gate types keeps them, and an
// answer that says others is refused.
func (r *applyAdoptRun) take(e *applyAdoptEntry, types []string, write bool) error {
	if !e.plan.Declared {
		if err := r.settle(e, types); err != nil {
			return err
		}
	} else if !slices.Equal(slices.Sorted(slices.Values(types)), slices.Sorted(slices.Values(e.types))) {
		return fmt.Errorf("%s says its gate types itself: %s. Give the same ones, or change its gate_types: line first",
			base.ShownName(e.rel), strings.Join(e.types, " "))
	}
	switch {
	case e.plan.Code != "":
		r.rows = append(r.rows, ApplyRow{Kind: ApplyDecide, Code: e.plan.Code, Subject: base.ShownName(e.rel), Detail: e.plan.Why})
	case write:
		r.ready = append(r.ready, e)
	default:
		r.rows = append(r.rows, applyAdoptOwed(e.rel, e.plan, e.types, r.legal))
	}
	return nil
}

// find is the one extension that --entry names: a path from where the caller stands, from the project or from the
// skill directory, or a file name alone.
func (r *applyAdoptRun) find(named string) (*applyAdoptEntry, error) {
	var found []*applyAdoptEntry
	for _, e := range r.entries {
		hit := strings.HasSuffix(e.rel, "/"+named) && !strings.Contains(named, "/")
		for _, dir := range []string{"", strings.TrimRight(r.w.Root, "/") + "/", r.skill + "/"} {
			if hit || dir != "" && strings.HasPrefix(named, "/") {
				break
			}
			same, err := r.w.FS.SameFile(dir+named, r.skill+"/"+e.rel)
			if err != nil && !base.NothingThere(err) {
				return nil, fmt.Errorf("--entry %s cannot be looked for: %w", base.ShownName(named), err)
			}
			hit = same
		}
		if hit {
			found = append(found, e)
		}
	}
	switch len(found) {
	case 0:
		return nil, fmt.Errorf("--entry %s is no extension of this project", base.ShownName(named))
	case 1:
		return found[0], nil
	}
	var names []string
	for _, e := range found {
		names = append(names, base.ShownName(e.rel))
	}
	return nil, fmt.Errorf("--entry %s names %d extensions: %s. Give the whole path of one", base.ShownName(named), len(found), strings.Join(names, ", "))
}

// applyAdoptWalk reads every *.md file below skill/name, sorted by path. links is the links to directories, which are
// not entered. there is false when the directory does not exist.
func applyAdoptWalk(w base.World, skill, name string) (files []*applyAdoptEntry, links []string, there bool, err error) {
	st, err := w.FS.Stat(skill + "/" + name)
	if base.NothingThere(err) || err == nil && !st.IsDir {
		return nil, nil, false, nil
	}
	if err != nil {
		return nil, nil, false, fmt.Errorf("%s cannot be read: %w", base.ShownName(name), err)
	}
	var walk func(dir string) error
	walk = func(dir string) error {
		names, err := w.FS.ReadDir(skill + "/" + dir)
		if err != nil {
			return fmt.Errorf("%s cannot be read: %w", base.ShownName(dir), err)
		}
		for _, n := range names {
			rel := dir + "/" + n
			st, err := w.FS.Lstat(skill + "/" + rel)
			link := err == nil && st.IsLink
			if link {
				if st, err = w.FS.Stat(skill + "/" + rel); base.NothingThere(err) && !strings.HasSuffix(n, ".md") {
					continue
				}
			}
			switch {
			case err != nil:
			case st.IsDir && link:
				links = append(links, rel)
				continue
			case st.IsDir:
				if err := walk(rel); err != nil {
					return err
				}
				continue
			case !strings.HasSuffix(n, ".md"):
				continue
			case !st.IsRegular:
				err = errors.New("it is not a plain file")
			default:
				var data []byte
				if data, err = w.FS.ReadFile(skill + "/" + rel); err == nil && !utf8.Valid(data) {
					err = errors.New("it is not a UTF-8 text file")
				}
				files = append(files, &applyAdoptEntry{rel: rel, text: string(data)})
			}
			if err != nil {
				return fmt.Errorf("%s cannot be read: %w", base.ShownName(rel), err)
			}
		}
		return nil
	}
	if err := walk(name); err != nil {
		return nil, nil, false, err
	}
	slices.SortFunc(files, func(a, b *applyAdoptEntry) int { return strings.Compare(a.rel, b.rel) })
	return files, links, true, nil
}

// applyAdoptPut writes now to a file of the project that still holds was, and reads it back. The file keeps its mode,
// and a link stays one: what it leads to is written. A file outside the project is refused.
func applyAdoptPut(w base.World, path string, was, now []byte) error {
	at, mode, err := applyAdoptLook(w, path, was)
	if err != nil {
		return err
	}
	if err := w.FS.WriteFile(at, now, mode); err != nil {
		return err
	}
	data, err := w.FS.ReadFile(at)
	if err != nil {
		return fmt.Errorf("it was written and cannot be read back: %w", err)
	}
	if !bytes.Equal(data, now) {
		return errors.New("it was written and does not read back the same")
	}
	return nil
}

// applyAdoptLook says where a file that is to be rewritten stands and its mode, or why it may not be written.
func applyAdoptLook(w base.World, path string, was []byte) (at string, mode uint32, err error) {
	root, err := base.PhysicalPath(w.FS, w.Cwd, w.Root)
	if err != nil {
		return "", 0, err
	}
	at, err = base.PhysicalPath(w.FS, w.Cwd, path)
	if err != nil {
		return "", 0, err
	}
	if !strings.HasPrefix(at, strings.TrimRight(root, "/")+"/") {
		return "", 0, errors.New("it leads out of the project")
	}
	st, err := w.FS.Stat(at)
	if err != nil {
		return "", 0, err
	}
	if !st.IsRegular {
		return "", 0, errors.New("it is not a plain file")
	}
	if st.Mode&0o200 == 0 {
		return "", 0, errors.New("its owner may not write it")
	}
	data, err := w.FS.ReadFile(at)
	if err != nil {
		return "", 0, err
	}
	if !bytes.Equal(data, was) {
		return "", 0, errors.New("it changed while it was being read. Run the same command again")
	}
	return at, st.Mode & 0o777, nil
}
