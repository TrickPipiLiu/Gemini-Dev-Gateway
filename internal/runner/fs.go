package runner

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/local/gemini-dev-gateway/internal/security"
)

const (
	maxReadBytes       = 1024 * 1024      // 1 MB for full read
	maxRangeFileBytes  = 10 * 1024 * 1024 // 10 MB max file size for ranged line reads
	maxRangeOutputBytes = 256 * 1024      // 256 KB max inline range output
	maxWriteBytes      = 5 * 1024 * 1024  // 5 MB
	maxMultiPatchEdits = 20
)

type FSEditChunk struct {
	OldText string `json:"old_text" jsonschema:"Unique target text to replace"`
	NewText string `json:"new_text" jsonschema:"Replacement text"`
}

type ReadOptions struct {
	StartLine   int
	EndLine     int
	LineNumbers bool
}

type FSResult struct {
	Op         string `json:"op"`
	Path       string `json:"path"`
	Bytes      int    `json:"bytes"`
	TotalLines int    `json:"total_lines,omitempty"`
	StartLine  int    `json:"start_line,omitempty"`
	EndLine    int    `json:"end_line,omitempty"`
	Truncated  bool   `json:"truncated,omitempty"`
	Applied    int    `json:"applied,omitempty"`
	Content    string `json:"content,omitempty"`
}

// ReadFile reads a workspace file (capped at 1 MB), rejects symlinks (TOCTOU guard),
// and redacts secrets before returning.
func ReadFile(canonPath string) (FSResult, error) {
	info, err := os.Lstat(canonPath)
	if err != nil {
		return FSResult{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return FSResult{}, fmt.Errorf("refusing to read symlink %q directly", canonPath)
	}
	if info.IsDir() {
		return FSResult{}, fmt.Errorf("path %q is a directory", canonPath)
	}
	if info.Size() > maxReadBytes {
		return FSResult{}, fmt.Errorf("file %q exceeds %d bytes read limit (%d bytes); specify start_line/end_line to read a range", canonPath, maxReadBytes, info.Size())
	}
	data, err := os.ReadFile(canonPath)
	if err != nil {
		return FSResult{}, err
	}
	content := security.RedactSecrets(string(data))
	return FSResult{
		Op:      "read",
		Path:    canonPath,
		Bytes:   len(data),
		Content: content,
	}, nil
}

// ReadFileRange streams a workspace file (up to 10 MB), extracts the 1-indexed inclusive
// line range [start_line, end_line], optionally prefixes line numbers, caps output at 256 KB,
// and redacts secrets.
func ReadFileRange(canonPath string, opts ReadOptions) (FSResult, error) {
	if opts.StartLine < 0 || opts.EndLine < 0 {
		return FSResult{}, fmt.Errorf("start_line (%d) and end_line (%d) must be >= 0", opts.StartLine, opts.EndLine)
	}
	if opts.StartLine == 0 && opts.EndLine == 0 && !opts.LineNumbers {
		return ReadFile(canonPath)
	}
	startLine := opts.StartLine
	if startLine <= 0 {
		startLine = 1
	}
	endLine := opts.EndLine
	if endLine > 0 && endLine < startLine {
		return FSResult{}, fmt.Errorf("end_line (%d) must be >= start_line (%d)", endLine, startLine)
	}

	info, err := os.Lstat(canonPath)
	if err != nil {
		return FSResult{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return FSResult{}, fmt.Errorf("refusing to read symlink %q directly", canonPath)
	}
	if info.IsDir() {
		return FSResult{}, fmt.Errorf("path %q is a directory", canonPath)
	}
	if info.Size() > maxRangeFileBytes {
		return FSResult{}, fmt.Errorf("file %q exceeds %d bytes ranged read limit (%d bytes)", canonPath, maxRangeFileBytes, info.Size())
	}

	f, err := os.Open(canonPath)
	if err != nil {
		return FSResult{}, err
	}
	defer f.Close()

	reader := bufio.NewReaderSize(f, 64*1024)
	var out strings.Builder
	totalLines := 0
	actualStart := 0
	actualEnd := 0
	truncated := false

	for {
		line, readErr := reader.ReadString('\n')
		if len(line) > 0 {
			totalLines++
			inRange := totalLines >= startLine && (endLine == 0 || totalLines <= endLine)
			if inRange && !truncated {
				cleanLine := strings.TrimRight(line, "\r\n")
				var formatted string
				if opts.LineNumbers {
					formatted = fmt.Sprintf("%d: %s\n", totalLines, cleanLine)
				} else {
					formatted = line
				}
				if out.Len()+len(formatted) > maxRangeOutputBytes {
					truncated = true
				} else {
					if actualStart == 0 {
						actualStart = totalLines
					}
					actualEnd = totalLines
					out.WriteString(formatted)
				}
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			return FSResult{}, readErr
		}
	}

	content := security.RedactSecrets(out.String())
	return FSResult{
		Op:         "read",
		Path:       canonPath,
		Bytes:      len(content),
		TotalLines: totalLines,
		StartLine:  actualStart,
		EndLine:    actualEnd,
		Truncated:  truncated,
		Content:    content,
	}, nil
}

// WriteFileAtomic writes content atomically using a same-directory temp file + fsync + os.Rename.
func WriteFileAtomic(canonPath, content string) (FSResult, error) {
	if len(content) > maxWriteBytes {
		return FSResult{}, fmt.Errorf("content exceeds %d bytes write limit (%d bytes)", maxWriteBytes, len(content))
	}
	dir := filepath.Dir(canonPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return FSResult{}, fmt.Errorf("create parent dir: %w", err)
	}

	mode := os.FileMode(0o644)
	if info, err := os.Lstat(canonPath); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return FSResult{}, fmt.Errorf("refusing to overwrite symlink %q", canonPath)
		}
		mode = info.Mode().Perm()
	}

	tmp, err := os.CreateTemp(dir, ".gdg-tmp-*")
	if err != nil {
		return FSResult{}, fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		return FSResult{}, fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return FSResult{}, fmt.Errorf("fsync temp file: %w", err)
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return FSResult{}, fmt.Errorf("chmod temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return FSResult{}, fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpPath, canonPath); err != nil {
		return FSResult{}, fmt.Errorf("atomic rename: %w", err)
	}
	cleanup = false

	return FSResult{
		Op:    "write",
		Path:  canonPath,
		Bytes: len(content),
	}, nil
}

// PatchFileAtomic replaces a single unique occurrence of oldText with newText atomically.
func PatchFileAtomic(canonPath, oldText, newText string) (FSResult, error) {
	res, err := MultiPatchFileAtomic(canonPath, []FSEditChunk{{OldText: oldText, NewText: newText}})
	if err != nil {
		return FSResult{}, err
	}
	res.Op = "patch"
	return res, nil
}

// MultiPatchFileAtomic validates and applies an ordered list of unique text replacements
// all-or-nothing in memory before a single atomic disk write.
func MultiPatchFileAtomic(canonPath string, edits []FSEditChunk) (FSResult, error) {
	if len(edits) == 0 {
		return FSResult{}, fmt.Errorf("edits must not be empty")
	}
	if len(edits) > maxMultiPatchEdits {
		return FSResult{}, fmt.Errorf("too many edits (%d > max %d)", len(edits), maxMultiPatchEdits)
	}
	for i, ch := range edits {
		if ch.OldText == "" {
			return FSResult{}, fmt.Errorf("edit[%d]: old_text must not be empty", i)
		}
	}

	info, err := os.Lstat(canonPath)
	if err != nil {
		return FSResult{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return FSResult{}, fmt.Errorf("refusing to patch symlink %q", canonPath)
	}
	if info.IsDir() {
		return FSResult{}, fmt.Errorf("path %q is a directory", canonPath)
	}
	if info.Size() > maxWriteBytes {
		return FSResult{}, fmt.Errorf("file %q exceeds %d bytes patch limit (%d bytes)", canonPath, maxWriteBytes, info.Size())
	}

	data, err := os.ReadFile(canonPath)
	if err != nil {
		return FSResult{}, err
	}
	updated := string(data)
	for i, ch := range edits {
		count := strings.Count(updated, ch.OldText)
		if count == 0 {
			return FSResult{}, fmt.Errorf("edit[%d]: old_text not found in %s", i, canonPath)
		}
		if count > 1 {
			return FSResult{}, fmt.Errorf("edit[%d]: old_text matched %d times in %s; provide more surrounding context for a unique match", i, count, canonPath)
		}
		updated = strings.Replace(updated, ch.OldText, ch.NewText, 1)
	}

	res, err := WriteFileAtomic(canonPath, updated)
	if err != nil {
		return FSResult{}, err
	}
	res.Op = "multi_patch"
	res.Applied = len(edits)
	return res, nil
}
