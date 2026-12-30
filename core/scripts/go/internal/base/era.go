package base

// EraOpen finds the pass that opened the review cycle pass belongs to, and whether it opened under the
// present rules (ok). When ok is false the series is not judged and opening is 0. A pass of a dead cycle
// below a restart finds its own cycle's opening pass. What cannot be read counts as not there; a caller that
// lets a series go unjudged on ok calls EraOpenRead.
func EraOpen(w World, sprintDir, stem, pass string) (opening int, ok bool) {
	opening, ok, _ = eraOpen(w, sprintDir, stem, pass)
	return opening, ok
}

// EraOpenRead is EraOpen, and an error when a directory or file that decides the answer may be there and
// could not be read: that does not say the series is not judged.
func EraOpenRead(w World, sprintDir, stem, pass string) (opening int, ok bool, err error) {
	if opening, ok, err = eraOpen(w, sprintDir, stem, pass); err != nil {
		return 0, false, err
	}
	return opening, ok, nil
}

// eraOpen takes what cannot be read as not there and goes on; unread is the first error that is not "nothing
// there".
func eraOpen(w World, sprintDir, stem, pass string) (opening int, ok bool, unread error) {
	n, ok := eraPass(pass)
	if !ok {
		return 0, false, nil
	}
	note := func(err error) {
		if err != nil && unread == nil && !NothingThere(err) {
			unread = err
		}
	}
	names, err := w.FS.ReadDir(sprintDir + "/shards") // no such directory: no shard passes
	note(err)
	marked := 0
	for _, p := range eraPasses(names, stem, n) {
		st, err := w.FS.Stat(eraShardDir(sprintDir, stem, p) + "/.era")
		note(err)
		if err == nil && !st.IsDir {
			marked = p
			break
		}
	}
	first, err := w.FS.Stat(eraShardDir(sprintDir, stem, 1))
	note(err)
	opening, file := eraOpening(sprintDir, stem, marked, err == nil && first.IsDir)
	text, err := ReadPlain(w.FS, file)
	note(err)
	if err != nil || !eraMarked(string(text)) {
		return 0, false, unread
	}
	return opening, true, unread
}
