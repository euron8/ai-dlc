package record_test

import (
	"errors"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

// The declaration is text, and its keys are the declared ones letter for letter.
func TestStatefileSchemaKeys(t *testing.T) {
	for _, c := range []struct {
		from, to string
		good     bool
	}{
		{`"reason":"r"`, `"reason":"r"`, true},
		{`"reason":"r"`, `"reason":"` + "\u00e9" + `"`, true},
		{`"reason":"r"`, `"reason":"` + "\xff" + `"`, false},
		{`"root":`, `"Mode":"x","root":`, true},
		{`"root":`, `"Root":`, false},
		{`"root":`, `"root":"outdir","ROOT":`, false},
		{`"transient":false`, `"Transient":false`, false},
		{`"transient":false`, `"tran\u0053ient":false`, false},
		{`"transient":false`, `"tran` + "\u017f" + `ient":false`, false},
		{`"block_begin":`, `"bloc` + "\u212a" + `_begin":`, false},
		{`"ledgers":[{"name":`, `"ledgers":[{"Name":`, false},
		{`"pattern":`, `"Pattern":`, false},
	} {
		text := strings.Replace(statefileSchemaGood, c.from, c.to, 1)
		_, err := record.StatefileSchemaParse([]byte(text))
		if c.good && err != nil || !c.good && !errors.Is(err, record.StatefileMalformed) {
			t.Errorf("%s for %s: %v", c.to, c.from, err)
		}
	}
}
