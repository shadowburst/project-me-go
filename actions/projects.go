package actions

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/events"
	"app/models"
)

func LockProject(ctx context.Context, id int64) (models.Project, error) {
	return db.Table("projects").WhereEq("id", id).LockForUpdate().First[models.Project](ctx)
}

func BumpProject(ctx context.Context, p *models.Project) error {
	p.Version++
	_, err := db.Table("projects").WhereEq("id", p.ID).Update(ctx, db.Values{
		"version": p.Version, "next_number": p.NextNumber, "updated_at": date.Now(ctx),
	})
	if err != nil {
		return err
	}
	return events.ProjectChanged(ctx, p.ID, p.Version)
}

func authorize(ctx context.Context, p models.Project, userID int64) error {
	if p.OwnerID == userID {
		return nil
	}
	ok, err := models.IsMember(ctx, p.ID, userID)
	if err != nil {
		return err
	}
	if !ok {
		return web.Errorf(403, "You do not have access to this project.")
	}
	return nil
}

// Hold a shared lock only while reading the snapshot, never during provider calls.
func readProject(ctx context.Context, id, userID int64, read func(context.Context, models.Project) error) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		p, err := db.Table("projects").WhereEq("id", id).SharedLock().First[models.Project](ctx)
		if err != nil {
			return err
		}
		if err = authorize(ctx, p, userID); err != nil {
			return err
		}
		return read(ctx, p)
	})
}

func GetMap(ctx context.Context, id, userID int64) (state models.Map, err error) {
	err = readProject(ctx, id, userID, func(ctx context.Context, p models.Project) error {
		var e error
		state, e = ProjectMap(ctx, p)
		return e
	})
	return
}

type snapshot struct {
	Item     *models.Item     `json:"item,omitempty"`
	Decision *models.Decision `json:"decision,omitempty"`
	Question *models.Question `json:"question,omitempty"`
	Review   *review          `json:"review,omitempty"`
}

type record struct {
	ID     int64
	Writer int64
	State  db.JSON[snapshot]
}

type records map[int64]record

func loadRecords(ctx context.Context, id int64) (records, error) {
	rows, err := db.Select[record](ctx, `select r.id,r.writer,c.state from project_records r
		join change_records c on c.project_id=r.project_id and c.record_id=r.id and c.change_id=r.writer
		where r.project_id=? and c.state is not null`, id)
	if err != nil {
		return nil, err
	}
	all := make(records, len(rows))
	for _, r := range rows {
		all[r.ID] = r
	}
	return all, nil
}

func (all records) active(p models.Project) models.Map {
	state := models.Map{Project: p, Items: []models.Item{}, Decisions: []models.Decision{}, Questions: []models.Question{}}
	for _, r := range all {
		s := r.State.V
		switch {
		case s.Item != nil:
			state.Items = append(state.Items, *s.Item)
		case s.Decision != nil:
			state.Decisions = append(state.Decisions, *s.Decision)
		case s.Question != nil:
			state.Questions = append(state.Questions, *s.Question)
		}
	}
	slices.SortFunc(state.Items, func(a, b models.Item) int { return cmp.Compare(a.Number, b.Number) })
	slices.SortFunc(state.Decisions, func(a, b models.Decision) int { return cmp.Compare(a.ID, b.ID) })
	slices.SortFunc(state.Questions, func(a, b models.Question) int { return cmp.Compare(b.ID, a.ID) })
	return state
}

func history(ctx context.Context, id int64, exchange *int64) ([]models.HistoryEntry, error) {
	query := db.Table("changes").Join("users", "users.id", "=", "changes.user_id").
		WhereEq("project_id", id).WhereNull("undone_at").OrderByDesc("changes.id")
	if exchange != nil {
		query = query.WhereEq("exchange_id", *exchange).Limit(6)
	}
	rows, err := query.Select("changes.id", "users.name as actor", "message", "reply", "item_ids", "exchange_id", "undoable", "changes.created_at", "changes.changes").Get[struct {
		ID, ExchangeID        int64
		Actor, Message, Reply string
		ItemIDs               db.JSON[[]int64] `db:"item_ids"`
		Changes               db.JSON[[]string]
		Undoable              bool
		CreatedAt             time.Time
	}](ctx)
	out := make([]models.HistoryEntry, len(rows))
	for i, r := range rows {
		out[i] = models.HistoryEntry{ID: r.ID, ExchangeID: r.ExchangeID, Actor: r.Actor, Message: r.Message, Reply: r.Reply, ItemIDs: r.ItemIDs.V, Changes: r.Changes.V, Undoable: r.Undoable, CreatedAt: r.CreatedAt}
	}
	return out, err
}

// ProjectMap requires a project lock and a membership check in the same transaction.
func ProjectMap(ctx context.Context, p models.Project) (models.Map, error) {
	all, err := loadRecords(ctx, p.ID)
	if err != nil {
		return models.Map{}, err
	}
	return all.complete(ctx, p)
}

func (all records) complete(ctx context.Context, p models.Project) (models.Map, error) {
	state := all.active(p)
	var err error
	state.History, err = history(ctx, p.ID, nil)
	if err != nil {
		return state, err
	}
	state.Members, err = db.Select[models.Member](ctx, `select id,name,email from users where id=? or id in
		(select user_id from project_user where project_id=?) order by id`, p.OwnerID, p.ID)
	return state, err
}

type Version struct {
	ID        int64           `json:"id"`
	Actor     string          `json:"actor"`
	CreatedAt time.Time       `json:"created_at"`
	State     json.RawMessage `json:"state"`
}

func Versions(ctx context.Context, userID, projectID, itemID int64) (versions []Version, err error) {
	err = readProject(ctx, projectID, userID, func(ctx context.Context, p models.Project) error {
		var e error
		versions, e = db.Select[Version](ctx, `select c.id,u.name as actor,c.created_at,
			(cr.state->'item') - 'id' - 'number' as state
			from change_records cr join changes c on c.id=cr.change_id
			join users u on u.id=c.user_id
			join project_records r on r.id=cr.record_id
			join change_records live on live.record_id=r.id and live.change_id=r.writer and live.project_id=r.project_id
			where cr.project_id=? and cr.record_id=? and c.undone_at is null
			and live.state->'item' is not null and cr.state->'item' is not null order by c.id`, p.ID, itemID)
		if e != nil {
			return e
		}
		if len(versions) == 0 {
			return web.Errorf(404, "Item not found.")
		}
		return nil
	})
	return
}
