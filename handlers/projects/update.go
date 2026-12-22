package projects

import (
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type update struct {
	Version     *int64                        `json:"version"`
	Action      string                        `json:"action"`
	ItemID      *int64                        `json:"item_id"`
	ParentID    validation.Sometimes[*int64]  `json:"parent_id"`
	RelatedID   *int64                        `json:"related_id"`
	DecisionID  *int64                        `json:"decision_id"`
	ExchangeID  *int64                        `json:"exchange_id"`
	QuestionID  *int64                        `json:"question_id"`
	ChangeID    *int64                        `json:"change_id"`
	Accept      *bool                         `json:"accept"`
	Title       string                        `json:"title"`
	Description validation.Sometimes[*string] `json:"description"`
	Status      string                        `json:"status"`
	Text        string                        `json:"text"`
	Message     string                        `json:"message"`
	Label       string                        `json:"label"`
	URL         string                        `json:"url"`
}

func valid(text string, limit int) bool {
	return strings.TrimSpace(text) != "" && utf8.RuneCountInString(text) <= limit && !strings.ContainsRune(text, 0)
}

func (f update) request() (actions.Request, error) {
	var req actions.Request
	if f.Version == nil || *f.Version < 0 {
		return req, web.Errorf(422, "A nonnegative version is required.")
	}
	req.Version = *f.Version
	for _, ref := range []*int64{f.ItemID, f.ParentID.Value, f.RelatedID, f.DecisionID, f.ExchangeID, f.QuestionID, f.ChangeID} {
		if ref != nil && *ref < 1 {
			return req, web.Errorf(422, "IDs must be positive integers.")
		}
	}
	op := models.Operation{Action: f.Action}
	switch f.Action {
	case "edit", "move", "status", "link", "relate", "archive":
		if f.ItemID == nil {
			return req, web.Errorf(422, "Select an active item.")
		}
		op.ItemID = f.ItemID
	}
	switch f.Action {
	case "chat":
		if !valid(f.Message, 16000) {
			return req, web.Errorf(422, "Write a message of up to 16,000 characters.")
		}
		req.Message, req.ExchangeID, req.QuestionID = f.Message, f.ExchangeID, f.QuestionID
		op.ItemID = f.ItemID
	case "add", "edit":
		if !valid(f.Title, 180) {
			return req, web.Errorf(422, "Enter a title of up to 180 characters.")
		}
		op.Title = f.Title
		if f.Action == "add" {
			op.ParentID = f.ParentID.Value
		}
		req.KeepDescription = !f.Description.Present
		if text := f.Description.Value; text != nil {
			if utf8.RuneCountInString(*text) > 5000 || strings.ContainsRune(*text, 0) {
				return req, web.Errorf(422, "Enter a description of up to 5,000 characters.")
			}
			op.Description = *text
		}
	case "move":
		if !f.ParentID.Present {
			return req, web.Errorf(422, "Choose a parent or the top level.")
		}
		op.ParentID = f.ParentID.Value
	case "status":
		if f.Status != "planned" && f.Status != "in_progress" && f.Status != "done" {
			return req, web.Errorf(422, "Select a valid status.")
		}
		op.Status = f.Status
	case "relate":
		if f.RelatedID == nil {
			return req, web.Errorf(422, "Select a related item.")
		}
		op.RelatedID = f.RelatedID
	case "link":
		u, err := url.Parse(f.URL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || !valid(f.URL, 8192) || strings.IndexFunc(f.URL, unicode.IsSpace) >= 0 || !valid(f.Label, 255) {
			return req, web.Errorf(422, "Enter an HTTPS URL and a short label.")
		}
		op.Label, op.URL = f.Label, f.URL
	case "archive":
	case "rule":
		if !valid(f.Text, 2000) {
			return req, web.Errorf(422, "Enter a rule of up to 2,000 characters.")
		}
		op.ItemID, op.DecisionID, op.Text = f.ItemID, f.DecisionID, f.Text
	case "undo":
		if f.ChangeID == nil || f.QuestionID != nil || f.ExchangeID != nil {
			return req, web.Errorf(422, "Undo one change on its own.")
		}
		req.ChangeID = *f.ChangeID
	case "resolve":
		if f.QuestionID == nil || f.Accept == nil {
			return req, web.Errorf(422, "Accept or dismiss an open question.")
		}
		req.Accept, req.QuestionID = *f.Accept, f.QuestionID
	default:
		return req, web.Errorf(422, "Unknown action.")
	}
	req.Operation = op
	return req, nil
}
