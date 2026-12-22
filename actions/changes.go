package actions

import (
	"context"
	"maps"
	"reflect"
	"slices"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/models"
)

type Receipt struct {
	Message    string  `json:"message"`
	ItemIDs    []int64 `json:"item_ids"`
	ChangeID   *int64  `json:"change_id"`
	ExchangeID *int64  `json:"exchange_id"`
}

type Result struct {
	Project models.Map `json:"project"`
	Receipt Receipt    `json:"receipt"`
}

type change struct {
	message, reply           string
	ops                      []models.Operation
	exchange, question, undo int64
	batch                    int64
}

type editor struct {
	all                records
	project            *models.Project
	exchange, changeID int64
	temp               map[int64]int64
	lines              []string
	items              []int64
}

func save(ctx context.Context, p *models.Project, userID int64, c change) (Result, error) {
	if c.undo != 0 {
		return undo(ctx, p, userID, c.undo)
	}
	before, err := loadRecords(ctx, p.ID)
	if err != nil {
		return Result{}, err
	}
	id, err := db.Table("changes").InsertGetID(ctx, db.Values{
		"project_id": p.ID, "user_id": userID, "message": c.message, "reply": c.reply, "created_at": date.Now(ctx),
	})
	if err != nil {
		return Result{}, err
	}
	if c.exchange == 0 {
		c.exchange = id
	}
	e := editor{all: maps.Clone(before), project: p, changeID: id, exchange: c.exchange, temp: make(map[int64]int64), lines: []string{}, items: []int64{}}
	if err = e.apply(ctx, c); err != nil {
		return Result{}, err
	}
	if err = e.all.validate(); err != nil {
		return Result{}, err
	}
	changed, err := e.persist(ctx, before)
	if err != nil {
		return Result{}, err
	}
	if c.message == "" {
		c.message = summary(e.lines)
	}
	_, err = db.Table("changes").WhereEq("id", id).Update(ctx, db.Values{
		"message": c.message, "exchange_id": c.exchange, "changes": db.NewJSON(e.lines), "item_ids": db.NewJSON(e.items), "undoable": changed,
	})
	if err != nil {
		return Result{}, err
	}
	return finish(ctx, p, e.all, Receipt{Message: c.reply, ItemIDs: e.items, ChangeID: &id, ExchangeID: &c.exchange})
}

func finish(ctx context.Context, p *models.Project, all records, receipt Receipt) (Result, error) {
	if err := BumpProject(ctx, p); err != nil {
		return Result{}, err
	}
	state, err := all.complete(ctx, *p)
	return Result{Project: state, Receipt: receipt}, err
}

func (e *editor) persist(ctx context.Context, before records) (bool, error) {
	rows := []db.Values{}
	for id, current := range e.all {
		old := before[id]
		if reflect.DeepEqual(old.State, current.State) {
			continue
		}
		row := db.Values{"project_id": e.project.ID, "record_id": id, "change_id": e.changeID, "previous": nil, "state": nil}
		if old.Writer != 0 {
			row["previous"] = old.Writer
		}
		if current.State.V != (snapshot{}) {
			row["state"] = current.State
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return false, nil
	}
	for batch := range slices.Chunk(rows, 500) {
		if err := db.Table("change_records").Insert(ctx, batch...); err != nil {
			return false, err
		}
	}
	_, err := db.Exec(ctx, `update project_records r set writer=c.change_id from change_records c
		where c.project_id=? and c.change_id=? and r.id=c.record_id`, e.project.ID, e.changeID)
	return true, err
}

func undo(ctx context.Context, p *models.Project, userID, changeID int64) (Result, error) {
	ok, err := db.Table("changes").WhereEq("project_id", p.ID).WhereEq("id", changeID).WhereEq("undoable", true).WhereNull("undone_at").Exists(ctx)
	if err != nil {
		return Result{}, err
	}
	if !ok {
		return Result{}, web.Errorf(422, "This change cannot be undone.")
	}
	// Compare writer IDs, not values: a later edit may have restored the exact same text.
	rows, err := db.Select[struct {
		ID                     int64
		Current, Item, NewRule bool
	}](ctx, `select r.id,r.writer is not distinct from c.change_id as current,
		(c.state->'item' is not null or prior.state->'item' is not null) as item,
		(c.state->'decision' is not null and c.previous is null) as new_rule
		from change_records c join project_records r on r.id=c.record_id
		left join change_records prior on prior.project_id=c.project_id and prior.record_id=r.id and prior.change_id=c.previous
		where c.project_id=? and c.change_id=? order by r.id`, p.ID, changeID)
	if err != nil {
		return Result{}, err
	}
	items := []int64{}
	removedRules := map[int64]bool{}
	for _, r := range rows {
		if !r.Current {
			return Result{}, web.Errorf(422, "Later work changed the same records. Undo would overwrite it.")
		}
		if r.Item {
			items = append(items, r.ID)
		}
		if r.NewRule {
			removedRules[r.ID] = true
		}
	}
	_, err = db.Exec(ctx, `update project_records r set writer=c.previous from change_records c
		where c.project_id=? and c.change_id=? and r.id=c.record_id`, p.ID, changeID)
	if err != nil {
		return Result{}, err
	}
	all, err := loadRecords(ctx, p.ID)
	if err != nil {
		return Result{}, err
	}
	if err = all.validate(); err != nil {
		return Result{}, err
	}
	for _, r := range all {
		q := r.State.V.Question
		if q != nil && q.DecisionID != nil && removedRules[*q.DecisionID] {
			return Result{}, web.Errorf(422, "An open question still depends on this rule.")
		}
	}
	_, err = db.Table("changes").WhereEq("id", changeID).Update(ctx, db.Values{"undone_at": date.Now(ctx), "undone_by": userID, "undoable": false})
	if err != nil {
		return Result{}, err
	}
	return finish(ctx, p, all, Receipt{Message: "Change reversed.", ItemIDs: items})
}

func (all records) validate() error {
	visited := map[int64]int64{}
	for id, r := range all {
		s := r.State.V
		if item := s.Item; item != nil {
			for node := item; node != nil; {
				if visited[node.ID] == id {
					return web.Errorf(422, "“%s” cannot be placed inside itself.", item.Title)
				}
				if visited[node.ID] != 0 {
					break
				}
				visited[node.ID] = id
				if node.ParentID == nil {
					break
				}
				node = all[*node.ParentID].State.V.Item
				if node == nil {
					return web.Errorf(422, "“%s” needs an active parent.", item.Title)
				}
			}
			for _, other := range item.RelatedIDs {
				to := all[other].State.V.Item
				if to == nil || !slices.Contains(to.RelatedIDs, id) {
					return web.Errorf(422, "Both ends of a relation must be active.")
				}
			}
		}
		if rule := s.Decision; rule != nil && rule.ItemID != nil && all[*rule.ItemID].State.V.Item == nil {
			return web.Errorf(422, "Rule “%s” needs an active item.", rule.Text)
		}
		if q := s.Question; q != nil {
			refs := []*int64{q.ItemID}
			if op := q.Proposal; op != nil {
				refs = append(refs, op.ItemID, op.ParentID, op.RelatedID)
			}
			for _, ref := range refs {
				if ref != nil && *ref > 0 && all[*ref].State.V.Item == nil {
					return web.Errorf(422, "Question “%s” needs an active item.", q.Text)
				}
			}
		}
	}
	return nil
}
