package base

// FSOver is top, a file system that answers some calls itself and hands the rest to under. Every method is top's own.
// Under answers two things the resolver asks a file system besides: which project it was made for, and how a directory
// holds one name. A top without those is taken for one told of no project, and refuses a path through a directory
// above the project that cannot be listed.
func FSOver(top, under FS) FS { return overFS{FS: top, under: under} }

type overFS struct {
	FS
	under FS
}

func (f overFS) namesUntil(dir, name string) ([]string, bool, error) {
	return namesUntil(f.under, dir, name)
}

func (f overFS) project() (root string, seeking bool) {
	if p, ok := f.under.(projectFS); ok {
		return p.project()
	}
	return "", false
}
