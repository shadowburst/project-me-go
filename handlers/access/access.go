package access

import (
	"net/http"
	"strconv"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/mail"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/mails"
)

type PrivateLinks struct{}

func (PrivateLinks) Handle(r *web.Request, next web.Next) *web.Response {
	if r.Route().Name != "login.confirm" && r.Route().Name != "login.consume" {
		return next(r)
	}
	// StartSession skips previous_url for prefetches, keeping the token out of session storage.
	if r.Method == http.MethodGet {
		r.Header.Set("Purpose", "prefetch")
	}
	return next(r).WithHeader("Cache-Control", "no-store, private").
		WithHeader("Referrer-Policy", "no-referrer").WithHeader("X-Robots-Tag", "noindex, nofollow")
}

type EmailForm struct {
	Email string `json:"email"`
}

func (f *EmailForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)))
}

func Create(r *web.Request) *web.Response {
	form, err := r.Validate[EmailForm]()
	if err != nil {
		return web.Fail(err)
	}
	email := actions.NormalizeEmail(form.Email)
	if _, err := rate.Attempt(r, "login:ip:"+r.IPNetwork(), rate.PerMinute(10)); err != nil {
		return web.Fail(err)
	}
	if _, err := rate.Attempt(r, "login:email:"+email, rate.Per(3, 10*time.Minute)); err != nil {
		return web.Fail(err)
	}
	link, err := actions.IssueSignInLink(r, email, nil)
	if err != nil {
		return web.Fail(err)
	}
	if err := mail.To(mail.Addr(email)).Send(r, mails.SignInLink{URL: link}); err != nil {
		return web.JSON(map[string]string{"message": "Could not send the sign-in link. Try again later."}).WithStatus(http.StatusServiceUnavailable)
	}
	return web.NoContent()
}

func invalidLink() *web.Response {
	return web.Redirect("/").With("login_error", "This sign-in link is not valid or has expired. Request a new link.")
}

func Show(r *web.Request) *web.Response {
	if !r.HasValidSignature() {
		return invalidLink()
	}
	valid, err := actions.ValidSignInLink(r, r.PathValue("token"))
	if err != nil {
		return web.Fail(err)
	}
	if !valid {
		return invalidLink()
	}
	return web.View("confirm-login", nil)
}

func Store(r *web.Request) *web.Response {
	if _, err := rate.Attempt(r, "login:confirm:"+r.IPNetwork(), rate.PerMinute(20)); err != nil {
		return web.Fail(err)
	}
	if !r.HasValidSignature() {
		return invalidLink()
	}
	result, err := actions.ConsumeSignInLink(r, r.PathValue("token"))
	if err != nil {
		return web.Fail(err)
	}
	if result == nil {
		return invalidLink()
	}
	if err := auth.Login(r, &result.User, true); err != nil {
		return web.Fail(err)
	}
	if result.ProjectID != nil {
		return web.Redirect("/projects/" + strconv.FormatInt(*result.ProjectID, 10))
	}
	return web.Redirect("/")
}

func Destroy(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}
