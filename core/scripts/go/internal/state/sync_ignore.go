package state

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// SyncIgnoreVerb writes, or with --check compares, the block of ignore patterns in the project's
// .gitignore that keeps per-run pipeline state out of git.
const SyncIgnoreVerb = "sync ignore"

// The rules sync ignore reports under.
const (
	syncIgnoreRuleMissing = "sync-ignore-missing"
	syncIgnoreRuleStale   = "sync-ignore-stale"
)

const syncIgnoreFile = ".gitignore"

// syncIgnoreProgram is how a printed command names the program: its entry file in a project, from the root.
const syncIgnoreProgram = base.UpdateProgramPath

func init() {
	base.Register(base.Verb{Name: SyncIgnoreVerb, Usage: "[--check | --remove]", Run: SyncIgnore})
}

// SyncIgnore is the verb.
func SyncIgnore(w base.World, args []string) base.Result {
	check := false
	switch {
	case len(args) == 0:
	case len(args) == 1 && args[0] == "--check":
		check = true
	case len(args) == 1 && args[0] == "--remove":
		return syncIgnoreRemove(w)
	default:
		return base.Usage(w, SyncIgnoreVerb)
	}
	// A key in another letter case is not the key: the declaration is read by its exact keys only.
	if at, err := record.StatefileSchemaPath(w); err == nil {
		if data, err := w.FS.ReadFile(at); err == nil {
			if v, err := syncJSONParse(data); err != nil {
				return base.Refuse(w, "%s: the declaration of state paths cannot be read (%v); %s is not touched", SyncIgnoreVerb, err, syncIgnoreFile)
			} else if twice, is := syncIgnoreRepeated(v); is {
				return base.Refuse(w, "%s: the declaration of state paths gives the key %q twice in one object; %s is not touched", SyncIgnoreVerb, twice, syncIgnoreFile)
			} else if bad := syncIgnoreMisspelt(v); bad != "" {
				return base.Refuse(w, "%s: the declaration of state paths holds the key %q, which is one of its keys in another letter case; %s is not touched", SyncIgnoreVerb, bad, syncIgnoreFile)
			}
		}
	}
	schema, err := record.StatefileSchemaRead(w)
	if err != nil {
		return base.Refuse(w, "%s: the declaration of state paths cannot be read (%v); %s is not touched", SyncIgnoreVerb, err, syncIgnoreFile)
	}
	var patterns []string
	for _, e := range schema.Entries {
		if e.Ignore != "" {
			patterns = append(patterns, e.Ignore)
		}
	}
	want, err := syncIgnoreBlock(schema.BlockBegin, schema.BlockEnd, patterns)
	if err != nil {
		return base.Refuse(w, "%s: the declaration of state paths cannot be rendered: %v; %s is not touched", SyncIgnoreVerb, err, syncIgnoreFile)
	}

	text, mode, _, err := syncIgnoreRead(w)
	if err != nil {
		return base.Refuse(w, "%s: %s %v", SyncIgnoreVerb, syncIgnoreFile, err)
	}

	state, next := syncIgnoreJudge(text, want)
	if check {
		switch state {
		case syncIgnoreMissing:
			return base.Result{Exit: 1, Findings: []base.Finding{{Rule: syncIgnoreRuleMissing, Path: syncIgnoreFile,
				Text: "carries no AI/DLC transient-state block; write it with `" + syncIgnoreProgram + " " + SyncIgnoreVerb + "`"}}}
		case syncIgnoreStale, syncIgnoreOpen:
			text := "the AI/DLC transient-state block is not what the declaration of state paths renders, or there is more than one; it is a rendered region: change the declaration, then run `" + syncIgnoreProgram + " " + SyncIgnoreVerb + "`"
			if state == syncIgnoreOpen {
				text = "an AI/DLC transient-state block begins and no line closes it; close or remove it by hand, then run `" + syncIgnoreProgram + " " + SyncIgnoreVerb + "`"
			}
			return base.Result{Exit: 1, Findings: []base.Finding{{Rule: syncIgnoreRuleStale, Path: syncIgnoreFile, Text: text}}}
		}
		fmt.Fprintf(w.Stdout, "%s: transient-state block current (%d pattern(s))\n", SyncIgnoreVerb, len(patterns))
		return base.Result{}
	}

	if w, err = base.OwnGitWorld(w, w.Root); err != nil {
		return base.Refuse(w, "%s: %v; %s is not touched", SyncIgnoreVerb, err, syncIgnoreFile)
	}
	switch state {
	case syncIgnoreOpen:
		return base.Refuse(w, "%s: an AI/DLC transient-state block begins in %s and no line closes it; nothing is cut on a guess and the file is not touched: close or remove the block by hand, then run this again", SyncIgnoreVerb, syncIgnoreFile)
	case syncIgnoreCurrent:
		fmt.Fprintf(w.Stdout, "%s: transient-state block already current (%d pattern(s))\n", SyncIgnoreVerb, len(patterns))
	default:
		if err := syncIgnoreWrite(w, next, mode); err != nil {
			return base.Refuse(w, "%s: cannot write %s: %v", SyncIgnoreVerb, syncIgnoreFile, err)
		}
		fmt.Fprintf(w.Stdout, "%s: transient-state block written (%d pattern(s))\n", SyncIgnoreVerb, len(patterns))
	}
	return syncIgnoreTracked(w, patterns)
}

// syncIgnoreRead is the project's .gitignore and its mode. there is false when it has none.
func syncIgnoreRead(w base.World) (text string, mode uint32, there bool, err error) {
	path := w.Root + "/" + syncIgnoreFile
	st, err := w.FS.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", 0o644, false, nil
	case err != nil:
		return "", 0, false, fmt.Errorf("cannot be read: %w", err)
	case !st.IsRegular:
		return "", 0, false, errors.New("is not a plain file")
	}
	data, err := w.FS.ReadFile(path)
	if err != nil {
		return "", 0, false, fmt.Errorf("cannot be read: %w", err)
	}
	if mode = st.Mode & 0o777; mode == 0 {
		mode = 0o644
	}
	return string(data), mode, true, nil
}

// syncIgnoreWrite writes the file the system opens under the name: a .gitignore that is a link is written where it
// leads.
func syncIgnoreWrite(w base.World, text string, mode uint32) error {
	to, err := base.PhysicalPath(w.FS, w.Cwd, w.Root+"/"+syncIgnoreFile)
	if err != nil {
		return err
	}
	return w.FS.WriteFile(to, []byte(text), mode)
}

// syncIgnoreRemove takes every block out of the .gitignore, as an uninstall does. It prints `removed=yes`, or
// `removed=no` where there is no file or no block. Exit 1: the file stays as it is, since what is ours cannot be told in
// it. Exit 2: the declaration or the file cannot be read, or the file cannot be written.
func syncIgnoreRemove(w base.World) base.Result {
	refuse := func(what string, err error) base.Result {
		return base.Refuse(w, "%s --remove: %s %v; %s is not touched", SyncIgnoreVerb, what, err, syncIgnoreFile)
	}
	text, mode, there, err := syncIgnoreRead(w)
	if err != nil {
		return refuse(syncIgnoreFile, err)
	}
	if !there {
		fmt.Fprintln(w.Stdout, "removed=no")
		return base.Result{}
	}
	var data []byte
	at, err := record.StatefileSchemaPath(w)
	if err == nil {
		data, err = w.FS.ReadFile(at)
	}
	var begin, end string
	if err == nil {
		begin, end, err = syncIgnoreMarkers(data)
	}
	if err != nil {
		return refuse("the declaration of state paths, which gives the lines the block stands between, cannot be read:", err)
	}
	next, found, why := syncIgnoreCut(text, begin, end)
	switch {
	case !found:
		fmt.Fprintln(w.Stdout, "removed=no")
		return base.Result{}
	case why != "":
		return base.Result{Exit: 1, Findings: []base.Finding{{Rule: syncIgnoreRuleStale, Path: syncIgnoreFile,
			Text: why + ", so it is left as it is. Delete our lines by hand: each block starts at the first of these lines and should end at the second: `" + begin + "` and `" + end + "`"}}}
	}
	if err := syncIgnoreWrite(w, next, mode); err != nil {
		return base.Refuse(w, "%s --remove: cannot write %s: %v", SyncIgnoreVerb, syncIgnoreFile, err)
	}
	fmt.Fprintln(w.Stdout, "removed=yes")
	return base.Result{}
}

// syncIgnoreTracked names every pattern git still tracks a path under: an ignore rule does nothing to a
// tracked file, and nothing here untracks one. Outside a git repository it says nothing.
func syncIgnoreTracked(w base.World, patterns []string) base.Result {
	if out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"git", "rev-parse", "--git-dir"}, Env: []string{"LC_ALL=C"}}); out.Err != nil || out.Exit != 0 {
		if !record.NoRepository(w, w.Root, out) {
			return base.Refuse(w, "%s: the block is in place, but git could not say whether a path under it is still tracked%s", SyncIgnoreVerb, base.GitSaid(out))
		}
		return base.Result{}
	}
	var still []string
	for _, pat := range patterns {
		out := base.Git(w, w.Root, "ls-files", "-z", "--", pat, strings.TrimSuffix(pat, "/"))
		if out.Err != nil || out.Exit != 0 {
			return base.Refuse(w, "%s: the block is in place, but git could not say whether %s is still tracked: %s", SyncIgnoreVerb, base.ShownName(pat), base.ShownName(string(bytes.TrimRight(out.Stderr, "\n"))))
		}
		if n := bytes.Count(out.Stdout, []byte{0}); n > 0 {
			still = append(still, fmt.Sprintf("%s(%d)", pat, n))
		}
	}
	if len(still) > 0 {
		fmt.Fprintf(w.Stdout, "  NOTE: these transient paths are still TRACKED, and the ignore rule does not untrack them:\n    %s\n", base.ShownName(strings.Join(still, " ")))
		fmt.Fprintf(w.Stdout, "    Untrack with: git rm -r --cached <path>   (then commit). Not done here: rewriting\n    your index is the operator's call.\n")
	}
	return base.Result{}
}
