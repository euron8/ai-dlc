package checks

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// LayerVerb holds a project's extensions and overrides to the layer contract and to the core text they stand on.
const LayerVerb = "check layer-entries"

func init() {
	base.Register(base.Verb{Name: LayerVerb, Usage: "[--check-refs] [<project-root>]", Run: LayerEntries})
}

const layerSkill = ".claude/skills/ai-dlc"

// layerReader reads the files the rule judges and keeps the name of each it could not read.
type layerReader struct {
	w      base.World
	root   string
	unread []string
	failed map[string]bool
}

func (r *layerReader) lost(path string, why any) {
	if !r.failed[path] {
		r.failed[path] = true
		r.unread = append(r.unread, checksLine("%s: %v", path, why))
	}
}

// file reads a path from the root. A file that is not text is one that could not be read.
func (r *layerReader) file(path string) layerMaybe {
	at := r.root + "/" + path
	st, err := r.w.FS.Stat(at)
	if base.NothingThere(err) || err == nil && !st.IsRegular {
		return layerMaybe{Path: path}
	}
	var data []byte
	if err == nil {
		data, err = r.w.FS.ReadFile(at)
	}
	if err == nil && (!utf8.Valid(data) || strings.IndexByte(string(data), 0) >= 0) {
		err = errors.New("it is not text: it has a zero byte or is not UTF-8")
	}
	if err != nil {
		r.lost(path, err)
		return layerMaybe{Path: path, Lost: true}
	}
	return layerMaybe{Path: path, Text: string(data), There: true}
}

// tree reads every .md file below a directory, linked files with it. A linked directory is not entered, and is
// named as not read. entries leaves out every README.md.
func (r *layerReader) tree(dir string, entries bool) []layerDoc {
	names, err := r.w.FS.ReadDir(r.root + "/" + dir)
	if base.NothingThere(err) {
		return nil
	}
	if err != nil {
		r.lost(dir, err)
		return nil
	}
	slices.Sort(names)
	var out []layerDoc
	for _, n := range names {
		p := dir + "/" + n
		st, err := r.w.FS.Lstat(r.root + "/" + p)
		if err == nil && st.IsLink {
			if st, err = r.w.FS.Stat(r.root + "/" + p); err == nil && st.IsDir {
				err = errors.New("it is a link to a directory, which is not entered")
			}
		}
		switch {
		case err != nil:
			r.lost(p, err)
		case st.IsDir:
			out = append(out, r.tree(p, entries)...)
		case strings.HasSuffix(n, ".md") && !(entries && n == "README.md"):
			if f := r.file(p); f.There {
				out = append(out, layerDoc{p, f.Text})
			}
		}
	}
	return out
}

// exists says whether anything is at a path from the root.
func (r *layerReader) exists(path string) bool {
	_, err := r.w.FS.Stat(r.root + "/" + path)
	if err != nil && !base.NothingThere(err) {
		r.lost(path, err)
	}
	return err == nil
}

// git runs git over the root. An exit other than 0 and those in may is a call that failed.
func (r *layerReader) git(what string, may []int, args ...string) (out string, ok bool) {
	o := artpathGitOut(r.w, r.root, append([]string{"--literal-pathspecs"}, args...)...)
	if o.Err != nil || o.Exit != 0 && !slices.Contains(may, o.Exit) {
		why := fmt.Sprintf("exit %d: %s", o.Exit, strings.TrimRight(string(o.Stderr), "\n"))
		if o.Err != nil {
			why = o.Err.Error()
		}
		r.lost(what, "git "+args[0]+": "+why)
	}
	return string(o.Stdout), o.Err == nil && o.Exit == 0
}

// history asks git what the entries and the inventory need of it.
func (r *layerReader) history(in *layerInput) {
	const what = "the project's git history"
	in.Git = layerGitNone
	var may []int
	if _, err := r.w.FS.Lstat(r.root + "/.git"); errors.Is(err, fs.ErrNotExist) {
		may = []int{128} // git's answer where there is no repository; with one here, it could not read it
	}
	inside, ok := r.git(what, may, "rev-parse", "--is-inside-work-tree")
	if !ok || strings.TrimRight(inside, "\n") != "true" {
		return
	}
	if _, err := base.OwnGitDir(r.w, r.root); err != nil {
		r.lost(what, err)
		return
	}
	in.Git = layerGitOK
	if shallow, _ := r.git(what, nil, "rev-parse", "--is-shallow-repository"); strings.TrimRight(shallow, "\n") != "false" {
		in.Git = layerGitShallow
	}
	list, _ := r.git("the names git tracks", nil, "ls-files", "-z")
	for _, p := range strings.Split(list, "\x00") {
		for p != "" && !in.Tracked[p] {
			in.Tracked[p] = true
			p = p[:max(strings.LastIndex(p, "/"), 0)]
		}
	}
	for _, f := range in.Extensions {
		if !in.Tracked[f.Path] || in.Git != layerGitOK {
			continue
		}
		diff, _ := r.git("the history of "+f.Path, nil, "log", "-p", "--no-color", "--no-ext-diff", "--no-textconv", "--text", "--format=", "--", f.Path)
		var had []string
		for _, l := range strings.Split(diff, "\n") {
			if l, added := strings.CutPrefix(l, "+"); added {
				had = append(had, l)
			}
		}
		in.History[f.Path] = strings.Join(had, "\n")
	}
	for _, f := range in.Overrides {
		sha := layerField(f.Text, "base_sha")
		if !layerSha.MatchString(sha) {
			continue
		}
		if _, ours := r.git("base_sha "+sha+" of "+f.Path, []int{1}, "rev-parse", "-q", "--verify", sha+"^{commit}"); ours {
			subject, _ := r.git("base_sha "+sha+" of "+f.Path, nil, "log", "-1", "--no-color", "--format=%s", sha)
			in.Commits[sha] = strings.TrimRight(subject, "\n")
		}
	}
}

// LayerEntries is the verb. What fails is in Findings, each under its code; what does not is printed as
// "WARN <code> path: text". Exit 0 nothing fails; 0 with SKIP empty where the skill is not installed, but 2 for a root the caller named; 1 a finding;
// 2 a file, git or the artifact grammar could not be read, after everything else was judged and printed. Values,
// each a count but the last: errors, warnings, unreadable, entries, behind, undeclared; unclaimed, the codes
// reported here that the project's own contract does not have, one a line.
func LayerEntries(w base.World, args []string) base.Result {
	refuse := func(format string, a ...any) base.Result {
		return base.Refuse(w, "%s: %s", LayerVerb, checksLine(format, a...))
	}
	root, refs, given := w.Root, false, false
	for _, a := range args {
		switch {
		case a == "--check-refs":
			refs = true
		case a == "" || strings.HasPrefix(a, "-") || given:
			return base.Usage(w, LayerVerb)
		default:
			given = true
			var err error
			if root, err = base.PhysicalPath(w.FS, w.Cwd, a); err != nil {
				return refuse("%s does not resolve: %v", a, err)
			}
		}
	}
	if st, err := w.FS.Stat(root); err != nil || !st.IsDir {
		return refuse("%s is not a directory", root)
	}
	st, err := w.FS.Stat(root + "/" + layerSkill)
	if err != nil && !base.NothingThere(err) {
		return refuse("%s cannot be read: %v", root+"/"+layerSkill, err)
	}
	if given && (err != nil || !st.IsDir) {
		return refuse("%s has no %s", root, layerSkill)
	}
	if err != nil || !st.IsDir {
		fmt.Fprintf(w.Stdout, "%s: EXAMINED NOTHING: there is no %s here; this is not a pass\n", LayerVerb, layerSkill)
		return base.Result{Status: "SKIP", Reason: "empty"}
	}

	r := &layerReader{w: w, root: root, failed: map[string]bool{}}
	in := layerInput{Refs: refs, Targets: map[string]layerMaybe{}, Hooks: map[string]string{}, Exists: map[string]bool{},
		Tracked: map[string]bool{}, History: map[string]string{}, Commits: map[string]string{}}
	in.Contract = r.file(layerSkill + "/layer-contract.yaml")
	in.Manifest = r.file(layerSkill + "/core-manifest.md")
	in.OldRows = r.file(layerSkill + "/extensions/README.md")
	if in.Contract.There {
		if in.Clauses, err = LayerClauses(in.Contract.Text); err == nil {
			in.Top, err = LayerTopLevel(in.Contract.Text)
		}
		if err != nil {
			r.lost(in.Contract.Path, err)
			in.Contract = layerMaybe{Path: in.Contract.Path, Lost: true}
		}
	}
	if p := in.Top["consumer_crosswalk_file"]; p != "" {
		in.Crosswalk = r.file(p)
	}
	if p := in.Top["consumer_machinery_file"]; p != "" {
		in.Machinery = r.file(p)
	}
	in.Overrides = r.tree(layerSkill+"/overrides", true)
	in.Extensions = r.tree(layerSkill+"/extensions", true)
	if f := r.file(layerSkill + "/SKILL.md"); f.There {
		in.Core = []layerDoc{{f.Path, f.Text}}
	}
	in.Core = append(in.Core, r.tree(layerSkill+"/steps", false)...)
	in.Roles = r.tree(".claude/team-roles", false)
	r.hooks(&in)

	target := func(name string) {
		if _, done := in.Targets[name]; !done && name != "" {
			at := layerSkill + "/" + name
			if strings.HasPrefix(name, "team-roles/") {
				at = ".claude/" + name
			}
			in.Targets[name] = r.file(at)
		}
	}
	for _, f := range in.Overrides {
		for _, p := range LayerShadowParts(layerField(f.Text, "shadows")) {
			if p.fileNamed() {
				target(p.File)
			}
		}
	}
	for _, f := range in.Extensions {
		target(layerFirst(layerField(f.Text, "hooks")))
	}
	for _, f := range slices.Concat(in.Overrides, in.Extensions) {
		for _, p := range layerScripts(f.Text) {
			in.Exists[p] = r.exists(p)
		}
	}
	for _, p := range layerInventory(in.Machinery.Text) {
		in.Exists[p] = r.exists(p)
	}
	r.history(&in)
	if in.Roots, err = base.ArtifactScanRoots(w, root, ""); err != nil {
		r.lost("the artifact grammar", err)
	}
	judged := w
	judged.Root, judged.Layout = root, base.Installed
	if s, err := record.SprintLoadSchema(judged); err != nil {
		r.lost("the declared stories directory", err)
	} else {
		in.Stories, in.Slot = s.StoriesDirT, s.SprintSlot
	}

	in.Unread = len(r.unread) > 0
	a := layerDecide(in)
	for _, x := range a.Warns {
		at := base.ShownName(x.Path)
		if x.Line > 0 {
			at = fmt.Sprintf("%s:%d", at, x.Line)
		}
		fmt.Fprintf(w.Stdout, "WARN %s %s: %s\n", x.Code, at, x.Text)
	}
	for _, n := range a.Notes {
		fmt.Fprintln(w.Stdout, n)
	}
	if len(a.Unclaimed) > 0 {
		fmt.Fprintf(w.Stdout, "The project's own contract has no clause for %s: it is older than this program. The next pull brings it.\n", strings.Join(a.Unclaimed, ", "))
	}
	fmt.Fprintf(w.Stdout, "%s: %d overrides and %d extensions, %d errors, %d warnings, %d not read\n",
		LayerVerb, len(in.Overrides), len(in.Extensions), len(a.Errors), len(a.Warns), len(r.unread))
	res := base.Result{}
	if len(a.Errors) > 0 {
		res.Exit = 1
	}
	if len(r.unread) > 0 {
		res = base.Refuse(w, "%s: these could not be read, so there is no verdict on them or on what rests on them:\n  %s", LayerVerb, strings.Join(r.unread, "\n  "))
	}
	res.Findings = a.Errors
	res.Values = map[string]string{
		"errors": layerCount(len(a.Errors)), "warnings": layerCount(len(a.Warns)), "unreadable": layerCount(len(r.unread)),
		"entries": layerCount(a.Entries), "behind": layerCount(a.Behind), "undeclared": layerCount(a.Undeclared),
		"unclaimed": strings.Join(a.Unclaimed, "\n"),
	}
	return res
}

// hooks reads the text of every hook of ours, by file name.
func (r *layerReader) hooks(in *layerInput) {
	const dir = ".claude/hooks"
	names, err := r.w.FS.ReadDir(r.root + "/" + dir)
	if err != nil && !base.NothingThere(err) {
		r.lost(dir, err)
	}
	for _, n := range names {
		if layerHookName.FindString(n) == n && n != "" {
			in.Hooks[n] = r.file(dir + "/" + n).Text
		}
	}
}
