package update

import "ai-dlc/internal/base"

// nextShowTo is the shell line that writes what a release or a commit holds over a file of the project. git is the words that start git where
// the object is; object and to are quoted already. The object is asked for first: the shell empties the file also for a git that then finds
// nothing. On a Mac git takes a name of the command line in the composed form, and would not find one that the release holds decomposed.
func nextShowTo(git, object, to string) string {
	if !nextASCII(object) {
		git += " -c core.precomposeunicode=false"
	}
	return git + " cat-file -e " + object + " && " + git + " show " + object + " > " + to
}

func nextASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// applyOtherSpelling: the two names may be one to a volume that takes other letter case, or another Unicode form of a letter, for the same.
// Which letters it takes so is the volume's own, so of a name outside ASCII only the volume can tell.
func applyOtherSpelling(a, b string) bool {
	return a != b && (base.LowerText(a) == base.LowerText(b) || !nextASCII(a) || !nextASCII(b))
}
