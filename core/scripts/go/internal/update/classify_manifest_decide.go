package update

import (
	"slices"
	"strings"
)

// classifyMachinery is the machinery list of reconcile/setup-sites.md, in the distribution's paths. The list's
// one entry in a project's form, core/scripts/ai-dlc/*, is translated here.
var classifyMachinery = []string{
	"core/skills/ai-dlc/core-manifest.md",
	"core/skills/ai-dlc/enforcement-map.yaml",
	"core/skills/ai-dlc/layer-contract.yaml",
	"core/git-hooks/pre-push",
	"core/skills/ai-dlc/templates/*.md",
	"core/skills/ai-dlc/templates/smoke-surface.txt",
	"core/skills/ai-dlc/postcompact-digest.md",
	"core/hooks/ai-dlc-*.sh",
	"core/session-driver/*.sh",
	"core/schemas/*.json",
	"core/rules/*.md",
	"core/skills/ai-dlc-setup/**",
	"core/skills/ai-dlc-update/**",
	"core/scripts/*",
}

// classifyIsMachinery says whether a distribution path is in that list.
func classifyIsMachinery(path string) bool {
	return slices.ContainsFunc(classifyMachinery, func(spec string) bool { return classifyMatch(spec, path) })
}

// classifyMatch is git's reading of a pathspec whose only special character is the star: a star stands for any
// text, a slash included, and a name with no star is that file or everything below it.
func classifyMatch(spec, path string) bool {
	parts := strings.Split(spec, "*")
	if len(parts) == 1 {
		return path == spec || strings.HasPrefix(path, strings.TrimSuffix(spec, "/")+"/")
	}
	rest, ok := strings.CutPrefix(path, parts[0])
	if !ok {
		return false
	}
	last := parts[len(parts)-1]
	for _, p := range parts[1 : len(parts)-1] {
		_, after, found := strings.Cut(rest, p)
		if !found {
			return false
		}
		rest = after
	}
	return strings.HasSuffix(rest, last)
}
