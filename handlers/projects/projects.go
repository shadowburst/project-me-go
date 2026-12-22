package projects

import (
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type summary struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Key  string `json:"key"`
}

func Show(r *web.Request) *web.Response {
	props := inertia.Props{"project": nil, "projects": []summary{}, "focus": nil}
	user := models.CurrentUser(r)
	if user != nil {
		projects, err := models.AccessibleProjects(user.ID).Select("id", "name", "key").OrderByDesc("updated_at").OrderByDesc("id").Get[summary](r)
		if err != nil {
			return web.Fail(err)
		}
		props["projects"] = projects
		var id int64
		if r.PathValue("project") != "" {
			id, err = r.PathInt("project")
			if err != nil || id < 1 {
				return web.Abort(404)
			}
		} else if len(projects) > 0 {
			id = projects[0].ID
			for _, p := range projects {
				if user.LastProjectID != nil && p.ID == *user.LastProjectID {
					id = p.ID
					break
				}
			}
		}
		if id != 0 {
			state, err := actions.GetMap(r, id, user.ID)
			if err != nil {
				return web.Fail(err)
			}
			props["project"] = state
			query, err := r.Query[struct {
				Item int64 `json:"item"`
			}]()
			if err != nil {
				return web.Fail(err)
			}
			for _, item := range state.Items {
				if item.Number == query.Item {
					props["focus"] = item.ID
					break
				}
			}
			if user.LastProjectID == nil || *user.LastProjectID != id {
				if err := actions.SelectProject(r, user.ID, id); err != nil {
					return web.Fail(err)
				}
			}
		}
	}
	return inertia.Render("atlas", props).WithHeader("Cache-Control", "private, no-store")
}

type brief struct {
	Example bool   `json:"example"`
	Message string `json:"message"`
}

func (f *brief) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Message, rule.When(!f.Example, rule.Required), rule.Max(16000)))
}

func Store(r *web.Request) *web.Response {
	input, err := r.Validate[brief]()
	if err != nil {
		return web.Fail(err)
	}
	result, err := actions.CreateProject(r, models.CurrentUser(r).ID, input.Message, input.Example)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(result).WithStatus(201)
}

func Update(r *web.Request) *web.Response {
	id, err := r.PathInt("project")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Bind[update]()
	if err != nil {
		return web.Fail(err)
	}
	if r.RouteIs("projects.chat") {
		form.Action = "chat"
	}
	input, err := form.request()
	if err != nil {
		return web.Fail(err)
	}
	result, err := actions.UpdateProject(r, models.CurrentUser(r).ID, id, input)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(result)
}
