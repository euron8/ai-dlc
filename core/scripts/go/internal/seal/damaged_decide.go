package seal

import (
	"bytes"
	"encoding/json"
	"io"

	"ai-dlc/internal/record"
)

// The reading of a write ledger that is not one JSON object a line. ledger refuses such a file, and nothing is
// attested from it; what is read here only says that a file's bytes are not the ones a program wrote.

// damagedStream is the sha256 of one program's newest row per path in a ledger read as a run of JSON values, however
// they stand on its lines; a value that is no object is passed over. ok is false when the bytes are no such run.
func damagedStream(data []byte, program string) (rows map[string]string, ok bool) {
	rows = map[string]string{}
	d := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	for {
		var one json.RawMessage
		if err := d.Decode(&one); err != nil {
			return rows, err == io.EOF
		}
		var row map[string]json.RawMessage
		if json.Unmarshal(one, &row) != nil {
			continue
		}
		text := func(key string) (s string) {
			_ = json.Unmarshal(row[key], &s)
			return s
		}
		if text("kind") == record.ArtifactKindSeal && text("actor") == ProgramActor+program {
			rows[text("path")] = text("sha256")
		}
	}
}

// damagedRows reads a ledger as a run of JSON values or, when it is none, line by line: rows is the program's newest
// row per path over the lines that are such a run, and lost is every other line that is not blank.
func damagedRows(data []byte, program string) (rows map[string]string, lost [][]byte) {
	if rows, ok := damagedStream(data, program); ok {
		return rows, nil
	}
	rows = map[string]string{}
	for _, line := range bytes.Split(data, []byte("\n")) {
		one, ok := damagedStream(line, program)
		if !ok {
			lost = append(lost, line)
			continue
		}
		for path, sha := range one {
			rows[path] = sha
		}
	}
	return rows, lost
}

// damagedNames says whether a line that could not be read may name a file: the name stands on it after a slash or a
// quote, or the line writes a character behind a backslash (other than a slash), which could spell any name.
func damagedNames(lost [][]byte, name string) bool {
	for _, line := range lost {
		if bytes.Contains(line, []byte("/"+name)) || bytes.Contains(line, []byte("\""+name)) {
			return true
		}
		for i, c := range line {
			if c == '\\' && (i+1 == len(line) || line[i+1] != '/') {
				return true
			}
		}
	}
	return false
}
