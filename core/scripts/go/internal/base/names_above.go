package base

import (
	"slices"
	"strings"
)

// NamesAbove is under for a test's World, whose every path leads down through the same directories above the test. A
// directory strictly above one of own lists the next name down to it: that is answered without asking under, for that name
// alone and by its bytes. Any other name there (another spelling, another test's directory), and every directory that is
// one of own or below it, is asked of under. That such a directory may no longer be listed, or that the name down is
// renamed to other letters, is not seen.
//
// The names in own are the ones their directories hold, with no link in them: the caller sees to that. On a volume that
// stores other bytes than it was given (HFS+, for an accented letter) a name made in this process is not such a name.
func NamesAbove(under FS, own []string) FS {
	return aboveNames{overFS{FS: under, under: under}, slices.Clone(own)}
}

type aboveNames struct {
	overFS
	own []string
}

func (f aboveNames) namesUntil(dir, name string) ([]string, bool, error) {
	above := false
	for _, own := range f.own {
		if own == dir || strings.HasPrefix(dir, own+"/") {
			return f.overFS.namesUntil(dir, name)
		}
		if down, ok := strings.CutPrefix(own, strings.TrimSuffix(dir, "/")+"/"); ok && strings.HasPrefix(dir, "/") {
			next, _, _ := strings.Cut(down, "/")
			above = above || next == name
		}
	}
	if above {
		return nil, true, nil
	}
	return f.overFS.namesUntil(dir, name)
}
