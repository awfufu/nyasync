package client

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"github.com/awfufu/nyasync/internal/fileutil"
	"github.com/awfufu/nyasync/internal/manifest"
)

type syncPlan struct {
	includeFiles []manifest.Entry
	excludeFiles []manifest.Entry
	excludeDirs  []manifest.Entry
}

func buildSyncPlan(m manifest.Manifest) syncPlan {
	includeByPath := make(map[string]manifest.Entry, len(m.Include))
	for _, entry := range m.Include {
		if entry.Type == manifest.EntryTypeFile {
			includeByPath[entry.Path] = entry
		}
	}

	excludeFiles := make([]manifest.Entry, 0)
	excludeDirs := make([]manifest.Entry, 0)
	for _, entry := range m.Exclude {
		switch entry.Type {
		case manifest.EntryTypeFile:
			if includeEntry, ok := includeByPath[entry.Path]; ok && includeEntry.SHA256 != "" {
				continue
			}
			excludeFiles = append(excludeFiles, entry)
		case manifest.EntryTypeDir:
			excludeDirs = append(excludeDirs, entry)
		}
	}

	sort.Slice(excludeFiles, func(i, j int) bool {
		return excludeFiles[i].Path < excludeFiles[j].Path
	})
	sort.Slice(excludeDirs, func(i, j int) bool {
		depthI := strings.Count(excludeDirs[i].Path, "/")
		depthJ := strings.Count(excludeDirs[j].Path, "/")
		if depthI == depthJ {
			return excludeDirs[i].Path < excludeDirs[j].Path
		}
		return depthI > depthJ
	})

	includeFiles := make([]manifest.Entry, 0, len(m.Include))
	for _, entry := range m.Include {
		if entry.Type == manifest.EntryTypeFile {
			includeFiles = append(includeFiles, entry)
		}
	}
	sort.Slice(includeFiles, func(i, j int) bool {
		return includeFiles[i].Path < includeFiles[j].Path
	})

	return syncPlan{
		includeFiles: includeFiles,
		excludeFiles: excludeFiles,
		excludeDirs:  excludeDirs,
	}
}

func applyExclude(logger *log.Logger, root string, excludeFiles []manifest.Entry) error {
	for _, entry := range excludeFiles {
		targetPath, err := fileutil.SafeJoin(root, entry.Path)
		if err != nil {
			return err
		}
		if err := os.Remove(targetPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		logger.Printf("[INFO] exclude file: %s", entry.Path)
	}

	return nil
}

func applyInclude(logger *log.Logger, root, remote string, includeFiles, excludeFiles []manifest.Entry) error {
	reusable, err := buildReusableFiles(root, excludeFiles)
	if err != nil {
		return err
	}

	for _, entry := range includeFiles {
		if err := syncFile(logger, root, remote, entry, reusable); err != nil {
			return err
		}
	}
	return nil
}

func removeEmptyExcludedDirs(logger *log.Logger, root string, excludeDirs []manifest.Entry) error {
	for _, entry := range excludeDirs {
		targetPath, err := fileutil.SafeJoin(root, entry.Path)
		if err != nil {
			return err
		}
		beforeRemoved, err := dirExists(targetPath)
		if err != nil {
			return err
		}
		if err := removeDirIfEmpty(targetPath); err != nil {
			return err
		}
		afterExists, err := dirExists(targetPath)
		if err != nil {
			return err
		}
		if !beforeRemoved || !afterExists {
			logger.Printf("[INFO] exclude dir: %s", entry.Path)
		} else {
			logger.Printf("[INFO] keep non-empty dir: %s", entry.Path)
		}
	}
	return nil
}

type reusableFile struct {
	relPath string
	absPath string
	hash    string
	used    bool
}

func buildReusableFiles(root string, excludeFiles []manifest.Entry) (map[string][]*reusableFile, error) {
	byHash := make(map[string][]*reusableFile)
	for _, entry := range excludeFiles {
		absPath, err := fileutil.SafeJoin(root, entry.Path)
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(absPath)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			continue
		}

		hash, err := fileutil.FileSHA256(absPath)
		if err != nil {
			return nil, err
		}
		byHash[hash] = append(byHash[hash], &reusableFile{
			relPath: entry.Path,
			absPath: absPath,
			hash:    hash,
		})
	}
	return byHash, nil
}

func syncFile(logger *log.Logger, root, remote string, entry manifest.Entry, reusable map[string][]*reusableFile) error {
	targetPath, err := fileutil.SafeJoin(root, entry.Path)
	if err != nil {
		return err
	}

	currentHash, err := fileutil.FileSHA256(targetPath)
	if err == nil && currentHash == entry.SHA256 {
		logger.Printf("[INFO] skip file: %s", entry.Path)
		return nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return err
	}

	if reuseLocalFile(logger, entry, targetPath, reusable) {
		return nil
	}

	if err := downloadFile(remote, entry, targetPath); err != nil {
		return err
	}
	logger.Printf("[INFO] sync file: %s", entry.Path)
	return nil
}

func reuseLocalFile(logger *log.Logger, entry manifest.Entry, targetPath string, reusable map[string][]*reusableFile) bool {
	candidates := reusable[entry.SHA256]
	for _, candidate := range candidates {
		if candidate.used {
			continue
		}

		if candidate.absPath == targetPath {
			candidate.used = true
			logger.Printf("[INFO] skip file: %s", entry.Path)
			return true
		}

		if err := os.Rename(candidate.absPath, targetPath); err == nil {
			candidate.used = true
			logger.Printf("[INFO] move file: %s <- %s", entry.Path, candidate.relPath)
			return true
		}

		if err := copyFile(candidate.absPath, targetPath); err == nil {
			candidate.used = true
			logger.Printf("[INFO] copy file: %s <- %s", entry.Path, candidate.relPath)
			return true
		}
	}

	return false
}

func copyFile(sourcePath, targetPath string) error {
	sourceFile, err := os.Open(sourcePath)
	if err != nil {
		return err
	}
	defer sourceFile.Close()

	tempFile, err := os.CreateTemp(filepath.Dir(targetPath), ".nyasync-copy-*")
	if err != nil {
		return err
	}
	tempPath := tempFile.Name()
	defer func() {
		_ = os.Remove(tempPath)
	}()

	if _, err := io.Copy(tempFile, sourceFile); err != nil {
		_ = tempFile.Close()
		return err
	}
	if err := tempFile.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tempPath, 0o644); err != nil {
		return err
	}

	return os.Rename(tempPath, targetPath)
}

func removeDirIfEmpty(targetPath string) error {
	if err := os.Remove(targetPath); err == nil {
		return nil
	} else if errors.Is(err, os.ErrNotExist) {
		return nil
	} else if errors.Is(err, syscall.ENOTEMPTY) || errors.Is(err, syscall.EEXIST) {
		return nil
	} else {
		return err
	}
}

func dirExists(targetPath string) (bool, error) {
	info, err := os.Stat(targetPath)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return info.IsDir(), nil
}

func downloadFile(remote string, entry manifest.Entry, targetPath string) error {
	urlPath := strings.TrimRight(remote, "/") + "/file/" + escapePath(entry.Path)
	resp, err := http.Get(urlPath)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %q failed: %s", entry.Path, resp.Status)
	}

	tempFile, err := os.CreateTemp(filepath.Dir(targetPath), ".nyasync-*")
	if err != nil {
		return err
	}
	tempPath := tempFile.Name()
	defer func() {
		_ = os.Remove(tempPath)
	}()

	h := sha256.New()
	writer := io.MultiWriter(tempFile, h)
	if _, err := io.Copy(writer, resp.Body); err != nil {
		_ = tempFile.Close()
		return err
	}
	if err := tempFile.Close(); err != nil {
		return err
	}

	actualHash := hex.EncodeToString(h.Sum(nil))
	if actualHash != entry.SHA256 {
		return fmt.Errorf("sha256 mismatch for %q", entry.Path)
	}

	if err := os.Chmod(tempPath, 0o644); err != nil {
		return err
	}

	return os.Rename(tempPath, targetPath)
}
