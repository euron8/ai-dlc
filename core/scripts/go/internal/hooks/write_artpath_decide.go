package hooks

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/round"
	"ai-dlc/internal/state"
)

// The rule: under a scan root the directory `s<N>` is the only place a path names its sprint, and a file name
// that carries the sprint is refused. The judgement is of the FILE NAME alone. A sprint in a directory's name
// was not chosen by the call and has two lawful remedies, so it is never blamed here.

// writeArtpathNamed is the cheap half of the judgement, asked before any file is read: the name carries a sprint
// token and is not itself a slot. It may hold any other byte, as the pre-push path check judges it.
func writeArtpathNamed(name string) bool { return base.SprintToken(name) && !base.SprintSlot(name) }

// writeArtpathWordByte: a byte of a word in a call's text.
func writeArtpathWordByte(c byte) bool {
	return base.IsAlnumC(c) || c == '.' || c == '_' || c == '-'
}

// writeArtpathWords says whether a call's text holds a word that could be a misnamed file's name. No git is
// started for a call whose text holds none. A word is ASCII letters, digits, `.`, `_` and `-`; every other byte
// ends it, so a name that holds other bytes is found by the part of it that carries the sprint.
func writeArtpathWords(texts []string) bool {
	for _, t := range texts {
		from := -1
		for i := 0; i <= len(t); i++ {
			if i < len(t) && writeArtpathWordByte(t[i]) {
				if from < 0 {
					from = i
				}
				continue
			}
			if from >= 0 && writeArtpathNamed(t[from:i]) {
				return true
			}
			from = -1
		}
	}
	return false
}

// writeArtpathMentions: the call's text holds the name, byte for byte. Known limit: a text that spells the name
// another way is not matched, such as `x\ y` in a command, or the C-quoted form git prints for a tab or a CR.
func writeArtpathMentions(texts []string, name string) bool {
	for _, t := range texts {
		if strings.Contains(t, name) {
			return true
		}
	}
	return false
}

// writeArtpathTexts is every string a Bash call carries: its command, and each string value at any depth of
// its response. Strings as they are, never their JSON form, whose escapes would join onto the next word.
func writeArtpathTexts(command, response json.RawMessage) []string {
	var out []string
	add := func(s string) {
		if s = strings.ReplaceAll(s, "\x00", ""); s != "" {
			out = append(out, s)
		}
	}
	var c string
	if json.Unmarshal(command, &c) == nil {
		add(c)
	}
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case string:
			add(v)
		case []any:
			for _, e := range v {
				walk(e)
			}
		case map[string]any:
			for _, e := range v {
				walk(e)
			}
		}
	}
	d := json.NewDecoder(bytes.NewReader(response))
	d.UseNumber() // a number no float holds must not lose the strings beside it
	var r any
	if d.Decode(&r) == nil {
		walk(r)
	}
	return out
}

// writeArtpathUnder: the project-relative path is inside one of the scan roots.
func writeArtpathUnder(roots []string, rel string) bool {
	for _, r := range roots {
		if r != "" && strings.HasPrefix(rel, r+"/") {
			return true
		}
	}
	return false
}

// writeArtpathBlamed says whether the file NAME of a project-relative path under a scan root is what puts a sprint out of
// its place: it carries a sprint, and the path names no second one. ids are the names the project declares not to be
// sprints. A path that names two different sprints is a person's to place.
func writeArtpathBlamed(rel string, ids []string) bool {
	cut := strings.LastIndexByte(rel, '/')
	if cut < 0 || !writeArtpathNamed(rel[cut+1:]) {
		return false
	}
	name, _ := base.ArtifactMask(ids, rel[cut+1:])
	return base.SprintToken(name) && checks.ArtpathSprints(ids, rel) <= 1
}

// writeArtpathPlace is where a blamed file belongs, or why no place can be told. Beside a place, Why says what keeps
// the file from being put there; it is "" when nothing does. Unread: the place is not known only because something could
// not be read, so the file is reported again.
type writeArtpathPlace struct {
	Dest, Why string
	Unread    bool
}

// writeArtpathPlaceOf asks the migration for the place. unread is why the areas or the ids could not be read.
func writeArtpathPlaceOf(r state.SyncPathsRules, unread error, rel string, h state.SyncPathsHeader) writeArtpathPlace {
	if unread != nil {
		return writeArtpathPlace{Why: "what the project declares beside its scan roots could not be read: " + unread.Error(), Unread: true}
	}
	a := state.SyncPathsDecide(r, rel, h)
	if a.Rule == "" && a.Dest == "" {
		a.Text = "`" + base.Command(state.SyncArtifactPathsVerb) + "` has no other place for it"
	}
	return writeArtpathPlace{Dest: a.Dest, Why: a.Text, Unread: a.Unread}
}

// writeArtpathContent is the header of a story as a Write's own content gives it.
func writeArtpathContent(p Payload) state.SyncPathsHeader {
	raw, _ := writeField(p, "content")
	var text *string
	if json.Unmarshal(raw, &text) != nil || text == nil {
		return state.SyncPathsHeader{Unread: true}
	}
	return state.SyncPathsReadHeader([]byte(*text))
}

// writeArtpathCksum is the POSIX cksum of data: its CRC, with the length's octets appended, and its length.
func writeArtpathCksum(data []byte) (crc uint32, size int) {
	add := func(b byte) {
		crc ^= uint32(b) << 24
		for i := 0; i < 8; i++ {
			if crc&0x80000000 != 0 {
				crc = crc<<1 ^ 0x04C11DB7
			} else {
				crc <<= 1
			}
		}
	}
	for _, b := range data {
		add(b)
	}
	for n := len(data); n > 0; n >>= 8 {
		add(byte(n))
	}
	return ^crc, len(data)
}

// writeArtpathKey names the marker of one reported path: the cksum of the path and a newline.
func writeArtpathKey(p string) string {
	crc, size := writeArtpathCksum([]byte(p + "\n"))
	return strconv.FormatUint(uint64(crc), 10) + "-" + strconv.Itoa(size)
}

// writeArtpathQuote is one word for a shell, in single quotes; a word that would not print on one line is written
// in the dollar-quoted form.
func writeArtpathQuote(s string) string {
	if base.ShownName(s) != s {
		return base.ShellControlWord(s)
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// writeArtpathLine reports one misnamed file: where it is, where it belongs, and the command that moves it when it can be
// moved there. The command looks at the disk when it is run: it moves nothing and fails where anything is at the place,
// a link that leads nowhere included.
func writeArtpathLine(p string, at writeArtpathPlace) string {
	from, to := base.ShownName(p), base.ShownName(at.Dest)
	switch {
	case at.Dest == "":
		return "- " + from + " has no place: " + writeWhy(at.Why) + "\n"
	case at.Why != "":
		return "- " + from + " -> " + to + "    no `mv` is given: " + writeWhy(at.Why) + "\n"
	case from != p || to != at.Dest:
		return "- " + from + " -> " + to + "    remedy: move it by hand; the path is shown quoted, for it holds a character that does not print on one line\n"
	}
	dest := writeArtpathQuote(at.Dest)
	return "- " + p + " -> " + at.Dest + "    remedy: mkdir -p " + writeArtpathQuote(at.Dest[:strings.LastIndexByte(at.Dest, '/')]) +
		" && [ ! -e " + dest + " ] && [ ! -L " + dest + " ] && mv -n " + writeArtpathQuote(p) + " " + dest + "\n"
}

const writeArtpathRule = "rule 2 of `artifact-path-grammar.md`"

func writeArtpathDeny(rel string, at writeArtpathPlace) string {
	place := "Write it to `" + base.ShownName(at.Dest) + "` instead."
	switch {
	case at.Dest == "":
		place = "Where it belongs cannot be told: " + writeWhy(at.Why) + ". Settle that, or write the file under a name that carries no sprint."
	case at.Why != "":
		place = "It belongs at `" + base.ShownName(at.Dest) + "`, but " + writeWhy(at.Why) + "."
	}
	return base.ShownName(rel) + " puts the sprint in the BASENAME, and " + writeArtpathRule + " reserves the `s<N>/` DIRECTORY as the only " +
		"sprint slot. " + place + " It is refused now because the project's pre-push path check " +
		"would see it only once it was committed and cited, when the remedy is a rename PLUS an edit to everything that " +
		"quoted it. A basename carrying the sprint also makes every later reader search for the file. If this path is " +
		"genuinely not a sprint artifact, it does not belong under a declared scan root; if it names two DIFFERENT sprints, such " +
		"as `s7` and `s8`, this guard does not fire and the pre-push path check reports it for a human. One sprint spelled two " +
		"ways, such as `s7` and `s007`, is refused here with that reason."
}

var writeArtpathContext = "AI/DLC artifact-path guard: " + writeArtpathRule + " -- the reserved `s<N>/` directory is the only " +
	"sprint slot, and a basename carrying the sprint is a violation. This hook denies ONLY a Write whose own BASENAME " +
	"carries the token; a sprint in an ancestor DIRECTORY is not refused here, because that directory was not named in " +
	"this call and has two legal remedies (move the slot, or declare the deeper area). The destination is the one that `" +
	base.Command(state.SyncArtifactPathsVerb) + "` gives such a file, by its declared area; where that has none, its reason is said instead. The scan roots are the ones `" +
	round.WaitCommand(base.PathsArtifactVerb, "scan-roots") + "` prints."

func writeArtpathFeedback(lines string) string {
	return "AI/DLC artifact-path guard: " + writeArtpathRule + " reserves the `s<N>/` DIRECTORY as the only sprint slot. These " +
		"untracked files under a declared scan root, named by this Bash call, put the sprint in the BASENAME:\n" + lines +
		"If YOUR call created a file listed here, move it now with the remedy beside it, run from the project root (plain " +
		"`mv`: the file is untracked; never `git mv`), and cite the new path wherever you cite it. A remedy that fails with no word has " +
		"moved nothing, because something is at the new path already. A line with no `mv` says what " +
		"to settle first; never move a file onto one that is there. If another agent created " +
		"it, leave it alone and report it to the lead. The call already ran; nothing was undone. Each path is reported " +
		"once, but for one whose place cannot be told until a file is readable, which is reported each time a call names it; the project's " +
		"pre-push path check names any that is committed under its blamed name."
}

// writeArtpathUnread is the refusal of a Write the guard could not judge (why).
func writeArtpathUnread(target, why string) string {
	return "it cannot be told whether " + base.ShownName(target) + ", whose name carries a sprint, is under a declared scan root (" + writeWhy(why) + "), and " +
		writeArtpathRule + " reserves the `s<N>/` DIRECTORY as the only sprint slot. A Write that cannot be judged is refused. " +
		"Make what is named there readable, or write the file under a name that carries no sprint."
}

// writeArtpathUnchecked is the feedback for a call whose files were not checked, or not all of them (why).
func writeArtpathUnchecked(why string) string {
	return "AI/DLC artifact-path guard: the files this Bash call wrote were NOT checked against " + writeArtpathRule + " (" + writeWhy(why) + "). " +
		"The call names a file whose name carries a sprint; any such file not listed above has no verdict. Look at the files it " +
		"made yourself: under a declared scan root a sprint goes in the `s<N>/` DIRECTORY, never in the BASENAME."
}
