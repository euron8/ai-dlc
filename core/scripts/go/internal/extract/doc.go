// Package extract turns the session transcripts of a project that runs the pipeline into tables of hours and
// dollars per sprint, step and gate. It is a tool of this repository's analysis runs: its one verb refuses
// anywhere else, reads the transcripts and the project, and writes only into the empty directory it is given.
//
// Each file is reduced to small events, a few files at a time (reduce_decide.go). Calls of the pipeline's programs
// become facts (calls_decide.go, and oldnames_decide.go for the programs' old names); facts of every session make one
// timeline of the step in force (timeline_decide.go); each lead's records are then walked on a clock that never
// runs back (clock_decide.go).
//
// The tables: sprints.tsv, steps.tsv (hours in six classes and dollars), roles.tsv (agents), consults.tsv, tools.tsv and
// hooks.tsv. checks.txt says what was compared, what could not be read and, after WRONG, which figures are not to be
// used. The .jsonl files hold the rows behind the tables, with the session, the line in its file and the time.
package extract
