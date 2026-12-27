package state

import (
	"strings"

	"ai-dlc/internal/base"
)

// LookScript is the verb: how a verb of this program is called. The words are the verb's own; with the first of
// them alone, every verb that begins with it is a row.
func LookScript(w base.World, args []string) base.Result {
	l, res, stop := lookStart(w, LookScriptVerb, args, nil)
	if stop {
		return res
	}
	if len(l.args.Words) == 0 {
		return base.Usage(w, LookScriptVerb)
	}
	want := strings.Join(l.args.Words, " ")
	var group []base.Verb
	for _, v := range base.Verbs() {
		if v.Name == want {
			group = []base.Verb{v}
			break
		}
		if strings.HasPrefix(v.Name, want+" ") {
			group = append(group, v)
		}
	}
	for _, v := range group {
		l.rows.add("%s", strings.TrimRight(lookProgram+" "+v.Name+" "+v.Usage, " "))
	}
	if len(group) == 0 {
		l.rows.absent("verb %s (%s %s prints them all)", want, lookProgram, base.VerbsWord)
	}
	return l.end()
}
