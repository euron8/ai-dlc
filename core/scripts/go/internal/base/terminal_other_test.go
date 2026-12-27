//go:build !darwin

package base

// terminalChild is never asked for: no command is given the terminal on this system, and TestTerminal is not built.
func terminalChild(dir string) {}
