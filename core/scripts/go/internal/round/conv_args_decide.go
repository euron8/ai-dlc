package round

import "strings"

// convArgs is what the three verbs take.
type convArgs struct {
	Series        string   // the path prefix the pass files share; "" when the files are listed
	Transcript    string   // the session's transcript; "" when none
	TranscriptDir string   // where the other sessions' transcripts are; "" when none
	Files         []string // the pass files listed, as given
}

// convArgsParse reads the arguments. fault is "" or why they cannot be taken: an option this verb does not
// have, an option with no value after it, or an empty file name. An option given twice keeps its last value.
func convArgsParse(args []string) (a convArgs, fault string) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--series" || arg == "--transcript" || arg == "--transcript-dir":
			if i+1 >= len(args) {
				return a, arg + " needs a value"
			}
			i++
			switch arg {
			case "--series":
				a.Series = args[i]
			case "--transcript":
				a.Transcript = args[i]
			default:
				a.TranscriptDir = args[i]
			}
		case strings.HasPrefix(arg, "-"):
			return a, "unknown argument: " + arg
		case arg == "":
			return a, "an empty pass file name"
		default:
			a.Files = append(a.Files, arg)
		}
	}
	return a, ""
}

// convSeriesSplit cuts a series prefix into the directory part, its last slash included ("" for none), and the
// name part the pass files open with.
func convSeriesSplit(prefix string) (dir, name string) {
	i := strings.LastIndexByte(prefix, '/')
	return prefix[:i+1], prefix[i+1:]
}

// convSeriesMember says whether a file name in the series' directory is a pass of the series whose name part
// is given: it opens with the name part, ends `.md`, is not a resolution or repair record, is not a focus
// brief (`-focus.` in the name), and does not open with a dot unless the name part does.
func convSeriesMember(name, part string) bool {
	if !strings.HasPrefix(name, part) || (part == "" && strings.HasPrefix(name, ".")) {
		return false
	}
	if ConvSeriesExcluded(name) || strings.Contains(name, "-focus.") {
		return false
	}
	return strings.HasSuffix(name, ".md")
}

// convNumLess compares two digit strings as numbers of any length.
func convNumLess(a, b string) bool {
	a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}

// convNumAtLeast says whether a digit string is a number at or above n (n below ten).
func convNumAtLeast(a string, n byte) bool {
	a = strings.TrimLeft(a, "0")
	return len(a) > 1 || (len(a) == 1 && a[0] >= '0'+n)
}

// convNumHuge says whether a digit string may not fit 64 bits: it has more than 18 digits.
func convNumHuge(s string) bool { return len(strings.TrimLeft(s, "0")) > 18 }

// convBare is a digit string without its leading zeros; "" for zero, as a pass number is written beside a
// record's name.
func convBare(key string) string { return strings.TrimLeft(key, "0") }

// convOrdered is a series in the order of its pass numbers.
type convOrdered struct {
	Files       []string // the passes that carry a number, lowest first
	Keys        []string // each one's number, as ConvOrderKey gives it
	Unorderable []string // files whose names carry no pass number
	Dupes       []string // numbers two or more files carry, leading zeros dropped, lowest first
}

// convOrder orders the files by the pass number in each name. Two files with one number stand in the order of
// their paths; they are reported in Dupes and no order between them means anything.
func convOrder(files []string) convOrdered {
	var o convOrdered
	type keyed struct{ key, file string }
	var ks []keyed
	for _, f := range files {
		k := ConvOrderKey(f)
		if k == "" {
			o.Unorderable = append(o.Unorderable, f)
			continue
		}
		ks = append(ks, keyed{k, f})
	}
	// An insertion sort: a series is short, and the order must not depend on a library's choice among equals.
	for i := 1; i < len(ks); i++ {
		for j := i; j > 0; j-- {
			a, b := ks[j-1], ks[j]
			if convNumLess(b.key, a.key) || (!convNumLess(a.key, b.key) && b.key+" "+b.file < a.key+" "+a.file) {
				ks[j-1], ks[j] = b, a
				continue
			}
			break
		}
	}
	seen := map[string]int{}
	for _, k := range ks {
		o.Files = append(o.Files, k.file)
		o.Keys = append(o.Keys, k.key)
		seen[k.key]++
	}
	for i, k := range o.Keys {
		if seen[k] > 1 && (i == 0 || o.Keys[i-1] != k) {
			o.Dupes = append(o.Dupes, convBare(k))
		}
	}
	return o
}
