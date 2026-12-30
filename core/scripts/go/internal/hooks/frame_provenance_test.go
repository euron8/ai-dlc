package hooks

import (
	"errors"
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// A block whose nonce the store does not hold is named to the operator, and nothing else of the answer changes.
func TestFrameProvenanceUnstored(t *testing.T) {
	const older = "2030-01-01T00:00:00Z 00112233aabbccdd\n"
	marked := func(w base.World, _ Payload) Answer {
		return Answer{Deny: "no", Context: writeContext(w, "h", evPre, "body"), Message: "kept"}
	}
	plain := func(base.World, Payload) Answer { return Answer{Deny: "no", Context: "body", Message: "kept"} }
	// A SessionStart mints; a lock that cannot be taken fails that mint over a store that holds an older nonce.
	start := func(w base.World, p Payload) Answer {
		return Answer{Context: lifeStartWrap(w, p, lifeFloorName, "body")}
	}
	for _, c := range []struct {
		name, check, event, payload string
		row                         func(base.World, Payload) Answer
		broken, noLock, told        bool
	}{
		{"store is a directory", "foreground-budget", evPre, "PreToolUse-Bash", marked, true, false, true},
		{"store is healthy", "foreground-budget", evPre, "PreToolUse-Bash", marked, false, false, false},
		{"no marker", "foreground-budget", evPre, "PreToolUse-Bash", plain, true, false, false},
		{"the mint fails", "rules-floor", evStart, "SessionStart-startup", start, false, true, true},
		{"the mint is stored", "rules-floor", evStart, "SessionStart-startup", start, false, false, false},
	} {
		frameSet(t, c.check, c.event, 1, c.row)
		w, ctl, _ := frameWorld(t)
		store := record.ProvenancePath(w)
		if err := os.MkdirAll(record.OutputDir(w), 0o755); err != nil {
			t.Fatal(err)
		}
		var err error
		if c.broken {
			err = os.Mkdir(store, 0o755)
		} else {
			err = os.WriteFile(store, []byte(older), 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
		if c.noLock {
			w.Lock = func(base.LockSpec) (func(), error) { return nil, errors.New("held") }
		}
		ctl.SetStdin(frameBytes(t, "payloads", c.payload))
		if exit := frameMain(w, []string{c.event}); exit != 0 {
			t.Fatalf("%s: exit %d, stderr %q", c.name, exit, ctl.Stderr())
		}
		o := frameOne(t, ctl.Stdout())
		spec := frameSpecOf(o)
		message := frameStr(o, "systemMessage")
		context := frameStr(spec, "additionalContext")
		if !strings.HasSuffix(context, "body") || strings.Contains(context, store) {
			t.Errorf("%s: context %q", c.name, context)
		}
		kept := ""
		if c.event == evPre {
			kept = "kept"
			if frameStr(spec, "permissionDecision") != "deny" || frameStr(spec, "permissionDecisionReason") != "no" {
				t.Errorf("%s: the deny changed: %v", c.name, spec)
			}
		}
		rest, has := strings.CutPrefix(message, kept)
		if !has {
			t.Errorf("%s: the row's own message is lost: %q", c.name, message)
		}
		if told := strings.Contains(rest, store) && strings.Contains(rest, "will not verify"); told != c.told || !c.told && rest != "" {
			t.Errorf("%s: message %q, want told %v", c.name, message, c.told)
		}
	}
}
