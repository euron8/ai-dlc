package hooks

import (
	"testing"

	"ai-dlc/internal/base"
)

// shcmdReplacedFaults judges this unit's rows: each of the three old files has exactly one row; a row that
// names a command names a verb that is registered; a row that names none carries this unit's note.
func shcmdReplacedFaults(rows []base.Replacement, olds []string, registered func(verb string) bool) []string {
	var faults []string
	count := map[string]int{}
	for _, o := range olds {
		count[o] = 0
	}
	for _, r := range rows {
		if _, ours := count[r.Old]; !ours {
			continue
		}
		count[r.Old]++
		switch {
		case r.Verb != "":
			const lead = shcmdEntry + " "
			if len(r.Verb) <= len(lead) || r.Verb[:len(lead)] != lead || !registered(r.Verb[len(lead):]) {
				faults = append(faults, r.Old+": names "+r.Verb+", which is no registered verb")
			}
		case r.Note != shcmdReplacedNote:
			faults = append(faults, r.Old+": a row with no command carries the note "+r.Note)
		}
		if r.Form != "" {
			faults = append(faults, r.Old+": a hook file has one form, the row has "+r.Form)
		}
	}
	for _, o := range olds {
		if count[o] != 1 {
			faults = append(faults, o+": not exactly one row")
		}
	}
	return faults
}

func shcmdRegistered(verb string) bool {
	for _, n := range base.Names() {
		if n == verb {
			return true
		}
	}
	return false
}

func TestShcmdReplacedRows(t *testing.T) {
	olds := shcmdReplacedOld()
	if len(olds) != 3 {
		t.Fatalf("%d old files, want the three hook files", len(olds))
	}
	for _, f := range shcmdReplacedFaults(base.ReplacedAll(), olds, shcmdRegistered) {
		t.Error(f)
	}
	// Each old file is found by its bare name, and answers with the note and no command.
	for _, o := range olds {
		bare := o[len("core/hooks/"):]
		rows := base.Replaced(bare)
		if len(rows) != 1 || rows[0].Verb != "" || rows[0].Note != shcmdReplacedNote {
			t.Errorf("%s: looked up by its bare name gives %+v", bare, rows)
		}
	}
}

// The judge reports each kind of bad row, and is quiet on the nearest good one.
func TestShcmdReplacedFaultsFire(t *testing.T) {
	olds := shcmdReplacedOld()
	good := func() []base.Replacement {
		var rows []base.Replacement
		for _, o := range olds {
			rows = append(rows, base.Replacement{Old: o, Note: shcmdReplacedNote})
		}
		return rows
	}
	none := func(string) bool { return false }
	one := func(v string) bool { return v == "hook run" }
	if f := shcmdReplacedFaults(good(), olds, none); len(f) != 0 {
		t.Fatalf("three good rows: %v", f)
	}
	withVerb := good()
	withVerb[0] = base.Replacement{Old: olds[0], Verb: shcmdEntry + " hook run"}
	if f := shcmdReplacedFaults(withVerb, olds, one); len(f) != 0 {
		t.Errorf("a row naming a registered verb: %v", f)
	}
	for name, rows := range map[string][]base.Replacement{
		"an unregistered verb":   {{Old: olds[0], Verb: shcmdEntry + " hook walk"}, {Old: olds[1], Note: shcmdReplacedNote}, {Old: olds[2], Note: shcmdReplacedNote}},
		"a verb with no program": {{Old: olds[0], Verb: "hook run"}, {Old: olds[1], Note: shcmdReplacedNote}, {Old: olds[2], Note: shcmdReplacedNote}},
		"another note":           {{Old: olds[0], Note: "library; no command"}, {Old: olds[1], Note: shcmdReplacedNote}, {Old: olds[2], Note: shcmdReplacedNote}},
		"a file with no row":     good()[:2],
		"a file with two rows":   append(good(), base.Replacement{Old: olds[2], Form: "--x", Note: shcmdReplacedNote}),
	} {
		if f := shcmdReplacedFaults(rows, olds, one); len(f) == 0 {
			t.Errorf("%s: no fault reported", name)
		}
	}
}
