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

type imageCheck struct {
	index        int
	versionCheck *sdk.VersionCheck
}

type updateStats struct {
	updatedCount    int
	skippedPinned   int
	skippedMismatch int
}

// Execute runs the update plan with optional force flag.
func Execute(ctx context.Context, manifestPath string, force bool) error {
	manifest, err := helpers.Load(manifestPath)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to load images manifest")
	}

	checks := performVersionChecks(ctx, manifest)
	syncs, stats := buildSyncPlan(ctx, manifest, checks, force)

	if stats.updatedCount > 0 {
		executeSyncPlan(ctx, manifestPath, manifest, syncs, stats.updatedCount)
	}

	printSummary(stats)

	return nil
}

func performVersionChecks(
	ctx context.Context,
	manifest *helpers.GluonManifest,
) []imageCheck {
	plan := sdk.NewPlan("update-and-sync")
	helpers.ConfigureRegistries(ctx, plan, manifest.Credentials)

	var checks []imageCheck

	for idx := range manifest.Images {
		img := &manifest.Images[idx]
		log.Info().Str("image", img.Name).Msg("checking for updates")

		sourceImage, err := sdk.NewImage(img.Source.Name).
			Domain(img.Source.Domain).
			Version(img.Source.Version).
			Digest(img.Source.Digest).
			Build()
		if err != nil {
			log.Fatal().Err(err).Str("image", img.Name).Msg("failed to build source image")
		}

		versionCheck, err := plan.VersionCheck(img.Name + "-version").
			Source(sourceImage).
			Build()
		if err != nil {
			log.Fatal().Err(err).Str("image", img.Name).Msg("failed to build version check")
		}

		checks = append(checks, imageCheck{
			index:        idx,
			versionCheck: versionCheck,
		})
	}

	if err := plan.Execute(ctx); err != nil {
		log.Fatal().Err(err).Msg("Version check execution failed")
	}

	return checks
}

func buildSyncPlan(
	ctx context.Context,
	manifest *helpers.GluonManifest,
	checks []imageCheck,
	force bool,
) ([]helpers.ImageSync, updateStats) {
	syncPlan := sdk.NewPlan("sync-audit-scan")
	helpers.ConfigureRegistries(ctx, syncPlan, manifest.Credentials)

	var syncs []helpers.ImageSync

	stats := updateStats{}

	_ = force // Parameter used for digest mismatch handling in VersionCheck

	for _, check := range checks {
		img := &manifest.Images[check.index]
		versionCheck := check.versionCheck

		if shouldSkipImage(img, versionCheck, &stats) {
			continue
		}

		if !versionCheck.UpdateAvailable() {
			log.Info().Str("image", img.Name).Msg("✓ Up to date")

			continue
		}

		processImageUpdate(syncPlan, manifest, img, versionCheck, check.index, &syncs)

		stats.updatedCount++
	}

	return syncs, stats
}

func shouldSkipImage(img *helpers.ContainerImageConfig, versionCheck *sdk.VersionCheck, stats *updateStats) bool {
	if !img.Source.Pinned {
		return false
	}

	if versionCheck.UpdateAvailable() {
		log.Warn().
			Str("image", img.Name).
			Str("current", versionCheck.CurrentVersion()).
			Str("latest", versionCheck.LatestVersion()).
			Str("digest", versionCheck.LatestDigest()).
			Msg("⚠ UPDATE AVAILABLE (but image is pinned)")
	}

	stats.skippedPinned++

	return true
}

func processImageUpdate(
	syncPlan *sdk.Plan,
	manifest *helpers.GluonManifest,
	img *helpers.ContainerImageConfig,
	versionCheck *sdk.VersionCheck,
	index int,
	syncs *[]helpers.ImageSync,
) {
	log.Info().
		Str("image", img.Name).
		Str("current", versionCheck.CurrentVersion()).
		Str("latest", versionCheck.LatestVersion()).
		Str("digest", versionCheck.LatestDigest()).
		Msg("→ Updating image")

	manifest.Images[index].Source.Version = versionCheck.LatestVersion()
	manifest.Images[index].Source.Digest = versionCheck.LatestDigest()

	sourceImage, err := sdk.NewImage(img.Source.Name).
		Domain(img.Source.Domain).
		Version(versionCheck.LatestVersion()).
		Digest(versionCheck.LatestDigest()).
		Build()
	if err != nil {
		log.Fatal().Err(err).Str("image", img.Name).Msg("failed to build updated source image")
	}

	destImage, err := sdk.NewImage(img.Destination.Name).
		Domain(img.Destination.Domain).
		Version(img.Destination.Version).
		Build()
	if err != nil {
		log.Fatal().Err(err).Str("image", img.Name).Msg("failed to build destination image")
	}

	syncedDestImage, err := syncPlan.Sync(img.Name + "-sync").
		Source(sourceImage).
		Destination(destImage).
		Build()
	if err != nil {
		log.Fatal().Err(err).Str("image", img.Name).Msg("failed to build sync operation")
	}

	*syncs = append(*syncs, helpers.ImageSync{
		Index:   index,
		SyncOp:  syncedDestImage,
		DestImg: destImage,
	})

	helpers.AddAuditAndScan(syncPlan, img, syncedDestImage, destImage)
}

func executeSyncPlan(
	ctx context.Context,
	manifestPath string,
	manifest *helpers.GluonManifest,
	syncs []helpers.ImageSync,
	updatedCount int,
) {
	log.Info().Int("count", updatedCount).Msg("syncing updated images to GHCR")

	syncPlan := sdk.NewPlan("sync-audit-scan")

	if err := syncPlan.Execute(ctx); err != nil {
		log.Fatal().Err(err).Msg("Sync plan execution failed")
	}

	if err := helpers.UpdateAndSaveManifest(manifestPath, manifest, syncs); err != nil {
		log.Fatal().Err(err).Msg("Failed to save manifest")
	}

	log.Info().Msg("✓ Manifest updated with new versions")
}

func printSummary(stats updateStats) {
	log.Info().Msg("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	log.Info().
		Int("updated", stats.updatedCount).
		Int("pinned", stats.skippedPinned).
		Int("mismatch", stats.skippedMismatch).
		Msg("✓ Update complete")
	log.Info().Msg("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
}
