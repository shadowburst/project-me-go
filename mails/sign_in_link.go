package mails

import (
	"context"
	"strings"

	"go.laravel.com/mail"
)

type SignInLink struct {
	URL         string
	ProjectName string
	InviterName string
}

func (m SignInLink) Build(context.Context) mail.Message {
	subject := "Your sign-in link for Project Me"
	if m.ProjectName != "" {
		subject = "You are invited to " + strings.Join(strings.Fields(m.ProjectName), " ")
	}
	return mail.Message{Subject: subject, View: "mails.sign-in-link", Data: m}
}
