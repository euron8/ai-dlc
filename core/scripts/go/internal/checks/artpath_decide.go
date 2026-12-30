package checks

import (
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The classes of a tracked path. Only ArtpathNonconforming refuses: a sprint number is out of its place, and
// the artifact-path migration moves the file or names why it cannot. The others that do not conform it may have nowhere to put, so they are named and refuse nothing.
const (
	ArtpathConforming    = "CONFORMING"
	ArtpathNonconforming = "NONCONFORMING"
	ArtpathAmbiguous     = "AMBIGUOUS"       // it names more than one sprint
	ArtpathNoArea        = "NO-AREA"         // a sprint directory directly under a scan root that is no area
	ArtpathStoryNoSprint = "STORY-NO-SPRINT" // a story under no sprint directory, whose name gives no sprint
	ArtpathSelfCheck     = "SELF-CHECK"      // a sprint token whose number this program cannot read
)

// ArtpathInput is the paths to judge, from the root of the tree, and what the grammar and the project declare.
type ArtpathInput struct {
	Paths, Areas, ScanRoots, NotSprintIDs []string
}

// ArtpathRow is the answer for one path. Path is as it was given. Area is the directory whose child is the
// sprint directory, "" when there is none; Numbers is each sprint number the path names, once, in order.
type ArtpathRow struct {
	Class, Path, Detail string
	Area                string
	Numbers             []string
}

// ArtpathClassify judges each path by its name alone; it opens no file.
func ArtpathClassify(in ArtpathInput) []ArtpathRow {
	rows := make([]ArtpathRow, 0, len(in.Paths))
	for _, p := range in.Paths {
		rows = append(rows, artpathJudge(in, p))
	}
	return rows
}

func artpathJudge(in ArtpathInput, given string) ArtpathRow {
	row := ArtpathRow{Path: given}
	answer := func(class, detail string) ArtpathRow {
		row.Class, row.Detail = class, detail
		return row
	}
	legacy := ArtpathLegacyStory(given)
	read := given
	if legacy {
		read = artpathStoryNamed(given)
	}
	parts, shown := strings.Split(read, "/"), strings.Split(given, "/")

	noArea := ""
	row.Area, noArea = artpathArea(in, read)
	slot := -1
	if row.Area != "" {
		slot = strings.Count(row.Area, "/") + 1
	}

	bad, unread := "", false
	seen := map[string]bool{}
	for i, part := range parts {
		masked, _ := base.ArtifactMask(in.NotSprintIDs, part)
		if !base.SprintToken(masked) {
			continue
		}
		numbers := artpathNumbers(masked)
		unread = unread || len(numbers) == 0
		for _, n := range numbers {
			if !seen[n] {
				seen[n] = true
				row.Numbers = append(row.Numbers, n)
			}
		}
		if i == slot && base.SprintSlot(part) {
			continue
		}
		if bad == "" {
			bad = shown[i]
		}
	}

	switch {
	case bad == "" && noArea == "" && legacy:
		return answer(ArtpathStoryNoSprint, "it is in a stories/ directory with no `s<N>/` above it, and its name gives no sprint number")
	case bad == "" && noArea == "":
		return answer(ArtpathConforming, "")
	case unread:
		return answer(ArtpathSelfCheck, "a component carries a sprint token whose number cannot be read")
	case len(row.Numbers) > 1:
		return answer(ArtpathAmbiguous, "it names more than one sprint: "+strings.Join(row.Numbers, " "))
	case noArea != "":
		return answer(ArtpathNoArea, noArea+" is a sprint directory directly under a scan root that is no area")
	}
	return answer(ArtpathNonconforming, "`"+bad+"` carries a sprint token outside the `s<N>/` directory")
}

// artpathArea is the longest declared area above a path, else the one its scan root gives: the root itself for
// a file directly in it or for a root of more than one name, otherwise the directory below it. noArea is set
// when that directory is nothing but a sprint token.
func artpathArea(in ArtpathInput, p string) (area, noArea string) {
	for _, a := range in.Areas {
		if len(a) > len(area) && strings.HasPrefix(p, a+"/") {
			area = a
		}
	}
	if area != "" {
		return area, ""
	}
	for _, root := range in.ScanRoots {
		rest, under := strings.CutPrefix(p, root+"/")
		if root == "" || !under {
			continue
		}
		first, _, deeper := strings.Cut(rest, "/")
		if !deeper || strings.Contains(root, "/") {
			return root, ""
		}
		if masked, _ := base.ArtifactMask(in.NotSprintIDs, first); artpathOnlySprint.MatchString(masked) {
			return "", root + "/" + first
		}
		return root + "/" + first, ""
	}
	return "", ""
}

var (
	artpathOnlySprint   = regexp.MustCompile(`^(s|S|sprint-)[0-9]+$`)
	artpathNumber       = regexp.MustCompile(`^[sS]([0-9]+)$`)
	artpathStoryNumbers = regexp.MustCompile(`^story-[0-9]+-[0-9]+`)
)

// ArtpathLegacyStory: a file below a stories/ directory that has no sprint directory above it. It is out of
// place whatever it is called.
func ArtpathLegacyStory(p string) bool {
	head, _, under := strings.Cut(p, "/stories/")
	if !under && !strings.HasPrefix(p, "stories/") {
		return false
	}
	for _, c := range strings.Split(head, "/") {
		if base.SprintSlot(c) {
			return false
		}
	}
	return true
}

// artpathStoryNamed writes the first of the two numbers a legacy story's name opens with as a sprint token. A
// name with one number keeps it: that number is the story's.
func artpathStoryNamed(p string) string {
	at := strings.LastIndex(p, "/") + 1
	if !artpathStoryNumbers.MatchString(p[at:]) {
		return p
	}
	return p[:at] + "story-s" + p[at+len("story-"):]
}

// ArtpathSprints counts the different sprints a path names in any of its components, declared ids left out. A sprint
// behind a dot counts, as in `x.s7`, where base.SprintToken sees none.
func ArtpathSprints(ids []string, p string) int {
	seen := map[string]bool{}
	for _, part := range strings.Split(p, "/") {
		masked, _ := base.ArtifactMask(ids, part)
		for _, n := range artpathNumbers(masked) {
			seen[n] = true
		}
	}
	return len(seen)
}

// artpathNumbers is the sprint numbers of a component's tokens, without leading zeros. Numbers of more than
// fifteen digits are not told apart: a path is never taken for one of two sprints on such a difference.
func artpathNumbers(component string) []string {
	var out []string
	for _, f := range strings.FieldsFunc(strings.ReplaceAll(component, "sprint-", "s"), func(r rune) bool { return r == '-' || r == '.' }) {
		m := artpathNumber.FindStringSubmatch(f)
		if m == nil {
			continue
		}
		n := strings.TrimLeft(m[1], "0")
		switch {
		case n == "":
			n = "0"
		case len(n) > 15:
			n = "(more than 15 digits)"
		}
		out = append(out, n)
	}
	return out
}

// artpathProbe asks the classifier about six names whose answers are fixed, under a declared area. An
// area whose own name carries a sprint token gives other answers: nothing under it could be judged.
func artpathProbe(area string) (wrong string) {
	for _, c := range [][2]string{
		{"s7/kind.md", ArtpathConforming}, {"prd.md", ArtpathConforming},
		{"s7-kind.md", ArtpathNonconforming}, {"sprint-7-kind.md", ArtpathNonconforming},
		{"s7/s7-kind.md", ArtpathNonconforming}, {"s7/kind-s8.md", ArtpathAmbiguous},
	} {
		p := area + "/" + c[0]
		if got := artpathJudge(ArtpathInput{Areas: []string{area}}, p).Class; got != c[1] {
			return p + " is " + got + ", not " + c[1]
		}
	}
	return ""
}

// artpathRoots is the declared scan roots as names: a blank at either end of a line, or between two roots on
// one line, is no part of a name.
func artpathRoots(lines []string) []string {
	var out []string
	for _, l := range lines {
		out = append(out, strings.FieldsFunc(l, func(r rune) bool { return r == ' ' || r == '\t' })...)
	}
	return out
}

type artpathArgs struct {
	Root, Grammar string
	Report        bool
}

func artpathParse(args []string) (a artpathArgs, ok bool) {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--report":
			a.Report = true
		case "--root", "--grammar":
			if i+1 >= len(args) || args[i+1] == "" {
				return a, false
			}
			if args[i] == "--root" {
				a.Root = args[i+1]
			} else {
				a.Grammar = args[i+1]
			}
			i++
		default:
			return a, false
		}
	}
	return a, true
}
