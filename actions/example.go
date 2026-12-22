package actions

import (
	"app/agents"
	"app/models"
)

func examplePlan() agents.Plan {
	plan := agents.Plan{Name: "Project Me", Reply: "Created the Project Me example. Select a node to explore it."}
	var parent *int64
	branch := func(title, description string) {
		id := -int64(len(plan.Operations) + 1)
		plan.Operations = append(plan.Operations, models.Operation{Action: "add", TempID: id, Title: title, Description: description})
		parent = &id
	}
	child := func(title, description string) {
		plan.Operations = append(plan.Operations, models.Operation{Action: "add", ParentID: parent, Title: title, Description: description})
	}
	branch("Living atlas", "One shared map of the project. Each node can hold more detail underneath it.")
	child("Zoom into detail", "Select a node to see its description, rules, references and branches.")
	child("Find related ideas", "Related nodes stay linked across branches, so connected work is one step away.")
	child("Test keyboard navigation", "Move through the map, select nodes and zoom with the keyboard alone.")
	branch("AI conversations", "Describe a change in plain words. The map updates, and anything unclear becomes a question.")
	child("Project briefs", "A short brief becomes a first map that only holds the ideas the brief names.")
	child("Follow-up questions", "Unclear or risky requests wait as open questions that anyone on the team can answer.")
	child("Check duplicate ideas", "A new node that repeats an existing one waits for a teammate to confirm it.")
	branch("Decisions", "Rules the team agrees on. They apply to the whole project or to one branch.")
	child("Branch rules", "A rule on a node covers that node and everything under it.")
	child("Resolve conflicts", "A change that goes against a rule waits until the team revises it or replaces the rule.")
	child("Confirm a rule", "Each new rule needs one more confirmation before it applies.")
	branch("Team access", "Only invited people can open a project and change it.")
	child("Email sign-in", "Sign in with a one-time link sent by email. No password to remember.")
	child("Private projects", "A project is visible only to its owner and the people they invite.")
	child("Invite an editor", "The owner invites a teammate by email and can remove them later.")
	branch("Change history", "Every change is recorded with who made it and when.")
	child("Decision timeline", "Read how rules were added, replaced and retired over time.")
	child("Safe undo", "Undo reverses a change only when no later work depends on it.")
	child("Review a replacement", "History shows each replaced rule next to the rule that replaced it.")
	branch("Connected work", "References to work that lives in other tools, attached to the nodes they belong to.")
	child("GitHub pull requests", "Attach a pull request to the node it delivers.")
	child("OneDrive documents", "Keep specs and designs next to the ideas they describe.")
	child("Attach a reference", "Add any HTTPS link with a short label to a node.")
	return plan
}
