package feature_test

import (
	"fmt"
	"strings"
	"testing"

	"go.laravel.com/ai"
	"go.laravel.com/aitest"
	"go.laravel.com/db"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func allowChanges(req aitest.RecordedClassification) (any, error) {
	reply := aitest.NewClassificationReply()
	for _, q := range req.Questions {
		if q.Kind == ai.QuestionChoice {
			reply = reply.Choice(q.Key, "top", 1)
			continue
		}
		score := 0.0
		if strings.HasSuffix(q.Key, "_clear") || strings.HasSuffix(q.Key, "_fits") {
			score = 1
		}
		reply = reply.Boolean(q.Key, score)
	}
	return reply, nil
}

func TestBriefChatDependenciesAndQuestionUndo(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.User)
	client = client.ActingAs(&owner)
	aitest.FakeClassification(client).PreventStray().RespondFunc(allowChanges)
	aitest.New(client).PreventStrayPrompts().Respond(
		aitest.Structured(map[string]any{"name": "Release", "reply": "Started.", "operations": []any{
			map[string]any{"action": "add", "title": "Publish", "temp_id": -1, "parent_id": nil},
		}}),
		aitest.Structured(map[string]any{"reply": "Proposed.", "operations": []any{
			map[string]any{"action": "add", "title": "Publish", "temp_id": -1, "parent_id": nil},
			map[string]any{"action": "add", "title": "Review", "temp_id": -2, "parent_id": -1},
			map[string]any{"action": "status", "item_id": -2, "status": "done"},
			map[string]any{"action": "add", "title": "Email", "temp_id": -3, "parent_id": nil},
		}}),
		aitest.Structured(map[string]any{"reply": "We can discuss it.", "operations": []any{}}),
	)
	first := client.PostJSON("/projects", map[string]string{"message": "Publish a release"}).AssertStatus(201).JSON[actions.Result]()
	base := fmt.Sprintf("/projects/%d", first.Project.ID)
	p := client.PostJSON(base+"/chat", map[string]any{"version": 1, "message": "Add a second Publish branch with a review and an independent Email branch."}).
		AssertOK().AssertJSONCount("project.items", 2).AssertJSONCount("project.questions", 3).JSON[actions.Result]().Project
	parent, child, status := p.Questions[2], p.Questions[1], p.Questions[0]
	client.PostJSON(base+"/chat", map[string]any{"version": 2, "message": "What do you think?", "question_id": parent.ID}).
		AssertOK().AssertJSONCount("project.questions", 3).AssertJSONPath("project.history.0.undoable", false).AssertJSONPath("receipt.exchange_id", parent.ExchangeID)
	resolve := func(id, version int64) map[string]any {
		return map[string]any{"version": version, "action": "resolve", "question_id": id, "accept": true}
	}
	path := base + "/actions"
	client.PostJSON(path, resolve(child.ID, 3)).AssertStatus(422)
	accepted := client.PostJSON(path, resolve(parent.ID, 3)).AssertOK().AssertJSONCount("project.items", 3).JSON[actions.Result]()
	client.PostJSON(path, map[string]any{"version": 4, "action": "undo", "change_id": accepted.Receipt.ChangeID}).
		AssertOK().AssertJSONPath("project.questions.1.proposal.parent_id", -1).AssertJSONCount("project.items", 2)
	again := client.PostJSON(path, resolve(parent.ID, 5)).AssertOK().AssertJSONPath("project.items.2.number", 4).JSON[actions.Result]()
	client.PostJSON(path, resolve(child.ID, 6)).AssertOK().AssertJSONPath("project.items.3.parent_id", again.Project.Items[2].ID)
	client.PostJSON(path, resolve(status.ID, 7)).AssertOK().AssertJSONPath("project.items.3.status", "done").AssertJSONCount("project.questions", 0)
}

func TestRemovalDuringPlanningPreventsCommit(t *testing.T) {
	client, start := example(t)
	owner := client.Find[models.User](start.Project.OwnerID)
	editor := client.Create(factories.User)
	id := start.Project.ID
	if err := db.Table("project_user").Insert(client.Context(), db.Values{"project_id": id, "user_id": editor.ID}); err != nil {
		t.Fatal(err)
	}
	aitest.New(client).PreventStrayPrompts().RespondFunc(func(aitest.RecordedRequest) (aitest.Reply, error) {
		_, err := actions.RemoveFromProject(client.Context(), &owner, id, editor.ID)
		if err != nil {
			t.Fatal(err)
		}
		return aitest.Structured(map[string]any{"reply": "Done", "operations": []any{map[string]any{"action": "status", "item_id": start.Project.Items[0].ID, "status": "done"}}}), nil
	})
	base := fmt.Sprintf("/projects/%d", id)
	client.ActingAs(&editor).PostJSON(base+"/chat", map[string]any{"version": 1, "message": "Finish the first node."}).AssertForbidden()
	client.GetJSON(base+"/map").AssertJSONPath("version", 2).AssertJSONCount("history", 1).AssertJSONPath("items.0.status", "planned")
}

func TestMissingProvidersLeaveNoPartialHistory(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	client.PostJSON("/projects", map[string]string{"message": "Make a map."}).AssertStatus(503)
	client.AssertDatabaseEmpty("projects")
	project := client.PostJSON("/projects", map[string]bool{"example": true}).AssertStatus(201).JSON[actions.Result]().Project
	client.PostJSON(fmt.Sprintf("/projects/%d/actions", project.ID), map[string]any{"action": "add", "title": "Roadmap", "version": 1}).AssertStatus(503)
	client.AssertDatabaseCount("changes", 1)
	client.AssertDatabaseHas("projects", db.Values{"id": project.ID, "version": 1})
}

func TestEditSourceMoveCyclesAndDependentUndo(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	aitest.FakeClassification(client).PreventStray().RespondFunc(allowChanges)
	p := client.PostJSON("/projects", map[string]bool{"example": true}).AssertStatus(201).JSON[actions.Result]().Project
	path := fmt.Sprintf("/projects/%d/actions", p.ID)
	root, child := p.Items[0], p.Items[1]
	client.PostJSON(path, map[string]any{"action": "move", "version": 1, "item_id": root.ID, "parent_id": child.ID}).AssertStatus(422)
	client.PostJSON(path, map[string]any{"action": "move", "version": 1, "item_id": child.ID, "parent_id": nil}).AssertOK().AssertJSONPath("project.items.1.parent_id", nil)
	edit := client.PostJSON(path, map[string]any{"action": "edit", "version": 2, "item_id": root.ID, "title": "Decisions"}).AssertOK().JSON[actions.Result]()
	client.PostJSON(path, map[string]any{"action": "edit", "version": 3, "item_id": root.ID, "title": root.Title, "description": "01"}).AssertOK()
	client.PostJSON(path, map[string]any{"action": "resolve", "version": 4, "question_id": edit.Project.Questions[0].ID, "accept": true}).AssertStatus(422)
	change := client.PostJSON(path, map[string]any{"action": "edit", "version": 4, "item_id": root.ID, "title": root.Title, "description": "1"}).
		AssertOK().AssertJSONPath("project.history.0.undoable", true).JSON[actions.Result]()
	client.PostJSON(path, map[string]any{"action": "undo", "version": 5, "change_id": change.Receipt.ChangeID}).AssertOK().AssertJSONPath("project.items.0.description", "01")
	add := client.PostJSON(path, map[string]any{"action": "add", "version": 6, "title": "Roadmap", "parent_id": child.ID}).AssertOK().JSON[actions.Result]()
	client.PostJSON(path, map[string]any{"action": "move", "version": 7, "item_id": root.ID, "parent_id": add.Project.Items[24].ID}).AssertOK()
	client.PostJSON(path, map[string]any{"action": "undo", "version": 8, "change_id": add.Receipt.ChangeID}).AssertStatus(422)
	client.GetJSON(fmt.Sprintf("/projects/%d/map", p.ID)).AssertJSONPath("version", 8).AssertJSONCount("items", 25)
}
