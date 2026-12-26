//go:build !darwin

package base

// storedAs is a shortcut this system has none of: every directory is read.
func storedAs(dir, name string) bool { return false }
