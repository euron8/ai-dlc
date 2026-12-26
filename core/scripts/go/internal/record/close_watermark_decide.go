package record

import "ai-dlc/internal/base"

// CloseWatermark is the trunk audit's record of how far it got. Present is false for a file that is not
// there or holds nothing; Ref is the first line without the blanks around it, and may be empty in a file
// that holds only blanks.
type CloseWatermark struct {
	Present bool
	Ref     string
}

// CloseWatermarkParse reads the file's bytes.
func CloseWatermarkParse(data []byte) CloseWatermark {
	if len(data) == 0 {
		return CloseWatermark{}
	}
	s := CloseTextLines(string(data))[0]
	return CloseWatermark{Present: true, Ref: base.TrimSpaceC(s)}
}

// CloseWatermarkText is the file that records sha.
func CloseWatermarkText(sha string) []byte { return []byte(sha + "\n") }
