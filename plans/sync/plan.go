// Package sync syncs container images from source to destination registry with audit and scan.
//
// Workflow:
//  1. Run: gluon sync
//  2. For each image in gluon.json:
//     - Sync from source to destination
//     - Run Dockle audit
//     - Run Trivy scan
//  3. Update gluon.json with destination digests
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
	manifest, err := helpers.Load(manifestPath)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to load images manifest")
	}

	// ===========================================
	// CREATE PLAN AND CONFIGURE REGISTRIES
	// ===========================================
	plan := sdk.NewPlan("sync-audit-scan")

	// Retrieve credentials from 1Password and configure registries
	helpers.ConfigureRegistries(ctx, plan, manifest.Credentials)

	// ===========================================
	// BUILD OPERATIONS FOR EACH IMAGE
	// ===========================================

	// Track synced images for post-execution digest update
	var syncs []helpers.ImageSync

	for idx := range manifest.Images {
		img := &manifest.Images[idx]

		log.Info().Str("image", img.Name).Msg("processing image")

		// Build source image
		sourceImage, err := sdk.NewImage(img.Source.Name).
			Domain(img.Source.Domain).
			Version(img.Source.Version).
			Digest(img.Source.Digest).
			Build()
		if err != nil {
			log.Fatal().Err(err).Str("image", img.Name).Msg("failed to build source image")
		}

		// Build destination image
		destImage, err := sdk.NewImage(img.Destination.Name).
			Domain(img.Destination.Domain).
			Version(img.Destination.Version).
			Build()
		if err != nil {
			log.Fatal().Err(err).Str("image", img.Name).Msg("failed to build destination image")
		}

		// Sync operation
		syncedImage, err := plan.Sync(img.Name + "-sync").
			Source(sourceImage).
			Destination(destImage).
			Build()
		if err != nil {
			log.Fatal().Err(err).Str("image", img.Name).Msg("failed to build sync operation")
		}

		// Store reference for post-execution digest update
		syncs = append(syncs, helpers.ImageSync{
			Index:   idx,
			SyncOp:  syncedImage,
			DestImg: destImage,
		})

		// Add audit and scan operations
		helpers.AddAuditAndScan(plan, img, syncedImage, destImage)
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
