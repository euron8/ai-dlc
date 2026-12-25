package base

// EraOpen finds the pass that opened the review cycle pass belongs to, and whether it opened under the
// present rules (ok). When ok is false the series is not judged and opening is 0. A pass of a dead cycle
// below a restart finds its own cycle's opening pass.
func EraOpen(w World, sprintDir, stem, pass string) (opening int, ok bool) {
	n, ok := eraPass(pass)
	if !ok {
		return 0, false
	}
	names, _ := w.FS.ReadDir(sprintDir + "/shards") // no such directory: no shard passes
	marked := 0
	for _, p := range eraPasses(names, stem, n) {
		if st, err := w.FS.Stat(eraShardDir(sprintDir, stem, p) + "/.era"); err == nil && !st.IsDir {
			marked = p
			break
		}
	}
	first, err := w.FS.Stat(eraShardDir(sprintDir, stem, 1))
	opening, file := eraOpening(sprintDir, stem, marked, err == nil && first.IsDir)
	text, err := w.FS.ReadFile(file)
	if err != nil || !eraMarked(string(text)) {
		return 0, false
	}
	return opening, true
}
