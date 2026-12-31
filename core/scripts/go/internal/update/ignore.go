package update

import (
	"fmt"
	"path/filepath"
	"strings"

	"ai-dlc/internal/base"
)

// IgnoreCheckVerb asks whether git ignores a file the install writes for the project to keep.
const IgnoreCheckVerb = "ignore check"

func init() { base.Register(base.Verb{Name: IgnoreCheckVerb, Run: IgnoreCheck}) }

// The words of the verb's `outcome` value.
const (
	ignoreClear     = "clear"
	ignoreUnchecked = "unchecked"
	ignoreSkipped   = "skipped" // the project is in no git work tree
)

// IgnoreCheck is the verb. It writes nothing. A hidden file is a warning and exit 0. A file that could not be
// checked is exit 2 and one whole line `unchecked=<path>`: with that line the caller knows that the list was read
// and every other file judged. Any other exit 2 prints no such line, and nothing on Stdout. The values: outcome,
// and hidden and unchecked, the paths one to a line.
func IgnoreCheck(w base.World, args []string) base.Result {
	if len(args) > 0 {
		return base.Usage(w, IgnoreCheckVerb)
	}
	stop := func(err error) base.Result {
		return base.Refuse(w, "%s: %v", IgnoreCheckVerb, err)
	}
	in, err := ignoreWorkTree(w)
	if err != nil {
		return stop(err)
	}
	if !in {
		fmt.Fprintf(w.Stdout, "%s: SKIPPED: %s is not in a git work tree\n", IgnoreCheckVerb, base.ShownName(w.Root))
		return base.Result{Values: map[string]string{"outcome": ignoreSkipped}}
	}
	if _, err := applyProj(w, Proj{}); err != nil {
		return stop(err)
	}
	contract, _ := base.MapToInstalled("core/skills/ai-dlc/layer-contract.yaml")
	text, err := w.FS.ReadFile(filepath.Join(w.Root, contract))
	if err != nil {
		return stop(fmt.Errorf("%s, which names the files to check, cannot be read: %w", contract, err))
	}
	paths, err := ignorePopulation(text)
	if err != nil {
		return stop(fmt.Errorf("%s: %w", contract, err))
	}
	there := 0
	var hidden, unchecked, lines []string // printed once every path is through
	for _, rel := range paths {
		_, err := w.FS.Lstat(filepath.Join(w.Root, rel))
		if base.NothingThere(err) {
			continue
		}
		there++
		state, rule := ignoreUnchecked, "it cannot be looked at"
		if err == nil {
			if state, rule, err = ignoreState(w, rel); err != nil {
				return stop(err)
			}
		}
		switch state {
		case ignoreSeen, ignoreExact:
		case ignoreHidden:
			hidden = append(hidden, rel)
			lines = append(lines, "WARNING hidden "+base.ShownName(rel)+": "+ignoreRemedy(rel, rule))
		default:
			unchecked = append(unchecked, rel)
			lines = append(lines, "WARNING unchecked "+base.ShownName(rel)+": "+rule, "unchecked="+base.ShownName(rel))
		}
	}
	tree, err := ignoreGoTree(w)
	if err != nil {
		return stop(err)
	}
	if len(tree) > 0 {
		hidden = append(hidden, applyGoTreeRel)
		lines = append(lines, "WARNING hidden "+applyGoTreeRel+": "+ignoreTreeRemedy(tree))
	}
	if len(hidden) > 0 {
		lines = append(lines, "Run the git commands above from "+base.ShownName(w.Root)+".")
	}
	lines = append(lines, fmt.Sprintf("%s: %d of %d files are there; %d hidden, %d not checked", IgnoreCheckVerb, there, len(paths), len(hidden), len(unchecked)))
	fmt.Fprintln(w.Stdout, strings.Join(lines, "\n"))
	r := base.Result{Values: map[string]string{"outcome": ignoreClear,
		"hidden": strings.Join(hidden, "\n"), "unchecked": strings.Join(unchecked, "\n")}}
	if len(hidden) > 0 {
		r.Values["outcome"] = ignoreHidden
	}
	if len(unchecked) > 0 {
		r.Values["outcome"], r.Exit = ignoreUnchecked, 2
	}
	return r
}

// ignoreGoTree is the files of the installed Go tree that git ignores and does not track, less those that the ignore file which ships
// in the tree leaves out. Where nothing stands there, there are none.
func ignoreGoTree(w base.World) ([]string, error) {
	list := func(rules string) (string, error) {
		o := applyGit(w, "--literal-pathspecs", "ls-files", "-o", "-i", rules, "-z", "--", applyGoTreeRel)
		if o.Err != nil {
			return "", fmt.Errorf("git did not run to list what it ignores: %w", o.Err)
		}
		if o.Exit != 0 {
			return "", fmt.Errorf("git exited %d on listing what it ignores, so whether it ignores a file of %s cannot be told%s", o.Exit, applyGoTreeRel, distSaid(o))
		}
		return string(o.Stdout), nil
	}
	listed, err := list("--exclude-standard")
	if err != nil || listed == "" {
		return nil, err
	}
	but, err := list("--exclude-from=" + filepath.Join(w.Root, applyGoTreeRel, ".gitignore")) // git reads a relative name from the repository's top
	if err != nil {
		return nil, err
	}
	return ignoreTreeFiles(listed, but), nil
}

// ignoreState asks git about one path below the project's root, which must be in a work tree. rule is the
// pattern that decided, with its file and line, for a path that is ignored, and the cause for one that is
// ignoreUnchecked. An error means that git did not run at all.
func ignoreState(w base.World, rel string) (state, rule string, err error) {
	if strings.ContainsAny(rel, `*?[\`) {
		return ignoreUnchecked, "git check-ignore reads its name as a pattern", nil
	}
	// check-ignore takes no --literal-pathspecs; "./" keeps a leading ":" from being read as one of git's own signs.
	at := "./" + rel
	// The quiet form decides: the other one also answers 0 for a pattern that takes a path back in.
	q := applyGit(w, "check-ignore", "-q", "--", at)
	switch {
	case q.Err != nil:
		return ignoreUnchecked, "", fmt.Errorf("git check-ignore did not run: %w", shownErr(q.Err))
	case q.Exit == 1:
		return ignoreSeen, "", nil
	case q.Exit != 0:
		return ignoreUnchecked, fmt.Sprintf("git check-ignore exited %d", q.Exit), nil
	}
	v := applyGit(w, "check-ignore", "-v", "--", at)
	if v.Err != nil {
		return ignoreUnchecked, "", fmt.Errorf("git check-ignore did not run: %w", shownErr(v.Err))
	}
	rule, exact, ok := ignoreRule(string(v.Stdout), rel)
	switch {
	case v.Exit != 0 || !ok:
		return ignoreUnchecked, fmt.Sprintf("git ignores it and did not name the pattern (exit %d)", v.Exit), nil
	case exact:
		return ignoreExact, rule, nil
	}
	return ignoreHidden, rule, nil
}

// ignoreWorkTree says whether the project stands in a git work tree. When git fails, the project is in none only
// if no directory from its root upward holds a `.git`; otherwise git's failure is the answer, and an error.
func ignoreWorkTree(w base.World) (bool, error) {
	o := applyGit(w, "rev-parse", "--is-inside-work-tree")
	if o.Err != nil {
		return false, fmt.Errorf("git did not run: %w", o.Err)
	}
	if o.Exit == 0 {
		switch string(o.Stdout) {
		case "true\n":
			return true, nil
		case "false\n":
			return false, nil
		}
		return false, fmt.Errorf("git rev-parse answered neither true nor false: %q", o.Stdout)
	}
	for dir := w.Root; ; dir = filepath.Dir(dir) {
		at := filepath.Join(dir, ".git")
		if _, err := w.FS.Lstat(at); err == nil {
			return false, fmt.Errorf("git rev-parse exited %d though %s is there, so whether anything is ignored cannot be told: %s",
				o.Exit, base.ShownName(at), base.ShownName(base.TrimSpaceC(string(o.Stderr))))
		} else if !base.NothingThere(err) {
			return false, fmt.Errorf("git rev-parse exited %d and %s cannot be looked for: %w", o.Exit, base.ShownName(at), err)
		}
		if dir == filepath.Dir(dir) {
			return false, nil
		}
	}
}
