package state

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// The words of the answer about an automatic handoff, always the last line on standard output.
const (
	StoryTransitionFire     = "SEAM-C: FIRE"
	StoryTransitionContinue = "SEAM-C: CONTINUE "
)

// The keys of Result.Values, and the values each can hold.
const (
	StoryTransitionSeamKey      = "seam" // fire, continue, or "" when the seam was not asked for
	StoryTransitionSeamFire     = "fire"
	StoryTransitionSeamContinue = "continue"
	StoryTransitionFailedKey    = "failed" // the step of --worktree that failed
	StoryTransitionFailedDerive = "derive"
	StoryTransitionFailedCommit = "commit"
)

// The two settings the seam answer is made from.
const (
	storyTransitionModeKey     = "AI_DLC_AUTO_HANDOFF_MODE"
	storyTransitionExcludedKey = "AI_DLC_AUTO_HANDOFF_SEAMS_EXCLUDED"
)

// storyTransitionSyncSubject opens the subject of the commit that syncs the two views.
const storyTransitionSyncSubject = "sprint-status" + ": sync views for story "

const storyTransitionUsage = "<story-id> <from-status> <to-status> <teammate> [--no-seam] [--worktree <dir>] [-- <snapshot update op> ...]"

// storyTransitionCall is one call's arguments, read.
type storyTransitionCall struct {
	Story, From, To, Teammate string
	NoSeam                    bool
	Worktree                  string // "" when --worktree was not given
	Ops                       []string
}

// storyTransitionToken says whether a text is a plain token: ASCII letters, digits, ".", "_" and "-", not empty.
func storyTransitionToken(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; !base.IsAlnumC(c) && c != '.' && c != '_' && c != '-' {
			return false
		}
	}
	return s != ""
}

// storyTransitionParse reads the arguments. usage is true for a call with too few of them; bad is why any other
// call cannot be read.
func storyTransitionParse(args []string) (call storyTransitionCall, usage bool, bad string) {
	if len(args) < 4 {
		return call, true, ""
	}
	call.Story, call.From, call.To, call.Teammate = args[0], args[1], args[2], args[3]
	rest := args[4:]
	for len(rest) > 0 && rest[0] != "--" {
		switch rest[0] {
		case "--no-seam":
			call.NoSeam = true
			rest = rest[1:]
		case "--worktree":
			if len(rest) < 2 || rest[1] == "" {
				return call, false, "--worktree needs a directory"
			}
			if rest[1][0] == '-' {
				return call, false, fmt.Sprintf("the --worktree directory %q opens with a hyphen; name it with ./ before it", rest[1])
			}
			call.Worktree = rest[1]
			rest = rest[2:]
		default:
			return call, false, "snapshot ops follow a literal --; got '" + rest[0] + "'"
		}
	}
	for _, v := range args[:4] {
		if !storyTransitionToken(v) {
			return call, false, fmt.Sprintf("%q is not a plain token (letters, digits, . _ -)", v)
		}
	}
	if len(rest) > 0 {
		call.Ops = rest[1:]
	}
	for _, op := range call.Ops {
		switch op {
		case "-h", "--help":
			return call, false, op + " after -- asks the snapshot writer for its help and writes no row; ask it on its own"
		case "--snapshot":
			return call, false, "--snapshot after -- would send the row to another file; the row goes to the project's own snapshot"
		}
	}
	return call, false, ""
}

// storyTransitionRow is the text of a transition's activity line, without its time.
func storyTransitionRow(story, from, to, teammate string) string {
	return "story " + story + " " + from + "->" + to + " (" + teammate + ")"
}

// storyTransitionEntry is what the match reads of one entry of the implementation view.
type storyTransitionEntry struct {
	Key  string
	File string // the one story file the entry resolves to, "" for none or several
}

var (
	storyTransitionSprintRE = regexp.MustCompile(`^s([0-9]+)-`)
	storyTransitionIndexRE  = regexp.MustCompile(`^[0-9]+([.-][0-9]+)*$`)
)

// storyTransitionPick finds the one entry a story id names: the entry whose key is the id, else the entry whose
// story file gives the id's index (record.StoryIndex). The id is s<N>-<index>, or an index of several numbers
// written with dots or hyphens. An id that carries a sprint names only a story of the view's own sprint. bad says
// why there is no such entry.
func storyTransitionPick(id string, sprint int, entries []storyTransitionEntry) (e storyTransitionEntry, bad string) {
	var hits []storyTransitionEntry
	for _, e := range entries {
		if e.Key == id {
			hits = append(hits, e)
		}
	}
	if len(hits) == 0 {
		idx, sprinted := id, false
		if m := storyTransitionSprintRE.FindStringSubmatch(id); m != nil {
			idx, sprinted = id[len(m[0]):], true
			n := strings.TrimLeft(m[1], "0")
			if n == "" {
				n = "0"
			}
			if n != strconv.Itoa(sprint) {
				return e, fmt.Sprintf("story '%s' is of sprint %s and the implementation view is of sprint %d", id, m[1], sprint)
			}
		}
		if !storyTransitionIndexRE.MatchString(idx) || !sprinted && !strings.ContainsAny(idx, ".-") {
			return e, "story '" + id + "' is no entry key and not an <e>.<i> or s<N>-<index> id"
		}
		idx = strings.ReplaceAll(idx, ".", "-")
		for _, e := range entries {
			name := e.File[strings.LastIndex(e.File, "/")+1:]
			if record.StoryIndex(name) == idx {
				hits = append(hits, e)
			}
		}
	}
	switch {
	case len(hits) == 0:
		return e, "story '" + id + "' matches no entry of the implementation view"
	case len(hits) > 1:
		return e, "story '" + id + "' matches more than one entry of the implementation view"
	case hits[0].File == "":
		return e, "story '" + id + "' does not resolve to one story file under the implementation view"
	}
	return hits[0], ""
}

// storyTransitionPattern says whether a path, read from the worktree wt as git is given it, could be a pattern to
// git and not one name: it holds *, ?, a square bracket or a backslash, or opens with a colon.
func storyTransitionPattern(wt, file string) bool {
	rel := strings.TrimPrefix(file, wt+"/")
	return strings.ContainsAny(rel, `*?[]\`) || strings.HasPrefix(rel, ":")
}

// storyTransitionDepth is how many objects and arrays of the settings file may stand inside one another, the
// outermost object counted.
const storyTransitionDepth = 128

// storyTransitionUnit reads the UTF-16 unit of an escape \uXXXX that opens s.
func storyTransitionUnit(s []byte) (unit uint64, ok bool) {
	if len(s) < 6 || s[0] != '\\' || s[1] != 'u' {
		return 0, false
	}
	unit, err := strconv.ParseUint(string(s[2:6]), 16, 16)
	return unit, err == nil
}

// storyTransitionReadable is asked of a text that is JSON. It is false when a string holds the escape of a high
// surrogate with no escape of a low one right behind it, when the text nests deeper than storyTransitionDepth, and
// when it is not valid UTF-8.
func storyTransitionReadable(text []byte) bool {
	if !utf8.Valid(text) {
		return false
	}
	depth, inString := 0, false
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case inString && c == '\\':
			unit, ok := storyTransitionUnit(text[i:])
			if !ok {
				i++ // the escaped byte
				continue
			}
			i += 5
			if unit >= 0xd800 && unit <= 0xdbff {
				low, ok := storyTransitionUnit(text[i+1:])
				if !ok || low < 0xdc00 || low > 0xdfff {
					return false
				}
				i += 6
			}
		case c == '"':
			inString = !inString
		case inString:
		case c == '{' || c == '[':
			if depth++; depth > storyTransitionDepth {
				return false
			}
		case c == '}' || c == ']':
			depth--
		}
	}
	return true
}

// storyTransitionSettings reads the mode and the excluded seams from the settings file's text. ok is false for a
// text that is not one JSON object or that storyTransitionReadable refuses, an env that is not an object, or a value
// of the two that is not a string; an absent or null env or value reads as "". Names are matched by their exact letters, and of a name given twice the
// last one counts.
func storyTransitionSettings(text []byte) (mode, excluded string, ok bool) {
	var top, env map[string]json.RawMessage
	if err := json.Unmarshal(text, &top); err != nil || top == nil || !storyTransitionReadable(text) {
		return "", "", false
	}
	if raw, has := top["env"]; has {
		if err := json.Unmarshal(raw, &env); err != nil {
			return "", "", false
		}
	}
	read := func(key string) (v string) {
		if raw, has := env[key]; has && json.Unmarshal(raw, &v) != nil {
			ok = false
		}
		return v
	}
	ok = true
	mode, excluded = read(storyTransitionModeKey), read(storyTransitionExcludedKey)
	return mode, excluded, ok
}

// storyTransitionQuote puts a text in single quotes; one holding a control byte is escaped, so it stays one line.
func storyTransitionQuote(s string) string {
	for i := 0; i < len(s); i++ {
		if base.IsCntrlC(s[i]) {
			return strconv.Quote(s)
		}
	}
	return "'" + s + "'"
}

// storyTransitionBlanks is what is dropped from the excluded list before it is split at its commas.
var storyTransitionBlanks = strings.NewReplacer(" ", "", "\t", "", "\n", "", "\r", "", "\v", "", "\f", "", "\x00", "")

// storyTransitionSeam is the answer: it fires only for the one mode that reaches seam C, with C not excluded and
// the settings read.
func storyTransitionSeam(mode, excluded string, readable bool) (line, seam string) {
	reason := ""
	switch {
	case !readable:
		reason = "settings file unreadable"
	case mode == "deploy-only":
		reason = "mode deploy-only reaches Seam A only"
	case mode != "safe-seam":
		reason = "auto_handoff_mode is off (" + storyTransitionModeKey + "=" + storyTransitionQuote(mode) + ")"
	case strings.Contains(","+storyTransitionBlanks.Replace(excluded)+",", ",C,"):
		reason = "Seam C is in " + storyTransitionExcludedKey
	default:
		return StoryTransitionFire, StoryTransitionSeamFire
	}
	return StoryTransitionContinue + reason, StoryTransitionSeamContinue
}

// storyTransitionUndo is the command that puts the views back, for a shell to read as it stands.
func storyTransitionUndo(wt string, views []string) string {
	return storyTransitionAt(wt) + " checkout -- " + strings.Join(views, " ")
}

func storyTransitionAt(wt string) string {
	if base.ShownName(wt) != wt {
		return "git -C " + base.ShellControlWord(wt)
	}
	return "git -C '" + strings.ReplaceAll(wt, "'", `'\''`) + "'"
}

// storyTransitionOthers is the views that hold something written beside this call, by another process or by a hook of the
// project. had is what they held before the derive, now what they hold when it is asked, after the derive or after a commit
// that failed. A view is the derive's own when the derive read what had holds and
// its write still stands, and untouched when it was not written and holds what it held.
func storyTransitionOthers(views []string, had, now map[string]string, derived []record.SprintDerived) []string {
	wrote := map[string]record.SprintDerived{}
	for _, d := range derived {
		wrote[d.Path] = d
	}
	var others []string
	for _, v := range views {
		want := had[v]
		d, written := wrote[v]
		if written {
			want = d.Data
		}
		if now[v] != want || written && d.Was != had[v] {
			others = append(others, v)
		}
	}
	return others
}

// storyTransitionLook is the command that shows what the views hold beside HEAD.
func storyTransitionLook(wt string, views []string) string {
	return "look at them with: " + storyTransitionAt(wt) + " diff HEAD -- " + strings.Join(views, " ")
}

// storyTransitionMixed says why the views are not committed, and what to do. It gives no command that puts the views back:
// that would throw away what was written beside this call, by another process or by a hook of the project. wrote is the
// views this call wrote itself; unread is why they could not be looked at, nil when they were.
func storyTransitionMixed(wt string, views, others, wrote []string, unread error) string {
	said := "whether something else wrote the views meanwhile is not known"
	if unread != nil {
		said += " (" + unread.Error() + ")"
	} else {
		said = "something else wrote " + strings.Join(others, " and ") + " while this ran, and that change is still there"
	}
	if len(wrote) > 0 {
		said += "; this call wrote " + strings.Join(wrote, " and ") + " and did not commit it"
	}
	return said + "; commit or undo each of these changes, then run the whole call again; " + storyTransitionLook(wt, views)
}
