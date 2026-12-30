package base

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// startsPastTheWorld is the starts in a test file that no World sees and that may be git: how many each file has. A World refuses a
// test that has git make a repository (internal/basetest/repo_check.go), and these pass it by. A number goes up only for a start that is not git's, in a test
// that cannot have a World.
var startsPastTheWorld = map[string]int{
	"internal/base/exits_test.go":                  4,
	"internal/base/fs_system_test.go":              4,
	"internal/base/git_own_world_test.go":          1,
	"internal/base/group_signals_test.go":          2,
	"internal/base/idle_test.go":                   7,
	"internal/base/out_times_test.go":              1,
	"internal/base/output_end_test.go":             8,
	"internal/base/output_file_test.go":            7,
	"internal/base/reader_gone_test.go":            1,
	"internal/base/root_lock_test.go":              2,
	"internal/base/shown_errors_test.go":           2,
	"internal/base/starts_test.go":                 2,
	"internal/base/terminal_darwin_test.go":        2,
	"internal/basetest/ending_test.go":             1,
	"internal/checks/artpath_test.go":              1,
	"internal/checks/c5_shown_test.go":             1,
	"internal/checks/carried_verb_test.go":         1,
	"internal/checks/conserve_test.go":             1,
	"internal/checks/esc_refusal_test.go":          1,
	"internal/checks/esc_verb_test.go":             1,
	"internal/checks/git_away_test.go":             2,
	"internal/checks/held_verb_test.go":            2,
	"internal/checks/mutate_test.go":               1,
	"internal/checks/scope_test.go":                2,
	"internal/checks/spec_names_rows_test.go":      2,
	"internal/hooks/life_postcompact_test.go":      1,
	"internal/hooks/remed_arms_test.go":            1,
	"internal/hooks/shcmd_advisor_test.go":         1,
	"internal/hooks/write_artpath_test.go":         2,
	"internal/hooks/write_deriv_test.go":           2,
	"internal/jointest/frame_join_test.go":         1,
	"internal/jointest/install_steps_test.go":      1,
	"internal/jointest/install_world_test.go":      1,
	"internal/jointest/launch_test.go":             3,
	"internal/jointest/life_join_test.go":          1,
	"internal/jointest/pull_join_test.go":          1,
	"internal/jointest/push_hook_test.go":          2,
	"internal/jointest/shcmd_join_test.go":         1,
	"internal/jointest/verbjoin_test.go":           3,
	"internal/push/main_test.go":                   2,
	"internal/record/checkpoint_lock_test.go":      1,
	"internal/record/dec_verbs_test.go":            1,
	"internal/record/prepush_test.go":              1,
	"internal/record/resolver_unresolved_test.go":  1,
	"internal/record/snapshot_update_test.go":      1,
	"internal/record/sprint_fold_test.go":          1,
	"internal/release/backlog_rotate_test.go":      1,
	"internal/release/lead_hook_test.go":           5,
	"internal/release/lead_lab_test.go":            1,
	"internal/release/repo_rulebook_test.go":       2,
	"internal/round/conv_joined_repo_test.go":      1,
	"internal/round/wait_mark_real_test.go":        1,
	"internal/shard/part_dir_unresolved_test.go":   2,
	"internal/shard/part_doc_test.go":              1,
	"internal/shard/part_ro_test.go":               1,
	"internal/state/look_moved_test.go":            2,
	"internal/state/session_admit_test.go":         1,
	"internal/state/session_blocked_test.go":       1,
	"internal/state/story_integrate_test.go":       1,
	"internal/state/story_transition_test.go":      1,
	"internal/state/sync_paths_test.go":            1,
	"internal/update/classify_diff_signal_test.go": 2,
	"internal/update/classify_diff_test.go":        1,
	"internal/update/classify_temp_test.go":        1,
	"internal/update/proj_own_test.go":             2,
	"internal/update/report_render_test.go":        1,
}

// pastTheWorld is where a file starts a program, or makes a World, that the check in basetest.World does not see. A program named by a word that is
// not git, or by os.Args[0], is none. A shell is none either, whatever its text says.
func pastTheWorld(f *ast.File) (at []token.Pos) {
	in := func(e ast.Expr, pkg string, names ...string) bool {
		if s, ok := e.(*ast.SelectorExpr); ok {
			x, ok := s.X.(*ast.Ident)
			return ok && x.Name == pkg && slices.Contains(names, s.Sel.Name)
		}
		x, ok := e.(*ast.Ident)
		return ok && f.Name.Name == pkg && slices.Contains(names, x.Name)
	}
	other := func(e ast.Expr) bool {
		if l, ok := e.(*ast.BasicLit); ok {
			name, err := strconv.Unquote(l.Value)
			return err == nil && path.Base(name) != "git"
		}
		i, ok := e.(*ast.IndexExpr)
		if !ok {
			return false
		}
		n, ok := i.Index.(*ast.BasicLit)
		return ok && n.Value == "0" && in(i.X, "os", "Args")
	}
	sound := map[ast.Expr]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			sound[n.Fun] = in(n.Fun, "exec", "Command") && len(n.Args) > 0 && other(n.Args[0]) ||
				in(n.Fun, "exec", "CommandContext") && len(n.Args) > 1 && other(n.Args[1])
		case *ast.FuncDecl:
			sound[n.Name] = true
		case *ast.CompositeLit:
			if in(n.Type, "exec", "Cmd") {
				at = append(at, n.Pos())
			}
		case *ast.SelectorExpr:
			if !sound[n] && (in(n, "exec", "Command", "CommandContext") || in(n, "os", "StartProcess") || in(n, "base", "OSRun", "OSRunEnv", "OSRunExits", "RealWorld")) {
				at = append(at, n.Pos())
			}
			sound[n.Sel] = true
		case *ast.Ident:
			if !sound[n] && in(n, "base", "OSRun", "OSRunEnv", "OSRunExits", "RealWorld") {
				at = append(at, n.Pos())
			}
		}
		return true
	})
	return at
}

func TestNoStartPassesTheWorldBy(t *testing.T) {
	for src, want := range map[string]int{
		`package x; func f() { exec.Command("git", "init") }`:                                   1,
		`package x; func f() { exec.Command("/usr/bin/git") }`:                                  1,
		`package x; func f() { exec.CommandContext(c, "git") }`:                                 1,
		`package x; func f() { exec.Command(name) }`:                                            1,
		`package x; func f() { exec.Command(args[0]) }`:                                         1,
		`package x; var run = exec.Command`:                                                     1,
		`package x; var c = &exec.Cmd{Path: "git"}`:                                             1,
		`package x; func f() { os.StartProcess("git", nil, nil) }`:                              1,
		`package x; func f() { w.Run = base.OSRunEnv(d, e); base.RealWorld() }`:                 2,
		`package base; func f() { OSRun(d); RealWorld() }`:                                      2,
		`package base; func OSRun() {}`:                                                         0,
		`package x; func f() { OSRun(d) }`:                                                      0,
		`package x; func f() { exec.Command("sh", "git"); exec.Command(os.Args[0]); w.Run(c) }`: 0,
		`package x; func f() { exec.CommandContext(git, "go") }`:                                0,
	} {
		f, err := parser.ParseFile(token.NewFileSet(), "x_test.go", src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(pastTheWorld(f)); got != want {
			t.Errorf("%s: %d, want %d", src, got, want)
		}
	}
	root, fset, seen := moduleRoot(t), token.NewFileSet(), map[string]bool{}
	for _, rel := range goFiles(t, root, func(rel string) bool { return strings.HasSuffix(rel, "_test.go") }) {
		f, err := parser.ParseFile(fset, filepath.Join(root, rel), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		seen[rel] = true
		if at := pastTheWorld(f); len(at) != startsPastTheWorld[rel] {
			t.Errorf("%q: %d, // in startsPastTheWorld it has %d. A test starts git through its World, and makes a repository by "+
				"basetest.MadeByGit (docs/go-unit-standards.md 5.10); only another program, where there is no World, may raise the number", rel, len(at), startsPastTheWorld[rel])
		}
	}
	for rel := range startsPastTheWorld {
		if !seen[rel] {
			t.Errorf("startsPastTheWorld names %s, which is gone", rel)
		}
	}
}

// makersWrong is what is wrong with a package's list of the tests that still have git make a repository. has is the functions of its test files, as
// the runtime names them.
func makersWrong(text string, has map[string]bool) (wrong []string) {
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		name, kit := strings.CutPrefix(line, "kit ")
		switch {
		case strings.HasPrefix(line, "#"):
		case seen[line]:
			wrong = append(wrong, fmt.Sprintf("%q stands twice", line))
		case !has[name] || !kit && !strings.HasPrefix(name, "Test"):
			wrong = append(wrong, fmt.Sprintf("%q is no function of the package's tests", line))
		}
		seen[line] = true
	}
	return wrong
}

// testFunctions is every function of a test file by the name the runtime gives it.
func testFunctions(files []*ast.File) map[string]bool {
	has := map[string]bool{}
	for _, f := range files {
		for _, d := range f.Decls {
			d, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			name := d.Name.Name
			if d.Recv != nil && len(d.Recv.List) == 1 {
				switch of := d.Recv.List[0].Type.(type) {
				case *ast.StarExpr:
					name = fmt.Sprintf("(*%v).%s", of.X, name)
				case *ast.Ident:
					name = of.Name + "." + name
				}
			}
			has[name] = true
		}
	}
	return has
}

// An entry whose function is gone goes. One whose test makes a repository no more is not told here: a run cannot tell it from a row
// passed over.
func TestTheListsOfRepositoryMakers(t *testing.T) {
	parse := func(name string, src any) *ast.File {
		f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	has := testFunctions([]*ast.File{parse("x_test.go", "package x\nfunc TestA() {}\nfunc bed() {}\nfunc (*img) world() {}\nfunc (v val) m() {}")})
	for text, want := range map[string]int{
		"# why\nTestA\nkit bed\nkit (*img).world\nkit val.m\n": 0,
		"TestB\n": 1, "bed\n": 1, "kit img.world\n": 1, "TestA\nTestA\n": 1, "TestA\n\n": 1, "": 1,
	} {
		if got := makersWrong(text, has); len(got) != want {
			t.Errorf("%q: %q, want %d", text, got, want)
		}
	}
	root := moduleRoot(t)
	lists, err := filepath.Glob(filepath.Join(root, "internal", "*", "testdata", "makes_repositories.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, list := range lists {
		text, err := os.ReadFile(list)
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Dir(filepath.Dir(list))
		tests, _ := filepath.Glob(filepath.Join(dir, "*_test.go"))
		var files []*ast.File
		for _, at := range tests {
			files = append(files, parse(at, nil))
		}
		for _, wrong := range makersWrong(string(text), testFunctions(files)) {
			t.Errorf("%s: %s", list, wrong)
		}
	}
}
