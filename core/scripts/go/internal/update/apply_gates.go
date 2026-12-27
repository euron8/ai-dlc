package update

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// applyTokensDir is where a project's role files are.
const applyTokensDir = ".claude/team-roles"

// applyLeftoverTokens looks in the role files for a token the template left to be filled in. Exit 0: there is none.
// Exit 1: a row for each line that has one. Exit 2: there are no role files, or one could not be read.
func applyLeftoverTokens(w base.World, args []string) base.Result {
	if len(args) > 0 {
		return base.Usage(w, ApplyTokensVerb)
	}
	root := strings.TrimRight(w.Root, "/") + "/"
	files := 0
	var rows []ApplyRow
	var walk func(dir string) error
	walk = func(dir string) error {
		names, err := w.FS.ReadDir(root + dir)
		if err != nil {
			return fmt.Errorf("%s cannot be read: %w", base.ShownName(dir), err)
		}
		for _, n := range names {
			p := dir + "/" + n
			st, err := w.FS.Lstat(root + p)
			if err == nil && st.IsLink {
				if st, err = w.FS.Stat(root + p); err == nil && st.IsDir {
					err = errors.New("it is a link to a directory, which is not looked into")
				}
			}
			if err == nil && st.IsDir {
				if err := walk(p); err != nil {
					return err
				}
				continue
			}
			if err == nil && !st.IsRegular {
				err = errors.New("it is not a plain file")
			}
			var data []byte
			if err == nil {
				data, err = w.FS.ReadFile(root + p)
			}
			if err != nil {
				return fmt.Errorf("%s cannot be read: %w", base.ShownName(p), err)
			}
			files++
			for _, h := range applyTokenHits(string(data)) {
				rows = append(rows, ApplyRow{Kind: ApplyWorklist, Code: applyGateTokens, Subject: fmt.Sprintf("%s:%d", base.ShownName(p), h.Line),
					Detail: strings.Join(h.Tokens, " ") + " is still to be filled in. If the project had a value here, put it back; if the file is new to it, ask the operator for the value"})
			}
		}
		return nil
	}
	err := walk(applyTokensDir)
	if err == nil && files == 0 {
		err = fmt.Errorf("%s holds no file", applyTokensDir)
	}
	if err != nil {
		return base.Refuse(w, "%s: %v; nothing is said of any role file", ApplyTokensVerb, err)
	}
	text := ""
	for _, r := range rows {
		line, err := ApplyRowLine(r)
		if err != nil {
			return base.Refuse(w, "%s: a row about %s cannot be printed: %v", ApplyTokensVerb, base.ShownName(r.Subject), err)
		}
		text += line + "\n"
	}
	res := base.Result{Exit: 1}
	if len(rows) == 0 {
		text, res.Exit = fmt.Sprintf("%s: none in %d role files\n", ApplyTokensVerb, files), 0
	}
	if _, err := fmt.Fprint(w.Stdout, text); err != nil {
		return base.Refuse(w, "%s: the answer could not be printed: %v", ApplyTokensVerb, err)
	}
	return res
}
