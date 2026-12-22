package actions

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"go.laravel.com/web"

	"app/agents"
	"app/models"
)

// Review metadata is stored beside the question, never sent to the browser or planner.
type review struct {
	Batch  int64
	Reason string
	Source int64
	Impact map[int64]int64
}

func (e *editor) ask(op models.Operation, id, batch int64) error {
	q := models.Question{ID: id, ItemID: op.ItemID, DecisionID: op.DecisionID, Text: op.Text, ExchangeID: e.exchange}
	if batch == 0 {
		batch = e.changeID
	}
	meta := review{Batch: batch, Reason: op.Reason}
	if op.Proposal != nil {
		proposal := *op.Proposal
		rewrite(&proposal, e.temp)
		q.Proposal = &proposal
		switch proposal.Action {
		case "edit":
			if proposal.ItemID != nil {
				meta.Source = e.all[*proposal.ItemID].Writer
			}
		case "archive":
			if proposal.ItemID == nil || e.all[*proposal.ItemID].State.V.Item == nil {
				return web.Errorf(422, "Select an active item.")
			}
			branch := e.all.branch(*proposal.ItemID, 0)
			if branch.prompt() == op.Text {
				meta.Impact = branch.writers
			}
		case "rule":
			if proposal.ItemID != nil {
				meta.Source = e.all[*proposal.ItemID].Writer
			}
		}
	}
	e.put(id, snapshot{Question: &q, Review: &meta})
	e.line("Opened question: %s", q.Text)
	e.touch(q.ItemID)
	return nil
}

func (e *editor) release(batch int64) {
	for id, r := range e.all {
		s := r.State.V
		if s.Question == nil || s.Question.Proposal == nil || s.Review.Batch != batch {
			continue
		}
		q, meta, op := *s.Question, *s.Review, *s.Question.Proposal
		rewrite(&op, e.temp)
		if op == *q.Proposal {
			continue
		}
		if op.Action == "edit" && op.ItemID != nil && *q.Proposal.ItemID < 0 {
			meta.Source = e.all[*op.ItemID].Writer
		}
		q.Proposal = &op
		e.put(id, snapshot{Question: &q, Review: &meta})
	}
}

func confirm(ctx context.Context, state models.Map, all records, s snapshot) ([]models.Operation, error) {
	q := s.Question
	if q.Proposal == nil {
		return nil, web.Errorf(422, "Reply to this question with a specific change.")
	}
	op := *q.Proposal
	for _, ref := range []*int64{op.ItemID, op.ParentID, op.RelatedID} {
		if ref != nil && *ref < 0 {
			return nil, web.Errorf(422, "Resolve the earlier addition first, or reply with an existing item.")
		}
	}
	switch op.Action {
	case "archive":
		b := all.branch(*op.ItemID, q.ID)
		if !maps.Equal(b.writers, s.Review.Impact) {
			return []models.Operation{{Action: "ask", ItemID: op.ItemID, Text: b.prompt(), Proposal: &op}}, nil
		}
		return []models.Operation{op}, nil
	case "rule":
		if op.ItemID != nil && all[*op.ItemID].Writer != s.Review.Source {
			return prepare(ctx, state, all, []models.Operation{op})
		}
		if s.Review.Reason == "rule" {
			return []models.Operation{op}, nil
		}
	case "edit":
		if all[*op.ItemID].Writer != s.Review.Source {
			return nil, web.Errorf(422, "This item changed. Review the latest text and propose a new edit.")
		}
	}
	if q.DecisionID != nil && all[*q.DecisionID].State.V.Decision != nil {
		return nil, web.Errorf(422, "This rule is still active. Propose a replacement or adjust your request in chat.")
	}
	checked, err := prepare(ctx, state, all, []models.Operation{op})
	if err != nil {
		return nil, err
	}
	if len(checked) == 1 && checked[0].Action == "ask" && checked[0].DecisionID == nil &&
		checked[0].Reason != "" && checked[0].Reason == s.Review.Reason && reflect.DeepEqual(checked[0].Proposal, q.Proposal) {
		return []models.Operation{op}, nil
	}
	return checked, nil
}

func prepare(ctx context.Context, state models.Map, all records, ops []models.Operation) ([]models.Operation, error) {
	checked, err := agents.CheckChanges(ctx, state, ops)
	if err != nil {
		return nil, err
	}
	for i, op := range checked {
		var text string
		switch op.Action {
		case "archive":
			if op.ItemID == nil || all[*op.ItemID].State.V.Item == nil {
				return nil, web.Errorf(422, "Select an active item.")
			}
			text = all.branch(*op.ItemID, 0).prompt()
		case "rule":
			scope := "the project"
			if op.ItemID != nil {
				item := all[*op.ItemID].State.V.Item
				if item == nil {
					return nil, web.Errorf(422, "Select an active item.")
				}
				scope = item.Title
			}
			text = "Confirm this rule for " + scope + ": " + op.Text
		default:
			continue
		}
		checked[i] = models.Operation{Action: "ask", Text: text, ItemID: op.ItemID, DecisionID: op.DecisionID, Reason: op.Action, Proposal: &op}
	}
	return checked, nil
}

type branch struct {
	items     []models.Item
	rules     []models.Decision
	questions []models.Question
	writers   map[int64]int64
}

func (all records) branch(root, exclude int64) branch {
	state := all.active(models.Project{})
	children := map[int64][]models.Item{}
	for _, item := range state.Items {
		if item.ParentID != nil {
			children[*item.ParentID] = append(children[*item.ParentID], item)
		}
	}
	b := branch{items: []models.Item{*all[root].State.V.Item}, writers: map[int64]int64{root: all[root].Writer}}
	for i := 0; i < len(b.items); i++ {
		for _, child := range children[b.items[i].ID] {
			if b.writers[child.ID] != 0 {
				continue
			}
			b.items = append(b.items, child)
			b.writers[child.ID] = all[child.ID].Writer
		}
	}
	inside := func(ref *int64) bool { return ref != nil && b.writers[*ref] != 0 }
	for _, rule := range state.Decisions {
		if inside(rule.ItemID) {
			b.rules = append(b.rules, rule)
			b.writers[rule.ID] = all[rule.ID].Writer
		}
	}
	for _, q := range state.Questions {
		if q.ID == exclude {
			continue
		}
		op := q.Proposal
		if inside(q.ItemID) || inside(q.DecisionID) || op != nil && (inside(op.ItemID) || inside(op.ParentID) || inside(op.RelatedID)) {
			b.questions = append(b.questions, q)
			b.writers[q.ID] = all[q.ID].Writer
		}
	}
	return b
}

func (b branch) prompt() string {
	titles := []string{}
	links := 0
	for _, item := range b.items {
		if len(titles) < 8 {
			titles = append(titles, item.Title)
		}
		links += len(item.Links)
	}
	name := strings.Join(titles, ", ")
	if len(b.items) > 8 {
		name += fmt.Sprintf(" and %d more items", len(b.items)-8)
	}
	return fmt.Sprintf("Archive %s? This retires %d rules, closes %d questions and hides %d references. Move any work you want to keep first.", name, len(b.rules), len(b.questions), links)
}

func (e *editor) archive(root models.Item) {
	b := e.all.branch(root.ID, 0)
	suffix := ""
	if n := len(b.items) - 1; n == 1 {
		suffix = " and 1 nested item"
	} else if n > 1 {
		suffix = fmt.Sprintf(" and %d nested items", n)
	}
	e.line("Archived %s%s", label(root), suffix)
	for _, rule := range b.rules {
		e.line("Retired rule “%s” with the archived branch", rule.Text)
	}
	for _, q := range b.questions {
		e.line("Closed question “%s” with the archived branch", q.Text)
	}
	for id := range b.writers {
		e.put(id, snapshot{})
	}
	for id, r := range e.all {
		item := r.State.V.Item
		if item == nil || len(item.RelatedIDs) == 0 {
			continue
		}
		copy := *item
		copy.RelatedIDs = slices.DeleteFunc(slices.Clone(item.RelatedIDs), func(ref int64) bool { return b.writers[ref] != 0 })
		if len(copy.RelatedIDs) != len(item.RelatedIDs) {
			e.put(id, snapshot{Item: &copy})
		}
	}
}
