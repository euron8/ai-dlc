package hooks

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// The rule: under a scan root the directory `s<N>` is the only place a path names its sprint, and a file name
// that carries the sprint is refused. The judgement is of the FILE NAME alone. A sprint in a directory's name
// was not chosen by the call and has two lawful remedies, so it is never blamed here.

// writeArtpathNamed is the cheap half of the judgement, asked before any file is read: the name is made of
// ASCII letters, digits, `.`, `_`, `-` and bytes outside ASCII only, carries a sprint token, and is not itself
// a slot.
func writeArtpathNamed(name string) bool {
	for i := 0; i < len(name); i++ {
		if !writeArtpathNameByte(name[i]) {
			return false
		}
	}
	return base.SprintToken(name) && !base.SprintSlot(name)
}

func writeArtpathNameByte(c byte) bool { return c >= 0x80 || writeArtpathWordByte(c) }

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

// writeArtpathMentions: the call's text holds the name.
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

// writeArtpathJudge judges one project-relative path known to be under a scan root. blamed: its file name
// carries the path's one sprint, and suggest is where the file belongs. ids are the names the project
// declares not to be sprints. A path that names two different sprints is a person's to place.
func writeArtpathJudge(rel string, ids []string) (suggest string, blamed bool) {
	cut := strings.LastIndexByte(rel, '/')
	if cut < 0 || !writeArtpathNamed(rel[cut+1:]) {
		return "", false
	}
	dir := rel[:cut]
	name, restore := base.ArtifactMask(ids, rel[cut+1:])
	if !base.SprintToken(name) {
		return "", false
	}
	if writeArtpathSprints(rel, ids) > 1 {
		return "", false
	}
	stripped, sprint := writeArtpathStrip(name)
	stripped = restore(stripped)
	for _, part := range strings.Split(dir, "/") {
		if base.SprintSlot(part) && writeArtpathNumber(part[1:]) == writeArtpathNumber(sprint) {
			return dir + "/" + stripped, true
		}
	}
	return dir + "/s" + sprint + "/" + stripped, true
}

// writeArtpathSprints counts the different sprints a path names in any of its components, declared ids left out.
func writeArtpathSprints(rel string, ids []string) int {
	seen := map[string]bool{}
	for _, part := range strings.Split(rel, "/") {
		masked, _ := base.ArtifactMask(ids, part)
		short := strings.ReplaceAll(strings.ReplaceAll(masked, "sprint-", "s"), "-", ".")
		for _, piece := range strings.Split(short, ".") {
			// One piece holds no separator, so a token in it is the whole of it: a letter, then the number.
			if base.SprintToken(piece) {
				seen[writeArtpathNumber(piece[1:])] = true
			}
		}
	}
	return len(seen)
}

// writeArtpathNumber is a sprint's digits without leading zeros.
func writeArtpathNumber(digits string) string {
	if n := strings.TrimLeft(digits, "0"); n != "" {
		return n
	}
	return "0"
}

// writeArtpathStrip takes every sprint token out of a file name, with one of the dashes beside it, until none
// is left, and gives the first one's digits. A name that was nothing but the token becomes `artifact`.
func writeArtpathStrip(name string) (stripped, sprint string) {
	stripped = name
	for base.SprintToken(stripped) {
		from, to, digits := writeArtpathToken(stripped)
		if to == 0 {
			break
		}
		if sprint == "" {
			sprint = digits
		}
		switch {
		case to < len(stripped) && stripped[to] == '-':
			to++
		case from > 0:
			from--
		}
		stripped = stripped[:from] + stripped[to:]
	}
	stem, ext := stripped, ""
	if dot := strings.LastIndexByte(stripped, '.'); dot > 0 || dot == 0 && name[0] != '.' {
		stem, ext = stripped[:dot], stripped[dot:]
	}
	stem = strings.Trim(stem, "-")
	for strings.Contains(stem, "--") {
		stem = strings.ReplaceAll(stem, "--", "-")
	}
	if stem == "" || stem[0] == '.' && name[0] != '.' {
		stem = "artifact" + stem
	}
	return stem + ext, sprint
}

// writeArtpathToken is the place and the digits of the first sprint token in a name; to is 0 for none. What a
// token is stays base.SprintToken's to say: it is asked about each piece that starts the name or follows a
// dash and ends at the next dash, dot or end, and about that piece joined to the one after its dash, which
// is how the long spelling is written.
func writeArtpathToken(name string) (from, to int, digits string) {
	end := func(i int) int {
		for i < len(name) && name[i] != '-' && name[i] != '.' {
			i++
		}
		return i
	}
	for i := 0; i < len(name); i++ {
		if i > 0 && name[i-1] != '-' {
			continue
		}
		e := end(i)
		if base.SprintToken(name[i:e]) {
			return i, e, name[i+1 : e]
		}
		if e < len(name) && name[e] == '-' {
			if e2 := end(e + 1); !base.SprintToken(name[e+1:e2]) && base.SprintToken(name[i:e2]) {
				return i, e2, name[e+1 : e2]
			}
		}
	}
	return 0, 0, ""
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

// writeArtpathQuote is one word for a shell, in single quotes.
func writeArtpathQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// writeArtpathLine reports one misnamed file: where it is, where it belongs, and the command that moves it.
func writeArtpathLine(p, suggest string) string {
	if from, to := base.ShownName(p), base.ShownName(suggest); from != p || to != suggest {
		return "- " + from + " -> " + to + "    remedy: move it by hand; the path is shown quoted, for it holds a character that does not print on one line\n"
	}
	return "- " + p + " -> " + suggest + "    remedy: mkdir -p " + writeArtpathQuote(suggest[:strings.LastIndexByte(suggest, '/')]) +
		" && mv " + writeArtpathQuote(p) + " " + writeArtpathQuote(suggest) + "\n"
}

const writeArtpathRule = "rule 2 of `artifact-path-grammar.md`"

func writeArtpathDeny(rel, suggest string) string {
	return base.ShownName(rel) + " puts the sprint in the BASENAME, and " + writeArtpathRule + " reserves the `s<N>/` DIRECTORY as the only " +
		"sprint slot. Write it to `" + base.ShownName(suggest) + "` instead. It is refused now because the project's pre-push path check " +
		"would see it only once it was committed and cited, when the remedy is a rename PLUS an edit to everything that " +
		"quoted it. A basename carrying the sprint also makes every later reader search for the file. If this path is " +
		"genuinely not a sprint artifact, it does not belong under a declared scan root; if it names TWO sprints, this " +
		"guard does not fire and the pre-push path check reports it for a human."
}

const writeArtpathContext = "AI/DLC artifact-path guard: " + writeArtpathRule + " -- the reserved `s<N>/` directory is the only " +
	"sprint slot, and a basename carrying the sprint is a violation. This hook denies ONLY a Write whose own BASENAME " +
	"carries the token; a sprint in an ancestor DIRECTORY is not refused here, because that directory was not named in " +
	"this call and has two legal remedies (move the slot, or declare the deeper area). The suggested destination is " +
	"composed from the sprint the basename already names, not from a search. The scan roots are the ones `ai-dlc " +
	base.PathsArtifactVerb + " scan-roots` prints."

func writeArtpathFeedback(lines string) string {
	return "AI/DLC artifact-path guard: " + writeArtpathRule + " reserves the `s<N>/` DIRECTORY as the only sprint slot. These " +
		"untracked files under a declared scan root, named by this Bash call, put the sprint in the BASENAME:\n" + lines +
		"If YOUR call created a file listed here, move it now with the remedy beside it, run from the project root (plain " +
		"`mv`: the file is untracked; never `git mv`), and cite the new path wherever you cite it. If another agent created " +
		"it, leave it alone and report it to the lead. The call already ran; nothing was undone. Each path is reported " +
		"once; the project's pre-push path check names any that is committed under its blamed name."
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
