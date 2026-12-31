package record

import (
	"fmt"
	"path"
	"sort"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"

	"ai-dlc/internal/base"
)

// The two views of the status file. The implementation view is the primary: every writer writes it first and
// the readers that take one view take this one.
const (
	SprintImplementation = "implementation"
	SprintPlanning       = "planning"
)

// SprintViews lists the views, primary first.
var SprintViews = []string{SprintImplementation, SprintPlanning}

const (
	sprintFileName = "sprint-status.yaml"
	sprintBmadName = "bmad-" + sprintFileName
	sprintOutput   = "_bmad-output"
)

// sprintArea is the directory of one view, from the root of a tree.
func sprintArea(view string) string { return sprintOutput + "/" + view + "-artifacts" }

// sprintViewRel is the path of one view from the root of a tree.
func sprintViewRel(view string) string { return sprintArea(view) + "/" + sprintFileName }

// SprintViewPath is the path of one view of a tree.
func SprintViewPath(tree, view string) string { return tree + "/" + sprintViewRel(view) }

// sprintSlotRel is where roll freezes a closed sprint: the sprint is the directory, never the file name.
func sprintSlotRel(view string, n int) string {
	return fmt.Sprintf("%s/s%d/%s", sprintArea(view), n, sprintFileName)
}

// sprintLegacyRel is the old spelling of a freeze. Read, never written.
func sprintLegacyRel(view string, n int) string {
	return fmt.Sprintf("%s/sprint-status/sprint-%d.yaml", sprintArea(view), n)
}

// sprintBmadRel is where a planner's own status file is moved when it sits in a freeze slot.
func sprintBmadRel(view string, n int) string {
	return fmt.Sprintf("%s/s%d/%s", sprintArea(view), n, sprintBmadName)
}

// sprintUnder joins a path onto a tree unless the path is absolute already.
func sprintUnder(tree, p string) string {
	if strings.HasPrefix(p, "/") {
		return p
	}
	return tree + "/" + p
}

// sprintRelTo is p from the root of tree, by the spelling alone; ok is false when p is not under it.
func sprintRelTo(tree, p string) (string, bool) {
	if !strings.HasPrefix(p, "/") {
		c := path.Clean(p)
		return c, c != ".." && !strings.HasPrefix(c, "../")
	}
	c, t := path.Clean(p), path.Clean(tree)
	if rest, ok := strings.CutPrefix(c, t+"/"); ok {
		return rest, true
	}
	return c, false
}

// sprintCands is where one entry's story file may be: each candidate in the order tried, then the directory
// and the name stem a last search uses. A candidate is a path from the root of the tree, or absolute when the
// entry declares an absolute file.
type sprintCands struct {
	Paths   []string
	Stories string // the sprint's stories directory, from the root of the tree
	Stem    string // the entry key without the sprint
}

// sprintCandidates lists them. The sprint comes from the declaration, never from the key or the file system.
// The two views sit in different directories and both name the story with the same relative value, so the
// declared file is tried against the view's directory, the stories directory's parent, the root, and by its
// bare name in the stories directory; then the key's stem as `<stem>.md`.
func sprintCandidates(s *SprintSchema, tree, viewRel, key, declared string, sprint int) sprintCands {
	stories := s.StoriesDir(sprint)
	c := sprintCands{Stories: path.Clean(stories), Stem: sprintKeyStem(key, sprint)}
	if declared != "" {
		if strings.HasPrefix(declared, "/") {
			// An absolute file inside the tree is named from the root, like every other answer, so a
			// commit can be asked for it; one outside the tree stays absolute.
			p, _ := sprintRelTo(tree, declared)
			c.Paths = append(c.Paths, p)
		} else {
			c.Paths = append(c.Paths,
				path.Join(path.Dir(viewRel), declared),
				path.Join(path.Dir(stories), declared),
				path.Clean(declared),
				path.Join(stories, path.Base(declared)))
		}
	}
	c.Paths = append(c.Paths, path.Join(stories, c.Stem+".md"))
	return c
}

// sprintResolve picks the entry's story file: the first candidate that exists; else the one file in the
// stories directory named `<stem>-<slug>.md`. Never `<stem>*`, which finds story-10 for story-1. Several such
// files come back in many: an ambiguity is a finding, not a pick. names lists a directory's file names.
func sprintResolve(c sprintCands, exists func(p string) bool, names func(dir string) []string) (one string, many []string) {
	for _, p := range c.Paths {
		if exists(p) {
			return p, nil
		}
	}
	var hits []string
	for _, n := range names(c.Stories) {
		if strings.HasPrefix(n, c.Stem+"-") && strings.HasSuffix(n, ".md") && len(n) >= len(c.Stem)+len("-.md") {
			hits = append(hits, c.Stories+"/"+n)
		}
	}
	sort.Strings(hits)
	if len(hits) == 1 {
		return hits[0], nil
	}
	return "", hits
}

var (
	sprintIndexRE = regexp.MustCompile(`^[A-Za-z0-9]+(-[A-Za-z0-9]+)*$`)
	sprintDigits  = regexp.MustCompile(`^[0-9]+$`)
)

// sprintIndexFiles finds the story files a gate index names among the names of the sprint's stories
// directory: `story-<idx>.md`, or `story-<idx>-<slug>.md` whose slug does not open with an all-digit
// component (`story-4-1-903b-w.md` is index 4-1, never 4).
func sprintIndexFiles(names []string, idx string) []string {
	var hits []string
	for _, n := range names {
		if !strings.HasPrefix(n, "story-") || !strings.HasSuffix(n, ".md") {
			continue
		}
		if n == "story-"+idx+".md" {
			hits = append(hits, n)
			continue
		}
		if rest, ok := strings.CutPrefix(n, "story-"+idx+"-"); ok {
			rest = strings.TrimSuffix(rest, ".md")
			if !sprintDigits.MatchString(strings.SplitN(rest, "-", 2)[0]) {
				hits = append(hits, n)
			}
		}
	}
	sort.Strings(hits)
	return hits
}

// sprintEntryNames is what one entry names, for the --story selector: the base names of the file it resolves
// to (every candidate when ambiguous), else of the file it declares; none when it names no file.
type sprintEntryNames struct {
	Key   string
	Names []string
}

// sprintShownNames is each name as a message shows it.
func sprintShownNames(names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = base.ShownName(n)
	}
	return out
}

// sprintSelect resolves a --story argument to entry keys, over the entries of both views. In this order: an
// entry key as written, when some view carries it; a story file, by its base name; a gate index (`1-4` or
// `1.4`) through its story file, and with no such file through the keys whose index stem is `story-<idx>`,
// among the entries that name no file. An index is never matched against a key as written: `story-324-4` is
// story 1-4, not story 4. usage is set when the argument cannot be read or names several files.
func sprintSelect(arg string, sprint int, entries []sprintEntryNames, storyNames []string, storiesDir string) (keys []string, usage string) {
	set := map[string]bool{}
	for _, e := range entries {
		if e.Key == arg {
			return []string{arg}, ""
		}
	}
	want := ""
	if strings.HasSuffix(arg, ".md") {
		want = path.Base(arg)
	} else {
		idx := strings.ReplaceAll(arg, ".", "-")
		if !sprintIndexRE.MatchString(idx) {
			return nil, fmt.Sprintf("--story %q is neither an entry key, a story file nor a gate index", arg)
		}
		hits := sprintIndexFiles(storyNames, idx)
		if len(hits) > 1 {
			return nil, fmt.Sprintf("--story %s names %d story files (%s) in %s; pass the story file", arg, len(hits), strings.Join(sprintShownNames(hits), ", "), base.ShownName(storiesDir))
		}
		if len(hits) == 0 {
			for _, e := range entries {
				if len(e.Names) == 0 && sprintKeyIndexStem(e.Key, sprint) == "story-"+idx {
					set[e.Key] = true
				}
			}
			return sprintSortedKeys(set), ""
		}
		want = hits[0]
	}
	for _, e := range entries {
		for _, n := range e.Names {
			if n == want {
				set[e.Key] = true
			}
		}
	}
	return sprintSortedKeys(set), ""
}

func sprintSortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// sprintWalkStep is one directory of the walk that finds the tree: whether it holds a view, and whether it
// holds the repository marker that ends the walk.
type sprintWalkStep struct {
	Dir             string
	HasView, HasGit bool
}

// sprintPickTree chooses the tree from the walk up from where the caller stands: the nearest directory that
// holds a view. The walk ends at the first directory that holds the repository marker, so a worktree nested
// in another checkout never takes the enclosing checkout's view. No view by then: the project root.
func sprintPickTree(steps []sprintWalkStep, root string) string {
	for _, st := range steps {
		if st.HasView {
			return st.Dir
		}
		if st.HasGit {
			break
		}
	}
	return root
}
