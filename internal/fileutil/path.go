package fileutil

import (
	"errors"
	"path"
	"path/filepath"
	"strings"
)

func NormalizeRelativePath(p string) (string, error) {
	p = filepath.ToSlash(strings.TrimSpace(p))
	if p == "" || p == "." {
		return "", errors.New("path is empty")
	}
	if strings.HasPrefix(p, "/") {
		return "", errors.New("path must be relative")
	}

	clean := path.Clean(p)
	if clean == "." || clean == "" {
		return "", errors.New("path is empty")
	}
	if clean != p {
		return "", errors.New("path must already be normalized")
	}
	if clean == ".." || strings.HasPrefix(clean, "../") || strings.Contains(clean, "/../") {
		return "", errors.New("path must not contain ..")
	}

	for _, part := range strings.Split(clean, "/") {
		if part == "" || part == "." || part == ".." {
			return "", errors.New("path contains invalid segment")
		}
	}

	return clean, nil
}

func SafeJoin(root, rel string) (string, error) {
	rel, err := NormalizeRelativePath(rel)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, filepath.FromSlash(rel)), nil
}
