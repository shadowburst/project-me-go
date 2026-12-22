package actions

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/models"
)

func (e *editor) apply(ctx context.Context, c change) error {
	if c.question != 0 {
		q := e.all[c.question].State.V.Question
		if q == nil {
			return web.Errorf(409, "Someone already resolved this question.")
		}
		e.put(c.question, snapshot{})
		e.line("Resolved question: %s", q.Text)
		e.touch(q.ItemID)
	}
	count := 0
	for _, op := range c.ops {
		switch op.Action {
		case "add", "rule", "ask":
			count++
		}
	}
	var ids []int64
	if count > 0 {
		var err error
		ids, err = db.Select[int64](ctx, `insert into project_records(project_id) select ? from generate_series(1,?::int) returning id`, e.project.ID, count)
		if err != nil {
			return err
		}
		slices.Sort(ids)
	}
	for _, op := range c.ops {
		var id int64
		switch op.Action {
		case "add", "rule", "ask":
			id, ids = ids[0], ids[1:]
		}
		rewrite(&op, e.temp)
		if err := e.execute(op, id, c.batch); err != nil {
			return err
		}
	}
	if c.batch != 0 && len(e.temp) > 0 {
		e.release(c.batch)
	}
	return nil
}

func rewrite(op *models.Operation, temp map[int64]int64) {
	for _, ref := range []**int64{&op.ItemID, &op.RelatedID, &op.ParentID} {
		if *ref != nil {
			if id, ok := temp[**ref]; ok {
				*ref = &id
			}
		}
	}
}

func (e *editor) execute(op models.Operation, id, batch int64) error {
	for _, ref := range []*int64{op.ItemID, op.ParentID, op.RelatedID} {
		if ref != nil && e.all[*ref].State.V.Item == nil {
			return web.Errorf(422, "Item %d is not an active item in this project.", *ref)
		}
	}
	if op.DecisionID != nil && e.all[*op.DecisionID].State.V.Decision == nil {
		return web.Errorf(422, "This rule is not active in this project.")
	}
	switch op.Action {
	case "add":
		if op.TempID != 0 {
			if op.TempID > 0 || e.temp[op.TempID] != 0 {
				return web.Errorf(422, "Invalid or duplicate temporary ID.")
			}
			e.temp[op.TempID] = id
		}
		item := models.Item{ID: id, Number: e.project.NextNumber, Title: op.Title, Description: op.Description, ParentID: op.ParentID, Status: "planned", Links: []models.Link{}, RelatedIDs: []int64{}}
		e.project.NextNumber++
		e.put(id, snapshot{Item: &item})
		e.touch(&id)
		if op.ParentID == nil {
			e.line("Added %s at the top level", label(item))
		} else {
			e.line("Added %s under %s", label(item), e.scope(op.ParentID))
		}
		return nil
	case "ask":
		return e.ask(op, id, batch)
	case "rule":
		scope := "the project"
		if op.ItemID != nil {
			scope = e.scope(op.ItemID)
		}
		if op.DecisionID != nil {
			old := e.all[*op.DecisionID].State.V.Decision
			e.line("Replaced rule “%s” with “%s” for %s", old.Text, op.Text, scope)
			e.put(old.ID, snapshot{})
		} else {
			e.line("Added rule “%s” for %s", op.Text, scope)
		}
		e.put(id, snapshot{Decision: &models.Decision{ID: id, ItemID: op.ItemID, Text: op.Text}})
		e.touch(op.ItemID)
		return nil
	}
	if op.ItemID == nil {
		return web.Errorf(422, "Select an active item.")
	}
	item := *e.all[*op.ItemID].State.V.Item
	e.touch(&item.ID)
	switch op.Action {
	case "edit":
		if item.Title != op.Title {
			e.line("Renamed #%d from “%s” to “%s”", item.Number, item.Title, op.Title)
			item.Title = op.Title
		}
		if item.Description != op.Description {
			before, after := short(item.Description, 160), short(op.Description, 160)
			switch {
			case before == "":
				e.line("Added a description to %s: “%s”", label(item), after)
			case after == "":
				e.line("Removed the description of %s (was “%s”)", label(item), before)
			default:
				e.line("Changed the description of %s from “%s” to “%s”", label(item), before, after)
			}
			item.Description = op.Description
		}
	case "status":
		e.line("Changed the status of %s from %s to %s", label(item), strings.ReplaceAll(item.Status, "_", " "), strings.ReplaceAll(op.Status, "_", " "))
		item.Status = op.Status
	case "link":
		item.Links = slices.DeleteFunc(slices.Clone(item.Links), func(l models.Link) bool { return l.URL == op.URL })
		item.Links = append(item.Links, models.Link{Label: op.Label, URL: op.URL})
		e.line("Linked “%s” to %s", op.Label, label(item))
	case "relate":
		if op.RelatedID == nil || *op.RelatedID == item.ID {
			return web.Errorf(422, "Select a different item.")
		}
		other := *e.all[*op.RelatedID].State.V.Item
		e.touch(&other.ID)
		if slices.Contains(item.RelatedIDs, other.ID) {
			return nil
		}
		item.RelatedIDs = append(slices.Clone(item.RelatedIDs), other.ID)
		other.RelatedIDs = append(slices.Clone(other.RelatedIDs), item.ID)
		e.put(other.ID, snapshot{Item: &other})
		e.line("Related %s and %s", label(item), label(other))
	case "move":
		e.line("Moved %s from %s to %s", label(item), e.scope(item.ParentID), e.scope(op.ParentID))
		item.ParentID = op.ParentID
	case "archive":
		e.archive(item)
		return nil
	default:
		return web.Errorf(422, "Unknown action.")
	}
	e.put(item.ID, snapshot{Item: &item})
	return nil
}

func (e *editor) put(id int64, s snapshot) {
	e.all[id] = record{ID: id, State: db.NewJSON(s), Writer: e.changeID}
}

func (e *editor) touch(id *int64) {
	if id != nil && !slices.Contains(e.items, *id) {
		e.items = append(e.items, *id)
	}
}

func (e *editor) line(format string, args ...any) {
	e.lines = append(e.lines, fmt.Sprintf(format, args...))
}

func (e *editor) scope(id *int64) string {
	if id == nil {
		return "the top level"
	}
	return label(*e.all[*id].State.V.Item)
}

func label(item models.Item) string { return fmt.Sprintf("#%d “%s”", item.Number, item.Title) }

func short(text string, n int) string {
	r := []rune(strings.Join(strings.Fields(text), " "))
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return string(r)
}

func summary(lines []string) string {
	if len(lines) == 0 {
		return "Updated the project"
	}
	first := short(lines[0], 200)
	switch len(lines) {
	case 1:
		return first
	case 2:
		return first + " and 1 more change"
	default:
		return fmt.Sprintf("%s and %d more changes", first, len(lines)-1)
	}
}
