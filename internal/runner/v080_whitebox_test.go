package runner

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestBatchPatchFilesAtomicRenameFailureRollsBackCleanly(t *testing.T) {
	dir := t.TempDir()
	f1 := filepath.Join(dir, "one.txt")
	f2 := filepath.Join(dir, "two.txt")
	f3 := filepath.Join(dir, "three.txt")

	orig1 := "alpha = 1\n"
	orig2 := "beta = 2\n"
	orig3 := "gamma = 3\n"
	if err := os.WriteFile(f1, []byte(orig1), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte(orig2), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f3, []byte(orig3), 0o644); err != nil {
		t.Fatal(err)
	}

	origRename := renameFile
	t.Cleanup(func() { renameFile = origRename })

	calls := 0
	renameFile = func(oldpath, newpath string) error {
		calls++
		if calls == 2 {
			return errors.New("simulated rename EIO on file 2")
		}
		return origRename(oldpath, newpath)
	}

	res, err := BatchPatchFilesAtomic([]BatchPatchFileRequest{
		{Path: f1, Edits: []FSEditChunk{{OldText: "alpha = 1", NewText: "alpha = 10"}}},
		{Path: f2, Edits: []FSEditChunk{{OldText: "beta = 2", NewText: "beta = 20"}}},
		{Path: f3, Edits: []FSEditChunk{{OldText: "gamma = 3", NewText: "gamma = 30"}}},
	})
	if err == nil {
		t.Fatalf("expected rename failure error")
	}
	if !res.PartialFailure || len(res.Files) != 3 {
		t.Fatalf("expected PartialFailure with 3 file statuses, got %+v", res)
	}
	if res.Files[0].Status != "rolled_back" || res.Files[1].Status != "failed" || res.Files[2].Status != "untouched" {
		t.Fatalf("unexpected rollback statuses: %+v", res.Files)
	}

	got1, _ := os.ReadFile(f1)
	got2, _ := os.ReadFile(f2)
	got3, _ := os.ReadFile(f3)
	if string(got1) != orig1 || string(got2) != orig2 || string(got3) != orig3 {
		t.Fatalf("expected all files restored/untouched: f1=%q f2=%q f3=%q", got1, got2, got3)
	}
	info1, err := os.Stat(f1)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info1.Mode().Perm(); perm != 0o640 {
		t.Fatalf("expected rolled-back file mode 0640 preserved, got %o", perm)
	}
}
