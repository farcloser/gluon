// Package sync syncs container images from source to destination registry with audit and scan.
//
// Workflow:
//  1. Run: gluon sync
//  2. For each image in images.json:
//     - Sync from source to destination
//     - Run Dockle audit
//     - Run Trivy scan
//  3. Update images.json with destination digests
//
// Behavior:
//   - Syncs all images unconditionally
//   - Audits and scans destination images
//   - Updates manifest with destination digests
package sync

import (
	"context"

	"github.com/rs/zerolog/log"

	"github.com/farcloser/quark/sdk"

	"github.com/farcloser/gluon/helpers"
)

// Execute runs the sync plan.
func Execute(ctx context.Context, manifestPath string) error {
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
	// CREATE PLAN
	// ===========================================
	plan := sdk.NewPlan("sync-audit-scan")

	// Configure registries
	helpers.ConfigureRegistries(plan, sourceCreds, destCreds)

	// ===========================================
	// BUILD OPERATIONS FOR EACH IMAGE
	// ===========================================

	// Track synced images for post-execution digest update
	var syncs []helpers.ImageSync

	for idx := range manifest.Images {
		img := &manifest.Images[idx]

		log.Info().Str("image", img.Name).Msg("processing image")

		// Build source image
		sourceImage := sdk.NewImage(img.Source.Name).
			Domain(img.Source.Domain).
			Version(img.Source.Version).
			Digest(img.Source.Digest).
			Build()

		// Build destination image
		destImage := sdk.NewImage(img.Destination.Name).
			Domain(img.Destination.Domain).
			Version(img.Destination.Version).
			Build()

		// Sync operation
		syncedImage := plan.Sync(img.Name + "-sync").
			Source(sourceImage).
			Destination(destImage).
			Build()

		// Store reference for post-execution digest update
		syncs = append(syncs, helpers.ImageSync{
			Index:       idx,
			SyncedImage: syncedImage,
		})

		// Add audit and scan operations
		helpers.AddAuditAndScan(plan, img, syncedImage)
	}

	// ===========================================
	// EXECUTE PLAN
	// ===========================================

	log.Info().Int("images", len(manifest.Images)).Msg("executing sync plan")

	if err := plan.Execute(ctx); err != nil {
		log.Fatal().Err(err).Msg("Plan execution failed")
	}

	// ===========================================
	// UPDATE AND SAVE MANIFEST
	// ===========================================

	if err := helpers.UpdateAndSaveManifest(manifestPath, manifest, syncs); err != nil {
		log.Fatal().Err(err).Msg("Failed to save manifest")
	}

	log.Info().Msg("✓ Sync complete")

	return nil
}
