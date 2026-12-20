# 🐞 Error Logger v2: local Sentry-compatible error inbox

A fast, local, **Sentry-compatible** error ingestion server and dashboard for development. Point any official Sentry SDK at it by changing the DSN. You don't need a sentry.io account or an internet connection.

v2 rewrites [error-logger](https://github.com/Ravisxcr/error-logger) as a single **Next.js 16** app whose server endpoints are **Go route handlers** (`route.go`, Next.js' experimental Go runtime). The dashboard is React. Ingestion, grouping and storage are Go.

## ✨ What's new compared with v1

| | v1 | v2 |
|---|---|---|
| UI | Go `html/template` with vanilla JS | Next.js App Router, React 19, Tailwind v4 |
| Updates | Full-page auto refresh | **Live** over Server-Sent Events, no polling |
| Storage | In-memory ring buffer plus append-only JSONL | **Sentry's relational schema** via GORM on SQLite (pure Go, no CGO) |
| Workflow | None | Resolve, Ignore and Unresolve; resolved issues that recur regress automatically; short IDs like `4-1A` |
| History | Latest snapshot only | Each occurrence kept per issue (up to a limit), with older/newer navigation |
| Retries | SDK re-sends were counted twice | Idempotent by `event_id` |
| Noise | Every session or client report got its own row | Only events and transactions become issues; other item types go where Sentry puts them (see below) |
| Triage | None | Search, level filter, kind filter (all kept in the URL), `/` to search |
| Stack traces | Flat list | App-frames-only or full view, newest or oldest first, highlighted source context, local variables |
| API | HTML only | JSON REST API at `/api/v1/*` |
| Safety | Unbounded bodies | 32 MiB body limit (raw and decompressed, which guards against gzip bombs) |

The things that already worked are unchanged: the envelope and legacy store endpoints, gzip, CORS for browser SDKs, issue grouping (fingerprint, then innermost in-app frame, then message, then transaction), the colored console output, and bulk delete.

## 🚀 Getting started

Requirements: **Node.js 20+** and **Go 1.26+** on `PATH`. Go is needed for `next dev` and `next build`, but not to run a build.

```sh
npm install
npm run dev        # http://localhost:9000, hot reload for TSX and Go
```

Production:

```sh
npm run build      # compiles every route.go into one executable
npm start          # http://localhost:9000
```

Docker:

```sh
docker compose up --build    # data persisted in ./data
```

### Point your app at it

```python
import sentry_sdk
sentry_sdk.init(dsn="http://public@localhost:9000/1")   # any key; the path number is the project ID
raise ValueError("Oops, something went wrong!")
```

The dashboard's empty state shows copy-ready snippets for Python, Node.js, Go and the browser, using the correct DSN for the host you're browsing from.

## ⚙️ Configuration

Configuration comes from environment variables. An `ERROR_LOGGER_`-prefixed name takes precedence over the bare name.

| Variable | Default | Description |
|---|---|---|
| `PORT` | `9000` | Port (via `next start -p` / `PORT` in Docker) |
| `DATA_DIR` | `data` | Directory for `error-logger.db` |
| `CAPACITY` | `1000` | Issues retained; the least recently seen are evicted first |
| `EVENTS_PER_ISSUE` | `100` | Occurrence history kept per issue |
| `DISABLE_DELETE` | `false` | Hide delete in the UI and reject delete API calls |
| `DISABLE_CONSOLE_LOG` | `false` | Don't print captured events to the terminal |

## 🧱 Architecture

```text
src/app/
├── page.tsx                              Projects overview
├── projects/[projectId]/page.tsx         Issue list (search and filters)
├── issues/[issueId]/page.tsx             Issue detail
└── api/
    ├── [projectId]/envelope/route.go     ← Sentry SDKs POST here
    ├── [projectId]/store/route.go        ← legacy store endpoint
    ├── [projectId]/{security,minidump,user-feedback}/route.go   (acknowledged and ignored)
    └── v1/                               Dashboard JSON API (Go)
        ├── meta, projects, projects/delete, projects/[projectId]/issues
        ├── issues/[issueId], issues/delete
        └── stream                        Server-Sent Events
internal/                                 Go packages shared by the routes (unit tested)
├── sentry/    event schema and envelope parser
├── store/     GORM models of Sentry's tables, ingest pipeline, queries, retention
├── ingest/    ingestion handlers
├── api/       dashboard API and SSE stream
├── console/   colored terminal output
└── app/       per-process wiring and env config
src/components, src/lib                   React UI
demo/{python,node,go}                     SDK demo clients
```

Each `route.go` is a one-line delegate to a handler in `internal/`, so the logic can be tested with plain `go test`.

**Why SQLite?** `next dev` runs **each Go route as its own process** (in production they share one executable). An in-memory buffer like v1's would not be visible from the ingest route to the dashboard routes. SQLite gives every process one consistent store. It runs in rollback-journal mode rather than WAL: Next.js kills route processes without closing their connections, and WAL would leave `-wal`/`-shm` files (holding uncheckpointed data) in `data/`. A database left in WAL mode by an older version is checkpointed and converted on open. The SSE route watches a revision counter that every write increments, so live updates work whichever process did the write.

### Data model

The database follows Sentry's own schema ([getsentry/sentry `src/sentry/models`](https://github.com/getsentry/sentry/tree/master/src/sentry/models)), with the same table names, columns and enum values, defined as GORM models in [internal/store/models.go](internal/store/models.go). Multi-tenant columns (organizations, teams, owners) are left out.

| Table | Sentry model | Holds |
|---|---|---|
| `sentry_project`, `sentry_projectkey`, `sentry_projectcounter` | Project, ProjectKey, Counter | Projects (slug = DSN project ID), DSN public keys seen, short-ID counter |
| `sentry_groupedmessage` | Group | Issues: integer `level` (10 to 50), `status`/`substatus`, `times_seen`, `short_id`, `first_release`, `data` metadata |
| `sentry_grouphash` | GroupHash | MD5 grouping hash to issue |
| `sentry_message` | Event (legacy) | One row per occurrence with its JSON payload |
| `sentry_eventuser` | EventUser | Distinct users per project |
| `sentry_messagefiltervalue` | GroupTagValue (legacy tagstore) | Per-issue tag value counts, for the tag distribution bars |
| `sentry_release`, `sentry_release_project`, `sentry_grouprelease` | Release, ReleaseProject, GroupRelease | Releases and which issues appeared in them |
| `sentry_environment`, `sentry_environmentproject`, `sentry_groupenvironment` | Environment, EnvironmentProject, GroupEnvironment | Environments per project and issue |
| `sentry_activity` | Activity | Issue timeline (first seen, resolved, ignored, regression) |
| `sentry_option` | Option | The live-update revision counter |

There are two local extensions. `Group.type` is 2 for transactions and 3 for other envelope item types, which Sentry doesn't treat as issues. Event IDs are unique per project, so SDK retries are not counted twice. A database from v2.0 (`issues`/`events` tables) is imported automatically on first start and the old tables are dropped.

### Dashboard API

| Method | Path | |
|---|---|---|
| GET | `/api/v1/meta` | `{version, deleteEnabled}` |
| GET | `/api/v1/projects` | Per-project issue and event counts, level breakdown |
| GET | `/api/v1/projects/{id}/issues?q=&level=&kind=&status=&environment=` | `q` also matches short IDs; `kind` is `event`, `transaction` or `other` |
| GET | `/api/v1/issues/{id}?event=` | Issue, the selected occurrence's event JSON, and the occurrence list |
| PUT | `/api/v1/issues/{id}` | `{"status": "resolved" \| "unresolved" \| "ignored"}` |
| POST | `/api/v1/issues/update` | `{"ids": [...], "status": "..."}` (bulk) |
| POST | `/api/v1/issues/delete` | `{"ids": [...]}` |
| POST | `/api/v1/projects/delete` | `{"ids": [...]}` |
| GET | `/api/v1/stream` | SSE: `ready`, then a `change` event after each write |

`v1` is reserved, so don't use it as a DSN project ID.

## 🧪 Development

```sh
task test        # Go unit tests
task lint        # tsc, eslint and go vet
task demo-node   # or demo-python / demo-go, against a running server
task test-sdks   # all three SDK demos against a containerised server
```

> In `next dev`, Go route requests carry roughly 0.5 s of dev-server overhead each (production takes about 20 ms). Short-lived scripts should flush with a generous timeout. The demos use 10 s.

## ⚠️ Scope

This is a **dev-time inbox**, not a production Sentry replacement. It has no authentication and no rate limiting. Like Sentry, only `event` and `transaction` items become issues. Attachments are stored with their event, user reports and feedback appear on the issue and on the project's **User Feedback** page, sessions feed **Releases** (crash-free sessions and users), and every item is counted by outcome on **Stats**, including what the SDK dropped (client reports). Profiles, replays, check-ins, spans and logs are acknowledged and counted as filtered, but not stored. Sessions and outcomes are kept for 90 days. The Go route runtime is an **experimental** Next.js feature.
