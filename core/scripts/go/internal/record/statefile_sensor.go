package record

import (
	"errors"
	"io/fs"

	"ai-dlc/internal/base"
)

// StatefileSensorPath is the context sensor's own state. Recovery removes it after a compaction.
func StatefileSensorPath(w base.World) string { return OutputPath(w, ".context-sensor-state") }

// StatefileSensorRead reads the sensor's state; ok is false when there is none.
func StatefileSensorRead(w base.World) (s StatefileSensor, ok bool, err error) {
	data, err := w.FS.ReadFile(StatefileSensorPath(w))
	if errors.Is(err, fs.ErrNotExist) {
		return StatefileSensor{}, false, nil
	}
	if err != nil {
		return StatefileSensor{}, false, err
	}
	return StatefileSensorParse(data), true, nil
}

// StatefileSensorWrite replaces the sensor's state.
func StatefileSensorWrite(w base.World, s StatefileSensor) error {
	data, err := StatefileSensorRender(s)
	if err != nil {
		return err
	}
	if err := w.FS.Mkdir(OutputDir(w), 0o755); err != nil {
		return err
	}
	return w.FS.WriteFile(StatefileSensorPath(w), data, 0o644)
}
