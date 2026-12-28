package update

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// updateHalf matches the tests that package update/half runs in a test binary of its own, so that each half has Go's time limit to
// itself. `go test ./internal/update` alone leaves them out, and does not show that it does when it passes: update whole is both
// packages. The pattern is written here alone; update/half reads it from this line.
const updateHalf = `^Test(Pull|Deliver)`

// TestMain leaves updateHalf out of a run of everything. A run that names its tests, by -run, -skip or -list, gets what it names.
func TestMain(m *testing.M) {
	flag.Parse()
	named := false
	for _, f := range []string{"test.run", "test.skip", "test.list"} {
		named = named || flag.Lookup(f).Value.String() != ""
	}
	if !named {
		out, half := 0, regexp.MustCompile(updateHalf)
		files, err := filepath.Glob("*_test.go")
		for _, f := range files {
			text, e := os.ReadFile(f)
			if e != nil {
				err = e
			}
			for _, m := range regexp.MustCompile(`(?m)^func (Test\w*)\(`).FindAllSubmatch(text, -1) {
				if half.Match(m[1]) {
					out++
				}
			}
		}
		if err == nil {
			_, err = os.Stat("half/half_test.go")
		}
		if err == nil && out == 0 {
			err = fmt.Errorf("no test is matched by %s", updateHalf)
		}
		if err == nil {
			err = flag.Set("test.skip", updateHalf)
		}
		if err != nil {
			fmt.Printf("FAIL: package update leaves a part of its tests to internal/update/half, and cannot: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("package update leaves out %d tests, %s; package internal/update/half runs them\n", out, updateHalf)
	}
	code := m.Run()
	settledGone()
	os.Exit(code)
}
