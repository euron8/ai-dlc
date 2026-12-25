package base

// InstallRoot is the root of the tree our own programs were started from: the walk up from the entry
// file's directory (AI_DLC_ENTRY_DIR), with the markers the project root's walk uses. It is "" when the
// variable is unset or no directory above it carries a marker. It differs from World.Root when a caller
// points the root somewhere else: files that belong to the install (a schema) are still found here.
func InstallRoot(w World) string {
	dir := w.Env("AI_DLC_ENTRY_DIR")
	if dir == "" {
		return ""
	}
	dir, ok := climbed(w.FS, w.Cwd, dir)
	if !ok {
		return "" // a ".." that does not resolve names no directory
	}
	return walkUp(cleanAbs(dir, w.Cwd), func(p string) (bool, bool) {
		st, err := w.FS.Stat(p)
		if err != nil {
			if _, lerr := w.FS.Lstat(p); lerr == nil {
				return true, false // a link that leads nowhere still exists
			}
			return false, false
		}
		return true, st.IsDir
	})
}
