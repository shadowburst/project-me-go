package versions

import (
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

func Index(r *web.Request) *web.Response {
	id, err := r.PathInt("project")
	if err != nil {
		return web.Fail(err)
	}
	item, err := r.PathInt("item")
	if err != nil {
		return web.Fail(err)
	}
	versions, err := actions.Versions(r, models.CurrentUser(r).ID, id, item)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(versions).WithHeader("Cache-Control", "private, no-store")
}
