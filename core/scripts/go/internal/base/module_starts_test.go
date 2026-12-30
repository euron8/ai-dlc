package base

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"testing"
)

// startsUnmarked is the starts of a program that pass every World by, by why each is safe. The log of a test names what its own process
// reads, and a World writes down a command that reaches into the tree. A program started past the World does neither: when it reads a file
// of this repository, a change of that file does not make the package run again. So every such start is counted here, in test files and in
// others. The count makes whoever adds one answer the question that the test puts; it cannot check the answer. A copy of the test program
// that stands in the tree is written down when it starts. One that stands elsewhere and opens a file of the repository by its absolute path
// is seen by nothing but this list.
var startsUnmarked = []struct {
	why string
	at  map[string]int
}{
	{"a copy of the test program, in a temporary directory and given temporary paths", map[string]int{
		"internal/base/base_verbs_test.go":        1,
		"internal/base/exits_test.go":             2,
		"internal/base/group_signals_test.go":     1,
		"internal/base/pattern_list_test.go":      1,
		"internal/base/reader_gone_test.go":       1,
		"internal/base/root_lock_test.go":         1,
		"internal/base/starts_test.go":            1,
		"internal/base/terminal_darwin_test.go":   4,
		"internal/basetest/ending_test.go":        1,
		"internal/basetest/share_ro_test.go":      1,
		"internal/basetest/world_test.go":         2,
		"internal/hooks/write_artpath_test.go":    1,
		"internal/record/checkpoint_lock_test.go": 1,
		"internal/record/gatelog_once_test.go":    1,
		"internal/record/history_test.go":         1,
		"internal/record/prepush_test.go":         1,
		"internal/record/snapshot_update_test.go": 1,
		"internal/record/spawn_ledger_test.go":    1,
		"internal/record/statefile_test.go":       1,
		"internal/release/gogate_test.go":         1,
		"internal/release/gotest_ending_test.go":  1,
		"internal/release/lead_hook_test.go":      1,
		"internal/release/lead_stop_test.go":      1,
		"internal/seal/world_test.go":             1,
		"internal/update/classify_diff_test.go":   1,
	}},
	{"git in a temporary repository", map[string]int{
		"internal/base/root_lock_test.go":         1,
		"internal/basetest/prepare.go":            1,
		"internal/basetest/repo.go":               1,
		"internal/checks/artpath_test.go":         1,
		"internal/checks/conserve_test.go":        1,
		"internal/hooks/life_postcompact_test.go": 1,
		"internal/hooks/remed_arms_test.go":       1,
		"internal/hooks/write_deriv_test.go":      1,
		"internal/release/backlog_rotate_test.go": 1,
		"internal/release/lead_hook_test.go":      1,
		"internal/release/lead_lab_test.go":       1,
	}},
	{"true, sleep, ps, mkfifo or touch, which read no file of the repository", map[string]int{
		"internal/base/ends_own_test.go":         1,
		"internal/base/root_lock_test.go":        2,
		"internal/base/terminal_darwin_test.go":  6,
		"internal/basetest/ending_test.go":       1,
		"internal/checks/close_retro_test.go":    1,
		"internal/checks/conserve_test.go":       1,
		"internal/derive/world_test.go":          1,
		"internal/release/gotest_cache_test.go":  1,
		"internal/release/gotest_ending_test.go": 1,
	}},
	{"a shell, or a command that the test makes up, on temporary files or on none", map[string]int{
		"internal/base/exits_test.go":           1,
		"internal/base/fs_system_test.go":       1,
		"internal/base/terminal_darwin_test.go": 3,
		"internal/record/merge_lead_test.go":    1,
		"internal/release/lead_lab_test.go":     1,
		"internal/release/main_test.go":         1,
		"internal/update/apply_open_test.go":    1,
	}},
	{"the push hook's copy in a temporary repository, with stand-ins for what it starts; the test reads the hook itself", map[string]int{
		"internal/release/lead_hook_test.go": 3,
	}},
	{"bash -n on a file that the test opens itself", map[string]int{
		"internal/hooks/frame_files_test.go": 1,
	}},
	{"the inner go test of a share: its sources are in the key, and its own log is read", map[string]int{
		"internal/basetest/share/share.go": 1,
	}},
	{"the World itself: its commands are written down, and its watchers, its start gate and ps read no file of the repository", map[string]int{
		"internal/base/world_os.go": 6,
	}},
	{"package jointest, which keeps no pass", map[string]int{
		"internal/jointest/frame_join_test.go":    2,
		"internal/jointest/install_world_test.go": 2,
		"internal/jointest/launch_test.go":        4,
		"internal/jointest/prose_rules_test.go":   1,
		"internal/jointest/pull_join_test.go":     1,
		"internal/jointest/push_hook_test.go":     6,
		"internal/jointest/shcmd_join_test.go":    1,
		"internal/jointest/verbjoin_test.go":      3,
	}},
}

// unmarkedStarts is where a file starts a program, or takes the function that does, with no World. An import of such a package without its
// name counts too, for its calls cannot be told then.
func unmarkedStarts(f *ast.File) (at []token.Pos) {
	starts := map[string]map[string]bool{
		"os/exec": {"Command": true, "CommandContext": true},
		"os":      {"StartProcess": true},
		"syscall": {"Exec": true, "ForkExec": true, "StartProcess": true},
	}
	local := map[string]string{} // the name a file uses for a package -> its path
	for _, imp := range f.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		if starts[p] == nil {
			continue
		}
		switch name := filepath.Base(p); {
		case imp.Name == nil:
			local[name] = p
		case imp.Name.Name == ".":
			at = append(at, imp.Pos())
		default:
			local[imp.Name.Name] = p
		}
	}
	of := func(e ast.Expr) (pkg, name string, pos token.Pos) {
		if sel, ok := e.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok {
				return local[id.Name], sel.Sel.Name, sel.Pos()
			}
		}
		return "", "", 0
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CompositeLit: // exec.Cmd{...}
			if pkg, name, pos := of(n.Type); pkg == "os/exec" && name == "Cmd" {
				at = append(at, pos)
			}
		case *ast.CallExpr: // new(exec.Cmd)
			if id, ok := n.Fun.(*ast.Ident); ok && id.Name == "new" && len(n.Args) == 1 {
				if pkg, name, pos := of(n.Args[0]); pkg == "os/exec" && name == "Cmd" {
					at = append(at, pos)
				}
			}
		case *ast.SelectorExpr:
			if pkg, name, pos := of(n); starts[pkg][name] {
				at = append(at, pos)
			}
		}
		return true
	})
	return at
}

func TestStartsPastTheWorldAreAnswered(t *testing.T) {
	t.Parallel()
	for src, want := range map[string]int{
		`import "os/exec"; var _ = exec.Command("a")`:                   1,
		`import "os/exec"; var _ = exec.CommandContext(nil, "a")`:       1,
		`import "os/exec"; var f = exec.Command`:                        1,
		`import x "os/exec"; var _ = x.Command("a")`:                    1,
		`import . "os/exec"; var _ = Command("a")`:                      1,
		`import "os/exec"; var _ = exec.Cmd{Path: "/a"}`:                1,
		`import "os/exec"; var _ = &exec.Cmd{Path: "/a"}`:               1,
		`import "os/exec"; var _ = new(exec.Cmd)`:                       1,
		`import "os/exec"; var _ []*exec.Cmd; var _ = exec.ErrNotFound`: 0,
		`import "os"; var _, _ = os.StartProcess("a", nil, nil)`:        1,
		`import "os"; var _ = os.Getpid()`:                              0,
		`import "syscall"; var _ = syscall.Exec("a", nil, nil)`:         1,
		`import "syscall"; var _, _ = syscall.ForkExec("a", nil, nil)`:  1,
		`import "syscall"; var _ = syscall.Kill(1, 0)`:                  0,
		`import exec "a/other"; var _ = exec.Command("a")`:              0,
		`var exec T; var _ = exec.Command("a")`:                         0,
	} {
		f, err := parser.ParseFile(token.NewFileSet(), "x.go", "package x; "+src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(unmarkedStarts(f)); got != want {
			t.Errorf("%s: %d starts, want %d", src, got, want)
		}
	}
	want := map[string]int{}
	for _, group := range startsUnmarked {
		for file, n := range group.at {
			want[file] += n
		}
	}
	root, fset := moduleRoot(t), token.NewFileSet()
	for _, rel := range goFiles(t, root, func(string) bool { return true }) {
		f, err := parser.ParseFile(fset, filepath.Join(root, rel), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		if at := unmarkedStarts(f); len(at) != want[rel] {
			t.Errorf("%s starts %d programs past the World, and startsUnmarked has %d. Does the started program read a file of this repository that the test does not open "+
				"itself? Then start it through a World, or the package must not keep a pass (goPassAlways in internal/release). If not, count it under its reason.", rel, len(at), want[rel])
			for _, pos := range at {
				t.Log(fset.Position(pos))
			}
		}
		delete(want, rel)
	}
	for file := range want {
		t.Errorf("startsUnmarked names %s, which is not there", file)
	}
}
