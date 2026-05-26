package client

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/awfufu/nyasync/internal/manifest"
)

func FetchManifest(remote string) (manifest.Manifest, error) {
	if _, err := url.ParseRequestURI(remote); err != nil {
		return manifest.Manifest{}, fmt.Errorf("invalid remote %q: %w", remote, err)
	}

	resp, err := http.Get(strings.TrimRight(remote, "/") + "/manifest")
	if err != nil {
		return manifest.Manifest{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return manifest.Manifest{}, fmt.Errorf("unexpected status: %s", resp.Status)
	}

	var m manifest.Manifest
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		return manifest.Manifest{}, err
	}

	return m, nil
}

func escapePath(p string) string {
	parts := strings.Split(p, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}
