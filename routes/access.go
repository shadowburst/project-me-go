package routes

import (
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/access"
	"app/handlers/editors"
	"app/handlers/preferences"
)

func Access(route *routing.Router, _ *config.Config) {
	route.Get("/login", func(*web.Request) *web.Response { return web.Redirect("/") }).Name("login")
	route.Post("/login", access.Create).Name("login.request")
	route.Get("/login/{token}", access.Show).Name("login.confirm")
	route.Post("/login/{token}", access.Store).Name("login.consume")

	signedIn := route.Middleware(auth.Authenticate{})
	signedIn.Post("/logout", access.Destroy).Name("logout")
	signedIn.Post("/projects/{project}/invite", editors.Store).Name("projects.invite").
		Middleware(middleware.ThrottlePer(20, 10*time.Minute).WithBucket("invites"))
	writes := signedIn.Middleware(middleware.ThrottlePerMinute(60).WithBucket("writes"))
	writes.Post("/projects/{project}/remove", editors.Destroy).Name("projects.remove")
	writes.Post("/preferences/palette", preferences.Update).Name("preferences.palette")
}
