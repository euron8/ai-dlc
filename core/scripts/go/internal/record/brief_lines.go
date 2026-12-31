package record

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// EngineDir is the directory that holds this program's go directory, in the tree it was started from, or under
// the project's root when that tree is not known: scripts/ai-dlc in an installed project.
func EngineDir(w base.World) string {
	root := base.InstallRoot(w)
	if root == "" {
		root = w.Root
	}
	layout := base.LayoutOf(root, func(p string) (exists, isDir bool) {
		st, err := w.FS.Stat(p)
		if err != nil {
			return false, false
		}
		return true, st.IsDir
	})
	p, _ := base.InLayout(layout, "core/scripts/go")
	return root + "/" + strings.TrimSuffix(p, "/go")
}

// BriefExpand reads the brief a dispatch prompt names. The path is taken from the project root when it is
// relative, and without the slashes at its end; its directory is resolved with no link in it and must then lie
// in the brief area; the file itself must be a plain file, no link, and at most BriefLimit bytes. ok is false
// for a prompt that names no such brief: no line, nothing there, a place outside the area, no plain file, or
// too many bytes. err is set, with ok false, when a path could not be resolved or looked at or the file could
// not be read: that is no answer about the brief.
func BriefExpand(w base.World, prompt string) (text []byte, ok bool, err error) {
	p, named := BriefPromptPath(prompt)
	if !named {
		return nil, false, nil
	}
	if !strings.HasPrefix(p, "/") {
		p = w.Root + "/" + p
	}
	p = strings.TrimRight(p, "/")
	cut := strings.LastIndex(p, "/")
	name := p[cut+1:]
	if name == "" || name == "." || name == ".." {
		return nil, false, nil
	}
	_, root, err := base.PhysicalPathAsked(w.FS, w.Root, w.Root+"/")
	if err != nil {
		return nil, false, fmt.Errorf("cannot resolve the project root %s: %w", base.ShownName(w.Root), err)
	}
	_, dir, err := base.PhysicalPathAsked(w.FS, w.Root, p[:cut+1])
	if err != nil {
		return nil, false, briefUnread(p, err)
	}
	file := strings.TrimRight(dir, "/") + "/" + name
	if !BriefInArea(root, file) {
		return nil, false, nil
	}
	st, err := w.FS.Lstat(file)
	if err != nil {
		return nil, false, briefUnread(p, err)
	}
	if !st.IsRegular || st.Size > BriefLimit {
		return nil, false, nil
	}
	data, err := w.FS.ReadFile(file)
	if err != nil {
		return nil, false, briefUnread(p, err)
	}
	if len(data) > BriefLimit {
		return nil, false, nil
	}
	return data, true, nil
}

// briefUnread is the error of a brief that could not be read; nothing there is no error.
func briefUnread(path string, err error) error {
	if base.NothingThere(err) {
		return nil
	}
	return fmt.Errorf("cannot read the brief %s: %w", base.ShownName(path), err)
}
