package release

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// repoRulebook judges this repository's own rulebook: CLAUDE.md, the rule files and the hands' definitions.
// A caller whose GIT_DIR is another repository's is refused.
func repoRulebook(w base.World) base.Result {
	if _, err := base.OwnGitDir(w, w.Root); err != nil {
		return base.Refuse(w, "%s: %v", RepoVerbRulebook, err)
	}
	t := newRepoTree(w)
	var a repoAnswer
	if tracked, err := repoTracked(w); err != nil {
		a.add(nil, err)
	} else {
		a.add(repoTrackedClaude(tracked))
		paths := repoAgentFiles(tracked)
		var defs []repoFile
		for _, p := range paths {
			s, err := t.text(p)
			a.add(nil, err)
			if err == nil {
				defs = append(defs, repoFile{Path: p, Text: s})
			}
		}
		a.add(repoAgentRule(paths, defs), nil)
	}
	a.rulebookFiles(t)
	return a.result(w, RepoVerbRulebook)
}

// rulebookFiles judges the rule files, then what joins them to CLAUDE.md.
func (a *repoAnswer) rulebookFiles(t *repoTree) {
	files, err := t.texts(repoMD, repoRulesDir)
	if err != nil {
		a.add(nil, err)
		return
	}
	var rules []repoScope
	matched := map[string]bool{}
	var globErr error
	for _, f := range files {
		s := repoScopeOf(f)
		rules = append(rules, s)
		for _, g := range s.Globs {
			l, err := repoTracked(t.w, "--", ":(glob)"+g.Glob)
			if err != nil {
				globErr = fmt.Errorf("A2: %s:%d: %w", f.Path, g.Line, err)
			}
			matched[g.Glob] = len(l) > 0
		}
	}
	a.add(repoScopeRule(rules), nil)
	if globErr != nil {
		a.add(nil, globErr)
	} else {
		a.add(repoGlobRule(rules, matched), nil)
	}
	claude, err := t.text(repoClaude)
	if err != nil {
		a.add(nil, err)
		return
	}
	a.add(repoPointerRule(claude, rules), nil)
	a.add(repoDurableRule(t.w.Env(repoDurableEnv), claude, rules))
	index, err := t.text(renderInvariantPath)
	if err != nil {
		a.add(nil, err)
		return
	}
	a.add(repoCitationRule(index, append([]repoFile{{Path: repoClaude, Text: claude}}, files...)))
}

// repoTracked is the paths git tracks in this tree, whichever repository the caller's environment names.
func repoTracked(w base.World, args ...string) ([]string, error) {
	out := w.Run(base.Cmd{Dir: w.Root, Argv: append([]string{"git", "ls-files", "-z"}, args...), Unset: base.GitVars()})
	if out.Err != nil || out.Exit != 0 {
		return nil, fmt.Errorf("git cannot list the tracked files (exit %d, %v): %s", out.Exit, out.Err, base.TrimSpaceC(string(out.Stderr)))
	}
	if len(out.Stdout) == 0 {
		return nil, nil
	}
	return strings.Split(strings.TrimSuffix(string(out.Stdout), "\x00"), "\x00"), nil
}
