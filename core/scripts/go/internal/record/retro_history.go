package record

import (
	"bytes"
	"fmt"

	"ai-dlc/internal/base"
)

// RetroHistReadings reads an operator history as DecHistRead does, once for each way its lines can be read. A
// line that holds a NUL counts whole in the first list and up to the NUL, as the shell reads it, in the second;
// the two can place an entry's ends differently, so a caller asks both. Without a NUL there is one list.
func RetroHistReadings(w base.World, path string) ([]DecHistList, error) {
	listed, err := w.FS.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%s cannot be read: %w", base.ShownName(path), err)
	}
	var other []byte
	beside, isAnswers := decHistBeside(path)
	if beside != "" {
		if other, err = decHistOptional(w, beside); err != nil {
			return nil, err
		}
	}
	lists := []DecHistList{DecHistParse(listed, other, isAnswers)}
	if bytes.IndexByte(listed, 0) < 0 && bytes.IndexByte(other, 0) < 0 {
		return lists, nil
	}
	requests, answers := []byte(nil), other
	if isAnswers {
		requests, answers = other, nil
	}
	recs := decHistRecordsBy(decSeen, requests, answers, listed, nil)
	seen := decHistEntries(recs)
	for i := range seen {
		seen[i].Heading = decSeen(seen[i].Heading) // what the shell names the message by
	}
	return append(lists, DecHistList{Entries: seen, Whole: true}), nil
}
