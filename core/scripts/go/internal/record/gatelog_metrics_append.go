package record

import "ai-dlc/internal/base"

// GatelogMetricsAppend adds one gate run's rows to the metrics ledger, all in one append. No rows write
// nothing. Whether this run's rows are there already is the caller's question, answered by GatelogMetricsRead.
func GatelogMetricsAppend(w base.World, rows []GatelogMetric) error {
	data, err := GatelogMetricsLines(rows)
	if err != nil || len(data) == 0 {
		return err
	}
	return ledgerAppend(w, GatelogMetricsPath(w), data)
}
