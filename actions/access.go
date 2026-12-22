package actions

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"app/mails"
	"app/models"
)

var (
	ErrSelfInvite  = errors.New("You already own this project.")
	ErrRemoveOwner = errors.New("The owner cannot be removed.")
	ErrUnknownUser = errors.New("This user is not an editor of this project.")
)

func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func tokenHash(token string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(token)))
}

func IssueSignInLink(ctx context.Context, email string, projectID *int64) (string, error) {
	now := date.Now(ctx)
	expires := now.Add(15 * time.Minute)
	if projectID != nil {
		expires = now.Add(7 * 24 * time.Hour)
	}
	token := rand.Text()
	// Mail must use the configured origin, never an incoming Host header.
	app := config.From(ctx).App
	generator := urls.Generator{Root: app.URL, Key: app.Key}
	link, err := generator.TemporarySignedURLUntil("/login/"+token, expires, nil)
	if err != nil {
		return "", err
	}
	if _, err := db.Table("sign_in_tokens").WhereLt("expires_at", now.Add(-24*time.Hour)).Delete(ctx); err != nil {
		return "", err
	}
	err = db.Table("sign_in_tokens").Insert(ctx, db.Values{
		"email": NormalizeEmail(email), "token_hash": tokenHash(token), "project_id": projectID,
		"expires_at": expires, "created_at": now,
	})
	return link, err
}

func ValidSignInLink(ctx context.Context, token string) (bool, error) {
	return db.Table("sign_in_tokens").WhereEq("token_hash", tokenHash(token)).
		WhereNull("used_at").WhereGt("expires_at", date.Now(ctx)).Exists(ctx)
}

func account(ctx context.Context, email string) (models.User, error) {
	name, _, _ := strings.Cut(email, "@")
	user, _, err := model.FirstOrCreate[models.User](ctx, db.Values{"email": email}, db.Values{"name": name})
	return user, err
}

type SignIn struct {
	User      models.User
	ProjectID *int64
}

func ConsumeSignInLink(ctx context.Context, token string) (*SignIn, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (*SignIn, error) {
		now := date.Now(ctx)
		type claim struct {
			Email     string
			ProjectID *int64
		}
		link, err := db.SelectOne[claim](ctx, `update sign_in_tokens set used_at = ?
			where token_hash = ? and used_at is null and expires_at > ? returning email, project_id`, now, tokenHash(token), now)
		if db.IsNotFound(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		user, err := account(ctx, link.Email)
		if err != nil {
			return nil, err
		}
		if user.EmailVerifiedAt == nil {
			if err := model.Update(ctx, &user, db.Values{"email_verified_at": now}); err != nil {
				return nil, err
			}
		}
		if link.ProjectID != nil {
			member, err := models.IsMember(ctx, *link.ProjectID, user.ID)
			if err != nil {
				return nil, err
			}
			if !member {
				return nil, nil
			}
		}
		return &SignIn{User: user, ProjectID: link.ProjectID}, nil
	})
}

func InviteToProject(ctx context.Context, actor *models.User, projectID int64, email string) (models.Map, mails.SignInLink, error) {
	email = NormalizeEmail(email)
	var invitation mails.SignInLink
	snapshot, err := changeEditors(ctx, actor, projectID, func(ctx context.Context, p models.Project) error {
		if email == NormalizeEmail(actor.Email) {
			return ErrSelfInvite
		}
		user, err := account(ctx, email)
		if err != nil {
			return err
		}
		if _, err := db.Table("project_user").InsertOrIgnore(ctx, db.Values{"project_id": projectID, "user_id": user.ID}); err != nil {
			return err
		}
		link, err := IssueSignInLink(ctx, email, &projectID)
		if err != nil {
			return err
		}
		invitation = mails.SignInLink{URL: link, ProjectName: p.Name, InviterName: actor.Name}
		return nil
	})
	return snapshot, invitation, err
}

func RemoveFromProject(ctx context.Context, actor *models.User, projectID, userID int64) (models.Map, error) {
	return changeEditors(ctx, actor, projectID, func(ctx context.Context, p models.Project) error {
		if userID == p.OwnerID {
			return ErrRemoveOwner
		}
		email, err := db.SelectOne[string](ctx, `delete from project_user using users
			where project_user.project_id = ? and project_user.user_id = ? and users.id = project_user.user_id
			returning users.email`, projectID, userID)
		if db.IsNotFound(err) {
			return ErrUnknownUser
		}
		if err != nil {
			return err
		}
		_, err = db.Table("sign_in_tokens").WhereEq("project_id", projectID).
			WhereEq("email", NormalizeEmail(email)).WhereNull("used_at").Delete(ctx)
		return err
	})
}

func changeEditors(ctx context.Context, actor *models.User, projectID int64, change func(context.Context, models.Project) error) (models.Map, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (models.Map, error) {
		p, err := LockProject(ctx, projectID)
		if err != nil {
			return models.Map{}, err
		}
		if p.OwnerID != actor.ID {
			return models.Map{}, auth.Deny("Only the project owner can manage editors.")
		}
		if err := change(ctx, p); err != nil {
			return models.Map{}, err
		}
		if err := BumpProject(ctx, &p); err != nil {
			return models.Map{}, err
		}
		return ProjectMap(ctx, p)
	})
}
