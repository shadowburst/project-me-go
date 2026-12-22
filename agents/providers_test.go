package agents_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/ai"
	"go.laravel.com/aitest"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"app/agents"
	"app/models"
	"app/services"
)

func client(t *testing.T, handler http.HandlerFunc) *laraveltest.Client {
	t.Helper()
	env := map[string]string{
		"APP_ENV": "testing", "APP_KEY": "01234567890123456789012345678901",
		"SESSION_DRIVER": "memory", "CACHE_STORE": "memory", "BROADCAST_CONNECTION": "discard",
	}
	if handler != nil {
		server := httptest.NewServer(handler)
		t.Cleanup(server.Close)
		env["OPENAI_URL"], env["TYPESAFE_URL"] = server.URL+"/v1", server.URL+"/v1"
		env["OPENAI_API_KEY"], env["TYPESAFE_API_KEY"] = "planner-key", "checker-key"
		env["OPENAI_MODEL"] = "custom-chat"
	}
	return laraveltest.New(t, laravel.Options{Env: config.NewEnv(env), Services: laravel.BuildServices(services.New)})
}

func project() models.Map {
	return models.Map{
		Project: models.Project{ID: 1, Name: "Project Me"},
		Items: []models.Item{
			{ID: 10, Number: 1, Title: "Map", Description: "See https://secret.test/hidden"},
			{ID: 11, Number: 2, Title: "Chat", Links: []models.Link{{Label: "Spec", URL: "https://private.test/link"}}},
			{ID: 12, Number: 3, Title: "Pan and zoom", ParentID: new(int64(10)), Description: strings.Repeat("x ", 114) + "https://secret.test/truncated and more"},
		},
		History:   []models.HistoryEntry{{ExchangeID: 3, Message: "See https://secret.test/history"}, {ExchangeID: 4, Message: "Unrelated"}},
		Questions: []models.Question{{ID: 7, ExchangeID: 3, Text: "Threads?", Proposal: &models.Operation{Action: "link", Label: "www.secret.test/label", URL: "https://private.test/link"}}},
		Members:   []models.Member{{Email: "private@test.com"}},
	}
}

func TestOpenAIPlan(t *testing.T) {
	c := client(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != "POST" || r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer planner-key" {
			t.Error("wrong OpenAI request")
		}
		for _, required := range []string{`"store":false`, `"model":"custom-chat"`, `"strict":true`, "[url-1]", "[url-2]", "Spec", "answering_question", "conversation", "focus_item_id"} {
			if !strings.Contains(string(body), required) {
				t.Errorf("missing %s", required)
			}
		}
		for _, hidden := range []string{"secret.test", "private.test", "private@test.com", "https:", "Unrelated"} {
			if strings.Contains(string(body), hidden) {
				t.Errorf("sent private data: %s", hidden)
			}
		}
		output := `{"name":"Ignored","reply":"See [url-1] or https://invented.test/x","operations":[
			{"action":"add","temp_id":-1,"title":"Threads","description":"","parent_id":11,"item_id":null},
			{"action":"link","item_id":-1,"label":"Brief","url":"[url-1]"},
			{"action":"edit","item_id":10,"title":null,"description":"Updated [url-2]"},
			{"action":"edit","item_id":11,"title":null,"description":"Copied [url-2]"}]}`
		fmt.Fprintf(w, `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":%q}]}]}`, output)
	})
	plan, err := agents.PlanMessage(c.Context(), project(), "See https://docs.test/brief?x=1.", new(int64(11)), new(int64(3)), new(int64(7)))
	if err != nil || plan.Name != "Project Me" || plan.Reply != "See the link or the link" || len(plan.Operations) != 4 {
		t.Fatalf("plan: %+v, %v", plan, err)
	}
	if plan.Operations[1].URL != "https://docs.test/brief?x=1" || plan.Operations[2].Description != "Updated https://secret.test/hidden" || plan.Operations[3].Description != "Copied the link" {
		t.Fatalf("incorrect URL restoration: %+v", plan.Operations)
	}
}

func TestPlannerRejectsUnsafePlans(t *testing.T) {
	c := client(t, nil)
	fake := aitest.New(c).PreventStrayPrompts()
	if _, err := agents.PlanMessage(c.Context(), project(), "  ", nil, nil, nil); web.StatusOf(err) != 422 {
		t.Fatal(err)
	}
	fake.AssertNothingPrompted()
	for _, operations := range []string{
		`[{"action":"move","item_id":12}]`,
		`[{"action":"move","item_id":10,"parent_id":12}]`,
		`[{"action":"edit","item_id":12,"description":"Replacement"}]`,
		`[{"action":"archive","item_id":99}]`,
		`[{"action":"add","temp_id":-1,"parent_id":-2,"title":"Forward"}]`,
		`[{"action":"add","temp_id":-1,"parent_id":null,"title":"One"},{"action":"add","temp_id":-1,"parent_id":null,"title":"Two"}]`,
		`[{"action":"link","item_id":11,"url":"[url-1]"}]`,
		`[{"action":"link","item_id":11,"url":"[url-2]"}]`,
		`[{"action":"link","item_id":11,"url":"https://invented.test"}]`,
		`[{"action":"rule","item_id":null,"decision_id":99,"text":"Fake"}]`,
	} {
		fake.Respond(aitest.Text(`{"reply":"Proposed","operations":` + operations + `}`))
		if _, err := agents.PlanMessage(c.Context(), project(), "See http://insecure.test", nil, nil, nil); web.StatusOf(err) != 503 {
			t.Fatalf("%s: %v", operations, err)
		}
	}
	fake.Respond(aitest.Text(`{"reply":"Discuss","operations":[]}`))
	if plan, err := agents.PlanMessage(c.Context(), project(), "Discuss", nil, nil, nil); err != nil || len(plan.Operations) != 0 {
		t.Fatal(plan, err)
	}
	for _, body := range []string{`{"reply":"Missing"}`, `{"reply":"No","operations":[{"action":"undo"}]}`, `{"reply":"No","operations":[{"action":"resolve"}]}`} {
		fake.Respond(aitest.Text(body), aitest.Text(body))
		if _, err := agents.PlanMessage(c.Context(), project(), "Discuss", nil, nil, nil); web.StatusOf(err) != 503 {
			t.Fatalf("%s: %v", body, err)
		}
	}
}

func TestNewProjectBrief(t *testing.T) {
	c := client(t, nil)
	fake := aitest.New(c).PreventStrayPrompts().Respond(aitest.Text(`{"name":"Map","reply":"Started","operations":[
		{"action":"add","temp_id":-1,"parent_id":null,"title":"Map"},
		{"action":"add","temp_id":-2,"parent_id":-1,"title":"Pan"},
		{"action":"link","item_id":-2,"url":"[url-1]","label":"Brief"}]}`))
	plan, err := agents.PlanMessage(c.Context(), models.Map{}, "Map with pan. See https://docs.test/brief", nil, nil, nil)
	if err != nil || plan.Name != "Map" || len(plan.Operations) != 3 || plan.Operations[2].URL != "https://docs.test/brief" {
		t.Fatal(plan, err)
	}
	fake.AssertPromptedText(`"mode":"new_project"`)
}

func TestTypeSafeWire(t *testing.T) {
	c := client(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != "POST" || r.URL.Path != "/v1/evaluate" || r.Header.Get("Authorization") != "Bearer checker-key" {
			t.Error("wrong TypeSafe request")
		}
		for _, key := range []string{`"type":"noul"`, `"type":"choice"`, `"criteria"`, `"c0_clear"`, `"c0_fits"`, `"c0_parent"`, `"i10"`, `[url-`} {
			if !strings.Contains(string(body), key) {
				t.Errorf("missing %s", key)
			}
		}
		if strings.Contains(string(body), "secret.test") || strings.Contains(string(body), "https:") {
			t.Error("URL leak")
		}
		fmt.Fprint(w, `{"answers":{"c0_clear":{"noul":0.95},"c0_fits":{"probability":0.1},"c0_parent":{"choice":"i10","confidence":0.5}}}`)
	})
	state := project()
	state.Items[0].Description = "https://secret.test/option"
	op := models.Operation{Action: "add", TempID: -1, Title: "Keyboard shortcuts", ParentID: new(int64(11)), Description: "See https://secret.test/proposal"}
	result, err := agents.CheckChanges(c.Context(), state, []models.Operation{op})
	if err != nil || result[0].Reason != "placement:11:i10" || *result[0].Proposal.ParentID != 10 || *op.ParentID != 11 {
		t.Fatal(result, err)
	}
}

func TestTypeSafeInvalidResponses(t *testing.T) {
	for _, answer := range []string{`{}`, `{"wrong":{"noul":1}}`, `{"c0_clear":{"choice":"top"}}`, `{"c0_clear":{"noul":1.1}}`, `{"c0_clear":{"noul":-0.1}}`} {
		c := client(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprintf(w, `{"answers":%s}`, answer) })
		if _, err := agents.CheckChanges(c.Context(), models.Map{}, []models.Operation{{Action: "add", Title: "Test"}}); web.StatusOf(err) != 503 {
			t.Fatalf("%s: %v", answer, err)
		}
	}
}

func TestTypeSafeRejectsInvalidChoice(t *testing.T) {
	for _, choice := range []string{`{"choice":"i999","confidence":1}`, `{"choice":"i10","confidence":1.1}`, `{"choice":"i10","probabilities":{"i10":-1}}`} {
		c := client(t, func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprintf(w, `{"answers":{"c0_clear":{"noul":1},"c0_fits":{"noul":0.1},"c0_parent":%s}}`, choice)
		})
		_, err := agents.CheckChanges(c.Context(), project(), []models.Operation{{Action: "add", Title: "Shortcuts", ParentID: new(int64(11))}})
		if web.StatusOf(err) != 503 {
			t.Fatalf("%s: %v", choice, err)
		}
	}
}

func TestCheckerHoldsNearDuplicateAndUnclearTitle(t *testing.T) {
	c := client(t, nil)
	aitest.FakeClassification(c).PreventStray().Respond(aitest.NewClassificationReply().
		Boolean("c0_clear", 1).Boolean("c0_dup_i12", 0.7).Boolean("c1_clear", 0.29))
	got, err := agents.CheckChanges(c.Context(), project(), []models.Operation{
		{Action: "add", Title: "Zoom and pan"},
		{Action: "edit", ItemID: new(int64(11)), Title: "Stuff"},
	})
	if err != nil || got[0].Reason != "duplicate:12" || !strings.Contains(got[0].Text, "#3 “Pan and zoom”") || got[1].Reason != "clarity:11" {
		t.Fatal(got, err)
	}
}

func TestCheckerBatchesRulesAndHoldsDependents(t *testing.T) {
	c := client(t, nil)
	fake := aitest.FakeClassification(c).PreventStray()
	state := project()
	exact := []models.Operation{{Action: "status"}, {Action: "link"}, {Action: "archive"}, {Action: "rule"}, {Action: "relate"}}
	if _, err := agents.CheckChanges(c.Context(), state, exact); err != nil {
		t.Fatal(err)
	}
	fake.AssertNothingClassified()
	for i := int64(1); i <= 151; i++ {
		state.Decisions = append(state.Decisions, models.Decision{ID: i, ItemID: new(int64(10)), Text: "Keep it private."})
	}
	state.Decisions = append(state.Decisions, models.Decision{ID: 152, Text: "Global rule."})
	ops := []models.Operation{
		{Action: "add", TempID: -1, Title: "Transcript archive", ParentID: new(int64(12))},
		{Action: "add", TempID: -2, Title: "Index", ParentID: new(int64(-1))},
		{Action: "status", ItemID: new(int64(-2)), Status: "done"},
		{Action: "add", TempID: -3, Title: "Keyboard shortcuts", ParentID: new(int64(11))},
		{Action: "add", TempID: -4, Title: "Pan and Zoom!"},
	}
	respond := func(req aitest.RecordedClassification) (any, error) {
		reply := aitest.NewClassificationReply()
		if len(req.Questions) > 150 || req.Provider != "typesafe" || req.HasQuestion("c3_rule_d151") || req.HasQuestion("c4_clear") {
			t.Error("wrong questions")
		}
		for _, q := range req.Questions {
			if q.Kind == ai.QuestionChoice {
				reply = reply.Choice(q.Key, "top", 1)
				continue
			}
			score := 0.0
			if strings.HasSuffix(q.Key, "_clear") || strings.HasSuffix(q.Key, "_fits") || q.Key == "c0_rule_d151" {
				score = 1
			}
			reply = reply.Boolean(q.Key, score)
		}
		return reply, nil
	}
	fake.RespondFunc(respond)
	got, err := agents.CheckChanges(c.Context(), state, ops)
	if err != nil {
		t.Fatal(err)
	}
	fake.AssertClassifiedTimes(3)
	fake.AssertClassified(func(req aitest.RecordedClassification) bool { return req.HasQuestion("c1_rule_d151") })
	fake.AssertClassified(func(req aitest.RecordedClassification) bool { return req.HasQuestion("c0_rule_d152") })
	for i, reason := range []string{"conflict:151", "dependency:-1", "dependency:-2", "", "duplicate:12"} {
		if got[i].Reason != reason || reason != "" && (got[i].Action != "ask" || *got[i].Proposal != ops[i]) {
			t.Fatalf("operation %d: %+v", i, got[i])
		}
	}
}
