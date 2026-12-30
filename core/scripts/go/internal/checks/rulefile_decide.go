package checks

import (
	"cmp"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

type rulefileHit struct {
	Path string
	Line int
	Text string
}

// rulefileClass is what one scan found. Tier 1: a hit breaks a rule as it stands. Tier 2: a hit has the shape of
// a break, and a person decides. None is why the scan had nothing to judge; "" says it ran.
type rulefileClass struct {
	Label string
	Tier  int
	Hits  []rulefileHit
	None  string
}

const rulefileOrigin = `formerly|renamed|extracted from|moved from|previously`

var (
	rulefileTag       = regexp.MustCompile(`\bv\d+\.\d+\.\d+|\bS\d{2,4}\b`)
	rulefileParen     = regexp.MustCompile(`\([^)]*\b(used to|` + rulefileOrigin + `)\b[^)]*\)`)
	rulefileWas       = regexp.MustCompile(`\b(` + rulefileOrigin + `)\b`)
	rulefileDate      = regexp.MustCompile(`\b(?:19|20)\d{2}-\d{2}-\d{2}\b`)
	rulefileGrant     = regexp.MustCompile("`[A-Z][a-z]+ <[a-z]+>`")
	rulefileNarrative = regexp.MustCompile(`because we\b|got burned|after the .{0,40}incident|when we found|learned that\b|measured:|it turned out\b|historically\b|before it was\b`)
	rulefileHead      = regexp.MustCompile(`^\s*(?:[-*>]\s+)*(\*\*|#+\s*)minimum mechanism\b`)
	rulefileField     = regexp.MustCompile(`failures? caught:`)
	rulefileSoft      = regexp.MustCompile(`\b(should|try to|consider|prefer|in most cases|when possible|ideally)\b`)
	rulefileMandate   = regexp.MustCompile(`MUST|SHALL|mandate|enforce(?:[^r]|$)|require|violation|gate.FAIL`)
	rulefileExempt    = regexp.MustCompile(`should (not|never)|the user should|(do not|don't|never) (try to|consider|prefer)|not a .{0,20}mandate`)
	rulefileTriple    = []struct {
		name string
		rx   *regexp.Regexp
	}{
		{"failure-caught", regexp.MustCompile(`failures?\s+caught|\bcatches:`)},
		{"false-positive-cost", regexp.MustCompile(`false[-\s]*positive`)},
		{"removal-condition", regexp.MustCompile(`removal\s+condition|retired?s?\s+when|removed?\s+when|drop\s+this\s+gate\s+once`)},
	}
)

// rulefileOrigins is tier 1: a version or sprint tag, a remark in brackets on where a rule came from, a date.
func rulefileOrigins(files []rulefileFile) []rulefileClass {
	tag, paren, date := rulefileClass{Label: "ORIGIN_TAG", Tier: 1}, rulefileClass{Label: "ORIGIN_PARENTHETICAL", Tier: 1}, rulefileClass{Label: "EMBEDDED_DATE", Tier: 1}
	for _, f := range files {
		for _, l := range rulefileProse(f) {
			if at := rulefileTag.FindStringIndex(rulefileUsed(l.Text)); at != nil {
				tag.Hits = append(tag.Hits, rulefileHit{f.Path, l.N, "origin tag '" + l.raw(at) + "' in rule prose: " + l.trimmed()})
			} else if at := rulefileRemark(l.Low); at != nil {
				paren.Hits = append(paren.Hits, rulefileHit{f.Path, l.N, "origin parenthetical: " + l.raw(at)})
			}
			if at := rulefileDate.FindStringIndex(rulefileUsed(l.Text)); at != nil {
				date.Hits = append(date.Hits, rulefileHit{f.Path, l.N, "embedded date '" + l.raw(at) + "': " + l.trimmed()})
			}
		}
	}
	return []rulefileClass{tag, paren, date}
}

func rulefileRemark(low string) []int {
	used := rulefileUsed(low)
	for _, at := range rulefileParen.FindAllStringIndex(used, -1) {
		if s := used[at[0]:at[1]]; rulefileWas.MatchString(s) || rulefileHistory("", s[1:len(s)-1]) {
			return at
		}
	}
	return nil
}

// rulefileGrants is tier 1: the authoring rules forbid the ways a rule could carry an origin, so their Style block
// must also show the form a rule's name may take.
func rulefileGrants(files []rulefileFile) rulefileClass {
	const open = "**Style:**"
	c := rulefileClass{Label: "IDENTIFIER_GRANT", Tier: 1, None: "no rule-authoring.md in the corpus"}
	for _, f := range files {
		if f.Path[strings.LastIndex(f.Path, "/")+1:] != "rule-authoring.md" {
			continue
		}
		c.None = ""
		start, shown := 0, false
		for _, l := range f.Lines {
			if strings.HasPrefix(l.Raw, open) {
				start, shown = l.N, false
			} else if start > 0 && strings.HasPrefix(l.Raw, "**") {
				break
			} else if start > 0 {
				shown = shown || rulefileGrant.MatchString(l.Raw)
			}
		}
		if start == 0 {
			c.Hits = append(c.Hits, rulefileHit{f.Path, 1, "no `" + open + "` block: nothing says what name a rule may carry"})
		} else if !shown {
			c.Hits = append(c.Hits, rulefileHit{f.Path, start, "the `" + open + "` block shows no name a rule may carry, such as `Rule <n>` or `Step <n>`"})
		}
	}
	return c
}

// A role's model is the project's setting, so no skill or role text names or ranks one.
var (
	rulefileModel = regexp.MustCompile(`\b(Opus|Sonnet|Haiku|Fable|opus|sonnet|haiku|fable)\b|cheaper.model|stronger (model|reviewer)` +
		`|higher .model|model tier|escalated (model )?tier|model quality|Opus-grade|(more|less) (capable|powerful) model` +
		"|\\b(standard|whose|dev.s) tier\\b|standard model|`[a-z-]+\\.md`.s pins?\\b|role file.{0,20}(\\bpins?\\b|holds the model)" +
		`|gate-adjudicator.{0,40}\badversary\b.{0,12}\bmodel\b|\badversary\b.{0,12}\bmodel\b.{0,40}gate-adjudicator` +
		`|gate-adjudicator.{0,40}\bmodel\b.{0,20}\badversary\b|\bmodel\b.{0,20}\badversary\b.{0,40}gate-adjudicator`)
	rulefileTier   = regexp.MustCompile(`\b(your|this) tier\b`)
	rulefileStays  = regexp.MustCompile(`tier-[0-9] finding stays at $`)
	rulefileArg    = regexp.MustCompile(`\$[0-9]|\$ARGUMENTS`)
	rulefileArgKey = regexp.MustCompile(`^arguments\s*:`)
)

const rulefileLadder = " of the escalation ladder"

func rulefileModelAt(l rulefileLine) []int {
	if at := rulefileModel.FindStringIndex(l.Text); at != nil {
		return at
	}
	for _, at := range rulefileTier.FindAllStringIndex(l.Text, -1) {
		stays := l.Text[at[0]:at[0]+4] == "this" && rulefileStays.MatchString(l.raw([]int{0, at[0]}))
		if !stays && !strings.HasPrefix(l.Text[at[1]:], rulefileLadder) {
			return at
		}
	}
	return nil
}

// rulefileModels is tier 1, over every line of the skill and role text.
func rulefileModels(files []rulefileFile) rulefileClass {
	c := rulefileClass{Label: "ROLE_MODEL_NAMING", Tier: 1}
	for _, f := range files {
		for _, l := range f.Lines {
			if at := rulefileModelAt(l); at != nil {
				c.Hits = append(c.Hits, rulefileHit{f.Path, l.N, "names or ranks a role model '" + l.raw(at) + "': " + rulefileCut(l.trimmed(), 100)})
			}
		}
	}
	return c
}

// rulefileArgs is tier 1, over the files the harness loads as a skill's body: it puts the operator's own words in
// place of such a token, in code too.
func rulefileArgs(files []rulefileFile) rulefileClass {
	c := rulefileClass{Label: "SKILL_ARG_SUBSTITUTION", Tier: 1}
	for _, f := range files {
		end := 0
		if strings.Trim(f.Lines[0].Text, rulefileBlank) == "---" {
			end = 1 + slices.IndexFunc(f.Lines[1:], func(l rulefileLine) bool { return strings.Trim(l.Text, rulefileBlank) == "---" })
		}
		for i, l := range f.Lines {
			if i > 0 && i < end && rulefileArgKey.MatchString(l.Text) {
				c.Hits = append(c.Hits, rulefileHit{f.Path, l.N, "frontmatter `arguments:` lets each name it lists be replaced: " + rulefileCut(l.trimmed(), 100)})
			}
			if at := rulefileArg.FindStringIndex(l.Text); at != nil {
				c.Hits = append(c.Hits, rulefileHit{f.Path, l.N, "skill-argument token '" + l.raw(at) + "' is replaced when the skill is called: " + rulefileCut(l.trimmed(), 100)})
			}
		}
	}
	return c
}

// rulefileShapes is tier 2: a rule that tells its own story, a mechanism block without its three fields, and soft
// words in a paragraph that sets a duty.
func rulefileShapes(files []rulefileFile) []rulefileClass {
	story, triple, soft := rulefileClass{Label: "NARRATIVE_DRIFT", Tier: 2}, rulefileClass{Label: "INCOMPLETE_26C", Tier: 2}, rulefileClass{Label: "RULE_WEAKNESS", Tier: 2}
	for _, f := range files {
		prose, prev := rulefileProse(f), ""
		for _, l := range prose {
			if rulefileNarrative.MatchString(rulefileUsed(l.Low)) || rulefileHistory(prev, l.Low) {
				story.Hits = append(story.Hits, rulefileHit{f.Path, l.N, l.trimmed()})
			}
			prev = l.Low
		}
		triple.Hits = append(triple.Hits, rulefileBlocks(f)...)
		for len(prose) > 0 {
			n := slices.IndexFunc(prose, func(l rulefileLine) bool { return strings.Trim(l.Text, rulefileBlank) == "" })
			if n < 0 {
				n = len(prose)
			}
			soft.Hits = append(soft.Hits, rulefileWeak(f.Path, prose[:n])...)
			prose = prose[min(n+1, len(prose)):]
		}
	}
	slices.SortStableFunc(triple.Hits, func(a, b rulefileHit) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line))
	})
	return []rulefileClass{story, triple, soft}
}

// rulefileBlocks reads each mechanism block to the next one or to the next heading.
func rulefileBlocks(f rulefileFile) (hits []rulefileHit) {
	var first *rulefileLine
	var body []string
	end := func() {
		if first == nil {
			return
		}
		var missing []string
		for _, field := range rulefileTriple {
			if !field.rx.MatchString(strings.Join(body, " ")) {
				missing = append(missing, field.name)
			}
		}
		if missing != nil {
			hits = append(hits, rulefileHit{f.Path, first.N, "26(c) block missing " + strings.Join(missing, "+") + ": " + rulefileCut(first.trimmed(), 60)})
		}
		first, body = nil, nil
	}
	for i, l := range f.Lines {
		used := rulefileUsed(l.Low)
		if rulefileHead.MatchString(used) || first == nil && rulefileField.MatchString(used) {
			end()
			first = &f.Lines[i]
		} else if strings.HasPrefix(l.Raw, "#") {
			end()
		}
		if first != nil {
			body = append(body, l.Low)
		}
	}
	end()
	return hits
}

func rulefileWeak(path string, para []rulefileLine) (hits []rulefileHit) {
	var all []string
	for _, l := range para {
		all = append(all, l.Text)
	}
	if !rulefileMandate.MatchString(rulefileUsed(strings.Join(all, " "))) {
		return nil
	}
	for _, l := range para {
		if rulefileSoft.MatchString(rulefileUsed(l.Low)) && !rulefileExempt.MatchString(l.Low) {
			hits = append(hits, rulefileHit{path, l.N, "soft language in a mandating passage: " + l.trimmed()})
		}
	}
	return hits
}

var (
	rulefilePointer = regexp.MustCompile("(?:read and follow|lives in|defined in|canonical(?:\\s+\\w+){0,3}\\s+in|schema in|see)\\s+`([^`]+)`")
	rulefileLoaded  = regexp.MustCompile(`^(steps/|schemas/|team-roles/|templates/|rule-bodies/|(rule-authoring\.md|escalations\.md|core-manifest\.md|enforcement-map\.yaml)$)`)
	// the update skill's text also points at its own files: beside it by name, or below reconcile/
	rulefileUpdateLoaded = regexp.MustCompile(rulefileLoaded.String() + `|^(reconcile/.+|[^/]+\.md)$`)
	rulefileKinds        = []string{".md", ".json", ".yaml", "." + "sh"}
)

// rulefilePointers is every pointer in the files whose target loaded matches; Text is the target as written.
func rulefilePointers(files []rulefileFile, loaded *regexp.Regexp) (out []rulefileHit) {
	for _, f := range files {
		for _, l := range rulefileProse(f) {
			for _, at := range rulefilePointer.FindAllStringSubmatchIndex(l.Low, -1) {
				from, to := at[2], at[3]
				if hash := strings.IndexByte(l.Text[from:to], '#'); hash >= 0 {
					to = from + hash
				}
				from += len(l.Text[from:to]) - len(strings.TrimLeft(l.Text[from:to], rulefileBlank))
				to = from + len(strings.TrimRight(l.Text[from:to], rulefileBlank))
				target := l.Text[from:to]
				ends := func(kind string) bool { return strings.HasSuffix(target, kind) }
				if !strings.Contains(target, " ") && slices.ContainsFunc(rulefileKinds, ends) && loaded.MatchString(target) {
					out = append(out, rulefileHit{f.Path, l.N, l.raw([]int{from, to})})
				}
			}
		}
	}
	return out
}

func rulefileCut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// The values of --fail-on: which findings the exit answers for.
var rulefileThresholds = map[string]func(tier int, core bool) bool{
	"any":                 func(int, bool) bool { return true },
	"deterministic":       func(tier int, core bool) bool { return tier == 1 },
	"local":               func(tier int, core bool) bool { return !core },
	"local-deterministic": func(tier int, core bool) bool { return tier == 1 && !core },
}

var rulefileStars = regexp.MustCompile(`\*\*/?|\*|\?`)

// rulefileCore says whether a file is upstream's: a pattern of the core set names it, with * and ? kept inside one
// directory name. A project's file further down than a pattern reaches is the project's own.
func rulefileCore(globs []string, path string) bool {
	return slices.ContainsFunc(globs, func(g string) bool {
		if _, ok := base.IsCore([]string{g}, path); !ok {
			return false
		}
		var rx strings.Builder
		from := 0
		for _, at := range rulefileStars.FindAllStringIndex(g, -1) {
			rx.WriteString(regexp.QuoteMeta(g[from:at[0]]))
			rx.WriteString(map[string]string{"*": "[^/]*", "?": "[^/]"}[g[at[0]:at[1]]])
			if at[1]-at[0] > 1 {
				rx.WriteString(".*")
			}
			from = at[1]
		}
		return regexp.MustCompile("^" + rx.String() + regexp.QuoteMeta(g[from:]) + "$").MatchString(path)
	})
}
