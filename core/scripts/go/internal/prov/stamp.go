package prov

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"ai-dlc/internal/base"
)

func init() {
	base.Register(base.Verb{
		Name:  StampVerb,
		Usage: "(--terminal <pass-file> | --series <prefix>) [--profile <name>] [--tool-use-id <id>] [--check] <story>... | --strip <story>...",
		Run:   Stamp,
	})
}

// subject reads one file a stamp is about. The path is resolved ONCE, links followed as the system follows
// them, and that one resolved path is what is read here and written later: a path that steps back out of a
// linked directory must not be read beside the link and written beside the link's target. exit is 0 with
// the text; 1 when the file is not there; 2 when it is there and cannot be read as text. listed says that the
// name came out of a listing: what is no plain file is then never opened, since reading it can wait for ever.
func subject(w base.World, what, p string, listed bool) (phys string, raw []byte, text string, mode uint32, exit int, why string) {
	phys, err := base.PhysicalPath(w.FS, w.Cwd, p)
	var st base.Info
	if err == nil {
		st, err = w.FS.Stat(phys)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil, "", 0, 1, what + " not found: " + p
	}
	if err != nil {
		return "", nil, "", 0, 2, fmt.Sprintf("%s %s: %v", what, p, err)
	}
	if st.IsDir {
		return "", nil, "", 0, 2, fmt.Sprintf("%s %s is a directory", what, p)
	}
	if listed && !st.IsRegular {
		return "", nil, "", 0, 2, fmt.Sprintf("%s %s cannot be read: it is no plain file", what, p)
	}
	raw, err = w.FS.ReadFile(phys)
	if err != nil {
		return "", nil, "", 0, 2, fmt.Sprintf("%s %s cannot be read: %v", what, p, err)
	}
	text, ok := Text(raw)
	if !ok {
		return "", nil, "", 0, 2, fmt.Sprintf("%s %s is not UTF-8 text", what, p)
	}
	return phys, raw, text, st.Mode, 0, ""
}

// seriesPass resolves --series: the highest pass among the files in the prefix's directory whose names
// open with the prefix's last part. No character of the prefix is read as a pattern.
func seriesPass(w base.World, prefix string) (pass string, exit int, why string) {
	dir, stem := path.Split(prefix)
	listed := dir
	if listed == "" {
		listed = "."
	}
	// The directory listed is the one the prefix leads to with its links followed, so the pass picked here is
	// the file the stamp then reads under the same name.
	var names []string
	phys, err := base.PhysicalPath(w.FS, w.Cwd, listed)
	if err == nil {
		names, err = w.FS.ReadDir(phys)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", 2, fmt.Sprintf("--series '%s': %s cannot be listed: %v", prefix, listed, err)
	}
	var files []string
	for _, n := range names {
		if strings.HasPrefix(n, stem) && !(stem == "" && strings.HasPrefix(n, ".")) && isFile(w, phys+"/"+n) {
			files = append(files, n)
		}
	}
	name, ok := pickSeries(stem, files)
	if !ok {
		return "", 1, fmt.Sprintf("--series '%s' matched no <prefix>*p<N>.md pass file (repair and resolution files are not passes)", prefix)
	}
	return dir + name, 0, ""
}

// names reports whether a path written in a block names the same file as p: taken as written when
// absolute, else against where the caller stands and then against the project root. An error means neither
// is known to be p and one of them cannot be resolved; a path that is not there names another file.
func names(w base.World, ref, p string) (bool, error) {
	if ref == "" {
		return false, nil
	}
	var unresolved error
	cands := []string{ref}
	if !strings.HasPrefix(ref, "/") {
		cands = []string{w.Cwd + "/" + ref, w.Root + "/" + ref}
	}
	for _, c := range cands {
		// Each candidate is resolved the way the story was, so the two are compared as the system sees them.
		phys, err := base.PhysicalPath(w.FS, w.Cwd, c)
		if err != nil {
			if !base.NothingThere(err) {
				unresolved = err
			}
			continue
		}
		if same, err := w.FS.SameFile(phys, p); err == nil && same {
			return true, nil
		}
	}
	return false, unresolved
}

// artifactName is what a story's block names the story by: its path from the project root, links
// resolved; a story outside the root keeps the path the caller gave. phys is the story's resolved path. A
// root that cannot be resolved is an error: it does not say whether the story is outside.
func artifactName(w base.World, phys, story string) (string, error) {
	return artifactNameBy(w, phys, story, storedPath(w))
}

// artifactNameBy is artifactName with the way the root is resolved, which is the way phys was.
func artifactNameBy(w base.World, phys, story string, by resolve) (string, error) {
	root, err := by(w.Cwd, w.Root)
	if err != nil && !base.NothingThere(err) {
		return "", fmt.Errorf("the project root %s cannot be resolved: %v", w.Root, err)
	}
	if err != nil {
		return story, nil
	}
	if rel, ok := strings.CutPrefix(phys, strings.TrimRight(root, "/")+"/"); ok {
		return rel, nil
	}
	return story, nil
}

// stripStories is `provenance stamp --strip`: each story is left as the bytes a stamp hashes, every block removed
// and the whitespace at its end replaced by one newline. Everything is read and decided before the first write.
// Exit 0 done or already so; 1 a story that is not there or holds a block opened and never closed; 2 a story that
// cannot be read, a write that failed.
func stripStories(w base.World, s Schema, paths []string) base.Result {
	type story struct {
		path, phys, body string
		mode             uint32
		current          bool
	}
	var stories []story
	for _, sp := range paths {
		phys, raw, text, mode, exit, why := subject(w, "story file", sp, false)
		if exit == 2 {
			return refuse(w, StampVerb, "%s", why)
		}
		if exit != 0 {
			return base.Result{Exit: 1, Findings: []base.Finding{{Rule: RuleAbsent, Path: sp, Text: why}}}
		}
		body := storyBody(s, text)
		if strings.Contains(body, s.Open) {
			return base.Result{Exit: 1, Findings: []base.Finding{{Rule: RuleStamp, Path: sp, Text: sp + " opens a provenance block and never closes it, so it cannot be stripped; nothing was written"}}}
		}
		stories = append(stories, story{sp, phys, body, mode, string(raw) == body})
	}
	var wrote []string
	for _, st := range stories {
		if st.current {
			continue
		}
		if err := w.FS.WriteFile(st.phys, []byte(st.body), st.mode); err != nil {
			done := "nothing was written"
			if len(wrote) > 0 {
				done = "already written: " + strings.Join(wrote, ", ")
			}
			return refuse(w, StampVerb, "writing %s failed: %v; %s", st.path, err, done)
		}
		wrote = append(wrote, st.path)
	}
	fmt.Fprintf(w.Stdout, "%s --strip: stripped %d of %d story file(s); %d already in body form.\n", StampVerb, len(wrote), len(stories), len(stories)-len(wrote))
	for _, p := range wrote {
		fmt.Fprintf(w.Stdout, "  wrote %s\n", base.ShownName(p))
	}
	return base.Result{}
}

// Stamp is the verb `provenance stamp`: write the terminal pass's block onto each story, or with --check
// say whether each story carries exactly that block, writing nothing. Everything is read and decided
// before the first write, so a refusal leaves the pass and every story as they were. Exit 0 wrote or
// current; 1 a pass that cannot be stamped from, a story it does not bind, drift, or a pass or story that
// is not there; 2 usage, no schema or a broken one, a pass or story that cannot be read, a write that
// failed.
func Stamp(w base.World, args []string) base.Result {
	a, bad := parseStampArgs(args)
	if bad == "usage" {
		return base.Usage(w, StampVerb)
	}
	if bad != "" {
		return refuse(w, StampVerb, "%s", bad)
	}
	s, err := LoadSchema(w)
	if err != nil {
		return refuse(w, StampVerb, "%v", err)
	}
	if a.Strip {
		return stripStories(w, s, a.Stories)
	}
	fail := func(exit int, rule, p, why string) base.Result {
		if exit == 2 {
			return refuse(w, StampVerb, "%s", why)
		}
		return base.Result{Exit: 1, Findings: []base.Finding{{Rule: rule, Path: p, Text: why}}}
	}
	pass := a.Terminal
	if pass == "" {
		var exit int
		var why string
		if pass, exit, why = seriesPass(w, a.Series); exit != 0 {
			return fail(exit, RuleStamp, a.Series, why)
		}
	}
	passPhys, passRaw, passText, passMode, exit, why := subject(w, "terminal pass file", pass, a.Terminal == "")
	if exit != 0 {
		return fail(exit, RuleAbsent, pass, why)
	}
	plan, exit, why := decidePass(s, a.Profile, pass, passText, a.ToolUseID)
	if exit != 0 {
		return fail(exit, RuleStamp, pass, why)
	}

	type story struct {
		path string // as the caller gave it, for messages
		phys string // the one file that was read, and the one that is written
		mode uint32
		ans  storyAnswer
	}
	var stories []story
	var unbound []string
	for _, sp := range a.Stories {
		phys, _, text, mode, exit, why := subject(w, "story file", sp, false)
		if exit != 0 {
			return fail(exit, RuleAbsent, sp, why)
		}
		if plan.OneShot {
			bound, err := names(w, plan.Pass.Get("artifact"), phys)
			if err != nil {
				return refuse(w, StampVerb, "the story the one-shot %s names cannot be resolved: %v", pass, err)
			}
			if !bound {
				unbound = append(unbound, sp)
				continue
			}
		}
		artifact := storyArtifact(s, text)
		named, err := names(w, artifact, phys)
		if err != nil {
			return refuse(w, StampVerb, "the artifact the block of %s names cannot be resolved: %v", sp, err)
		}
		if !named {
			if artifact, err = artifactName(w, phys, sp); err != nil {
				return refuse(w, StampVerb, "%s: %v", sp, err)
			}
		}
		stories = append(stories, story{sp, phys, mode, decideStory(s, plan, text, artifact)})
	}
	if len(unbound) > 0 {
		doing := "stamped"
		if a.Check {
			doing = "checked"
		}
		return fail(1, RuleStamp, pass, fmt.Sprintf("the one-shot reviewed '%s', which is not the story being %s: %s. A one-shot binds only the story its artifact field names", plan.Pass.Get("artifact"), doing, strings.Join(unbound, ", ")))
	}

	if a.Check {
		var drift []base.Finding
		for _, st := range stories {
			if !st.ans.Current && !st.ans.Legacy {
				drift = append(drift, base.Finding{Rule: RuleDrift, Path: st.path, Text: st.ans.Why})
			}
		}
		if len(drift) > 0 {
			return base.Result{Exit: 1, Findings: drift}
		}
		fmt.Fprintf(w.Stdout, "%s --check: OK (%d story file(s) current)\n", StampVerb, len(stories))
		return base.Result{}
	}

	var wrote []string
	failed := func(p string, err error) base.Result {
		done := "nothing was written"
		if len(wrote) > 0 {
			done = "already written: " + strings.Join(wrote, ", ")
		}
		return refuse(w, StampVerb, "writing %s failed: %v; %s", p, err, done)
	}
	if plan.Backfill {
		if data, changed := backfill(passRaw, plan.Blocks, plan.ToolUseID); changed {
			if err := w.FS.WriteFile(passPhys, data, passMode); err != nil {
				return failed(pass, err)
			}
			wrote = append(wrote, pass)
			fmt.Fprintf(w.Stdout, "  backfilled tool_use_id in the terminal pass: %s\n", base.ShownName(pass))
		}
	}
	stamped := 0
	for _, st := range stories {
		if st.ans.Current {
			continue
		}
		if err := w.FS.WriteFile(st.phys, []byte(st.ans.New), st.mode); err != nil {
			return failed(st.path, err)
		}
		wrote = append(wrote, st.path)
		stamped++
	}
	verdict := "one-shot, no verdict"
	if plan.Verdict != "" {
		verdict = "verdict " + plan.Verdict
	}
	fmt.Fprintf(w.Stdout, "%s: stamped %d of %d story file(s) from %s (%s); %d already current.\n", StampVerb, stamped, len(stories), base.ShownName(pass), verdict, len(stories)-stamped)
	for _, st := range stories {
		if !st.ans.Current {
			fmt.Fprintf(w.Stdout, "  wrote %s\n", base.ShownName(st.path))
		}
	}
	return base.Result{}
}
