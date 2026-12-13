package runner_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/local/gemini-dev-gateway/internal/runner"
)

func TestReadFileRangeLargeFileAndOptions(t *testing.T) {
	dir := t.TempDir()
	largePath := filepath.Join(dir, "large.log")

	// Generate a >1.2 MB file (exceeds full ReadFile 1 MB cap, fits 10 MB ranged cap).
	var sb strings.Builder
	const totalLines = 20000
	linePad := strings.Repeat("x", 60)
	for i := 1; i <= totalLines; i++ {
		fmt.Fprintf(&sb, "line-%05d-%s\n", i, linePad)
	}
	if err := os.WriteFile(largePath, []byte(sb.String()), 0o644); err != nil {
		t.Fatalf("write large file: %v", err)
	}

	// Full ReadFile should fail with helpful range hint.
	if _, err := runner.ReadFile(largePath); err == nil {
		t.Fatalf("expected ReadFile to reject >1 MB file")
	}

	// Ranged read with line numbers should succeed.
	res, err := runner.ReadFileRange(largePath, runner.ReadOptions{
		StartLine:   100,
		EndLine:     102,
		LineNumbers: true,
	})
	if err != nil {
		t.Fatalf("ReadFileRange: %v", err)
	}
	if res.TotalLines != totalLines || res.StartLine != 100 || res.EndLine != 102 || res.Truncated {
		t.Fatalf("unexpected range metadata: %+v", res)
	}
	if !strings.Contains(res.Content, "100: line-00100-") || !strings.Contains(res.Content, "102: line-00102-") {
		t.Fatalf("unexpected range content:\n%s", res.Content)
	}

	// Out-of-range start_line returns empty content + total_lines without error.
	resEmpty, err := runner.ReadFileRange(largePath, runner.ReadOptions{StartLine: 99999})
	if err != nil {
		t.Fatalf("ReadFileRange out-of-range: %v", err)
	}
	if resEmpty.Content != "" || resEmpty.TotalLines != totalLines {
		t.Fatalf("expected empty content with total_lines=%d, got %+v", totalLines, resEmpty)
	}

	// end_line < start_line and negative line numbers return error.
	if _, err := runner.ReadFileRange(largePath, runner.ReadOptions{StartLine: 50, EndLine: 10}); err == nil {
		t.Fatalf("expected error when end_line < start_line")
	}
	if _, err := runner.ReadFileRange(largePath, runner.ReadOptions{StartLine: -1, EndLine: 10}); err == nil {
		t.Fatalf("expected error when start_line < 0")
	}
	if _, err := runner.ReadFileRange(largePath, runner.ReadOptions{StartLine: 1, EndLine: -5}); err == nil {
		t.Fatalf("expected error when end_line < 0")
	}

	// Range exceeding 256 KB sets Truncated=true and caps output.
	resTrunc, err := runner.ReadFileRange(largePath, runner.ReadOptions{StartLine: 1, EndLine: totalLines})
	if err != nil {
		t.Fatalf("ReadFileRange truncated: %v", err)
	}
	if !resTrunc.Truncated || resTrunc.EndLine >= totalLines || resTrunc.Bytes > 256*1024 {
		t.Fatalf("expected truncated output <= 256 KB, got truncated=%v end=%d bytes=%d", resTrunc.Truncated, resTrunc.EndLine, resTrunc.Bytes)
	}
}

func TestMultiPatchFileAtomicAllOrNothing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.go")
	orig := "package main\n\nconst a = 1\nconst b = 2\nconst c = 3\n"
	if err := os.WriteFile(path, []byte(orig), 0o644); err != nil {
		t.Fatalf("write sample: %v", err)
	}

	// 1. Atomic rollback: first edit matches, second edit missing -> file untouched.
	_, err := runner.MultiPatchFileAtomic(path, []runner.FSEditChunk{
		{OldText: "const a = 1", NewText: "const a = 10"},
		{OldText: "const missing = 99", NewText: "const missing = 100"},
	})
	if err == nil {
		t.Fatalf("expected error when second edit does not match")
	}
	afterFail, _ := os.ReadFile(path)
	if string(afterFail) != orig {
		t.Fatalf("expected file untouched after failed multi_patch, got:\n%s", string(afterFail))
	}

	// 2. Successful 3-chunk atomic multi_patch.
	res, err := runner.MultiPatchFileAtomic(path, []runner.FSEditChunk{
		{OldText: "const a = 1", NewText: "const a = 10"},
		{OldText: "const b = 2", NewText: "const b = 20"},
		{OldText: "const c = 3", NewText: "const c = 30"},
	})
	if err != nil {
		t.Fatalf("MultiPatchFileAtomic: %v", err)
	}
	if res.Op != "multi_patch" || res.Applied != 3 {
		t.Fatalf("unexpected multi_patch result: %+v", res)
	}
	afterOK, _ := os.ReadFile(path)
	want := "package main\n\nconst a = 10\nconst b = 20\nconst c = 30\n"
	if string(afterOK) != want {
		t.Fatalf("expected:\n%s\ngot:\n%s", want, string(afterOK))
	}

	// 3. Reject >20 edits.
	tooMany := make([]runner.FSEditChunk, 21)
	for i := range tooMany {
		tooMany[i] = runner.FSEditChunk{OldText: "x", NewText: "y"}
	}
	if _, err := runner.MultiPatchFileAtomic(path, tooMany); err == nil {
		t.Fatalf("expected error when edits exceed max 20")
	}
}
