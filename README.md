# Project Me

Project Me is a private, shared project map. Edit a node directly, or describe a change in chat. The map shows the team’s decisions, open questions, references and change history.

The application uses Laravel for Go 0.5, PostgreSQL, Inertia, React and local Laravel Reverb. It starts with an empty database.

## Local setup

Install Go 1.27, Node.js 24 with npm, PostgreSQL and the [Laravel CLI](https://laravel.com/go/docs/installation). If the PHP installer also provides `laravel`, use `~/.laravel/bin/laravel` for these commands.

1. Run `go mod download`, `npm ci` and `laravel key:generate`. The last command creates `.env` from `.env.example` on a new checkout.
2. Set `DATABASE_URL` to a PostgreSQL database for this application. Set `APP_URL` to the exact origin you will open, including its scheme and port. The sign-in links use this origin.
3. Run `laravel migrate`, then `laravel dev`. Open `APP_URL`. To use built assets instead, run `npm run build`, `go build -o app .` and `./app`.
4. Enter an email address. With `MAIL_MAILER=log`, open the link from the application log and confirm sign-in. A sign-in link works once for 15 minutes. A project invitation works once for seven days.
5. Select **Explore a Project Me example** for a 24-node map. No provider keys are needed for the example, status updates, relations, HTTPS references, rule confirmations, archive review or undo.

### Lerd

Run `lerd link` in this directory and approve the Go server. Run `lerd env`, `lerd setup --step Migrate` and `npm run build`. Open `https://project-me-go.test`. Set `TRUSTED_PROXIES` to the IP addresses of the local reverse proxy, separated by commas. Otherwise the server cannot verify HTTPS sign-in links.

Use the **Reverb** worker. With TLS at Lerd, set `VITE_REVERB_HOST=project-me-go.test`, `VITE_REVERB_PORT=443` and `VITE_REVERB_SCHEME=https` before building. Use a separate local port for each app, with matching `REVERB_SERVER_PORT` and `REVERB_PORT`. Set `LOG_CHANNEL=daily` to read local mail in `storage/logs/`.

### Planning and change checks

Set `OPENAI_API_KEY` for project briefs and chat. `OPENAI_MODEL` overrides the SDK default. Set `TYPESAFE_API_KEY` for classification of additions, edits and moves. Restart the application after changing these values.

The planner receives redacted map and conversation context. It can attach a URL only if the current message supplies that HTTPS reference. The server never fetches it. A provider failure returns 503 without saving a partial change. Independent changes can proceed while disputed proposals and their dependents wait as questions.

### Live updates

Set `BROADCAST_CONNECTION=reverb`. Give this application its own `REVERB_APP_ID`, `REVERB_APP_KEY` and `REVERB_APP_SECRET`. Set `REVERB_APP_ALLOWED_ORIGINS` to the browser hostnames, without schemes or ports. Run `laravel reverb:start` in a separate terminal.

Set `REVERB_HOST`, `REVERB_PORT` and `REVERB_SCHEME` for the server connection. For a different public endpoint, set the corresponding `VITE_REVERB_*` values and rebuild assets. Only the public key belongs in the browser. The server authorizes private `projects.{id}` subscriptions against current membership and publishes `project.changed` after commit, excluding the sender.

## How edits work

`routes/web.go` and `routes/access.go` define the HTTP API. The Inertia page is `atlas`. A permanent `?item=` link uses the project-local item number. The versions endpoint uses the active record ID.

Planning runs outside the write transaction. Each write locks its project, checks membership and the expected version, and increments the version once. A stale write returns 409. Fetch the latest map before submitting another edit.

`project_records` points to the current immutable snapshot in `change_records`. A change records the previous writer for each record it changed. Undo can move those pointers back only if the change is still the latest writer for every affected record and the restored map is valid. Undo removes the change from active history and keeps its audit data.

## Verification

Use a PostgreSQL role with permission to create test databases. Laravel’s `RefreshDatabase` creates numbered copies beside `DATABASE_URL`. Tests use simulated mail, AI and broadcast providers.

```sh
go test ./...
go vet ./...
go build ./...
npm run types:check
npm run check
npm run build
```
