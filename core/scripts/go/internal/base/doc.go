// Package base is the lowest package of the module: the World through which code touches anything outside
// the program, the verb registry and the runner, the project root and layout, and where things are.
//
// Packages, lowest first; a package imports only packages above it in this list:
// base; record; seal, prov, steer, shard; derive; round; checks; state; gate; hooks; push, update, release, extract.
//
// Two tests in this package hold the module to its shape. TestOnlyWorldTouchesOutside fails when a file
// other than world_os.go and world_names_darwin.go (tests and the test kit aside) reaches the operating
// system directly.
// TestDecideTakesNoWorld fails when a *_decide.go file names the World or the file system type: a decision
// function takes data and returns data.
package base
