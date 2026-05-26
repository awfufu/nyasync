package server

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/awfufu/nyasync/internal/fileutil"
	"github.com/awfufu/nyasync/internal/manifest"
)

type Config struct {
	Host       string
	Port       string
	IncludeDir string
	ExcludeDir string
}

func Run(logger *log.Logger, config Config) error {
	buildResult, err := manifest.Build(config.IncludeDir, config.ExcludeDir)
	if err != nil {
		return fmt.Errorf("build manifest: %w", err)
	}
	m := buildResult.Manifest

	logger.Printf("[INFO] include entries: %d", len(m.Include))
	logger.Printf("[INFO] exclude entries: %d", len(m.Exclude))

	mux := http.NewServeMux()
	mux.HandleFunc("GET /manifest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := manifest.WriteJSON(w, m); err != nil {
			logger.Printf("[ERROR] write manifest: %v", err)
		}
	})
	mux.HandleFunc("GET /file/", func(w http.ResponseWriter, r *http.Request) {
		serveFile(logger, config.IncludeDir, m, buildResult.FileStates, w, r)
	})

	addr := fmt.Sprintf("%s:%s", config.Host, config.Port)
	logger.Printf("[INFO] nyasyncs listening on %s", addr)
	return http.ListenAndServe(addr, mux)
}

func LoadConfigFromEnv() Config {
	return Config{
		Host:       envOrDefault("NYASYNC_HOST", "0.0.0.0"),
		Port:       envOrDefault("NYASYNC_PORT", "8256"),
		IncludeDir: envOrDefault("NYASYNC_INCLUDE_DIR", "./include"),
		ExcludeDir: envOrDefault("NYASYNC_EXCLUDE_DIR", "./exclude"),
	}
}

func envOrDefault(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func serveFile(logger *log.Logger, includeDir string, m manifest.Manifest, fileStates map[string]manifest.FileState, w http.ResponseWriter, r *http.Request) {
	relPath := strings.TrimPrefix(r.URL.Path, "/file/")
	relPath = path.Clean(strings.TrimPrefix(relPath, "/"))
	relPath, err := fileutil.NormalizeRelativePath(relPath)
	if err != nil {
		http.Error(w, "invalid path", http.StatusBadRequest)
		logger.Printf("[WARN] rejected path %q: %v", r.URL.Path, err)
		return
	}

	if !containsIncludeFile(m.Include, relPath) {
		http.NotFound(w, r)
		return
	}

	state, ok := fileStates[relPath]
	if !ok {
		http.NotFound(w, r)
		return
	}

	filePath, err := fileutil.SafeJoin(includeDir, relPath)
	if err != nil {
		http.Error(w, "invalid path", http.StatusBadRequest)
		return
	}

	info, err := os.Stat(filePath)
	if errors.Is(err, os.ErrNotExist) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "stat failed", http.StatusInternalServerError)
		logger.Printf("[ERROR] stat file %q: %v", filePath, err)
		return
	}
	if !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}

	if !matchesCachedState(filePath, info, state) {
		http.Error(w, "file changed on server", http.StatusConflict)
		logger.Printf("[WARN] include file changed after startup: %s", relPath)
		return
	}

	http.ServeFile(w, r, filepath.Clean(filePath))
}

func matchesCachedState(filePath string, info os.FileInfo, state manifest.FileState) bool {
	if info.Size() == state.Size && info.ModTime().UnixNano() == state.ModTime {
		return true
	}

	hash, err := fileutil.FileSHA256(filePath)
	if err != nil {
		return false
	}
	return hash == state.SHA256
}

func containsIncludeFile(entries []manifest.Entry, relPath string) bool {
	for _, entry := range entries {
		if entry.Path == relPath && entry.Type == manifest.EntryTypeFile {
			return true
		}
	}
	return false
}
