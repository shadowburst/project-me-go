package feature_test

import (
	"fmt"
	"testing"

	"go.laravel.com/aitest"
	"go.laravel.com/broadcasttest"
	"go.laravel.com/laraveltest"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func example(t *testing.T) (*laraveltest.Client, actions.Result) {
	t.Helper()
	client := tests.New(t)
	owner := client.Create(factories.User)
	client = client.ActingAs(&owner)
	aitest.FakeClassification(client).PreventStray()
	result := client.PostJSON("/projects", map[string]bool{"example": true}).AssertStatus(201).
		AssertJSONCount("project.items", 24).AssertJSONPath("project.items.0.title", "Living atlas").
		AssertJSONCount("project.items.0.links", 0).AssertJSONCount("project.questions", 0).JSON[actions.Result]()
	return client, result
}

func TestProjectSelectionAndAccess(t *testing.T) {
	guest := tests.New(t)
	guest.Get("/").AssertOK().AssertInertia("atlas").AssertProp("auth.user", nil).AssertProp("project", nil)
	guest.PostJSON("/projects", map[string]bool{"example": true}).AssertStatus(401)
	client, first := example(t)
	second := client.PostJSON("/projects", map[string]bool{"example": true}).AssertStatus(201).JSON[actions.Result]()
	base := fmt.Sprintf("/projects/%d", second.Project.ID)
	client.Get(base+"?item=4").AssertOK().AssertInertia("atlas").AssertProp("focus", second.Project.Items[3].ID)
	client.Get(fmt.Sprintf("/projects/%d", first.Project.ID)).AssertOK()
	owner := client.Find[models.User](first.Project.OwnerID)
	client = client.ActingAs(&owner)
	client.Get("/").AssertInertia("atlas").AssertProp("project.id", first.Project.ID)
	client.GetJSON(base+"/map").AssertOK().AssertHeader("Cache-Control", "private, no-store")
	client.GetJSON(fmt.Sprintf("%s/items/%d/versions", base, first.Project.Items[0].ID)).AssertStatus(404)
	client.PostJSON(base+"/actions", map[string]any{"action": "status", "version": 1, "item_id": first.Project.Items[0].ID, "status": "done"}).AssertStatus(422)
	other := client.Create(factories.User)
	client = client.ActingAs(&other)
	client.GetJSON(base + "/map").AssertForbidden()
	client.GetJSON(fmt.Sprintf("%s/items/%d/versions", base, second.Project.Items[0].ID)).AssertForbidden()
	client.PostJSON(base+"/actions", map[string]any{"action": "undo", "version": 1, "change_id": first.Receipt.ChangeID}).AssertForbidden()
}

func TestUndoRequiresLatestWriterAndPreservesUnrelatedWork(t *testing.T) {
	client, start := example(t)
	p := start.Project
	id, other := p.Items[0].ID, p.Items[1].ID
	base := fmt.Sprintf("/projects/%d", p.ID)
	path := base + "/actions"
	versions := fmt.Sprintf("%s/items/%d/versions", base, id)
	sent := broadcasttest.New(client)
	status := func(version, item int64, value string) actions.Result {
		t.Helper()
		return client.PostJSON(path, map[string]any{"version": version, "action": "status", "item_id": item, "status": value}).AssertOK().JSON[actions.Result]()
	}
	first := status(1, id, "done")
	client.PostJSON(path, map[string]any{"version": 1, "action": "status", "item_id": other, "status": "done"}).AssertStatus(409)
	second := status(2, id, "planned")
	third := status(3, id, "done")
	status(4, other, "in_progress")
	client.GetJSON(versions).AssertOK().AssertJSONCount("", 4).AssertJSONPath("0.state.status", "planned").AssertJSONMissingPath("0.state.number")
	undo := func(version int64, target actions.Result, want int) actions.Result {
		t.Helper()
		res := client.PostJSON(path, map[string]any{"version": version, "action": "undo", "change_id": target.Receipt.ChangeID}).AssertStatus(want)
		if want != 200 {
			return actions.Result{}
		}
		return res.AssertJSONPath("receipt.change_id", nil).AssertJSONPath("receipt.exchange_id", nil).AssertJSONPath("receipt.item_ids.0", id).JSON[actions.Result]()
	}
	undo(5, first, 422)
	undo(5, third, 200)
	undo(6, second, 200)
	final := undo(7, first, 200)
	if final.Project.Version != 8 || final.Project.Items[0].Status != "planned" || final.Project.Items[1].Status != "in_progress" || len(final.Project.History) != 2 {
		t.Fatal("undo did not preserve unrelated edits")
	}
	client.GetJSON(versions).AssertOK().AssertJSONCount("", 1)
	if len(sent.Broadcasts()) != 7 {
		t.Fatalf("expected one event per commit; got %d", len(sent.Broadcasts()))
	}
}

func TestRulesArchiveReviewAndUndo(t *testing.T) {
	client, start := example(t)
	p := start.Project
	id, other := p.Items[0].ID, p.Items[4].ID
	path := fmt.Sprintf("/projects/%d/actions", p.ID)
	write := func(data map[string]any) actions.Result {
		t.Helper()
		data["version"] = p.Version
		result := client.PostJSON(path, data).AssertOK().AssertJSONMissingPath("project.questions.0.review").JSON[actions.Result]()
		p = result.Project
		return result
	}
	accept := func() actions.Result {
		t.Helper()
		return write(map[string]any{"action": "resolve", "question_id": p.Questions[0].ID, "accept": true})
	}
	asked := write(map[string]any{"action": "rule", "text": "Keyboard first", "item_id": id})
	confirmed := accept()
	if len(p.Decisions) != 1 || len(p.Questions) != 0 || *asked.Receipt.ExchangeID != *confirmed.Receipt.ExchangeID {
		t.Fatal("rule confirmation left its exchange")
	}
	client.PostJSON(path, map[string]any{"version": p.Version, "action": "undo", "change_id": asked.Receipt.ChangeID}).AssertStatus(422)
	write(map[string]any{"action": "relate", "item_id": id, "related_id": other})
	write(map[string]any{"action": "archive", "item_id": id})
	write(map[string]any{"action": "status", "item_id": p.Items[2].ID, "status": "done"})
	accept()
	if len(p.Items) != 24 || len(p.Questions) != 1 {
		t.Fatal("changed branch was not reviewed again")
	}
	archived := accept()
	if len(p.Items) != 20 || len(p.Decisions) != 0 || len(p.Items[0].RelatedIDs) != 0 {
		t.Fatal("archive left active dependents")
	}
	write(map[string]any{"action": "undo", "change_id": archived.Receipt.ChangeID})
	if len(p.Items) != 24 || len(p.Decisions) != 1 || len(p.Questions) != 1 || p.Items[0].RelatedIDs[0] != other {
		t.Fatal("archive undo lost dependent records")
	}
	write(map[string]any{"action": "resolve", "question_id": p.Questions[0].ID, "accept": false})
	if len(p.Questions) != 0 || len(p.Items) != 24 {
		t.Fatal("dismissal changed the branch")
	}
}

func TestDirectInputsAndReferenceDeduplication(t *testing.T) {
	client, start := example(t)
	path := fmt.Sprintf("/projects/%d/actions", start.Project.ID)
	id := start.Project.Items[0].ID
	for _, bad := range []map[string]any{
		{"action": "move", "item_id": id}, {"action": "relate", "item_id": id, "related_id": id},
		{"action": "ask", "text": "untrusted"}, {"action": "link", "item_id": id, "label": "file", "url": "http://example.test"},
		{"action": "status", "item_id": id, "status": "unknown"}, {"action": "resolve", "question_id": id},
	} {
		bad["version"] = 1
		client.PostJSON(path, bad).AssertStatus(422)
	}
	for i, label := range []string{"before", "after", "after"} {
		client.PostJSON(path, map[string]any{"action": "link", "version": i + 1, "item_id": id, "label": label, "url": "https://example.test/file?rev=7"}).
			AssertOK().AssertJSONCount("project.items.0.links", 1).AssertJSONPath("project.items.0.links.0.label", label).
			AssertJSONPath("project.history.0.undoable", i != 2)
	}
	client.GetJSON(fmt.Sprintf("/projects/%d/items/%d/versions", start.Project.ID, id)).AssertJSONCount("", 3)
}

func TestReplacementCannotOrphanAnotherRuleProposal(t *testing.T) {
	client, start := example(t)
	path := fmt.Sprintf("/projects/%d/actions", start.Project.ID)
	propose := func(version int64, text string, replace *int64) int64 {
		t.Helper()
		return client.PostJSON(path, map[string]any{"action": "rule", "version": version, "text": text, "decision_id": replace}).
			AssertOK().JSON[actions.Result]().Project.Questions[0].ID
	}
	accept := func(version, id int64) actions.Result {
		t.Helper()
		return client.PostJSON(path, map[string]any{"action": "resolve", "version": version, "question_id": id, "accept": true}).
			AssertOK().AssertJSONCount("project.decisions", 1).JSON[actions.Result]()
	}
	original := accept(2, propose(1, "Use email.", nil))
	pending := propose(3, "Use SMS.", &original.Project.Decisions[0].ID)
	client.PostJSON(path, map[string]any{"action": "undo", "version": 4, "change_id": original.Receipt.ChangeID}).AssertStatus(422)
	replaced := accept(4, pending)
	if replaced.Project.Decisions[0].Text != "Use SMS." {
		t.Fatal("replacement did not retire the previous rule")
	}
	client.PostJSON(path, map[string]any{"action": "undo", "version": 5, "change_id": replaced.Receipt.ChangeID}).
		AssertOK().AssertJSONPath("project.decisions.0.text", "Use email.").AssertJSONPath("project.questions.0.id", pending)
}
