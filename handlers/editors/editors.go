package editors

import (
	"errors"
	"net/http"
	"strconv"

	"go.laravel.com/mail"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/access"
	"app/models"
)

func Store(r *web.Request) *web.Response {
	projectID, err := strconv.ParseInt(r.PathValue("project"), 10, 64)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Validate[access.EmailForm]()
	if err != nil {
		return web.Fail(err)
	}
	email := actions.NormalizeEmail(form.Email)
	snapshot, invitation, err := actions.InviteToProject(r, models.CurrentUser(r), projectID, email)
	if errors.Is(err, actions.ErrSelfInvite) {
		return web.Invalid("email", err.Error())
	}
	if err != nil {
		return web.Fail(err)
	}
	if err := mail.To(mail.Addr(email)).Send(r, invitation); err != nil {
		return web.JSON(map[string]any{
			"message": "Access granted, but the invitation email could not be sent. Invite the editor again to resend the link.",
			"project": snapshot,
		}).WithStatus(http.StatusServiceUnavailable)
	}
	return web.JSON(snapshot)
}

type Remove struct {
	UserID int64 `json:"user_id"`
}

func (f *Remove) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.UserID, rule.Required))
}

func Destroy(r *web.Request) *web.Response {
	projectID, err := strconv.ParseInt(r.PathValue("project"), 10, 64)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Validate[Remove]()
	if err != nil {
		return web.Fail(err)
	}
	snapshot, err := actions.RemoveFromProject(r, models.CurrentUser(r), projectID, form.UserID)
	if errors.Is(err, actions.ErrRemoveOwner) || errors.Is(err, actions.ErrUnknownUser) {
		return web.Invalid("user_id", err.Error())
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(snapshot)
}
