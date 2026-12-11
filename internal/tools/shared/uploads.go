package shared

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ResolveUploadPath confines a caller-supplied relative path to the
// configured upload directory (BC_UPLOAD_DIR). It rejects absolute paths,
// ".." escapes and symlinks that resolve outside the directory, and returns
// the canonical path of a regular file no larger than maxBytes. limitLabel
// names the limit in the size error, e.g. "the B2B attachment limit of 10MB".
func ResolveUploadPath(uploadDir, filePath string, maxBytes int64, limitLabel string) (string, os.FileInfo, error) {
	if strings.TrimSpace(uploadDir) == "" {
		return "", nil, fmt.Errorf("file uploads are disabled; configure BC_UPLOAD_DIR")
	}
	if filepath.IsAbs(filePath) {
		return "", nil, fmt.Errorf("file_path must be relative to the configured upload directory")
	}
	cleanPath := filepath.Clean(filePath)
	if cleanPath == "." || cleanPath == ".." || strings.HasPrefix(cleanPath, ".."+string(filepath.Separator)) {
		return "", nil, fmt.Errorf("file_path must remain within the configured upload directory")
	}

	canonicalRoot, err := filepath.EvalSymlinks(uploadDir)
	if err != nil {
		return "", nil, fmt.Errorf("configured upload directory is unavailable")
	}
	rootInfo, err := os.Stat(canonicalRoot)
	if err != nil || !rootInfo.IsDir() {
		return "", nil, fmt.Errorf("configured upload directory is unavailable")
	}
	canonicalFile, err := filepath.EvalSymlinks(filepath.Join(canonicalRoot, cleanPath))
	if err != nil {
		return "", nil, fmt.Errorf("cannot access upload file")
	}
	relative, err := filepath.Rel(canonicalRoot, canonicalFile)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return "", nil, fmt.Errorf("file_path must remain within the configured upload directory")
	}
	info, err := os.Stat(canonicalFile)
	if err != nil {
		return "", nil, fmt.Errorf("cannot access upload file")
	}
	if !info.Mode().IsRegular() {
		return "", nil, fmt.Errorf("file_path must identify a regular file")
	}
	if info.Size() > maxBytes {
		return "", nil, fmt.Errorf("file exceeds %s", limitLabel)
	}
	return canonicalFile, info, nil
}

// ReadUploadFile reads a file previously returned by ResolveUploadPath,
// re-checking that it is still a regular file and still within maxBytes
// (the file can change between the two calls).
func ReadUploadFile(resolvedPath string, maxBytes int64, limitLabel string) ([]byte, error) {
	f, err := os.Open(resolvedPath)
	if err != nil {
		return nil, fmt.Errorf("cannot access upload file")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("file_path must identify a regular file")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("failed to read upload file")
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("file exceeds %s", limitLabel)
	}
	return data, nil
}
