package update

import (
	"errors"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestLedgerTextOK(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, doc string
		want      error
	}{
		{"text", "## PC-S1-A \u2014 \u00e9\n", nil},
		{"empty", "", nil},
		{"a byte-order mark", "\ufeff## PC-S1-A\n", errLedgerMark},
		{"a NUL", "## PC-S1-A\x00\n", errLedgerNUL},
		{"a byte that is not UTF-8", "## PC-S1-A\xff\n", errLedgerNotText},
		{"a character cut short", "## PC-S1-A \xc3", errLedgerNotText},
	} {
		if err := ledgerTextOK([]byte(c.doc)); !errors.Is(err, c.want) || (err == nil) != (c.want == nil) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
}
