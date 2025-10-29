// Package add adds new images to the manifest with interactive tag selection.
package add

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/manifoldco/promptui"
	"github.com/rs/zerolog/log"

	"github.com/farcloser/quark/sdk"

	helpers2 "github.com/farcloser/gluon/helpers"
)

const maxTagsToDisplay = 20

var (
	errNoTagsFound        = errors.New("no tags found for repository")
	errImageAlreadyExists = errors.New("image already exists in manifest")
)

// Execute adds a new image to the manifest.
func Execute(ctx context.Context, manifestPath, fromRef, toRef string) error {
	// Parse source and destination references
	sourceRef := helpers2.ParseImageReference(fromRef)
	destRef := helpers2.ParseImageReference(toRef)

	log.Info().
		Str("from", sourceRef.FullReference()).
		Str("to", destRef.FullReference()).
		Msg("adding image to manifest")

	// If source version is "latest", prompt user to select from available tags
	if sourceRef.Version == "latest" {
		selectedTag, err := promptTagSelection(ctx, sourceRef.Domain, sourceRef.Name)
		if err != nil {
			return fmt.Errorf("failed to select tag: %w", err)
		}

		sourceRef.Version = selectedTag
		log.Info().Str("selected", selectedTag).Msg("tag selected")
	}

	// Get source registry credentials
	sourceSecrets, err := sdk.GetSecret(ctx, "op://Security (build)/deploy.docker.io.ro",
		[]string{"username", "password", "domain"})
	if err != nil {
		return fmt.Errorf("failed to retrieve source registry credentials: %w", err)
	}

	// Create plan and registry for accessing registry methods
	plan := sdk.NewPlan("add-helper")
	srcRegistry := plan.Registry(sourceRef.Domain).
		Username(sourceSecrets["username"]).
		Password(sourceSecrets["password"]).
		Build()

	// Get digest for the selected source tag
	sourceFullRef := sourceRef.FullReference()

	digest, err := srcRegistry.GetDigest(sourceFullRef)
	if err != nil {
		return fmt.Errorf("failed to get digest for %s: %w", sourceFullRef, err)
	}

	log.Info().
		Str("digest", digest).
		Msg("retrieved source digest")

	// Load existing manifest
	manifest, err := helpers2.LoadImages(manifestPath)
	if err != nil {
		return fmt.Errorf("failed to load manifest: %w", err)
	}

	// Check if image already exists (based on source domain+name and destination domain+name)
	for _, img := range manifest.Images {
		if img.Source.Domain == sourceRef.Domain &&
			img.Source.Name == sourceRef.Name &&
			img.Destination.Domain == destRef.Domain &&
			img.Destination.Name == destRef.Name {
			return fmt.Errorf("%w: from=%s/%s to=%s/%s",
				errImageAlreadyExists, sourceRef.Domain, sourceRef.Name, destRef.Domain, destRef.Name)
		}
	}

	// Create new image entry
	newImage := helpers2.ContainerImageConfig{
		Name: sourceRef.ShortName(),
		Source: helpers2.ImageConfig{
			Domain:  sourceRef.Domain,
			Name:    sourceRef.Name,
			Version: sourceRef.Version,
			Digest:  digest,
		},
		Destination: helpers2.ImageConfig{
			Domain:  destRef.Domain,
			Name:    destRef.Name,
			Version: destRef.Version,
			Digest:  "", // Will be filled after sync
		},
		Audit: helpers2.AuditConfig{
			Enabled:      true,
			IgnoreChecks: []string{},
		},
		Scan: helpers2.ScanConfig{
			Enabled: true,
			Severities: []helpers2.SeverityConfig{
				{
					Level:  "HIGH",
					Action: "FAIL",
				},
			},
		},
	}

	// Add to manifest
	manifest.Images = append(manifest.Images, newImage)

	// Save manifest before syncing (with empty destination digest)
	if err := helpers2.SaveImages(manifestPath, manifest); err != nil {
		return fmt.Errorf("failed to save manifest: %w", err)
	}

	log.Info().
		Str("name", newImage.Name).
		Msg("✓ Image added to manifest")

	// ===========================================
	// SYNC, AUDIT, AND SCAN THE IMAGE
	// ===========================================
	log.Info().
		Str("name", newImage.Name).
		Msg("syncing image to destination")

	// Get registry credentials
	sourceCreds, destCreds, err := helpers2.GetRegistryCredentials(ctx)
	if err != nil {
		return fmt.Errorf("failed to retrieve registry credentials: %w", err)
	}

	// Create sync plan
	syncPlan := sdk.NewPlan("add-sync-audit-scan")

	// Configure registries
	helpers2.ConfigureRegistries(syncPlan, sourceCreds, destCreds)

	// Create source image (using the digest we just fetched)
	sourceImage := sdk.NewImage(sourceRef.Name).
		Domain(sourceRef.Domain).
		Version(sourceRef.Version).
		Digest(digest).
		Build()

	// Create destination image
	destImage := sdk.NewImage(destRef.Name).
		Domain(destRef.Domain).
		Version(destRef.Version).
		Build()

	// Add sync operation
	syncedDestImage := syncPlan.Sync(newImage.Name + "-sync").
		Source(sourceImage).
		Destination(destImage).
		Build()

	// Add audit and scan operations
	img := &manifest.Images[len(manifest.Images)-1] // Reference to the newly added image
	helpers2.AddAuditAndScan(syncPlan, img, syncedDestImage)

	// Execute sync plan
	log.Info().Msg("executing sync, audit, and scan")

	if err := syncPlan.Execute(ctx); err != nil {
		return fmt.Errorf("sync plan execution failed: %w", err)
	}

	// Update manifest with destination digest
	manifest.Images[len(manifest.Images)-1].Destination.Digest = syncedDestImage.Digest()

	// Save manifest with destination digest
	if err := helpers2.SaveImages(manifestPath, manifest); err != nil {
		return fmt.Errorf("failed to save manifest with destination digest: %w", err)
	}

	log.Info().
		Str("name", newImage.Name).
		Str("source_digest", digest).
		Str("destination_digest", syncedDestImage.Digest()).
		Msg("✓ Image synced, audited, scanned, and manifest updated with destination digest")

	return nil
}

// promptTagSelection prompts the user to select a tag from the last 20 available tags.
func promptTagSelection(ctx context.Context, domain, name string) (string, error) {
	// Get registry credentials
	secrets, err := sdk.GetSecret(ctx, "op://Security (build)/deploy.docker.io.ro",
		[]string{"username", "password", "domain"})
	if err != nil {
		return "", fmt.Errorf("failed to retrieve registry credentials: %w", err)
	}

	// Create plan and registry for accessing registry methods
	plan := sdk.NewPlan("tag-selector-helper")
	reg := plan.Registry(domain).
		Username(secrets["username"]).
		Password(secrets["password"]).
		Build()

	// List all tags
	repository := domain + "/" + name

	allTags, err := reg.ListTags(repository)
	if err != nil {
		return "", fmt.Errorf("failed to list tags: %w", err)
	}

	if len(allTags) == 0 {
		return "", fmt.Errorf("%w: %s", errNoTagsFound, repository)
	}

	// Sort tags alphabetically (descending to get newest-ish first)
	sort.Sort(sort.Reverse(sort.StringSlice(allTags)))

	// Take last maxTagsToDisplay tags
	displayTags := allTags
	if len(allTags) > maxTagsToDisplay {
		displayTags = allTags[:maxTagsToDisplay]
	}

	// Prompt user to select
	prompt := promptui.Select{
		Label: "Select tag",
		Items: displayTags,
		Size:  maxTagsToDisplay,
	}

	_, result, err := prompt.Run()
	if err != nil {
		return "", fmt.Errorf("prompt failed: %w", err)
	}

	return result, nil
}
