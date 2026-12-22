package agents

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"app/models"
)

var rawURL = regexp.MustCompile("(?i)(?:[a-z][a-z0-9+.\\-]*://|www\\.)[^\\s<>\"'`]+")
var placeholder = regexp.MustCompile(`\[url-\d+\]`)
var urlOrPlaceholder = regexp.MustCompile(rawURL.String() + "|" + placeholder.String())

type redactor struct {
	keys      map[string]string
	message   map[string]string
	source    map[int64]map[string]string
	shortened map[int64]bool
}

func newRedactor() *redactor {
	return &redactor{map[string]string{}, map[string]string{}, map[int64]map[string]string{}, map[int64]bool{}}
}

func (r *redactor) hide(text string, allowed map[string]string) string {
	return urlOrPlaceholder.ReplaceAllStringFunc(text, func(match string) string {
		if match[0] == '[' {
			return "the link"
		}
		url := strings.TrimRight(match, ".,;:!?)]}")
		key := r.keys[url]
		if key == "" {
			key = fmt.Sprintf("[url-%d]", len(r.keys)+1)
			r.keys[url] = key
		}
		if allowed != nil {
			allowed[key] = url
		}
		return key + match[len(url):]
	})
}

func clean(text string, allowed map[string]string) string {
	text = rawURL.ReplaceAllString(text, "the link")
	return strings.TrimSpace(placeholder.ReplaceAllStringFunc(text, func(key string) string {
		return cmp.Or(allowed[key], "the link")
	}))
}

func limit(text string, n int) string {
	if utf8.RuneCountInString(text) <= n {
		return text
	}
	return string([]rune(text)[:n-3]) + "..."
}

func (r *redactor) short(text string, n int) string {
	return limit(r.hide(text, nil), n)
}

type itemIndex map[int64]models.Item

func indexItems(items []models.Item) itemIndex {
	index := make(itemIndex, len(items))
	for _, item := range items {
		index[item.ID] = item
	}
	return index
}

func id(ref *int64) int64 {
	if ref == nil {
		return 0
	}
	return *ref
}

func (items itemIndex) ancestors(refs ...*int64) map[int64]bool {
	seen := map[int64]bool{}
	for _, ref := range refs {
		for current := id(ref); current != 0 && !seen[current]; current = id(items[current].ParentID) {
			seen[current] = true
		}
	}
	return seen
}

func words(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(c rune) bool {
		return !unicode.IsLetter(c) && !unicode.IsNumber(c)
	})
}

func tokens(text string) map[string]bool {
	set := map[string]bool{}
	for _, word := range words(rawURL.ReplaceAllString(text, "")) {
		if utf8.RuneCountInString(word) >= 3 && word != "and" && word != "the" {
			set[word] = true
		}
	}
	return set
}

func overlap(a, b map[string]bool) int {
	n := 0
	for word := range a {
		if b[word] {
			n++
		}
	}
	return n
}

func selectItems(items []models.Item, message string, focus *int64) []models.Item {
	if len(items) <= 300 {
		return items
	}
	index := indexItems(items)
	near := index.ancestors(focus)
	parent := id(index[id(focus)].ParentID)
	scores := map[int64]int{}
	query := tokens(message)
	for _, item := range items {
		scores[item.ID] += 20 * overlap(query, tokens(item.Title))
		if item.ParentID == nil {
			scores[item.ID] += 500
		} else {
			scores[*item.ParentID]++
			if *item.ParentID == parent || *item.ParentID == id(focus) {
				scores[item.ID] += 1000
			}
		}
		if near[item.ID] {
			scores[item.ID] += 2000
		}
	}
	scores[id(focus)] = 1 << 30
	sorted := slices.Clone(items)
	slices.SortStableFunc(sorted, func(a, b models.Item) int {
		return cmp.Compare(scores[b.ID], scores[a.ID])
	})
	return sorted[:300]
}

type record = map[string]any

func (r *redactor) prompt(state models.Map, message string, focus, exchange, question *int64) (record, itemIndex) {
	message = r.hide(message, r.message)
	if state.ID == 0 {
		return record{"mode": "new_project", "message": message}, itemIndex{}
	}
	selected := selectItems(state.Items, message, focus)
	items := make([]record, 0, len(selected))
	for _, item := range selected {
		n := 240
		if item.ID == id(focus) {
			n = 2000
		}
		allow := map[string]string{}
		r.source[item.ID] = allow
		title := r.hide(item.Title, allow)
		description := r.hide(item.Description, allow)
		r.shortened[item.ID] = utf8.RuneCountInString(description) > n
		entry := record{"id": item.ID, "number": item.Number, "parent_id": item.ParentID,
			"title": title, "description": limit(description, n),
			"status": r.short(item.Status, 20), "related_ids": item.RelatedIDs}
		if len(item.Links) > 0 {
			labels := []string{}
			for _, link := range item.Links {
				labels = append(labels, r.short(link.Label, 80))
			}
			entry["links"] = labels
		}
		items = append(items, entry)
	}
	project := record{"name": r.short(state.Name, 80), "items": items, "omitted_items": len(state.Items) - len(items)}
	input := record{"mode": "existing_project", "project": project, "message": message, "focus_item_id": focus}
	rules := []record{}
	for _, rule := range state.Decisions {
		rules = append(rules, record{"id": rule.ID, "item_id": rule.ItemID, "text": r.short(rule.Text, 500)})
	}
	project["rules"] = rules
	open := []record{}
	for _, q := range state.Questions {
		if len(open) < 30 {
			open = append(open, record{"id": q.ID, "item_id": q.ItemID, "text": r.short(q.Text, 300)})
		}
		if q.ID == id(question) {
			answer := record{"id": q.ID, "item_id": q.ItemID, "text": r.short(q.Text, 600)}
			if op := q.Proposal; op != nil {
				answer["proposal"] = record{"action": r.short(op.Action, 20), "temp_id": op.TempID, "item_id": op.ItemID,
					"parent_id": op.ParentID, "related_id": op.RelatedID, "decision_id": op.DecisionID,
					"title": r.short(op.Title, 180), "description": r.short(op.Description, 600), "text": r.short(op.Text, 500),
					"status": r.short(op.Status, 20), "label": r.short(op.Label, 120)}
			}
			input["answering_question"] = answer
		}
	}
	project["open_questions"] = open
	if exchange != nil {
		var entries []models.HistoryEntry
		for _, entry := range state.History {
			if entry.ExchangeID == *exchange {
				entries = append(entries, entry)
			}
		}
		slices.SortFunc(entries, func(a, b models.HistoryEntry) int {
			return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
		})
		conversation := []record{}
		for _, entry := range entries[max(0, len(entries)-6):] {
			conversation = append(conversation, record{"actor": r.short(entry.Actor, 120), "message": r.short(entry.Message, 600), "reply": r.short(entry.Reply, 600)})
		}
		input["conversation"] = conversation
	}
	return input, indexItems(selected)
}
