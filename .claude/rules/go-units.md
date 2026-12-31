---
paths:
  - "core/scripts/go/**"
---

<!-- no-stub: work on a Go unit begins by reading a file under core/scripts/go/, which loads this file;
     after a compaction the tests named below still fail the push. -->

# Go units

Read `docs/go-unit-standards.md` whole before writing, changing or reviewing anything under `core/scripts/go/`.

These rules fail a test. The push hook runs `go vet` on the module and the tests of every package that has no recorded
pass for the same inputs.

- **Exits are 0, 1 and 2.** `checked` in `internal/base/registry.go` turns any other exit of a verb into 2;
  `TestRunnerExits` holds it for an exit above 2.
- **A path is resolved by the system, never cleaned as text.** In a unit's non-test files, no `filepath.Abs`,
  `filepath.Rel`, `filepath.Clean` or `path.Clean`: call `base.PhysicalPath`, `base.PhysicalFile` or
  `base.PhysicalNew`, or give `World.FS` the path as the caller wrote it. `TestNoUnitCleansAPath` holds those four
  calls; the `Clean` calls it allows are listed with their counts in `cleanSurvivors`. It does not see a path
  cleaned by `Join` or `Dir`.
- **Letters and separators are matched by package base's helpers.** In a non-test file under `internal/` or `cmd/`,
  outside package base: no `EqualFold`, `ToLower`, `ToUpper`, `ToTitle`, `Title`, `Fields` or `TrimSpace` of
  `strings` or `bytes`, no `unicode.Is*`, `unicode.To*` or `unicode.SimpleFold`, no dot import of those, and no
  string holding a pattern flag group that names `i`. `TestNoUnitMatchesWide` holds it; the calls it allows are
  listed by file with their counts in `wideSurvivors`, and a count that moves fails. It does not see a set of bytes
  written by hand in a `Trim` or `Index` call, `\s`, `\w`, `\d`, `\b` or a named set inside a pattern, a function
  handed to `strings.Map`, `FieldsFunc` or `TrimFunc`, a count of characters where the shell counts bytes, a wide
  call not named here (`FieldsSeq`, `unicode.In`), or a flag group joined from pieces. Section 2 of the standards
  says which helper goes where.
- **Only the World touches anything outside the process.** `TestOnlyWorldTouchesOutside` fails on an import of `os`,
  `os/exec`, `os/signal`, `io/ioutil`, `net` or `syscall`, on `time.Now`, `Sleep`, `After` and `Since`, and on
  `filepath.Walk`, `WalkDir`, `Glob`, `Abs` and `EvalSymlinks`, in every non-test file but `world_os.go`,
  `world_names_darwin.go` and the test kit. The rule covers every other way out of the process too.
- **A World is one test's own.** `TestNoTestSharesAWorld` fails on a package variable of a test file that holds a `World` or its
  `Control`: by its type, by a type of the same package, by a call of a function of the same package that returns one, or by a
  function handed to a call, as to `sync.OnceValue`. It does not see what a method returns, a type or a function of another package that holds or
  returns one, an interface or a `sync.Map` that is filled later, a function that closes over one, or package base under another name.
- **A test has git make a repository by `basetest.MadeByGit` alone** (`docs/go-unit-standards.md` 5.10). `basetest.World` refuses `init`, `clone`,
  `worktree add` and `submodule add` started anywhere but below a function in `programMakers` of basetest, the functions of the
  program that make one; `TestNoStartPassesTheWorldBy` counts by file, in `startsPastTheWorld`, the starts that pass no World.
  What still offends stands in the package's `testdata/makes_repositories.txt`: a line for each top-level test, and `kit <function>`
  for a function that starts git in the first test that asks. `AI_DLC_LIST_REPOSITORY_MAKERS=<file>` writes every offender down and refuses none:
  make a list from that, never by hand, and only shorten it. It does not see git inside a shell's text, a branch that did not run, a listed test
  that has stopped offending, a new test that calls a helper counted in `startsPastTheWorld` that does not call `basetest.MakeRefusal`, `submodule update`, which clones, or what a `Prepare` makes: one that
  a single test takes is right for a shape only (a clone, a linked worktree, a second repository), and any other state of one test is degree 4.
  `TestTheProgramsMakers` holds `programMakers` to the source.
- **A test that changes a repository with git says why** (`docs/go-unit-standards.md` 5.10, degree 4). In the packages of `wordsHeldIn`
  (`internal/basetest/write_check.go`) `basetest.World` refuses a git command that a test starts and that `readsOnly` does not know, unless the World came
  from `WorldToChange` or `CopyToChange`, or a word was said for it by `EmptyAtToChange`, `EmptyBareAtToChange` or `MadeByGit`. What the program under test
  writes needs no word. `AI_DLC_LIST_REPOSITORY_MAKERS=<file>` writes down, as lines `writes` and `unused`, every write with no word and every World that took a word and in which it saw no write of the
  test's. Not seen: git inside a shell's text, a start that passes no World, one over a World whose `Run` the test replaced, a file written into `.git`, a
  write in a test's function that the program calls (its word can be right though it is listed `unused`), one handed to a function that `passOn` does not name,
  or a second repository under a World whose word was said for another.
- **A decision function takes no World.** A `_decide.go` file writes neither the type name `World` nor `FS`, bare or
  qualified by package base (`TestDecideTakesNoWorld`). It does not see a World whose type the file does not write
  (a field of another type, a function's result, an alias declared in another file), or a type name written inside
  the expression to the left of a dot, as in `v.(base.World).FS`.
- **A pattern of the hook program's packages is compiled at its first use.** Their non-test files import
  `regexp "ai-dlc/internal/base/lazyre"`, never the standard `regexp` (`TestNoStandardPattern`).
- **A `Replaced` row that names a verb names one a package registers** (`TestReplacedRowsNameVerbs`), and every
  package directly under `internal/` but `base`, `basetest` and `jointest` is linked into that test with a blank
  import (`TestEveryPackageIsLinked`).
