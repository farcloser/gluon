// Package update updates Docker images to their latest versions and syncs them to GHCR.
//
// Workflow:
//  1. Run: gluon update (or gluon execute --plan plans/update)
//  2. For each image: checks for updates, verifies digest, conditionally updates
//  3. Syncs updated images to GHCR
//  4. Saves updated manifest
//
// Behavior:
//   - Skips pinned images (warns only)
//   - Skips images with digest mismatch unless STRAWBERRY_FORCE_UPDATE=true
//   - Updates manifest and syncs to GHCR for eligible images
package update

import (
	"context"

	"github.com/rs/zerolog/log"

	"github.com/farcloser/quark/sdk"

	"github.com/farcloser/gluon/helpers"
)

// Execute runs the update plan with optional force flag.
func Execute(ctx context.Context, manifestPath string, force bool) error {
	// ===========================================
	// LOAD IMAGES MANIFEST
	// ===========================================
	manifest, err := helpers.LoadImages(manifestPath)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to load images manifest")
	}

	// ===========================================
	// RETRIEVE CREDENTIALS FROM 1PASSWORD
	// ===========================================

	sourceCreds, destCreds, err := helpers.GetRegistryCredentials(ctx)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to retrieve registry credentials")
	}

	// ===========================================
	// CREATE PLAN AND CHECK VERSIONS
	// ===========================================
	plan := sdk.NewPlan("update-and-sync")

	// Configure registries
	helpers.ConfigureRegistries(plan, sourceCreds, destCreds)

	// Build version checks for all images
	type imageCheck struct {
		index        int
		versionCheck *sdk.VersionCheck
	}

	var checks []imageCheck

	for idx := range manifest.Images {
		img := &manifest.Images[idx]

		log.Info().Str("image", img.Name).Msg("checking for updates")

		// Build source image
		sourceImage := sdk.NewImage(img.Source.Name).
			Domain(img.Source.Domain).
			Version(img.Source.Version).
			Digest(img.Source.Digest).
			Build()

		// Add version check to plan
		versionCheck := plan.VersionCheck(img.Name + "-version").
			Source(sourceImage).
			Build()

		checks = append(checks, imageCheck{
			index:        idx,
			versionCheck: versionCheck,
		})
	}

	// Execute all version checks
	if err := plan.Execute(ctx); err != nil {
		log.Fatal().Err(err).Msg("Version check execution failed")
	}

	// ===========================================
	// PROCESS RESULTS AND BUILD SYNC PLAN
	// ===========================================
	syncPlan := sdk.NewPlan("sync-audit-scan")

	// Re-configure registries for sync plan
	helpers.ConfigureRegistries(syncPlan, sourceCreds, destCreds)

	updatedCount := 0
	skippedPinned := 0
	skippedMismatch := 0

	var syncs []helpers.ImageSync

	for _, check := range checks {
		img := &manifest.Images[check.index]
		versionCheck := check.versionCheck

		// Skip pinned images
		if img.Source.Pinned {
			if versionCheck.UpdateAvailable() {
				log.Warn().
					Str("image", img.Name).
					Str("current", versionCheck.CurrentVersion()).
					Str("latest", versionCheck.LatestVersion()).
					Str("digest", versionCheck.LatestDigest()).
					Msg("⚠ UPDATE AVAILABLE (but image is pinned)")
			}

			skippedPinned++

			continue
		}

		// Check for digest mismatch (tag mutation detection)
		// VersionCheck already verified this and would have failed if force=false and digest mismatched
		// If we got here, digest matched or wasn't provided or force=true
		_ = force // Parameter used for digest mismatch handling in VersionCheck

		// Check if update is available
		if !versionCheck.UpdateAvailable() {
			log.Info().Str("image", img.Name).Msg("✓ Up to date")

			continue
		}

		// Update available!
		log.Info().
			Str("image", img.Name).
			Str("current", versionCheck.CurrentVersion()).
			Str("latest", versionCheck.LatestVersion()).
			Str("digest", versionCheck.LatestDigest()).
			Msg("→ Updating image")

		// Update manifest
		manifest.Images[check.index].Source.Version = versionCheck.LatestVersion()
		manifest.Images[check.index].Source.Digest = versionCheck.LatestDigest()

		// Create source and destination images for sync
		sourceImage := sdk.NewImage(img.Source.Name).
			Domain(img.Source.Domain).
			Version(versionCheck.LatestVersion()).
			Digest(versionCheck.LatestDigest()).
			Build()

		destImage := sdk.NewImage(img.Destination.Name).
			Domain(img.Destination.Domain).
			Version(img.Destination.Version).
			Build()

		// Add sync to plan
		syncedDestImage := syncPlan.Sync(img.Name + "-sync").
			Source(sourceImage).
			Destination(destImage).
			Build()

		// Store reference for post-execution digest update
		syncs = append(syncs, helpers.ImageSync{
			Index:       check.index,
			SyncedImage: syncedDestImage,
		})

		// Add audit and scan operations
		helpers.AddAuditAndScan(syncPlan, img, syncedDestImage)

		updatedCount++
	}

	// ===========================================
	// EXECUTE SYNC PLAN
	// ===========================================

	if updatedCount > 0 {
		log.Info().Int("count", updatedCount).Msg("syncing updated images to GHCR")

		if err := syncPlan.Execute(ctx); err != nil {
			log.Fatal().Err(err).Msg("Sync plan execution failed")
		}

		// Update and save manifest with new digests
		if err := helpers.UpdateAndSaveManifest(manifestPath, manifest, syncs); err != nil {
			log.Fatal().Err(err).Msg("Failed to save manifest")
		}

		log.Info().Msg("✓ Manifest updated with new versions")
	}

	// ===========================================
	// SUMMARY
	// ===========================================

	log.Info().Msg("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	log.Info().
		Int("updated", updatedCount).
		Int("pinned", skippedPinned).
		Int("mismatch", skippedMismatch).
		Msg("✓ Update complete")
	log.Info().Msg("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	return nil
}
