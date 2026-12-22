package agents

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/web"

	"app/models"
)

type assessment struct {
	key, title    string
	exact         int64
	rules         []models.Decision
	duplicates    []int64
	parents       map[string]*int64
	currentParent *int64
}

type checker struct {
	items                      itemIndex
	ordered                    []models.Item
	terms                      map[int64]map[string]bool
	r                          *redactor
	changes, references, rules record
	questions                  []ai.Question
}

func CheckChanges(ctx context.Context, state models.Map, ops []models.Operation) ([]models.Operation, error) {
	c := checker{items: indexItems(state.Items), ordered: slices.Clip(state.Items), terms: map[int64]map[string]bool{},
		r: newRedactor(), changes: record{}, references: record{}, rules: record{}}
	plans := make([]assessment, len(ops))
	for n, op := range ops {
		switch op.Action {
		case "add", "edit", "move":
			plans[n] = c.assess(n, op, state.Decisions)
		}
		if op.Action == "add" && op.TempID < 0 {
			c.items[op.TempID] = models.Item{ID: op.TempID, ParentID: op.ParentID, Title: op.Title, Description: op.Description}
			c.ordered = append(c.ordered, c.items[op.TempID])
		}
	}
	answers, err := c.classify(ctx)
	if err != nil {
		return nil, err
	}
	held := map[int64]string{}
	result := slices.Clone(ops)
	for n, op := range ops {
		for _, ref := range []*int64{op.ParentID, op.ItemID, op.RelatedID} {
			if title, ok := held[id(ref)]; ok {
				result[n] = ask(op, fmt.Sprintf("dependency:%d", *ref), fmt.Sprintf("This change waits for the answer about “%s”: %s.", limit(title, 80), c.describe(op)))
				break
			}
		}
		if result[n].Action != "ask" && plans[n].key != "" {
			result[n] = c.decide(plans[n], op, answers)
		}
		if result[n].Action == "ask" && op.Action == "add" && op.TempID < 0 {
			held[op.TempID] = op.Title
		}
	}
	return result, nil
}

func (c *checker) assess(n int, op models.Operation, rules []models.Decision) assessment {
	current := c.items[id(op.ItemID)]
	title, description := op.Title, op.Description
	if op.Action == "move" {
		title, description = current.Title, current.Description
	}
	normalized := strings.Join(words(title), " ")
	changed := op.Action == "add" || op.Action == "edit" && normalized != strings.Join(words(current.Title), " ")
	if op.Action == "edit" && !changed && description == current.Description {
		return assessment{}
	}
	key := fmt.Sprintf("c%d", n)
	a := assessment{key: key, title: title, currentParent: current.ParentID}
	change := record{"change": op.Action, "title": c.r.short(title, 180), "description": c.r.short(description, 400)}
	if op.Action != "add" {
		change["item"] = c.label(op.ItemID)
	}
	if op.Action != "edit" {
		change["parent"] = c.label(op.ParentID)
	}
	c.changes[key] = change
	if changed && normalized != "" {
		for _, other := range c.ordered {
			if other.ID != current.ID && strings.Join(words(other.Title), " ") == normalized {
				a.exact = other.ID
				break
			}
		}
	}
	if changed && a.exact == 0 {
		c.questions = append(c.questions, ai.BooleanQuestion(key+"_clear", "The title in changes."+key+" identifies one specific, understandable piece of the project."))
		for _, candidate := range c.rank(title+" "+description, true) {
			if candidate.ID == current.ID || candidate.ID < 0 {
				continue
			}
			label := c.label(&candidate.ID)
			c.questions = append(c.questions, ai.BooleanQuestion(key+"_dup_"+itemKey(candidate.ID),
				"After changes."+key+", the project would contain the same work or idea twice: the changed item and "+label+", not just related work."))
			a.duplicates = append(a.duplicates, candidate.ID)
			if len(a.duplicates) == 6 {
				break
			}
		}
	}
	if a.exact == 0 && op.Action != "edit" && op.ParentID != nil {
		c.questions = append(c.questions, ai.BooleanQuestion(key+"_fits", "The item in changes."+key+" belongs under the proposed parent as a part, detail or step toward it."))
		options := []ai.ChoiceOption{ai.Option("top", "Top level: a new main branch")}
		a.parents = map[string]*int64{"top": nil}
		for _, item := range c.rank(title, false) {
			if item.ID < 0 || current.ID != 0 && c.items.ancestors(&item.ID)[current.ID] {
				continue
			}
			k := itemKey(item.ID)
			options = append(options, ai.Option(k, c.r.short(strings.TrimSpace(item.Title+": "+item.Description), 160)))
			a.parents[k] = &item.ID
			if len(options) == 121 {
				break
			}
		}
		if len(options) > 1 {
			c.questions = append(c.questions, ai.ChoiceQuestion(key+"_parent", "Which parent best fits the item in changes."+key+"?", options...))
		}
	}
	scope := c.items.ancestors(op.ItemID, op.ParentID)
	for _, rule := range rules {
		if rule.ItemID != nil && !scope[*rule.ItemID] {
			continue
		}
		k := fmt.Sprintf("d%d", rule.ID)
		label := "whole project"
		if rule.ItemID != nil {
			label = c.label(rule.ItemID)
		}
		c.rules[k] = record{"text": c.r.short(rule.Text, 500), "scope": label}
		c.questions = append(c.questions, ai.BooleanQuestion(key+"_rule_"+k, "Applying changes."+key+" would violate project.rules."+k+"."))
		a.rules = append(a.rules, rule)
	}
	return a
}

func itemKey(i int64) string {
	return "i" + strconv.FormatInt(i, 10)
}

func (c *checker) label(ref *int64) string {
	if ref == nil {
		return "top level"
	}
	k := itemKey(*ref)
	item := c.items[*ref]
	c.references[k] = record{"title": c.r.short(item.Title, 180), "description": c.r.short(item.Description, 160), "parent_id": item.ParentID}
	return "project.items." + k
}

func (c *checker) rank(text string, matchingOnly bool) []models.Item {
	query := tokens(text)
	scores := map[int64]float64{}
	var ranked []models.Item
	for _, item := range c.ordered {
		if c.terms[item.ID] == nil {
			c.terms[item.ID] = tokens(item.Title + " " + item.Description)
		}
		terms := c.terms[item.ID]
		shared := overlap(query, terms)
		if shared > 0 {
			scores[item.ID] = float64(shared) / float64(len(query)+len(terms)-shared)
		} else if matchingOnly {
			continue
		}
		ranked = append(ranked, item)
	}
	slices.SortStableFunc(ranked, func(a, b models.Item) int { return cmp.Compare(scores[b.ID], scores[a.ID]) })
	return ranked
}

func (c *checker) classify(ctx context.Context) (ai.ClassificationAnswers, error) {
	state := record{"project": record{"items": c.references, "rules": c.rules}, "changes": c.changes}
	answers := ai.ClassificationAnswers{}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for batch := range slices.Chunk(c.questions, 150) {
		res, err := ai.ClassifyJSON(state).Provider(ai.Provider("typesafe")).Questions(batch...).Run(ctx)
		if err != nil {
			return nil, web.Errorf(http.StatusServiceUnavailable, "The change check is unavailable. Try again.")
		}
		for _, q := range batch {
			answer := res.Result[q.Key]
			if !validAnswer(q, answer) {
				return nil, web.Errorf(http.StatusServiceUnavailable, "The change check returned an invalid answer. Try again.")
			}
			answers[q.Key] = answer
		}
	}
	return answers, nil
}

func validAnswer(q ai.Question, a ai.ClassificationAnswer) bool {
	score := func(v float64) bool { return v >= 0 && v <= 1 }
	if q.Kind == ai.QuestionBoolean {
		return a.Boolean != nil && score(a.Boolean.Probability) && score(a.Boolean.Confidence)
	}
	choice := a.Choice
	if choice == nil || !score(choice.Probability) || !score(choice.Confidence) {
		return false
	}
	known := func(key string) bool {
		return slices.ContainsFunc(q.Options, func(o ai.ChoiceOption) bool { return o.Key == key })
	}
	for k, v := range choice.Probabilities {
		if !known(k) || !score(v) {
			return false
		}
	}
	return known(choice.Choice)
}

func (c *checker) decide(a assessment, op models.Operation, answers ai.ClassificationAnswers) models.Operation {
	var conflict models.Decision
	best := 0.0
	for _, rule := range a.rules {
		p := answers[fmt.Sprintf("%s_rule_d%d", a.key, rule.ID)].Boolean.Probability
		if p > best {
			best, conflict = p, rule
		}
	}
	change := c.describe(op)
	if best >= 0.5 {
		q := ask(op, fmt.Sprintf("conflict:%d", conflict.ID), fmt.Sprintf("%s — it may go against the rule “%s”. Revise the request or propose a replacement rule.", change, limit(conflict.Text, 200)))
		q.DecisionID = &conflict.ID
		return q
	}
	if a.exact != 0 {
		return ask(op, fmt.Sprintf("duplicate:%d", a.exact), change+" — it repeats "+c.name(&a.exact)+". Apply it anyway?")
	}
	best = 0
	var duplicate int64
	for _, i := range a.duplicates {
		p := answers[a.key+"_dup_"+itemKey(i)].Boolean.Probability
		if p > best {
			best, duplicate = p, i
		}
	}
	if best >= 0.7 {
		return ask(op, fmt.Sprintf("duplicate:%d", duplicate), change+" — it looks like a duplicate of "+c.name(&duplicate)+". Apply it anyway?")
	}
	if fit := answers[a.key+"_fits"].Boolean; fit != nil && fit.Probability < 0.3 {
		reason := fmt.Sprintf("placement:%d", id(op.ParentID))
		if choice := answers[a.key+"_parent"].Choice; choice != nil && choice.Confidence >= 0.5 {
			suggestion := a.parents[choice.Choice]
			if id(suggestion) != id(op.ParentID) && (op.Action != "move" || id(suggestion) != id(a.currentParent)) {
				q := ask(op, reason+":"+choice.Choice, fmt.Sprintf("“%s” may fit better under %s than under %s. Place it there?", limit(a.title, 80), c.name(suggestion), c.name(op.ParentID)))
				q.Proposal.ParentID = suggestion
				return q
			}
		}
		return ask(op, reason, change+" — this placement may not fit. Apply it anyway?")
	}
	if clear := answers[a.key+"_clear"].Boolean; clear != nil && clear.Probability < 0.3 {
		return ask(op, fmt.Sprintf("clarity:%d", id(op.ItemID)), change+" — the title is unclear. What exactly should it cover?")
	}
	return op
}

func ask(op models.Operation, reason, text string) models.Operation {
	item := op.ItemID
	if op.Action == "add" {
		item = op.ParentID
	}
	if id(item) <= 0 {
		item = nil
	}
	return models.Operation{Action: "ask", ItemID: item, Reason: reason, Text: text, Proposal: &op}
}

func (c *checker) name(ref *int64) string {
	if ref == nil {
		return "the top level"
	}
	item := c.items[*ref]
	if *ref < 0 {
		return "the new “" + limit(item.Title, 80) + "”"
	}
	return fmt.Sprintf("#%d “%s”", item.Number, limit(item.Title, 80))
}

func (c *checker) describe(op models.Operation) string {
	item := c.name(op.ItemID)
	switch op.Action {
	case "add":
		return "Add “" + limit(op.Title, 80) + "” under " + c.name(op.ParentID)
	case "move":
		return "Move " + item + " under " + c.name(op.ParentID)
	case "edit":
		return "Edit " + item + " to “" + limit(op.Title, 80) + "”"
	case "status":
		return "Set " + item + " to " + strings.ReplaceAll(op.Status, "_", " ")
	case "relate":
		return "Relate " + item + " to " + c.name(op.RelatedID)
	case "link":
		return "Add the reference “" + limit(op.Label, 80) + "” to " + item
	default:
		return "Apply this change"
	}
}
