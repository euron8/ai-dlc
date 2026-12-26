package checks

import "strings"

// The tables, by the word that names each.
const (
	tablesPlaceholders = "4"
	tablesArtifacts    = "7"
	tablesReads        = "7-reads"
	tablesDeployment   = "8"
	tablesSchema       = "10"
	tablesMapHalf      = "19m"
)

// tablesAsk is what the caller asked, "" for a flag not given.
type tablesAsk struct {
	Table                              string
	Plan, Root, Sha, Base, Story       string
	Sprint, LeadRoot, Review, SprintNo string
}

// tablesParse reads the arguments. usage is true when they are not of the verb's form; refused is why they are
// of the form and still cannot be asked. A flag given twice is not of the form: a second story file would leave
// the first unread.
func tablesParse(args []string) (a tablesAsk, usage bool, refused string) {
	if len(args) == 0 {
		return a, true, ""
	}
	a.Table = args[0]
	switch a.Table {
	case tablesPlaceholders, tablesArtifacts, tablesReads, tablesDeployment, tablesSchema, tablesMapHalf:
	default:
		return a, true, ""
	}
	to := map[string]*string{
		"--plan": &a.Plan, "--root": &a.Root, "--sha": &a.Sha, "--base": &a.Base, "--story-file": &a.Story,
		"--sprint": &a.Sprint, "--lead-root": &a.LeadRoot, "--review": &a.Review,
	}
	for rest := args[1:]; len(rest) > 0; rest = rest[2:] {
		v := to[rest[0]]
		if v == nil || len(rest) < 2 {
			return a, true, ""
		}
		*v = rest[1]
		delete(to, rest[0])
	}
	switch a.Table {
	case tablesMapHalf:
		if a.Plan != "" {
			return a, false, "table 19m takes --review alone; a --plan carries no review"
		}
		if a.Review == "" {
			return a, false, "table 19m needs --review <file|none|multi-index>"
		}
	case tablesArtifacts:
		a.SprintNo = a.Sprint
		if a.SprintNo != "" && (a.SprintNo[0] == 's' || a.SprintNo[0] == 'S') {
			a.SprintNo = a.SprintNo[1:]
		}
		if a.SprintNo == "" || strings.Trim(a.SprintNo, "0123456789") != "" {
			return a, false, "table 7 needs --sprint <N> (digits, or sN); got '" + a.Sprint + "'"
		}
		if a.LeadRoot == "" {
			return a, false, "table 7 needs --lead-root <dir> (the lead checkout)"
		}
	}
	return a, false, ""
}

// tablesStoryPath says whether a story file is named by its one path from the top of the repository.
func tablesStoryPath(p string) bool {
	for i := 0; i < len(p); i++ {
		if p[i] < ' ' || p[i] == 0x7f {
			return false
		}
	}
	for _, part := range strings.Split(p, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// tablesPlainName says whether a path from git holds only printable ASCII, no quote and no backslash: git prints any
// other name in quotes.
func tablesPlainName(p string) bool {
	for i := 0; i < len(p); i++ {
		if p[i] < ' ' || p[i] > '~' || p[i] == '"' || p[i] == '\\' {
			return false
		}
	}
	return true
}

// tablesVerdict is a table's answer before it is printed.
type tablesVerdict struct {
	Word     string // PASS, FAIL or SKIP
	Examined int
	Reason   string // with SKIP
	Evidence string // with FAIL: path:line, "" for the story's first line
	Message  string
}

// tablesNames splits what git prints with -z.
func tablesNames(out []byte) []string {
	if len(out) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
}

// tablesLines splits text on the newline. A last line with no newline is a line, and a line ends at its first
// NUL.
func tablesLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	for i, l := range lines {
		lines[i], _, _ = strings.Cut(l, "\x00")
	}
	return lines
}

// tablesWide is carriedLower, and also takes the two letters outside ASCII whose small letter is an ASCII one:
// the capital I with a dot and the Kelvin sign. It is for a pattern whose match refuses or widens what is looked
// at; a pattern whose match acquits is asked of carriedLower.
func tablesWide(s string) string {
	return tablesWideLetters.Replace(carriedLower(s))
}

var tablesWideLetters = strings.NewReplacer("\u0130", "i", "\u212a", "k")
