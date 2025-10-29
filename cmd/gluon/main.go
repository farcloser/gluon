// Package main provides the Gluon CLI.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/rs/zerolog/log"
	"github.com/urfave/cli/v3"

	"github.com/farcloser/quark/sdk"

	"github.com/farcloser/gluon/plans/add"
	"github.com/farcloser/gluon/plans/outdated"
	"github.com/farcloser/gluon/plans/sync"
	"github.com/farcloser/gluon/plans/update"
)

const (
	manifestFlag        = "manifest"
	manifestFlagAlias   = "m"
	manifestFlagUsage   = "Path to images manifest file"
	manifestFlagDefault = "images.json"
)

var errPlanFileNotFound = errors.New("plan file not found")

func main() {
	ctx := context.Background()
	sdk.ConfigureDefaultLogger(ctx)

	cmd := &cli.Command{
		Name:    "gluon",
		Usage:   "Image management utility",
		Version: "0.1.0",
		Commands: []*cli.Command{
			{
				Name:  "add",
				Usage: "Add a new image to the manifest",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:     "from",
						Usage:    "Source image reference (e.g., debian, library/debian, ghcr.io/foo/bar:v1.0)",
						Required: true,
					},
					&cli.StringFlag{
						Name:     "to",
						Usage:    "Destination image reference (e.g., debian, library/debian, ghcr.io/foo/bar:v1.0)",
						Required: true,
					},
					&cli.StringFlag{
						Name:    manifestFlag,
						Aliases: []string{manifestFlagAlias},
						Usage:   manifestFlagUsage,
						Value:   manifestFlagDefault,
					},
				},
				Action: addCommand,
			},
			{
				Name:  "outdated",
				Usage: "Check for outdated images in the manifest",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:    manifestFlag,
						Aliases: []string{manifestFlagAlias},
						Usage:   manifestFlagUsage,
						Value:   manifestFlagDefault,
					},
				},
				Action: outdatedCommand,
			},
			{
				Name:  "update",
				Usage: "Update images to latest versions and sync to GHCR",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:    manifestFlag,
						Aliases: []string{manifestFlagAlias},
						Usage:   manifestFlagUsage,
						Value:   manifestFlagDefault,
					},
					&cli.BoolFlag{
						Name:    "force",
						Aliases: []string{"f"},
						Usage:   "Force update even if current digest doesn't match current version (tag mutation detected)",
					},
				},
				Action: updateCommand,
			},
			{
				Name:  "sync",
				Usage: "Sync images from source to destination, audit, and scan",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:    manifestFlag,
						Aliases: []string{manifestFlagAlias},
						Usage:   manifestFlagUsage,
						Value:   manifestFlagDefault,
					},
				},
				Action: syncCommand,
			},
			{
				Name:  "build",
				Usage: "Execute a plan file",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:     "plan",
						Aliases:  []string{"p"},
						Usage:    "Path to plan file",
						Required: true,
					},
				},
				Action: buildCommand,
			},
		},
	}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		log.Fatal().Err(err).Msg("command failed")
	}
}

func outdatedCommand(ctx context.Context, cmd *cli.Command) error {
	manifestPath := cmd.String(manifestFlag)

	log.Info().Str("manifest", manifestPath).Msg("checking for outdated images")

	//nolint:wrapcheck
	return outdated.Execute(ctx, manifestPath)
}

func updateCommand(ctx context.Context, cmd *cli.Command) error {
	manifestPath := cmd.String(manifestFlag)
	force := cmd.Bool("force")

	log.Info().
		Str("manifest", manifestPath).
		Bool("force", force).
		Msg("updating images")

	//nolint:wrapcheck
	return update.Execute(ctx, manifestPath, force)
}

func syncCommand(ctx context.Context, cmd *cli.Command) error {
	manifestPath := cmd.String(manifestFlag)

	log.Info().Str("manifest", manifestPath).Msg("syncing images")

	//nolint:wrapcheck
	return sync.Execute(ctx, manifestPath)
}

func addCommand(ctx context.Context, cmd *cli.Command) error {
	fromRef := cmd.String("from")
	toRef := cmd.String("to")
	manifestPath := cmd.String(manifestFlag)

	log.Info().
		Str("from", fromRef).
		Str("to", toRef).
		Str("manifest", manifestPath).
		Msg("adding image")

	//nolint:wrapcheck
	return add.Execute(ctx, manifestPath, fromRef, toRef)
}

func buildCommand(_ context.Context, cmd *cli.Command) error {
	planPath := cmd.String("plan")

	// Determine if planPath is a directory or file
	stat, err := os.Stat(planPath)
	if err != nil {
		return fmt.Errorf("%w: %s", errPlanFileNotFound, planPath)
	}

	var (
		planDir string
		args    []string
	)

	if stat.IsDir() {
		// Directory: go run .
		planDir = planPath
		args = []string{"run", "."}
	} else {
		// File: go run basename
		planDir = filepath.Dir(planPath)
		args = []string{"run", filepath.Base(planPath)}
	}

	// #nosec G204 -- args constructed from validated plan path, executing go run is intentional
	execCmd := exec.Command("go", args...)
	execCmd.Stdout = os.Stdout
	execCmd.Stderr = os.Stderr
	execCmd.Env = os.Environ()
	execCmd.Dir = planDir

	log.Info().Str("plan", planPath).Msg("executing plan")

	if err := execCmd.Run(); err != nil {
		return fmt.Errorf("plan execution failed: %w", err)
	}

	return nil
}
