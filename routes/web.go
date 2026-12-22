package routes

import (
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"

	"app/handlers/maps"
	"app/handlers/projects"
	"app/handlers/versions"
)

func Web(route *routing.Router, cfg *config.Config) {
	Access(route, cfg)
	route.Get("/", projects.Show).Name("home")
	member := route.Middleware(auth.Authenticate{})
	member.Get("/projects/{project}", projects.Show).Name("projects.show")
	member.Get("/projects/{project}/map", maps.Show).Name("projects.map")
	member.Get("/projects/{project}/items/{item}/versions", versions.Index).Name("projects.versions")
	write := member.Middleware(middleware.ThrottlePerMinute(60).WithBucket("writes")).Timeout(2 * time.Minute)
	write.Post("/projects", projects.Store).Name("projects.store")
	write.Post("/projects/{project}/actions", projects.Update).Name("projects.actions")
	write.Post("/projects/{project}/chat", projects.Update).Name("projects.chat")
}
