package round

import (
	"reflect"
	"strings"
	"testing"
)

func TestWaitArgsRead(t *testing.T) {
	o, refusal := waitArgs(WaitVerb, []string{"a.md", WaitResetFlag, WaitSinceFlag, "2030-01-02T03:04:05Z", WaitDispatchFlag, "d1",
		"b c.md", WaitDispatchFlag, "d2", WaitProgressPathFlag, "p", WaitProgressPathFlag, "q", WaitOwnJobFlag})
	want := waitOptions{Paths: []string{"a.md", "b c.md"}, Reset: true, Since: "2030-01-02T03:04:05Z", Dispatch: []string{"d1", "d2"},
		ProgressPaths: []string{"p", "q"}, OwnJob: true}
	if refusal != "" || !reflect.DeepEqual(o, want) {
		t.Errorf("%q %+v", refusal, o)
	}
	o, refusal = waitArgs(WaitStatusVerb, []string{WaitCompleteFlag, WaitShardHeaderFlag, WaitHeaderElicitation, "a.md"})
	if refusal != "" || !reflect.DeepEqual(o, waitOptions{Paths: []string{"a.md"}, Complete: true, ShardHeader: WaitHeaderElicitation}) {
		t.Errorf("%q %+v", refusal, o)
	}
}

// Each row is refused with its word in the refusal, and the row's near twin is taken.
func TestWaitArgsRefuse(t *testing.T) {
	for _, c := range []struct{ name, verb, bad, word, good string }{
		{"no path", WaitVerb, WaitCompleteFlag, "at least one", WaitCompleteFlag + ",a"},
		{"no argument", WaitVerb, "", "is empty", "a"},
		{"blank path", WaitVerb, "a, \t", "blank", "a, \tb"},
		{"no-break blank path", WaitVerb, "\u00a0\u3000", "blank", "\u00a0b"},
		{"line end in a path", WaitVerb, "a\nb", "separate", "a b"},
		{"bar in a path", WaitVerb, "a|b", "separate", "a b"},
		{"unknown option", WaitVerb, "a,--quiet", "unknown option", "a,quiet"},
		{"help", WaitVerb, "--help", "unknown option", "help"},
		{"other case", WaitVerb, "a,--Complete", "unknown option", "a," + WaitCompleteFlag},
		{"since with no value", WaitVerb, "a," + WaitSinceFlag, "needs a value", "a," + WaitSinceFlag + ",7"},
		{"since empty", WaitVerb, "a," + WaitSinceFlag + ",", "needs a value", "a," + WaitSinceFlag + ",0"},
		{"since no instant", WaitVerb, "a," + WaitSinceFlag + ",7s", "neither", "a," + WaitSinceFlag + ",7"},
		{"since too large", WaitVerb, "a," + WaitSinceFlag + ",99999999999999999999", "neither", "a," + WaitSinceFlag + ",9999999999"},
		{"since twice", WaitVerb, "a," + WaitSinceFlag + ",7," + WaitSinceFlag + ",7", "twice", "a," + WaitSinceFlag + ",7"},
		{"dispatch with no value", WaitVerb, "a," + WaitDispatchFlag, "needs a value", "a," + WaitDispatchFlag + ",d"},
		{"dispatch before an option", WaitVerb, "a," + WaitDispatchFlag + "," + WaitCompleteFlag, "needs a value", "a," + WaitDispatchFlag + ",d," + WaitCompleteFlag},
		{"two ids in one", WaitVerb, "a," + WaitDispatchFlag + ",d e", "one id", "a," + WaitDispatchFlag + ",d," + WaitDispatchFlag + ",e"},
		{"progress blank", WaitVerb, "a," + WaitProgressPathFlag + ", ", "blank", "a," + WaitProgressPathFlag + ",p"},
		{"header with no value", WaitVerb, "a," + WaitCompleteFlag + "," + WaitShardHeaderFlag, "needs a value", "a," + WaitCompleteFlag},
		{"header of no axis", WaitVerb, "a," + WaitCompleteFlag + "," + WaitShardHeaderFlag + ",Convergence", "takes", "a," + WaitCompleteFlag + "," + WaitShardHeaderFlag + ",convergence"},
		{"header twice", WaitVerb, "a," + WaitCompleteFlag + "," + WaitShardHeaderFlag + ",convergence," + WaitShardHeaderFlag + ",convergence", "twice", "a," + WaitCompleteFlag + "," + WaitShardHeaderFlag + ",convergence"},
		{"header alone", WaitVerb, "a," + WaitShardHeaderFlag + ",convergence", "only with", "a," + WaitCompleteFlag + "," + WaitShardHeaderFlag + ",convergence"},
		{"header with repair", WaitVerb, "a," + WaitCompleteRepairFlag + "," + WaitShardHeaderFlag + ",convergence", "only with", "a," + WaitCompleteRepairFlag},
		{"both closings", WaitVerb, "a," + WaitCompleteFlag + "," + WaitCompleteRepairFlag, "one closing line", "a," + WaitCompleteRepairFlag},
		{"closing and progress", WaitVerb, "a," + WaitCompleteFlag + "," + WaitProgressPathFlag + ",p", "evidence", "a," + WaitProgressPathFlag + ",p"},
		{"repair closing and progress", WaitVerb, "a," + WaitCompleteRepairFlag + "," + WaitProgressPathFlag + ",p", "evidence", "a," + WaitProgressPathFlag + ",p"},
		{"header in a repair directory", WaitVerb, "x/1-repair//2.md/," + WaitCompleteFlag + "," + WaitShardHeaderFlag + ",convergence", "'1-repair'", "x-repair/1/2.md," + WaitCompleteFlag + "," + WaitShardHeaderFlag + ",convergence"},
		{"header in a repair part", WaitVerb, "x/1-repair-p2/2.md," + WaitCompleteFlag + "," + WaitShardHeaderFlag + ",convergence", "'1-repair-p2'", "x/1-repairs/2.md," + WaitCompleteFlag + "," + WaitShardHeaderFlag + ",convergence"},
		{"status reset", WaitStatusVerb, "a," + WaitResetFlag, "no option", "a"},
		{"status own job", WaitStatusVerb, "a," + WaitOwnJobFlag, "no option", "a"},
		{"status progress", WaitStatusVerb, "a," + WaitProgressPathFlag + ",p", "no option", "a"},
	} {
		if o, refusal := waitArgs(c.verb, strings.Split(c.bad, ",")); !strings.Contains(refusal, c.word) || !reflect.DeepEqual(o, waitOptions{}) {
			t.Errorf("%s: %q %+v", c.name, refusal, o)
		}
		if _, refusal := waitArgs(c.verb, strings.Split(c.good, ",")); refusal != "" {
			t.Errorf("%s: the twin is refused: %s", c.name, refusal)
		}
	}
}
