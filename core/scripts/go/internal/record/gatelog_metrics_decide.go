package record

import (
	"encoding/json"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// GatelogMetric is one row of the gate metrics ledger: one check of one gate run.
type GatelogMetric struct {
	V           int             `json:"v"`
	Sprint      int             `json:"sprint"`
	Gate        string          `json:"gate"`
	Phase       string          `json:"phase"`
	TS          string          `json:"ts"`
	SHA         string          `json:"sha"`
	Catalog     string          `json:"catalog"`
	Check       string          `json:"check"`
	Title       string          `json:"title"`
	Verdict     string          `json:"verdict"`
	DefectClass *string         `json:"defect_class"`
	Evidence    json.RawMessage `json:"evidence"`
	TokSlice    int             `json:"tok_slice"`
	WaiverID    *string         `json:"waiver_id,omitempty"`
	// SuppressedBy is the SUPPRESSED entries a failure was let through under; none on any other row, and none on
	// a row written before gates recorded them.
	SuppressedBy []GatelogCover `json:"suppressed_by,omitempty"`
	// Story is the index of the one story a gate 3 judged; "" at every other gate, and on a row written before
	// gates recorded it.
	Story string `json:"story,omitempty"`
}

// GatelogMetricsParse reads the ledger's bytes: every row in file order. A line that is not a JSON object is
// skipped and counted, and the read goes on; a blank line is neither.
func GatelogMetricsParse(data []byte) (rows []GatelogMetric, skipped int) {
	for _, l := range splitLines(data) {
		if base.TrimSpaceC(l) == "" {
			continue
		}
		var m GatelogMetric
		// the whole line must be one object: text after the object makes the line a bad one
		if !strings.HasPrefix(base.TrimSpaceC(l), "{") || json.Unmarshal([]byte(l), &m) != nil {
			skipped++
			continue
		}
		rows = append(rows, m)
	}
	return rows, skipped
}

var gatelogTSRE = regexp.MustCompile(`"ts" *: *"([^"]*)"`)

// GatelogMetricsLastTS is the time the previous gate wrote: the "ts" of the LAST line in file order that
// carries one, never the greatest. "" when no line carries one. A line is read as text, so a row that is
// otherwise damaged still answers. It ends at a NUL, as awk ends it: a later time would hide a decision.
func GatelogMetricsLastTS(data []byte) string {
	last := ""
	for _, l := range splitLines(data) {
		if m := gatelogTSRE.FindStringSubmatch(decSeen(l)); m != nil {
			last = m[1]
		}
	}
	return last
}
