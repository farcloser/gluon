package helpers

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/farcloser/quark/sdk"
)

const manifestFilePermission = 0o600 // Read/write for owner only

// ContainerImageConfig represents the complete configuration for a container image.
type ContainerImageConfig struct {
	Name        string      `json:"name"`
	Source      ImageConfig `json:"source"`
	Destination ImageConfig `json:"destination"`
	Audit       AuditConfig `json:"audit"`
	Scan        ScanConfig  `json:"scan"`
}

// ImageConfig contains registry image information.
type ImageConfig struct {
	Domain  string `json:"domain"`           // e.g., "docker.io", "ghcr.io"
	Name    string `json:"name"`             // e.g., "timberio/vector", "vector"
	Version string `json:"version"`          // e.g., "0.50.0-distroless-static"
	Digest  string `json:"digest"`           // e.g., "sha256:..."
	Pinned  bool   `json:"pinned,omitempty"` // If true, skip automatic updates
}

// AuditConfig contains Dockle audit configuration.
type AuditConfig struct {
	Enabled      bool     `json:"enabled"`
	IgnoreChecks []string `json:"ignoreChecks"` // e.g., ["CIS-DI-0005", "CIS-DI-0006"]
}

// ScanConfig contains vulnerability scanner configuration.
type ScanConfig struct {
	Enabled    bool             `json:"enabled"`
	Severities []SeverityConfig `json:"severities"`
}

// SeverityConfig represents a severity level and action pair.
type SeverityConfig struct {
	Level  sdk.ScanSeverity `json:"level"`  // e.g., "CRITICAL", "HIGH"
	Action sdk.ScanAction   `json:"action"` // e.g., "fail", "warn"
}

// ImagesManifest contains all image configurations.
type ImagesManifest struct {
	Images []ContainerImageConfig `json:"images"`
}

// LoadImages loads the images manifest from a JSON file.
func LoadImages(filepath string) (*ImagesManifest, error) {
	// #nosec G304 -- filepath is user-provided manifest path, reading manifests is required functionality
	data, err := os.ReadFile(filepath)
	if err != nil {
		return nil, fmt.Errorf("failed to read images manifest: %w", err)
	}

	var manifest ImagesManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("failed to parse images manifest: %w", err)
	}

	return &manifest, nil
}

// SaveImages saves the images manifest to a JSON file.
func SaveImages(filepath string, manifest *ImagesManifest) error {
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal images manifest: %w", err)
	}

	if err := os.WriteFile(filepath, data, manifestFilePermission); err != nil {
		return fmt.Errorf("failed to write images manifest: %w", err)
	}

	return nil
}
