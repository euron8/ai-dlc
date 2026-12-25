---
paths:
  - "core/scripts/go/**"
---

<!-- no-stub: work on a Go unit begins by reading a file under core/scripts/go/, which loads this file;
     after a compaction the tests named below still fail the push. -->

# Go units

Read `docs/go-unit-standards.md` whole before writing, changing or reviewing anything under `core/scripts/go/`.

These rules fail a test. The push hook's Go step runs `go vet ./...` and `go test ./...` over the module.

- **Exits are 0, 1 and 2.** `checked` in `internal/base/registry.go` turns any other exit of a verb into 2;
  `TestRunnerExits` holds it for an exit above 2.
- **A path is resolved by the system, never cleaned as text.** In a unit's non-test files, no `filepath.Abs`,
  `filepath.Rel`, `filepath.Clean` or `path.Clean`: call `base.PhysicalPath`, `base.PhysicalFile` or
  `base.PhysicalNew`, or give `World.FS` the path as the caller wrote it. `TestNoUnitCleansAPath` holds those four
  calls; the `Clean` calls it allows are listed with their counts in `cleanSurvivors`. It does not see a path
  cleaned by `Join` or `Dir`.
- **Only the World touches anything outside the process.** `TestOnlyWorldTouchesOutside` fails on an import of `os`,
  `os/exec`, `os/signal`, `io/ioutil`, `net` or `syscall`, on `time.Now`, `Sleep`, `After` and `Since`, and on
  `filepath.Walk`, `WalkDir`, `Glob`, `Abs` and `EvalSymlinks`, in every non-test file but `world_os.go` and the
  test kit. The rule covers every other way out of the process too.
- **A decision function takes no World.** A `_decide.go` file writes neither the type name `World` nor `FS`, bare or
  qualified by package base (`TestDecideTakesNoWorld`). It does not see a World whose type the file does not write
  (a field of another type, a function's result, an alias declared in another file), or a type name written inside
  the expression to the left of a dot, as in `v.(base.World).FS`.
- **A `Replaced` row that names a verb names one a package registers** (`TestReplacedRowsNameVerbs`), and every
  package directly under `internal/` but `base`, `basetest` and `jointest` is linked into that test with a blank
  import (`TestEveryPackageIsLinked`).
