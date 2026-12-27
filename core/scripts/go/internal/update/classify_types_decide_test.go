package update

import "testing"

func TestClassifyAnswerIsCleanOnlyWhenItRan(t *testing.T) {
	refused := []ClassifyRefusal{{Detector: "layers", Cause: "unreadable", Text: "x"}}
	for _, c := range []struct {
		name      string
		a         ClassifyAnswer[int]
		ok, clean bool
	}{
		{"zero value", ClassifyAnswer[int]{}, false, false},
		{"partial", ClassifyAnswer[int]{State: ClassifyPartial}, false, false},
		{"ran, refused one thing", ClassifyAnswer[int]{State: ClassifyRan, Refusals: refused}, false, false},
		{"ran, rows", ClassifyAnswer[int]{State: ClassifyRan, Rows: []int{1}}, true, false},
		{"ran, left something out", ClassifyAnswer[int]{State: ClassifyRan, Unjudged: []string{"x"}}, true, false},
		{"ran, nothing found", ClassifyAnswer[int]{State: ClassifyRan}, true, true},
	} {
		if (c.a.Err() == nil) != c.ok || c.a.Clean() != c.clean {
			t.Errorf("%s: Err %v, Clean %v", c.name, c.a.Err(), c.a.Clean())
		}
	}
}

func TestClassifyCarried(t *testing.T) {
	set := []string{"core/scripts/a.sh"}
	for _, c := range []struct {
		core, bucket string
		want         bool
	}{
		{"core/scripts/a.sh", "BOTH-CHANGED->CLASSIFY", true},
		{"core/scripts/a.sh", "RELOCATE-MOVE+consumer-edited", true},
		{"core/scripts/a.sh", "UPSTREAM-ONLY", false},
		{"core/skills/x.md", "BOTH-CHANGED->CLASSIFY", false},
	} {
		if got := ClassifyCarried(ClassifyFile{Core: c.core, Bucket: c.bucket}, set); got != c.want {
			t.Errorf("%s %s: %v", c.core, c.bucket, got)
		}
	}
}
