package checks

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

// RulefileVerb audits the text of the rules: what a session reads and follows.
const RulefileVerb = "check rule-files"

func init() {
	base.Register(base.Verb{Name: RulefileVerb, Usage: "[--fail-on any|deterministic|local|local-deterministic]", Run: RuleFiles})
}

// rulefileDirs is where a layout keeps the audited text.
type rulefileDirs struct{ skill, roles, schemas, skills, patterns string }

func rulefileWhere(l base.Layout) rulefileDirs {
	if l == base.Distribution {
		return rulefileDirs{"core/skills/ai-dlc", "core/team-roles", "core/schemas", "core/skills", "patterns"}
	}
	return rulefileDirs{".claude/skills/ai-dlc", ".claude/team-roles", ".claude/schemas", ".claude/skills", "docs/ai-dlc-patterns"}
}

// RulefileCorpus is every file the audit reads, from the root, in the order it reads them. None is no error.
func RulefileCorpus(w base.World) ([]string, error) {
	d := rulefileWhere(w.Layout)
	var out []string
	var failed error
	file := func(paths ...string) {
		for _, p := range paths {
			st, err := w.FS.Stat(w.Root + "/" + p)
			if err == nil && st.IsRegular && !slices.Contains(out, p) {
				out = append(out, p)
			} else if err != nil && !base.NothingThere(err) {
				failed = errors.Join(failed, err)
			}
		}
	}
	tree := func(dirs ...string) {
		for _, dir := range dirs {
			paths, err := rulefileTree(w, dir)
			failed = errors.Join(failed, err)
			slices.Sort(paths)
			file(paths...)
		}
	}
	file("CLAUDE.md", "docs/"+"coding-conventions.md")
	tree(".claude/rules", "core/rules")
	for _, n := range []string{"SKILL.md", "escalations.md", "rule-authoring.md", "artifact-path-grammar.md", "core-manifest.md", "postcompact-digest.md"} {
		file(d.skill + "/" + n)
	}
	tree(d.skill+"/steps", d.skill+"/rule-bodies", d.skill+"/templates", d.roles, d.skill+"/extensions", d.skill+"/overrides")
	file(d.skills + "/ai-dlc-setup/SKILL.md")
	tree(d.skills+"/ai-dlc-update", d.skills+"/ai-dlc-update/reconcile", d.patterns) // reconcile by name: it may be a link
	if w.Layout == base.Distribution {
		file("templates/CLAUDE.md.template", "templates/coding-conventions.md.template")
	}
	return out, failed
}

// rulefileTree is every .md name below a directory, linked files with it and linked directories not entered. A
// directory that is not there has none.
func rulefileTree(w base.World, dir string) ([]string, error) {
	names, err := w.FS.ReadDir(w.Root + "/" + dir)
	if base.NothingThere(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, n := range names {
		st, err := w.FS.Lstat(w.Root + "/" + dir + "/" + n)
		if err != nil {
			return nil, err
		}
		if st.IsDir {
			below, err := rulefileTree(w, dir+"/"+n)
			if err != nil {
				return nil, err
			}
			out = append(out, below...)
		} else if strings.HasSuffix(n, ".md") {
			out = append(out, dir+"/"+n)
		}
	}
	return out, nil
}

// RuleFiles is the verb. It prints every finding of every scan as "[owner] path:line LABEL text" and a verdict
// line for each scan; its Findings are those the threshold --fail-on (any, when not given) answers for. Exit 0
// none of them; 1 at least one, or a tree with no rule file; 2 a file, or what is core, could not be read. Values,
// each a count: tier1, all, local, gating.
func RuleFiles(w base.World, args []string) base.Result {
	refuse := func(format string, a ...any) base.Result {
		return base.Refuse(w, "%s: %s", RulefileVerb, fmt.Sprintf(format, a...))
	}
	gates := rulefileThresholds["any"]
	for i := 0; i < len(args); i++ {
		v, ok := strings.CutPrefix(args[i], "--fail-on=")
		if args[i] == "--fail-on" && i+1 < len(args) {
			i++
			v, ok = args[i], true
		}
		if gates = rulefileThresholds[v]; !ok || gates == nil {
			return base.Usage(w, RulefileVerb)
		}
	}
	corpus, err := RulefileCorpus(w)
	if err != nil {
		return refuse("the rule files cannot be listed: %v", err)
	}
	if len(corpus) == 0 {
		return base.Result{Exit: 1, Findings: []base.Finding{{Rule: "rule-files-none", Path: w.Root, Text: "holds no rule file, so every scan would pass on nothing"}}}
	}
	read := func(paths []string) (out []rulefileFile) {
		for _, p := range paths {
			data, e := w.FS.ReadFile(w.Root + "/" + p)
			if e == nil && !utf8.Valid(data) {
				e = checksErrorf("%s is not UTF-8 text", p)
			}
			err = errors.Join(err, e)
			out = append(out, rulefileParse(p, data))
		}
		return out
	}
	files := read(corpus)
	classes := append(rulefileOrigins(files), rulefileGrants(files))
	if w.Layout == base.Distribution {
		roles, skills, e := rulefileOwn(w)
		if err = errors.Join(err, e); len(roles) == 0 || len(skills) == 0 {
			return refuse("no role or skill text to scan for a named model or a skill argument")
		}
		classes = append(classes, rulefileModels(read(roles)), rulefileArgs(read(skills)))
	} else {
		const why = "text of the core, which only its own repository can change and scans"
		classes = append(classes, rulefileClass{Label: "ROLE_MODEL_NAMING", Tier: 1, None: why}, rulefileClass{Label: "SKILL_ARG_SUBSTITUTION", Tier: 1, None: why})
	}
	classes = append(classes, rulefileShapes(files)...)
	classes = append(classes, rulefileClass{Label: "COMPLEXITY_ACCRETION", Tier: 2, None: "DID-NOT-RUN: it needs the catch history of each gate, which no scan of the text holds"})
	dangling, e := rulefileDangling(w, files)
	dormant, e2 := rulefileDormant(w)
	if err = errors.Join(err, e, e2); err != nil {
		return refuse("cannot be read, so nothing is judged: %v", err)
	}
	classes = append(classes, dangling, dormant)

	var globs []string
	if slices.ContainsFunc(classes, func(c rulefileClass) bool { return len(c.Hits) > 0 }) {
		if globs, _, err = base.CoreGlobs(w); err != nil {
			return refuse("there are findings and what is core cannot be told, so nor can whose they are: %v", err)
		}
	}
	res := base.Result{Values: map[string]string{}}
	count := map[string]int{"tier1": 0, "all": 0, "local": 0, "gating": 0}
	fmt.Fprintf(w.Stdout, "%s: %d files\n", RulefileVerb, len(corpus))
	for _, c := range classes {
		core := 0
		for _, h := range c.Hits {
			ours := rulefileCore(globs, h.Path)
			owner := "local"
			if ours {
				owner = "core"
				core++
			} else {
				count["local"]++
			}
			count["all"]++
			if c.Tier == 1 {
				count["tier1"]++
			}
			fmt.Fprintf(w.Stdout, "[%s] %s:%d %s %s\n", owner, base.ShownName(h.Path), h.Line, c.Label, checksLine("%s", h.Text))
			if gates(c.Tier, ours) {
				count["gating"]++
				res.Findings = append(res.Findings, base.Finding{Rule: c.Label, Path: h.Path, Line: h.Line, Text: h.Text})
			}
		}
		switch {
		case c.None != "":
			fmt.Fprintf(w.Stdout, "%s: NOT JUDGED (%s)\n", c.Label, c.None)
		case len(c.Hits) == 0:
			fmt.Fprintf(w.Stdout, "%s: CLEAN (tier %d)\n", c.Label, c.Tier)
		default:
			fmt.Fprintf(w.Stdout, "%s: FLAGGED (tier %d; core %d, local %d)\n", c.Label, c.Tier, core, len(c.Hits)-core)
		}
	}
	for k, n := range count {
		res.Values[k] = strconv.Itoa(n)
	}
	if len(res.Findings) > 0 {
		res.Exit = 1
	}
	return res
}

// rulefileOwn is the text of this repository's own roles and skills: that which no model may be named in, and the
// skills' entry files.
func rulefileOwn(w base.World) (roles, skills []string, err error) {
	flat := func(dir string) []string {
		names, e := w.FS.ReadDir(w.Root + "/" + dir)
		if e != nil && !base.NothingThere(e) {
			err = errors.Join(err, e)
		}
		var out []string
		for _, n := range names {
			if strings.HasSuffix(n, ".md") && !strings.HasPrefix(n, ".") {
				out = append(out, dir+"/"+n)
			}
		}
		return out
	}
	const update = "core/skills/ai-dlc-update"
	below, e := rulefileTree(w, "core/skills/ai-dlc")
	err = errors.Join(err, e)
	slices.Sort(below)
	// template-sites.md quotes a model id that a program reads
	flows := slices.DeleteFunc(flat(update+"/reconcile"), func(p string) bool { return strings.HasSuffix(p, "/template-sites.md") })
	roles = slices.Concat(flat("core/team-roles"), flat("core/team-roles/appendix"), below, flat(update), flows)
	dirs, e := w.FS.ReadDir(w.Root + "/core/skills")
	err = errors.Join(err, e)
	for _, d := range dirs {
		if !strings.HasPrefix(d, ".") {
			skills = append(skills, "core/skills/"+d+"/SKILL.md")
		}
	}
	there := func(p string) bool {
		st, e := w.FS.Stat(w.Root + "/" + p)
		if e != nil && !base.NothingThere(e) {
			err = errors.Join(err, e)
		}
		return e == nil && st.IsRegular
	}
	gone := func(p string) bool { return !there(p) }
	return slices.DeleteFunc(roles, gone), slices.DeleteFunc(skills, gone), err
}

// rulefileDangling is tier 1: a pointer in the text of the skill, or of the update skill, to a file that is not there.
func rulefileDangling(w base.World, files []rulefileFile) (rulefileClass, error) {
	d := rulefileWhere(w.Layout)
	c := rulefileClass{Label: "DANGLING_POINTER", Tier: 1}
	update := d.skills + "/ai-dlc-update/"
	var skill, updating []rulefileFile
	for _, f := range files {
		if strings.HasPrefix(f.Path, d.skill+"/") {
			skill = append(skill, f)
		} else if strings.HasPrefix(f.Path, update) {
			updating = append(updating, f)
		}
	}
	for _, h := range slices.Concat(rulefilePointers(skill, rulefileLoaded), rulefilePointers(updating, rulefileUpdateLoaded)) {
		at := []string{d.skill + "/" + h.Text, h.Text}
		if strings.HasPrefix(h.Path, update) {
			at = append(at, update+h.Text)
		}
		if !rulefileLoaded.MatchString(h.Text) {
			at = []string{h.Text, update + h.Text, h.Path[:strings.LastIndexByte(h.Path, '/')+1] + h.Text}
		} else if rest, ok := strings.CutPrefix(h.Text, "team-roles/"); ok {
			at = []string{d.roles + "/" + rest}
		} else if rest, ok := strings.CutPrefix(h.Text, "schemas/"); ok {
			at = []string{d.schemas + "/" + rest, d.skill + "/" + h.Text}
		}
		found := false
		for _, p := range at {
			st, err := w.FS.Stat(w.Root + "/" + p)
			if err != nil && !base.NothingThere(err) {
				return c, err
			}
			found = found || err == nil && st.IsRegular
		}
		if !found {
			c.Hits = append(c.Hits, rulefileHit{h.Path, h.Line, "dangling skill-content pointer -> " + h.Text})
		}
	}
	return c, nil
}

var rulefilePaths = regexp.MustCompile(`^\s*paths(-ignore)?\s*:`)

// rulefileDormant is tier 2: a workflow that runs only for some paths and has not run on the main branch lately.
func rulefileDormant(w base.World) (rulefileClass, error) {
	const dir = ".github/workflows"
	c := rulefileClass{Label: "PATH_DORMANCY", Tier: 2}
	names, err := w.FS.ReadDir(w.Root + "/" + dir)
	if err != nil && !base.NothingThere(err) {
		return c, err
	}
	names = slices.DeleteFunc(names, func(n string) bool {
		return strings.HasPrefix(n, ".") || !strings.HasSuffix(n, ".yml") && !strings.HasSuffix(n, ".yaml")
	})
	if len(names) == 0 {
		c.None = "no workflow file"
		return c, nil
	}
	gh := rulefileOnPath(w, "gh")
	for _, n := range names {
		data, err := w.FS.ReadFile(w.Root + "/" + dir + "/" + n)
		if err != nil {
			return c, err
		}
		if !slices.ContainsFunc(rulefileParse(n, data).Lines, func(l rulefileLine) bool { return rulefilePaths.MatchString(l.Text) }) {
			continue
		}
		if !gh {
			c.None = "SKIPPED: gh is not on the PATH, so no path-filtered workflow was looked at"
			return c, nil
		}
		out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"gh", "run", "list", "--workflow", n, "--branch", "main", "--limit", "30"}, Timeout: time.Minute})
		switch {
		case out.Err != nil || out.Exit != 0:
			c.Hits = append(c.Hits, rulefileHit{dir + "/" + n, 0, "gh could not list its runs"})
		case !slices.ContainsFunc(rulefileParse(n, out.Stdout).Lines, func(l rulefileLine) bool {
			return strings.Trim(l.Text, rulefileBlank) != "" && !strings.Contains(l.Low, "skipped")
		}):
			c.Hits = append(c.Hits, rulefileHit{dir + "/" + n, 0, "no run on main that was not skipped, in the last 30"})
		}
	}
	return c, nil
}

// rulefileOnPath says whether the PATH has a file of this name, one nobody may run included; an empty part of the
// PATH is where the caller stands. A program that is there and does not start is a failure, not one the machine
// does not have.
func rulefileOnPath(w base.World, name string) bool {
	return slices.ContainsFunc(strings.Split(w.Env("PATH"), ":"), func(dir string) bool {
		if dir == "" {
			dir = w.Cwd
		}
		st, err := w.FS.Stat(dir + "/" + name)
		return err == nil && st.IsRegular
	})
}
