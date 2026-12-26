package push

import (
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// testsDir is where a project keeps its own tests, one directory each.
const testsDir = "tests/fixtures"

// testDir is one directory under testsDir as the push finds it.
type testDir struct {
	Name     string
	Driver   bool // it has a program to run
	Declares bool // it holds a list of the files it reads, which nothing enforces any more
}

// suite is what a push does with each of them.
type suite struct {
	Run      []string // the project's own tests
	Declares []string // those of Run that hold the list
	Left     []string // directories AI/DLC once installed: not run
	NoDriver []string // the project's own directories with nothing to run: the drivability rule judges them
}

// sortTests puts every directory in exactly one of Run, Left and NoDriver.
func sortTests(dirs []testDir, shipped map[string]bool) suite {
	var s suite
	for _, d := range dirs {
		switch {
		case shipped[d.Name]:
			s.Left = append(s.Left, d.Name)
		case !d.Driver:
			s.NoDriver = append(s.NoDriver, d.Name)
		default:
			s.Run = append(s.Run, d.Name)
			if d.Declares {
				s.Declares = append(s.Declares, d.Name)
			}
		}
	}
	return s
}

// withoutLeft takes the findings about a directory AI/DLC once installed out of the drivability rule's
// answer, and says how many it took. When nothing else was found the rule passes.
func withoutLeft(res base.Result, shipped map[string]bool) (base.Result, int) {
	if res.Exit != 1 {
		return res, 0
	}
	kept := slices.DeleteFunc(slices.Clone(res.Findings), func(f base.Finding) bool {
		name, ok := strings.CutPrefix(f.Path, testsDir+"/")
		return ok && shipped[name]
	})
	n := len(res.Findings) - len(kept)
	res.Findings = kept
	if n > 0 && len(kept) == 0 {
		res.Exit = 0
	}
	return res, n
}

// progress is what a test's temporary directory looked like when it was last asked about.
type progress struct{ Entries, Bytes int64 }
