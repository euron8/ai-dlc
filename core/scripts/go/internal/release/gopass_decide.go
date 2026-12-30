package release

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// goPassAlways is the packages whose passes are never kept, with the reason.
var goPassAlways = map[string]string{"ai-dlc/internal/jointest": "it always runs, for it starts programs on the repository itself"}

// The packages below goPassUpdate that use goPassShare run a part of its tests, in a go test of their own (package basetest/share).
const (
	goPassUpdate = "ai-dlc/internal/update"
	goPassShare  = "ai-dlc/internal/basetest/share"
	goPassKept   = 20 // records of one package
)

// goPassInput is one thing that a run of a package's tests rests on, and what it was.
type goPassInput struct {
	What string `json:"what"` // "source <path>", "open <path>", "stat <path>", "the variable <name>", "the answer of <command>"
	Is   string `json:"is"`
}

// goPass is one run of a package's tests that passed. Paths are from the top of the repository.
type goPass struct {
	Package string        `json:"package"`
	Commit  string        `json:"commit"`
	When    time.Time     `json:"when"`
	Wall    float64       `json:"wall"`  // seconds
	Key     []goPassInput `json:"key"`   // what is known before a run
	Reads   []goPassInput `json:"reads"` // what the tests read in the repository
}

// goPassDigest is the name that inputs are kept under.
func goPassDigest(key []goPassInput) string {
	text, _ := json.Marshal(key) // strings alone: it cannot fail
	return goPassSum(text)
}

func goPassSum(text []byte) string {
	sum := sha256.Sum256(text)
	return hex.EncodeToString(sum[:16])
}

// goPassRecord reads a record of the package; nil: the text is none.
func goPassRecord(text []byte, pkg string) *goPass {
	var p goPass
	if json.Unmarshal(text, &p) != nil || p.Package != pkg || len(p.Key) == 0 || p.When.IsZero() {
		return nil
	}
	return &p
}

// goPassDiffers is the first input that is another one now, in words; "": none.
func goPassDiffers(was, now []goPassInput) string {
	is := map[string]string{}
	for _, in := range now {
		is[in.What] = in.Is
	}
	for _, in := range was {
		switch at, there := is[in.What]; {
		case !there:
			return in.What + " is no input any more"
		case at != in.Is:
			return in.What + " changed"
		}
		delete(is, in.What)
	}
	for _, in := range now {
		if _, left := is[in.What]; left {
			return in.What + " is new"
		}
	}
	return ""
}

// goPassListed is what go list says of one package.
type goPassListed struct {
	ImportPath, Dir                                                                                   string
	GoFiles, CgoFiles, IgnoredGoFiles, IgnoredOtherFiles, CFiles, CXXFiles, MFiles, HFiles, FFiles    []string
	SFiles, SwigFiles, SwigCXXFiles, SysoFiles, EmbedFiles, TestGoFiles, TestEmbedFiles, XTestGoFiles []string
	XTestEmbedFiles, Deps, TestImports, XTestImports                                                  []string
	Module                                                                                            *struct{ Main bool }
}

const goPassFields = "ImportPath,Dir,GoFiles,CgoFiles,IgnoredGoFiles,IgnoredOtherFiles,CFiles,CXXFiles,MFiles,HFiles,FFiles,SFiles,SwigFiles," +
	"SwigCXXFiles,SysoFiles,EmbedFiles,TestGoFiles,TestEmbedFiles,XTestGoFiles,XTestEmbedFiles,Deps,TestImports,XTestImports,Module"

// goPassList is the packages that go list printed, by import path.
func goPassList(text []byte) (map[string]*goPassListed, error) {
	all := map[string]*goPassListed{}
	for in := json.NewDecoder(strings.NewReader(string(text))); in.More(); {
		var p goPassListed
		if err := in.Decode(&p); err != nil {
			return nil, err
		}
		if p.ImportPath == "" {
			return nil, fmt.Errorf("a package with no import path")
		}
		all[p.ImportPath] = &p
	}
	return all, nil
}

// goPassRuns is the packages whose tests a go test of pkg runs: itself, and update for a share of it.
func goPassRuns(all map[string]*goPassListed, pkg string) []string {
	p := all[pkg]
	if p != nil && strings.HasPrefix(pkg, goPassUpdate+"/") && (slices.Contains(p.TestImports, goPassShare) || slices.Contains(p.XTestImports, goPassShare)) {
		return []string{pkg, goPassUpdate}
	}
	return []string{pkg}
}

// goPassSources is every file of the module that a go test of pkg is built from, sorted. The test files of a package it only rests on are no
// part of its program: they count when one of its tests reads them, by the log.
func goPassSources(all map[string]*goPassListed, pkg string) ([]string, error) {
	var files []string
	for _, run := range goPassRuns(all, pkg) {
		if all[run] == nil {
			return nil, fmt.Errorf("go list does not name %s", run)
		}
		names := append([]string{run}, all[run].Deps...)
		if test := all[run+".test"]; test != nil {
			names = append(names, test.Deps...) // its own file is one that go writes, in the build cache
		}
		slices.Sort(names)
		for _, name := range slices.Compact(names) {
			p := all[name]
			if p == nil {
				return nil, fmt.Errorf("go list does not name %s, on which %s rests", name, run)
			}
			if p.Module == nil {
				continue // the standard library: go's version says which
			}
			if !p.Module.Main {
				return nil, fmt.Errorf("%s is of another module", name)
			}
			lists := [][]string{p.GoFiles, p.CgoFiles, p.IgnoredGoFiles, p.IgnoredOtherFiles, p.CFiles, p.CXXFiles, p.MFiles, p.HFiles, p.FFiles, p.SFiles,
				p.SwigFiles, p.SwigCXXFiles, p.SysoFiles, p.EmbedFiles}
			if name == run {
				lists = append(lists, p.TestGoFiles, p.TestEmbedFiles, p.XTestGoFiles, p.XTestEmbedFiles)
			}
			for _, list := range lists {
				for _, f := range list {
					if !strings.HasPrefix(f, "/") {
						f = p.Dir + "/" + f
					}
					files = append(files, f)
				}
			}
		}
	}
	slices.Sort(files)
	return slices.Compact(files), nil
}

// goPassLook is one name that a test asked for: "open" or "stat", and an absolute path.
type goPassLook struct{ op, at string }

// goPassLog reads what package testing logged of a run whose tests began in dir, each look once. It errs for a log that is not whole, or that
// holds a line it does not know. The variables are passed over: all that a run gets are in its key.
func goPassLog(text []byte, dir string) ([]goPassLook, error) {
	rest, begun := strings.CutPrefix(string(text), "# test log\n")
	if !begun || rest != "" && !strings.HasSuffix(rest, "\n") {
		return nil, fmt.Errorf("the log of its reads is not whole")
	}
	var all []goPassLook
	seen := map[goPassLook]bool{}
	for line := range strings.Lines(rest) {
		op, name, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		at := name
		if !strings.HasPrefix(at, "/") {
			at = dir + "/" + name
		}
		switch op {
		case "getenv":
		case "chdir":
			dir = at
		case "open", "stat":
			if look := (goPassLook{op, at}); !seen[look] {
				seen[look] = true
				all = append(all, look)
			}
		default:
			return nil, fmt.Errorf("the log of its reads holds the line %q", line)
		}
	}
	return all, nil
}

// goPassWants is the input that a look at one place comes to; "": none, for it is outside the repository. Nothing below the repository's own
// .git is an input, only that it is there.
func goPassWants(op string, p base.Place) string {
	switch {
	case !p.Inside:
		return ""
	case p.Rel == ".git" || strings.HasPrefix(p.Rel, ".git/"):
		return "stat .git"
	}
	return op + " " + goPassPath(p.Rel)
}

// goPassPath is how the path of a place in the repository is written: its top is a dot.
func goPassPath(rel string) string {
	if rel == "" {
		return "."
	}
	return rel
}

// goPassTrim is the inputs, sorted, without a stat of what was opened as well.
func goPassTrim(whats map[string]bool) []string {
	var all []string
	for what := range whats {
		if at, stat := strings.CutPrefix(what, "stat "); !stat || !whats["open "+at] {
			all = append(all, what)
		}
	}
	slices.Sort(all)
	return all
}

// goPassEntry is what a name in the repository is, for a stat: kind and mode, and a file's size.
func goPassEntry(st base.Info) string {
	switch {
	case st.IsLink:
		return "link"
	case st.IsDir:
		return fmt.Sprintf("directory %o", st.Mode)
	case st.IsRegular:
		return fmt.Sprintf("file %o, %d bytes", st.Mode, st.Size)
	}
	return fmt.Sprintf("something else %o", st.Mode)
}

// goPassSays is why packages run, a line for each, and one line for a reason that more than half of all share.
func goPassSays(queue []string, why map[string]string, all int) (lines []string) {
	count := map[string]int{}
	for _, pkg := range queue {
		count[why[pkg]]++
	}
	told := map[string]bool{}
	for _, pkg := range queue {
		switch w := why[pkg]; {
		case 2*count[w] <= all || count[w] == 1:
			lines = append(lines, "runs "+pkg+": "+w)
		case !told[w]:
			told[w] = true
			lines = append(lines, fmt.Sprintf("runs %d packages of %d: %s", count[w], all, w))
		}
	}
	return lines
}

// goPassCost is what the packages took when they last passed, by the seconds of those passes.
func goPassCost(queue []string, took map[string]float64) string {
	sum, longest, unknown := 0.0, "", 0
	for _, pkg := range queue {
		wall, known := took[pkg]
		if !known {
			unknown++
			continue
		}
		sum += wall
		if longest == "" || wall > took[longest] {
			longest = pkg
		}
	}
	if longest == "" {
		return fmt.Sprintf("how long the %d package(s) take is not known", len(queue))
	}
	said := fmt.Sprintf("the %d package(s) to run took %.0f s one after another when they last passed, the longest %s with %.0f s", len(queue), math.Ceil(sum), longest, math.Ceil(took[longest]))
	if unknown > 0 {
		said += fmt.Sprintf("; %d of them have no such reading", unknown)
	}
	return said
}
