package client

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/awfufu/nyasync/internal/manifest"
)

type Config struct {
	Remote string
	WorkDir string
}

func ParseArgs(args []string) (Config, error) {
	var remote string
	var targetDir string

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "-c":
			i++
			if i >= len(args) {
				return Config{}, fmt.Errorf("usage: nyasyncc [-c URL] [DIR]")
			}
			remote = args[i]
		case "-h", "--help":
			return Config{}, fmt.Errorf("usage: nyasyncc [-c URL] [DIR]")
		default:
			if strings.HasPrefix(arg, "-") {
				return Config{}, fmt.Errorf("unknown flag: %s", arg)
			}
			if targetDir != "" {
				return Config{}, fmt.Errorf("usage: nyasyncc [-c URL] [DIR]")
			}
			targetDir = arg
		}
	}

	if strings.TrimSpace(remote) == "" {
		return Config{}, fmt.Errorf("missing required -c URL")
	}
	if targetDir == "" {
		targetDir = "."
	}

	absDir, err := filepath.Abs(targetDir)
	if err != nil {
		return Config{}, err
	}
	info, err := os.Stat(absDir)
	if err != nil {
		return Config{}, err
	}
	if !info.IsDir() {
		return Config{}, fmt.Errorf("target is not a directory: %s", absDir)
	}

	return Config{Remote: remote, WorkDir: absDir}, nil
}

func Run(logger *log.Logger, config Config) error {
	m, err := FetchManifest(config.Remote)
	if err != nil {
		return fmt.Errorf("fetch manifest: %w", err)
	}
	if err := manifest.Validate(m); err != nil {
		return fmt.Errorf("validate manifest: %w", err)
	}
	plan := buildSyncPlan(m)
	if err := applyInclude(logger, config.WorkDir, config.Remote, plan.includeFiles, plan.excludeFiles); err != nil {
		return fmt.Errorf("apply include: %w", err)
	}
	if err := applyExclude(logger, config.WorkDir, plan.excludeFiles); err != nil {
		return fmt.Errorf("apply exclude: %w", err)
	}
	if err := removeEmptyExcludedDirs(logger, config.WorkDir, plan.excludeDirs); err != nil {
		return fmt.Errorf("remove excluded dirs: %w", err)
	}

	logger.Printf("[INFO] sync complete")
	return nil
}
