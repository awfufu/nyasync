package manifest

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"

	"github.com/awfufu/nyasync/internal/fileutil"
)

type EntryType string

const (
	EntryTypeFile EntryType = "file"
	EntryTypeDir  EntryType = "dir"
)

type Entry struct {
	Path   string    `json:"path"`
	Type   EntryType `json:"type"`
	SHA256 string    `json:"sha256,omitempty"`
	Size   int64     `json:"size,omitempty"`
}

type FileState struct {
	Path    string
	Size    int64
	ModTime int64
	SHA256  string
}

type Manifest struct {
	Include []Entry `json:"include"`
	Exclude []Entry `json:"exclude"`
}

func Validate(m Manifest) error {
	for _, entry := range m.Include {
		if _, err := fileutil.NormalizeRelativePath(entry.Path); err != nil {
			return fmt.Errorf("invalid include path %q: %w", entry.Path, err)
		}
		if entry.Type != EntryTypeFile {
			return fmt.Errorf("invalid include entry type %q", entry.Type)
		}
		if entry.SHA256 == "" {
			return fmt.Errorf("include file %q missing sha256", entry.Path)
		}
	}

	for _, entry := range m.Exclude {
		if _, err := fileutil.NormalizeRelativePath(entry.Path); err != nil {
			return fmt.Errorf("invalid exclude path %q: %w", entry.Path, err)
		}
		if entry.Type != EntryTypeFile && entry.Type != EntryTypeDir {
			return fmt.Errorf("invalid exclude entry type %q", entry.Type)
		}
	}

	return nil
}

func SortEntries(entries []Entry) {
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Path == entries[j].Path {
			return entries[i].Type < entries[j].Type
		}
		return entries[i].Path < entries[j].Path
	})
}

func WriteJSON(w io.Writer, v any) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(v)
}
