package round

import "strings"

// ConvSeriesExcluded says whether a file that shares a series' name prefix is one of the records kept beside
// the passes, a resolution record or a repair record, and so is no pass. name is the file's own name.
func ConvSeriesExcluded(name string) bool {
	return strings.Contains(name, "-resolution-p") || strings.Contains(name, "-repair-")
}
