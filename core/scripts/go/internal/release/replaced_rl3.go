package release

import "ai-dlc/internal/base"

func init() {
	for _, r := range replacedRL3() {
		base.AddReplaced(r)
	}
}

// replacedRL3 is what took the place of this repository's own checks and renderers.
func replacedRL3() []base.Replacement {
	const (
		sh   = ".sh"
		dir  = "scripts/"
		prog = "ai-dlc-release "
		both = "the print-only form is not built; render writes and check compares"
	)
	return []base.Replacement{
		{Old: dir + "validate-enforcement-map" + sh, Verb: prog + RepoVerbMap},
		{Old: dir + "validate-enforcement-map" + sh, Form: "--arms", Note: "not built: one run holds every rule"},
		{Old: dir + "render-invariant-index" + sh, Verb: prog + RenderVerbInvariants},
		{Old: dir + "render-invariant-index" + sh, Form: "--check", Verb: prog + RepoVerbInvariants},
		{Old: dir + "render-invariant-index" + sh, Form: "--arm-lines", Note: "not built: only deleted files called it"},
		{Old: dir + "render-vocabulary-index" + sh, Verb: prog + RenderVerbVocabulary},
		{Old: dir + "render-vocabulary-index" + sh, Form: "--check", Verb: prog + RepoVerbVocabulary},
		{Old: dir + "render-vocabulary-index" + sh, Form: "--skip-selfprobe", Note: "not built: there is no self-probe to skip"},
		{Old: dir + "render-path-mapping" + sh, Note: both},
		{Old: dir + "render-path-mapping" + sh, Form: "--write", Verb: prog + RenderVerbPaths},
		{Old: dir + "render-path-mapping" + sh, Form: "--check", Verb: prog + RepoVerbPaths},
		{Old: dir + "render-postcompact-digest" + sh, Note: both},
		{Old: dir + "render-postcompact-digest" + sh, Form: "--write", Verb: prog + RenderVerbDigest},
		{Old: dir + "render-postcompact-digest" + sh, Form: "--check", Verb: prog + RepoVerbDigest},
		{Old: dir + "validate-claude-rules" + sh, Verb: prog + RepoVerbRulebook},
		{Old: dir + "validate-claude-rules" + sh, Form: "--quiet", Note: "not built: a rule that finds nothing prints nothing"},
		{Old: dir + "validate-no-dead-doc-refs" + sh, Verb: prog + RepoVerbDocRefs},
	}
}
