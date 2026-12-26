package release

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
)

// planTree reads the root's files for the plan rules, each once.
type planTree struct {
	w    base.World
	real string // the root with no link in it, each name as it was asked for
	top  map[string]bool
	seen map[string]planFact
}

func newPlanTree(w base.World) (*planTree, error) {
	_, real, err := base.PhysicalPathAsked(w.FS, w.Cwd, w.Root)
	if err != nil {
		return nil, err
	}
	names, err := w.FS.ReadDir(w.Root)
	if err != nil {
		return nil, err
	}
	t := &planTree{w: w, real: real, top: map[string]bool{}, seen: map[string]planFact{}}
	for _, n := range names {
		t.top[n] = true
	}
	return t, nil
}

func (t *planTree) at(rel string) string { return t.w.Root + "/" + rel }

// rel is a path's real place from the root, "" outside it, each name as it was asked for: a plan is passed over
// by its place, and is not by a name it was not asked for.
func (t *planTree) rel(path string) string {
	_, p, err := base.PhysicalPathAsked(t.w.FS, t.w.Cwd, path)
	if err != nil || !strings.HasPrefix(p, t.real+"/") {
		return ""
	}
	return p[len(t.real)+1:]
}

func (t *planTree) facts(doc []byte) (map[string]planFact, error) {
	out := map[string]planFact{}
	for _, c := range planCites(doc) {
		f, ok := t.seen[c.Path]
		if !ok {
			top, _, _ := strings.Cut(c.Path, "/")
			if c.Root {
				f.Top = t.top[c.Path]
			} else if st, err := t.w.FS.Stat(t.at(top)); err == nil {
				f.Top = st.IsDir
			}
			if st, err := t.w.FS.Stat(t.at(c.Path)); f.Top && err == nil && st.IsRegular {
				b, err := t.w.FS.ReadFile(t.at(c.Path))
				if err != nil {
					return nil, err
				}
				f.File, f.Lines = true, strings.Count(string(b), "\n")
			}
			t.seen[c.Path] = f
		}
		out[c.Path] = f
	}
	return out, nil
}

// names lists the files ending in .md under a directory of the root, links not followed: its own, or with
// deep those of every directory under it too. A directory that is not there holds none.
func (t *planTree) names(dir string, deep bool) ([]string, error) {
	st, err := t.w.FS.Lstat(t.at(dir))
	if errors.Is(err, fs.ErrNotExist) || err == nil && !st.IsDir {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	all, err := t.w.FS.ReadDir(t.at(dir))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, n := range all {
		p := dir + "/" + n
		if deep {
			st, err := t.w.FS.Lstat(t.at(p))
			if err != nil {
				return nil, err
			}
			if st.IsDir {
				sub, err := t.names(p, true)
				if err != nil {
					return nil, err
				}
				out = append(out, sub...)
				continue
			}
		}
		if strings.HasSuffix(n, ".md") {
			out = append(out, p)
		}
	}
	return out, nil
}

// planShape is the verb `plan shape`.
func planShape(w base.World, args []string) base.Result {
	if w.Layout != base.Distribution {
		return base.Refuse(w, "%s: judges the plans of the distribution and this root is not it", planVerbShape)
	}
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			return base.Usage(w, planVerbShape)
		}
	}
	ceiling, ok := planEnvCeiling(w)
	if !ok {
		return base.Refuse(w, "%s: %s is not a byte count: %q", planVerbShape, planCeilingEnv, w.Env(planCeilingEnv))
	}
	t, err := newPlanTree(w)
	if err != nil {
		return base.Refuse(w, "%s: %v", planVerbShape, err)
	}

	var res base.Result
	add := func(rule, path, text string) {
		res.Findings = append(res.Findings, base.Finding{Rule: rule, Path: path, Line: 1, Text: text})
	}
	// Each file to read: the name it is reported by, and the path it is opened by.
	type file struct{ arg, open string }
	var plans, rules []file
	if len(args) > 0 {
		for _, a := range args {
			open := a
			if !strings.HasPrefix(a, "/") { // a plan is named from the root, wherever the caller stands
				open = t.at(a)
			}
			plans = append(plans, file{a, open})
		}
	} else {
		names, err := t.names(planDir, false)
		if err != nil {
			return base.Refuse(w, "%s: %v", planVerbShape, err)
		}
		for _, n := range names {
			plans = append(plans, file{n, t.at(n)})
		}
		if len(plans) == 0 {
			add("P0", planDir, "holds no plan, so nothing was judged")
		}
		for _, d := range []string{".claude/rules", ".claude/agents"} {
			names, err := t.names(d, true)
			if err != nil {
				return base.Refuse(w, "%s: %v", planVerbShape, err)
			}
			for _, n := range names {
				rules = append(rules, file{n, t.at(n)})
			}
		}
		if len(rules) == 0 {
			add("P15", ".claude/rules", "holds no rule file, so none was judged")
		}
		rules = append(rules, file{planRulebk, t.at(planRulebk)})
	}

	// The roll-call document is read when the first file to be held against it is.
	interval, rollRead := "", false
	roll := func(s planSubject) error {
		if s.Rel == planRollDoc || s.name() == planRollDoc {
			add("P14b", planRollDoc, "is the roll call's own definition and is not judged as a plan or a rule file")
			return nil
		}
		if !rollRead {
			rollRead = true
			doc, err := w.FS.ReadFile(t.at(planRollDoc))
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			if interval = planInterval(doc); interval == "" {
				add("P14b", planRollDoc, "is missing or states no '<N> minutes', so the roll call's interval cannot be told")
			}
		}
		res.Findings = append(res.Findings, planJudgeRoll(s, interval)...)
		return nil
	}

	warned := 0
	for _, f := range plans {
		if st, err := w.FS.Stat(f.open); err != nil || !st.IsRegular {
			add("P0", f.arg, "is not a file that can be read")
			continue
		}
		doc, err := w.FS.ReadFile(f.open)
		if err != nil {
			return base.Refuse(w, "%s: %v", planVerbShape, err)
		}
		s := planSubject{Arg: f.arg, Rel: t.rel(f.open), Doc: doc}
		facts, err := t.facts(doc)
		if err != nil {
			return base.Refuse(w, "%s: %v", planVerbShape, err)
		}
		found, warns := planJudge(s, facts, ceiling)
		res.Findings = append(res.Findings, found...)
		for _, l := range warns {
			fmt.Fprintln(w.Stderr, "warning: "+base.ShownName(l))
		}
		warned += len(warns)
		if planArchived(s) {
			continue
		}
		res.Findings = append(res.Findings, planJudgeCloud(s)...)
		if err := roll(s); err != nil {
			return base.Refuse(w, "%s: %v", planVerbShape, err)
		}
	}
	for _, f := range rules {
		st, err := w.FS.Stat(f.open)
		if err != nil || !st.IsRegular {
			add("P0", f.arg, "is not a file that can be read")
			continue
		}
		doc, err := w.FS.ReadFile(f.open)
		if err != nil {
			return base.Refuse(w, "%s: %v", planVerbShape, err)
		}
		s := planSubject{Arg: f.arg, Rel: t.rel(f.open), Doc: doc}
		if !planIsText(doc) {
			add("P0", f.arg, "is not UTF-8 text, or holds a NUL byte, so its rules cannot be judged")
		}
		if f.arg != planRulebk {
			res.Findings = append(res.Findings, planJudgeCloud(s)...)
		}
		if err := roll(s); err != nil {
			return base.Refuse(w, "%s: %v", planVerbShape, err)
		}
	}
	fmt.Fprintf(w.Stdout, "%s: %d plan(s) judged, %d finding(s), %d warning(s)\n", planVerbShape, len(plans), len(res.Findings), warned)
	if len(res.Findings) > 0 {
		res.Exit = 1
	}
	return res
}

const planCeilingEnv = "AI_DLC_PLAN_BYTES"

// planEnvCeiling is the byte ceiling of a plan: the environment's, or the default when it sets none.
func planEnvCeiling(w base.World) (int64, bool) {
	s := w.Env(planCeilingEnv)
	if s == "" {
		return planDefaultCeiling, true
	}
	return planCeiling(s)
}
