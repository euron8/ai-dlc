package update

import "strings"

// classifySide is one core file in one commit; an empty Blob: it is not there.
type classifySide struct{ Blob, Mode string }

// classifyOurs is what the project has at one path. Blob is set when a file can be read there, through a link too.
type classifyOurs struct {
	Blob      string
	Link, Dir bool // Link with no Blob and no Dir: a link to nothing
	Exec      bool
}

// is says the project's copy is that side's, as a file of its own: a link is the project's doing whatever it
// leads to.
func (o classifyOurs) is(s classifySide) bool { return o.Blob != "" && !o.Link && o.Blob == s.Blob }

// modeIs says the executable bit is the one s has.
func (o classifyOurs) modeIs(s classifySide) bool {
	switch s.Mode {
	case "100755":
		return o.Exec
	case "100644":
		return !o.Exec
	}
	return true
}

// at says nothing is left to write: the bytes and the bit are there, through a link or not.
func (o classifyOurs) at(s classifySide) bool { return o.Blob != "" && o.Blob == s.Blob && o.modeIs(s) }

// classifyChanged is the bucket of a core file that differs between the two commits. self is the blob the
// project's own machinery release has there; "" when that release may not speak for this file.
func classifyChanged(git byte, ours classifyOurs, from, theirs classifySide, self string, sited bool) string {
	ownRelease := self != "" && ours.is(classifySide{Blob: self})
	switch git {
	case 'A':
		switch {
		case ours == classifyOurs{} && sited:
			return ClassifyUpstreamAddTokens
		case ours == classifyOurs{}:
			return ClassifyUpstreamAdd
		case ours.at(theirs):
			return ClassifyAlreadyPresent
		case ours.is(theirs), ownRelease:
			return ClassifyUpstreamAdd
		}
		return ClassifyBothAdded
	case 'D':
		switch {
		case ours.Blob == "": // a directory there is not the file that went
			return ClassifyUpstreamDeletedNoop
		case ours.is(from):
			return ClassifyUpstreamDeleted
		}
		return ClassifyUpstreamDeletedMine
	}
	switch {
	case ours.Blob == "":
		return ClassifyConsumerDeleted
	case ours.at(theirs):
		return ClassifyAtTheirs
	case ours.is(from), ours.is(theirs), ownRelease:
		return ClassifyUpstreamOnly
	}
	return ClassifyBothChanged
}

// classifyUntangled is the bucket of a core file in a project whose release is known and equal to theirs.
func classifyUntangled(ours classifyOurs, from, theirs classifySide) string {
	switch {
	case ours == classifyOurs{}:
		return ClassifyUpstreamAdd
	case ours.Blob != "" && ours.Blob == from.Blob && ours.modeIs(theirs):
		return ClassifyAtTheirs
	case ours.is(from):
		return ClassifyUpstreamAdd
	}
	return ClassifyBothChanged
}

// classifyMoved is the bucket of a script still at the place an older layout gave it.
func classifyMoved(ours classifyOurs, from, theirs classifySide) string {
	if ours.is(theirs) || ours.is(from) {
		return ClassifyRelocateMove
	}
	return ClassifyRelocateMoveMine
}

// classifyOrphan is the bucket of a file below a directory core once used and uses no more.
func classifyOrphan(ours classifyOurs, from, theirs classifySide) string {
	switch {
	case from.Blob == "" && theirs.Blob == "":
		return ClassifyOrphanedUnknown
	case ours.is(theirs), ours.is(from):
		return ClassifyOrphanedRelocated
	}
	return ClassifyOrphanedMine
}

// classifyTemplate is the bucket of a file made from a template at setup.
func classifyTemplate(there bool, from, theirs, kind string) string {
	switch {
	case !there:
		return ClassifyConsumerMissing
	case from == theirs:
		return ClassifyTemplateUnchanged
	case kind == "json-merge":
		return ClassifyTemplateJSON
	}
	return ClassifyTemplateProse
}

// classifyScript is the name of a script directly in core/scripts/.
func classifyScript(core string) (name string, ok bool) {
	name, ok = strings.CutPrefix(core, "core/scripts/")
	return name, ok && name != "" && !strings.Contains(name, "/")
}

// classifyFixture is the directory of the core test a path belongs to.
func classifyFixture(core string) (dir string, ok bool) {
	rest, ok := strings.CutPrefix(core, "core/fixtures/")
	name, _, below := strings.Cut(rest, "/")
	return "core/fixtures/" + name, ok && below
}

// classifyOldPlaces is where core's files were before a layout moved them: the project's old directory and the
// distribution's.
var classifyOldPlaces = [][2]string{
	{".claude/fixtures", "core/fixtures"},
	{".claude/ci-templates", "core/ci-templates"},
	{".claude/git-hooks", "core/git-hooks"},
}

// classifyCore is the core_manifest list of reconcile/setup-sites.md; its entry in a project's form is
// translated. The tests are not in it: every one that has no .dist-only file ships.
var classifyCore = []string{
	"core/skills/ai-dlc/core-manifest.md",
	"core/skills/ai-dlc/enforcement-map.yaml",
	"core/skills/ai-dlc/layer-contract.yaml",
	"core/git-hooks/pre-push",
	"core/skills/ai-dlc/SKILL.md",
	"core/skills/ai-dlc/steps/*.md",
	"core/skills/ai-dlc/rule-bodies/*.md",
	"core/skills/ai-dlc/gates/*.arms",
	"core/skills/ai-dlc/escalations.md",
	"core/skills/ai-dlc/rule-authoring.md",
	"core/skills/ai-dlc/artifact-path-grammar.md",
	"core/skills/ai-dlc/postcompact-digest.md",
	"core/skills/ai-dlc/templates/*.md",
	"core/skills/ai-dlc/templates/smoke-surface.txt",
	"core/team-roles/*.md",
	"core/team-roles/appendix/*.md",
	"core/hooks/ai-dlc-*.sh",
	"core/session-driver/*.sh",
	"core/schemas/*.json",
	"core/rules/*.md",
	"core/skills/ai-dlc-setup/**",
	"core/skills/ai-dlc-update/**",
	"core/scripts/*",
}

// classifyTemplateSites is every template that becomes a file of the project, and how the two are compared.
var classifyTemplateSites = []struct{ Template, Project, Kind string }{
	{"templates/CLAUDE.md.template", "CLAUDE.md", "token-prose"},
	{"templates/coding-conventions.md.template", "docs/coding-conventions.md", "token-prose"},
	{"templates/QUICKSTART.md.template", "QUICKSTART.md", "token-prose"},
	{"templates/settings.json.template", ".claude/settings.json", "json-merge"},
}
