package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFSRejectsSymlinksAndOversizedWrites(t *testing.T) {
	dir := t.TempDir()
	realFile := filepath.Join(dir, "real.txt")
	if err := os.WriteFile(realFile, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	sym := filepath.Join(dir, "link.txt")
	if err := os.Symlink(realFile, sym); err != nil {
		t.Fatal(err)
	}

	if _, err := ReadFile(sym); err == nil {
		t.Fatalf("expected ReadFile to reject symlink")
	}
	if _, err := WriteFileAtomic(sym, "x"); err == nil {
		t.Fatalf("expected WriteFileAtomic to reject symlink")
	}
	if _, err := PatchFileAtomic(sym, "hello", "world"); err == nil {
		t.Fatalf("expected PatchFileAtomic to reject symlink")
	}

	huge := strings.Repeat("x", maxWriteBytes+1)
	if _, err := WriteFileAtomic(filepath.Join(dir, "huge.txt"), huge); err == nil {
		t.Fatalf("expected WriteFileAtomic to reject >5MB payload")
	}
}
