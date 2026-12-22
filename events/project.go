package events

import (
	"context"
	"fmt"

	laravel "go.laravel.com"
	"go.laravel.com/broadcast"
	"go.laravel.com/db"
)

func ProjectChanged(ctx context.Context, projectID, version int64) error {
	return db.AfterCommit(ctx, func(ctx context.Context) error {
		channel := broadcast.Private(fmt.Sprintf("projects.%d", projectID))
		if err := broadcast.SendNow(broadcast.ToOthers(ctx), channel, "project.changed", map[string]int64{"version": version}); err != nil {
			laravel.Report(ctx, fmt.Errorf("broadcast project %d version %d: %w", projectID, version, err))
		}
		return nil
	})
}
