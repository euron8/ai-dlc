package base

import (
	_ "embed"
	"strings"
)

//go:embed shipped_test_names.txt
var shippedTestNames string

// ShippedTestNames returns the name of every test directory AI/DLC ever installed into a project. The data
// file says how the list was derived. A directory of such a name is a leftover, not a test of the project's.
func ShippedTestNames() []string {
	var out []string
	for _, line := range strings.Split(shippedTestNames, "\n") {
		if line != "" && line[0] != '#' {
			out = append(out, line)
		}
	}
	return out
}
