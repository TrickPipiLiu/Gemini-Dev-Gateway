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
	maxReadBytes            = 1024 * 1024      // 1 MB for full read
	maxRangeFileBytes       = 10 * 1024 * 1024 // 10 MB max file size for ranged line reads
	maxRangeOutputBytes     = 256 * 1024       // 256 KB max inline range output
	maxWriteBytes           = 5 * 1024 * 1024  // 5 MB
	maxMultiPatchEdits      = 20
	maxBatchReadItems       = 10
	maxBatchReadOutputBytes = 256 * 1024
	maxBatchPatchFiles      = 10
	maxBatchPatchTotalEdits = 40
	maxBatchPatchTotalBytes = 10 * 1024 * 1024
)

// renameFile is a package-internal hook for testing rename-failure rollback paths deterministically.
var renameFile = os.Rename

type BatchReadRequest struct {
	Path        string
	StartLine   int
	EndLine     int
	LineNumbers bool
}

type BatchReadItemResult struct {
	Path       string `json:"path"`
	Bytes      int    `json:"bytes,omitempty"`
	TotalLines int    `json:"total_lines,omitempty"`
	StartLine  int    `json:"start_line,omitempty"`
	EndLine    int    `json:"end_line,omitempty"`
	Truncated  bool   `json:"truncated,omitempty"`
	Content    string `json:"content,omitempty"`
	Error      string `json:"error,omitempty"`
}

type BatchFSReadResult struct {
	Op         string                `json:"op"`
	TotalBytes int                   `json:"total_bytes"`
	Truncated  bool                  `json:"truncated,omitempty"`
	Items      []BatchReadItemResult `json:"items"`
}

type BatchPatchFileRequest struct {
	Path  string
	Edits []FSEditChunk
}

type BatchPatchFileResult struct {
	Path    string `json:"path"`
	Bytes   int    `json:"bytes,omitempty"`
	Applied int    `json:"applied,omitempty"`
	Status  string `json:"status"` // committed | rolled_back | rollback_failed | failed | untouched
	Error   string `json:"error,omitempty"`
}

type BatchFSPatchResult struct {
	Op             string                 `json:"op"`
	TotalApplied   int                    `json:"total_applied"`
	PartialFailure bool                   `json:"partial_failure,omitempty"`
	Files          []BatchPatchFileResult `json:"files"`
}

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
	res, _, err := readFileRangeWithCap(canonPath, opts, maxRangeOutputBytes)
	return res, err
}

func readFileRangeWithCap(canonPath string, opts ReadOptions, maxOut int) (FSResult, bool, error) {
	if opts.StartLine < 0 || opts.EndLine < 0 {
		return FSResult{}, false, fmt.Errorf("start_line (%d) and end_line (%d) must be >= 0", opts.StartLine, opts.EndLine)
	}
	if maxOut <= 0 {
		maxOut = maxRangeOutputBytes
	}
	if opts.StartLine == 0 && opts.EndLine == 0 && !opts.LineNumbers {
		info, err := os.Lstat(canonPath)
		if err != nil {
			return FSResult{}, false, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return FSResult{}, true, fmt.Errorf("refusing to read symlink %q directly", canonPath)
		}
		if info.IsDir() {
			return FSResult{}, false, fmt.Errorf("path %q is a directory", canonPath)
		}
		if info.Size() > maxReadBytes {
			return FSResult{}, false, fmt.Errorf("file %q exceeds %d bytes read limit (%d bytes); specify start_line/end_line to read a range", canonPath, maxReadBytes, info.Size())
		}
		data, err := os.ReadFile(canonPath)
		if err != nil {
			return FSResult{}, false, err
		}
		content := security.RedactSecrets(string(data))
		truncated := false
		if len(content) > maxOut {
			content = trimUTF8Prefix(content, maxOut)
			truncated = true
		}
		return FSResult{
			Op:        "read",
			Path:      canonPath,
			Bytes:     len(content),
			Truncated: truncated,
			Content:   content,
		}, false, nil
	}
	startLine := opts.StartLine
	if startLine <= 0 {
		startLine = 1
	}
	endLine := opts.EndLine
	if endLine > 0 && endLine < startLine {
		return FSResult{}, false, fmt.Errorf("end_line (%d) must be >= start_line (%d)", endLine, startLine)
	}

	info, err := os.Lstat(canonPath)
	if err != nil {
		return FSResult{}, false, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return FSResult{}, true, fmt.Errorf("refusing to read symlink %q directly", canonPath)
	}
	if info.IsDir() {
		return FSResult{}, false, fmt.Errorf("path %q is a directory", canonPath)
	}
	if info.Size() > maxRangeFileBytes {
		return FSResult{}, false, fmt.Errorf("file %q exceeds %d bytes ranged read limit (%d bytes)", canonPath, maxRangeFileBytes, info.Size())
	}

	f, err := os.Open(canonPath)
	if err != nil {
		return FSResult{}, false, err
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
				if out.Len()+len(formatted) > maxOut {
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
			return FSResult{}, false, readErr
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
	}, false, nil
}

// ReadFilesBatch reads up to 10 workspace file/range items under a shared 256 KB total inline budget.
// Security violations (e.g. symlink detected via os.Lstat) immediately abort the entire batch
// returning isSecurityViolation=true and zero file content. Benign I/O errors (e.g. ENOENT or
// directory) are recorded per item without discarding other valid files.
func ReadFilesBatch(reqs []BatchReadRequest) (BatchFSReadResult, bool, error) {
	if len(reqs) == 0 {
		return BatchFSReadResult{}, false, fmt.Errorf("reads must not be empty")
	}
	if len(reqs) > maxBatchReadItems {
		return BatchFSReadResult{}, false, fmt.Errorf("too many read items (%d > max %d)", len(reqs), maxBatchReadItems)
	}

	remaining := maxBatchReadOutputBytes
	out := BatchFSReadResult{
		Op:    "batch_read",
		Items: make([]BatchReadItemResult, 0, len(reqs)),
	}

	for _, req := range reqs {
		info, lstatErr := os.Lstat(req.Path)
		if lstatErr == nil && info.Mode()&os.ModeSymlink != 0 {
			return BatchFSReadResult{}, true, fmt.Errorf("refusing to read symlink %q directly", req.Path)
		}
		if remaining <= 0 {
			out.Truncated = true
			out.Items = append(out.Items, BatchReadItemResult{
				Path:      req.Path,
				Truncated: true,
				Error:     "batch inline output budget (256 KB) exhausted",
			})
			continue
		}
		res, isSec, err := readFileRangeWithCap(req.Path, ReadOptions{
			StartLine:   req.StartLine,
			EndLine:     req.EndLine,
			LineNumbers: req.LineNumbers,
		}, remaining)
		if isSec {
			return BatchFSReadResult{}, true, err
		}
		if err != nil {
			out.Items = append(out.Items, BatchReadItemResult{
				Path:  req.Path,
				Error: err.Error(),
			})
			continue
		}
		remaining -= len(res.Content)
		out.TotalBytes += len(res.Content)
		if res.Truncated {
			out.Truncated = true
		}
		out.Items = append(out.Items, BatchReadItemResult{
			Path:       res.Path,
			Bytes:      res.Bytes,
			TotalLines: res.TotalLines,
			StartLine:  res.StartLine,
			EndLine:    res.EndLine,
			Truncated:  res.Truncated,
			Content:    res.Content,
		})
	}
	return out, false, nil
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

// BatchPatchFilesAtomic validates and applies cross-file unique text replacements in two phases:
// Phase 1 validates all files and edits in memory (zero disk writes on any failure);
// Phase 2a stages and fsyncs all temp files (zero target files touched on disk-full/EACCES);
// Phase 2b renames all temp files and rolls back committed files on unexpected rename failure.
// Caller must have already validated policy boundaries, rejected duplicate canonical paths,
// and acquired sorted repository locks via Runner.LockRepos.
func BatchPatchFilesAtomic(reqs []BatchPatchFileRequest) (BatchFSPatchResult, error) {
	if len(reqs) == 0 {
		return BatchFSPatchResult{}, fmt.Errorf("file_edits must not be empty")
	}
	if len(reqs) > maxBatchPatchFiles {
		return BatchFSPatchResult{}, fmt.Errorf("too many files (%d > max %d)", len(reqs), maxBatchPatchFiles)
	}

	totalEdits := 0
	for i, req := range reqs {
		if len(req.Edits) == 0 {
			return BatchFSPatchResult{}, fmt.Errorf("file_edits[%d] (%s): edits must not be empty", i, req.Path)
		}
		for j, ch := range req.Edits {
			if ch.OldText == "" {
				return BatchFSPatchResult{}, fmt.Errorf("file_edits[%d].edits[%d] (%s): old_text must not be empty", i, j, req.Path)
			}
		}
		totalEdits += len(req.Edits)
		if totalEdits > maxBatchPatchTotalEdits {
			return BatchFSPatchResult{}, fmt.Errorf("too many total edits (%d > max %d)", totalEdits, maxBatchPatchTotalEdits)
		}
	}

	type preparedFile struct {
		canonPath string
		origData  []byte
		origMode  os.FileMode
		updated   string
		applied   int
		tmpPath   string
	}

	prepared := make([]preparedFile, 0, len(reqs))
	var totalBytes int64
	var totalUpdatedBytes int64
	for i, req := range reqs {
		info, err := os.Lstat(req.Path)
		if err != nil {
			return BatchFSPatchResult{}, fmt.Errorf("file_edits[%d] (%s): %w", i, req.Path, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return BatchFSPatchResult{}, fmt.Errorf("refusing to patch symlink %q", req.Path)
		}
		if info.IsDir() {
			return BatchFSPatchResult{}, fmt.Errorf("path %q is a directory", req.Path)
		}
		if info.Size() > maxWriteBytes {
			return BatchFSPatchResult{}, fmt.Errorf("file %q exceeds %d bytes patch limit (%d bytes)", req.Path, maxWriteBytes, info.Size())
		}
		totalBytes += info.Size()
		if totalBytes > maxBatchPatchTotalBytes {
			return BatchFSPatchResult{}, fmt.Errorf("batch_patch total file size exceeds %d bytes limit", maxBatchPatchTotalBytes)
		}

		origData, err := os.ReadFile(req.Path)
		if err != nil {
			return BatchFSPatchResult{}, fmt.Errorf("read %s: %w", req.Path, err)
		}
		updated := string(origData)
		for j, ch := range req.Edits {
			count := strings.Count(updated, ch.OldText)
			if count == 0 {
				return BatchFSPatchResult{}, fmt.Errorf("file_edits[%d].edits[%d] (%s): old_text not found", i, j, req.Path)
			}
			if count > 1 {
				return BatchFSPatchResult{}, fmt.Errorf("file_edits[%d].edits[%d] (%s): old_text matched %d times; provide more surrounding context for a unique match", i, j, req.Path, count)
			}
			updated = strings.Replace(updated, ch.OldText, ch.NewText, 1)
		}
		if len(updated) > maxWriteBytes {
			return BatchFSPatchResult{}, fmt.Errorf("updated content for %q exceeds %d bytes write limit (%d bytes)", req.Path, maxWriteBytes, len(updated))
		}
		totalUpdatedBytes += int64(len(updated))
		if totalUpdatedBytes > maxBatchPatchTotalBytes {
			return BatchFSPatchResult{}, fmt.Errorf("batch_patch total updated content exceeds %d bytes limit", maxBatchPatchTotalBytes)
		}
		prepared = append(prepared, preparedFile{
			canonPath: req.Path,
			origData:  origData,
			origMode:  info.Mode().Perm(),
			updated:   updated,
			applied:   len(req.Edits),
		})
	}

	// Phase 2a: stage & fsync all temp files before touching any target file.
	cleanupTemps := func() {
		for idx := range prepared {
			if prepared[idx].tmpPath != "" {
				_ = os.Remove(prepared[idx].tmpPath)
				prepared[idx].tmpPath = ""
			}
		}
	}
	defer cleanupTemps()

	for i := range prepared {
		dir := filepath.Dir(prepared[i].canonPath)
		tmp, err := os.CreateTemp(dir, ".gdg-tmp-*")
		if err != nil {
			return BatchFSPatchResult{}, fmt.Errorf("stage temp file for %s: %w", prepared[i].canonPath, err)
		}
		prepared[i].tmpPath = tmp.Name()
		if _, err := tmp.WriteString(prepared[i].updated); err != nil {
			_ = tmp.Close()
			return BatchFSPatchResult{}, fmt.Errorf("write temp file for %s: %w", prepared[i].canonPath, err)
		}
		if err := tmp.Sync(); err != nil {
			_ = tmp.Close()
			return BatchFSPatchResult{}, fmt.Errorf("fsync temp file for %s: %w", prepared[i].canonPath, err)
		}
		if err := tmp.Chmod(prepared[i].origMode); err != nil {
			_ = tmp.Close()
			return BatchFSPatchResult{}, fmt.Errorf("chmod temp file for %s: %w", prepared[i].canonPath, err)
		}
		if err := tmp.Close(); err != nil {
			return BatchFSPatchResult{}, fmt.Errorf("close temp file for %s: %w", prepared[i].canonPath, err)
		}
	}

	// Phase 2b: fast rename loop with best-effort rollback on unexpected rename error.
	results := make([]BatchPatchFileResult, len(prepared))
	for i := range prepared {
		results[i] = BatchPatchFileResult{
			Path:   prepared[i].canonPath,
			Status: "untouched",
		}
	}

	for i := range prepared {
		if err := renameFile(prepared[i].tmpPath, prepared[i].canonPath); err != nil {
			results[i].Status = "failed"
			results[i].Error = err.Error()
			cleanupTemps()
			for j := i - 1; j >= 0; j-- {
				if rbErr := writeFileAtomicBytes(prepared[j].canonPath, prepared[j].origData, prepared[j].origMode); rbErr != nil {
					results[j].Status = "rollback_failed"
					results[j].Error = rbErr.Error()
				} else {
					results[j].Status = "rolled_back"
					results[j].Applied = 0
					results[j].Bytes = len(prepared[j].origData)
				}
			}
			return BatchFSPatchResult{
				Op:             "batch_patch",
				PartialFailure: true,
				Files:          results,
			}, fmt.Errorf("atomic rename failed on %s: %w", prepared[i].canonPath, err)
		}
		prepared[i].tmpPath = ""
		results[i] = BatchPatchFileResult{
			Path:    prepared[i].canonPath,
			Bytes:   len(prepared[i].updated),
			Applied: prepared[i].applied,
			Status:  "committed",
		}
	}

	return BatchFSPatchResult{
		Op:           "batch_patch",
		TotalApplied: totalEdits,
		Files:        results,
	}, nil
}

func writeFileAtomicBytes(canonPath string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(canonPath)
	tmp, err := os.CreateTemp(dir, ".gdg-rb-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, canonPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}
