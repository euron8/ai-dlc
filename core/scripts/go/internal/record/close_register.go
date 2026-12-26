package record

import (
	"errors"

	"ai-dlc/internal/base"
)

// CloseRegisterName is the layer-adjudication register's place under the output directory.
const CloseRegisterName = "ai-dlc-update/" + "layer-adjudication-register.jsonl"

// errCloseRegisterKind is the answer for a path that leads to something other than a plain file.
var errCloseRegisterKind = errors.New("not a regular file")

// CloseRegisterPath is where the project's layer-adjudication register is.
func CloseRegisterPath(w base.World) string { return OutputPath(w, CloseRegisterName) }

// CloseRegisterRead reads a register at an absolute path. A register that is not there, that is no regular
// file, that cannot be read or that is not UTF-8 throughout is an error, never an empty register.
func CloseRegisterRead(w base.World, path string) ([]CloseRegisterRow, error) {
	in, err := w.FS.Stat(path)
	if err != nil {
		return nil, err
	}
	if !in.IsRegular {
		return nil, errCloseRegisterKind
	}
	data, err := w.FS.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return CloseRegisterParse(data)
}
