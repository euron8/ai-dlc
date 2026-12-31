package base

import "strings"

// installedTop is the one table of where install puts each directory under core/. The key is the first
// path component under core/; the value replaces "core/<key>/".
var installedTop = map[string]string{
	"scripts":        "scripts/ai-dlc/",
	"fixtures":       "tests/fixtures/",
	"git-hooks":      ".githooks/",
	"team-roles":     ".claude/team-roles/",
	"hooks":          ".claude/hooks/",
	"session-driver": ".claude/session-driver/",
	"schemas":        ".claude/schemas/",
	"rules":          ".claude/rules/",
	"skills":         ".claude/skills/",
	"ci-templates":   ".github/workflows/",
}

// ArchiveDir is the directory under a project's root that install.sh and an update copy replaced files into.
const ArchiveDir = "docs/pre-ai-dlc"

// MapToInstalled turns a path from the distribution's root into the path the same file has in a project
// with AI/DLC installed. A path not under core/ is unchanged. ok is false for a bare core, core/ and a top
// under core/ that install does not place: no path is ever guessed.
func MapToInstalled(distPath string) (installed string, ok bool) {
	if distPath == "core" || distPath == "core/" {
		return "", false
	}
	rest, under := strings.CutPrefix(distPath, "core/")
	if !under {
		return distPath, true
	}
	top, tail, found := strings.Cut(rest, "/")
	if !found {
		return "", false
	}
	to, known := installedTop[top]
	if !known {
		return "", false
	}
	return to + tail, true
}

// InLayout is the path a file of ours has under the root of a tree of the given layout, from its path in
// the distribution.
func InLayout(l Layout, distPath string) (string, bool) {
	if l == Distribution {
		return distPath, true
	}
	return MapToInstalled(distPath)
}
