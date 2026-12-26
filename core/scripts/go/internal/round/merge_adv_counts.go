package round

import (
	"fmt"

	"ai-dlc/internal/base"
)

// MergeAdvBodyCount is how many CRITICAL and MAJOR findings a pass file's body heads.
type MergeAdvBodyCount struct {
	File            string
	Critical, Major int
}

// Line is the counts as printed, with no newline.
func (c MergeAdvBodyCount) Line() string {
	return fmt.Sprintf("%s\t%d\t%d", c.File, c.Critical, c.Major)
}

// mergeAdvCountsOf counts a parsed file's findings of the two severities that block.
func mergeAdvCountsOf(p MergeAdvParsed) (critical, major int) {
	for _, f := range p.Findings {
		switch f.Severity {
		case "CRITICAL":
			critical++
		case "MAJOR":
			major++
		}
	}
	return critical, major
}

// MergeAdvBodyCounts counts the finding headings of each file. At a file that cannot be read it stops, with
// the counts of the files before it and an error that names it.
func MergeAdvBodyCounts(w base.World, files []string) ([]MergeAdvBodyCount, error) {
	if len(files) == 0 {
		return nil, fmt.Errorf("no pass file was named")
	}
	var out []MergeAdvBodyCount
	for _, f := range files {
		data, ok, err := mergeAdvPlaceRead(w, f)
		if err != nil {
			return out, fmt.Errorf("%s cannot be read: %v", f, err)
		}
		if !ok {
			return out, fmt.Errorf("%s is not a readable file; pass existing pass files", f)
		}
		c, m := mergeAdvCountsOf(mergeAdvHdrParse(data, "stories", ""))
		out = append(out, MergeAdvBodyCount{File: f, Critical: c, Major: m})
	}
	return out, nil
}
