package base

import (
	"path"
	"strings"
)

// RootInputs is everything the root is resolved from. Has reports whether a path exists (any kind) and
// whether it is a directory.
type RootInputs struct {
	Override   string // AI_DLC_PROJECT_ROOT
	EntryDir   string // AI_DLC_ENTRY_DIR: the directory the entry file is in
	ProjectDir string // CLAUDE_PROJECT_DIR
	Cwd        string
	Has        func(p string) (exists, isDir bool)
}

// ResolveRoot finds the project root in the order every script used: the override; a walk up from the entry
// file's directory; CLAUDE_PROJECT_DIR; a walk up from the working directory. It returns "" when none
// answers. The working directory itself is never the answer unless a walk found a marker there.
func ResolveRoot(in RootInputs) string {
	if in.Override != "" {
		return cleanAbs(in.Override, in.Cwd)
	}
	if in.EntryDir != "" {
		if r := walkUp(cleanAbs(in.EntryDir, in.Cwd), in.Has); r != "" {
			return r
		}
	}
	if in.ProjectDir != "" {
		return cleanAbs(in.ProjectDir, in.Cwd)
	}
	if in.Cwd != "" {
		return walkUp(cleanAbs(in.Cwd, in.Cwd), in.Has)
	}
	return ""
}

// reachesProject says whether ResolveRoot gets as far as the project directory: no override, and no root
// above the entry directory.
func reachesProject(in RootInputs) bool {
	return in.Override == "" && (in.EntryDir == "" || walkUp(cleanAbs(in.EntryDir, in.Cwd), in.Has) == "")
}

// walkUp returns the nearest directory at or above d that holds .git (any kind: a second worktree's is a
// file), a .claude directory, or core/skills/ai-dlc. The filesystem root is never an answer.
func walkUp(d string, has func(p string) (exists, isDir bool)) string {
	for d != "" && d != "/" && d != "." {
		if e, _ := has(d + "/.git"); e {
			return d
		}
		if _, dir := has(d + "/.claude"); dir {
			return d
		}
		if _, dir := has(d + "/core/skills/ai-dlc"); dir {
			return d
		}
		d = path.Dir(d)
	}
	return ""
}

// LayoutOf is Installed when .claude/skills/ai-dlc/SKILL.md exists under the root; otherwise Distribution
// when core/skills/ai-dlc exists; otherwise Installed (an install's target before the skill file is copied,
// an uninstall's after it is removed). The installed form is looked for first, so a project that also
// carries a core/ tree is read as a project with AI/DLC installed.
func LayoutOf(root string, has func(p string) (exists, isDir bool)) Layout {
	if e, dir := has(root + "/.claude/skills/ai-dlc/SKILL.md"); e && !dir {
		return Installed
	}
	if _, dir := has(root + "/core/skills/ai-dlc"); dir {
		return Distribution
	}
	return Installed
}

// LayoutName is the word `paths layout` prints.
func LayoutName(l Layout) string {
	if l == Distribution {
		return "distribution"
	}
	return "installed"
}

func cleanAbs(p, cwd string) string {
	if !strings.HasPrefix(p, "/") && cwd != "" {
		p = cwd + "/" + p
	}
	return path.Clean(p)
}
