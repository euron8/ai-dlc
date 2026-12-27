package update

import (
	"errors"
	"strconv"
	"strings"
)

// classifyBlocksUnset is the variables that could change what the comparison answers, beside DistGitVars.
func classifyBlocksUnset() []string {
	return append(DistGitVars(), "GIT_CONFIG_COUNT", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG", "GIT_EXTERNAL_DIFF",
		"GIT_DIFF_OPTS", "GIT_ATTR_SOURCE", "XDG_CONFIG_HOME")
}

// classifyBlocksEnv puts the comparison outside every repository and every settings file.
func classifyBlocksEnv() []string {
	return []string{"GIT_DIR=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_ATTR_NOSYSTEM=1"}
}

// classifyBlocksArgs compares the files a and b of the directory it runs in. The attributes file of the user's
// home is read even with no settings file, so it is named away.
func classifyBlocksArgs() []string {
	return []string{"git", "-c", "core.attributesFile=/dev/null", "diff", "--no-index", "--no-ext-diff", "--no-textconv",
		"--no-color", "--text", "--diff-algorithm=myers", "--no-indent-heuristic", "--minimal", "-U0", "--", "a", "b"}
}

var errClassifyBlocks = errors.New("the comparison's output is not in the form git prints")

// classifyBlocksParse reads a patch without context. A block's lines are counted from its header, never told by
// how they open: a line that went and reads "-- x" is printed "--- x".
func classifyBlocksParse(patch string) ([]ClassifyBlock, error) {
	lines := strings.Split(strings.TrimSuffix(patch, "\n"), "\n")
	i := 0
	for i < len(lines) && !strings.HasPrefix(lines[i], "@@ ") {
		i++
	}
	if i == len(lines) {
		return nil, errClassifyBlocks
	}
	take := func(n int, mark string) (got []string, open, ok bool) {
		for ; n > 0; n-- {
			if i == len(lines) {
				return nil, false, false
			}
			text, is := strings.CutPrefix(lines[i], mark)
			if !is {
				return nil, false, false
			}
			got = append(got, text)
			i++
		}
		if len(got) > 0 && i < len(lines) && strings.HasPrefix(lines[i], `\ `) {
			open = true
			i++
		}
		return got, open, true
	}
	var out []ClassifyBlock
	for i < len(lines) {
		var b ClassifyBlock
		f := strings.SplitN(lines[i], " ", 5)
		if len(f) < 4 || f[0] != "@@" || f[3] != "@@" {
			return nil, errClassifyBlocks
		}
		aFirst, aCount, okA := classifyBlocksSpan(f[1], "-")
		bFirst, bCount, okB := classifyBlocksSpan(f[2], "+")
		if !okA || !okB || aCount+bCount == 0 {
			return nil, errClassifyBlocks
		}
		i++
		b.AFirst, b.BFirst = aFirst, bFirst
		if b.A, b.AOpen, okA = take(aCount, "-"); !okA {
			return nil, errClassifyBlocks
		}
		if b.B, b.BOpen, okB = take(bCount, "+"); !okB {
			return nil, errClassifyBlocks
		}
		out = append(out, b)
	}
	return out, nil
}

// classifyBlocksSpan reads "-3,2" or "-3".
func classifyBlocksSpan(s, mark string) (first, count int, ok bool) {
	s, ok = strings.CutPrefix(s, mark)
	if !ok {
		return 0, 0, false
	}
	from, n, counted := strings.Cut(s, ",")
	if !counted {
		n = "1"
	}
	first, err := strconv.Atoi(from)
	if err != nil {
		return 0, 0, false
	}
	count, err = strconv.Atoi(n)
	return first, count, err == nil && first >= 0 && count >= 0
}
