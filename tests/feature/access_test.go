package feature_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/mails"
	"app/models"
	"app/tests"
)

func TestAccessPasswordlessLogin(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	client.PostJSON("/login", map[string]string{"email": " Ada@Example.com "}).AssertNoContent()
	client.AssertDatabaseCount("users", 0)
	emails.AssertSentTimes[mails.SignInLink](1)
	msg := emails.Sent[mails.SignInLink]()[0]
	link := msg.Mailable.URL
	if !msg.HasTo("ada@example.com") || !strings.Contains(msg.Text, link) || !strings.Contains(link, "signature=") {
		t.Fatal("expected a signed link in the plain text email to the normalized address")
	}
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimPrefix(u.Path, "/login/")
	client.AssertDatabaseHas("sign_in_tokens", db.Values{"token_hash": fmt.Sprintf("%x", sha256.Sum256([]byte(token))), "used_at": nil})
	for range 2 {
		client.Get(link).AssertOK().AssertSee("Sign in to Project Me").AssertSee("_token").
			AssertHeaderContains("Cache-Control", "no-store").AssertHeaderContains("Cache-Control", "private").
			AssertHeader("Referrer-Policy", "no-referrer").AssertHeader("X-Robots-Tag", "noindex, nofollow")
	}
	client.AssertDatabaseCount("users", 0)
	client.WithHeader("Sec-Fetch-Site", "cross-site").Post(link, nil).AssertForbidden().AssertGuest()
	login := client.Post(link, nil).AssertRedirect("/").AssertCookiePresent("remember_web")
	user, err := model.Query[models.User]().WhereEq("email", "ada@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if user.EmailVerifiedAt == nil || user.Palette != "chalk" || user.Name != "ada" {
		t.Fatal("expected a verified account with the default palette and email name")
	}
	login.AssertAuthenticatedAs(&user)
	client.Post("/logout", nil).AssertNoContent().AssertGuest()
	client.Post(link, nil).AssertRedirect("/").AssertSessionPresent("login_error").AssertGuest()
	client.Get(link).AssertRedirect("/").AssertSessionPresent("login_error")
}

func TestAccessInvalidAndExpiredLinks(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	client.PostJSON("/login", map[string]string{"email": "ada@example.com"}).AssertNoContent()
	link := emails.Sent[mails.SignInLink]()[0].Mailable.URL
	client.Get(link + "0").AssertRedirect("/").AssertSessionPresent("login_error")
	client.Post(strings.Replace(link, "/login/", "/login/x", 1), nil).AssertRedirect("/").AssertSessionPresent("login_error")
	client.Travel(16 * time.Minute)
	client.Get(link).AssertRedirect("/").AssertSessionPresent("login_error")
	client.Post(link, nil).AssertRedirect("/").AssertSessionPresent("login_error").AssertGuest()
	client.AssertDatabaseCount("users", 0)
}

func TestAccessLimits(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	client.PostJSON("/login", map[string]string{"email": "invalid"}).AssertUnprocessable()
	for range 3 {
		client.PostJSON("/login", map[string]string{"email": "ada@example.com"}).AssertNoContent()
	}
	client.WithIP("203.0.113.1").PostJSON("/login", map[string]string{"email": "ADA@example.com"}).AssertTooManyRequests()
	for i := range 10 {
		client.WithIP("203.0.113.2").PostJSON("/login", map[string]string{"email": fmt.Sprintf("ada%d@example.com", i)}).AssertNoContent()
	}
	client.WithIP("203.0.113.2").PostJSON("/login", map[string]string{"email": "other@example.com"}).AssertTooManyRequests()
	emails.AssertSentTimes[mails.SignInLink](13)
	for range 20 {
		client.Post("/login/invalid", nil).AssertRedirect("/")
	}
	client.Post("/login/invalid", nil).AssertTooManyRequests()
}

func TestAccessProjectEditors(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	owner := client.Create(factories.User)
	id, err := db.Table("projects").InsertGetID(client.Context(), db.Values{"owner_id": owner.ID, "name": "Project Me", "key": "PM", "version": 1})
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/projects/%d", id)
	invite := map[string]string{"email": "Grace@Example.com"}
	client.PostJSON(path+"/invite", invite).AssertUnauthorized()
	client.ActingAs(&owner).PostJSON(path+"/invite", map[string]string{"email": strings.ToUpper(owner.Email)}).AssertUnprocessable()
	client.ActingAs(&owner).PostJSON(path+"/remove", map[string]int64{"user_id": owner.ID}).AssertUnprocessable()
	outsider := client.Create(factories.User)
	client.ActingAs(&owner).PostJSON(path+"/remove", map[string]int64{"user_id": outsider.ID}).AssertUnprocessable()
	emails.AssertNothingSent()
	client.ActingAs(&owner).PostJSON(path+"/invite", invite).AssertOK().AssertJSONCount("members", 2).AssertJSONPath("version", 2)
	editor, err := model.Query[models.User]().WhereEq("email", "grace@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("project_user", db.Values{"user_id": editor.ID, "project_id": id})
	remove := map[string]int64{"user_id": editor.ID}
	client.ActingAs(&editor).PostJSON(path+"/invite", invite).AssertForbidden()
	client.ActingAs(&editor).PostJSON(path+"/remove", remove).AssertForbidden()
	client.ActingAs(&owner).PostJSON(path+"/invite", invite).AssertOK().AssertJSONCount("members", 2).AssertJSONPath("version", 3)
	emails.AssertSentTimes[mails.SignInLink](2)
	links := emails.Sent[mails.SignInLink]()
	client.Travel(6 * 24 * time.Hour)
	client.Post(links[0].Mailable.URL, nil).AssertRedirect(path).AssertAuthenticatedAs(&editor)
	client.Post("/logout", nil).AssertNoContent()
	client.ActingAs(&owner).PostJSON(path+"/remove", remove).AssertOK().AssertJSONCount("members", 1).AssertJSONPath("version", 4)
	client.AssertDatabaseMissing("project_user", db.Values{"user_id": editor.ID, "project_id": id})
	client.Post(links[1].Mailable.URL, nil).AssertRedirect("/").AssertSessionPresent("login_error").AssertGuest()
}

func TestAccessInvitationExpiryAndLimits(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	owner := client.Create(factories.User)
	id, err := db.Table("projects").InsertGetID(client.Context(), db.Values{"owner_id": owner.ID, "name": "Project Me", "key": "PM"})
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/projects/%d/invite", id)
	form := map[string]string{"email": "ada@example.com"}
	for range 20 {
		client.ActingAs(&owner).PostJSON(path, form).AssertOK()
	}
	client.ActingAs(&owner).PostJSON(path, form).AssertTooManyRequests()
	emails.AssertSentTimes[mails.SignInLink](20)
	client.AssertDatabaseCount("project_user", 1)
	client.Travel(7 * 24 * time.Hour)
	client.Post(emails.Sent[mails.SignInLink]()[0].Mailable.URL, nil).AssertRedirect("/").AssertSessionPresent("login_error").AssertGuest()
}

type failedMail struct{}

func (failedMail) Send(context.Context, *mail.Email) error {
	return errors.New("mail transport offline")
}

func TestAccessMailFailure(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"MAIL_MAILER": "offline"}),
		laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
			options.Mailers = map[string]mail.Transport{"offline": failedMail{}}
		}))
	form := map[string]string{"email": "ada@example.com"}
	client.PostJSON("/login", form).AssertStatus(503)
	client.AssertDatabaseCount("users", 0)
	owner := client.Create(factories.User)
	id, err := db.Table("projects").InsertGetID(client.Context(), db.Values{"owner_id": owner.ID, "name": "Project Me", "key": "PM", "version": 1})
	if err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&owner).PostJSON(fmt.Sprintf("/projects/%d/invite", id), form).
		AssertStatus(503).AssertJSONPath("project.version", 2).AssertJSONCount("project.members", 2)
	client.AssertDatabaseHas("project_user", db.Values{"project_id": id})
	client.AssertDatabaseHas("projects", db.Values{"id": id, "version": 2})
}

func TestAccessPalette(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	other := client.Create(factories.User)
	path := "/preferences/palette"
	client.PostJSON(path, map[string]string{"palette": "nord"}).AssertUnauthorized()
	for _, bad := range []any{"dracula", "", nil, []string{"nord"}} {
		client.ActingAs(&user).PostJSON(path, map[string]any{"palette": bad}).AssertUnprocessable()
	}
	client.AssertDatabaseHas("users", db.Values{"id": user.ID, "palette": "chalk"})
	for _, palette := range []string{"chalk", "catppuccin", "nord", "gruvbox", "solarized", "rose-pine"} {
		client.ActingAs(&user).PostJSON(path, map[string]string{"palette": palette}).AssertOK().AssertJSONPath("palette", palette)
		client.AssertDatabaseHas("users", db.Values{"id": user.ID, "palette": palette})
	}
	client.AssertDatabaseHas("users", db.Values{"id": other.ID, "palette": "chalk"})
}

func TestAccessConcurrentClaim(t *testing.T) {
	client := tests.New(t)
	// Both connections need to see the committed token outside the test transaction.
	pool, err := db.Open(db.Config{URL: config.From(client.Context()).Database.URL}, postgres.Driver)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(pool.Context(client.Context()), 10*time.Second)
	defer cancel()
	const email = "claim-race@example.com"
	link, err := actions.IssueSignInLink(ctx, email, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		for _, table := range []string{"sign_in_tokens", "users"} {
			if _, err := db.Table(table).WhereEq("email", email).Delete(ctx); err != nil {
				t.Error(err)
			}
		}
	}()
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	ready := make(chan struct{}, 2)
	results := make(chan error, 2)
	errLostClaim := errors.New("link already claimed")
	for range 2 {
		go func() {
			results <- db.Transaction(ctx, func(ctx context.Context) error {
				ready <- struct{}{}
				<-start
				result, err := actions.ConsumeSignInLink(ctx, strings.TrimPrefix(u.Path, "/login/"))
				if err != nil {
					return err
				}
				if result != nil && result.User.Email == email {
					return nil
				}
				return errLostClaim
			})
		}()
	}
	for range 2 {
		select {
		case <-ready:
		case <-ctx.Done():
			close(start)
			t.Fatal(ctx.Err())
		}
	}
	close(start)
	a, b := <-results, <-results
	if !(a == nil && b == errLostClaim || b == nil && a == errLostClaim) {
		t.Fatalf("expected one successful claim and one rejection, got %v and %v", a, b)
	}
}
