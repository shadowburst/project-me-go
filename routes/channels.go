package routes

import (
	"strconv"

	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/models"
)

func Channels(channel *routing.Channels) {
	channel.Private("projects.{id}", func(r *web.Request, user *models.User) (bool, error) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			return false, nil
		}
		return models.IsMember(r, id, user.ID)
	})
}
