package update

import (
	"cmp"
	"path"
	"regexp"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// The kinds of an oldSign.
const (
	oldSignName    = "name"    // the name of an old file, however it is written, with its extension or in a path of an old folder
	oldSignStem    = "stem"    // the same without either
	oldSignLibrary = "library" // ai_dlc, the old Python library, or a function that begins with it
	oldSignPattern = "pattern" // a glob, a list in braces, a variable or three dots where the name of an old file could stand
	oldSignWord    = "word"    // an old file's name that is one plain word, in code, in quotes, emphasised or behind a slash
	oldSignSlot    = "slot"    // a placeholder, as <x> or {x}, behind or before a part of an old name
	oldSignFolder  = "folder"  // a path in a folder that old files stood in, or the last name of one before a slash
	oldSignTest    = "test"    // the name of an old test
	oldSignFlag    = "flag"    // a flag, or a mode of two words, that the table of old files names

	// oldSignCommon is no kind that find gives: a name that is a common word without its underscores, as __main__. It is a
	// sign with its extension, in an old folder and in code, and none elsewhere: main is a branch.
	oldSignCommon = "common"
)

// oldSign is one word of a text that may mean something a release deleted. Text is the word as it is written; one that is
// split behind a dash at the end of a line is put together, and Line, counted from 1, is where it begins.
type oldSign struct {
	Line       int
	Kind, Text string
}

// oldSigns looks for such words. base.OldFinder says which old file a name IS and stays quiet when in doubt; this one speaks
// when in doubt, for a reader whose silence would be a decision. Nothing finds a file that is meant without its name.
type oldSigns struct {
	names   map[string]string // the letters and digits of a name, to its kind; oldSignWord for a plain word
	files   map[string]bool   // file names of old files, folded
	stems   []string          // the names, folded
	folders []string          // folded
	flags   map[string]bool
	short   *regexp.Regexp          // a folder by its last name alone
	verbs   []string                // new commands that hold an old name
	most    int                     // how many parts the longest name has
	judged  map[oldSignPlace]string // the kind of each word met: a text says the same words again and again
}

// oldSignPlace is all that the kind of a word depends on.
type oldSignPlace struct {
	word string
	code bool
}

// oldSignJudged is how many words are remembered before the memory begins anew; one that is longer than oldSignShort is not.
const oldSignJudged, oldSignShort = 1 << 18, 80

var (
	oldSignFold = strings.NewReplacer("'s", "", "’s", "", "\\", "", "'", "", "\"", "", "*", "", "`", "", "_", "-", "\u00ad", "", "<wbr>", "", "<code>", "", "</code>", "", "<pre>", "", "</pre>", "", "&#45;", "-", "&#x2d;", "-", "&hyphen;", "-", "&dash;", "-", "&ndash;", "-", "&mdash;", "-", "&shy;", "", "%2d", "-",
		"\u2010", "-", "\u2011", "-", "\u2012", "-", "\u2013", "-", "\u2014", "-", "\u2015", "-", "\u2212", "-", "\ufe58", "-", "\ufe63", "-", "\uff0d", "-",
		"\u200b", "", "\u200c", "", "\u200d", "", "\u2060", "", "\ufeff", "")
	oldSignRun     = regexp.MustCompile(`[a-z0-9-]*[a-z0-9]`)
	oldSignScript  = regexp.MustCompile(`^\.(sh|py|js)([^a-z]|$)`)
	oldSignData    = regexp.MustCompile(`^\.(ya?ml|jsonl?|md|txt|tsv|csv|log|html)([^a-z0-9.-]|\.?$)`)
	oldSignTick    = regexp.MustCompile("`+|</?([cC][oO][dD][eE]|[pP][rR][eE])>")
	oldSignExt     = regexp.MustCompile(`^\.[a-z]+`)
	oldSignDots    = regexp.MustCompile(`\.\.\.|\x{2026}|\.[+*]`)
	oldSignSet     = regexp.MustCompile(`\[[^\]\s]*\]([A-Za-z0-9_.*-])`)
	oldSignMode    = regexp.MustCompile(`^[a-z]+([-_][a-z]+)+$`)
	oldSignLong    = regexp.MustCompile(`--[a-zA-Z][a-zA-Z0-9-]*`)
	oldSignLibName = regexp.MustCompile(`(^_*|[^A-Za-z0-9_])ai_dlc([^A-Za-z0-9]|$)`)
)

// oldSignShared are last names of old folders that a project has for its own files too. One is a sign only when no file in it
// is named.
var oldSignShared = []string{"ai-dlc", "docs", "hooks", "scripts", "tests"}

const oldSignMeta = "*?{}$<["

func oldSignParts(s string) []string {
	return strings.FieldsFunc(oldSignFold.Replace(base.LowerASCII(s)), func(r rune) bool { return r == '-' })
}

func oldSignsOf(rows []base.Replacement, tests []string) *oldSigns {
	s := &oldSigns{names: map[string]string{}, files: map[string]bool{}, flags: map[string]bool{}}
	add := func(stem, kind string) {
		parts := oldSignParts(strings.TrimLeft(stem, "."))
		s.most = max(s.most, len(parts))
		if len(parts) == 1 && strings.HasPrefix(stem, "__") {
			kind = oldSignCommon
		} else if len(parts) == 1 {
			kind = oldSignWord
		}
		key := strings.Join(parts, "")
		if _, had := s.names[key]; !had && key != "" {
			s.names[key] = kind
			s.stems = append(s.stems, strings.Join(parts, "-"))
		}
	}
	for _, r := range rows {
		name := path.Base(r.Old)
		s.files[strings.TrimLeft(oldSignFold.Replace(base.LowerASCII(name)), "-.")] = true
		add(strings.TrimSuffix(name, path.Ext(name)), oldSignStem)
		at, _ := base.MapToInstalled(r.Old)
		for _, p := range []string{r.Old, at} {
			if d := oldSignFold.Replace(base.LowerASCII(path.Dir(p))); strings.Contains(d, "/") && !slices.Contains(s.folders, d) {
				s.folders = append(s.folders, d)
			}
		}
		for _, f := range oldSignLong.FindAllString(r.Form, -1) {
			s.flags[f] = true
		}
	}
	for _, t := range tests {
		add(t, oldSignTest)
	}
	for _, r := range rows {
		mode, _, _ := strings.Cut(r.Form, " ")
		if key := strings.Join(oldSignParts(mode), ""); oldSignMode.MatchString(mode) && s.names[key] == "" {
			s.names[key] = oldSignFlag
			s.most = max(s.most, len(oldSignParts(mode)))
		}
	}
	var own, all []string
	for _, d := range s.folders {
		if name := path.Base(d); slices.Contains(oldSignShared, name) {
			all = append(all, regexp.QuoteMeta(name))
		} else {
			own = append(own, regexp.QuoteMeta(name))
		}
	}
	s.short = regexp.MustCompile(`(^|[^a-z0-9-])(` + strings.Join(own, "|") + `)/|^([^a-z0-9/-]|\.\.?/|\$[({]?[a-z0-9-]+[)}]?/)*(` + strings.Join(all, "|") + `)/([^a-z0-9.-]|\.?$)`)
	var verbs []string
	for _, r := range rows {
		if r.Verb != "" && !slices.Contains(verbs, r.Verb) && len(s.find("`"+r.Verb+"`")) > 0 {
			verbs = append(verbs, r.Verb)
		}
	}
	slices.SortFunc(verbs, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	s.verbs, s.judged = verbs, map[oldSignPlace]string{}
	return s
}

// find returns the words of a text that are a sign, in the order written, each with its first kind in the order above. A
// new command that holds an old name is none, nor is a file of data that shares the name of a script. Words on two lines
// with a dash between them are one word, or each its own when the one word is no sign.
func (s *oldSigns) find(text string) (signs []oldSign) {
	type piece struct {
		oldSign
		code bool
	}
	var word []piece
	add := func(p piece) bool {
		p.Kind = s.kind(p.Text, p.code)
		if p.Kind != "" {
			signs = append(signs, p.oldSign)
		}
		return p.Kind != ""
	}
	flush := func() {
		if len(word) > 1 {
			one := word[0]
			for _, p := range word[1:] {
				one.Text = strings.TrimRight(one.Text, "\\") + p.Text
			}
			if add(one) {
				word = nil
			}
		}
		for _, p := range word {
			add(p)
		}
		word = nil
	}
	coded := oldSignCode(text)
	for i, l := range strings.Split(text, "\n") {
		l = strings.TrimSuffix(l, "\r")
		if strings.Contains(l, "ai-dlc") { // every new command begins so
			for _, v := range s.verbs {
				l = oldSignBlank(l, v)
			}
		}
		words, from, ticks := base.FieldsAwk(l), 0, 0
		if len(words) > 1 && strings.Trim(words[0], ">#/") == "" {
			words = words[1:]
		}
		for j, w := range words {
			at := from + strings.Index(l[from:], w)
			ticks += oldSignTicks(l[from:at])
			if j > 0 || len(word) > 0 && !oldSignJoins(word[len(word)-1].Text, w) {
				flush()
			}
			word = append(word, piece{oldSign{Line: i + 1, Text: w}, coded(i, ticks)})
			ticks += oldSignTicks(w)
			from = at + len(w)
		}
	}
	flush()
	return signs
}

// oldSignJoins says whether a word at the end of a line and the first of the next may be one that was split at a dash.
func oldSignJoins(end, begin string) bool {
	end = oldSignFold.Replace(base.LowerASCII(end))
	return oldSignRun.MatchString(end) && strings.HasSuffix(end, "-") || len(begin) > 1 && begin[0] == '-' && oldSignRun.MatchString(base.LowerASCII(begin[1:2]))
}

// oldSignBlank takes the arguments of a new command out of a line.
func oldSignBlank(line, verb string) string {
	for from := 0; ; {
		i := strings.Index(line[from:], verb)
		if i < 0 {
			return line
		}
		i += from
		from = i + len(verb)
		if from == len(line) || !strings.ContainsRune("-_./\\*?{$", rune(line[from])) && !oldSignRun.MatchString(base.LowerASCII(line[from:from+1])) {
			line = line[:i] + strings.Repeat(" ", len(verb)) + line[from:]
		}
	}
}

func oldSignOdd(r rune) bool {
	return (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z')
}

// oldSignMarked says whether a name in a word has a quote, an emphasis, a backtick or a tag right in front of it.
func oldSignMarked(word, name string) bool {
	before, _, ok := strings.Cut(base.LowerASCII(word), name)
	return ok && strings.TrimRight(before, "\"'*_`>\u201c\u2018") != before
}

// oldSignCode says of a place in a text, a line counted from 0 and the marks of code in front of it there, whether it stands
// in code: in a fence, on a line as deep as indented code, or behind an odd number of marks of its paragraph. A paragraph
// where they do not pair is code from the first one on.
func oldSignCode(text string) func(line, ticks int) bool {
	lines := strings.Split(text, "\n")
	fenced, before, first, all := make([]bool, len(lines)), make([]int, len(lines)), 0, 0
	odd := make([]bool, len(lines))
	var f rereadFence
	end := func(to int) {
		for k := first; k < to; k++ {
			odd[k] = all%2 == 1
		}
		first, all = to, 0
	}
	for i, l := range lines {
		if fenced[i] = f.code(l); fenced[i] || base.TrimSpaceC(l) == "" {
			end(i + 1)
			continue
		}
		fenced[i] = rereadWidth(rereadIndent(l)) >= 4 && !rereadMarker.MatchString(l)
		before[i] = all
		all += oldSignTicks(l)
	}
	end(len(lines))
	return func(line, ticks int) bool {
		n := before[line] + ticks
		return fenced[line] || n%2 == 1 || odd[line] && n > 0
	}
}

// oldSignTicks counts the marks of code in a text: runs of backticks, and tags.
func oldSignTicks(s string) int {
	if !strings.ContainsAny(s, "`<") { // each mark begins with one of them; the pattern is slow
		return 0
	}
	return len(oldSignTick.FindAllString(s, -1))
}

// kind is judge, asked once for each word.
func (s *oldSigns) kind(word string, code bool) string {
	at := oldSignPlace{word, code}
	kind, met := s.judged[at]
	if met {
		return kind
	}
	kind = s.judge(word, code)
	if s.judged != nil && len(word) <= oldSignShort {
		if len(s.judged) == oldSignJudged {
			clear(s.judged)
		}
		at.word = strings.Clone(word) // a part of a text would keep the text
		s.judged[at] = kind
	}
	return kind
}

// judge is the kind of a word, "" for none, given whether it stands in code.
func (s *oldSigns) judge(word string, code bool) string {
	if plain := strings.TrimRight(word, ",;:"); !code && !strings.ContainsFunc(plain, oldSignOdd) { // most words
		if kind := s.names[base.LowerASCII(plain)]; kind != oldSignWord && kind != oldSignCommon {
			return kind
		}
		return ""
	}
	folded := oldSignFold.Replace(base.LowerASCII(word))
	found := map[string]bool{}
	code = code || oldSignTicks(word) > 0
	for _, at := range oldSignRun.FindAllStringIndex(folded, -1) {
		run, rest := folded[at[0]:at[1]], strings.TrimLeft(folded[at[1]:], "-")
		if data := oldSignData.FindStringSubmatchIndex(rest); data != nil && !s.files[strings.TrimLeft(run, "-")+rest[:data[3]]] {
			continue
		}
		if s.files[strings.TrimLeft(run, "-")+oldSignExt.FindString(rest)] {
			found[oldSignName] = true
		}
		parts := strings.FieldsFunc(run, func(r rune) bool { return r == '-' })
		for i := range parts {
			key := ""
			for _, p := range parts[i:min(i+s.most, len(parts))] {
				key += p
				kind := s.names[key]
				if kind == oldSignStem && (oldSignScript.MatchString(rest) || s.in(folded, false)) {
					kind = oldSignName
				}
				if kind != oldSignWord && kind != oldSignCommon {
					found[kind] = kind != ""
				} else if len(parts) == 1 && (oldSignScript.MatchString(rest) || s.in(folded[:at[0]], true)) {
					found[oldSignName] = true
				} else if len(parts) == 1 && (code || kind == oldSignWord && (oldSignMarked(word, key) || at[0] > 0 && folded[at[0]-1] == '/' && (at[1] == len(folded) || !strings.ContainsRune("/-{<$[?", rune(folded[at[1]]))))) {
					found[oldSignWord] = true
				}
			}
		}
	}
	// Each slow pattern is asked only of a word with the letters that it cannot do without.
	plain := strings.ReplaceAll(word, "\\", "")
	found[oldSignLibrary] = strings.Contains(plain, "ai_dlc") && oldSignLibName.MatchString(plain)
	found[s.pattern(word, code)] = true
	found[oldSignFolder] = s.in(folded, false) || strings.Contains(folded, "/") && s.short.MatchString(folded)
	for _, f := range oldSignLong.FindAllString(word, -1) {
		found[oldSignFlag] = found[oldSignFlag] || s.flags[f]
	}
	for _, k := range []string{oldSignName, oldSignStem, oldSignLibrary, oldSignPattern, oldSignWord, oldSignSlot, oldSignFolder, oldSignTest, oldSignFlag} {
		if found[k] {
			return k
		}
	}
	return ""
}

// in says whether a folded word holds one of the folders, or ends with it and a slash. The new program's own is none.
func (s *oldSigns) in(folded string, ends bool) bool {
	for _, d := range s.folders {
		if ends && strings.HasSuffix(folded, d+"/") {
			return true
		}
		_, rest, ok := strings.Cut(folded, d)
		if !ends && ok && !strings.HasPrefix(rest, "/go/") && (rest == "" || oldSignRun.FindString(rest[:1]) == "" && rest[0] != '-') {
			return true
		}
	}
	return false
}

// pattern is the kind of a word that leaves open what stands in a part of it, where an old file's name could stand: in the
// name of a script, in a path of an old folder, or beside a part of an old name, in code also without a dash between, where it is a glob. "" for every other word.
func (s *oldSigns) pattern(word string, code bool) string {
	if strings.ContainsAny(word, ".\u2026") {
		word = oldSignDots.ReplaceAllString(word, "*")
	}
	if strings.Contains(word, "[") {
		word = oldSignSet.ReplaceAllString(word, "?$1")
	}
	w := strings.TrimLeft(word, "([\"'_`")
	if t := strings.TrimLeft(w, "*"); !code && t != w && t != "" && !strings.ContainsRune("-./_", rune(t[0])) {
		w = t // emphasis
	}
	for w = strings.TrimRight(w, ")]\"'_`,;:.!"); !code && strings.HasSuffix(w, "*"); {
		t := strings.TrimRight(w, "*_`")
		if t == "" || strings.ContainsRune("-./", rune(t[len(t)-1])) {
			break
		}
		w = strings.TrimRight(t, ")]\"'`,;:.!")
	}
	w = base.LowerASCII(strings.NewReplacer("\\", "", "\"", "", "'", "", "`", "").Replace(w))
	if strings.HasSuffix(w, "-") {
		w += "*"
	}
	first, last := strings.IndexAny(w, oldSignMeta), strings.LastIndexAny(w, oldSignMeta)
	if first < 0 {
		return ""
	}
	if s.in(strings.ReplaceAll(w, "_", "-"), false) {
		return oldSignPattern
	}
	name := w[strings.LastIndex(w, "/")+1:]
	ext := path.Ext(name)
	if strings.ContainsAny(name, oldSignMeta) && oldSignScript.MatchString(ext) {
		return oldSignPattern
	}
	if oldSignData.MatchString(ext) || name == "" {
		return ""
	}
	before, after := strings.ReplaceAll(w[strings.LastIndex(w[:first], "/")+1:first], "_", "-"), strings.ReplaceAll(w[last+1:], "_", "-")
	glob := code && (w[first] == '*' || w[first] == '?') && !strings.Contains(w, "**")
	if !slices.ContainsFunc(s.stems, func(stem string) bool {
		return len(before) > 2 && (glob || strings.HasSuffix(before, "-")) && strings.HasPrefix(stem, before) ||
			len(after) > 2 && (glob || strings.HasPrefix(after, "-")) && strings.HasSuffix(stem, after)
	}) {
		return ""
	}
	if w[first] == '<' || w[first] == '{' && !strings.Contains(w, ",") {
		return oldSignSlot
	}
	return oldSignPattern
}
