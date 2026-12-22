package feature_test

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/broadcast"
	"go.laravel.com/broadcasttest"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/events"
	"app/tests"
)

func TestProjectChannelRequiresCurrentMembership(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"BROADCAST_CONNECTION": "reverb",
		"REVERB_APP_ID":        "test",
		"REVERB_APP_KEY":       "test-key",
		"REVERB_APP_SECRET":    "test-secret",
		"REVERB_HOST":          "localhost",
		"REVERB_PORT":          "8080",
		"REVERB_SCHEME":        "http",
	}))
	ctx := client.Context()
	owner := client.Create(factories.User)
	editor := client.Create(factories.User)
	id, err := db.Table("projects").InsertGetID(ctx, db.Values{
		"owner_id": owner.ID, "name": "Private", "key": "private",
	})
	if err != nil {
		t.Fatal(err)
	}

	const endpoint = "/broadcasting/auth"
	form := url.Values{"socket_id": {"123.456"}, "channel_name": {fmt.Sprintf("private-projects.%d", id)}}
	signed := func(auth string) bool { return strings.HasPrefix(auth, "test-key:") }
	client.Post(endpoint, form).AssertForbidden()
	client.ActingAs(&owner).Post(endpoint, form).AssertOK().AssertJSONPathWhere("auth", signed)
	client.ActingAs(&editor).Post(endpoint, form).AssertForbidden()
	if err := db.Table("project_user").Insert(ctx, db.Values{"project_id": id, "user_id": editor.ID}); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&editor).Post(endpoint, form).AssertOK().AssertJSONPathWhere("auth", signed)
	if _, err := db.Table("project_user").WhereEq("project_id", id).WhereEq("user_id", editor.ID).Delete(ctx); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&editor).Post(endpoint, form).AssertForbidden()
	form.Set("channel_name", "private-projects.bad")
	client.ActingAs(&owner).Post(endpoint, form).AssertForbidden()
}

func TestProjectChangedPublishesOnlyCommittedVersionsToOtherSockets(t *testing.T) {
	client := tests.New(t)
	sent := broadcasttest.New(client)
	ctx := broadcast.WithRequestSocket(client.Context(), "123.456")
	rollback := errors.New("rollback")
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := events.ProjectChanged(ctx, 42, 7); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("expected rollback, got %v", err)
	}
	sent.AssertNothingBroadcasted()

	err = db.Transaction(ctx, func(ctx context.Context) error {
		err := events.ProjectChanged(ctx, 42, 8)
		sent.AssertNothingBroadcasted()
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	messages := sent.Broadcasts()
	if len(messages) != 1 {
		t.Fatalf("got %d broadcasts, want 1", len(messages))
	}
	b := messages[0]
	if b.Name != "project.changed" || len(b.Channels) != 1 || b.Channels[0].String() != "private-projects.42" ||
		b.Socket != "123.456" || string(b.Data) != `{"version":8}` {
		t.Fatalf("unexpected project broadcast: %+v", b)
	}
}

type unavailableReverb struct{ err error }

func (r unavailableReverb) Publish(context.Context, broadcast.Message) error { return r.err }

func TestProjectBroadcastFailureIsReportedWithoutStoppingCommitCallbacks(t *testing.T) {
	client := tests.New(t)
	offline := errors.New("Reverb unavailable")
	broadcast.From(client.Context()).Fake(unavailableReverb{offline})
	continued := false
	err := db.Transaction(client.Context(), func(ctx context.Context) error {
		if err := events.ProjectChanged(ctx, 42, 8); err != nil {
			return err
		}
		return db.AfterCommit(ctx, func(context.Context) error {
			continued = true
			return nil
		})
	})
	if err != nil || !continued {
		t.Fatalf("commit error: %v, next callback ran: %v", err, continued)
	}
	client.AssertReported(offline)
}
