package migrations

import (
	"context"
	"go.laravel.com/db"
)

func createProjects(ctx context.Context) error {
	for _, statement := range []string{
		`create table projects (
			id bigint generated always as identity primary key,
			owner_id bigint not null references users,
			name varchar(120) not null, key varchar(8) not null unique,
			version bigint not null default 0, next_number bigint not null default 1,
			created_at timestamptz not null default now(), updated_at timestamptz not null default now()
		)`,
		`create index projects_owner on projects(owner_id)`,
		`alter table users add foreign key(last_project_id) references projects on delete set null`,
		`create table project_user (
			project_id bigint references projects on delete cascade,
			user_id bigint references users on delete cascade,
			primary key(project_id,user_id)
		)`,
		`create index user_projects on project_user(user_id,project_id)`,
		`create table changes (
			id bigint generated always as identity primary key,
			project_id bigint not null references projects on delete cascade,
			user_id bigint not null references users,
			message text not null, reply text not null, exchange_id bigint,
			item_ids jsonb not null default '[]', changes jsonb not null default '[]',
			undoable boolean not null default false, created_at timestamptz not null,
			undone_at timestamptz, undone_by bigint references users,
			unique(project_id,id)
		)`,
		`create index exchange_history on changes(project_id,exchange_id,id) where undone_at is null`,
		// The current writer selects an immutable snapshot. A null previous writer denotes creation.
		`create table project_records (
			id bigint generated always as identity primary key,
			project_id bigint not null references projects on delete cascade,
			writer bigint, unique(project_id,id)
		)`,
		`create table change_records (
			project_id bigint not null, change_id bigint not null, record_id bigint not null,
			previous bigint, state jsonb,
			primary key(project_id,record_id,change_id),
			foreign key(project_id,change_id) references changes(project_id,id) on delete cascade,
			foreign key(project_id,record_id) references project_records(project_id,id) on delete cascade,
			foreign key(project_id,record_id,previous) references change_records(project_id,record_id,change_id)
		)`,
		`create index changed_records on change_records(project_id,change_id)`,
		`alter table project_records add foreign key(project_id,id,writer) references change_records(project_id,record_id,change_id)`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
