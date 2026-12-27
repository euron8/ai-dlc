package checks

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// artifacts is table 7.
//
// Every planning artifact the story names at head is there at head. One that is not is missing when base holds it;
// else it is let off when the lead checkout's HEAD holds it, or when a deferred acceptance criterion is to produce
// it. An architecture document and the PRD are there, and the architecture is not older than the PRD unless the
// sprint has an architecture document of its own. The story, and every story file of the sprint in the lead
// checkout, is some entry's file in that checkout's sprint status.
func (c tablesCommits) artifacts() (v tablesVerdict, refused string) {
	lead, err := base.PhysicalPath(c.w.FS, c.w.Cwd, c.ask.LeadRoot+"/.")
	if err != nil {
		return v, "table 7: --lead-root " + c.ask.LeadRoot + " is not a directory that can be entered"
	}
	if no := tablesUTF8(c.story, c.text); no != "" {
		return v, no
	}
	refs, open := tablesRefs(c.story, c.text)
	if open != 0 {
		return tablesVerdict{Word: "FAIL", Examined: 1, Evidence: fmt.Sprintf("%s:%d", c.story, open),
			Message: fmt.Sprintf("a fence opened at line %d is never closed", open)}, ""
	}
	arch, no := c.arch()
	if no != "" {
		return v, no
	}

	held, absent, ok := c.there(c.top, c.head, refs)
	if !ok {
		return v, "git does not say which of the story's references are at " + c.head
	}
	gone, never, ok := c.there(c.top, c.base, absent)
	if !ok {
		return v, "git does not say which of the story's references are at " + c.base
	}
	atLead, open3, ok := c.there(lead, "HEAD", never)
	if !ok { // no answer lets nothing off
		atLead, open3 = nil, never
	}
	declared, err := record.StoriesDeclared(c.w)
	if err != nil {
		return v, "table 7: the declared stories directory: " + err.Error()
	}
	stories := declared.Dir(c.ask.SprintNo)
	made := tablesProduced(c.text, c.ask.SprintNo, stories, open3)
	missing := append(slices.Clone(gone), tablesWithout(open3, made)...)
	slices.Sort(missing)

	var why []string
	found := len(held) + len(atLead)
	if found == 0 {
		why = append(why, "empty-referenced-set")
	}
	if len(missing) > 0 {
		why = append(why, "missing="+strings.Join(missing, ","))
	}
	stale, no := c.stale(arch)
	if no != "" {
		return v, no
	}
	if stale != "" {
		why = append(why, stale)
	}

	entries, err := record.SprintStories(c.w, lead, true)
	if err != nil {
		return v, "table 7: the sprint status under " + lead + ": " + err.Error()
	}
	var files []string
	for _, e := range entries {
		if e.Resolved != "" {
			files = append(files, e.Resolved)
		}
	}
	if !slices.Contains(files, c.story) {
		why = append(why, "story-not-in-sprint-status")
	}
	siblings, no := c.siblings(lead, stories)
	if no != "" {
		return v, no
	}
	if tablesStoryPlace(declared.Template, declared.Slot, c.story) && !slices.Contains(siblings, c.story) {
		return v, fmt.Sprintf("%s is not among the story files of sprint %s under %s", c.story, c.ask.SprintNo, lead)
	}
	if loose := tablesWithout(siblings, files); len(loose) > 0 {
		for i, p := range loose {
			loose[i] = p[strings.LastIndex(p, "/")+1:]
		}
		why = append(why, "story-files-without-entry="+strings.Join(loose, ","))
	}

	v.Examined = found + len(arch) + len(entries)
	if len(why) > 0 {
		v.Word, v.Message = "FAIL", strings.Join(why, " ")
		return v, ""
	}
	v.Word, v.Message = "PASS", fmt.Sprintf("refs=%d architecture=%d entries=%d", found, len(arch), len(entries))
	if len(atLead) > 0 {
		v.Message += fmt.Sprintf(" lead=%d", len(atLead))
	}
	if len(made) > 0 {
		v.Message += fmt.Sprintf(" produced=%d", len(made))
	}
	return v, ""
}

// stale is what is wrong with the architecture documents and the PRD at head, "" for nothing.
func (c tablesCommits) stale(arch []string) (why, refused string) {
	if len(arch) == 0 {
		return "no-architecture-doc", ""
	}
	prd, _, ok := c.there(c.top, c.head, []string{tablesPRD})
	if !ok {
		return "", "git does not say whether the PRD is at " + c.head
	}
	if len(prd) == 0 {
		return "no-prd", ""
	}
	if slices.ContainsFunc(arch, func(p string) bool { return strings.HasPrefix(p, tablesPlanning+"/s"+c.ask.SprintNo+"/") }) {
		return "", ""
	}
	ta, no := c.changed(arch)
	if no != "" {
		return "", no
	}
	tp, no := c.changed(prd)
	if no != "" {
		return "", no
	}
	if ta < tp {
		return fmt.Sprintf("stale=arch:%d<prd:%d", ta, tp), ""
	}
	return "", ""
}

// changed is when a commit on head's history last changed one of the paths, in seconds.
func (c tablesCommits) changed(paths []string) (at int64, refused string) {
	out, no := c.git(append([]string{"log", "-1", "--format=%ct", c.head, "--"}, paths...)...)
	if no != "" {
		return 0, no
	}
	at, err := strconv.ParseInt(carriedFirst(out), 10, 64)
	if err != nil {
		return 0, "git does not say when " + strings.Join(paths, " ") + " last changed"
	}
	return at, ""
}
