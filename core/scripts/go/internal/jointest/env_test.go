package jointest

import (
	"os"
	"strings"
)

// A git hook exports GIT_DIR and its like to what it starts. The join asks git about the tree this module
// sits in, found from its own directory, so those variables are dropped before any test runs.
func init() {
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "GIT_") {
			os.Unsetenv(name)
		}
	}
}
