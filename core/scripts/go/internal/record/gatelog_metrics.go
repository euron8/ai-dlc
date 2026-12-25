package record

import (
	"errors"
	"io/fs"

	"ai-dlc/internal/base"
)

// GatelogMetricsRel is the gate metrics ledger, under the state directory.
const GatelogMetricsRel = "implementation-artifacts/gate-metrics.jsonl"

// GatelogMetricsPath is the gate metrics ledger of the World's project.
func GatelogMetricsPath(w base.World) string { return OutputPath(w, GatelogMetricsRel) }

// GatelogMetricsRead returns every row in file order and how many lines were skipped. A missing ledger is no
// rows and no error; one that cannot be read is an error.
func GatelogMetricsRead(w base.World) (rows []GatelogMetric, skipped int, err error) {
	data, err := w.FS.ReadFile(GatelogMetricsPath(w))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	rows, skipped = GatelogMetricsParse(data)
	return rows, skipped, nil
}

// GatelogMetricsLastTime is the "ts" of the last row in file order; "" when there is no ledger or no row
// carries one. A ledger that is there and cannot be read is an error.
func GatelogMetricsLastTime(w base.World) (string, error) {
	data, err := w.FS.ReadFile(GatelogMetricsPath(w))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return GatelogMetricsLastTS(data), nil
}
