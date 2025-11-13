// Package helpers provides a couple of high-level functions for the plans
package helpers

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/farcloser/quark/filesystem"
	"github.com/farcloser/quark/sdk"
)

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

// GluonManifest contains all image configurations.
type GluonManifest struct {
	Credentials []string               `json:"credentials"`
	Images      []ContainerImageConfig `json:"images"`
}

// Load loads the images manifest from a JSON file.
func Load(filepath string) (*GluonManifest, error) {
	// #nosec G304 -- filepath is user-provided manifest path, reading manifests is required functionality
	data, err := os.ReadFile(filepath)
	if err != nil {
		return nil, fmt.Errorf("failed to read images manifest: %w", err)
	}

	var manifest GluonManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("failed to parse images manifest: %w", err)
	}

	return &manifest, nil
}

// Save saves the images manifest to a JSON file.
func Save(filepath string, manifest *GluonManifest) error {
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal images manifest: %w", err)
	}

	if err := os.WriteFile(filepath, data, filesystem.FilePermissionsPrivate); err != nil {
		return fmt.Errorf("failed to write images manifest: %w", err)
	}

	return nil
}
