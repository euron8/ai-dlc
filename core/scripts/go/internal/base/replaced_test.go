package base

import (
	"reflect"
	"testing"
)

func TestOldIndex(t *testing.T) {
	x := newOldIndex()
	for _, old := range []string{
		"core/scripts/sprint-status.sh",
		"core/scripts/look.sh",
		"core/skills/ai-dlc-update/reconcile/look.sh", // a bare name two files share
		"core/hooks/ai-dlc-core-guard.sh",
		"core/fixtures/gate-adjudication/run.sh",
		"core/hooks/zz-one.sh",
		".claude/hooks/zz-one.sh", // the installed path of the one before
		".claude/hooks/zz-two.sh",
		"core/hooks/zz-two.sh", // its installed path is the one before
	} {
		x.add(old)
	}
	cases := []struct {
		name, want string
		ok         bool
	}{
		{"core/scripts/sprint-status.sh", "core/scripts/sprint-status.sh", true},     // distribution path
		{"scripts/ai-dlc/sprint-status.sh", "core/scripts/sprint-status.sh", true},   // installed path
		{"./scripts/ai-dlc/sprint-status.sh", "core/scripts/sprint-status.sh", true}, // a leading ./
		{"sprint-status.sh", "core/scripts/sprint-status.sh", true},                  // bare and unique
		{".claude/hooks/ai-dlc-core-guard.sh", "core/hooks/ai-dlc-core-guard.sh", true},
		{"look.sh", "", false},                                 // bare but shared: by path only
		{"core/scripts/look.sh", "core/scripts/look.sh", true}, // the shared name, by path
		{"run.sh", "", false},                                  // an old test is never matched by bare name
		{"tests/fixtures/gate-adjudication/run.sh", "core/fixtures/gate-adjudication/run.sh", true},
		{"gate-adjudication", "", false},                             // nor by its directory's name
		{"other/sprint-status.sh", "", false},                        // a path that is neither layout's
		{"sprint-status", "", false},                                 // not the file's name
		{".claude/hooks/zz-one.sh", "core/hooks/zz-one.sh", true},    // two have the path: the first added,
		{".claude/hooks/zz-two.sh", ".claude/hooks/zz-two.sh", true}, // whichever layout it is written in
		{"", "", false},
	}
	for _, c := range cases {
		got, ok := x.match(c.name)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("match(%q) = %q, %v; want %q, %v", c.name, got, ok, c.want, c.ok)
		}
	}
}

// A bare name that one old file has means it until a second file with that name is added.
func TestOldIndexGrows(t *testing.T) {
	x := newOldIndex()
	x.add("core/scripts/zz-one.sh")
	if got, ok := x.match("zz-one.sh"); !ok || got != "core/scripts/zz-one.sh" {
		t.Fatalf("one file has the name: %q, %v", got, ok)
	}
	x.add("core/hooks/zz-one.sh")
	if got, ok := x.match("zz-one.sh"); ok {
		t.Errorf("two files have the name: %q, want no answer", got)
	}
	if got, ok := x.match("core/scripts/zz-one.sh"); !ok || got != "core/scripts/zz-one.sh" {
		t.Errorf("the first, by its path: %q, %v", got, ok)
	}
}

func TestPickReplacement(t *testing.T) {
	wait := []Replacement{
		{Old: "w", Form: "--mark", Verb: "ai-dlc round mark"},
		{Old: "w", Form: "", Verb: "ai-dlc round wait"},
	}
	budget := []Replacement{
		{Old: "b", Form: "--only pipeline-snapshot.md", Verb: "ai-dlc check artifact-budget snapshot"},
		{Old: "b", Form: "", Verb: "ai-dlc check artifact-budget"},
	}
	lib := []Replacement{{Old: "l", Note: "library; no command"}}
	cp := []Replacement{
		{Old: "c", Form: "record", Verb: "ai-dlc record checkpoint"},
		{Old: "c", Form: "verify", Verb: "ai-dlc record verify"},
	}
	two := []Replacement{{Old: "t", Form: "--a", Verb: "x"}, {Old: "t", Form: "--b", Verb: "y"}}
	cases := []struct {
		label string
		rows  []Replacement
		args  string
		verb  string
		whole bool
		ok    bool
	}{
		{"flag row", wait, "--mark shard-3", "ai-dlc round mark", false, true},
		{"no flag: the every-use row", wait, "notes/x.md", "ai-dlc round wait", false, true},
		{"no arguments", wait, "", "ai-dlc round wait", false, true},
		{"whole argument text wins", budget, "--only pipeline-snapshot.md", "ai-dlc check artifact-budget snapshot", true, true},
		{"nearly the whole text: falls back", budget, "--only other.md", "ai-dlc check artifact-budget", false, true},
		{"a row with no command", lib, "", "", false, false},
		{"no row for this use and no every-use row", two, "--c", "", false, false},
		{"no rows", nil, "", "", false, false},
		{"an option and its value before the mode word", cp, "--nonce 41 record gate-3", "ai-dlc record checkpoint", false, true},
		{"two options before it, one carrying its value", cp, "--quiet --nonce=41 record gate-3", "ai-dlc record checkpoint", false, true},
		{"the mode word first, as before", cp, "verify --nonce 41", "ai-dlc record verify", false, true},
		{"an option whose value is not a mode, then an argument: no mode", cp, "--nonce 41 notes.md record", "", false, false},
		{"an option carrying its value, then an argument: no mode", cp, "--nonce=41 notes.md record", "", false, false},
		{"an argument first: nothing after it is a mode", wait, "notes/x.md --mark", "ai-dlc round wait", false, true},
		{"an unknown option before a flag row", wait, "--verbose --mark shard-3", "ai-dlc round mark", false, true},
		{"only options: the every-use row", wait, "--verbose", "ai-dlc round wait", false, true},
	}
	for _, c := range cases {
		r, whole, ok := PickReplacement(c.rows, c.args)
		if ok != c.ok || whole != c.whole || r.Verb != c.verb {
			t.Errorf("%s: got verb %q whole %v ok %v; want %q %v %v", c.label, r.Verb, whole, ok, c.verb, c.whole, c.ok)
		}
	}
}

func TestReplacedRowsOfB1(t *testing.T) {
	rows := Replaced("core-paths" + ".sh")
	var forms []string
	for _, r := range rows {
		forms = append(forms, r.Form)
	}
	if want := []string{"--is-core", "--list", "--audit-diff", "--map"}; !reflect.DeepEqual(forms, want) {
		t.Errorf("rows come back in the order added: got %v, want %v", forms, want)
	}
	if got := Replaced("scripts/ai-dlc/file-mtime" + ".sh"); len(got) != 1 || got[0].Verb != "ai-dlc paths mtime" {
		t.Errorf("installed path: %v", got)
	}
	if got := Replaced("era-token" + ".sh"); len(got) != 1 || got[0].Verb != "" || got[0].Note == "" {
		t.Errorf("a library row has a note and no verb: %v", got)
	}
	if got := Replaced("no-such-script" + ".sh"); got != nil {
		t.Errorf("no row: want nil, got %v", got)
	}
	// Every verb a row names is registered in this package, or is one the hands add to it.
	for _, r := range ReplacedAll() {
		if r.Verb == "" {
			continue
		}
		words := splitWords(r.Verb)
		if words[0] != "ai-dlc" || !StartsWithVerb(Names(), words[1:]) {
			t.Errorf("row %s %q names %q, which no registered verb starts", r.Old, r.Form, r.Verb)
		}
	}
}

func TestAddReplacedRefuses(t *testing.T) {
	for label, r := range map[string]Replacement{
		"no Old":            {Verb: "x"},
		"verb and note":     {Old: "o", Verb: "x", Note: "n"},
		"neither":           {Old: "o"},
		"same Old and Form": {Old: "core/scripts/file-mtime" + ".sh", Verb: "x"},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: AddReplaced did not refuse", label)
				}
			}()
			AddReplaced(r)
		}()
	}
}

// What a caller does to the rows it was given changes no later answer.
func TestReplacedGivesACopy(t *testing.T) {
	all := ReplacedAll()
	if len(all) == 0 {
		t.Fatal("no row was added, so nothing is asked for")
	}
	old := all[0].Old
	rows := Replaced(old)
	if len(rows) == 0 {
		t.Fatalf("no row for %s", old)
	}
	want := rows[0]
	rows[0].Old, rows[0].Note = "changed by the test", "changed by the test"
	if again := Replaced(old); len(again) != len(rows) || again[0] != want {
		t.Errorf("asked again: %v, want %v first", again, want)
	}
}
