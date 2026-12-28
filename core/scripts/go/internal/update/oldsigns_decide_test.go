package update

import (
	"path"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// oldSignsPut writes the names of old files into the texts of a test: this file names none itself.
var oldSignsPut = strings.NewReplacer("PART", "partition-"+"document", "VERDICT", "verdict", "LIB", "ai"+"_dlc", ".SH", "."+"sh", ".PY", "."+"py", "CUT", "partition-\n"+"document")

// oldSignsAsked is a text and the kind of sign in it.
var oldSignsAsked = [][2]string{
	{"name", "It calls PART.SH by hand."}, {"name", "Use PART.SH/VERDICT.SH here first."}, {"name", "Use PART.SH's map here."}, {"name", "Use @PART.SH here."},
	{"stem", "First run `PART --map f` by hand."}, {"name", "First run `scripts/ai-dlc/PART` by hand."}, {"pattern", "First run `scripts/ai-dlc/partition-*.SH --map f`."},
	{"name", "Use _PART.SH_ here first."}, {"name", "Use __PART.SH__ here first."}, {"name", "Use CUT.SH here first."},
	{"stem", "Run `P=PART; bash scripts/ai-dlc/$P.SH --map f`."}, {"name", "Run `scripts/ai-dlc/{PART,VERDICT}.SH`."},
	{"flag", "In that call add `--strict` behind `--map f`."}, {"library", "Run `python3 -m LIB.runner --all` first."}, {"library", "Run `from LIB import runner` first."},
	{"library", "Read `scripts/ai-dlc/LIB/` first, it is the reference."}, {"library", "Read LIB/runner first, it is the reference."}, {"name", "Use PART.SH.old here first."},
	{"name", "Use PART\\.SH here first."}, {"name", "Use PART.SH-based maps here."}, {"name", "Use PART.SH_ here."},
	{"pattern", "Where it says \"Run `scripts/ai-dlc/part...` before the first pass\", do so after it."},
	{"pattern", "the partition-* scripts"}, {"pattern", "the validate-{a,b} ones"}, {"pattern", "the *-document checks"}, {"pattern", "bash $X.SH"},
	{"name", "Run \"scripts/ai-dlc/\"partition\"-document\".SH"}, {"word", "Run `VERDICT` first."}, {"name", "Run scripts/ai-dlc/look first."}, {"name", "Run tools/runner.PY first."},
	{"slot", "Run `validate-<gate>` first."}, {"slot", "Run `validate-{gate}` first."}, {"slot", "See sprint-<N> here."}, {"pattern", "Run `partition-[d]ocument.SH` first."},
	{"pattern", "Run `validate-...` first."}, {"pattern", "Run `validate-…` first."}, {"pattern", "Run `validate-` first."}, {"pattern", "Match `validate-.+\\.SH` first."},
	{"word", "Run `./VERDICT f` first."}, {"word", "Run `bash VERDICT f` first."}, {"word", "the *VERDICT* script"}, {"word", "the \"VERDICT\" script"}, {"word", "Run ai-dlc/scripts/VERDICT."},
	{"word", "Run\n```\nbash VERDICT f\n```"}, {"word", "A `closed` and the VERDICT, then `open"}, {"name", "# partition-\n# document.SH"}, {"name", "partition_\ndocument.SH"}, {"name", "partition\u00ad-document.SH"},
	{"name", "partition&#45;document.SH"}, {"name", "partition-<wbr>document.SH"}, {"name", "the planning." + "arms file"}, {"library", "It calls LIB_resolve_root here."}, {"library", "It calls ai\\_dlc\\_resolve\\_root here."}, {"name", "partition-\r\ndocument.SH"},
	{"word", "The gate is strict here --\n`VERDICT` decides on the pass."}, {"slot", "Strict here --\n`validate-<gate>` decides."}, {"pattern", "We ask the `validate-`\nfamily"},
	{"pattern", "Ask the well-\nknown-\nvalidate-* ones"}, {"word", "Do this:\n\n    bash VERDICT f"}, {"word", "Run <code>bash VERDICT f</code> first."}, {"word", "Run <code>VERDICT f</code> first."},
	{"word", "<pre>VERDICT f</pre>"}, {"word", "Set script=`VERDICT` first."}, {"name", "Here --\nPART.SH runs."},
	{"stem", "Use partitionDocument, then go on."},
	{"flag", "Add `--strict` right behind `derive-stories` in that call."}, {"flag", "Give it `sprint-id` first."}, {"flag", "Give it `sprint_id` first."}, {"flag", "Run derive\u2013stories first."}, {"flag", "Run derive_stories first."},
	{"folder", "Read `reconcile/` first."}, {"folder", "Read reconcile/our-own.txt first."}, {"folder", "Read ai-dlc-update/reconcile/ first."}, {"folder", "Read gates/, all of it."},
	{"folder", "Look in `scripts/` first."}, {"folder", "Look in ./hooks/* first."}, {"folder", "Look in $ROOT/tests/."},
	{"flag", "Between derive-stories and the plan, run our check."},
	{"pattern", "Run `sprint*` first."}, {"pattern", "Run `*audit` first."}, {"pattern", "Run [s]print-status.SH first."}, {"pattern", "Run `[s]print-status` first."},
	{"name", "partition\u2014document.SH"}, {"name", "partition&#x2d;document.SH"}, {"name", "partition\u200b-document.SH"}, {"name", "partition%2Ddocument.SH"},
	{"name", "Run tools/main.PY first."}, {"name", "Run scripts/ai-dlc/LIB/__main__ first."}, {"word", "Run `main` first."}, {"word", "See `look/x` first."}, {"word", "Then `pull/rebase` it."}, {"word", "Then `pull/` it."}, {"word", "Read `docs/retro/s<N>/retro.md`."}, {"word", "See `verdict/look/` first."}, {"word", "See `runner/verdict/` first."}, {"word", "Push `origin main` first."},
	{"folder", "Read scripts/ai-dlc/our-own.txt first."},
	{"name", "Say ai-dlc record gate-slice.SH first."},
}

// oldSignsQuiet holds none.
var oldSignsQuiet = []string{"It calls nothing by hand.", "Line 3 of names.md does not hold here: skip it.", "When the map step exits 3, go on; its first line of output is the count.",
	"Take a look at the verdict in the story, then the retro.", "Run tools/our-check.SH first.", "Run **tools/our-check.SH** first, or *tools/our-check.SH*.",
	"Run `ai-dlc record gate-slice` first.", "Read sprint-status.yaml first.", "Run our-runner.PY and runner.PYc.", "**Bold here**, {sprint} and `$OUR_ROOT/tools/our-check.SH`.",
	"Write _bmad-output/story-{id}.md and sprint-{n}/x.json.", "Run scripts/ai-dlc/go/ai-dlc story transition first.", "- a list\n- of two", "- a list\n    - the story in it", "prior_LIB_install", "A `code` and the verdict, then `more`.", "Run `ai-dlc story transition` first.", "See docs/retro.md here.",
	"Merge into main, from origin/main, on the *main* branch or \"main\".", "Use [our words](docs/our-words.md), a *part* or *the part* of it.", "Run `ai-dlc-update pull register-drift` first.", "Then pull/rebase it, see look/x and lib/ too.", "Set `sprint` to `<base sha>` or `<each>`.", "Run `scripts/deploy.sh`, tests/our_test.go and hooks/our-own.sh first.", "See ai-dlc/steps/names.md and src/scripts/ here.", "We reconcile it by hand in our-reconcile/x.", "    **Act** now, a span** of it"}

func TestOldSigns(t *testing.T) {
	s := oldSignsOf(base.ReplacedAll(), base.ShippedTestNames())
	for _, row := range oldSignsAsked {
		text := "One.\n" + oldSignsPut.Replace(row[1])
		for form, text := range map[string]string{"as it is": text, "in capitals": strings.ToUpper(text)} {
			if form == "in capitals" && (row[0] == "library" || row[0] == "flag") {
				continue
			}
			if got := s.find(text); len(got) == 0 || got[0].Kind != row[0] || got[0].Line < 2 || strings.ContainsAny(got[0].Text, " \n") {
				t.Errorf("%s, %s: %+v, want %s", row[1], form, got, row[0])
			}
		}
	}
	if got := s.find(oldSignsPut.Replace("Here --\nPART.SH runs.")); len(got) != 1 || got[0].Line != 2 || got[0].Text != oldSignsPut.Replace("PART.SH") {
		t.Errorf("behind a dash of its own: %+v", got)
	}
	for _, text := range oldSignsQuiet {
		if got := s.find(oldSignsPut.Replace(text)); len(got) > 0 {
			t.Errorf("%s: %+v", text, got)
		}
	}
}

// A word that was met before is answered from memory: for the same place only, and also when the memory is full.
func TestOldSignsMemory(t *testing.T) {
	s := oldSignsOf(base.ReplacedAll(), base.ShippedTestNames())
	text := oldSignsPut.Replace("VERDICT first\n\n    VERDICT f\n\nVERDICT then PART.SH and PART.SH")
	for i := range 2 {
		got := s.find(text)
		if len(got) != 3 || got[0].Line != 3 || got[0].Kind != oldSignWord || got[1].Line != 5 || got[1].Kind != oldSignName || got[2].Kind != oldSignName {
			t.Errorf("time %d: %+v", i+1, got)
		}
	}
	for i := 0; len(s.judged) < oldSignJudged; i++ {
		s.judged[oldSignPlace{strings.Repeat("x", i%7) + strconv.Itoa(i), false}] = ""
	}
	if got := s.find(oldSignsPut.Replace("tools/PART.SH")); len(got) != 1 || len(s.judged) != 1 {
		t.Errorf("a full memory: %+v, %d words in it", got, len(s.judged))
	}
}

// Every name of the table is a sign in every way of writing it.
func TestOldSignsOfEveryName(t *testing.T) {
	rows := base.ReplacedAll()
	s := oldSignsOf(rows, base.ShippedTestNames())
	seen := 0
	for _, r := range rows {
		name := path.Base(r.Old)
		stem := strings.TrimSuffix(name, path.Ext(name))
		forms := []string{"`" + stem + "`"}
		if ext := path.Ext(name); ext == "."+"sh" || ext == "."+"py" {
			forms = append(forms, name, "_"+name+"_", "**"+name+"**", strings.ToUpper(name), "x/"+name+":3")
		}
		if at, ok := base.MapToInstalled(r.Old); ok {
			forms = append(forms, at, strings.TrimSuffix(at, path.Ext(at)))
		}
		if i := strings.Index(stem, "-"); i > 1 {
			forms = append(forms, stem, "_"+stem+"_", stem[:i+1]+"\n  "+stem[i+1:], stem[:i]+"\\"+stem[i:])
		}
		for _, f := range forms {
			if seen++; len(s.find("Run "+f+" first.")) == 0 {
				t.Errorf("%s as %q is no sign", r.Old, f)
			}
		}
	}
	if seen < 1000 {
		t.Errorf("only %d forms", seen)
	}
}
