package checks

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
)

// CloseBmadInvocations checks that every /bmad-* name the rulebook invokes is a skill that is there, whose
// load targets are there, and that can do what the rulebook asks of it. A deprecated skill is reported on
// Stdout and is no finding. With nothing to resolve, or nothing to resolve against, it answers exit 2.
func CloseBmadInvocations(w base.World, args []string) base.Result {
	skills, rules, ok := closeBmadFlags(args)
	if !ok {
		return base.Usage(w, CloseBmadInvocationsVerb)
	}
	rules, skills = closeAbs(w, rules), closeAbs(w, skills)
	look := &closeLook{w: w}
	if rules == "" {
		for _, l := range []base.Layout{base.Installed, base.Distribution} {
			if p, ok := base.InLayout(l, "core/skills/ai-dlc"); ok && look.isDir(w.Root+"/"+p) {
				rules = w.Root + "/" + p
				break
			}
		}
	}
	isDir := rules != "" && look.isDir(rules)
	if look.err != nil {
		return base.Refuse(w, "%s: the rulebook cannot be looked at: %v", CloseBmadInvocationsVerb, look.err)
	}
	if !isDir {
		return base.Refuse(w, "%s: DISARMED: no rulebook to scan for /bmad-* invocations under %s. Pass --rules-root.", CloseBmadInvocationsVerb, base.ShownName(w.Root))
	}
	if in, err := w.FS.Lstat(rules); err != nil || in.IsLink {
		return base.Refuse(w, "%s: DISARMED: the rulebook root %s is a link, and only a directory itself is scanned. Pass --rules-root the directory it leads to.", CloseBmadInvocationsVerb, base.ShownName(rules))
	}
	var project string // where {project-root} leads
	if skills == "" {
		// This one directory by name, never a search: a project can carry a second, stale skills tree.
		skills, project = w.Root+"/.claude/skills", w.Root
	}
	if !look.isDir(skills) {
		if look.err != nil {
			return base.Refuse(w, "%s: the skills directory cannot be looked at: %v", CloseBmadInvocationsVerb, look.err)
		}
		return base.Refuse(w, "%s: DISARMED: no skills directory at %s to resolve names against. Pass --skills-root.", CloseBmadInvocationsVerb, base.ShownName(skills))
	}

	if project == "" {
		// Two up from the skills directory. Through a link the two readings of ".." part, and neither is taken.
		up := skills + "/../.."
		text := closeBmadUp(up)
		bySystem, asked, err := base.PhysicalPathAsked(w.FS, w.Cwd, up)
		if err != nil {
			return base.Refuse(w, "%s: the project of %s cannot be told: %v", CloseBmadInvocationsVerb, base.ShownName(skills), err)
		}
		if _, byText, err := base.PhysicalPathAsked(w.FS, w.Cwd, text); err != nil || byText != asked {
			return base.Refuse(w, "%s: the project of %s is %s as the system resolves it and %s as it is written. Pass --skills-root with no link in it.", CloseBmadInvocationsVerb, base.ShownName(skills), base.ShownName(asked), base.ShownName(text))
		}
		project = bySystem
	}

	files, err := closeBmadFiles(w, rules, true)
	if err != nil {
		return base.Refuse(w, "%s: the rulebook at %s cannot be walked: %v", CloseBmadInvocationsVerb, base.ShownName(rules), err)
	}
	own, err := closeBmadFiles(w, rules, false)
	if err != nil {
		return base.Refuse(w, "%s: the rulebook at %s cannot be walked: %v", CloseBmadInvocationsVerb, base.ShownName(rules), err)
	}
	// A call in a text file of the rulebook's own; what only a link or a binary file holds is judged, and is no
	// rulebook. Asked of the files without the links: a link may have led to a directory before its own name did.
	examined := false
	for _, f := range own {
		data, err := w.FS.ReadFile(f)
		if err != nil {
			return base.Refuse(w, "%s: a file of the rulebook cannot be read: %v", CloseBmadInvocationsVerb, err)
		}
		if !closeBmadNUL(data) && len(closeBmadCalls(f, string(data))) > 0 {
			examined = true
			break
		}
	}
	var calls []closeBmadCall
	for _, f := range files {
		data, err := w.FS.ReadFile(f)
		if err != nil {
			return base.Refuse(w, "%s: a file of the rulebook cannot be read: %v", CloseBmadInvocationsVerb, err)
		}
		calls = append(calls, closeBmadCalls(closeBmadShow(w.Root, f), string(data))...)
	}
	names := closeBmadFirst(calls)
	if !examined {
		return base.Refuse(w, "%s: DISARMED: EXAMINED NOTHING: no /bmad-* call site under %s. Either the rulebook stopped invoking BMAD or this looked in the wrong place.", CloseBmadInvocationsVerb, base.ShownName(rules))
	}

	var res base.Result
	selfContained, deprecated := 0, 0
	for _, c := range names {
		dir := skills + "/" + c.Name
		s := closeBmadSkill{Dir: closeBmadShow(w.Root, dir), Exists: look.isDir(dir) && look.isFile(dir+"/SKILL.md")}
		if s.Exists {
			data, err := w.FS.ReadFile(dir + "/SKILL.md")
			if err != nil {
				return base.Refuse(w, "%s: a skill's file cannot be read: %v", CloseBmadInvocationsVerb, err)
			}
			targets := closeBmadTargets(string(data))
			if len(targets) == 0 {
				selfContained++
			}
			for _, t := range targets {
				if !look.isFile(project+"/"+t.Path) && (t.FromRoot || !look.isFile(dir+"/"+t.Path)) {
					s.Missing = append(s.Missing, t)
				}
			}
			s.Gate = look.isFile(dir + "/" + closeBmadGateFile)
			if c.Name == closeBmadReview && look.isFile(dir+"/"+closeBmadLensFile) {
				toml, err := w.FS.ReadFile(dir + "/" + closeBmadLensFile)
				if err != nil {
					return base.Refuse(w, "%s: a skill's file cannot be read: %v", CloseBmadInvocationsVerb, err)
				}
				s.Lens = closeBmadPlain(toml) && closeBmadHasLens(string(toml))
			}
			if note, yes := closeBmadDeprecated(string(data)); yes {
				deprecated++
				fmt.Fprintf(w.Stdout, "  note  '/%s' resolves but is DEPRECATED upstream: a scheduled removal, a dangling name on some future release. %s\n", c.Name, base.ShownName(note))
			}
		}
		if look.err != nil {
			return base.Refuse(w, "%s: the skill '/%s' cannot be looked at: %v", CloseBmadInvocationsVerb, c.Name, look.err)
		}
		res.Findings = append(res.Findings, closeBmadJudge(c, s)...)
	}
	if len(res.Findings) > 0 {
		res.Exit = 1
		return res
	}
	fmt.Fprintf(w.Stdout, "%s: PASS (%d invoked name(s), %d self-contained, %d deprecated)\n", CloseBmadInvocationsVerb, len(names), selfContained, deprecated)
	return res
}

// closeBmadFiles is every regular file under a directory, in name order. With links, a link is taken as what
// it leads to, each directory once, and one that leads nowhere is no file; without, no link is followed, the
// directory itself included. Anything that cannot be looked at is an error, never a file left out; so is a
// name with a line end in it, which no line of a report can hold.
func closeBmadFiles(w base.World, dir string, links bool) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	var walk func(p string) error
	walk = func(p string) error {
		in, err := w.FS.Lstat(p)
		if err == nil && in.IsLink {
			if !links {
				return nil
			}
			if in, err = w.FS.Stat(p); errors.Is(err, fs.ErrNotExist) {
				return nil
			}
		}
		if err != nil {
			return err
		}
		if strings.Contains(p, "\n") {
			return fmt.Errorf("the name %q has a line end in it", p)
		}
		if in.IsRegular {
			out = append(out, p)
		}
		if !in.IsDir {
			return nil
		}
		at, err := base.PhysicalPath(w.FS, w.Cwd, p)
		if err != nil {
			return err
		}
		if seen[at] {
			return nil
		}
		seen[at] = true
		names, err := w.FS.ReadDir(p)
		if err != nil {
			return err
		}
		for _, n := range names {
			if err := walk(p + "/" + n); err != nil {
				return err
			}
		}
		return nil
	}
	return out, walk(dir)
}
