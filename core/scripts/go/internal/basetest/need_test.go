package basetest

import "testing"

// A word made of nothing, and a sentence with nothing in it, are no need.
func TestANeedIsSaid(t *testing.T) {
	for _, c := range []struct {
		word, says string
		sound      bool
	}{
		{OnlyThisTest.word, OnlyThisTest.says, true},
		{BetweenRuns.word, BetweenRuns.says, true},
		{GitsOwnMaking.word, GitsOwnMaking.says, true},
		{OtherChange("the hook writes").word, OtherChange("the hook writes").says, true},
		{OtherMake("the hook writes").word, OtherMake("the hook writes").says, true},
		{WhyChange{}.word, WhyChange{}.says, false},
		{WhyMake{}.word, WhyMake{}.says, false},
		{OtherChange("").word, OtherChange("").says, false},
		{OtherMake(" \n").word, OtherMake(" \n").says, false},
	} {
		if got := needSaid(c.word, c.says); (got == "") != c.sound {
			t.Errorf("%q %q: %q", c.word, c.says, got)
		}
	}
}
