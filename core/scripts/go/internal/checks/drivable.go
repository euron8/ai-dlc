package checks

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

// DrivableVerb holds every directory of a project's test tree to having a driver, or to saying why it has none.
const DrivableVerb = "check drivability"

// drivableDriver is the file the push runs in a test directory; it runs nothing where that file is missing.
const drivableDriver = "run" + ".sh"

// DrivableMarker is the text that, in a test directory's README.md, declares that no program can drive it.
const DrivableMarker = "No `" + drivableDriver + "`, deliberately"

const drivableTree = "tests/fixtures"

func init() {
	base.Register(base.Verb{Name: DrivableVerb, Usage: "[--dir <path>]", Run: Drivability})
}

// Drivability is the verb: one finding for each directory with neither a driver nor the declaration. Exit 0
// none; 0 with SKIP empty when there is no test directory; 1 a finding; 2 the tree could not be read.
func Drivability(w base.World, args []string) base.Result {
	refuse := func(format string, a ...any) base.Result {
		return base.Refuse(w, "%s: %s", DrivableVerb, checksLine(format, a...))
	}
	dir, named := w.Root+"/"+drivableTree, drivableTree
	for i := 0; i < len(args); i += 2 {
		if args[i] != "--dir" || i+1 >= len(args) || args[i+1] == "" {
			return base.Usage(w, DrivableVerb)
		}
		named = args[i+1]
		dir = named
	}
	empty := func(why string) base.Result {
		fmt.Fprintf(w.Stdout, "%s: EXAMINED NOTHING: %s; this is not a pass\n", DrivableVerb, checksLine("%s", why))
		return base.Result{Status: "SKIP", Reason: "empty"}
	}
	st, err := w.FS.Stat(dir)
	if base.NothingThere(err) || err == nil && !st.IsDir {
		return empty("there is no directory " + named)
	}
	var names []string
	if err == nil {
		names, err = w.FS.ReadDir(dir)
	}
	if err != nil {
		return refuse("%s cannot be read: %v", named, err)
	}
	var total, driven, declared int
	var res base.Result
	for _, name := range names {
		if strings.HasPrefix(name, ".") {
			continue
		}
		at := strings.TrimRight(dir, "/") + "/" + name
		switch st, err := w.FS.Stat(at); {
		case errors.Is(err, fs.ErrNotExist), err == nil && !st.IsDir:
			continue
		case err != nil:
			return refuse("%s cannot be read: %v", named+"/"+name, err)
		}
		total++
		has, err := drivableFile(w, at+"/"+drivableDriver)
		if err != nil {
			return refuse("%s cannot be read: %v", named+"/"+name+"/"+drivableDriver, err)
		}
		if has {
			driven++
			continue
		}
		if has, err = drivableFile(w, at+"/README.md"); err != nil {
			return refuse("%s cannot be read: %v", named+"/"+name+"/README.md", err)
		}
		text := "it has no " + drivableDriver + " and no README.md, so the push runs nothing here and says nothing"
		if has {
			data, err := w.FS.ReadFile(at + "/README.md")
			if err != nil {
				return refuse("%s cannot be read: %v", named+"/"+name+"/README.md", err)
			}
			// A line that is not UTF-8 declares nothing: whether it holds the text would depend on who reads it.
			if slices.ContainsFunc(strings.Split(string(data), "\n"), func(l string) bool {
				return strings.Contains(l, DrivableMarker) && utf8.ValidString(l)
			}) {
				declared++
				continue
			}
			text = "it has no " + drivableDriver + ", and its README.md does not declare why"
		}
		res.Findings = append(res.Findings, base.Finding{Rule: "test-not-drivable", Path: strings.TrimRight(named, "/") + "/" + name, Text: text})
	}
	if total == 0 {
		return empty(named + " holds no test directory")
	}
	fmt.Fprintf(w.Stdout, "%s: %d test directories, %d with a driver, %d declared to have none, %d with neither\n",
		DrivableVerb, total, driven, declared, len(res.Findings))
	res.Values = map[string]string{
		"examined": strconv.Itoa(total), "driven": strconv.Itoa(driven),
		"declared": strconv.Itoa(declared), "undeclared": strconv.Itoa(len(res.Findings)),
	}
	if len(res.Findings) > 0 {
		res.Exit = 1
		fmt.Fprintf(w.Stdout, "Add a %s: where another program already drives the test, two lines that start it are enough. Only where no program can drive it, write the reason in its README.md with the words: %s\n",
			drivableDriver, DrivableMarker)
	}
	return res
}

// drivableFile: a plain file is there, links followed. An error means it cannot be told.
func drivableFile(w base.World, at string) (bool, error) {
	st, err := w.FS.Stat(at)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil && st.IsRegular, err
}
