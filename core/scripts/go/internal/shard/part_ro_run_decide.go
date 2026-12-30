package shard

import (
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// The canonical-run grammar: which text of a `Canonical run:` value is the invocation, whether it records a run at
// all, and whether it narrows the canonical collection. The words, tokens and wrapper declarations it reads are in
// part_ro_words_decide.go.

// PartRoConventions is the project's conventions file. Readable false is a file that is absent or cannot be read,
// which is another answer than a readable empty one: with no file a marker is accepted and every path is refused
// as undeclared; with an empty one both are refused.
type PartRoConventions struct {
	Readable bool
	Text     []byte
}

// PartRoNone is what a value says about not having run.
type PartRoNone int

const (
	PartRoNoneBare  PartRoNone = iota // `none`, `not run`, `not executed` with no reason
	PartRoNoneGiven                   // one of them with a reason carrying a letter or digit
	PartRoNoneNot                     // not a none form at all: an invocation, a pointer, any other text
)

// PartNoneReason reads a value as a none form, after leading blanks, `*` and backticks.
func PartNoneReason(value string) PartRoNone {
	v := strings.TrimLeft(value, partRoMarkup)
	lc := strings.TrimRight(partRoLower(v), "\n")
	for _, w := range []string{"not executed", "not run", "none"} {
		if lc == w {
			return PartRoNoneBare
		}
		if !strings.HasPrefix(lc, w) || partRoAlnum(lc[len(w)]) {
			continue
		}
		for i := len(w); i < len(v); i++ {
			if partRoAlnum(v[i]) {
				return PartRoNoneGiven
			}
		}
		return PartRoNoneBare
	}
	return PartRoNoneNot
}

// PartRunSpan is the invocation a value names, read with no conventions file: what the merge compares with the
// recorded invocation.
func PartRunSpan(value string) string { return partRunSpan(value, PartRoConventions{}) }

// partRunSpan chooses the invocation: the first backticked span that runs pytest; a declared wrapper's run in a
// span before it; else the value's prose when that runs pytest; else the first span, the `$ ` command or the value.
func partRunSpan(value string, conv PartRoConventions) string {
	spans := partRoSpans(value)
	found := -1
	for i, sp := range spans {
		if partRunsPytest(sp) {
			found = i
			break
		}
	}
	if len(spans) > 0 && partRunMayDeclare(conv) {
		for _, sp := range spans {
			if found >= 0 && sp == spans[found] {
				break
			}
			if partRunWrap(sp, conv).state != partRunWrapNone {
				return sp
			}
		}
	}
	if found >= 0 {
		return spans[found]
	}
	command := value
	if i := strings.Index(value, "$ "); i >= 0 {
		command = value[i+2:]
	}
	if len(spans) > 0 {
		c := partRoBefore(command, "`")
		c = partRunCutPair(c, ',', true)
		c = strings.TrimSuffix(c, ",")
		c = partRunCutPair(c, '(', false)
		c = partRunCutCount(c)
		if partRunsPytest(c) {
			return c
		}
		return spans[0]
	}
	return strings.TrimSuffix(strings.TrimPrefix(partRunCutCount(command), "`"), "`")
}

// partRunCutPair cuts s before its first `mark` with a white byte beside it: after it, or before it (and then the
// cut takes the white byte too).
func partRunCutPair(s string, mark byte, whiteAfter bool) string {
	for i := 0; i+1 < len(s); i++ {
		if whiteAfter && s[i] == mark && partRoWhite(s[i+1]) || !whiteAfter && partRoWhite(s[i]) && s[i+1] == mark {
			return s[:i]
		}
	}
	return s
}

var partRunCountWords = map[string]bool{"passed": true, "failed": true, "error": true, "errors": true, "skipped": true,
	"deselected": true, "xfailed": true, "xpassed": true, "warning": true, "warnings": true, "collected": true, "selected": true}

// partRunCutCount cuts s before its first count pair (`1 passed`, `9,234 warnings`), with the white byte before it. The cut is
// at the first place the pair's text stands, which can be inside a longer word before the pair.
func partRunCutCount(s string) string {
	for i := 0; i <= len(s); i++ {
		at := i
		if i < len(s) && partRoWhite(s[i]) {
			at = i + 1
		} else if i > 0 {
			continue
		}
		if at >= len(s) || !partRoDigit(s[at]) {
			continue
		}
		j := at
		for j < len(s) && (partRoDigit(s[j]) || s[j] == ',') {
			j++
		}
		k := j
		for k < len(s) && partRoWhite(s[k]) {
			k++
		}
		e := k
		for e < len(s) && partRoLetter(s[e]) {
			e++
		}
		if k > j && partRunCountWords[s[k:e]] {
			if e < len(s) {
				e++
			}
			return s[:strings.Index(s, s[i:e])]
		}
	}
	return s
}

// PartNoTestRun says whether the invocation collects and runs nothing: a text a run would be read from carries
// `--collect-only`, `--collectonly` or `--co` as a whole word.
func PartNoTestRun(value string, conv PartRoConventions) bool {
	return partRunNoTest(value, partRunSpan(value, conv))
}

func partRunNoTest(value, span string) bool {
	texts := []string{span}
	for _, line := range strings.Split(value, "\n") {
		for i := 0; i+1 < len(line); i++ {
			if line[i] == '$' && line[i+1] == ' ' && (i == 0 || partRoWhite(line[i-1])) {
				texts = append(texts, partRoBefore(line[i:], "`"))
			}
		}
	}
	for _, line := range strings.Split(strings.TrimLeft(value, partRoWhites+"*`"), "\n") {
		texts = append(texts, partRoBefore(line, "`"))
	}
	for _, text := range texts {
		for _, word := range strings.FieldsFunc(text, func(r rune) bool {
			return r > 127 || !(partRoAlnum(byte(r)) || r == '_' || r == '-')
		}) {
			if word == "--collect-only" || word == "--collectonly" || word == "--co" {
				return true
			}
		}
	}
	return false
}

var (
	partRunPointer = regexp.MustCompile(`^(see|refer|n/a|na|tbd|todo|deferred|pending)([^a-z0-9]|$)`)
	partRunCount   = regexp.MustCompile(`[0-9]+[[:space:]]+(passed|failed)([^A-Za-z]|$)`)
	partRunRunner  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9._-]*$`)
)

const partRunRunners = `pytest|py\.test|vitest|jest|npx|go test|cargo test|make test|bun test|npm (run )?test` +
	`|(bash|sh) [^[:space:]` + "`" + `]*test[^[:space:]` + "`" + `/]*\.` + `sh`

// PartRunShape says whether a value records a run. A none form, a pointer word or a collect-only invocation is
// none; then a declared wrapper's run, a runner named in a span, after `$ ` or as the opening command, or a count.
func PartRunShape(value string, conv PartRoConventions) bool {
	if PartNoneReason(value) != PartRoNoneNot {
		return false
	}
	opening := strings.TrimLeft(value, partRoMarkup)
	if partRoAnyLine(partRunPointer, strings.TrimRight(partRoLower(opening), "\n")) {
		return false
	}
	span := partRunSpan(value, conv)
	if partRunNoTest(value, span) {
		return false
	}
	if partRunWrap(span, conv).state == partRunWrapOK {
		return true
	}
	runners := partRunRunners + partRunDeclaredRunners(conv)
	inSpan := regexp.MustCompile("(^|[[:space:]/`])(" + runners + ")([[:space:]`]|$)")
	for _, sp := range partRoSpans(value) {
		if inSpan.MatchString("`" + sp + "`") {
			return true
		}
	}
	command := `([^[:space:]]*/)?(` + runners + `|python[0-9.]* -m pytest)([[:space:]]|$)`
	return partRoAnyLine(regexp.MustCompile(`(^|[[:space:]])\$ `+command), value) ||
		partRoAnyLine(regexp.MustCompile(`^`+command), opening) ||
		partRoAnyLine(partRunCount, value)
}

// partRunDeclaredRunners is the first word of each backticked command on a conventions line naming `canonical`,
// as more alternatives of the runner pattern. A flag, a shell or an interpreter names no runner.
func partRunDeclaredRunners(conv PartRoConventions) string {
	var b strings.Builder
	for _, line := range partRunConvLines(conv) {
		if !strings.Contains(partRoLower(line), "canonical") {
			continue
		}
		for i := 0; i < len(line); i++ {
			if line[i] != '`' {
				continue
			}
			j := i + 1
			for j < len(line) && line[j] != '`' && !partRoWhite(line[j]) {
				j++
			}
			if j == i+1 || j == len(line) || line[j] == '`' {
				continue
			}
			end := strings.IndexByte(line[j:], '`')
			if end < 0 {
				break
			}
			word := partRoBaseName(partRoBefore(line[i+1:j+end+1], " "))
			i = j + end
			if !partRunRunner.MatchString(word) || strings.HasPrefix(word, "python") {
				continue
			}
			switch word {
			case "bash", "sh", "zsh", "env", "cd", "node", "git":
				continue
			}
			b.WriteString("|" + strings.ReplaceAll(word, ".", `\.`))
		}
	}
	return b.String()
}

// PartRunFilter says whether the invocation in a value is the unfiltered canonical collection; when it is not, the
// reason is the text a refusal prints after the invocation.
func PartRunFilter(value string, conv PartRoConventions) (canonical bool, reason string) {
	f := partRunFilter{conv: conv}
	span := strings.TrimRight(partRunSpan(value, conv), "\n")
	if refused := f.read(span); refused != "" {
		return false, refused
	}
	return partRunJudge(partRunClusters(f.rows, conv), conv)
}

// read reads a whole invocation. A returned text refuses at once.
func (f *partRunFilter) read(span string) string {
	if refused := f.chain(span); refused != "" {
		return refused
	}
	if f.commands == 0 {
		if refused := f.quoted(span); refused != "" {
			return refused
		}
	}
	if f.commands == 0 {
		for _, r := range partRunScan(partRunArgs(span, "")) {
			if !strings.HasPrefix(r, "k\t") { // no pytest here: `make -sk`, `xcodebuild -skipX` are not pytest's `-k`
				f.rows = append(f.rows, r)
			}
		}
		f.rows = append(f.rows, "n")
	}
	return ""
}

// partRunNameCluster is a cluster of short flags holding pytest's `-k`: only flags that take no value stand before
// it, because a flag that takes one (`-rk`, `-pkeep`) reads the rest of the token as that value.
var partRunNameCluster = regexp.MustCompile(`^-[qvsxlhVfd]+k`)

// partRunClusters turns every "k" row into the refusal of a plain `-k`, except a cluster some backticked pytest run
// of the conventions carries itself: what they declare canonical stays canonical. Only a command that runs pytest,
// itself or through a declared wrapper, leaves such a row, in the run and in the conventions alike. The old library
// let every such cluster through (record-only-diff line 626); refusing it is a ruled difference.
func partRunClusters(rows []string, conv PartRoConventions) []string {
	var out []string
	var declared map[string]bool
	for _, r := range rows {
		if !strings.HasPrefix(r, "k\t") {
			out = append(out, r)
			continue
		}
		if declared == nil {
			declared = map[string]bool{}
			for _, line := range partRunConvLines(conv) {
				for _, sp := range partRoSpans(line) {
					f := partRunFilter{conv: conv}
					f.read(sp) // read as a run is; a refusal of the rest leaves the rows read so far
					for _, d := range f.rows {
						declared[d] = true
					}
				}
			}
		}
		if !declared[r] {
			out = append(out, "x\tselects tests by name (-k)")
		}
	}
	return out
}

// partRunFilter collects, over the commands of an invocation, the rows partRunScan gives; the row "n" closes one
// command's.
type partRunFilter struct {
	conv     PartRoConventions
	rows     []string
	commands int
}

// chain reads every command of a span that runs pytest or a declared wrapper. A returned text refuses at once.
func (f *partRunFilter) chain(span string) string {
	cwd, addopts := "", ""
	for _, c := range partRunCommands(span) {
		if c == "" {
			continue
		}
		if name := partRoBefore(c, " "); name == "cd" || name == "pushd" {
			dir := ""
			for _, t := range partRunTokens(c)[1:] {
				if len(t) < 2 || t[0] != '-' {
					dir = t
					break
				}
			}
			if dir = partRunUnquoteEnds(dir); dir == "" {
				dir = "~"
			}
			if cwd == "" {
				cwd = "."
			}
			cwd = partRunJoinVars(cwd, dir)
			continue
		} else if name == "popd" {
			cwd = ""
			continue
		}
		pytest := partRunIsPytest(c) || partRunBarePytest(c)
		if !pytest && (strings.HasPrefix(c, "export PYTEST_ADDOPTS=") || strings.HasPrefix(c, "PYTEST_ADDOPTS=")) {
			addopts = ""
			for _, t := range partRunTokens(c) {
				if v, ok := strings.CutPrefix(t, "PYTEST_ADDOPTS="); ok {
					addopts = partRunUnquoteEnds(v)
					break
				}
			}
			continue
		}
		var args []string
		wrapped := partRunWrap(c, f.conv)
		switch {
		case wrapped.state == partRunWrapOutside:
			return wrapped.reason
		case wrapped.state == partRunWrapOK:
			args = wrapped.payload
		case pytest:
			args = partRunArgs(c, addopts)
		default:
			if program := partRunUndeclaredWrapper(c); program != "" {
				return "runs " + program + ", a wrapper the conventions do not declare, handing pytest the arguments after its --; declare it in docs/" +
					"coding-conventions" + ".md as `<program> <options> -- <pytest args>`"
			}
			continue
		}
		f.commands++
		rows := partRunScan(args)
		if wrapped.state == partRunWrapNone && cwd != "" {
			rows = partRunUnder(rows, cwd)
		}
		f.rows = append(append(f.rows, rows...), "n")
	}
	return ""
}

// quoted reads a quoted token whose text runs pytest (`bash -lc "cd backend && pytest -k x"`) as a span of its own,
// at any depth.
func (f *partRunFilter) quoted(span string) string {
	for _, t := range partRunTokens(span) {
		if len(t) < 2 || t[0] != '"' && t[0] != '\'' || t[len(t)-1] != t[0] {
			continue
		}
		inner := strings.ReplaceAll(t[1:len(t)-1], `\"`, `"`)
		read := f.quoted
		if partRunsPytest(inner) {
			read = f.chain
		}
		if refused := read(inner); refused != "" {
			return refused
		}
	}
	return ""
}

// partRunArgs is the arguments a command hands pytest: PYTEST_ADDOPTS first, then the tokens after the pytest word
// to the first pipe or chain operator, redirections skipped. With no pytest word, only the flags and the test-file
// arguments, so another runner's package path is never read as narrowing.
func partRunArgs(span, addopts string) []string {
	var before, after []string
	seen, dashes, skip := false, false, false
	for _, w := range partRunTokens(span) {
		if skip {
			skip = false
			continue
		}
		if partRunOperator(w) {
			if !seen {
				before, dashes = nil, false
				continue
			}
			if partRunChainOp(w) {
				break
			}
			skip = partRunTargetNext(w)
			continue
		}
		if seen {
			after = append(after, w)
			continue
		}
		if name := partRoBaseName(w); name == "pytest" || name == "py.test" {
			seen = true
			continue
		}
		if v, ok := strings.CutPrefix(w, "PYTEST_ADDOPTS="); ok {
			addopts = partRunUnquoteEnds(v)
			continue
		}
		if dashes && w[0] != '-' {
			w = partRunPassed + w
		}
		dashes = dashes || w == "--"
		before = append(before, w)
	}
	if seen {
		return append(partRunTokens(addopts), after...)
	}
	var out []string
	for _, w := range before {
		if w[0] == '-' && w != "-m" && w != "-c" || partRunTestFile.MatchString(partRoBaseName(w)) {
			out = append(out, w)
		}
	}
	return out
}

const partRunPassed = "--passed-path="

var partRunTestFile = regexp.MustCompile(`\.(test|spec)\.[A-Za-z0-9]+$|_test\.go$|^test_.*\.py$|_test\.py$`)

// partRunValueOptions take the next token as their value.
var partRunValueOptions = partRoSet(`-p -n -c -W -r --rootdir --tb --maxfail --basetemp --timeout --junitxml --durations
 --log-level --dist --numprocesses --confcutdir --config-file --pythonwarnings --durations-min --junit-xml --junit-prefix
 --log-format --log-date-format --log-cli-level --log-cli-format --log-cli-date-format --log-file --log-file-level
 --log-file-format --log-file-date-format --log-auto-indent --capture --import-mode --doctest-glob --doctest-report
 --show-capture --color --code-highlight --assert --verbosity --last-failed-no-failures --lfnf --pdbcls --maxprocesses
 --tx --rsyncdir --cov-config --cov-fail-under --cov-context --timeout-method --timeout_method --reruns --reruns-delay
 --only-rerun --randomly-seed --asyncio-mode --ds --dc`)

// partRunScan reads arguments into rows: "m<TAB><marker>", "p<TAB><path>", "x<TAB><refusal>", "k<TAB><cluster>" for
// short flags with `-k` among them (partRunClusters decides it), and "f<TAB>x" or "f<TAB>ff" for a stop at the
// first failure and a failed-first order, which narrow only together.
func partRunScan(args []string) []string {
	var rows []string
	add := func(kind, text string) { rows = append(rows, kind+"\t"+text) }
	const ( // what the token before this one still waits for
		nothing = iota
		value
		optional
		marker
		override
	)
	pending, quote, text := nothing, "", ""
	dashes := false // a bare `--` was read: what follows is no option to pytest
	for _, a := range args {
		if quote != "" { // a marker expression opened by a quote its own token did not close
			text += " " + a
			if strings.HasSuffix(a, quote) {
				quote = ""
				add("m", partRunUnquoteBoth(text))
			}
			continue
		}
		if pending == optional {
			pending = nothing
			if len(a) < 2 || a[0] != '-' {
				continue
			}
		}
		if pending != nothing {
			switch {
			case pending == override:
				rows = append(rows, partRunOverride(a)...)
			case pending == marker && len(a) >= 2 && (a[0] == '"' || a[0] == '\'') && a[len(a)-1] == a[0]:
				add("m", a[1:len(a)-1])
			case pending == marker && (a[0] == '"' || a[0] == '\''):
				quote, text = a[:1], a[1:]
			case pending == marker:
				add("m", a)
			}
			pending = nothing
			continue
		}
		if len(a) >= 3 && (a[0] == '"' || a[0] == '\'') && a[len(a)-1] == a[0] {
			a = a[1 : len(a)-1]
		}
		name, _, hasValue := strings.Cut(a, "=")
		switch {
		case strings.HasPrefix(a, "-k"), name == "--keyword":
			add("x", "selects tests by name ("+a+")")
		case name == "--deselect":
			add("x", "deselects tests ("+a+")")
		case a == "-t", name == "--testNamePattern", name == "-run":
			add("x", "selects tests by name ("+a+")")
		case name == "--ignore", name == "--ignore-glob":
			add("x", "ignores part of the collection ("+a+")")
		case a == "--lf", a == "--last-failed":
			add("x", "re-runs only the last failures ("+a+")")
		case strings.HasPrefix(a, partRunPassed):
			add("x", "hands the runner a path after -- ("+a[len(partRunPassed):]+")")
		case a == "-x", a == "--exitfirst":
			add("f", "x")
		case a == "--ff", a == "--failed-first":
			add("f", "ff")
		case a == "-m":
			pending = marker
		case strings.HasPrefix(a, "-m"):
			add("m", partRunUnquoteBoth(a[2:]))
		case a == "-o", a == "--override-ini":
			pending = override
		case strings.HasPrefix(a, "-o"):
			rows = append(rows, partRunOverride(a[2:])...)
		case name == "--override-ini" && hasValue:
			rows = append(rows, partRunOverride(a[len("--override-ini="):])...)
		case a == "--cov", a == "--cov-report":
			pending = optional
		case partRunValueOptions[a]:
			pending = value
		case a == "--":
			dashes = true
		case !dashes && partRunNameCluster.MatchString(a):
			add("k", a)
		case a[0] == '-':
		case strings.Contains(a, "::"), strings.HasSuffix(a, ".py"), strings.Contains(a, ".test."),
			strings.Contains(a, ".spec."), strings.HasSuffix(a, "_test.go"):
			add("x", "names a file or test node ("+a+")")
		default:
			p := strings.TrimSuffix(strings.TrimPrefix(a, "./"), "/")
			if p == "" {
				p = "."
			}
			add("p", p)
		}
	}
	return rows
}

// partRunOverride reads the value of `-o`: `addopts=` is arguments, to its first `;` or ini comment; an override of
// a collection setting changes what is collected.
func partRunOverride(v string) []string {
	key, rest, ok := strings.Cut(partRunUnquoteBoth(v), "=")
	if !ok {
		return nil
	}
	switch key {
	case "python_files", "python_classes", "python_functions", "testpaths", "norecursedirs":
		return []string{"x\toverrides the collection setting " + key + " (-o " + key + "=" + rest + ")"}
	case "addopts":
		return partRunScan(partRunTokens(partRunCutPair(partRoBefore(rest, ";"), '#', false)))
	}
	return nil
}

// partRunUnder reads a command's path rows under the directory a `cd` moved it to; naming none, the directory is
// its path.
func partRunUnder(rows []string, cwd string) []string {
	dir, ok := partRunVar(cwd)
	if !ok {
		return nil
	}
	var out []string
	named := false
	for _, r := range rows {
		if p, isPath := strings.CutPrefix(r, "p\t"); isPath {
			named = true
			r = "p\t" + partRunJoin(dir, partRoBefore(p, "\t"))
		}
		out = append(out, r)
	}
	if !named {
		out = append(out, "p\t"+dir)
	}
	// A directory spelled with an escape can hold a line break, and the rows are lines.
	return strings.Split(strings.Join(out, "\n"), "\n")
}

// partRunJudge decides the rows of a whole invocation: any refusal first, then each marker and path against what
// the conventions' own pytest spans carry.
func partRunJudge(rows []string, conv PartRoConventions) (bool, string) {
	var kept []string
	stops, failedFirst := false, false
	for _, r := range rows {
		switch kind, text, _ := strings.Cut(r, "\t"); kind {
		case "f":
			stops, failedFirst = stops || text == "x", failedFirst || text == "ff"
		case "n":
			if stops && failedFirst {
				kept = append(kept, "x\tstops at the first of the previous failures (-x with --ff)")
			}
			stops, failedFirst = false, false
		default:
			kept = append(kept, r)
		}
	}
	for _, r := range kept {
		if kind, text, _ := strings.Cut(r, "\t"); kind == "x" {
			if text = partRoBefore(text, "\t"); text != "" {
				return false, text
			}
			break
		}
	}
	var markers, paths []string
	for _, line := range partRunConvLines(conv) {
		for _, sp := range partRoSpans(line) {
			if !partRunNamesPytest.MatchString("`" + sp + "`") {
				continue
			}
			for _, r := range partRunScan(partRunArgs(sp, "")) {
				if v, ok := strings.CutPrefix(r, "m\t"); ok {
					markers = append(markers, v)
				} else if v, ok := strings.CutPrefix(r, "p\t"); ok && v != "." {
					paths = append(paths, v)
				}
			}
		}
	}
	for _, r := range kept {
		kind, v, _ := strings.Cut(strings.Trim(r, "\t"), "\t")
		v = strings.TrimLeft(v, "\t")
		switch kind {
		case "m":
			if conv.Readable && !partRunDeclared(v, markers, partRunSameValue) {
				return false, "selects by marker (-m " + v + "), which the conventions do not declare canonical"
			}
		case "p":
			if v == "." || conv.Readable && partRunDeclared(v, paths, partRunCovers) {
				continue
			}
			if conv.Readable {
				return false, "narrows the collection to the path " + v + ", which the conventions do not declare canonical"
			}
			return false, "narrows the collection to the path " + v + " (no conventions file declares it canonical)"
		}
	}
	return true, ""
}

var partRunNamesPytest = regexp.MustCompile("(^|[[:space:]/`])(pytest|py\\.test)([[:space:]`]|$)")

func partRunDeclared(v string, declared []string, same func(v, d string) bool) bool {
	v, ok := partRunVar(v)
	for _, d := range declared {
		if ok && same(v, d) {
			return true
		}
	}
	return false
}

// partRunCovers: the path is the declared one, an absolute spelling of it, or a directory that contains it.
func partRunCovers(v, d string) bool {
	return partRunSameValue(v, d) || strings.HasSuffix(v, "/"+d) || strings.HasPrefix(d, v+"/")
}
