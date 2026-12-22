package feature_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/str"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/tests"
)

func TestConcurrentUpdatesAndAnswers(t *testing.T) {
	client := tests.New(t)
	// Use independent connections on Laravel's disposable database, outside its rollback transaction.
	pool, err := db.Open(db.Config{URL: config.From(client.Context()).Database.URL}, postgres.Driver)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(pool.Context(client.Context()), 15*time.Second)
	defer cancel()
	email := str.Random(16) + "@example.test"
	userID, err := db.Table("users").InsertGetID(ctx, db.Values{"email": email, "name": "Editor"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		for _, query := range []string{
			"delete from projects where owner_id in (select id from users where email=?)",
			"delete from users where email=?",
		} {
			if _, err := db.Exec(ctx, query, email); err != nil {
				t.Error(err)
			}
		}
	}()
	initial, err := actions.CreateProject(ctx, userID, "", true)
	if err != nil {
		t.Fatal(err)
	}
	p := initial.Project
	race := func(req actions.Request) actions.Result {
		t.Helper()
		var errs [2]error
		var group sync.WaitGroup
		var saved [2]actions.Result
		for i := range saved {
			group.Go(func() { saved[i], errs[i] = actions.UpdateProject(ctx, userID, p.ID, req) })
		}
		group.Wait()
		var conflict *web.Error
		if (errs[0] == nil) == (errs[1] == nil) || !errors.As(errors.Join(errs[:]...), &conflict) || conflict.StatusCode() != 409 {
			t.Fatalf("expected one commit and one conflict, got %v", errs)
		}
		if errs[0] == nil {
			return saved[0]
		}
		return saved[1]
	}
	race(actions.Request{Version: 1, Operation: models.Operation{Action: "status", ItemID: &p.Items[0].ID, Status: "done"}})
	asked, err := actions.UpdateProject(ctx, userID, p.ID, actions.Request{Version: 2, Operation: models.Operation{Action: "rule", Text: "Keep it private."}})
	if err != nil {
		t.Fatal(err)
	}
	resolved := race(actions.Request{Version: 3, Operation: models.Operation{Action: "resolve"}, QuestionID: &asked.Project.Questions[0].ID, Accept: true})
	if len(resolved.Project.Decisions) != 1 || len(resolved.Project.Questions) != 0 || resolved.Project.Version != 4 {
		t.Fatal("the answer was not applied exactly once")
	}
}
