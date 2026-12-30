package basetest

import "testing"

// A test that changes a prepared repository with git, or has git make one, says why it cannot share more
// (docs/go-unit-standards.md 5.10). The words are closed lists: no other package can make one up.

// WhyChange is why a test changes its copy with git: degree 4.
type WhyChange struct{ word, says string }

var (
	// OnlyThisTest: no prepared copy has the state the test begins from, and no other test begins from it.
	OnlyThisTest = WhyChange{word: "only this test"}
	// BetweenRuns: the test changes the repository with git between two runs of its subject.
	BetweenRuns = WhyChange{word: "between runs"}
)

// OtherChange is a need that no word names, in a sentence.
func OtherChange(sentence string) WhyChange { return WhyChange{word: other, says: sentence} }

// WhyMake is why git makes a repository for one test: degree 5.
type WhyMake struct{ word, says string }

// GitsOwnMaking: the subject is what git itself does when it makes the repository.
var GitsOwnMaking = WhyMake{word: "git's own making"}

// OtherMake is a need that no word names, in a sentence.
func OtherMake(sentence string) WhyMake { return WhyMake{word: other, says: sentence} }

const other = "other"

// needSaid is what is wrong with a need, or "".
func needSaid(word, says string) string {
	switch {
	case word == "":
		return "no need is given: use one of the words of internal/basetest/need.go"
	case word == other && !hasText(says):
		return "a need that no word names is said in a sentence"
	}
	return ""
}

func hasText(s string) bool {
	for _, r := range s {
		if r > ' ' {
			return true
		}
	}
	return false
}

func owes(t *testing.T, word, says string) {
	t.Helper()
	if wrong := needSaid(word, says); wrong != "" {
		t.Fatalf("basetest: %s (docs/go-unit-standards.md 5.10)", wrong)
	}
}
