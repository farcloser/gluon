package helpers

import (
	"context"

	"github.com/rs/zerolog/log"

	"github.com/farcloser/quark/sdk"
)

// ConfigureRegistries retrieves credentials from 1Password and configures registries on the plan.
func ConfigureRegistries(ctx context.Context, plan *sdk.Plan, credentialRefs []string) {
	for _, ref := range credentialRefs {
		secrets, err := sdk.GetSecret(ctx, ref, []string{"username", "password", "domain"})
		if err != nil {
			log.Fatal().Err(err).Str("ref", ref).Msg("failed to retrieve credentials")
		}

		_, err = plan.Registry(secrets["domain"]).
			Username(secrets["username"]).
			Password(secrets["password"]).
			Build()
		if err != nil {
			log.Fatal().Err(err).Str("domain", secrets["domain"]).Msg("failed to build registry")
		}
	}
}
