package gate

import (
	"fmt"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// rowValues is what fills the {NAME}s of a row's arguments. A name with no value is unfilled, which refuses.
// STORY is one of Stories at a time.
type rowValues struct {
	Named   map[string]string
	Stories []string
}

// with is v with one more value.
func (v rowValues) with(name, value string) rowValues {
	named := map[string]string{name: value}
	for k, x := range v.Named {
		if k != name {
			named[k] = x
		}
	}
	return rowValues{Named: named, Stories: v.Stories}
}

// The form a value must have. A name that is not here takes any value that is one word.
var valueForms = map[string]*regexp.Regexp{
	"SPRINT":   regexp.MustCompile(`\A[0-9]+\z`),
	"SHA":      regexp.MustCompile(`\A[0-9a-f]{7,64}\z`),
	"BASE":     regexp.MustCompile(`\A[A-Za-z0-9_./~^-]+\z`),
	"NONCE":    regexp.MustCompile(`\A[a-z-]+-[0-9]{8}T[0-9]{6}Z\z`),
	"WORKTREE": regexp.MustCompile(`\A/[A-Za-z0-9_./+@:~-]+\z`),
	"STEP":     regexp.MustCompile(`\A[A-Za-z0-9_.-]+\.md\z`),
	"REVIEW":   regexp.MustCompile(`\A(?:none|multi-index|/[A-Za-z0-9_./+@:~-]+\.md)\z`),
}

// valueOK says whether a value may stand for a name. None is empty, starts with a dash (a rule would read it
// as a flag) or holds a line end or a NUL.
func valueOK(name, value string) bool {
	if value == "" || value[0] == '-' || strings.ContainsAny(value, "\n\x00") {
		return false
	}
	form := valueForms[name]
	return form == nil || form.MatchString(value)
}

var (
	placeholderRE = regexp.MustCompile(`\{([A-Z_]+)\}`)
	storiesRE     = regexp.MustCompile(`\A\{STORIES(?::(--?[a-z][a-z-]*))?\}\z`)
)

// asksFor says whether a row's arguments hold a placeholder.
func asksFor(args []string, name string) bool {
	for _, a := range args {
		if strings.Contains(a, "{"+name+"}") || name == "STORIES" && storiesRE.MatchString(a) {
			return true
		}
	}
	return false
}

// fillWords puts the values into a row's arguments. {STORIES} is every story, each behind its flag when it
// names one. refused is why the row cannot be run; nothing of it may be run then.
func fillWords(args []string, v rowValues) (words []string, refused string) {
	for _, a := range args {
		if m := storiesRE.FindStringSubmatch(a); m != nil {
			if len(v.Stories) == 0 {
				return nil, "{STORIES} has no story file"
			}
			for _, s := range v.Stories {
				if !valueOK("STORY", s) {
					return nil, fmt.Sprintf("story path outside its grammar: %q", s)
				}
				if m[1] != "" {
					words = append(words, m[1])
				}
				words = append(words, s)
			}
			continue
		}
		if strings.Contains(a, "{STORIES") {
			return nil, fmt.Sprintf("%q is not {STORIES} or {STORIES:--flag}, a word of its own with a flag in small letters", a)
		}
		for _, m := range placeholderRE.FindAllStringSubmatch(a, -1) {
			value, name := v.Named[m[1]], m[1]
			if value == "" {
				return nil, fmt.Sprintf("placeholder {%s} is unfilled; pass the flag that supplies it", name)
			}
			if !valueOK(name, value) {
				return nil, fmt.Sprintf("value for {%s} is outside its grammar: %q", name, value)
			}
		}
		words = append(words, placeholderRE.ReplaceAllStringFunc(a, func(p string) string { return v.Named[p[1:len(p)-1]] }))
	}
	return words, ""
}

// cutArm cuts a project's own arm into words as a shell does: at blanks outside quotes, a backslash taking
// the next character as it is. ok is false for a quote or a backslash left open.
func cutArm(s string) (words []string, ok bool) {
	var word []byte
	in, quote := false, byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote == '\'' && c != '\'', quote == '"' && c != '"' && c != '\\':
			word = append(word, c)
		case quote != 0 && c == quote:
			quote = 0
		case c == '\\':
			i++
			if i == len(s) {
				return nil, false
			}
			if quote == '"' && s[i] != '"' && s[i] != '\\' {
				word = append(word, '\\')
			}
			word, in = append(word, s[i]), true
		case c == '\'' || c == '"':
			quote, in = c, true
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			if in {
				words = append(words, string(word))
			}
			word, in = nil, false
		default:
			word, in = append(word, c), true
		}
	}
	if quote != 0 {
		return nil, false
	}
	if in {
		words = append(words, string(word))
	}
	return words, true
}
