package record

import (
	"strconv"
	"strings"
	"testing"
)

// A route line whose files field would not print on one line is refused on one line; an ordinary refusal reads as
// before.
func TestJoinPartitionFilesQuoted(t *testing.T) {
	t.Parallel()
	for files, want := range map[string]string{
		"a\x01b":  "the files field " + strconv.Quote("a\x01b") + " holds a character that does not print on one line",
		"/x":      "the files field '/x' holds an absolute path or a '..'",
		"/x\x01y": "the files field '" + strconv.Quote("/x\x01y") + "' holds an absolute path or a '..'",
	} {
		rows, faults := JoinPartitionValidate("r.tsv", []byte(JoinPartitionHeader+"\nserial\t1.md#a\t"+files+"\n"))
		if len(rows) != 0 || len(faults) != 1 || faults[0].Kind != JoinPartitionBadFiles || faults[0].Text != "r.tsv:2: "+want || strings.ContainsRune(faults[0].Text, 1) {
			t.Errorf("%q: %+v %+v", files, rows, faults)
		}
	}
}
