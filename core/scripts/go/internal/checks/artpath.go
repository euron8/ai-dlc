package checks

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// ArtpathVerb holds a project's tracked artifact names to the declared path grammar.
const ArtpathVerb = "check artifact-paths"

// artpathShown is how many names of one class are printed without --report.
const artpathShown = 30

func init() {
	base.Register(base.Verb{
		Name:  ArtpathVerb,
		Usage: "[--root <dir>] [--grammar <file>] [--report]",
		Run:   ArtifactPaths,
	})
}

// ArtifactPaths is the verb. Exit 0 no sprint number out of its place; 0 with SKIP empty when nothing is
// tracked under a scan root; 1 such a path, one finding each; 2 the grammar, the scan roots, the areas or the
// tracked files could not be read, or a sprint token could not. --report prints every name and the counts by
// directory, and changes no answer.
func ArtifactPaths(w base.World, args []string) base.Result {
	refuse := func(format string, a ...any) base.Result {
		return base.Refuse(w, "%s: %s", ArtpathVerb, checksLine(format, a...))
	}
	a, ok := artpathParse(args)
	if !ok {
		return base.Usage(w, ArtpathVerb)
	}
	root := w.Root
	if a.Root != "" {
		var err error
		if root, err = base.PhysicalPath(w.FS, w.Cwd, a.Root); err != nil {
			return refuse("--root %s does not resolve: %v", a.Root, err)
		}
	}
	if st, err := w.FS.Stat(root); err != nil || !st.IsDir {
		return refuse("%s is not a directory", root)
	}
	if inside, err := artpathGit(w, root, "rev-parse", "--is-inside-work-tree"); err != nil || inside != "true\n" {
		return refuse("%s is not in a git work tree, and only tracked files are judged", root)
	}
	if _, err := base.OwnGitDir(w, root); err != nil {
		return refuse("%v", err)
	}

	grammar, err := base.ArtifactGrammarFile(w, root, a.Grammar)
	if err != nil {
		return refuse("the path grammar: %v", err)
	}
	lines, err := base.ArtifactScanRoots(w, root, a.Grammar)
	if err != nil {
		return refuse("the scan roots: %v", err)
	}
	in := ArtpathInput{ScanRoots: artpathRoots(lines)}
	if len(in.ScanRoots) == 0 {
		return refuse("the grammar %s names no scan root", grammar)
	}
	if in.Areas, err = base.ArtifactAreas(w, root, a.Grammar); err != nil {
		return refuse("the areas: %v", err)
	}
	if in.NotSprintIDs, err = base.ArtifactNotSprintIDs(w, root); err != nil {
		return refuse("the declared ids that are no sprint: %v", err)
	}
	unreadLines, err := base.ArtifactConsumerSyntax(w, root, a.Grammar)
	if err != nil {
		return refuse("the project's own declarations: %v", err)
	}
	declared, err := base.ArtifactConsumerFile(w, root)
	if err != nil {
		return refuse("where the project declares its own: %v", err)
	}
	if len(in.Areas) == 0 {
		return refuse("the grammar %s names no area", grammar)
	}
	for _, area := range in.Areas { // the shell asks about the first, and which is first depends on the locale
		if wrong := artpathProbe(area); wrong != "" {
			return refuse("nothing can be judged with %s as an area: %s", area, wrong)
		}
	}

	tracked, err := artpathTracked(w, root, nil)
	if err != nil {
		return refuse("the tracked files: %v", err)
	}
	var unsafe []string
	// A root is asked for as its line has it and as the names on the line.
	asked := append(slices.Clone(lines), in.ScanRoots...)
	slices.Sort(asked)
	for _, r := range slices.Compact(asked) {
		under, err := artpathTracked(w, root, []string{r})
		if err != nil {
			return refuse("the tracked files under %s: %v", r, err)
		}
		for _, p := range under {
			if strings.ContainsAny(p, "\t\n") {
				unsafe = append(unsafe, strconv.Quote(p))
			} else {
				in.Paths = append(in.Paths, p)
			}
		}
	}
	slices.Sort(in.Paths)
	in.Paths = slices.Compact(in.Paths)
	slices.Sort(unsafe)
	unsafe = slices.Compact(unsafe)

	examined := len(in.Paths) + len(unsafe)
	of := map[string][]ArtpathRow{}
	rows := ArtpathClassify(in)
	for _, r := range rows {
		of[r.Class] = append(of[r.Class], r)
	}
	count := func(n int) string { return strconv.Itoa(n) }
	values := map[string]string{
		"examined":        count(examined),
		"blocking":        count(len(of[ArtpathNonconforming])),
		"ambiguous":       count(len(of[ArtpathAmbiguous])),
		"no_area":         count(len(of[ArtpathNoArea])),
		"story_no_sprint": count(len(of[ArtpathStoryNoSprint])),
		"unsafe":          count(len(unsafe)),
	}

	say := func(format string, a ...any) { fmt.Fprintln(w.Stdout, checksLine(format, a...)) }
	say("%s: root %s, grammar %s, scan roots %s, %d areas, %d tracked files, %d of them under the scan roots",
		ArtpathVerb, root, grammar, strings.Join(in.ScanRoots, " "), len(in.Areas), len(tracked), examined)
	if examined == 0 {
		say("EXAMINED NOTHING: no tracked file is under a scan root, so no path was judged; this is not a pass")
		return base.Result{Status: "SKIP", Reason: "empty", Values: values}
	}
	if bad := of[ArtpathSelfCheck]; len(bad) > 0 {
		for _, r := range bad {
			fmt.Fprintln(w.Stderr, checksLine("%s: %s", r.Path, r.Detail))
		}
		res := refuse("%d path(s) carry a sprint token whose number cannot be read, so whether they name one sprint is unknown", len(bad))
		res.Values = values
		return res
	}
	for _, l := range unreadLines {
		say("NOT READ in %s: %s", declared, l)
	}
	list := func(class, remedy string, names []string) {
		if len(names) == 0 {
			return
		}
		say("%s %d: %s", class, len(names), remedy)
		for i, n := range names {
			if i == artpathShown && !a.Report {
				say("  and %d more; --report prints them all", len(names)-i)
				break
			}
			say("  %s", n)
		}
	}
	named := func(class string) (out []string) {
		for _, r := range of[class] {
			out = append(out, r.Path+" ("+r.Detail+")")
		}
		return out
	}
	list(ArtpathAmbiguous, "not refused; rename the file to name one sprint, or declare an id that is no sprint under `not-sprint-ids:` in "+declared, named(ArtpathAmbiguous))
	list(ArtpathNoArea, "not refused; declare the area in "+declared+", or move the directory under one", named(ArtpathNoArea))
	list(ArtpathStoryNoSprint, "not refused by its name; the migration also reads a `**Sprint:** <N>` line in the file: add one, or rename it story-<sprint>-<index>-<slug>.md", named(ArtpathStoryNoSprint))
	list("UNSAFE-NAME", "not judged; the name holds a tab or a newline: rename it without", unsafe)
	if a.Report {
		for _, l := range artpathCensus(rows) {
			say("%s", l)
		}
	}
	say("%s: %d conforming, %s blocking, %s ambiguous, %s with no area, %s stories with no sprint, %s unsafe names", ArtpathVerb,
		len(of[ArtpathConforming]), values["blocking"], values["ambiguous"], values["no_area"], values["story_no_sprint"], values["unsafe"])

	res := base.Result{Values: values}
	for _, r := range of[ArtpathNonconforming] {
		res.Findings = append(res.Findings, base.Finding{Rule: "artifact-path", Path: r.Path, Text: r.Detail})
	}
	if len(res.Findings) > 0 {
		say("The `s<N>/` directory is the only place for a sprint number. The artifact-path migration moves the paths refused here, and names any it cannot move with the reason: run `%s` to print the plan, read the plan, then run `%s` to apply it.", base.Command(record.SyncArtifactPathsName), base.Command(record.SyncArtifactPathsName, "--apply"))
		res.Exit = 1
	}
	return res
}

// artpathCensus counts what does not conform by class and directory, most first.
func artpathCensus(rows []ArtpathRow) []string {
	n := map[string]int{}
	var keys []string
	for _, r := range rows {
		if r.Class == ArtpathConforming {
			continue
		}
		dir := "."
		if at := strings.LastIndex(r.Path, "/"); at >= 0 {
			dir = r.Path[:at]
		}
		key := r.Class + " " + dir
		if n[key]++; n[key] == 1 {
			keys = append(keys, key)
		}
	}
	slices.SortFunc(keys, func(a, b string) int {
		if n[a] != n[b] {
			return n[b] - n[a]
		}
		return strings.Compare(a, b)
	})
	var out []string
	for _, k := range keys {
		out = append(out, fmt.Sprintf("REPORT %6d %s", n[k], k))
	}
	return out
}

// artpathTracked is every tracked path under dir, or those the pathspecs name, from dir and as their bytes.
func artpathTracked(w base.World, dir string, specs []string) ([]string, error) {
	out, err := artpathGit(w, dir, append([]string{"ls-files", "-z", "--"}, specs...)...)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

// artpathGit runs git in a directory, whatever repository the caller's environment points at.
func artpathGit(w base.World, dir string, args ...string) (string, error) {
	out := artpathGitOut(w, dir, args...)
	if out.Err != nil {
		return "", fmt.Errorf("git %s: %v", args[0], out.Err)
	}
	if out.Exit != 0 {
		return "", fmt.Errorf("git %s: exit %d: %s", args[0], out.Exit, strings.TrimRight(string(out.Stderr), "\n"))
	}
	return string(out.Stdout), nil
}

// artpathGitOut is git's own answer about a tree, whatever repository the caller's environment names.
func artpathGitOut(w base.World, dir string, args ...string) base.Out {
	return w.Run(base.Cmd{
		Dir:   dir,
		Argv:  append([]string{"git"}, args...),
		Unset: base.GitVars(),
	})
}
