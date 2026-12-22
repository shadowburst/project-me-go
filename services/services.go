package services

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/config"
)

type Services struct {
	PlannerReasoning string
	PlannerMaxTokens int
}

func New(env *config.Env, app *laravel.App) Services {
	return Services{
		PlannerReasoning: env.String("OPENAI_REASONING_EFFORT", "low"),
		PlannerMaxTokens: env.Int("OPENAI_MAX_OUTPUT_TOKENS", 6000),
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
