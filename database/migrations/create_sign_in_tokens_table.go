package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func CreateSignInTokensTable(ctx context.Context) error {
	return schema.Create(ctx, "sign_in_tokens", func(table *schema.Blueprint) {
		table.ID()
		table.String("email")
		table.String("token_hash").Length(64).Unique()
		table.ForeignID("project_id").Nullable().Constrained().CascadeOnDelete()
		table.TimestampTZ("expires_at").Index()
		table.TimestampTZ("used_at").Nullable()
		table.TimestampTZ("created_at")
		table.Index("project_id", "email")
	})
}
