// Package outdated checks for outdated Docker images by comparing current versions with latest available.
//
// Workflow:
//  1. Run: gluon outdated (or gluon execute --plan plans/outdated)
//  2. Checks each source image in gluon.json for version updates
//
// Images checked:
//   - timberio/vector (Docker Hub)
//   - caddy (Docker Hub)
//   - 1password/scim (Docker Hub)
//   - redis (Docker Hub)
//   - node (Docker Hub)
//   - golang (Docker Hub)
//   - grafana/alloy (Docker Hub)
package outdated

import (
	"context"

	"github.com/rs/zerolog/log"

	"github.com/farcloser/quark/sdk"

	"github.com/farcloser/gluon/helpers"
)

// Execute runs the outdated check plan.
func Execute(ctx context.Context, manifestPath string) error {
	manifest, err := helpers.Load(manifestPath)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to load images manifest")
	}

	plan := sdk.NewPlan("outdated-check")

	helpers.ConfigureRegistries(ctx, plan, manifest.Credentials)

	for _, img := range manifest.Images {
		// Build source image with domain, version, and digest
		sourceImage, err := sdk.NewImage(img.Source.Name).
			Domain(img.Source.Domain).
			Version(img.Source.Version).
			Digest(img.Source.Digest).
			Build()
		if err != nil {
			log.Fatal().Err(err).Str("image", img.Name).Msg("failed to build source image")
		}

		// Version check - will show warnings if updates available
		_, err = plan.VersionCheck("Version-check").
			Source(sourceImage).
			Build()
		if err != nil {
			log.Fatal().Err(err).Str("image", img.Name).Msg("failed to build version check")
		}
	}

	if err := plan.Execute(ctx); err != nil {
		log.Fatal().Err(err).Msg("Plan execution failed")
	}

	log.Info().Msg("✓ Outdated check complete")

	return nil
}
