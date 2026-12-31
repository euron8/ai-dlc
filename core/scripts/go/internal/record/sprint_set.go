package record

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// SprintSetVerb writes a story's entry, its deferred ACs, and the sprint's planned close and variant into every view.
const SprintSetVerb = "sprint set"

// SprintSetUsage is the verb's arguments.
const SprintSetUsage = "[--planned-close <UTC>] [--variant <v>] [--story <key|story file|index> [--add [--key <id>] [--refile]] [--deferred-acs <ids|none>] [--clear-ac <id> [--listed-in-error]]] [--sprint <N>] [--root <dir>]"

// SprintSetGroundAsk names one id of one story, for the check that it was listed in error.
type SprintSetGroundAsk struct {
	Tree   string // the tree that is written
	Sprint int
	Key    string // the story's entry
	File   string // the story file, from the root of the tree
	ID     string
}

// SprintSetRead is one file as the check read it.
type SprintSetRead struct {
	Path string
	Data []byte
}

// SprintSetGround is the check's answer: why it is not proved, line by line, or the lines that name the ground.
type SprintSetGround struct {
	Refusal []string
	Lines   []string
	Read    []SprintSetRead // looked at again before a view is written
}

// SprintSetGroundOf is the check. The readers it needs belong to higher packages, so the caller hands it in. An error
// is something that is there and could not be read.
type SprintSetGroundOf func(w base.World, ask SprintSetGroundAsk) (SprintSetGround, error)

// sprintSetArgs reads the arguments. Every flag stands once, and none has an empty value but --deferred-acs, which
// answers for its own.
func sprintSetArgs(args []string) (map[string]string, bool) {
	takes := map[string]bool{"--planned-close": true, "--variant": true, "--story": true, "--add": false, "--key": true, "--refile": false, "--deferred-acs": true,
		"--clear-ac": true, "--listed-in-error": false, "--sprint": true, "--root": true}
	vals, ok := sprintArgs(args, takes)
	if !ok {
		return nil, false
	}
	words := 0
	for flag, v := range vals {
		if v == "" && flag != "--deferred-acs" {
			return nil, false
		}
		if words++; takes[flag] {
			words++
		}
	}
	has := func(flag string) bool { _, given := vals[flag]; return given }
	story := has("--add") || has("--deferred-acs") || has("--clear-ac")
	if words != len(args) || story != has("--story") || !story && !has("--planned-close") && !has("--variant") ||
		(has("--key") || has("--refile")) && !has("--add") || has("--listed-in-error") && !has("--clear-ac") || has("--clear-ac") && (has("--add") || has("--deferred-acs")) ||
		has("--sprint") && !sprintDigits.MatchString(vals["--sprint"]) {
		return nil, false
	}
	return vals, true
}

// SprintSet is the verb. Every view's new bytes are decided first; then every file read is looked at again and nothing
// is written if one changed; then the writes. A second run with the same arguments writes nothing, and one after a
// failure between the two views completes the write. ground is asked only for --listed-in-error.
func SprintSet(w base.World, args []string, ground SprintSetGroundOf) base.Result {
	vals, ok := sprintSetArgs(args)
	if !ok {
		return base.Usage(w, SprintSetVerb)
	}
	if v, given := vals["--planned-close"]; given && !SprintTimeOK(v) {
		return base.Refuse(w, "sprint set: --planned-close %q is not a time of the form YYYY-MM-DDTHH:MM:SSZ", v)
	}
	if v, given := vals["--variant"]; given && !SprintVariantOK(v) {
		return base.Refuse(w, "sprint set: --variant %q is not one word of letters, digits, `.`, `_` and `-` that begins with a letter or a digit, other than `none`", v)
	}
	if v, given := vals["--key"]; given && !sprintSetKeyRE.MatchString(v) {
		return base.Refuse(w, "sprint set: --key %q is not a key of letters, digits, `.`, `_` and `-` that begins with a letter or a digit", v)
	}
	st, err := sprintStorySetupOf(w, vals)
	if err != nil {
		return sprintStoryError(w, SprintSetVerb, SprintSetVerb, st.Tree, err)
	}
	ask := sprintSetAsk{Tree: st.Tree, Sprint: st.Ask.Sprint, Planned: vals["--planned-close"], Variant: vals["--variant"], Story: st.Ask.Story,
		Add: vals["--add"] != "", Key: vals["--key"], Refile: vals["--refile"] != "", Clear: vals["--clear-ac"], Listed: vals["--listed-in-error"] != "", Selected: st.Ask.Selected, Stories: st.S.StoriesDir(st.Ask.Sprint)}
	_, ask.HasSprint = vals["--sprint"]
	if _, given := vals["--root"]; given || st.Tree != w.Root {
		ask.Root = st.Tree
	}
	if v, given := vals["--deferred-acs"]; given {
		why := ""
		if ask.Acs, why = sprintSetAcs(st.S, v); why != "" {
			return base.Refuse(w, "sprint set: --deferred-acs: %s", why)
		}
		ask.HasAcs = true
	}
	if ask.Clear != "" && !st.S.DeferredIDRE.MatchString(ask.Clear) {
		return base.Refuse(w, "sprint set: --clear-ac %q is not an AC id", ask.Clear)
	}
	if ask.Story != "" && !st.None {
		refusal, err := sprintSetStory(w, st, &ask)
		if err != nil {
			return sprintResult(w, SprintSetVerb, err)
		}
		if refusal != "" {
			return sprintSetSay(w, sprintSetRefuse(refusal))
		}
	}
	own := st.Tree + "/" + ask.Stories + "/" + ask.Name
	p := sprintSetDecide(st.S, st.Views, ask, func(view string, e SprintEntry) (string, []string, bool) {
		one, many := st.IO.Resolve(view, e, ask.Sprint)
		if one == "" || ask.Name == "" {
			return one, many, false
		}
		same, err := w.FS.SameFile(sprintUnder(st.Tree, one), own)
		if err != nil {
			sprintNote(st.Fault, sprintBroken("cannot tell whether %s and %s are one file: %v", base.ShownName(one), base.ShownName(own), err))
		}
		return one, many, same && err == nil
	})
	if *st.Fault != nil {
		return sprintResult(w, SprintSetVerb, *st.Fault)
	}
	if p.Refusal != nil {
		return sprintSetSay(w, p)
	}
	var proved SprintSetGround
	if ask.Listed {
		if ask.Name == "" {
			return sprintSetSay(w, sprintSetRefuse(fmt.Sprintf("the entry `%s` leads to no story file of sprint %d, so nothing proves that %s was listed in error.", p.Key, ask.Sprint, ask.Clear)))
		}
		if proved, err = ground(w, SprintSetGroundAsk{Tree: st.Tree, Sprint: ask.Sprint, Key: p.Key, File: ask.Stories + "/" + ask.Name, ID: ask.Clear}); err != nil {
			return sprintResult(w, SprintSetVerb, err)
		}
		if proved.Refusal != nil {
			return sprintSetSay(w, sprintSetRefuse(proved.Refusal...))
		}
		for _, r := range proved.Read {
			*st.Seen = append(*st.Seen, sprintSeen{Path: r.Path, Kind: sprintIsAFile, Data: r.Data})
		}
	}
	if len(p.Writes) > 0 {
		if linked := sprintAliased(w, []string{st.Views[0].Path, st.Views[1].Path}); linked != "" {
			return sprintSetSay(w, sprintSetPlan{Exit: 1, Refusal: []string{linked}})
		}
		if err := sprintUnchanged(w, *st.Seen); err != nil {
			return sprintResult(w, SprintSetVerb, err)
		}
	}
	var written []string
	for _, wr := range p.Writes {
		err := sprintStill(w, *st.Seen, wr.Path)
		if err == nil {
			err = sprintWrite(w, wr.Path, []byte(wr.Data), wr.View+" set")
		}
		if err != nil {
			res := sprintResult(w, SprintSetVerb, err)
			if len(written) > 0 {
				fmt.Fprintf(w.Stderr, "sprint set: the earlier writes are in place (%s); re-run to complete.\n", base.ShownName(strings.Join(written, "; ")))
			}
			return res
		}
		written = append(written, wr.Path)
	}
	for _, ln := range append(p.Lines, proved.Lines...) {
		fmt.Fprintln(w.Stdout, base.ShownName(ln))
	}
	return base.Result{Values: map[string]string{"outcome": SprintOutcomePass}}
}

// sprintSetSay prints a refusal, each of its lines on a line of its own, so a command in it can be typed as it stands.
func sprintSetSay(w base.World, p sprintSetPlan) base.Result {
	for i, ln := range p.Refusal {
		if i == 0 && !strings.HasPrefix(ln, SprintSetVerb+": ") {
			ln = SprintSetVerb + ": " + ln
		}
		fmt.Fprintln(w.Stderr, base.ShownName(ln))
	}
	return base.Result{Exit: p.Exit}
}

// sprintSetStory finds the story file that --story leads to and, for --add, reads its status. A path is that file only
// when the file system says so: a file of the same name in another sprint's directory is another story. A key leads
// to the file its entry leads to.
func sprintSetStory(w base.World, st sprintStorySetup, ask *sprintSetAsk) (refusal string, err error) {
	dir := st.Tree + "/" + ask.Stories
	listed, err := w.FS.ReadDir(dir)
	if err != nil && !base.NothingThere(err) {
		return "", sprintBroken("the story files of sprint %d cannot be listed: %v", ask.Sprint, err)
	}
	// own is the sprint's story file that the path p leads to, "" for none.
	own := func(p string) (string, error) {
		name := sprintSetOwn(p, listed)
		there, err := sprintIsFile(w, p)
		if err != nil || !there || name == "" {
			return "", err
		}
		same, err := w.FS.SameFile(p, dir+"/"+name)
		if err != nil {
			return "", sprintBroken("cannot tell whether %s is the story file %s: %v", base.ShownName(p), base.ShownName(name), err)
		}
		if !same {
			return "", nil
		}
		return name, nil
	}
	if strings.Contains(ask.Story, "/") {
		if ask.Name, err = own(sprintUnder(st.Tree, ask.Story)); err != nil {
			return "", err
		}
		if ask.Name == "" {
			return fmt.Sprintf("--story %s is no story file of sprint %d: those stand in %s. A relative path is read from %s.", ask.Story, ask.Sprint, dir, st.Tree), nil
		}
	} else {
		keyed := false
		for _, v := range st.Views {
			e, n := sprintSetFind(v.File, ask.Story)
			if n == 0 {
				continue
			}
			keyed = true
			if one, _ := st.IO.Resolve(v.View, e, ask.Sprint); one != "" && ask.Name == "" {
				if ask.Name, err = own(sprintUnder(st.Tree, one)); err != nil {
					return "", err
				}
			}
		}
		if !keyed {
			ask.Name = sprintSetPick(ask.Story, listed)
		}
		if ask.Name != "" {
			if ask.Name, err = own(dir + "/" + ask.Name); err != nil {
				return "", err
			}
		}
	}
	if !ask.Add || ask.Name == "" {
		return "", nil
	}
	text, there, err := sprintReadSeen(w, st.Seen, dir+"/"+ask.Name)
	if err != nil {
		return "", err
	}
	if !there {
		return "", sprintBroken("%s/%s went away while this ran; nothing was written. Re-run.", base.ShownName(dir), base.ShownName(ask.Name))
	}
	status, how, ok := st.S.StoryFileStatus(sprintFold(text))
	if ask.Status = status; ok && status == "" {
		how = "its `status:` is empty"
	}
	ask.NoStatus = how
	return "", nil
}
