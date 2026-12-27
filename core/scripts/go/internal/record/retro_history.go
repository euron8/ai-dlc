package record

import (
	"fmt"

	"ai-dlc/internal/base"
)

// RetroHistReadings reads an operator history once for each way its lines can be read: whole and by their bytes, and
// then as the shell and DecHistRead read them, where a line ends at a NUL and a copy with a number written another way
// is a quote too. The two can place an entry's ends differently, so a caller asks both.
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
	read := func(by decHistReading) DecHistList {
		entries := decHistEntries(decHistListed(by, listed, other, isAnswers))
		for i := range entries {
			entries[i].Heading = by.seen(entries[i].Heading) // what that reading names the message by
		}
		return DecHistList{Entries: entries, Whole: true}
	}
	return []DecHistList{read(decHistAsBytes), read(decHistAsShell)}, nil
}
