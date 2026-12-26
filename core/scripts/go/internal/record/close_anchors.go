package record

import (
	"errors"
	"io/fs"

	"ai-dlc/internal/base"
)

// CloseAnchorsName is the anchors file's name under the output directory.
const CloseAnchorsName = "audit-" + "anchors.md"

// CloseAnchorsPath is where the project's anchors file is.
func CloseAnchorsPath(w base.World) string { return OutputPath(w, CloseAnchorsName) }

// CloseAnchorsSchemaPath is where the anchors schema is in the World's tree.
func CloseAnchorsSchemaPath(w base.World) (string, error) {
	p, ok := OursPath(w, "core/schemas/audit-anchors.json")
	if !ok {
		return "", errors.New("the anchors schema has no place in this layout")
	}
	return p, nil
}

// CloseAnchorsLoadSchema reads the anchors schema of the World's tree. A schema that is missing, cannot be
// read or is not well formed is an error: there is no built-in copy.
func CloseAnchorsLoadSchema(w base.World) (CloseAnchorsSchema, error) {
	p, err := CloseAnchorsSchemaPath(w)
	if err != nil {
		return CloseAnchorsSchema{}, err
	}
	data, err := w.FS.ReadFile(p)
	if err != nil {
		return CloseAnchorsSchema{}, err
	}
	s, err := CloseAnchorsParseSchema(data)
	if err != nil {
		return CloseAnchorsSchema{}, errors.New(base.ShownName(p) + ": " + err.Error())
	}
	return s, nil
}

// CloseAnchorsRead reads an anchors file; a relative path is taken where the caller stands. found is false,
// with no error, for a file that is not there. A file that is there and cannot be read, or is not valid
// text, is an error.
func CloseAnchorsRead(w base.World, path, label string) (doc CloseAnchorsDoc, found bool, err error) {
	data, err := w.FS.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return CloseAnchorsDoc{}, false, nil
	}
	if err != nil {
		return CloseAnchorsDoc{}, false, err
	}
	text, err := CloseAnchorsText(data)
	if err != nil {
		return CloseAnchorsDoc{}, false, errors.New(base.ShownName(path) + ": " + err.Error())
	}
	return CloseAnchorsParse(text, label), true, nil
}

// CloseAnchorsAppend adds one record to the end of an anchors file that exists, in one write, opening it
// on a line of its own. It never makes the file.
func CloseAnchorsAppend(w base.World, path, record string) error {
	data, err := w.FS.ReadFile(path)
	if err != nil {
		return err
	}
	return w.FS.Append(path, []byte(CloseAnchorsAppendText(data, record)), 0o644)
}
