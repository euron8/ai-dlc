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
const syncIgnoreProgram = "scripts/ai-dlc/go/ai-dlc-update"

func init() {
	base.Register(base.Verb{Name: SyncIgnoreVerb, Usage: "[--check]", Run: SyncIgnore})
}

// SyncIgnore is the verb.
func SyncIgnore(w base.World, args []string) base.Result {
	check := false
	switch {
	case len(args) == 0:
	case len(args) == 1 && args[0] == "--check":
		check = true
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

	path := w.Root + "/" + syncIgnoreFile
	text, mode := "", uint32(0o644)
	st, err := w.FS.Stat(path)
	switch {
	case err == nil && !st.IsRegular:
		return base.Refuse(w, "%s: %s is not a plain file", SyncIgnoreVerb, syncIgnoreFile)
	case err == nil:
		data, rerr := w.FS.ReadFile(path)
		if rerr != nil {
			return base.Refuse(w, "%s: %s cannot be read: %v", SyncIgnoreVerb, syncIgnoreFile, rerr)
		}
		text = string(data)
		if st.Mode&0o777 != 0 {
			mode = st.Mode & 0o777
		}
	case !errors.Is(err, fs.ErrNotExist):
		return base.Refuse(w, "%s: %s cannot be read: %v", SyncIgnoreVerb, syncIgnoreFile, err)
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
		// The file the system opens under the name: a .gitignore that is a link is written where it leads.
		to, err := base.PhysicalPath(w.FS, w.Cwd, path)
		if err == nil {
			err = w.FS.WriteFile(to, []byte(next), mode)
		}
		if err != nil {
			return base.Refuse(w, "%s: cannot write %s: %v", SyncIgnoreVerb, syncIgnoreFile, err)
		}
		fmt.Fprintf(w.Stdout, "%s: transient-state block written (%d pattern(s))\n", SyncIgnoreVerb, len(patterns))
	}
	return syncIgnoreTracked(w, patterns)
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
			return base.Refuse(w, "%s: the block is in place, but git could not say whether %s is still tracked: %s", SyncIgnoreVerb, pat, bytes.TrimRight(out.Stderr, "\n"))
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
