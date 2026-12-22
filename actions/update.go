package actions

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/str"
	"go.laravel.com/web"

	"app/agents"
	"app/models"
)

func CreateProject(ctx context.Context, userID int64, message string, example bool) (Result, error) {
	var plan agents.Plan
	var err error
	if example {
		plan = examplePlan()
		if message == "" {
			message = "Explore Project Me"
		}
	} else {
		plan, err = agents.PlanMessage(ctx, models.Map{}, message, nil, nil, nil)
		if err != nil {
			return Result{}, err
		}
		plan.Operations, err = prepare(ctx, models.Map{}, nil, plan.Operations)
		if err != nil {
			return Result{}, err
		}
	}
	name := strings.TrimSpace(plan.Name)
	if name == "" {
		name = "New project"
	}
	var prefix strings.Builder
	for _, ch := range strings.ToUpper(str.ASCII(name)) {
		if ch >= 'A' && ch <= 'Z' {
			prefix.WriteRune(ch)
		}
		if prefix.Len() == 3 {
			break
		}
	}
	if prefix.Len() == 0 {
		prefix.WriteString("PM")
	}
	key := prefix.String() + "-" + strings.ToUpper(str.Random(4))
	c := change{message: message, reply: plan.Reply, ops: plan.Operations}
	c.describeQuestions()
	var result Result
	err = db.Transaction(ctx, func(ctx context.Context) error {
		p, err := db.SelectOne[models.Project](ctx, `insert into projects(owner_id,name,key) values (?,?,?) returning *`, userID, name, key)
		if err != nil {
			return err
		}
		result, err = save(ctx, &p, userID, c)
		if err != nil {
			return err
		}
		return SelectProject(ctx, userID, p.ID)
	})
	return result, err
}

func SelectProject(ctx context.Context, userID, id int64) error {
	_, err := db.Table("users").WhereEq("id", userID).Update(ctx, db.Values{"last_project_id": id})
	return err
}

type Request struct {
	Version                int64
	Operation              models.Operation
	KeepDescription        bool
	Message                string
	ExchangeID, QuestionID *int64
	Accept                 bool
	ChangeID               int64
}

func UpdateProject(ctx context.Context, userID, id int64, input Request) (Result, error) {
	var c change
	switch input.Operation.Action {
	case "undo":
		c.undo = input.ChangeID
	case "status", "link", "relate":
		c.ops = []models.Operation{input.Operation}
		c.reply = map[string]string{"status": "Status updated.", "link": "Reference attached.", "relate": "Nodes connected."}[input.Operation.Action]
	default:
		var err error
		c, err = planChange(ctx, userID, id, input)
		if err != nil {
			return Result{}, err
		}
	}
	c.describeQuestions()
	return db.TransactionValue(ctx, func(ctx context.Context) (Result, error) {
		p, err := LockProject(ctx, id)
		if err != nil {
			return Result{}, err
		}
		if err = authorize(ctx, p, userID); err != nil {
			return Result{}, err
		}
		if p.Version != input.Version {
			return Result{}, stale()
		}
		return save(ctx, &p, userID, c)
	})
}

func stale() error { return web.Errorf(409, "The project changed. Reload it and try again.") }

func planChange(ctx context.Context, userID, id int64, input Request) (change, error) {
	var c change
	var all records
	var state models.Map
	var question snapshot
	err := readProject(ctx, id, userID, func(ctx context.Context, p models.Project) error {
		if p.Version != input.Version {
			return stale()
		}
		var err error
		all, err = loadRecords(ctx, id)
		if err != nil {
			return err
		}
		state = all.active(p)
		if input.QuestionID != nil {
			question = all[*input.QuestionID].State.V
			if question.Question == nil {
				return web.Errorf(409, "That question has already been resolved.")
			}
			c.question = *input.QuestionID
			input.ExchangeID = &question.Question.ExchangeID
		}
		if input.ExchangeID != nil {
			c.exchange = *input.ExchangeID
			state.History, err = history(ctx, id, input.ExchangeID)
			if err != nil {
				return err
			}
			if len(state.History) == 0 {
				return web.Errorf(422, "Select a conversation from this project.")
			}
		}
		return nil
	})
	if err != nil {
		return c, err
	}
	op := input.Operation
	for _, ref := range []*int64{op.ItemID, op.ParentID, op.RelatedID} {
		if ref != nil && all[*ref].State.V.Item == nil {
			return c, web.Errorf(422, "Select an active item in this project.")
		}
	}
	switch op.Action {
	case "resolve":
		c.message = question.Question.Text
		c.reply = "Dismissed. The existing scope is unchanged."
		if input.Accept {
			c.batch = question.Review.Batch
			c.reply = "Confirmed."
			c.ops, err = confirm(ctx, state, all, question)
		}
	case "chat":
		plan, e := agents.PlanMessage(ctx, state, input.Message, op.ItemID, input.ExchangeID, input.QuestionID)
		if e != nil {
			return c, e
		}
		c.message, c.reply = input.Message, plan.Reply
		c.ops, err = prepare(ctx, state, all, plan.Operations)
		if len(c.ops) == 0 {
			c.question = 0
		}
	default:
		if op.Action == "edit" && input.KeepDescription {
			op.Description = all[*op.ItemID].State.V.Item.Description
		}
		c.reply = "Map updated."
		c.ops, err = prepare(ctx, state, all, []models.Operation{op})
	}
	return c, err
}

func (c *change) describeQuestions() {
	var pending []string
	for _, op := range c.ops {
		if op.Action == "ask" {
			pending = append(pending, op.Text)
		}
	}
	if len(pending) > 0 {
		c.reply = strings.Join(pending, " ")
		if n := len(c.ops) - len(pending); n > 0 {
			c.reply = fmt.Sprintf("Applied %d changes. %s", n, c.reply)
		}
	}
}
