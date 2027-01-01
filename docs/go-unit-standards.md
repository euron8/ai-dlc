# Standards for Go units

Every unit under `core/scripts/go/`, every hand and every reviewer works to this file. The rules a test
enforces are in `.claude/rules/go-units.md`, each beside its test; they bind here too. Every brief for a hand
or a reviewer names both files and tells the hand to Read them whole first.

"The program a unit replaces" is the script or the part of one that the unit's `Replaced` rows name.

## 1. Answers

1. The Go never accepts, finds or equates where the program it replaces refuses. One such case is a BLOCKER.
   Where that program is weaker, the Go takes the stricter answer.
2. A refusal that names something to fix is exit 1. A bad argument, and anything that could not be read,
   resolved, listed or run, is exit 2.
3. An error is never an empty reading. A failed read, listing, path resolution or git call is exit 2.
   "Nothing there" is the answer only when the thing is absent, when a plain file stands where a directory was
   expected, or for a link loop where package base already answers so and a test row says it.
4. A file that is only watched, and never decides the answer, does not cause exit 2 when it cannot be read.
   One line names it, every verdict that would rest on it is withheld, and nothing is ended early, extended or
   overwritten on its account.
5. A check that runs after a tool cannot refuse the tool. It says, every time, that the thing was not checked
   and why.
6. A call into a unit that is not on the base goes through one named seam whose default is the refusing answer:
   exit 2, naming the unit. The default is never "allow", "match", "not a member" or a skipped check.
7. An arm that could not judge is named in the result.

## 2. Letters, separators, bytes

1. Letters and separators are matched by package base's helpers, in `internal/base/text_decide.go`, never by the
   standard library's Unicode-wide ones (the calls that fail are in `.claude/rules/go-units.md`):
   - letter case: `LowerASCII`, `UpperASCII`, `EqualFoldASCII`;
   - a pattern that ignores case: `FoldASCII`, which rewrites the pattern; an error from it is a refusal;
   - one byte's class: `IsBlank`, `IsSpaceC`, `IsUpperC`, `IsLowerC`, `IsAlphaC`, `IsDigitC`, `IsAlnumC`,
     `IsXDigitC`, `IsCntrlC`, `IsPrintC`, `IsGraphC`, `IsPunctC`;
   - trims: `TrimBlank` (the set `Blanks`: space and tab), and `TrimSpaceC`, `TrimLeftSpaceC` and
     `TrimRightSpaceC` (the set `SpacesC`: the six space bytes of the C locale);
   - fields: `FieldsAwk` cuts at runs of space, tab and newline, `FieldsBlank` at runs of space and tab.

   Where base has no helper for a case, the unit writes the byte-level form in its own file and names it at READY.
2. Match what the replaced program matches under both the C locale and UTF-8. Where the two differ, take the
   answer that refuses:
   - `IsSpaceEither`, and `SpaceEitherClass` inside a pattern, take a character that is a space in either locale.
     They go where a match makes the Go refuse, hold or block.
   - `FoldEither` lowers the letters of a word that is read in either locale.
   - `RangeEither` reads a range in a shell pattern's set: a pattern that protects goes by its `some`, one that
     releases by its `all`. `RangeLoose` says whether the range runs between anything but two digits or two letters.
3. Text that is not valid UTF-8, or that holds a NUL, is decided on purpose, with a test row. It is never read
   as if it were ordinary text.

## 3. Paths and files

1. A path compared as text: a compare that accepts on equal judges the path as it was asked for. A compare that
   refuses on equal judges the path both as the directory holds it and as it was asked for, and refuses when either
   is equal. Package base gives both (`internal/base/physical.go`):
   - `PhysicalPath`: the path with no link in it and every existing name as its directory holds it. Kept as given are
     a last name that is missing and a name in a directory outside the project that may not be listed. A name that is
     there in a directory of the project that may not be listed is an error.
   - `PhysicalPathAsked`: that path and, beside it, the same path with every name as it was asked for.
   - `PhysicalPathHeld`: that path and whether every name passed that is no link was asked for by its stored name. A
     name in a directory outside the project that may not be listed does not make it false: its stored name is not
     known. A compare that must not take a path asked for by another name refuses when it is false.
2. Whether two names are one file is asked of the file system, never of the text.
3. No Go unit starts `python3`. A unit starts a shell only on a command it was given, to split it into words or to
   run it. Any other start of a shell is ruled by the lead and stated at READY.
4. An answer that could not be read is never taken for "nothing there" (1.3). `NothingThere` says whether an error of
   the resolver or of the file system means it: a name on the way is not there, or a file stands where a directory
   was asked for. On any other error the caller refuses; a link loop is one, but where 1.3 allows it. The resolver
   gives no error for a last name that is missing: the caller asks the file system.
5. `EraOpen` counts what it cannot read as not there, so it can answer that a review series is not judged, or name
   another opening pass than the true one. A caller whose answer rests on either calls `EraOpenRead`, which returns
   the error, and refuses on it.
6. An answer from git is asked for once and handed on, under these rules. They bind all code of the module.
   - **Lifetime.** It lives inside one call of a verb, or of one row of a hook. It is handed on as an argument, in an
     unexported field of a value the call made, or in a field of the answer a lower package returned. It is never kept in a
     package variable, in a `World`, in a file or from one test to the next. A test may keep git's answers within that one
     test in one of two bounded forms: a fixed list of questions whose answers nothing in the test changes, or git reads
     that any other git command clears.
   - **Key.** It is kept under what it was asked with: the physical directory, the question, and the git variables dropped
     or set.
   - **Content by full id** (the bytes of a blob, the files of a tree, the parents of a commit) holds for the whole call.
     Whether the object is still there is another question, and is asked each time.
   - **Location** (top, git directory, common directory, prefix) holds until something runs that can move or break the
     repository: a command, suite or receipt of the project; a push; a git command that writes a ref, the index or the
     working tree, for each of them can run a hook of the project; `init`, `clone` and every write of `git worktree`; the
     move of a directory. An exit function asks again. Writing an object alone ends nothing.
   - **State** (HEAD, a branch, the index, the status, the configuration, whether the history is shallow) ends at all of
     those and at a write of the configuration. What another process can change is asked again where a decision rests on it:
     under the lock, or directly before the write. A name is resolved once to a full id, and the id is handed on.
   - A failure is never kept: a git that did not start, did not end, or ended with an exit the caller does not read as an
     answer. An empty output is kept only where the question makes it an answer (the prefix at the top, a listing by full
     id).
   - A loop that waits asks again each time, unless a comment there says why the answer cannot change under it.
   - The judgement of the caller's `GIT_DIR` (`base.OwnGitDir`) is made for each directory a command judges or writes. A
     judgement of another directory does not stand for it.
   - Where an answer is asked for again on purpose, a comment at that place names what ended the last one.

## 4. Files and structure

1. A unit's owner edits only the unit's own files, its backlog entry and its CHANGELOG block. A change to
   another unit's file is asked of the lead.
2. Never copy another unit's rule, reader, grammar or constant. Call it, or take it through a seam.
3. Decision code lives in `_decide.go` files, apart from code that reads and writes. A decision function takes
   values and returns values.
4. Each verb a package registers has a row in the package's `replaced_*.go`, saying which form of which script
   it replaces.
5. The commit that is reviewed is clean under `gofmt -l`, `go vet -trimpath ./...` and the tests that `CLAUDE.md`,
   "Build process", builder step 5 names.

## 5. Tests

1. Each choice has a test that holds the refusing case beside its nearest passing neighbour.
2. A new row is red on the code before the change. Each guard is proved once by a mutant run by hand
   (`CLAUDE.md`, "Build process", builder step 4); the commit message gives the count. A mutant skipped under 8.8
   is named there as not run. No mutant battery is committed.
3. The comparison with the replaced program is a matrix, run under C and UTF-8. For every reader and compare in
   the changed files it has these cells: bytes that are not valid UTF-8, a NUL, a non-ASCII space and a
   non-ASCII letter where a separator or a letter is expected, a tab, and a line end inside a value. The same
   run has one control that must pass and one that must refuse. At most four cells start the program at a time.
4. A replaced program that must not be run is read, not run. A change made from such a reading goes only in the
   refusing direction, has a row showing that well-formed input still passes, and is listed at READY as read,
   not run.
5. No test and no hand writes a project marker (`.git`, `.claude`, `core/skills/ai-dlc`) directly under `/tmp`
   or `/private/tmp`, and no mutant redirects a path to a fixed place there.
6. A test's verdict never depends on load (`.claude/rules/operator-rulings.md`, "Zero tests depend on load").
7. Each place that compares a resolved path as text has a test row in which the path is asked for by a name other
   than the stored one. On a disk where a name opens by its stored name alone, the row skips and says so.
8. Build every arm so that it can fail. An arm is one case of a Go test.
   - Make every arm **PRESENCE-shaped**: it requires a specific row or message to APPEAR, so a subject that emits nothing
     fails it by construction. A control asserting exit-0-and-no-findings passes against a subject that does nothing;
     give every control a positive conjunct that a baseline row is THERE.
   - Assert a **positive outcome**, not the absence of the old failure message. A regression that WIDENS a guard to match
     everything often produces the same output as the original. Make the guard match NOTHING.
   - **A DENY arm alone cannot tell a correctly-keyed guard from one that denies unconditionally.** Every denied cell
     needs its ALLOW twin in the SAME run, one property apart.
   - **Two guards that COVER each other read exactly like two guards that do not work.** Give every guard a subject the
     OTHER guards cannot see; ask of each new guard which existing one would still cover its subject.
   - **Keep the seed's author different from the arm's.** A seed and an arm written by the same hand encode one
     understanding twice.
   - **Never seed from what the reader accepts.** Seed from what the real producer emits.
   - **A near-miss must carry every property a feared regression would KEY on.** Read which property of the offender the
     near-miss lacks, and seed a second near-miss that has it.
   - **A test whose tree cannot EXPRESS the defect proves nothing.** Check the seed reaches the branch under test,
     exercise a layout-conditional resolver against every root shape it claims to handle, and give the unit a positive
     control so a harness that died reports as broken rather than as clean.
   - **When a guard flips no verdict, arm it on COST**, on the first observable that guard actually gates. An arm that
     survives deleting its own subject is watching the wrong thing.
   - **Killing a backgrounded subject means reaping its TREE**, by its recorded process group.
   - **Hardening worlds DISPLACE the motivating world; keep it as its own case, asserted as a number.** Every count a
     message prints is hardcodable until a world exists where it differs.
   - **A seeded SET with one member cannot tell "scanned the set" from "scanned its first member".** Seed the
     discriminating member NOT first, and seed a row that is not the subject.
   - **A fact about what the corpus contains TODAY is not a fact about what the mechanism must HANDLE.** Synthesise a
     world the corpus lacks when it is REACHABLE under the mechanism's own contract; a world the subject refuses is the
     contract, not a gap.
   - **Shared logic is a reason to go read the other side's seeds, never a reason to skip them.**
   - **Ask what a wrong output makes someone DO, not what it makes the program say.**
9. One run per distinct state:
   - One subject run per distinct state. Assertions about one state read one run's output.
   - Run a control once, and compare each variant with its output.
   - Build each world once and copy it.
   - Test through the function the verb calls, never a copy of it. One end-to-end run per distinct outcome proves the wiring.
   - A test never skips on a condition true in normal use: a skip reads as a pass, so it fails instead. The skip that
     5.7 names is the exception.
10. For each repository a test uses, it takes the first of these degrees that its needs allow:
    1. **No repository.** The test calls a decision function with values, or a reader of plain files.
    2. **One read-only repository for the package**, made whole behind one `sync.OnceValues` before its first reader and never written.
       It lies outside every test's own directory, its directories cannot be written, each reader opens a new World over it, and the
       package's `TestMain` removes it. A preparation that fails returns an error that every reader reports; it does not end the test
       binary.
    3. **A copy of files prepared once for the process**, written out for the test. Git makes none of it; one refresh of the index is
       allowed for each working tree of the copy. An empty `basetest.World` is one.
    4. **A copy that the test then changes with git.** A copy that needs a linked worktree comes with one, detached or on
       a branch, and the test moves it with `checkout`.
    5. **A repository made with git for this test** (`init`, `clone`, `worktree add`).
    - Down from 1: the subject asks git, or needs a project's root.
    - Down from 2: the test, or a program it runs, writes a file, the index, a ref, the configuration or an object there; or it
      counts what is there; or it sets a hook or breaks the repository.
    - Down from 3: no prepared copy has the state the test begins from, and no other test begins from it; or the test changes the
      repository with git between two runs of the subject. Where two tests begin from one state, that state is prepared.
    - Down from 4: the subject is what git itself does when it makes the repository. A shallow or bare clone, a linked worktree and a
      second empty repository are shapes: they are prepared, and the files that name their place are rewritten in the copy.
    - At every degree the test gives the same verdict alone, in any order and beside any other test. Every reader of a prepared state
      gets a copy, the first one too. A copy holds no path of the place it was made in, but it may name a read-only
      repository of degree 2.
    - The reason stands in the call of the helper. No helper called is degree 1; the helper's name states degrees 2 and 3; at degrees 4
      and 5 the call takes one typed word from a closed list of the needs above, and a sentence only beside the word `other`. A helper
      that many tests call states it once, for all of them. The word is owed from when basetest has the helper that takes it. In a package that
      `wordsHeldIn` of basetest names, a git write of a test over a World for which no word was said fails.
    - This binds every test of the module.
    - The reason is reviewed by the reader of the tip (7.1), never by its author. The reader tries the next higher degree in thought for
      each new or changed reason, and lists each with `agreed` or the higher degree in the verdict. READY carries that list.

## 6. Tests and text that ship

A unit's tests ship with it in the repository. Its text (the commit body, the CHANGELOG block, the backlog entry,
comments, test names and test rows) says plainly what the Go answers. It describes the unit's own answers and
tests, and is no catalogue of what a script still in use lets through.

## 7. Review

1. The first tip adversary reads the changed files whole, not only the diff, and runs its own matrix (5.3).
   It holds each answer from git that is handed on or kept against 3.6: no check can tell whether an answer has ended.
   It holds the degree of each new or changed test repository against 5.10, and lists each in the verdict.
2. A fold gets a reading of that fold, through the final tip. This is never waived.
3. Every hand and every reviewer runs on the session's model.
4. Findings are tiered as `.claude/rules/operator-rulings.md` states ("Tier findings on consequence"). BLOCKERs
   and DEFECTs inside the unit's own files are folded; a finding in another unit's file goes to the lead.

## 8. Hands and the shared box

1. No session, hand or reviewer writes, edits or runs Python, one-line commands included. A `python3` that fails
   goes first on `PATH` for everything a hand designs.
2. Worktrees and scratch live under the session's own scratchpad and are named by absolute path; a writing hand's
   worktree is where the Agent tool's isolation puts it. No `git config` write. No unit work is run in the main
   checkout.
3. A hand's script that runs git or writes a file stops unless its working directory is the hand's own worktree or
   under the session's scratchpad, and stops when a library it loads is missing.
4. A session runs at most three hands at once. Tests run as `core/scripts/go/ai-dlc-release release go-test <package>...`, two
   packages at a time: on the changed packages while building, and as `CLAUDE.md`, "Build process", builder step 5 states
   before READY. The verb neither stops nor waits for a push; a session starts none during the lead's HOLD (`.claude/rules/operator-rulings.md`, "The lead orchestrates the box's load"). A package whose tests passed, and of which no input has changed since, does not run again: the verb says when it passed, and that pass is the result to report. With no package named, every package without such a pass runs. `-all` runs them all; it is for a change that no pass knows of, a new node or gh for example. A run with a flag of go test always runs, and leaves no pass. Leave the tree as it is until it ends. A flag and its value are one word (`-run=TestX`). A `go test` started by
   hand is refused. A test reads files of the repository while `m.Run` runs, never before or after: nothing else is logged. A program that reads one is started through a World, with the file or the repository named in its directory, words or variables; then the package runs every time. One started past the World must read none, for nothing sees it. A `verify:` line of the backlog calls `go test` itself. Package update whole is `./internal/update/...`: `./internal/update`, run alone, leaves out the tests that the packages below it run.
   The tests make their files on a volume in memory that the run makes at its start and removes at its end, after a line that says the highest use it read (what a KILL, a signal while it is attached or a failed detach leaves, `hdiutil info` lists), or, when it cannot be made, on the disk below `/private/tmp`, and the run then says `the tests make their files on the disk` with the reason.
   `internal/basetest/share` holds the table of which package runs which.
   A `go vet`, `go build` or `go test -c` typed by hand takes `-trimpath`, as the hook and the verb give it to theirs: without it the
   shared build cache holds everything twice, and once more for each worktree. After its last package the verb trims that cache, the one `go env GOCACHE` names when its path
   ends in `/go-build`: a complete trim runs at most once an hour for each cache, whatever the HOME of the run, and never beside a push
   gate. It goes through the
   256 directories that hold entries one at a time: from each it removes what was not used for 24 hours, then the oldest until its share
   of 60 GiB, 240 MiB, is left. What can have been used in the last two hours stays. Go notes a use only
   when the last one noted is an hour old, so the 24 hours can be 23. One trim takes 60 seconds at most: it
   stops at the first directory after 60 seconds. A trim stopped at its limit is due again 10 minutes later and goes on from the
   directory it saved; a complete walk and a trim stopped before a push gate keep the hour. The trim's line gives the seconds it took,
   on a complete walk and on a stop alike. The stamp keeps its two fields, and after a trim stopped at its limit its first field is 50
   minutes before that trim's end, so that its hour is over 10 minutes later, not the time that trim began.
   A session and its hands together run one `go test`
   command, mutant or comparison program at a time.

   The verb stops a package in two cases, and it has then failed: when it has written nothing for ten minutes, and when its run
   holds more memory than 8.8 allows. It has no limit on time. `release go-gate` does the same.
5. Nothing outside this repository's checkouts and the session's scratchpad is opened, listed, copied or run. One
   exception: a session that the lead has assigned an analysis run of the pipeline's efficiency may open and list, read
   only, the session transcript directory and the consumer checkout that it names as arguments of the extraction. It
   runs no program and no git command in the consumer's tree, and writes nothing there. What it reads is not copied into
   this repository, a commit, the backlog, the CHANGELOG or a test; a report carries figures, and quotes text only as
   the runbook allows. A build, a hand of a build and a test have no such leave.
6. Name a base as `origin/main` or a sha, never as a local branch called `main`. A builder never pushes, and
   moves its commit only when the lead says so, and never while the lead's push, or a matrix or reader of its own, runs on it.
   After a move the unit's own tests run again.
7. Clock times: `.claude/rules/operator-rulings.md`, "Reaching the operator".
8. Every mutant, generated-input or comparison program that a session, hand or reviewer starts runs under a memory
   stop and a time limit. For a run through `release go-test` or `release go-gate` the verb is the memory stop, and a watch script
   keeps the time limit, which the verb does not have. Any other program runs under a watch script for both: it is started in a
   process group of its own, with the watch outside that group.
   - The verb reads the processes at least a second apart, longer when `ps` or `df` is slow. A package that holds more than 8388608 KiB gets
     TERM, with the recorded groups of its run, and what is left of them gets KILL 2 seconds later. It has then failed, and a line that begins with
     `MEMORY:` says what it held and what was stopped. A reading that fails stops nothing. A package of which every reading failed keeps no pass.
   - The verb's count leaves out the volume in memory, which is held by a process that is no descendant of the run, and a process that left its group and
     lost its parent between two readings.
   - Not signalled is a recorded group whose number may have come to another program, which the line names, and a group made between the reading and the
     TERM, which the test program has those 2 seconds to end. A group that empties and whose number is given out again within one look of package
     base, 50 ms, would be signalled.
   - Once a second a watch script adds up the resident memory (`ps`, `rss`) of the whole group. Above 8388608 KiB, or at
     the time limit, it sends TERM to the group, and KILL 5 seconds later.
   - A command started through package base's `World` is in a process group of its own, except on a terminal it is not lent, where
     it may be in the program's own (`runShared`); so is each command that one starts the same way. At each reading the watch script finds every descendant of the program by parent pid, at any
     depth, and records its group; it drops a recorded group that has no process left. It counts the memory of the
     recorded groups with the program's, and sends each of them the same TERM and KILL.
   - The time limit is 120 seconds for one mutant. For a generated-input or comparison program, and for a run of a
     whole package or of the whole module, the session sets the limit and writes it down before the run. Each is
     stopped at its limit, also while a push runs.
   - A mutant that removes a loop's advance, a bound, a termination test or a size cap runs last and alone, or is
     skipped and named as not run.
   - Each stop of a watch script, memory and time, is proved once on a harmless program before the first real run.
   - This rule goes into every hand's and every reviewer's brief.

## 9. READY

A unit is one commit on its base. The READY message carries the sha, the text of the commit body, the CHANGELOG
block and the backlog entry, the result of builder step 5's test run, the reviewer's verdict on the final tip, a
statement for each hand that it touched nothing outside the tree, and one line for each of sections 1 to 8 saying
that it was checked and naming any exception.

Before READY, run `core/scripts/go/ai-dlc-release check enforcement-map` on the unit's tree until it exits 0.

READY comes after the reader's verdict on the final tip, and the lead stamps at READY. The push hook runs once, in the
lead's push: no builder, hand or reviewer runs it. No push is started on a commit that is known to be replaced.
