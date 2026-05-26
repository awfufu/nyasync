package manifest

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/awfufu/nyasync/internal/fileutil"
)

type BuildResult struct {
	Manifest   Manifest
	FileStates map[string]FileState
}

func Build(includeDir, excludeDir string) (BuildResult, error) {
	include, fileStates, err := scanInclude(includeDir)
	if err != nil {
		return BuildResult{}, fmt.Errorf("scan include: %w", err)
	}

	exclude, err := scanExclude(excludeDir)
	if err != nil {
		return BuildResult{}, fmt.Errorf("scan exclude: %w", err)
	}

	include, exclude = normalize(include, exclude)

	return BuildResult{
		Manifest: Manifest{Include: include, Exclude: exclude},
		FileStates: filterFileStates(fileStates, include),
	}, nil
}

func normalize(include, exclude []Entry) ([]Entry, []Entry) {
	includeFiles := make(map[string]Entry, len(include))
	for _, entry := range include {
		if entry.Type == EntryTypeFile {
			includeFiles[entry.Path] = entry
		}
	}

	normalizedExclude := make([]Entry, 0, len(exclude))
	for _, entry := range exclude {
		if entry.Type == EntryTypeFile {
			if _, ok := includeFiles[entry.Path]; ok {
				continue
			}
		}
		normalizedExclude = append(normalizedExclude, entry)
	}

	SortEntries(include)
	SortEntries(normalizedExclude)
	return include, normalizedExclude
}

func filterFileStates(fileStates map[string]FileState, include []Entry) map[string]FileState {
	filtered := make(map[string]FileState, len(include))
	for _, entry := range include {
		if entry.Type != EntryTypeFile {
			continue
		}
		state, ok := fileStates[entry.Path]
		if !ok {
			continue
		}
		filtered[entry.Path] = state
	}
	return filtered
}

func scanInclude(root string) ([]Entry, map[string]FileState, error) {
	return scanTree(root, false, true)
}

func scanExclude(root string) ([]Entry, error) {
	entries, _, err := scanTree(root, true, false)
	return entries, err
}

func scanTree(root string, includeDirs, withFileHash bool) ([]Entry, map[string]FileState, error) {
	if _, err := os.Stat(root); errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	} else if err != nil {
		return nil, nil, err
	}

	entries := make([]Entry, 0)
	fileStates := make(map[string]FileState)
	err := filepath.WalkDir(root, func(current string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if current == root {
			return nil
		}

		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		rel, err := filepath.Rel(root, current)
		if err != nil {
			return err
		}
		rel, err = fileutil.NormalizeRelativePath(rel)
		if err != nil {
			return fmt.Errorf("normalize %q: %w", current, err)
		}

		entry := Entry{Path: rel}
		if d.IsDir() {
			if !includeDirs {
				return nil
			}
			entry.Type = EntryTypeDir
			entries = append(entries, entry)
			return nil
		}

		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}

		entry.Type = EntryTypeFile
		entry.Size = info.Size()
		if withFileHash {
			hash, err := fileutil.FileSHA256(current)
			if err != nil {
				return err
			}
			entry.SHA256 = hash
			fileStates[rel] = FileState{
				Path:    rel,
				Size:    info.Size(),
				ModTime: info.ModTime().UnixNano(),
				SHA256:  hash,
			}
		}

		entries = append(entries, entry)
		return nil
	})
	if err != nil {
		return nil, nil, err
	}

	SortEntries(entries)
	return entries, fileStates, nil
}
