package update

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

const (
	classifyPredicates = "predicates"
	classifyProgram    = "ai-dlc"        // the program that holds the rules
	classifyRunLimit   = 2 * time.Minute // one rule on one series
)

// classifyLaid are the directories of a release its rules read, besides the Go tree.
var classifyLaid = []string{"core/schemas/", "core/skills/ai-dlc/"}

// classifyRelease is one side of the comparison: a release's rules, ready to be asked. why is what keeps them from
// it, fixed text.
type classifyRelease struct {
	in    Incoming
	root  string // a project root that holds the release's schemas and rulebook and nothing else
	verbs []string
	why   string
}

func (l *classifyLooker) laid(files map[string]classifySide) map[string]classifySide {
	out := map[string]classifySide{}
	for p, f := range files {
		if strings.HasPrefix(f.Mode, "100") && slices.ContainsFunc(classifyLaid, func(dir string) bool { return strings.HasPrefix(p, dir) }) {
			out[p] = f
		}
	}
	return out
}

// classifyPrepare builds the release's programs and lays its schemas and rulebook under a root of their own. err is
// what is behind why, for a reader; it names places on this machine.
func classifyPrepare(w base.World, r ClassifyRefs, tmp *classifyTemp, name, ref string, files map[string]classifySide) (s classifyRelease, err error) {
	s.root = tmp.dir + "/" + name
	why := func(format string) { s.why = fmt.Sprintf(format, name) }
	s.in, err = IncomingBuild(w, r.Dist, ref)
	if err == nil {
		err = s.in.build(w, classifyProgram)
	}
	var broken *IncomingBuildError
	switch {
	case errors.Is(err, IncomingNoTree):
		why("the %s release has no Go tree, so its rules cannot be asked")
		return s, nil
	case errors.As(err, &broken):
		why("the Go programs of the %s release do not build, so its rules cannot be asked")
		return s, err
	case err != nil:
		why("the Go programs of the %s release could not be built here, so its rules cannot be asked")
		return s, err
	}
	why("the schemas and the rulebook of the %s release could not be laid out for its rules")
	if err := tmp.do(func() error { return w.FS.Mkdir(s.root, 0o700) }); err != nil {
		return s, err
	}
	paths := slices.Sorted(maps.Keys(files))
	var ask strings.Builder
	for _, p := range paths {
		ask.WriteString(files[p].Blob + "\n")
	}
	out := r.Dist.Git([]byte(ask.String()), "cat-file", "--batch")
	texts, ok := classifyBatchParse(out.Stdout, len(paths))
	if out.Err != nil || out.Exit != 0 || !ok {
		return s, fmt.Errorf("the files of the %s release could not be read%s", name, distSaid(out))
	}
	for i, p := range paths {
		at, placed := base.MapToInstalled(p)
		if !placed {
			continue
		}
		if texts[i] == nil {
			return s, fmt.Errorf("the repository of releases has no text for %s", base.ShownName(p))
		}
		if err := tmp.put(name+"/"+at, texts[i]); err != nil {
			return s, err
		}
	}
	why("the rules of the %s release could not be listed")
	cmd := s.in.Command(s.root, classifyProgram, base.VerbsWord)
	cmd.Timeout = classifyRunLimit
	if out = w.Run(cmd); out.Err != nil || out.Exit != 0 {
		return s, fmt.Errorf("%s of the %s release did not list its verbs: exit %d, %s", classifyProgram, name, out.Exit, base.ShownName(fmt.Sprint(out.Err)))
	}
	s.verbs, s.why = strings.Split(string(out.Stdout), "\n"), ""
	return s, nil
}

// ClassifyPredicates runs both releases' rules on the project's records and compares the verdicts. A rule that
// cannot be asked on both sides is a row that says so, never a refusal.
func ClassifyPredicates(w base.World, r ClassifyRefs) ClassifyAnswer[ClassifyPredicate] {
	defer r.Proj.moved() // it runs programs of both releases in the project
	l := classifyLook(r, classifyPredicates)
	if len(l.refusals) > 0 {
		return ClassifyAnswer[ClassifyPredicate]{Refusals: l.refusals}
	}
	var trees [2]string
	for i, ref := range []string{r.Base, r.Theirs} {
		id, _, err := r.Dist.Blob(ref, incomingGo)
		if err != nil {
			l.refuse("release-unreadable", "%v", err)
			return ClassifyAnswer[ClassifyPredicate]{Refusals: l.refusals}
		}
		trees[i] = id
	}
	var rows []ClassifyPredicate
	every := func(status, detail string) ClassifyAnswer[ClassifyPredicate] {
		for _, u := range classifyRules {
			rows = append(rows, ClassifyPredicate{Status: status, Subject: u.verb, Population: u.population(), Detail: detail})
		}
		return classifyAnswered(l, rows, nil)
	}
	for i, name := range []string{"base", "incoming"} {
		if trees[i] == "" {
			return every(ClassifyPredicateUndecidable, "the "+name+" release has no Go tree, so its rules cannot be asked")
		}
	}
	from, into := l.laid(l.from), l.laid(l.theirs)
	if trees[0] == trees[1] && maps.Equal(from, into) {
		return every(ClassifyPredicateStable, "the Go programs, the schemas and the rulebook are the same in both releases, so no verdict can change; nothing was run")
	}

	pw := classifyWorld(w, r)
	var notes []string
	sprint, err := record.SprintNext(pw, r.Proj.Root())
	if err != nil {
		sprint = 0
		l.unjudged = append(l.unjudged, "the current sprint could not be read, so the records of every sprint are judged")
		notes = append(notes, fmt.Sprintf("the current sprint: %v", err))
	}
	env, metrics, err := classifyRuleEnv(pw, r.Proj)
	if err != nil {
		l.refuse("project-unreadable", "%v", err)
		return ClassifyAnswer[ClassifyPredicate]{Refusals: l.refusals}
	}
	tmp, err := classifyTempNew(w)
	if err != nil {
		l.refuse("no-scratch", "no place for temporary files: %v", err)
		return ClassifyAnswer[ClassifyPredicate]{Refusals: l.refusals}
	}
	defer tmp.end()
	var sides *[2]classifyRelease // made when the first rule has a record to judge
	for _, u := range classifyRules {
		row := ClassifyPredicate{Status: ClassifyPredicateUndecidable, Subject: u.verb, Population: u.population()}
		before, err := classifyRecords(r.Proj, u, sprint)
		if err != nil {
			row.Detail = "the project's records could not be read"
			rows, notes = append(rows, row), append(notes, fmt.Sprintf("%s: %v", u.verb, err))
			continue
		}
		row.Counts = fmt.Sprintf("records=%d historical=%d", len(before.paths), before.historical)
		if len(before.paths) == 0 {
			row.Detail = "the project has no such record, which is not the same as no verdict changing"
			if before.historical > 0 {
				row.Status, row.Detail = ClassifyPredicateStable, "every record is of a closed sprint, and those are not judged again"
			}
			rows = append(rows, row)
			continue
		}
		if sides == nil {
			sides = &[2]classifyRelease{}
			sides[0], err = classifyPrepare(w, r, tmp, "base", r.Base, from)
			if err != nil {
				notes = append(notes, err.Error())
			}
			if sides[0].why == "" {
				if sides[1], err = classifyPrepare(w, r, tmp, "incoming", r.Theirs, into); err != nil {
					notes = append(notes, err.Error())
				}
			}
		}
		for i, name := range []string{"base", "incoming"} {
			if row.Detail != "" {
				break
			}
			if row.Detail = sides[i].why; row.Detail == "" && !slices.Contains(sides[i].verbs, u.verb) {
				row.Detail = "the " + name + " release has no rule `" + u.verb + "`"
			}
		}
		if row.Detail != "" {
			rows = append(rows, row)
			continue
		}
		ask := func(s classifyRelease, series string) classifySaid {
			root := s.root
			if u.inside {
				root = r.Proj.Root()
			}
			cmd := s.in.Command(root, classifyProgram, u.args(series, sprint, metrics)...)
			cmd.Dir, cmd.Timeout = r.Proj.Root(), classifyRunLimit
			cmd.Env = append(cmd.Env, env...)
			cmd.Unset = append(cmd.Unset, "AI_DLC_VERDICT_SCHEMA", "AI_DLC_ENFORCEMENT_MAP") // each side reads its own
			return classifySaidOf(w.Run(cmd), u.texts)
		}
		var all []classifyJudged
		for _, series := range u.series(before.paths) {
			j := classifyJudged{series, ask(sides[0], series), ask(sides[1], series)}
			if u.clock && j.changed() { // the clock may have moved between the two
				j.from, j.into = ask(sides[0], series), ask(sides[1], series)
			}
			all = append(all, j)
		}
		after, err := classifyRecords(r.Proj, u, sprint)
		rows = append(rows, u.decide(all, len(before.paths), before.historical, err != nil || !maps.Equal(before.ids, after.ids))...)
	}
	return classifyAnswered(l, rows, notes)
}

// classifyRuleEnv is what a rule is told of the project whose records it judges, its own root being elsewhere. A
// variable the caller set stays as it is.
func classifyRuleEnv(w base.World, p Proj) (env []string, metrics bool, err error) {
	first := func(name string, rels ...string) error {
		if w.Env(name) != "" {
			return nil
		}
		at := p.Root() + "/" + rels[0] // named though it is not there: an empty name sends a rule to a file below its own root
		for _, rel := range rels {
			info, there, err := p.Stat(rel)
			if err != nil {
				return err
			}
			if there && info.IsRegular {
				at = p.Root() + "/" + rel
				break
			}
		}
		env = append(env, name+"="+at)
		return nil
	}
	const known = "skills/ai-dlc/extensions/known-skills.json"
	if err = first("AI_DLC_KNOWN_SKILLS_EXT", ".claude/"+known, known); err == nil {
		err = first("AI_DLC_ESCALATIONS", "docs/escalations/pending.md")
	}
	if err != nil {
		return nil, false, err
	}
	info, there, err := p.Stat(classifyGateMetrics)
	return env, there && info.IsRegular, err
}

// classifyKept is a rule's records in the project, and the text of each by its id.
type classifyKept struct {
	paths      []string
	ids        map[string]string
	historical int
}

func classifyRecords(p Proj, u classifyRule, sprint int) (k classifyKept, err error) {
	files, _, err := p.Walk(u.root)
	if err != nil {
		return k, err
	}
	k.paths, k.historical = u.records(files, sprint)
	k.ids = make(map[string]string, len(k.paths))
	for _, f := range k.paths {
		if k.ids[f], _, err = p.Hash(f); err != nil {
			return k, err
		}
	}
	return k, nil
}
