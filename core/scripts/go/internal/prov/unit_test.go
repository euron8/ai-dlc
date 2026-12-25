package prov

import (
	"os"
	"sort"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// Every row of this unit names a verb this package registers, or says why there is none.
func TestReplacedRowsNameRegisteredVerbs(t *testing.T) {
	mine := map[string]bool{CheckVerb: true, StraysVerb: true, StampVerb: true}
	registered := map[string]bool{}
	for _, n := range base.Names() {
		registered[n] = true
	}
	for v := range mine {
		if !registered[v] {
			t.Errorf("the verb %q is not registered", v)
		}
	}
	rows := 0
	for _, r := range base.ReplacedAll() {
		if !strings.Contains(r.Old, "provenance") {
			continue
		}
		rows++
		switch {
		case r.Verb != "":
			name, ok := strings.CutPrefix(r.Verb, "ai-dlc ")
			if !ok || !mine[name] || r.Note != "" {
				t.Errorf("row %+v does not name a verb of this package", r)
			}
		case r.Note != libraryNote:
			t.Errorf("row %+v has neither a verb nor the library note", r)
		}
	}
	if rows != 6 {
		t.Errorf("%d rows of this unit, want 6", rows)
	}
}

// Must-not 37.
func TestAcceptedSkillsAndThePairQuestion(t *testing.T) {
	s := tSchema(t, nil)
	for name, want := range map[string]string{
		"bmad-prd":                        "bmad-prd,bmad-validate-prd",
		"bmad-validate-prd":               "bmad-prd,bmad-validate-prd",
		"bmad-review":                     "bmad-review,bmad-review-adversarial-general",
		"bmad-review-adversarial-general": "bmad-review,bmad-review-adversarial-general",
		"ai-dlc-adversary-review":         "ai-dlc-adversary-review",
		"a-name-nobody-knows":             "a-name-nobody-knows",
	} {
		got := AcceptedSkills(s, name)
		if strings.Join(got, ",") != want || !sort.StringsAreSorted(got) {
			t.Errorf("AcceptedSkills(%s) = %v, want %s", name, got, want)
		}
	}
	if !AcceptsAtPair(s) {
		t.Error("the schema takes a pair list and the answer is no")
	}
	hashOnly := tSchema(t, func(d obj) { d["patterns"].(obj)["artifact_sha"] = `^[a-f0-9]{64}$` })
	if AcceptsAtPair(hashOnly) {
		t.Error("a schema that takes one hash only answers yes")
	}
	equalsOnly := tSchema(t, func(d obj) {
		d["patterns"].(obj)["artifact_sha"] = `^([a-f0-9]{64}|[^\s=]+=[a-f0-9]{64}( [^\s=]+=[a-f0-9]{64})+)$`
	})
	if AcceptsAtPair(equalsOnly) {
		t.Error("a schema that takes only the older separator answers yes")
	}
	none := tSchema(t, func(d obj) {
		delete(d["patterns"].(obj), "artifact_sha")
		d["fields"].([]obj)[8] = obj{"name": "artifact_sha"}
	})
	if AcceptsAtPair(none) {
		t.Error("a schema with no such pattern answers yes")
	}
}

func TestSchemaValues(t *testing.T) {
	s := tSchema(t, nil)
	if s.Open != tOpen || s.Close != tClose || s.Marker != tMarker || s.RegionSlug != "provenance-block" {
		t.Errorf("envelope %q %q %q %q", s.Open, s.Close, s.Marker, s.RegionSlug)
	}
	if strings.Join(s.StampProfiles(), ",") != "bug-story-provenance,story-provenance" {
		t.Errorf("stamp profiles %v", s.StampProfiles())
	}
	if _, isProfile := s.Profiles["$comment"]; isProfile || len(s.Superseded) != 2 || len(s.LensPins) != 1 {
		t.Errorf("a note was read as data: %v %v", s.Superseded, s.LensPins)
	}
	if p := s.Profiles["full"]; p.Fields != nil || p.Stamp {
		t.Errorf("the profile of every field: %+v", p)
	}
	if f, ok := s.Field("tool_use_id"); !ok || !f.Required || f.Sentinel != "NOT_ACCESSIBLE" || !f.ForbiddenFold {
		t.Errorf("tool_use_id: %+v", f)
	}
	for name, edit := range map[string]func(obj){
		"open without the marker":  func(d obj) { d["envelope"].(obj)["open"] = "<!-- OTHER v1" },
		"a name twice":             func(d obj) { d["fields"] = append(d["fields"].([]obj), obj{"name": "skill"}) },
		"a list nobody loads":      func(d obj) { d["fields"].([]obj)[0]["enum_ref"] = "other_list" },
		"a stamp profile, no pin":  func(d obj) { delete(d["profiles"].(obj)["story-provenance"].(obj), "pin") },
		"profile fields, a number": func(d obj) { d["profiles"].(obj)["full"].(obj)["fields"] = 7 },
		"a rename that is no text": func(d obj) { d["superseded_skills"].(obj)["x"] = 7 },
	} {
		if _, err := ParseSchema(schemaBytes(t, edit)); err == nil {
			t.Errorf("%s: parsed with no error", name)
		}
	}
}

// Must-not 39: no Go file of this unit holds the marker whole; the stray scan reads this tree.
func TestNoGoFileHoldsTheMarkerWhole(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		seen++
		data, err := os.ReadFile(e.Name())
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), tWord) {
			t.Errorf("%s holds the marker whole: build it from parts", e.Name())
		}
	}
	if seen < 10 {
		t.Errorf("read %d Go files in the package directory; the test is not looking where the unit is", seen)
	}
}
