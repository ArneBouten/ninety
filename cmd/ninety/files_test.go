package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestTidyUndoKeepsLaterEdits(t *testing.T) {
	t.Setenv("NINETY_DATA", t.TempDir())
	dir := t.TempDir()
	f := filepath.Join(dir, "Model.inp")
	orig := "TITLE: x x x x x x x x x x a b c d e f g h i j k l m n o p q r s t u v w x y z a b c d e f g h i j k l m n o p\nVARIABLE: NAMES = y x;\nMODEL: y ON x;\n"
	os.WriteFile(f, []byte(orig), 0o644)
	other := filepath.Join(dir, "model.inp")
	if !caseInsensitiveFS { // on Windows and macOS this is the same file
		os.WriteFile(other, []byte("TITLE: other\n"), 0o644)
	}
	if _, err := process(f, true); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(f, []byte(orig+"! my later edit\n"), 0o644)
	ok, err := restore(f)
	if !ok || err != nil {
		t.Fatalf("restore: %v %v", ok, err)
	}
	b, _ := os.ReadFile(f)
	if string(b) != orig {
		t.Fatalf("not restored: %q", b)
	}
	undone, _ := filepath.Glob(filepath.Join(backupDir(f), "undone", "*"))
	if len(undone) != 1 {
		t.Fatalf("later edit not kept: %v", undone)
	}
	if ok, _ := restore(other); ok && !caseInsensitiveFS {
		t.Fatal("undo of model.inp used Model.inp's backup")
	}
}

func TestWriteThroughSymlink(t *testing.T) {
	dir := t.TempDir()
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need extra rights on Windows")
	}
	real := filepath.Join(dir, "real.inp")
	os.WriteFile(real, []byte("x"), 0o644)
	link := filepath.Join(dir, "link.inp")
	os.Symlink(real, link)
	if err := writeAtomic(link, []byte("y")); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(link); fi.Mode()&os.ModeSymlink == 0 {
		t.Fatal("link replaced by a file")
	}
	if b, _ := os.ReadFile(real); string(b) != "y" {
		t.Fatal("target not written")
	}
}

func TestFriendlyErrors(t *testing.T) {
	t.Setenv("NINETY_DATA", t.TempDir())
	_, err := process(filepath.Join(t.TempDir(), "missing.inp"), true)
	if err == nil || err.Error() != "Ninety can't find missing.inp." {
		t.Fatalf("got %v", err)
	}
}
