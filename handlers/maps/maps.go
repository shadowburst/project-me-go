package maps

import (
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

func Show(r *web.Request) *web.Response {
	id, err := r.PathInt("project")
	if err != nil {
		return web.Fail(err)
	}
	state, err := actions.GetMap(r, id, models.CurrentUser(r).ID)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(state).WithHeader("Cache-Control", "private, no-store")
}
