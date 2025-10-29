// Package outdated checks for outdated Docker images by comparing current versions with latest available.
//
// Workflow:
//  1. Run: gluon outdated (or gluon execute --plan plans/outdated)
//  2. Checks each source image in images.json for version updates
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

	// Retrieve Docker Hub credentials using bulk method
	sourceCredentials, err := sdk.GetSecret(ctx, "op://Security (build)/deploy.docker.io.ro",
		[]string{"username", "password", "domain"})
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to retrieve Docker Hub credentials from 1Password")
	}

	plan := sdk.NewPlan("outdated-check")

	// ===========================================
	// REGISTRY CONFIGURATION
	// ===========================================

	// Configure Docker Hub registry from credentials
	plan.Registry(sourceCredentials["domain"]).
		Username(sourceCredentials["username"]).
		Password(sourceCredentials["password"]).
		Build()

	// ===========================================
	// PROCESS EACH IMAGE - VERSION CHECKS
	// ===========================================

	for _, img := range manifest.Images {
		// Build source image with domain, version, and digest
		sourceImage := sdk.NewImage(img.Source.Name).
			Domain(img.Source.Domain).
			Version(img.Source.Version).
			Digest(img.Source.Digest).
			Build()

		// Version check - will show warnings if updates available
		plan.VersionCheck(img.Name).
			Source(sourceImage).
			Build()
	}

	// ===========================================
	// EXECUTE PLAN
	// ===========================================

	if err := plan.Execute(ctx); err != nil {
		log.Fatal().Err(err).Msg("Plan execution failed")
	}

	log.Info().Msg("✓ Outdated check complete")

	return nil
}
