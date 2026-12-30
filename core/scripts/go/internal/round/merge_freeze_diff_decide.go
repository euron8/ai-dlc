package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// The frozen worktree's HEAD may move past the pinned commit through records alone: which changed paths are
// records, and which edits of the story file leave what QA judged as it was.

// mergeFreezeChange is one path of a raw diff, with the mode it has after the change ("000000" for a deletion).
type mergeFreezeChange struct{ Mode, Path string }

// mergeFreezeChanges reads `git diff --raw`.
func mergeFreezeChanges(raw string) (out []mergeFreezeChange) {
	for _, l := range strings.Split(raw, "\n") {
		if l == "" {
			continue
		}
		meta, path, tabbed := strings.Cut(l, "\t")
		if !tabbed {
			path = l
		}
		if strings.HasPrefix(meta, ":") {
			if _, rest, ok := strings.Cut(meta, " "); ok {
				meta = rest
			}
		}
		mode, _, _ := strings.Cut(meta, " ")
		out = append(out, mergeFreezeChange{Mode: mode, Path: path})
	}
	return out
}

func mergeFreezeDigits(s string) bool { return s != "" && strings.Trim(s, "0123456789") == "" }

// mergeFreezeLinkMode says whether a mode is a symbolic link's or a submodule's.
func mergeFreezeLinkMode(mode string) bool { return mode == "120000" || mode == "160000" }

// mergeFreezeName is what follows the last slash of a path as git prints it; "" when it ends in one.
func mergeFreezeName(path string) string { return path[strings.LastIndexByte(path, '/')+1:] }

// mergeFreezeCollectable says whether a file name is one a test run or a build picks up, so that it is no
// record wherever it lies.
func mergeFreezeCollectable(name string) bool {
	for _, end := range []string{".py", "." + "sh", ".toml", ".cfg"} {
		if strings.HasSuffix(name, end) {
			return true
		}
	}
	return name == "conftest.py" || name == "pytest.ini"
}

const (
	mergeFreezeImplementation = record.OutputName + "/implementation-artifacts/"
	mergeFreezePlanning       = record.OutputName + "/planning-artifacts/"
	mergeFreezeStatusFile     = "sprint-status" + ".yaml"
	mergeFreezeTests          = "test-" + "results/s"
)

// mergeFreezeAccepted says whether one changed path is a record of the sprint the freeze admits. idx is the
// story, "" when it is not known. The story file is judged by mergeFreezeStorySame, never here.
func mergeFreezeAccepted(sprint, mode, path, idx string) bool {
	if mergeFreezeLinkMode(mode) {
		return false
	}
	name := mergeFreezeName(path)
	switch path {
	case mergeFreezeImplementation + mergeFreezeStatusFile, mergeFreezePlanning + mergeFreezeStatusFile, "dev-report" + ".md":
		return true
	case mergeFreezeImplementation + "dev-s" + sprint + "-" + idx + ".md":
		return idx != ""
	}
	if rest, ok := strings.CutPrefix(path, mergeFreezeImplementation+"s"+sprint+"/dev-"); ok {
		stem, draft := strings.CutSuffix(rest, ".md.draft")
		if !draft {
			if stem, ok = strings.CutSuffix(rest, ".md"); !ok {
				return false
			}
		}
		return stem != "" && !strings.Contains(rest, "/") && (!draft || mode == "000000")
	}
	if rest, ok := strings.CutPrefix(path, mergeFreezePlanning+"s"+sprint+"/"); ok {
		const mark = "-repair-p"
		i := strings.LastIndex(rest, mark)
		if i < 0 || strings.HasPrefix(rest, mark) || strings.Contains(rest, "/") {
			return false
		}
		pass, ok := strings.CutSuffix(rest[i+len(mark):], ".md")
		return ok && mergeFreezeDigits(pass)
	}
	if rest, ok := strings.CutPrefix(path, mergeFreezeTests+sprint+"-"); ok {
		return rest != "" && rest[0] != '/' && name != "" && !mergeFreezeCollectable(name)
	}
	if strings.HasPrefix(path, mergePathReviews+"s"+sprint+"/") || strings.HasPrefix(path, mergeFreezeTests+sprint+"/") {
		return name != "" && !mergeFreezeCollectable(name)
	}
	return false
}

// mergeFreezeReadable says whether a path of gate 3's Check 7 read set may change: never a link or a submodule,
// and never the carry-over backlog, which tests read.
func mergeFreezeReadable(c mergeFreezeChange, reads map[string]bool) bool {
	return !mergeFreezeLinkMode(c.Mode) && mergeFreezeName(c.Path) != "carry-over-backlog"+".md" && reads[c.Path]
}

var (
	mergeFreezeDeferredACs = regexp.MustCompile(`^[ \t]*deferred_acs[ \t]*:`)
	mergeFreezeFence       = regexp.MustCompile("^ ? ? ?(```|~~~)")
	mergeFreezeHeading     = regexp.MustCompile(`^[ \t]*\**[ \t]*acceptance[ \t]+criteria[ \t]*\**[ \t]*:?[ \t]*\**[ \t]*$`)
	mergeFreezeBoldLabel   = regexp.MustCompile(`^[ \t]*\*\*[ \t]*acceptance[ \t]+criteria[ \t]*:?[ \t]*\*\*[ \t]*:?[ \t]*$`)
)

// mergeFreezeStoryLines is the part of a story file QA judged: the front matter's deferred_acs lines, each
// behind "D ", and the Acceptance Criteria section, each line behind "A ". The section opens at a heading of
// level 1 to 6 or a bold label whose whole text is that name, and ends at the next heading of the same or a
// shallower level. A line inside a code fence is content, never a heading.
func mergeFreezeStoryLines(data []byte) (out []string) {
	text := strings.TrimRight(strings.ReplaceAll(string(data), "\x00", ""), "\n")
	var (
		front, deferred, section bool
		fence                    byte // the open fence's character; 0 outside one
		fenceLen                 int
		heading, sectionLevel    int
	)
	for i, l := range strings.Split(text, "\n") {
		if i == 0 && l == "---" {
			front = true
			continue
		}
		if front {
			switch {
			case l == "---":
				front = false
			case mergeFreezeDeferredACs.MatchString(l), deferred && l != "" && strings.IndexByte(" \t-", l[0]) >= 0:
				deferred = true
				out = append(out, "D "+l)
			default:
				deferred = false
			}
			continue
		}
		if mergeFreezeFence.MatchString(l) {
			r := strings.TrimLeft(l, " ")
			n := len(r) - len(strings.TrimLeft(r, r[:1]))
			if fence == 0 {
				fence, fenceLen = r[0], n
			} else if r[0] == fence && n >= fenceLen && strings.Trim(r[n:], " \t") == "" {
				fence = 0
			}
			if section {
				out = append(out, "A "+l)
			}
			continue
		}
		if fence == 0 {
			if strings.HasPrefix(l, "#") {
				after := strings.TrimLeft(l, "#")
				heading = len(l) - len(after)
				if heading <= 6 && mergeFreezeHeading.MatchString(base.LowerASCII(after)) {
					section, sectionLevel = true, heading
				} else if section && heading <= sectionLevel {
					section = false
				}
			} else if mergeFreezeBoldLabel.MatchString(base.LowerASCII(l)) {
				section, sectionLevel = true, heading
				if heading == 0 {
					sectionLevel = 7
				}
			}
		}
		if section {
			out = append(out, "A "+l)
		}
	}
	return out
}

// mergeFreezeStorySame says whether two versions of a story file carry the same criteria and the same deferred
// ones. A pinned version with no criteria at all proves nothing, and is not the same as anything.
func mergeFreezeStorySame(pin, head []byte) bool {
	a, b := mergeFreezeStoryLines(pin), mergeFreezeStoryLines(head)
	criteria := false
	for _, l := range a {
		criteria = criteria || strings.HasPrefix(l, "A ")
	}
	return criteria && strings.Join(a, "\n") == strings.Join(b, "\n")
}

// mergeFreezeReadsRefusal is why Check 7's read set is unknown, from what the refusing verb printed.
func mergeFreezeReadsRefusal(printed string) string {
	const mark = "REFUSED: "
	i := strings.LastIndex(printed, mark)
	if i < 0 {
		return "7-reads failed with no REFUSED line"
	}
	line, _, _ := strings.Cut(printed[i:], "\n")
	return line
}

func mergeFreezeStoryText(head, pin string, c mergeFreezeChange) string {
	return fmt.Sprintf("HEAD %s is past the pinned sha %s and the story file %s (mode %s) changes its Acceptance Criteria section or deferred_acs", head, pin, c.Path, c.Mode)
}

// mergeFreezePathText names a changed path that is no record. unknown is why Check 7's read set is not known,
// "" when it is.
func mergeFreezePathText(head, pin, sprint string, c mergeFreezeChange, unknown string) string {
	text := fmt.Sprintf("HEAD %s is past the pinned sha %s and %s (mode %s) is no record of sprint %s", head, pin, c.Path, c.Mode, sprint)
	if unknown != "" {
		text += "; gate 3's Check 7 read set is unknown: " + unknown
	}
	return text
}

func mergeFreezeNotPastText(head, pin string) string {
	return fmt.Sprintf("HEAD %s does not descend from the pinned sha %s", head, pin)
}

func mergeFreezeCannotSayText(head, pin string, exit int) string {
	return fmt.Sprintf("git cannot say whether HEAD %s descends from the pinned sha %s (exit %d)", head, pin, exit)
}
