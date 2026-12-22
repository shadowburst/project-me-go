package preferences

import (
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type Palette struct {
	Palette string `json:"palette"`
}

func (f *Palette) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Palette, rule.Required,
		rule.In("chalk", "catppuccin", "nord", "gruvbox", "solarized", "rose-pine")))
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Palette]()
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, models.CurrentUser(r), db.Values{"palette": form.Palette}); err != nil {
		return web.Fail(err)
	}
	return web.JSON(form)
}
