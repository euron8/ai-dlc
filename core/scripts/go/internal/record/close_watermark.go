package record

import (
	"errors"
	"io/fs"

	"ai-dlc/internal/base"
)

// CloseWatermarkName is the trunk audit's watermark under the output directory.
const CloseWatermarkName = ".audit-" + "watermark"

// CloseWatermarkPath is where the project's watermark is.
func CloseWatermarkPath(w base.World) string { return OutputPath(w, CloseWatermarkName) }

// CloseWatermarkRead reads the watermark. A file that is not there is the zero CloseWatermark and no error;
// one that is there and cannot be read is an error.
func CloseWatermarkRead(w base.World) (CloseWatermark, error) {
	data, err := w.FS.ReadFile(CloseWatermarkPath(w))
	if errors.Is(err, fs.ErrNotExist) {
		return CloseWatermark{}, nil
	}
	if err != nil {
		return CloseWatermark{}, err
	}
	return CloseWatermarkParse(data), nil
}

// CloseWatermarkWrite records sha. It writes nothing, and answers false, where the output directory does
// not exist: making it would make a project that never ran look like one that has.
func CloseWatermarkWrite(w base.World, sha string) (bool, error) {
	in, err := w.FS.Stat(OutputDir(w))
	if errors.Is(err, fs.ErrNotExist) || err == nil && !in.IsDir {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := w.FS.WriteFile(CloseWatermarkPath(w), CloseWatermarkText(sha), 0o644); err != nil {
		return false, err
	}
	return true, nil
}
