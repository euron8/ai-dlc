package release

import (
	"errors"
	"fmt"
	"io/fs"

	"ai-dlc/internal/base"
)

// The verbs that keep this repository's own rules, and the documents rendered from them.
const (
	RenderVerbInvariants = "render invariant-index"
	RenderVerbVocabulary = "render vocabulary-index"
	RenderVerbPaths      = "render path-mapping"
	RenderVerbDigest     = "render postcompact-digest"
	RepoVerbInvariants   = "check invariant-index"
	RepoVerbVocabulary   = "check vocabulary-index"
	RepoVerbPaths        = "check path-mapping"
	RepoVerbDigest       = "check postcompact-digest"
	RepoVerbDocRefs      = "check doc-refs"
	RepoVerbRulebook     = "check rulebook-joins"
	RepoVerbMap          = "check enforcement-map"
)

func init() {
	for _, v := range []struct {
		name string
		run  func(w base.World) base.Result
	}{
		{RenderVerbInvariants, func(w base.World) base.Result { return renderWrite(w, RenderInvariantIndex) }},
		{RenderVerbVocabulary, func(w base.World) base.Result { return renderWrite(w, RenderVocabularyIndex) }},
		{RenderVerbPaths, func(w base.World) base.Result { return renderWrite(w, RenderPathMapping) }},
		{RenderVerbDigest, func(w base.World) base.Result { return renderWrite(w, RenderDigest) }},
		{RepoVerbInvariants, func(w base.World) base.Result { return renderCheck(w, RenderInvariantIndex) }},
		{RepoVerbVocabulary, func(w base.World) base.Result { return renderCheck(w, RenderVocabularyIndex) }},
		{RepoVerbPaths, func(w base.World) base.Result { return renderCheck(w, RenderPathMapping) }},
		{RepoVerbDigest, func(w base.World) base.Result { return renderCheck(w, RenderDigest) }},
		{RepoVerbDocRefs, repoDocRefs},
		{RepoVerbRulebook, repoRulebook},
		{RepoVerbMap, repoMap},
	} {
		group := base.GroupReleasePush
		if v.name[:7] == "render " {
			group = ""
		}
		base.Register(base.Verb{Name: v.name, Usage: "(no arguments)", Group: group, Run: repoOnly(v.name, v.run)})
	}
}

// repoOnly is a verb of this repository: it takes no argument, and where the root is not this repository
// (a consumer's tree, or a tree with no version file) it answers exit 2 and reads nothing else.
func repoOnly(name string, run func(w base.World) base.Result) func(w base.World, args []string) base.Result {
	return func(w base.World, args []string) base.Result {
		if len(args) != 0 {
			return base.Usage(w, name)
		}
		if w.Layout != base.Distribution {
			return base.Refuse(w, "%s: this repository only", name)
		}
		in, err := w.FS.Stat(repoAt(w, "VERSION"))
		if errors.Is(err, fs.ErrNotExist) || err == nil && !in.IsRegular {
			return base.Refuse(w, "%s: this repository only: no VERSION file at %s", name, base.ShownName(w.Root))
		}
		if err != nil {
			return base.Refuse(w, "%s: cannot tell whether this is the repository: %v", name, err)
		}
		return run(w)
	}
}

func repoAt(w base.World, rel string) string { return w.Root + "/" + rel }

// repoAnswer is what a set of rules found, and what it could not judge. A rule that could not judge never
// hides what another found: every finding is reported, every reason is printed, and the exit is 2.
type repoAnswer struct {
	Findings []base.Finding
	Unjudged []error
}

func (a *repoAnswer) add(f []base.Finding, err error) {
	a.Findings = append(a.Findings, f...)
	if err != nil {
		a.Unjudged = append(a.Unjudged, err)
	}
}

func (a repoAnswer) result(w base.World, verb string) base.Result {
	r := base.Result{Findings: a.Findings}
	if len(a.Findings) > 0 {
		r.Exit = 1
	}
	for _, err := range a.Unjudged {
		fmt.Fprintf(w.Stderr, "%s: %s\n", verb, repoShown(err.Error()))
		r.Exit = 2
	}
	return r
}
