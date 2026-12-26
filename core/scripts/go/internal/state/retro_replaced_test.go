package state

import (
	"regexp"
	"strings"
	"sync"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// The gate's own verb, which a build has when package gate is linked in. In these tests, which cannot link it, a
// stand-in answers: it passes, or does what the test of that project root asks.
var retroRotates sync.Map

func init() {
	if !retroHas(base.Names(), retroRotateVerb) {
		base.Swap(base.Verb{Name: retroRotateVerb, Run: func(w base.World, args []string) base.Result {
			if f, ok := retroRotates.Load(w.Root); ok {
				return f.(func(base.World, []string) base.Result)(w, args)
			}
			return base.Result{}
		}})
	}
}

func TestReplacedT4(t *testing.T) {
	basetest.Beside(t)
	names, rows := base.Names(), 0
	for _, r := range base.ReplacedAll() {
		base := r.Old[strings.LastIndexByte(r.Old, '/')+1:]
		if !regexp.MustCompile(`^(retro-|deploy-validate-run|architecture-|gen-architecture|report-propagation|label-source)`).MatchString(base) {
			continue
		}
		rows++
		if verb, ok := strings.CutPrefix(r.Verb, "ai-dlc "); (r.Verb == "" && r.Note == "") || (r.Verb != "" && (!ok || !retroHas(names, verb))) {
			t.Errorf("%+v", r)
		}
		if r.Verb != "" && r.Form != "" && r.Form[0] != '-' && !strings.HasSuffix(r.Verb, " "+r.Form) {
			t.Errorf("the mode word and the verb differ: %+v", r)
		}
	}
	if rows != 41 {
		t.Errorf("%d rows", rows)
	}
}

// The rows give the stronger form of a call no weaker verb, and an option that is gone no verb at all.
func TestReplacedT4Picks(t *testing.T) {
	basetest.Beside(t)
	for _, c := range [][3]string{{"deploy-validate-run", "discharge 7 --checkpoint", ""}, {"deploy-validate-run", "discharge 7", ""},
		{"deploy-validate-run", "pvc 7", DeployPvcVerb}, {"label-source-check", "--items CO-1", RetroLabelSourcesVerb},
		{"label-source-check", "--backlog f --items CO-1", ""}} {
		var rows []base.Replacement
		for _, r := range base.ReplacedAll() {
			if r.Old == "core/scripts/"+c[0]+".sh" {
				rows = append(rows, r)
			}
		}
		r, _, ok := base.PickReplacement(rows, c[1])
		if ok != (c[2] != "") || ok && r.Verb != "ai-dlc "+c[2] {
			t.Errorf("%s %s: %v %+v", c[0], c[1], ok, r)
		}
	}
}
