package record

import (
	"slices"
	"strings"
	"testing"
)

// A record may lack the repaired checks, as every record from before they were named does, and one that names none
// has the bytes it always had. A value that is no list of checks is damage.
func TestGateRunRepaired(t *testing.T) {
	plain, err := GateRunEncode(gateRunToy())
	if err != nil {
		t.Fatal(err)
	}
	got, err := GateRunParse(plain)
	if err != nil || got.Repaired != nil || strings.Contains(string(plain), "repaired") {
		t.Errorf("a record that names none: %v %v\n%s", got.Repaired, err, plain)
	}
	run := gateRunToy()
	run.Repaired = []string{"4", "5j"}
	named, err := GateRunEncode(run)
	if err != nil {
		t.Fatal(err)
	}
	if got, err = GateRunParse(named); err != nil || !slices.Equal(got.Repaired, run.Repaired) {
		t.Errorf("a record that names two: %v %v", got.Repaired, err)
	}
	const was = `"repaired": [`
	head, _, ok := strings.Cut(string(named), was)
	if !ok {
		t.Fatalf("no key in\n%s", named)
	}
	for _, bad := range []string{`"4"`, `null`, `[""]`, `[4]`} {
		if _, err := GateRunParse([]byte(head + `"repaired": ` + bad + "\n}\n")); err == nil || !strings.Contains(err.Error(), "repaired") {
			t.Errorf("repaired %s: %v", bad, err)
		}
	}
	run.Repaired = []string{"\xff"}
	if _, err := GateRunEncode(run); err == nil {
		t.Error("a name that is not text was written")
	}
}
