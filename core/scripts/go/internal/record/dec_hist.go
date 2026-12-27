package record

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"ai-dlc/internal/base"
)

// decHistBeside is the second history that stands beside one of the two, by the file's name; "" for any
// other file.
func decHistBeside(path string) (other string, listedIsAnswers bool) {
	switch filepath.Base(path) {
	case HistoryRequestsName:
		return besideAsNamed(path, HistoryAnswersName), false
	case HistoryAnswersName:
		return besideAsNamed(path, HistoryRequestsName), true
	}
	return "", false
}

// decHistOptional reads a file that may be absent: nil for no file, an error for one that cannot be read.
func decHistOptional(w base.World, path string) ([]byte, error) {
	b, err := w.FS.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s cannot be read: %w", base.ShownName(path), err)
	}
	if b == nil {
		b = []byte{}
	}
	return b, nil
}

// DecHistRead reads an operator history as its entries, by the shell program's reading (DecHistParse). The file must
// be there and readable, and so must the second history where it exists; otherwise the list is not whole and the error
// says which file.
func DecHistRead(w base.World, path string) (DecHistList, error) {
	return decHistReadBy(decHistAsShell, w, path)
}

// DecHistReadBytes is DecHistRead with every line taken whole and only equal bytes taken for a quote. It is for a check
// whose shell program reads the history without that quote reader: an entry left out as a quote could be the one that
// refuses there.
func DecHistReadBytes(w base.World, path string) (DecHistList, error) {
	return decHistReadBy(decHistAsBytes, w, path)
}

func decHistReadBy(by decHistReading, w base.World, path string) (DecHistList, error) {
	listed, err := w.FS.ReadFile(path)
	if err != nil {
		return DecHistList{}, fmt.Errorf("%s cannot be read: %w", base.ShownName(path), err)
	}
	var other []byte
	beside, isAnswers := decHistBeside(path)
	if beside != "" {
		if other, err = decHistOptional(w, beside); err != nil {
			return DecHistList{}, err
		}
	}
	return DecHistList{Entries: decHistEntries(decHistListed(by, listed, other, isAnswers)), Whole: true}, nil
}
