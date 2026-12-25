package record

import "ai-dlc/internal/base"

// TranscriptRead reads the session transcript at path: its lines under opt, and how many lines were not a JSON
// object. A transcript that is missing is an error wrapping fs.ErrNotExist, never "no lines". A tail that
// falls inside one long line holds no line; the caller asks again with a larger one.
func TranscriptRead(w base.World, path string, opt TranscriptOptions) (lines []TranscriptLine, skipped int, err error) {
	var data []byte
	if opt.Tail > 0 {
		data, err = w.FS.ReadTail(path, opt.Tail)
	} else {
		data, err = w.FS.ReadFile(path)
	}
	if err != nil {
		return nil, 0, err
	}
	lines, skipped = TranscriptParse(data, opt)
	return lines, skipped, nil
}
