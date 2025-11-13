// Package add adds new images to the manifest with interactive tag selection.
package add

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/manifoldco/promptui"
	"github.com/rs/zerolog/log"

	"github.com/farcloser/quark/sdk"

	"github.com/farcloser/gluon/helpers"
)

const (
	tagsListSize = 20
)

var (
	errNoTagsFound        = errors.New("no tags found for repository")
	errImageAlreadyExists = errors.New("image already exists in manifest")
)

// Execute adds a new image to the manifest.
func Execute(ctx context.Context, manifestPath, fromRef, toRef string) error {
	// Parse source and destination references
	sourceImg, err := sdk.NewImage(fromRef).Build()
	if err != nil {
		return fmt.Errorf("failed to parse source image reference: %w", err)
	}

	destImg, err := sdk.NewImage(toRef).Build()
	if err != nil {
		return fmt.Errorf("failed to parse destination image reference: %w", err)
	}

	// Load manifest
	manifest, err := helpers.Load(manifestPath)
	if err != nil {
		return fmt.Errorf("failed to load manifest: %w", err)
	}

	// Create plan and configure registries
	plan := sdk.NewPlan("add-helper")
	helpers.ConfigureRegistries(ctx, plan, manifest.Credentials)

	// Extract image components
	sourceVersion := sourceImg.Version()
	sourceDomain := sourceImg.Domain()
	sourcePath := sourceImg.Path()
	destDomain := destImg.Domain()
	destPath := destImg.Path()
	destVersion := destImg.Version()

	// Build source registry
	srcRegistry, err := plan.Registry(sourceImg.Domain()).Build()
	if err != nil {
		return fmt.Errorf("failed to build source registry: %w", err)
	}

	// If source version is "latest", prompt user to select from available tags
	if sourceVersion == "" || sourceVersion == "latest" {
		sourceVersion, err = promptTagSelection(ctx, srcRegistry, sourcePath)
		if err != nil {
			return fmt.Errorf("failed to select tag: %w", err)
		}
	}

	// Check if image already exists (based on source domain+name and destination domain+name)
	for _, img := range manifest.Images {
		if img.Source.Domain == sourceDomain &&
			img.Source.Name == sourcePath &&
			img.Destination.Domain == destDomain &&
			img.Destination.Name == destPath {
			return fmt.Errorf("%w: from=%s/%s to=%s/%s",
				errImageAlreadyExists, sourceDomain, sourcePath, destDomain, destPath)
		}
	}

	// Get digest for the selected source tag
	digest, err := srcRegistry.GetDigest(ctx, sourcePath, sourceVersion)
	if err != nil {
		return fmt.Errorf("failed to get digest for %s/%s:%s: %w", sourceDomain, sourcePath, sourceVersion, err)
	}

	// Create new image entry
	newImage := helpers.ContainerImageConfig{
		Name: sourcePath,
		Source: helpers.ImageConfig{
			Domain:  sourceDomain,
			Name:    sourcePath,
			Version: sourceVersion,
			Digest:  digest,
		},
		Destination: helpers.ImageConfig{
			Domain:  destDomain,
			Name:    destPath,
			Version: destVersion,
			Digest:  "", // Will be filled after sync
		},
		Audit: helpers.AuditConfig{
			Enabled:      true,
			IgnoreChecks: []string{},
		},
		Scan: helpers.ScanConfig{
			Enabled: true,
			Severities: []helpers.SeverityConfig{
				{
					Level:  sdk.SeverityHigh,
					Action: sdk.ActionError,
				},
			},
		},
	}

	// Add to manifest
	manifest.Images = append(manifest.Images, newImage)
	// Save manifest before syncing (with empty destination digest)
	if err := helpers.Save(manifestPath, manifest); err != nil {
		return fmt.Errorf("failed to save manifest: %w", err)
	}

	// Rebuild source image with digest for sync operation
	sourceImg, err = sdk.NewImage(sourcePath).
		Domain(sourceDomain).
		Version(sourceVersion).
		Digest(digest).
		Build()
	if err != nil {
		return fmt.Errorf("failed to build source image with digest: %w", err)
	}

	// Add sync operation
	syncedDestImage, err := plan.Sync("Syncing new image").
		Source(sourceImg).
		Destination(destImg).
		Build()
	if err != nil {
		return fmt.Errorf("failed to build sync operation: %w", err)
	}

	// Add audit and scan operations
	img := &manifest.Images[len(manifest.Images)-1] // Reference to the newly added image
	helpers.AddAuditAndScan(plan, img, syncedDestImage, destImg)

	// Execute plan
	log.Info().Msg("executing sync, audit, and scan")

	if err := plan.Execute(ctx); err != nil {
		return fmt.Errorf("plan execution failed: %w", err)
	}

	// Update manifest with destination digest
	manifest.Images[len(manifest.Images)-1].Destination.Digest = destImg.Digest()

	// Save manifest with destination digest
	if err := helpers.Save(manifestPath, manifest); err != nil {
		return fmt.Errorf("failed to save manifest with destination digest: %w", err)
	}

	log.Info().
		Str("name", newImage.Name).
		Str("source_digest", digest).
		Str("destination_digest", destImg.Digest()).
		Msg("✓ Image synced, audited, scanned, and manifest updated with destination digest")

	return nil
}

// promptTagSelection prompts the user to select a tag from all available tags.
func promptTagSelection(ctx context.Context, reg *sdk.Registry, name string) (string, error) {
	// List all tags
	allTags, err := reg.ListTags(ctx, name)
	if err != nil {
		return "", fmt.Errorf("failed to list tags: %w", err)
	}

	if len(allTags) == 0 {
		return "", fmt.Errorf("%w: %s", errNoTagsFound, name)
	}

	// Reverse the list to show tags in reverse alphabetical order
	slices.Reverse(allTags)

	// Prompt user to select
	prompt := promptui.Select{
		Label: "Select tag",
		Items: allTags,
		Size:  tagsListSize, // Number of items visible in the scrollable list
	}

	_, result, err := prompt.Run()
	if err != nil {
		return "", fmt.Errorf("prompt failed: %w", err)
	}

	return result, nil
}
