package update

import (
	"bytes"
	"errors"
	"unicode/utf8"
)

var errLedgerNotText = errors.New("is not UTF-8 text")

// ledgerTextOK refuses a ledger that is not plain text. Its entries cannot be told apart for certain, and an
// entry that is missed is neither re-verified nor kept whole by a rotation.
func ledgerTextOK(doc []byte) error {
	switch {
	case bytes.IndexByte(doc, 0) >= 0:
		return errLedgerNUL
	case bytes.HasPrefix(doc, ledgerMark):
		return errLedgerMark
	case !utf8.Valid(doc):
		return errLedgerNotText
	}
	return nil
}
