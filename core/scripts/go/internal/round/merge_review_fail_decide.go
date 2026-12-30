package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/shard"
)

// mergeReviewRow is one row of a per-AC table, whatever its result.
type mergeReviewRow struct {
	Line   int
	AC     string // the id the cell begins with, "" for none
	IDCell string // the whole cell, without `*` and backquotes
	Result string // the result cell, the same way, no blanks around it
	Odd    bool   // the row has another number of cells than the table's first
}

// mergeReviewFailRow is one row of the per-AC table whose result reads FAIL. AC is "-" for a cell with no id.
type mergeReviewFailRow struct {
	Line int
	AC   string
}

var (
	mergeReviewSectionRE = regexp.MustCompile(`^##?#?[ \t]`)
	mergeReviewRowRE     = regexp.MustCompile(`^[ \t]*\|`)
	mergeReviewRuleRE    = regexp.MustCompile(`^[ \t]*\|[ \t:|-]*$`)
	mergeReviewFailRE    = regexp.MustCompile(`^fail(ed)?([^a-z]|$)`)
	mergeReviewACRE      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*`)
	mergeReviewHandRE    = regexp.MustCompile(`^(parts|handover|handover-run):`)
)

// mergeReviewFailRows is the rows whose result reads FAIL.
func mergeReviewFailRows(data []byte) (out []mergeReviewFailRow) {
	for _, r := range mergeReviewRows(data) {
		if mergeReviewFailRE.MatchString(base.LowerASCII(r.Result)) {
			out = append(out, mergeReviewFailRow{Line: r.Line, AC: mergeReviewDash(r.AC)})
		}
	}
	return out
}

// mergeReviewRows reads the tables under a file's Acceptance Criteria heading, outside fences. A table's
// first row names its columns; a table with no `Result` or `Verdict` column is not read, and one with no `AC`
// column holds the ids in its first.
func mergeReviewRows(data []byte) []mergeReviewRow {
	width := func(cells []string) int {
		if n := len(cells) - 1; strings.Trim(cells[n], " \t") == "" {
			return n
		}
		return len(cells)
	}
	var (
		out                     []mergeReviewRow
		fence                   mergeReviewFence
		section, table          bool
		resultColumn, idsColumn int
		columns                 int
	)
	for i, line := range mergeReviewLines(data) {
		if fence.Skip(line) {
			continue
		}
		if mergeReviewSectionRE.MatchString(line) {
			section, table = mergeReviewCriteriaRE.MatchString(base.LowerASCII(line)), false
			continue
		}
		if !section {
			continue
		}
		if !mergeReviewRowRE.MatchString(line) {
			table = false
			continue
		}
		cells := strings.Split(line, "|") // cells[0] is what stands before the first bar
		if !table {
			table, resultColumn, idsColumn, columns = true, 0, 0, width(cells)
			for c := 1; c < len(cells); c++ {
				h := base.LowerASCII(strings.Trim(strings.ReplaceAll(cells[c], "*", ""), " \t"))
				if resultColumn == 0 && (h == "result" || h == "verdict") {
					resultColumn = c
				}
				if idsColumn == 0 && h == "ac" {
					idsColumn = c
				}
			}
			if idsColumn == 0 {
				idsColumn = 1
			}
			continue
		}
		if mergeReviewRuleRE.MatchString(line) || resultColumn == 0 {
			continue
		}
		plain := strings.NewReplacer("*", "", "`", "")
		row := mergeReviewRow{Line: i + 1, Odd: width(cells) != columns}
		if resultColumn < len(cells) {
			row.Result = strings.Trim(plain.Replace(cells[resultColumn]), " \t")
		}
		if idsColumn < len(cells) {
			row.IDCell = strings.Trim(plain.Replace(cells[idsColumn]), " \t")
			row.AC = mergeReviewACRE.FindString(row.IDCell)
		}
		out = append(out, row)
	}
	return out
}

// mergeReviewHoldsToken says whether id stands in s as a whole token: with no letter, digit or `.` beside it.
func mergeReviewHoldsToken(s, id string) bool {
	joined := func(i int) bool {
		if i < 0 || i >= len(s) {
			return false
		}
		c := s[i]
		return c == '.' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	}
	for i := 0; id != "" && i+len(id) <= len(s); i++ {
		if s[i:i+len(id)] == id && !joined(i-1) && !joined(i+len(id)) {
			return true
		}
	}
	return false
}

// mergeReviewNamesAC says whether a finding of the file names the acceptance criterion, in its heading or its
// body, outside fences. The `parts:`, `handover:` and `handover-run:` lines are not read.
func mergeReviewNamesAC(data []byte, id string) bool {
	var fence mergeReviewFence
	in, finding := false, false
	for _, line := range mergeReviewLines(data) {
		if fence.Skip(line) {
			continue
		}
		if strings.HasPrefix(line, "## ") {
			in, finding = mergeReviewFindingsRE.MatchString(line), false
			continue
		}
		if strings.HasPrefix(line, "#") {
			finding = in && strings.HasPrefix(line, "#### ")
		}
		if mergeReviewHandRE.MatchString(line) {
			continue
		}
		if finding && mergeReviewHoldsToken(line, id) {
			return true
		}
	}
	return false
}

// mergeReviewFailGate holds the per-AC table of a QA file to the verdict and the findings: a FAIL row needs an
// id, the verdict NEEDS_REWORK, and a finding of one of the given files that names the id. path and owner are
// the table file's. critical and important are the containers' names, "" for a role file that declares none.
func mergeReviewFailGate(table []byte, path, owner, verdict, critical, important string, findings [][]byte) *mergeReviewRefusal {
	if critical == "" {
		critical = "Critical"
	}
	if important == "" {
		important = "Important"
	}
	for _, row := range mergeReviewFailRows(table) {
		at, ac := fmt.Sprintf("%s:%d", path, row.Line), row.AC
		if ac == "-" {
			return mergeReviewRefuse(owner, at+" is a per-AC row reading FAIL whose AC cell carries no AC id; begin the cell with the AC's id")
		}
		if verdict != "NEEDS_REWORK" {
			return mergeReviewRefuse(owner, at+" per-AC row "+ac+" reads FAIL but the QA verdict is "+verdict+"; a FAIL row is an unmet acceptance criterion. Either set NEEDS_REWORK in the file that owns the failure, backed by a '#### ' finding naming "+ac+" under '### "+critical+"' or '### "+important+"', or correct the row with the evidence that "+ac+" passes")
		}
		named := false
		for _, f := range findings {
			if named = mergeReviewNamesAC(f, ac); named {
				break
			}
		}
		if !named {
			return mergeReviewRefuse(owner, at+" per-AC row "+ac+" reads FAIL but no '#### ' finding names "+ac+"; a FAIL row is backed by a finding. File one naming "+ac+" where its cause is owned -- a part shard under its own ordinal, a cross shard under a 'parts:' set it owns ("+mergeCommand(shard.PartCrossOwnerVerb)+"), or name "+ac+" in the finding the owning shard already carries -- or correct the row with the evidence that "+ac+" passes")
		}
	}
	return nil
}
