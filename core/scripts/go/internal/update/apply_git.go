package update

import "ai-dlc/internal/base"

// applyGit runs git in the project's root. The variables that would lead git to another repository are dropped.
func applyGit(w base.World, args ...string) base.Out {
	return w.Run(base.Cmd{
		Dir:   w.Root,
		Argv:  append([]string{"git", "--no-optional-locks"}, args...),
		Unset: DistGitVars(),
	})
}
