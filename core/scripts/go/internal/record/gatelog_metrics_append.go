package record

import (
	"path/filepath"

	"ai-dlc/internal/base"
)

// GatelogMetricsAppend adds one gate run's rows to the metrics ledger, all in one append. No rows write
// nothing. Whether this run's rows are there already is the caller's question, answered by GatelogMetricsRead.
func GatelogMetricsAppend(w base.World, rows []GatelogMetric) error {
	data, err := GatelogMetricsLines(rows)
	if err != nil || len(data) == 0 {
		return err
	}
	p := GatelogMetricsPath(w)
	if err := w.FS.Mkdir(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return w.FS.Append(p, data, 0o644)
}
