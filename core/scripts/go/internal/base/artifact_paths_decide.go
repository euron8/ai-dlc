package base

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ArtifactFileState says what came of reading one of the files that declare artifact paths.
type ArtifactFileState int

const (
	// ArtifactFileAbsent: there is no file of that name (a directory of that name is not one).
	ArtifactFileAbsent ArtifactFileState = iota
	// ArtifactFileUnread: it is there and could not be read in full, so what it declares is unknown.
	ArtifactFileUnread
	// ArtifactFileRead: Text is the whole of it.
	ArtifactFileRead
)

// ArtifactFile is one declaring file: the path it is reported under and what reading it gave.
type ArtifactFile struct {
	Path  string
	State ArtifactFileState
	Text  string
}

// artifactFiles is everything the answers are decided from.
type artifactFiles struct {
	Contract, Grammar, Consumer ArtifactFile
}

// artifactArgs is the command line of `paths artifact`, taken apart.
type artifactArgs struct {
	What, Root, Grammar string
}

const (
	artifactScanRoots      = "scan-roots"
	artifactAreas          = "areas"
	artifactGrammarFile    = "grammar-file"
	artifactConsumerFile   = "consumer-file"
	artifactConsumerSyntax = "consumer-syntax"
	artifactNotSprintIDs   = "not-sprint-ids"
)

// parseArtifactArgs takes exactly one of the six words, and --root and --grammar each with a value.
func parseArtifactArgs(args []string) (a artifactArgs, ok bool) {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case artifactScanRoots, artifactAreas, artifactGrammarFile, artifactConsumerFile, artifactConsumerSyntax, artifactNotSprintIDs:
			if a.What != "" {
				return artifactArgs{}, false
			}
			a.What = args[i]
		case "--root", "--grammar":
			if i+1 >= len(args) || args[i+1] == "" {
				return artifactArgs{}, false
			}
			if args[i] == "--root" {
				a.Root = args[i+1]
			} else {
				a.Grammar = args[i+1]
			}
			i++
		default:
			return artifactArgs{}, false
		}
	}
	return a, a.What != ""
}

// artifactCandidates is where a file of the ai-dlc skill is looked for under a tree: the consumer layout
// first, then the distribution's.
func artifactCandidates(name string) []string {
	return []string{".claude/skills/ai-dlc/" + name, "core/skills/ai-dlc/" + name}
}

// pickArtifactFile is the first candidate that is there, readable or not: an unreadable one is never passed
// over for the next.
func pickArtifactFile(candidates []ArtifactFile) ArtifactFile {
	for _, f := range candidates {
		if f.State != ArtifactFileAbsent {
			return f
		}
	}
	return ArtifactFile{}
}

// artifactFileFrom states what a read gave. Bytes that are not valid UTF-8 are a failed read.
func artifactFileFrom(path string, absent, failed bool, data []byte) ArtifactFile {
	switch {
	case absent:
		return ArtifactFile{Path: path}
	case failed || !utf8.Valid(data):
		return ArtifactFile{Path: path, State: ArtifactFileUnread}
	}
	return ArtifactFile{Path: path, State: ArtifactFileRead, Text: string(data)}
}

const artifactUnread = "could not be read in full (its permissions, or a byte that is not valid UTF-8)"

// decideArtifactGrammarFile is the grammar's path. It needs the file to be there, not to be readable.
func decideArtifactGrammarFile(f artifactFiles) (string, error) {
	if f.Grammar.State == ArtifactFileAbsent {
		if f.Grammar.Path != "" {
			return "", fmt.Errorf("no grammar file at %s", f.Grammar.Path)
		}
		return "", fmt.Errorf("no artifact-path-grammar.md in the tree, so its scan roots and areas are unknown")
	}
	return f.Grammar.Path, nil
}

func artifactGrammarText(f artifactFiles) (string, error) {
	if _, err := decideArtifactGrammarFile(f); err != nil {
		return "", err
	}
	if f.Grammar.State == ArtifactFileUnread {
		return "", fmt.Errorf("%s %s, so what it declares is unknown", f.Grammar.Path, artifactUnread)
	}
	return f.Grammar.Text, nil
}

func artifactContractReadable(f artifactFiles) error {
	if f.Contract.State == ArtifactFileUnread {
		return fmt.Errorf("%s %s, so the consumer file it names is unknown", f.Contract.Path, artifactUnread)
	}
	return nil
}

// artifactDeclaration refuses when the consumer's declaration, or the contract that names it, exists and
// could not be read. An absent one declares nothing.
func artifactDeclaration(f artifactFiles) (string, error) {
	if err := artifactContractReadable(f); err != nil {
		return "", err
	}
	if f.Consumer.State == ArtifactFileUnread {
		return "", fmt.Errorf("%s %s, so what it declares is unknown", f.Consumer.Path, artifactUnread)
	}
	return f.Consumer.Text, nil
}

func decideArtifactScanRoots(f artifactFiles) ([]string, error) {
	text, err := artifactGrammarText(f)
	if err != nil {
		return nil, err
	}
	roots := artifactScanRootsOf(text)
	if len(roots) == 0 {
		return nil, fmt.Errorf("%s declares no scan roots; an empty set would make every tree conforming", f.Grammar.Path)
	}
	return roots, nil
}

// decideArtifactAreas is the grammar's areas joined with the consumer's, sorted, each once.
func decideArtifactAreas(f artifactFiles) ([]string, error) {
	declared, err := artifactDeclaration(f)
	if err != nil {
		return nil, err
	}
	text, err := artifactGrammarText(f)
	if err != nil {
		return nil, err
	}
	areas := artifactBlock(text, "areas")
	if len(areas) == 0 {
		return nil, fmt.Errorf("%s declares no areas; without them every area is inferred", f.Grammar.Path)
	}
	areas = append(areas, artifactBlock(declared, "areas")...)
	sort.Strings(areas)
	out := areas[:0]
	for i, a := range areas {
		if i == 0 || a != areas[i-1] {
			out = append(out, a)
		}
	}
	return out, nil
}

// decideArtifactConsumerFile is the path the contract names, whether or not a file is there.
func decideArtifactConsumerFile(f artifactFiles) (string, error) {
	if err := artifactContractReadable(f); err != nil {
		return "", err
	}
	p := artifactConsumerPath(f.Contract.Text)
	if p == "" {
		return "", fmt.Errorf("the tree's layer-contract.yaml is missing or names no consumer_artifact_paths_file, so nothing says where a consumer declares its areas")
	}
	return p, nil
}

// decideArtifactNotSprintIDs is the consumer's declared ids that can be a mask, lowercased, each once, in
// file order.
func decideArtifactNotSprintIDs(f artifactFiles) ([]string, error) {
	text, err := artifactDeclaration(f)
	if err != nil {
		return nil, err
	}
	var out []string
	seen := map[string]bool{}
	for _, e := range artifactBlock(text, artifactNotSprintIDs) {
		id := artifactLower(e)
		if artifactCanMask(id) && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, nil
}

var artifactAreaLine = regexp.MustCompile(`^area:[[:space:]]*[^[:space:]]`)

// decideArtifactConsumerSyntax is one line for each thing in the consumer's file that looks like a
// declaration and is not read as one. A failed read is such a line; only a tree with no grammar is an error.
func decideArtifactConsumerSyntax(f artifactFiles) ([]string, error) {
	const lead = "UNREADABLE DECLARATION: "
	for _, d := range []ArtifactFile{f.Contract, f.Consumer} {
		if d.State == ArtifactFileUnread {
			return []string{lead + d.Path + " " + artifactUnread + ", so what the project declares is unknown."}, nil
		}
	}
	if _, err := decideArtifactGrammarFile(f); err != nil {
		return nil, err
	}
	var out []string
	say := func(format string, a ...any) {
		out = append(out, lead+f.Consumer.Path+" "+fmt.Sprintf(format, a...))
	}
	lines := artifactLines(f.Consumer.Text)

	areaLines := 0
	for _, l := range lines {
		if artifactAreaLine.MatchString(l) {
			areaLines++
		}
	}
	if areaLines > 0 && len(artifactBlock(f.Consumer.Text, "areas")) == 0 {
		say("carries %d 'area:' line(s) and no readable 'areas:' block, so none of them is read. Put 'areas:' alone at column 0 and each area beneath it, indented exactly two spaces.", areaLines)
	}

	const header = artifactNotSprintIDs + ":"
	inBlock, sawHeader := false, false
	for _, l := range lines {
		if l == header {
			inBlock, sawHeader = true, true
			continue
		}
		if strings.HasPrefix(l, header) {
			say("carries the header line '%s' that is not exactly '%s', so it is not read. Put the header alone on its line and each id beneath it, indented exactly two spaces.", artifactShown(l), header)
		}
		if strings.TrimSpace(l) == "" {
			continue
		}
		if first, _ := utf8.DecodeRuneInString(l); !unicode.IsSpace(first) {
			inBlock = false
		}
		if inBlock && !artifactIsEntry(l) {
			say("'%s' line '%s' is not read: an entry is indented exactly two spaces, then the id, with no tab.", header, artifactShown(l))
		}
	}
	entries := artifactBlock(f.Consumer.Text, artifactNotSprintIDs)
	if sawHeader && len(entries) == 0 {
		say("carries a '%s' header with no readable entry beneath it, so no id is declared.", header)
	}
	for _, e := range entries {
		if !artifactCanMask(artifactLower(e)) {
			say("'%s' entry '%s' is not read: an entry is one id as a filename spells it, with no '/', whitespace or control character, and with a sprint token of its own.", header, artifactShown(e))
		}
	}
	return out, nil
}

func artifactShown(s string) string {
	return strings.NewReplacer("\t", `\t`, "\r", `\r`).Replace(s)
}

func artifactLines(text string) []string {
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// artifactIsEntry: exactly two spaces, then something that is not a space.
func artifactIsEntry(line string) bool {
	return len(line) > 2 && line[:2] == "  " && line[2] != ' '
}

// artifactBlock is the entries under `<name>:` standing alone at column 0. A line that starts with anything
// but a space, a tab included, ends the block; any other line that is not an entry is passed over.
func artifactBlock(text, name string) []string {
	var out []string
	in := false
	for _, l := range artifactLines(text) {
		switch {
		case l == name+":":
			in = true
		case l != "" && l[0] != ' ':
			in = false
		case in && artifactIsEntry(l):
			out = append(out, l[2:])
		}
	}
	return out
}

// artifactScanRootsOf is the non-empty lines of the fenced block whose opening line names scan-roots.
func artifactScanRootsOf(text string) []string {
	const fence = "```"
	var out []string
	in := false
	for _, l := range artifactLines(text) {
		switch {
		case l == fence+artifactScanRoots:
			in = true
		case strings.HasPrefix(l, fence):
			in = false
		case in && l != "":
			out = append(out, l)
		}
	}
	return out
}

// artifactConsumerPath is the value of the contract's first consumer_artifact_paths_file line, or "".
func artifactConsumerPath(contract string) string {
	for _, l := range artifactLines(contract) {
		if v, ok := strings.CutPrefix(l, "consumer_artifact_paths_file:"); ok {
			return strings.ReplaceAll(strings.TrimSpace(v), `"`, "")
		}
	}
	return ""
}

// artifactCanMask: one filename part that carries a sprint token of its own. Without one it would mask
// nothing. id is already lowercased.
func artifactCanMask(id string) bool {
	bad := strings.ContainsFunc(id, func(r rune) bool { return r == '/' || unicode.IsSpace(r) || unicode.IsControl(r) })
	return !bad && SprintToken(id)
}

// artifactLower lowers ASCII letters only, so every byte keeps its place.
func artifactLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// The sprint-token rules. Each function reads ONE component of a path. The plain form reads the name of a
// real file, where a sprint is digits; the Prescribed form reads a path written in prose, where it may also
// be a placeholder; the Var form reads a path in a shell text, where it is a variable's expansion.
var (
	sprintTokenRE           = regexp.MustCompile(`(^|-)(s|S|sprint-)[0-9]+($|[-.])`)
	sprintTokenPrescribedRE = regexp.MustCompile(`(^|-)(s|S|sprint-)(<N>|N|\*|[0-9]+)($|[-.])`)
	sprintSlotRE            = regexp.MustCompile(`^s[0-9]+$`)
	sprintSlotPrescribedRE  = regexp.MustCompile(`^s(<N>|N|\*|[0-9]+)$`)
	concealsSprintRE        = regexp.MustCompile(`<([^>]*-)?(id|N|sprint)(-[^>]*)?>`)
	concealsSprintIDRE      = regexp.MustCompile(`<([^>]*-)?id(-[^>]*)?>`)
	carriesVarRE            = regexp.MustCompile(`\$(\{[A-Za-z_]|[A-Za-z_])`)
	sprintSlotVarRE         = regexp.MustCompile(`^s\$(\{[A-Za-z_][A-Za-z0-9_]*\}|[A-Za-z_][A-Za-z0-9_]*)$`)
	sprintTokenVarRE        = regexp.MustCompile(`(^|-)(s|S|sprint-)\$(\{[A-Za-z_][A-Za-z0-9_]*\}|[A-Za-z_][A-Za-z0-9_]*)($|[-.])`)
	sprintWholeRE           = regexp.MustCompile(`^(s|sprint-)[0-9]+$`)
)

// SprintToken: the component of a real path carries a sprint token anywhere in it. The slot itself matches
// too; a caller that allows the slot asks SprintSlot.
func SprintToken(component string) bool { return sprintTokenRE.MatchString(component) }

// SprintTokenPrescribed is SprintToken over a path written in prose.
func SprintTokenPrescribed(component string) bool {
	return sprintTokenPrescribedRE.MatchString(component)
}

// SprintSlot: the component of a real path IS the reserved sprint directory.
func SprintSlot(component string) bool { return sprintSlotRE.MatchString(component) }

// SprintSlotPrescribed is SprintSlot over a path written in prose: a placeholder or digits.
func SprintSlotPrescribed(component string) bool {
	return sprintSlotPrescribedRE.MatchString(component)
}

// ConcealsSprint: a placeholder in a prescribed basename names something whose expansion carries a sprint.
// The name is matched by whole hyphen-separated segment (id, N, sprint), never by substring. A visible
// token such as `sprint-<N>` matches as well; it is SprintTokenPrescribed's subject and the caller takes it out.
func ConcealsSprint(basename string) bool { return concealsSprintRE.MatchString(basename) }

// ConcealsSprintID is the part of ConcealsSprint that standing inside the sprint slot does not excuse: an id
// is itself spelled sprint-first, so the basename still carries the sprint.
func ConcealsSprintID(basename string) bool { return concealsSprintIDRE.MatchString(basename) }

// CarriesVar: the basename carries a variable's expansion, whatever its name.
func CarriesVar(basename string) bool { return carriesVarRE.MatchString(basename) }

// SprintSlotVar: the component is the sprint slot with its number expanded.
func SprintSlotVar(component string) bool { return sprintSlotVarRE.MatchString(component) }

// SprintTokenVar: the component carries a sprint token whose number is expanded. The slot matches too.
func SprintTokenVar(component string) bool { return sprintTokenVarRE.MatchString(component) }

// ArtifactMask hides the declared not-sprint ids in one component of a real path before its sprint tokens
// are read. An occurrence (letter case ignored) counts when the component's start or `-` is on its left and
// the component's end, `-` or `.` on its right. A component that is wholly a sprint token comes back
// unchanged: a declaration never hides a slot. restore puts the originals back in any string made from masked.
func ArtifactMask(ids []string, component string) (masked string, restore func(string) string) {
	masked = component
	var pairs []string
	if !sprintWholeRE.MatchString(artifactLower(component)) {
		mark := "\x01"
		for strings.Contains(component, mark) {
			mark += "\x01"
		}
		for _, id := range ids {
			masked, pairs = artifactMaskOne(artifactLower(id), masked, mark, pairs)
		}
	}
	return masked, strings.NewReplacer(pairs...).Replace
}

func artifactMaskOne(id, s, mark string, pairs []string) (string, []string) {
	if id == "" {
		return s, pairs
	}
	low := artifactLower(s)
	var b strings.Builder
	copied := 0
	for from := 0; ; {
		k := strings.Index(low[from:], id)
		if k < 0 {
			break
		}
		at := from + k
		end := at + len(id)
		left := at == 0 || low[at-1] == '-'
		right := end == len(low) || low[end] == '-' || low[end] == '.'
		if !left || !right {
			from = at + 1
			continue
		}
		hidden := mark + artifactLetters(len(pairs)/2) + mark
		pairs = append(pairs, hidden, s[at:end])
		b.WriteString(s[copied:at] + hidden)
		copied, from = end, end
	}
	return b.String() + s[copied:], pairs
}

// artifactLetters spells a number with the letters a to j, so a placeholder holds no digit and no s.
func artifactLetters(n int) string {
	b := []byte(fmt.Sprint(n))
	for i := range b {
		b[i] += 'a' - '0'
	}
	return string(b)
}
