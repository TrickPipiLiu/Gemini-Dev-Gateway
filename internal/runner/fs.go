package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/local/gemini-dev-gateway/internal/security"
)

const (
	maxReadBytes  = 1024 * 1024     // 1 MB
	maxWriteBytes = 5 * 1024 * 1024 // 5 MB
)

type FSResult struct {
	Op      string `json:"op"`
	Path    string `json:"path"`
	Bytes   int    `json:"bytes"`
	Content string `json:"content,omitempty"`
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
		return FSResult{}, fmt.Errorf("file %q exceeds %d bytes read limit (%d bytes)", canonPath, maxReadBytes, info.Size())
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
	if oldText == "" {
		return FSResult{}, fmt.Errorf("old_text must not be empty")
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
	src := string(data)
	count := strings.Count(src, oldText)
	if count == 0 {
		return FSResult{}, fmt.Errorf("old_text not found in %s", canonPath)
	}
	if count > 1 {
		return FSResult{}, fmt.Errorf("old_text matched %d times in %s; provide more surrounding context for a unique match", count, canonPath)
	}
	updated := strings.Replace(src, oldText, newText, 1)
	res, err := WriteFileAtomic(canonPath, updated)
	if err != nil {
		return FSResult{}, err
	}
	res.Op = "patch"
	return res, nil
}
