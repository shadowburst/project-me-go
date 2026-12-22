package models

import (
	"context"
	"time"

	"go.laravel.com/db"
)

type Project struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Key        string `json:"key"`
	OwnerID    int64  `json:"owner_id"`
	Version    int64  `json:"version"`
	NextNumber int64  `json:"-"`
}

func AccessibleProjects(userID int64) *db.Query {
	return db.Table("projects").WhereRaw("owner_id = ? or id in (select project_id from project_user where user_id = ?)", userID, userID)
}

func IsMember(ctx context.Context, projectID, userID int64) (bool, error) {
	return AccessibleProjects(userID).WhereEq("id", projectID).Exists(ctx)
}

type Map struct {
	Project
	Items     []Item         `json:"items"`
	Decisions []Decision     `json:"decisions"`
	Questions []Question     `json:"questions"`
	History   []HistoryEntry `json:"history"`
	Members   []Member       `json:"members"`
}

type Member struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type Item struct {
	ID          int64   `json:"id"`
	Number      int64   `json:"number"`
	ParentID    *int64  `json:"parent_id"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Status      string  `json:"status"`
	Links       []Link  `json:"links"`
	RelatedIDs  []int64 `json:"related_ids"`
}

type Link struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

type Decision struct {
	ID     int64  `json:"id"`
	ItemID *int64 `json:"item_id"`
	Text   string `json:"text"`
}

type Question struct {
	ID         int64      `json:"id"`
	ItemID     *int64     `json:"item_id"`
	DecisionID *int64     `json:"decision_id"`
	ExchangeID int64      `json:"exchange_id"`
	Text       string     `json:"text"`
	Proposal   *Operation `json:"proposal"`
}

type Operation struct {
	Action      string     `json:"action"`
	ItemID      *int64     `json:"item_id"`
	ParentID    *int64     `json:"parent_id"`
	RelatedID   *int64     `json:"related_id,omitempty"`
	DecisionID  *int64     `json:"decision_id,omitempty"`
	TempID      int64      `json:"temp_id,omitzero"`
	Title       string     `json:"title,omitempty"`
	Description string     `json:"description"`
	Status      string     `json:"status,omitempty"`
	Label       string     `json:"label,omitempty"`
	URL         string     `json:"url,omitempty"`
	Text        string     `json:"text,omitempty"`
	Reason      string     `json:"-"`
	Proposal    *Operation `json:"-"`
}

type HistoryEntry struct {
	ID         int64     `json:"id"`
	Actor      string    `json:"actor"`
	Message    string    `json:"message"`
	Reply      string    `json:"reply"`
	ItemIDs    []int64   `json:"item_ids"`
	ExchangeID int64     `json:"exchange_id"`
	Undoable   bool      `json:"undoable"`
	CreatedAt  time.Time `json:"created_at"`
	Changes    []string  `json:"changes"`
}
