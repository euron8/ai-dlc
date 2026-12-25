// Package jointest holds the join tests: each place where something else calls the programs, run against
// the built program started as a process. It is always run with -count=1, because what these tests read
// lies outside the module, where Go cannot see a change.
package jointest
