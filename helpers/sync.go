package helpers

import (
	"fmt"

	"github.com/rs/zerolog/log"

	"github.com/farcloser/quark/sdk"
)

// AddAuditAndScan adds audit and scan operations to a plan based on image configuration.
func AddAuditAndScan(plan *sdk.Plan, img *ContainerImageConfig, _ *sdk.Sync, destImage *sdk.Image) {
	// Audit operation (if enabled)
	if img.Audit.Enabled {
		auditOp, err := plan.Audit(img.Name + "-audit").
			Source(destImage).
			IgnoreChecks(img.Audit.IgnoreChecks...).
			Build()
		if err != nil {
			log.Fatal().Err(err).Str("image", img.Name).Msg("failed to build audit operation")
		}

		_ = auditOp
	}

	// Scan operation (if enabled)
	if img.Scan.Enabled {
		scanOp := plan.Scan(img.Name + "-scan").
			Source(destImage)

		for _, sev := range img.Scan.Severities {
			scanOp = scanOp.Severity(sev.Level, sev.Action)
		}

		_, err := scanOp.Build()
		if err != nil {
			log.Fatal().Err(err).Str("image", img.Name).Msg("failed to build scan operation")
		}
	}
}

// ImageSync tracks a synced image for digest update.
type ImageSync struct {
	Index   int
	SyncOp  *sdk.Sync
	DestImg *sdk.Image
}

// UpdateAndSaveManifest updates destination digests in the manifest and saves it.
func UpdateAndSaveManifest(manifestPath string, manifest *GluonManifest, syncs []ImageSync) error {
	// Update destination digests
	for _, sync := range syncs {
		manifest.Images[sync.Index].Destination.Digest = sync.DestImg.Digest()
	}

	// Save manifest
	if err := Save(manifestPath, manifest); err != nil {
		return fmt.Errorf("failed to save manifest: %w", err)
	}

	log.Info().Msg("✓ Manifest updated with destination digests")

	return nil
}
