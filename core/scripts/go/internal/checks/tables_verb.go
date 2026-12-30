package checks

import (
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// TablesVerb asks one of gate 3's mechanical tables of a story.
const TablesVerb = "check gate3-tables"

func init() {
	base.Register(base.Verb{
		Name: TablesVerb,
		Usage: "<4|7|7-reads|8|10|19m> [--plan f] [--root d] [--sha s] [--base s] [--story-file p] [--sprint N] " +
			"[--lead-root d] [--review p|none|multi-index]",
		Run: Tables,
	})
}

// Tables is the verb; its first argument is the table.
//
//	4        no placeholder, no empty Dev Agent Record field and no unclosed fence in the story's directory
//	7        the planning artifacts the story names, the architecture, the PRD and the sprint status agree
//	7-reads  prints the paths table 7 may read, one a line and nothing else
//	8        a deployment the delta claims comes with its smoke fields
//	10       a schema change comes with a field-by-field comparison
//	19m      the Self-Discrimination Map of the review is complete
//
// The story, the paths beside it and the delta are read at the commits --sha and --base name, which --plan can
// supply. The exceptions are table 7's lead checkout and table 19m's review, which are read as they stand.
//
// Exit 0 passes, or is SKIP with one of the words no-review-file, multi-index, no-map-heading, map-not-applicable
// and not-in-scope. Exit 1 is a finding; Values["outcome"] is "examined-nothing" when nothing was there to judge.
// Exit 2 could not run and sets no value. Otherwise Values["examined"] is how many things were looked at,
// Values["message"] says what was found, and on exit 1 Values["evidence"] is a path:line. 7-reads gives its list in
// Values["reads"] too, joined by newlines.
func Tables(w base.World, args []string) base.Result {
	a, usage, refused := tablesParse(args)
	if usage {
		return base.Usage(w, TablesVerb)
	}
	if refused != "" {
		return tablesRefuse(w, refused)
	}
	var v tablesVerdict
	if a.Table == tablesMapHalf {
		v, refused = tablesReview(w, a.Review)
	} else {
		var c tablesCommits
		if c, refused = tablesOpen(w, a); refused == "" && a.Table == tablesReads {
			return c.reads()
		}
		if refused == "" {
			a.Story = c.story
			v, refused = c.judge()
		}
	}
	if refused != "" {
		return tablesRefuse(w, refused)
	}
	return tablesSay(w, a, v)
}

func tablesRefuse(w base.World, why string) base.Result { return checksRefuse(w, "REFUSED: %s", why) }

// tablesSay prints a verdict and turns it into the verb's answer. A pass that examined nothing is a finding.
func tablesSay(w base.World, a tablesAsk, v tablesVerdict) base.Result {
	res := base.Result{Values: map[string]string{"examined": strconv.Itoa(v.Examined)}}
	if v.Word == "PASS" && v.Examined == 0 {
		v.Word, v.Message = "FAIL", "examined nothing: "+v.Message
		res.Values["outcome"] = "examined-nothing"
	}
	at := ""
	switch v.Word {
	case "FAIL":
		if v.Evidence == "" {
			v.Evidence = a.Story + ":1"
		}
		res.Exit, res.Values["evidence"], at = 1, v.Evidence, v.Evidence+" "
	case "SKIP":
		res.Status, res.Reason, at = "SKIP", v.Reason, v.Reason+" "
	}
	res.Values["message"] = v.Message
	checksSay(w.Stdout, "%s %s examined=%d %s%s\n", a.Table, v.Word, v.Examined, at, v.Message)
	return res
}

// tablesReview is table 19m: the caller found the review, or says why there is none to judge.
func tablesReview(w base.World, review string) (v tablesVerdict, refused string) {
	switch review {
	case "none":
		return tablesVerdict{Word: "SKIP", Reason: "no-review-file", Message: "no gate-1 code review under the story's index form"}, ""
	case "multi-index":
		return tablesVerdict{Word: "SKIP", Reason: "multi-index", Message: "gate-1 code reviews under more than one index form"}, ""
	}
	r, refused := carriedRead(w, "table 19m: review", review)
	if refused != "" {
		return v, refused
	}
	return tablesMap(review, r.data)
}

// tablesCommits is a repository and the two commits and the story asked about in it.
type tablesCommits struct {
	w          base.World
	ask        tablesAsk
	top        string // physical path
	head, base string // full names
	story      string
	text       []byte // the story at head
}

// tablesGit runs git in dir, blind to a repository the caller's environment names and to replaced objects.
func tablesGit(w base.World, dir string, stdin []byte, args ...string) base.Out {
	return w.Run(base.Cmd{
		Dir:   dir,
		Argv:  append([]string{"git", "--no-replace-objects", "--literal-pathspecs", "-c", "log.showSignature=false"}, args...),
		Stdin: stdin,
		Unset: base.GitVars(),
	})
}

// git is the output of a git command that must succeed.
func (c tablesCommits) git(args ...string) (out []byte, refused string) {
	o := tablesGit(c.w, c.top, nil, args...)
	if !carriedRan(o) {
		return nil, fmt.Sprintf("git %s failed in %s: %s", args[0], c.top, carriedFirst(o.Stderr))
	}
	return o.Stdout, ""
}

// file is a file's bytes at a commit.
func (c tablesCommits) file(sha, path string) (data []byte, refused string) {
	object := sha + ":" + path
	o := tablesGit(c.w, c.top, nil, "cat-file", "blob", object)
	if !carriedRan(o) {
		return nil, fmt.Sprintf("%s is no file that can be read at %s in %s", path, sha, c.top)
	}
	return o.Stdout, ""
}

// tablesPlanUnsure says why a plan does not give each of the three values once and in one form, "" when it does or
// leaves one out.
func tablesPlanUnsure(plan []byte) string {
	seen := map[string]bool{}
	for i, l := range strings.Split(string(plan), "\n") {
		for _, key := range []string{record.MergePlanSha, record.MergePlanBase, record.MergePlanStoryFile} {
			v, ok := strings.CutPrefix(l, key+":")
			switch {
			case !ok:
			case !strings.HasPrefix(v, " "):
				return fmt.Sprintf("line %d: %s: is not followed by a space", i+1, key)
			case seen[key]:
				return fmt.Sprintf("line %d: %s: is given a second time", i+1, key)
			default:
				seen[key] = true
			}
		}
	}
	return ""
}

// tablesOpen finds the repository, the commits and the story.
func tablesOpen(w base.World, a tablesAsk) (c tablesCommits, refused string) {
	c = tablesCommits{w: w, ask: a, head: a.Sha, base: a.Base, story: a.Story}
	if a.Plan != "" {
		plan, no := carriedRead(w, "plan", a.Plan)
		if no != "" {
			return c, no
		}
		if no := tablesPlanUnsure(plan.data); no != "" {
			return c, "plan " + a.Plan + " " + no
		}
		for _, f := range []struct {
			to  *string
			key string
		}{{&c.head, record.MergePlanSha}, {&c.base, record.MergePlanBase}, {&c.story, record.MergePlanStoryFile}} {
			if *f.to == "" {
				*f.to = record.MergePlanGet(plan.data, f.key)
			}
		}
	}
	if c.head == "" || c.base == "" || c.story == "" {
		return c, "sha, base and story-file are needed, as flags or in the plan"
	}
	if !tablesStoryPath(c.story) {
		return c, "the story file " + strconv.Quote(c.story) + " is not a path from the top of the repository"
	}
	dir, err := base.PhysicalPath(w.FS, w.Cwd, a.Root+"/.")
	if a.Root == "" {
		dir, err = base.PhysicalPath(w.FS, w.Cwd, ".")
	}
	if err != nil {
		return c, "--root " + a.Root + " is not a directory that can be entered"
	}
	out := tablesGit(w, dir, nil, "rev-parse", "--show-toplevel")
	c.top = strings.TrimSuffix(string(out.Stdout), "\n")
	if !carriedRan(out) || c.top == "" {
		return c, dir + " is in no git worktree"
	}
	if _, err := base.OwnGitDir(w, dir); err != nil {
		return c, err.Error()
	}
	if a.Root != "" {
		if same, err := w.FS.SameFile(c.top, dir); err != nil || !same {
			return c, "--root " + a.Root + " is not the top of its worktree, " + c.top
		}
	}
	named := map[string]string{} // a name given twice is one commit
	for _, s := range []*string{&c.head, &c.base} {
		full := named[*s]
		if full == "" && !strings.HasPrefix(*s, "-") {
			if out := tablesGit(w, c.top, nil, "rev-parse", "-q", "--verify", *s+"^{commit}"); carriedRan(out) {
				full = carriedFirst(out.Stdout)
			}
		}
		if full == "" {
			return c, *s + " names no commit in " + c.top
		}
		named[*s] = full
		*s = full
	}
	c.text, refused = c.file(c.head, c.story)
	return c, refused
}

// judge asks the tables that read the commits.
func (c tablesCommits) judge() (v tablesVerdict, refused string) {
	switch c.ask.Table {
	case tablesPlaceholders:
		return c.placeholders()
	case tablesArtifacts:
		return c.artifacts()
	}
	names, no := c.git("diff", "--no-ext-diff", "--no-color", "-M", "--name-only", "-z", c.base, c.head, "--")
	if no != "" {
		return v, no
	}
	diff, no := c.git("diff", "--no-ext-diff", "--no-textconv", "--no-color", "--submodule=short", "-M", "-U0", c.base, c.head, "--")
	if no != "" {
		return v, no
	}
	changed := tablesNames(names)
	added, proof := tablesAdded(diff)
	if c.ask.Table == tablesDeployment {
		return tablesDeploy(changed, added, proof), ""
	}
	return tablesFieldByField(changed, proof, c.text), ""
}

// placeholders is table 4, over every document below the story's directory. A finding in any of them counts; one whose
// name is not tablesPlainName is not counted as examined, so it never makes a pass by itself.
func (c tablesCommits) placeholders() (v tablesVerdict, refused string) {
	dir := c.story
	if i := strings.LastIndex(dir, "/"); i >= 0 {
		dir = dir[:i]
	}
	names, no := c.git("ls-tree", "-r", "-z", "--name-only", c.head, "--", dir+"/")
	if no != "" {
		return v, no
	}
	hits, empty := 0, 0
	for _, p := range tablesNames(names) {
		if !strings.HasSuffix(p, ".md") {
			continue
		}
		if tablesPlainName(p) {
			v.Examined++
		}
		data := c.text
		if p != c.story {
			if data, no = c.file(c.head, p); no != "" {
				return v, no
			}
		}
		hits += tablesPlaceholderLines(data)
		n, open := tablesEmptyFields(data)
		empty += n
		if open != 0 && v.Evidence == "" {
			v.Word, v.Evidence = "FAIL", fmt.Sprintf("%s:%d", p, open)
			v.Message = fmt.Sprintf("a fence opened at line %d is never closed", open)
		}
	}
	if v.Word != "" {
		return v, ""
	}
	v.Word, v.Message = "PASS", fmt.Sprintf("placeholders=%d empty_dev_record_fields=%d", hits, empty)
	if hits+empty > 0 {
		v.Word = "FAIL"
	}
	return v, ""
}

// tablesUTF8 refuses a story whose bytes are not all UTF-8: its references are not read alike by every reader.
func tablesUTF8(story string, data []byte) (refused string) {
	if utf8.Valid(data) {
		return ""
	}
	return story + " is not a UTF-8 text file"
}

// arch is the architecture documents at head.
func (c tablesCommits) arch() (arch []string, refused string) {
	names, no := c.git("ls-tree", "-r", "-z", "--name-only", c.head, "--", tablesArchitect, tablesPlanning+"/")
	return tablesArch(tablesNames(names)), no
}

// reads is 7-reads. The story's references are taken at base, and never at head: the list admits changes past
// base, and a story changed there would name what it admits.
func (c tablesCommits) reads() base.Result {
	text, no := c.file(c.base, c.story)
	if no == "" {
		no = tablesUTF8(c.story, text)
	}
	if no != "" {
		return tablesRefuse(c.w, no)
	}
	refs, open := tablesRefs(c.story, text)
	if open != 0 {
		return tablesRefuse(c.w, fmt.Sprintf("7-reads: %s: a fence opened at line %d is never closed", c.story, open))
	}
	arch, no := c.arch()
	if no != "" {
		return tablesRefuse(c.w, no)
	}
	list := tablesReadSet(refs, arch)
	for _, p := range list {
		fmt.Fprintln(c.w.Stdout, p)
	}
	return base.Result{Values: map[string]string{"reads": strings.Join(list, "\n"), "examined": strconv.Itoa(len(list))}}
}

// there splits paths by whether a commit holds them, asked in dir.
func (c tablesCommits) there(dir, commit string, paths []string) (held, absent []string, ok bool) {
	if len(paths) == 0 {
		return nil, nil, true
	}
	var in strings.Builder
	for _, p := range paths {
		in.WriteString(commit + ":" + p + "\n")
	}
	out := tablesGit(c.w, dir, []byte(in.String()), "cat-file", "--batch-check")
	lines := tablesLines(out.Stdout)
	if !carriedRan(out) || len(lines) != len(paths) {
		return nil, nil, false
	}
	for i, p := range paths {
		if strings.HasSuffix(lines[i], " missing") {
			absent = append(absent, p)
		} else {
			held = append(held, p)
		}
	}
	// git calls a path missing also when a directory above it cannot be read: only a tree read whole lacks it.
	if len(absent) > 0 && !carriedRan(tablesGit(c.w, dir, nil, "ls-tree", "-r", "-z", "--full-tree", "--name-only", commit)) {
		return nil, nil, false
	}
	return held, absent, true
}

// siblings is the story files in dir, the sprint's stories directory, of the lead checkout, as paths from its top.
func (c tablesCommits) siblings(lead, dir string) (files []string, refused string) {
	names, err := c.w.FS.ReadDir(lead + "/" + dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Sprintf("the story files of the sprint cannot be listed: %v", err)
	}
	for _, n := range names {
		if strings.HasPrefix(n, ".") || !strings.HasSuffix(n, ".md") {
			continue
		}
		if _, err := c.w.FS.Stat(lead + "/" + dir + "/" + n); errors.Is(err, fs.ErrNotExist) {
			continue // a link that leads nowhere is no story file
		} else if err != nil {
			return nil, fmt.Sprintf("a story file of the sprint cannot be read: %v", err)
		}
		files = append(files, dir+"/"+n)
	}
	return files, ""
}
