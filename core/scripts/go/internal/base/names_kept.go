package base

// NamesKept is under for one call that resolves the same directories again and again: that a directory lists exactly
// this name is asked of under once and then kept. Whether the name is there, what it is and where a link leads is asked
// of under every time, so a link that is made to lead elsewhere and a name that is removed in the middle of the call are
// seen. Not seen until the call ends: that another program renames an entry to another spelling that still opens it, as
// from "Heron" to "heron" on a disk that takes both, or puts another entry there under such a spelling; and that a
// directory may no longer be listed. Kept is only that one
// answer: not an error, and not that a directory lists no such name.
//
// It is made inside the call and ends with it: never a package variable, never handed to a caller. It is for a call that
// renames and removes nothing, and that starts no goroutine that asks it.
func NamesKept(under FS) FS {
	return keptFS{overFS: overFS{FS: under, under: under}, listed: map[[2]string]bool{}}
}

type keptFS struct {
	overFS
	listed map[[2]string]bool // directory and name
}

func (f keptFS) namesUntil(dir, name string) ([]string, bool, error) {
	at := [2]string{dir, name}
	if f.listed[at] {
		return nil, true, nil
	}
	names, found, err := f.overFS.namesUntil(dir, name)
	if err == nil && found {
		f.listed[at] = true
	}
	return names, found, err
}
