package helpers

import (
	"context"
	"fmt"

	"github.com/rs/zerolog/log"

	"github.com/farcloser/quark/sdk"
)

// Credentials holds registry credentials.
type Credentials struct {
	Username string
	Password string
	Domain   string
}

// GetRegistryCredentials retrieves credentials from 1Password for both source and destination registries.
// Returns source credentials, destination credentials, and error.
func GetRegistryCredentials(ctx context.Context) (source, destination *Credentials, err error) {
	// Retrieve Docker Hub credentials (source)
	sourceSecrets, err := sdk.GetSecret(ctx, "op://Security (build)/deploy.docker.io.ro",
		[]string{"username", "password", "domain"})
	if err != nil {
		return nil, nil, fmt.Errorf("failed to retrieve source registry credentials: %w", err)
	}

	sourceCreds := &Credentials{
		Username: sourceSecrets["username"],
		Password: sourceSecrets["password"],
		Domain:   sourceSecrets["domain"],
	}

	// Retrieve GHCR credentials (destination)
	destSecrets, err := sdk.GetSecret(ctx, "op://Security (build)/deploy.registry.rw",
		[]string{"username", "password", "domain"})
	if err != nil {
		return nil, nil, fmt.Errorf("failed to retrieve destination registry credentials: %w", err)
	}

	destCreds := &Credentials{
		Username: destSecrets["username"],
		Password: destSecrets["password"],
		Domain:   destSecrets["domain"],
	}

	return sourceCreds, destCreds, nil
}

// ConfigureRegistries configures source and destination registries on a plan.
func ConfigureRegistries(plan *sdk.Plan, sourceCreds, destCreds *Credentials) {
	plan.Registry(sourceCreds.Domain).
		Username(sourceCreds.Username).
		Password(sourceCreds.Password).
		Build()

	plan.Registry(destCreds.Domain).
		Username(destCreds.Username).
		Password(destCreds.Password).
		Build()
}

// AddAuditAndScan adds audit and scan operations to a plan based on image configuration.
func AddAuditAndScan(plan *sdk.Plan, img *ContainerImageConfig, syncedImage *sdk.Image) {
	// Audit operation (if enabled)
	if img.Audit.Enabled {
		auditOp := plan.Audit(img.Name + "-audit").
			Source(syncedImage).
			IgnoreChecks(img.Audit.IgnoreChecks...)

		auditOp.Build()
	}

	// Scan operation (if enabled)
	if img.Scan.Enabled {
		scanOp := plan.Scan(img.Name + "-scan").
			Source(syncedImage)

		for _, sev := range img.Scan.Severities {
			action := sdk.ActionWarn
			if sev.Action == "FAIL" {
				action = sdk.ActionError
			}

			scanOp = scanOp.Severity(sev.Level, action)
		}

		scanOp.Build()
	}
}

// ImageSync tracks a synced image for digest update.
type ImageSync struct {
	Index       int
	SyncedImage *sdk.Image
}

// UpdateAndSaveManifest updates destination digests in the manifest and saves it.
func UpdateAndSaveManifest(manifestPath string, manifest *ImagesManifest, syncs []ImageSync) error {
	// Update destination digests
	for _, sync := range syncs {
		manifest.Images[sync.Index].Destination.Digest = sync.SyncedImage.Digest()
	}

	// Save manifest
	if err := SaveImages(manifestPath, manifest); err != nil {
		return fmt.Errorf("failed to save manifest: %w", err)
	}

	log.Info().Msg("✓ Manifest updated with destination digests")

	return nil
}
