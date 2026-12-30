package hooks

import (
	"encoding/json"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// The advisor gate's one classifier: what a tool call does that owes an advisor call. The incoming call and
// every call a transcript records go through shcmdAdvKind, so a mention is no action in either place.
//
// A command line is read twice, and an action either reading finds counts. The shared shell reader gives the
// commands with their words; the text reading below cuts the raw line at the shell's separators and takes
// wrappers off by pattern. The text reading is also what judges a write to a transcript or to the gate log,
// where heredoc bodies and quoted arguments count. Each reading keeps its own exclusions (a branch delete, a
// dry run, an update branch), so an exclusion holds only when both readings see it.

// The kinds of a gated call.
const (
	shcmdAdvPush     = "push"
	shcmdAdvMerge    = "merge"
	shcmdAdvClose    = "close"
	shcmdAdvGatelog  = "gatelog"
	shcmdAdvGatelogW = "gatelogw" // a whole Write of the gate log: an entry only when it adds a heading to the file
	shcmdAdvRecord   = "verdict"
)

const (
	shcmdAdvUpdate  = "ai-dlc-" + "update/" // the update skill's branches
	shcmdAdvHeading = "## Gate Log:"
)

// shcmdAdvCall is one tool call: the incoming one or a recorded one.
type shcmdAdvCall struct {
	Name  string
	Input map[string]json.RawMessage
}

// shcmdAdvFacts is what the classifier says of a call.
type shcmdAdvFacts struct {
	Kinds    []string // every kind of gated action the call holds, in the order a reason names them
	Merge    bool     // a merge is among its commands
	SkipHook bool     // a push that moves a ref and skips the pre-push hook
	Headings int      // of a whole Write of the gate log: the entry headings in its content
	Anchored bool     // a teammate's call whose consult counts only from its first edit on
	Paths    []string // the deliverables a teammate's call completes; "" for one that cannot be read
	Credit   []string // of a recorded call: the deliverables it is taken to have completed
}

func (f shcmdAdvFacts) has(kind string) bool {
	for _, k := range f.Kinds {
		if k == kind {
			return true
		}
	}
	return false
}

func (f shcmdAdvFacts) without(kind string) []string {
	var out []string
	for _, k := range f.Kinds {
		if k != kind {
			out = append(out, k)
		}
	}
	return out
}

func shcmdAdvCallOf(name string, input json.RawMessage) shcmdAdvCall {
	c := shcmdAdvCall{Name: name}
	json.Unmarshal(input, &c.Input) // an input that is no object has no fields
	return c
}

// shcmdAdvText is a JSON value as text: a string's own text, "" for a missing, null or false one, else the
// value as it is written.
func shcmdAdvText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	if len(raw) == 0 || string(raw) == "false" {
		return ""
	}
	return string(raw)
}

func (c shcmdAdvCall) text(key string) string { return shcmdAdvText(c.Input[key]) }

func (c shcmdAdvCall) edits() []map[string]json.RawMessage {
	var out []map[string]json.RawMessage
	var list []json.RawMessage
	if json.Unmarshal(c.Input["edits"], &list) != nil {
		return nil
	}
	for _, raw := range list {
		var e map[string]json.RawMessage
		if json.Unmarshal(raw, &e) == nil && e != nil {
			out = append(out, e)
		}
	}
	return out
}

func (c shcmdAdvCall) isEdit() bool {
	return c.Name == "Edit" || c.Name == "Write" || c.Name == "MultiEdit"
}

// shcmdAdvKind classifies one call of the lead's or of a teammate's.
func shcmdAdvKind(c shcmdAdvCall, lead bool, home string) shcmdAdvFacts {
	var f shcmdAdvFacts
	var acts shcmdAdvActs
	command := ""
	if c.Name == "Bash" {
		command = c.text("command")
		acts = shcmdAdvActsOf(command, home)
		f.SkipHook = acts.Skip
		f.Merge = acts.Merge
	}
	if !lead {
		shcmdAdvMateKind(c, command, home, &f)
		return f
	}
	add := func(on bool, kind string) {
		if on {
			f.Kinds = append(f.Kinds, kind)
		}
	}
	switch {
	case strings.HasPrefix(c.Name, "mcp__") && strings.HasSuffix(c.Name, "__merge_pull_request"):
		f.Merge = true
		add(true, shcmdAdvMerge)
	case c.Name == "Bash":
		add(acts.Push, shcmdAdvPush)
		add(acts.Merge, shcmdAdvMerge)
		add(acts.Close, shcmdAdvClose)
		add(acts.Entry, shcmdAdvGatelog)
	case c.isEdit() && shcmdAdvGateLogRe.MatchString(c.text("file_path")):
		switch c.Name {
		case "Write":
			f.Headings = shcmdAdvHeadings(c.text("content"))
			add(f.Headings > 0, shcmdAdvGatelogW)
		case "Edit":
			add(shcmdAdvHeadings(c.text("new_string")) > shcmdAdvHeadings(c.text("old_string")), shcmdAdvGatelog)
		default:
			more := 0
			for _, e := range c.edits() {
				more += shcmdAdvHeadings(shcmdAdvText(e["new_string"])) - shcmdAdvHeadings(shcmdAdvText(e["old_string"]))
			}
			add(more > 0, shcmdAdvGatelog)
		}
	}
	return f
}

// shcmdAdvHeadings counts the gate log's entry headings, as the log's own reader cuts it.
func shcmdAdvHeadings(text string) int {
	n := 0
	for _, s := range record.GatelogSections([]byte(text)) {
		if strings.HasPrefix(s.Heading, shcmdAdvHeading) {
			n++
		}
	}
	return n
}

// The text reading. In its patterns %s is a blank, %S anything else, and %w the blanks inside a class: the
// blanks are every space character, not only the ASCII ones.

const shcmdAdvBlanks = `\t\n\x0b\x0c\r \x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}`

func shcmdAdvRe(pattern string) *regexp.Regexp {
	return regexp.MustCompile(strings.NewReplacer("%s", "["+shcmdAdvBlanks+"]", "%S", "[^"+shcmdAdvBlanks+"]", "%w", shcmdAdvBlanks).Replace(pattern))
}

// shcmdAdvBlank says whether r is one of the blanks above.
func shcmdAdvBlank(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\v', '\f', '\r', 0x85, 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// shcmdAdvSkip is the place after the blanks that start at i.
func shcmdAdvSkip(text string, i int) int {
	for i < len(text) {
		r, n := utf8.DecodeRuneInString(text[i:])
		if !shcmdAdvBlank(r) {
			break
		}
		i += n
	}
	return i
}

const shcmdAdvGitHead = `^(%S*/)?git(%s+(-C|-c|--git-dir|--work-tree|--namespace)%s+("[^"]*"|'[^']*'|%S+)|%s+-%S+)*%s+`

var (
	shcmdAdvBlankRun = shcmdAdvRe(`%s+`)
	shcmdAdvWrapRe   = shcmdAdvRe(`^((nohup|exec|command|time|sudo|setsid|caffeinate|then|do|else|if|while|until|!|\{)(%s+-[A-Za-z]+)*|g?timeout(%s+-%S+)*%s+[0-9.]+[smhd]?|env(%s+(-u|--unset)%s+%S+|%s+-%S+)*)%s+`)
	shcmdAdvEnvRe    = shcmdAdvRe(`^[A-Za-z_][A-Za-z0-9_]*=("[^"]*"|'[^']*'|%S*)%s+`)
	shcmdAdvBashRe   = shcmdAdvRe(`^(%S*/)?(bash|sh|zsh)(%s+-[A-Za-z]+)*%s+-[A-Za-z]*c%s+["']?`)
	shcmdAdvBodyRe   = shcmdAdvRe(`(^|[%w;&|(])(%S*/)?(bash|sh|zsh)(%s+-[A-Za-z]+)*%s+-[A-Za-z]*c%s`)
	shcmdAdvTailRe   = shcmdAdvRe(`["']%s*&?%s*$`)
	shcmdAdvVarRe    = shcmdAdvRe(`(?:^|[%w;&|(])([A-Za-z_][A-Za-z0-9_]*)=("[^"]*"|'[^']*'|[^%w;&|()]+)`)
	shcmdAdvOneVarRe = regexp.MustCompile(`^\$\{?([A-Za-z_][A-Za-z0-9_]*)\}?$`)
	shcmdAdvAnyVarRe = regexp.MustCompile(`\$(?:\{([A-Za-z_][A-Za-z0-9_]*)\}|([A-Za-z_][A-Za-z0-9_]*))`)
	shcmdAdvRedirRe  = shcmdAdvRe(`[0-9&]?>>?\|?%s*("[^"]*"|'[^']*'|[^%w;&|<>()]+)`)

	shcmdAdvPushRe     = shcmdAdvRe(shcmdAdvGitHead + `push(%s|$)`)
	shcmdAdvCutRe      = shcmdAdvRe(shcmdAdvGitHead + `(checkout|switch)%s`)
	shcmdAdvCutFlagRe  = regexp.MustCompile(`^-[A-Za-z]*[bBcC]$`)
	shcmdAdvVerifyRe   = regexp.MustCompile(`^--(no-veri(f(y)?)?|verify)$`)
	shcmdAdvDeleteRe   = shcmdAdvRe(`%s(--delete|-d)(%s|$)|%s\+?:%S`)
	shcmdAdvDryRe      = regexp.MustCompile(`^(-n|--dry-run|-[A-Za-z]*n[A-Za-z]*)$`)
	shcmdAdvToPushRe   = shcmdAdvRe(`^.*?%spush(%s+|$)`)
	shcmdAdvRedirCutRe = shcmdAdvRe(`[0-9&]?>>?\|?%s*%S+`)
	shcmdAdvOpsRe      = regexp.MustCompile(`^[&;|]*$`)
	shcmdAdvMergeRe    = shcmdAdvRe(`^(%S*/)?gh(%s+(-R|--repo)(%s+|=)%S+)*%s+pr%s+merge(%s|$)`)
	shcmdAdvCkCloseRe  = shcmdAdvRe(`^((bash|sh)%s+)?%S*` + regexp.QuoteMeta(shcmdOldCheckpoint) + `(%s.*)?%sclose(%s|$)`)
	shcmdAdvRunArmsRe  = shcmdAdvRe(`^((bash|sh)%s+)?%S*` + regexp.QuoteMeta(shcmdOldGateRun) + `%s+arms(%s|$)`)
	shcmdAdvRunCloseRe = shcmdAdvRe(`^((bash|sh)%s+)?%S*` + regexp.QuoteMeta(shcmdOldGateRun) + `%s+close(%s|$)`)
	shcmdAdvSafeRe     = shcmdAdvRe(`^(echo|printf|tail|head|grep|true)(%s|$)`)
	shcmdAdvCdRe       = shcmdAdvRe(`^cd%s+%S+%s*$`)
	shcmdAdvElsewhere  = shcmdAdvRe(`%s(-C|--git-dir|--work-tree|--all|--mirror|--tags|--branches)(%s|=|$)`)

	// A path's end: a closing newline in the name does not hide it.
	shcmdAdvGateLogRe = regexp.MustCompile(`(^|/)gate-log\.md\n?$`)
)

// shcmdAdvUnquote takes one quote off each end of a word.
func shcmdAdvUnquote(w string) string {
	if w != "" && (w[0] == '"' || w[0] == '\'') {
		w = w[1:]
	}
	if n := len(w); n > 0 && (w[n-1] == '"' || w[n-1] == '\'') {
		w = w[:n-1]
	}
	return w
}

// shcmdAdvWords cuts a piece at its blanks; each word loses one quote at each end.
func shcmdAdvWords(piece string) []string {
	var out []string
	for _, w := range shcmdAdvBlankRun.Split(piece, -1) {
		if w != "" {
			out = append(out, shcmdAdvUnquote(w))
		}
	}
	return out
}

// shcmdAdvPieces cuts a text at && || ; | ( ) and newlines and takes the wrappers off each piece.
func shcmdAdvPieces(text string) []string {
	pieces, _ := shcmdAdvCuts(text)
	return pieces
}

// shcmdAdvCuts is those pieces and, for each, the byte the cut in front of it starts with, 0 for the first.
func shcmdAdvCuts(text string) (pieces []string, cuts []byte) {
	start, before := 0, byte(0)
	cut := func(end, next int) {
		pieces, cuts = append(pieces, shcmdAdvStrip(text[start:end])), append(cuts, before)
		if start = next; end < len(text) {
			before = text[end]
		}
	}
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case ';', '|', '\n', '(', ')':
			cut(i, i+1)
		case '&':
			if i+1 < len(text) && text[i+1] == '&' {
				cut(i, i+2)
				i++
			}
		}
	}
	cut(len(text), len(text))
	return pieces, cuts
}

func shcmdAdvStrip(s string) string {
	drop := func(re *regexp.Regexp) bool {
		at := re.FindStringIndex(s)
		if at == nil || at[1] == 0 {
			return false
		}
		s = s[at[1]:]
		return true
	}
	s = s[shcmdAdvSkip(s, 0):]
	for {
		wrapped := drop(shcmdAdvWrapRe)
		if assigned := drop(shcmdAdvEnvRe); wrapped || assigned {
			continue
		}
		if !drop(shcmdAdvBashRe) {
			return s
		}
	}
}

// shcmdAdvMask makes data unreadable as commands: a heredoc's body goes, and a quoted text that holds a
// separator becomes one word, unless it follows an option cluster ending in c.
func shcmdAdvMask(text string) string { return shcmdAdvMaskQuotes(shcmdAdvMaskHeredocs(text)) }

// shcmdAdvHereTag reads a heredoc's opening at i, where a << stands: its tag, and the place after the tag and
// its quote.
func shcmdAdvHereTag(text string, i int) (tag string, after int, ok bool) {
	i += 2
	if i < len(text) && text[i] == '-' {
		i++
	}
	i = shcmdAdvSkip(text, i)
	if i < len(text) && (text[i] == '"' || text[i] == '\'') {
		i++
	}
	at := i
	for i < len(text) && (base.IsAlphaC(text[i]) || text[i] == '_' || i > at && base.IsDigitC(text[i])) {
		i++
	}
	tag = text[at:i]
	if i < len(text) && (text[i] == '"' || text[i] == '\'') {
		i++
	}
	return tag, i, tag != ""
}

func shcmdAdvMaskHeredocs(text string) string {
	if !strings.Contains(text, "<<") {
		return text
	}
	// Every line that could end a heredoc, by its text with the blanks before it gone: where the line starts
	// and ends, in order.
	type span struct{ start, end int }
	ends := map[string][]span{}
	lengths := map[int]bool{}
	for at := 0; at <= len(text); {
		end := len(text)
		if i := strings.IndexByte(text[at:], '\n'); i >= 0 {
			end = at + i
		}
		line := text[at:end]
		line = line[shcmdAdvSkip(line, 0):]
		if shcmdAdvIsName(line) {
			ends[line] = append(ends[line], span{at, end})
			lengths[len(line)] = true
		}
		at = end + 1
	}
	// closing is the end of the line that ends a heredoc, and how much of its tag that line has.
	closing := func(tag string, from int) (end, has int, ok bool) {
		for n := len(tag); n > 0; n-- {
			if !lengths[n] {
				continue
			}
			list := ends[tag[:n]]
			lo, hi := 0, len(list)
			for lo < hi {
				if mid := (lo + hi) / 2; list[mid].start < from {
					lo = mid + 1
				} else {
					hi = mid
				}
			}
			if lo < len(list) {
				return list[lo].end, n, true
			}
		}
		return 0, 0, false
	}
	var out strings.Builder
	line := -1 // the first line end at or after the last opening
	for i := 0; i < len(text); {
		if !strings.HasPrefix(text[i:], "<<") {
			out.WriteByte(text[i])
			i++
			continue
		}
		tag, after, ok := shcmdAdvHereTag(text, i)
		if ok && after > line {
			if n := strings.IndexByte(text[after:], 0x0a); n >= 0 {
				line = after + n
			} else {
				line = len(text)
			}
		}
		if ok && line < len(text) {
			if end, has, ok := closing(tag, line+1); ok {
				if has < len(tag) {
					after = i + strings.Index(text[i:], tag) + has // what the shorter name leaves of the tag, and its quote, stay
				}
				out.WriteString("<<H" + text[after:line])
				i = end
				continue
			}
		}
		out.WriteByte(text[i])
		i++
	}
	return out.String()
}

// shcmdAdvIsName says whether s is a name: a letter or _, then letters, digits and _.
func shcmdAdvIsName(s string) bool {
	for i := 0; i < len(s); i++ {
		if !(base.IsAlphaC(s[i]) || s[i] == '_' || i > 0 && base.IsDigitC(s[i])) {
			return false
		}
	}
	return s != ""
}

func shcmdAdvMaskQuotes(text string) string {
	var out strings.Builder
	done := 0
	noSingle, noDouble := false, false // no later quote of the kind closes
	for i := 0; i < len(text); i++ {
		end := -1
		switch {
		case text[i] == '\'' && !noSingle:
			if n := strings.IndexByte(text[i+1:], '\''); n >= 0 {
				end = i + 1 + n + 1
			} else {
				noSingle = true
			}
		case text[i] == '"' && !noDouble:
			for j := i + 1; j < len(text); j++ {
				if text[j] == '\\' {
					j++
				} else if text[j] == '"' {
					end = j + 1
					break
				}
			}
			noDouble = end < 0
		}
		if end < 0 {
			continue
		}
		out.WriteString(text[done:i])
		quoted := text[i:end]
		if !shcmdAdvAfterC(text[done:i]) && strings.ContainsAny(quoted, ";&|()\n") {
			quoted = "Q"
		}
		out.WriteString(quoted)
		done = end
		i = end - 1
	}
	out.WriteString(text[done:])
	return out.String()
}

// shcmdAdvAfterC says whether text ends in an option cluster ending in c and a blank.
func shcmdAdvAfterC(text string) bool {
	i := len(text)
	for i > 0 {
		r, n := utf8.DecodeLastRuneInString(text[:i])
		if !shcmdAdvBlank(r) {
			break
		}
		i -= n
	}
	return i < len(text) && shcmdCFlag(text[:i])
}

// shcmdAdvCommands is the masked text's pieces. The quote that closes a -c body is taken off the end of a
// piece only when the text holds such a body.
func shcmdAdvCommands(text string) []string {
	pieces, _ := shcmdAdvCommandCuts(text)
	return pieces
}

func shcmdAdvCommandCuts(text string) (pieces []string, cuts []byte) {
	pieces, cuts = shcmdAdvCuts(shcmdAdvMask(text))
	if shcmdAdvBodyRe.MatchString(text) {
		for i, p := range pieces {
			if at := shcmdAdvTailRe.FindStringIndex(p); at != nil {
				pieces[i] = p[:at[0]]
			}
		}
	}
	return pieces, cuts
}

// shcmdAdvVars is every NAME=value in a text, in order of appearance.
func shcmdAdvVars(text string) map[string][]string {
	vars := map[string][]string{}
	for _, m := range shcmdAdvVarRe.FindAllStringSubmatch(text, -1) {
		vars[m[1]] = append(vars[m[1]], shcmdAdvUnquote(m[2]))
	}
	return vars
}

// shcmdAdvLast maps each name to its last value, shcmdAdvSingle only the names given one value.
func shcmdAdvLast(vars map[string][]string) map[string]string {
	out := map[string]string{}
	for name, values := range vars {
		out[name] = values[len(values)-1]
	}
	return out
}

func shcmdAdvSingle(vars map[string][]string) map[string]string {
	out := map[string]string{}
	for name, values := range vars {
		same := true
		for _, v := range values {
			same = same && v == values[0]
		}
		if same {
			out[name] = values[0]
		}
	}
	return out
}

// shcmdAdvHome writes the home directory out in a path.
func shcmdAdvHome(p, home string) string {
	if strings.HasPrefix(p, "~/") {
		return home + p[1:]
	}
	return strings.ReplaceAll(strings.ReplaceAll(p, "${HOME}", home), "$HOME", home)
}

const shcmdAdvLongest = 1 << 16 // a path that grows past this is none

// shcmdAdvExpand reads a word's variables through the command's own assignments, three deep, and then the
// home directory. A name with no value stays as written.
func shcmdAdvExpand(word string, vars map[string]string, home string) string {
	for i := 0; i < 3 && strings.Contains(word, "$"); i++ {
		size := len(word)
		for _, m := range shcmdAdvAnyVarRe.FindAllStringSubmatch(word, -1) {
			if size += len(vars[m[1]+m[2]]); size > shcmdAdvLongest {
				return "$"
			}
		}
		word = shcmdAdvAnyVarRe.ReplaceAllStringFunc(word, func(v string) string {
			m := shcmdAdvAnyVarRe.FindStringSubmatch(v)
			if value, ok := vars[m[1]+m[2]]; ok {
				return value
			}
			return "$" + m[1] + m[2]
		})
	}
	return shcmdAdvHome(word, home)
}

// shcmdAdvIsUpdate says whether a refspec's destination is a branch of the update skill.
func shcmdAdvIsUpdate(ref string) bool {
	ref = ref[strings.LastIndexByte(ref, ':')+1:]
	return strings.HasPrefix(strings.TrimPrefix(strings.TrimPrefix(ref, "+"), "refs/heads/"), shcmdAdvUpdate)
}

func shcmdAdvAll(list []string, ok func(string) bool) bool {
	for _, s := range list {
		if !ok(s) {
			return false
		}
	}
	return true
}

func shcmdAdvHeadOrUpdate(ref string) bool { return ref == "HEAD" || shcmdAdvIsUpdate(ref) }

// The tests of one piece.

func shcmdAdvPieceDelete(piece string) bool { return shcmdAdvDeleteRe.MatchString(piece) }

func shcmdAdvPieceSkips(piece string) bool {
	skips := false
	for _, w := range shcmdAdvWords(piece) {
		if shcmdAdvVerifyRe.MatchString(w) {
			skips = strings.HasPrefix(w, "--no-")
		}
	}
	return skips
}

func shcmdAdvPieceDry(piece string) bool {
	for _, w := range shcmdAdvWords(piece) {
		if shcmdAdvDryRe.MatchString(w) {
			return true
		}
	}
	return false
}

// shcmdAdvPieceArgs is a push piece's words that are no option and no redirection: the remote and the refs.
func shcmdAdvPieceArgs(piece string) []string {
	if at := shcmdAdvToPushRe.FindStringIndex(piece); at != nil {
		piece = piece[at[1]:]
	}
	var out []string
	for _, w := range shcmdAdvWords(shcmdAdvRedirCutRe.ReplaceAllString(piece, "")) {
		if !strings.HasPrefix(w, "-") && !shcmdAdvOpsRe.MatchString(w) {
			out = append(out, w)
		}
	}
	return out
}

// shcmdAdvValue is a word that is one variable, replaced by its value.
func shcmdAdvValue(w string, vars map[string]string) string {
	if m := shcmdAdvOneVarRe.FindStringSubmatch(w); m != nil {
		if v, ok := vars[m[1]]; ok {
			return v
		}
	}
	return w
}

// shcmdAdvActs is which gated actions a command line holds.
type shcmdAdvActs struct{ Push, Merge, Close, Entry, Skip bool }

func shcmdAdvActsOf(command, home string) shcmdAdvActs {
	a := shcmdAdvTextActs(command)
	b := shcmdAdvSegActs(command, home)
	return shcmdAdvActs{a.Push || b.Push, a.Merge || b.Merge, a.Close || b.Close, a.Entry || b.Entry, a.Skip || b.Skip}
}

func shcmdAdvTextActs(command string) shcmdAdvActs {
	var a shcmdAdvActs
	pieces := shcmdAdvCommands(command)
	vars := map[string]string{}
	if strings.Contains(command, shcmdAdvUpdate) {
		vars = shcmdAdvLast(shcmdAdvVars(command))
	}
	cut := false
	for _, p := range pieces {
		if !shcmdAdvCutRe.MatchString(p) {
			continue
		}
		words := shcmdAdvWords(p)
		for i := 0; i+1 < len(words); i++ {
			cut = cut || shcmdAdvCutFlagRe.MatchString(words[i]) && shcmdAdvIsUpdate(shcmdAdvValue(words[i+1], vars))
		}
	}
	entry := strings.Contains(command, shcmdAdvHeading)
	if entry {
		for _, t := range shcmdAdvTextRedirs(command) {
			a.Entry = a.Entry || shcmdAdvGateLogRe.MatchString(t)
		}
	}
	for _, p := range pieces {
		if p == "" {
			continue
		}
		if shcmdAdvPushRe.MatchString(p) && !shcmdAdvPieceDelete(p) {
			a.Skip = a.Skip || shcmdAdvPieceSkips(p) && !shcmdAdvPieceDry(p)
			var refs []string
			if args := shcmdAdvPieceArgs(p); len(args) > 1 {
				for _, r := range args[1:] {
					refs = append(refs, shcmdAdvValue(r, vars))
				}
			}
			excluded := len(refs) > 0 && shcmdAdvAll(refs, shcmdAdvIsUpdate) || cut && shcmdAdvAll(refs, shcmdAdvHeadOrUpdate)
			a.Push = a.Push || !excluded
		}
		a.Merge = a.Merge || shcmdAdvMergeRe.MatchString(p)
		a.Close = a.Close || shcmdAdvCkCloseRe.MatchString(p) || shcmdAdvRunCloseRe.MatchString(p)
		a.Entry = a.Entry || shcmdAdvRunArmsRe.MatchString(p)
		if entry && !a.Entry {
			if words := shcmdAdvWords(p); len(words) > 0 && words[0] == "tee" {
				for _, w := range words[1:] {
					a.Entry = a.Entry || shcmdAdvGateLogRe.MatchString(w)
				}
			}
		}
	}
	return a
}

// shcmdAdvTextRedirs is the target of every output redirection in the raw text, heredoc bodies and quoted
// arguments included.
func shcmdAdvTextRedirs(text string) []string {
	var out []string
	for _, m := range shcmdAdvRedirRe.FindAllStringSubmatch(text, -1) {
		out = append(out, shcmdAdvUnquote(m[1]))
	}
	return out
}

// The reading through the shared shell reader.

// shcmdAdvSegs is the command's segments. inOrder is how many of them stand in the order the shell meets
// them: the ones after it come from a quoted text read on its own. When part of the text was not read as
// commands, the text is also cut at every separator and quote and each piece read.
func shcmdAdvSegs(command string) (segs []FrameShellSeg, inOrder int, whole bool) {
	cmd, segs, unread := shcmdRead(command)
	inOrder = len(cmd.Segs)
	runs := false
	for _, s := range cmd.Segs {
		for i := 1; i < len(s.Words); i++ {
			runs = runs || shcmdCFlag(s.Words[i-1].Text) && s.Words[i].Quoted && !shcmdPatternTakers[s.Prog()]
		}
	}
	if !runs {
		segs = segs[:inOrder] // a pattern given to a search is no command
	}
	if unread {
		start := 0
		for i := 0; i <= len(command); i++ {
			if i == len(command) || strings.IndexByte("&;|\n()'\"`", command[i]) >= 0 {
				if i > start {
					segs = append(segs, FrameShell(command[start:i]).Segs...)
				}
				start = i + 1
			}
		}
	}
	return segs, inOrder, !unread && !cmd.Open
}

// shcmdAdvPushArgs is a git push's arguments, read by git's own rules for its options.
type shcmdAdvPushArgs struct {
	Remote          string
	Refs            []string
	Skip, Dry, Many bool // skips the pre-push hook; moves nothing; names refs by a flag (--all, --tags)
	Other           bool // a --repo that names the remote
	Delete          bool // it only deletes
}

func shcmdAdvPushRead(args []FrameShellWord) shcmdAdvPushArgs {
	var p shcmdAdvPushArgs
	var plain []string
	for i := 0; i < len(args); i++ {
		t := args[i].Text
		switch {
		case t == "--":
			for _, a := range args[i+1:] {
				plain = append(plain, a.Text)
			}
			i = len(args)
		case !strings.HasPrefix(t, "-") || t == "-":
			plain = append(plain, t)
		case t == "--repo" || t == "--receive-pack" || t == "--exec" || t == "--push-option":
			p.Other = p.Other || t == "--repo"
			i++
		case strings.HasPrefix(t, "--repo="):
			p.Other = true
		case len(t) >= len("--no-v") && strings.HasPrefix("--no-verify", t):
			p.Skip = true
		case t == "--verify":
			p.Skip = false
		case t == "--dry-run":
			p.Dry = true
		case t == "--no-dry-run":
			p.Dry = false
		case t == "--delete":
			p.Delete = true
		case t == "--all" || t == "--mirror" || t == "--tags" || t == "--branches":
			p.Many = true
		case strings.HasPrefix(t, "--"):
		default:
			for j := 1; j < len(t); j++ {
				if t[j] == 'o' { // it takes the rest of the word, or the next one
					if j == len(t)-1 {
						i++
					}
					break
				}
				p.Dry = p.Dry || t[j] == 'n'
				p.Delete = p.Delete || t[j] == 'd'
			}
		}
	}
	if len(plain) > 0 {
		p.Remote, p.Refs = plain[0], plain[1:]
	}
	p.Delete = p.Delete || len(p.Refs) > 0 && shcmdAdvAll(p.Refs, func(r string) bool {
		r = strings.TrimPrefix(r, "+")
		return len(r) > 1 && r[0] == ':'
	})
	return p
}

// shcmdAdvEvery says whether every value a ref can have passes: a variable given several values passes only
// when each does.
func shcmdAdvEvery(ref string, vars map[string][]string, ok func(string) bool) bool {
	if m := shcmdAdvOneVarRe.FindStringSubmatch(ref); m != nil && len(vars[m[1]]) > 0 {
		return shcmdAdvAll(vars[m[1]], ok)
	}
	return ok(ref)
}

func shcmdAdvSegActs(command, home string) shcmdAdvActs {
	var a shcmdAdvActs
	segs, inOrder, _ := shcmdAdvSegs(command)
	vars := FrameShellVars(FrameShellCmd{Segs: segs})
	cut := false
	for i, s := range segs {
		if sub, _, args, ok := FrameShellGit(s); ok {
			switch sub {
			case "checkout", "switch":
				for j := 0; j+1 < len(args) && i < inOrder; j++ {
					cut = cut || shcmdAdvCutFlagRe.MatchString(args[j].Text) && shcmdAdvEvery(args[j+1].Text, vars, shcmdAdvIsUpdate)
				}
			case "push":
				p := shcmdAdvPushRead(args)
				if p.Delete {
					break
				}
				a.Skip = a.Skip || p.Skip && !p.Dry
				all := func(ok func(string) bool) bool {
					return shcmdAdvAll(p.Refs, func(r string) bool { return shcmdAdvEvery(r, vars, ok) })
				}
				excluded := !p.Many && (len(p.Refs) > 0 && all(shcmdAdvIsUpdate) || cut && i < inOrder && all(shcmdAdvHeadOrUpdate))
				a.Push = a.Push || !excluded
			}
		}
		a.Merge = a.Merge || shcmdAdvSegMerge(s)
		_, close := shcmdVerb(s, shcmdGateClose)
		_, ckClose := shcmdVerb(s, record.CheckpointCloseVerb)
		_, arms := shcmdVerb(s, shcmdGateArms)
		if args, ok := shcmdOld(s, shcmdOldCheckpoint); ok {
			ckClose = ckClose || shcmdHas(args, "close")
		}
		if args, ok := shcmdOld(s, shcmdOldGateRun); ok && len(args) > 0 {
			arms = arms || args[0].Text == "arms"
			close = close || args[0].Text == "close"
		}
		a.Close = a.Close || close || ckClose
		a.Entry = a.Entry || arms
	}
	if !a.Entry && strings.Contains(command, shcmdAdvHeading) {
		for _, t := range shcmdAdvSegTargets(segs, vars, home, false) {
			a.Entry = a.Entry || shcmdAdvGateLogRe.MatchString(t)
		}
	}
	return a
}

// shcmdAdvSegMerge: gh's first two words that are no option are pr and merge.
func shcmdAdvSegMerge(s FrameShellSeg) bool {
	if s.Prog() != "gh" {
		return false
	}
	var plain []string
	for i := 1; i < len(s.Words) && len(plain) < 2; i++ {
		switch t := s.Words[i].Text; {
		case t == "-R" || t == "--repo":
			i++
		case !strings.HasPrefix(t, "-"):
			plain = append(plain, t)
		}
	}
	return len(plain) == 2 && plain[0] == "pr" && plain[1] == "merge"
}

// shcmdAdvSegTargets is every file the segments write by a redirection or tee, and with changers also what
// mv, rm, truncate, cp and sed -i change. A variable given several values is read as its first and its last.
func shcmdAdvSegTargets(segs []FrameShellSeg, vars map[string][]string, home string, changers bool) []string {
	first := map[string]string{}
	for name, values := range vars {
		first[name] = values[0]
	}
	last := shcmdAdvLast(vars)
	var out []string
	add := func(words ...FrameShellWord) {
		for _, w := range words {
			one, two := shcmdAdvExpand(w.Text, first, home), shcmdAdvExpand(w.Text, last, home)
			if out = append(out, one); two != one {
				out = append(out, two)
			}
		}
	}
	for _, s := range segs {
		for _, r := range s.Redirs {
			if strings.Contains(r.Op, ">") {
				add(r.Target)
			}
		}
		if len(s.Words) < 2 {
			continue
		}
		args := s.Words[1:]
		switch prog := s.Prog(); {
		case prog == "tee", changers && (prog == "mv" || prog == "rm" || prog == "truncate"):
			add(args...)
		case changers && prog == "cp":
			add(args[len(args)-1])
		case changers && prog == "sed":
			for _, a := range args {
				if shcmdAdvInPlaceRe.MatchString(a.Text) {
					add(args...)
					break
				}
			}
		}
	}
	return out
}

var shcmdAdvInPlaceRe = regexp.MustCompile(`^(-[A-Za-z]*i|--in-place)`)

// shcmdAdvTargets is every file a call would write or remove, as far as the call names it. The raw text of a
// command is read, heredoc bodies and quoted arguments included.
func shcmdAdvTargets(c shcmdAdvCall, home string) []string {
	if c.isEdit() || c.Name == "NotebookEdit" {
		p := c.text("file_path")
		if raw := c.Input["file_path"]; len(raw) == 0 || string(raw) == "null" || string(raw) == "false" {
			p = c.text("notebook_path")
		}
		return []string{shcmdAdvHome(p, home)}
	}
	if c.Name != "Bash" {
		return nil
	}
	command := c.text("command")
	var out []string
	add := func(words []string) {
		for _, w := range words {
			out = append(out, shcmdAdvHome(w, home))
		}
	}
	add(shcmdAdvTextRedirs(command))
	for _, p := range shcmdAdvPieces(command) {
		words := shcmdAdvWords(p)
		if len(words) == 0 {
			continue
		}
		switch words[0] {
		case "tee", "mv", "rm", "truncate":
			add(words[1:])
		case "cp":
			add(words[len(words)-1:])
		case "sed":
			for _, w := range words {
				if shcmdAdvInPlaceRe.MatchString(w) {
					add(words[1:])
					break
				}
			}
		}
	}
	segs, _, _ := shcmdAdvSegs(command)
	return append(out, shcmdAdvSegTargets(segs, FrameShellVars(FrameShellCmd{Segs: segs}), home, true)...)
}

const shcmdAdvTranscriptExt = ".jsonl"

// shcmdAdvProjects is the directory that holds every project's transcripts, from one transcript's path: two
// levels up. "" when the path has no two levels. Line ends behind the path are no part of it.
func shcmdAdvProjects(transcript string) string {
	transcript = strings.TrimRight(transcript, "\n")
	if !strings.HasSuffix(transcript, "/"+shcmdAdvTranscriptExt) && strings.HasSuffix(transcript, shcmdAdvTranscriptExt) {
		file := strings.LastIndexByte(transcript, '/')
		if file > 0 {
			if dir := strings.LastIndexByte(transcript[:file], '/'); dir > 0 && dir+1 < file {
				return transcript[:dir]
			}
		}
	}
	return ""
}

// shcmdAdvNamed says whether a name ends as a transcript's does, in either case of its letters: a file system
// may hold both for one name.
func shcmdAdvNamed(p string) bool {
	return strings.HasSuffix(base.LowerASCII(p), shcmdAdvTranscriptExt)
}

// shcmdAdvUnder says whether a path is a transcript under the projects directory, as the two are written, in
// either case of their letters.
func shcmdAdvUnder(p, projects string) bool {
	return projects != "" && strings.HasPrefix(base.LowerASCII(p), base.LowerASCII(projects)+"/") && shcmdAdvNamed(p)
}

// The push whose outgoing commits may be read before the command runs.

// shcmdAdvOutgoing is that push: its remote ("" for none named), its refspecs, and every directory a cd in
// the same command names.
type shcmdAdvOutgoing struct {
	Remote string
	Refs   []string
	Dirs   []string
}

// shcmdAdvOnePush: the command is one push that names no other checkout and no set of refs, beside nothing but
// commands that make no commit. Both readings have to say so, and to agree.
func shcmdAdvOnePush(command string) (shcmdAdvOutgoing, bool) {
	var o shcmdAdvOutgoing
	push := ""
	for _, p := range shcmdAdvCommands(command) {
		switch {
		case p == "" || shcmdAdvSafeRe.MatchString(p):
		case shcmdAdvPushRe.MatchString(p) && !shcmdAdvPieceDelete(p):
			if push != "" {
				return o, false
			}
			push = p
		case shcmdAdvCdRe.MatchString(p):
			o.Dirs = append(o.Dirs, shcmdAdvWords(p)[1])
		default:
			return o, false
		}
	}
	if push == "" || shcmdAdvElsewhere.MatchString(push) {
		return o, false
	}
	if args := shcmdAdvPieceArgs(push); len(args) > 0 {
		o.Remote, o.Refs = args[0], args[1:]
	}
	segs, _, whole := shcmdAdvSegs(command)
	if !whole {
		return o, false
	}
	pushes := 0
	for _, s := range segs {
		for _, a := range s.Assign {
			if strings.HasPrefix(a.Name, "GIT_") {
				return o, false
			}
		}
		for _, w := range s.Wrap {
			if strings.HasPrefix(w, "-C") || strings.HasPrefix(w, "-D") || strings.HasPrefix(w, "--ch") {
				return o, false // a wrapper that moves to another directory
			}
		}
		switch s.Prog() {
		case "echo", "printf", "tail", "head", "grep", "true":
			continue
		case "cd":
			if len(s.Words) != 2 {
				return o, false
			}
			o.Dirs = append(o.Dirs, s.Words[1].Text)
			continue
		}
		sub, global, args, ok := FrameShellGit(s)
		if !ok || sub != "push" {
			return o, false
		}
		pushes++
		p := shcmdAdvPushRead(args)
		if p.Delete || p.Many || p.Other || p.Remote != o.Remote || !shcmdAdvPlainGlobals(global) {
			return o, false
		}
		o.Refs = append(o.Refs, p.Refs...)
	}
	return o, pushes == 1
}

// shcmdAdvPlainGlobals: git's options before the subcommand name no other checkout and no setting that says
// where a push goes.
func shcmdAdvPlainGlobals(global []FrameShellWord) bool {
	for i, g := range global {
		if i > 0 && global[i-1].Text == "-c" {
			key := base.LowerASCII(g.Text)
			for _, bad := range []string{"remote.", "branch.", "push.", "url.", "core.", "include"} {
				if strings.HasPrefix(key, bad) {
					return false
				}
			}
			continue
		}
		if g.Text != "-c" && g.Text != "--no-pager" && g.Text != "-P" && g.Text != "-p" && g.Text != "--paginate" {
			return false
		}
	}
	return true
}

// The teammate's classes. Each test takes a path that starts with a slash.

var (
	shcmdAdvShardRe = regexp.MustCompile(`/shards/[^/]+-p[0-9]+/[^/]+\.md\n?$|/shards/[^/]+-repair/[^/]+\.md\n?$|` +
		`/docs/reviews/(.+/)?shards/[^/]*(qa-validation|code-review)[^/]*/[^/]+\.md\n?$`)
	shcmdAdvOnceRe = regexp.MustCompile(`/gate-adjudication/[^/]+\.(verdict\.json|part-[^/]+\.jsonl|repair[^/]*\.md)\n?$|` +
		`/planning-artifacts/(.+/)?ops-repair-p[0-9]+\.md\n?$|` +
		`/planning-artifacts/(.+/)?[^/]+-repair(-[a-z0-9]+)*-answer-[0-9]+\.md\n?$`)
	shcmdAdvReviewRe = regexp.MustCompile(`/docs/reviews/(.+/)?[^/]*(qa-validation|code-review)[^/]*\.md\n?$`)
	shcmdAdvGrownRe  = regexp.MustCompile(`/planning-artifacts/(.+/)?[^/]+-(adversarial-p[0-9]+|repair(-[a-z0-9]+)*)\.md\n?$`)

	// A closing line: the advisor line, a verdict value, or a completion line. A placeholder in angle
	// brackets, or a key with no value, is none of them.
	shcmdAdvClosingRe = regexp.MustCompile("(^|\\n)[ \\t]*([-*+][ \\t]+)?[*_`]*advisor[*_`]*[ \\t]*:[*_` \\t]*[^*_` \\t<\\n]|" +
		"(^|\\n)([-*+][ \\t]+)?[*_`]*shard-verdict[*_`]*:[*_` \\t]*(APPROVED|NEEDS_REWORK|BLOCKED|PASS)|" +
		"(^|\\n)([-*+][ \\t]+)?[*_`]*[Vv][Ee][Rr][Dd][Ii][Cc][Tt][*_`]*:[*_` \\t]*" +
		"([Ee][Xx][Ii][Tt].[Cc][Oo][Nn][Dd][Ii][Tt][Ii][Oo][Nn].([Nn][Oo][Tt].)?[Mm][Ee][Tt]|" +
		"[Dd][Ii][Vv][Ee][Rr][Gg][Ee][Nn][Tt].[Hh][Aa][Rr][Dd].[Bb][Ll][Oo][Cc][Kk\\x{212a}])|" +
		"(^|\\n)([-*+][ \\t]+)?(seat|repair)-complete:[*_` \\t]*[^*_` \\t<\\n]")

	shcmdAdvRootedRe = regexp.MustCompile(`^/|(^|/)(` + record.OutputName + `|docs)/`)
)

// shcmdAdvOnce: the file is written once, so its write completes it.
func shcmdAdvOnce(p string) bool {
	return shcmdAdvOnceRe.MatchString(p) || shcmdAdvReviewRe.MatchString(p) && !shcmdAdvShardRe.MatchString(p)
}

// shcmdAdvGrown: the file is grown in place, so its mark or a closing line completes it.
func shcmdAdvGrown(p string) bool {
	return shcmdAdvShardRe.MatchString(p) || shcmdAdvGrownRe.MatchString(p) && !shcmdAdvOnce(p)
}

func shcmdAdvMateKind(c shcmdAdvCall, command, home string, f *shcmdAdvFacts) {
	if c.isEdit() {
		path := c.text("file_path")
		once := shcmdAdvOnce("/" + path)
		if once || shcmdAdvGrown("/"+path) && shcmdAdvClosingRe.MatchString(shcmdAdvNewText(c)) {
			f.Kinds = []string{shcmdAdvRecord}
			f.Anchored = !once
			f.Paths = []string{path}
			f.Credit = f.Paths
		}
		return
	}
	if c.Name != "Bash" {
		return
	}
	gated, credit, lost := false, []string{}, false
	marks := shcmdAdvMarks(command, home)
	for _, m := range marks {
		if !m.Gated {
			continue
		}
		gated = true
		f.Paths = append(f.Paths, m.Path)
		if lost = lost || m.Path == ""; !m.Uncredited {
			credit = append(credit, m.Path)
		}
	}
	if !gated {
		return
	}
	f.Kinds, f.Anchored = []string{shcmdAdvRecord}, true
	if !lost {
		f.Credit = credit
	}
}

func shcmdAdvNewText(c shcmdAdvCall) string {
	parts := []string{c.text("content"), c.text("new_string")}
	for _, e := range c.edits() {
		parts = append(parts, shcmdAdvText(e["new_string"]))
	}
	return strings.Join(parts, "\n")
}

// shcmdAdvMark is one mark in a command. Gated is false only for a path under a project's directories, or an
// absolute one, that is of no class. Path is "" when it cannot be read.
type shcmdAdvMark struct {
	Path       string
	Gated      bool
	Uncredited bool // found by the shared reader alone: an action, but no completed file
}

func shcmdAdvMarkOf(p string) shcmdAdvMark {
	switch {
	case p == "" || strings.ContainsAny(p, "$`"):
		return shcmdAdvMark{Gated: true}
	case shcmdAdvGrown("/"+p) || shcmdAdvOnce("/"+p):
		return shcmdAdvMark{Path: p, Gated: true}
	case shcmdAdvRootedRe.MatchString(p):
		return shcmdAdvMark{Path: p}
	}
	return shcmdAdvMark{Gated: true}
}

// shcmdAdvJoin puts a path under the directory the command moved to and folds its "." and ".." parts as text:
// the answer names a deliverable for comparison and opens nothing.
func shcmdAdvJoin(dir, p string) string {
	if dir != "" && !strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "$") {
		p = dir + "/" + p
	}
	var out []string
	for _, part := range strings.Split(p, "/") {
		n := len(out)
		switch {
		case part == "." || part == "" && n > 0:
		case part == ".." && n > 0 && out[n-1] != ".." && out[n-1] != "":
			out = out[:n-1]
		default:
			out = append(out, part)
		}
	}
	return strings.Join(out, "/")
}

// shcmdAdvMoved is the directory after a cd to target.
func shcmdAdvMoved(dir, target string) string {
	if len(dir)+len(target) >= shcmdAdvLongest {
		return "$" // a directory that grows past the longest path is one that cannot be read
	}
	if dir == "" || strings.HasPrefix(target, "/") || strings.HasPrefix(target, "$") {
		return target
	}
	return dir + "/" + target
}

var (
	shcmdAdvShellRe   = shcmdAdvRe(`^(%S*/)?(bash|sh|zsh)$`)
	shcmdAdvOptRe     = regexp.MustCompile(`^[-+]`)
	shcmdAdvOptValRe  = regexp.MustCompile(`^[-+][A-Za-z]*[oO]$`)
	shcmdAdvWaitRe    = regexp.MustCompile(`(^|/)` + regexp.QuoteMeta(shcmdOldWait) + `$`)
	shcmdAdvPathCutRe = regexp.MustCompile(`[<>&].*$`)
)

// shcmdAdvOpenSubst takes the quotes off a "$( )" that holds the mark, so that the command in it stays
// readable. A quoted text inside it is passed over; one with parentheses of its own is left. The look ahead is
// bounded, and what is left past the bound is left to the shared reader.
func shcmdAdvOpenSubst(text string) string {
	var out strings.Builder
	done, spare := 0, 8*len(text)+1<<16
	for i := 0; i < len(text) && spare > 0; {
		n := strings.Index(text[i:], `"$(`)
		if n < 0 {
			break
		}
		i += n
		j := i + 3
		for j < len(text) && text[j] != '(' && text[j] != ')' {
			if text[j] == '"' {
				q := strings.IndexByte(text[j+1:], '"')
				if q < 0 {
					j = len(text)
					break
				}
				j += q + 1
			}
			j++
		}
		spare -= j - i
		if j+1 >= len(text) || text[j] != ')' || text[j+1] != '"' {
			i++
			continue
		}
		if strings.Contains(text[i:j], shcmdOldFlagMark) {
			out.WriteString(text[done:i])
			out.WriteString(text[i+1 : j+1])
			done = j + 2
		}
		i = j + 2
	}
	return out.String() + text[done:]
}

// shcmdAdvMarks is every mark of a deliverable in a command.
func shcmdAdvMarks(command, home string) []shcmdAdvMark {
	text := shcmdAdvTextMarks(command, home)
	old, fresh := shcmdAdvSegMarks(command, home)
	if len(old) > len(text) {
		for i := range old {
			old[i].Uncredited = true
		}
		text = append(text, old...)
	}
	return append(text, fresh...)
}

func shcmdAdvTextMarks(command, home string) []shcmdAdvMark {
	if !strings.Contains(command, shcmdOldWait) {
		return nil
	}
	command = strings.ReplaceAll(command, "\\\n", " ")
	vars := shcmdAdvVars(command)
	last, single := shcmdAdvLast(vars), shcmdAdvSingle(vars)
	opened := shcmdAdvOpenSubst(command)
	var out []shcmdAdvMark
	dir := ""
	for _, p := range shcmdAdvCommands(opened) {
		w := shcmdAdvWords(p)
		if len(w) > 0 && shcmdAdvShellRe.MatchString(w[0]) {
			for w = w[1:]; len(w) > 0 && shcmdAdvOptRe.MatchString(w[0]); {
				n := 1
				if shcmdAdvOptValRe.MatchString(w[0]) && len(w) > 1 {
					n = 2
				}
				w = w[n:]
			}
		}
		if len(w) == 0 {
			continue
		}
		if w[0] == "cd" {
			target := "~"
			for _, a := range w[1:] {
				if a != "--" {
					target = a
					break
				}
			}
			dir = shcmdAdvMoved(dir, shcmdAdvCdTarget(target, single, home))
			continue
		}
		if len(w) < 2 || w[1] != shcmdOldFlagMark && w[1] != shcmdOldFlagRepair || !shcmdAdvWaitRe.MatchString(shcmdAdvExpand(w[0], last, home)) {
			continue
		}
		path := ""
		if len(w) > 2 {
			path = strings.NewReplacer(`"`, "", `'`, "").Replace(shcmdAdvPathCutRe.ReplaceAllString(w[2], ""))
		}
		out = append(out, shcmdAdvMarkOf(shcmdAdvJoin(dir, shcmdAdvExpand(path, single, home))))
	}
	return out
}

func shcmdAdvCdTarget(target string, vars map[string]string, home string) string {
	if target == "-" {
		return "$OLDPWD"
	}
	return shcmdAdvExpand(target, vars, home)
}

// shcmdAdvSegMarks is the marks the shared reader finds: old for those by a script's name, fresh for the verbs'.
func shcmdAdvSegMarks(command, home string) (old, fresh []shcmdAdvMark) {
	segs, inOrder, _ := shcmdAdvSegs(command)
	vars := FrameShellVars(FrameShellCmd{Segs: segs})
	last, single := shcmdAdvLast(vars), shcmdAdvSingle(vars)
	type place struct {
		depth int
		dir   string
	}
	at := []place{{}}
	for i, s := range segs {
		for len(at) > 1 && at[len(at)-1].depth > s.Depth {
			at = at[:len(at)-1]
		}
		if len(s.Words) == 0 {
			continue
		}
		dir := at[len(at)-1].dir
		if s.Prog() == "cd" {
			target := "~"
			for _, a := range s.Words[1:] {
				if a.Text != "--" {
					target = a.Text
					break
				}
			}
			if dir = shcmdAdvMoved(dir, shcmdAdvCdTarget(target, single, home)); at[len(at)-1].depth == s.Depth {
				at[len(at)-1].dir = dir
			} else {
				at = append(at, place{s.Depth, dir})
			}
			continue
		}
		mark := func(args []FrameShellWord) shcmdAdvMark {
			for _, a := range args {
				if strings.HasPrefix(a.Text, "-") {
					continue
				}
				if i >= inOrder {
					break // read on its own: the directory it stands in is not known
				}
				return shcmdAdvMarkOf(shcmdAdvJoin(dir, shcmdAdvExpand(a.Text, single, home)))
			}
			return shcmdAdvMark{Gated: true}
		}
		if s.Words[0].Expands {
			// A program named by a variable of the same command.
			s.Words = append([]FrameShellWord(nil), s.Words...)
			s.Words[0].Text = shcmdAdvExpand(s.Words[0].Text, last, home)
		}
		if args, ok := shcmdVerb(s, seal.MarkInstruction); ok { // the repair form is the same verb with a flag
			fresh = append(fresh, mark(args))
		} else if args, ok := shcmdOld(s, shcmdOldWait); ok && len(args) > 0 && (args[0].Text == shcmdOldFlagMark || args[0].Text == shcmdOldFlagRepair) {
			old = append(old, mark(args[1:]))
		}
	}
	return old, fresh
}
