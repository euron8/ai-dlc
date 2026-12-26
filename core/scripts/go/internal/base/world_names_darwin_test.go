package base

import (
	"os"
	"syscall"
	"testing"
)

// The shortcut answers only for an entry's own name, and only where reading the directory would.
func TestStoredAs(t *testing.T) {
	root, _ := namesTree(t)
	os.MkdirAll(root+"/Kestrel/Marlow.Dir", 0o755)
	os.WriteFile(root+"/Kestrel/Finch.Txt", []byte("x"), 0o644)
	os.Symlink("Finch.Txt", root+"/Kestrel/Way.In")
	os.Symlink("nowhere", root+"/Kestrel/Way.Lost")
	dir := root + "/Kestrel"
	var vol syscall.Statfs_t
	if err := syscall.Statfs(dir, &vol); err != nil {
		t.Fatal(err)
	}
	if !volumeIs(vol.Fstypename[:], "apfs") {
		t.Skip("this volume is not asked for a name: every directory is read, and the rows below have no subject")
	}
	// The first question about a file is by another name of it: the answer is still the entry's own.
	os.WriteFile(dir+"/Plover.Txt", nil, 0o644)
	if other := otherName(t, dir, "Plover.Txt"); other != "" && storedAs(dir, other) {
		t.Errorf("first asked for as %s: %v, want false", other, true)
	}
	if !storedAs(dir, "Finch.Txt") {
		t.Fatal("the entry's own name is not answered for, so every directory is read")
	}
	row := func(what, dir, name string, want bool) {
		t.Helper()
		if got := storedAs(dir, name); got != want {
			t.Errorf("%s: %v, want %v", what, got, want)
		}
	}
	row("a directory", dir, "Marlow.Dir", true)
	row("a link", dir, "Way.In", true)
	row("a link that leads nowhere", dir, "Way.Lost", true)
	row("a name that is not there", dir, "Wren.Txt", false)
	row("a directory that is not there", root+"/Gone", "Finch.Txt", false)
	row("a file as the directory", dir+"/Finch.Txt", "x", false)
	for _, n := range []string{"Finch.Txt", "Marlow.Dir", "Way.In"} {
		if other := otherName(t, dir, n); other != "" {
			row("another name of "+n, dir, other, false)
		}
	}
	// Renamed to another name of the same file: the new name is the entry's at once, the old one no longer.
	if other := otherName(t, dir, "Finch.Txt"); other != "" {
		if err := os.Rename(dir+"/Finch.Txt", dir+"/"+other); err != nil {
			t.Fatal(err)
		}
		row("the new name after a rename", dir, other, true)
		row("the old name after a rename", dir, "Finch.Txt", false)
		os.Rename(dir+"/"+other, dir+"/Finch.Txt")
		row("the first name again", dir, "Finch.Txt", true)
	}
	// Letters that can be written two ways: only the bytes the directory holds are the name.
	os.WriteFile(dir+"/caf\u00e9", nil, 0o644)
	row("the bytes as stored", dir, "caf\u00e9", true)
	row("the same letters in other bytes", dir, "cafe\u0301", false)
	// A file with two names: the directory is read.
	os.Link(dir+"/Finch.Txt", dir+"/Dunlin.Txt")
	row("a file with two names, one", dir, "Finch.Txt", false)
	row("a file with two names, the other", dir, "Dunlin.Txt", false)
	// One of two names removed, the other renamed near it: the removed name is no entry's.
	os.WriteFile(dir+"/Osprey.One", nil, 0o644)
	os.Link(dir+"/Osprey.One", dir+"/Osprey.Two")
	if other := otherName(t, dir, "Osprey.One"); other != "" {
		os.Lstat(dir + "/Osprey.One")
		if os.Remove(dir+"/Osprey.One") != nil || os.Rename(dir+"/Osprey.Two", dir+"/"+other) != nil {
			t.Fatal("the names could not be moved")
		}
		row("a removed name of a file since renamed", dir, "Osprey.One", false)
	}
	// Another volume, mounted in the directory or reached from it, and one of another kind.
	row("a volume of another kind", "/dev", "null", false)
	if a, err := os.Stat("/"); err == nil {
		if b, err := os.Stat("/dev"); err == nil && !os.SameFile(a, b) {
			row("a mounted volume", "/", "dev", false)
		}
	}
	if os.Getuid() != 0 {
		t.Cleanup(func() { os.Chmod(dir, 0o755) })
		for _, mode := range []os.FileMode{0o111, 0} {
			os.Chmod(dir, mode)
			row("a directory that may not be listed", dir, "Marlow.Dir", false)
		}
	}
}
