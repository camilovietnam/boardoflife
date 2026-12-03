# Board of Life

A personal dashboard for tracking progress in different areas of life (reading, exercise, and so on). It starts small, with a book tracker, and is meant to grow one area at a time.

The app opens on a login page. After signing in, the login columns expand into the main board: four full-height columns, one per area. Clicking a column slides the others aside, accordion style, and opens that area's panel. Clicking the open column closes it. Only **Books** has a UI so far. Exercise and Mindfulness have a backend only, and Learning is a placeholder.

## Note

AI was extensively used to design this application. The code has been reviewed and
tested as much as possible, but I shouldn't be considered responsible for any problems that
might originate from running this code on your personal machine.

## Stack

| Part | Technology |
|---|---|
| Reverse proxy | nginx 1.27, serves everything on port 8585 |
| Frontend | Svelte 5 + Vite, built and served by its own nginx container |
| Backend | Go 1.27, Chi router, `database/sql` with pgx, `log/slog`, `encoding/json/v2` |
| Database | PostgreSQL 17 |
| Migrations | [goose](https://github.com/pressly/goose), SQL files embedded in the backend binary |

## Running it

Requires Docker with Compose.

```sh
docker compose up -d --build
```

Then open http://localhost:8585 and sign in with the local development account:

- username: `admin`
- password: `change-me-please`

These credentials are set in `docker-compose.yml` and are **for local development only**. The admin account is created on first start, only when the users table is empty.

To stop everything: `docker compose down`. The database lives in the `db-data` volume and survives restarts.

After changing code, run `docker compose up -d --build` again. The frontend is a production build with no hot reload, and the migrations are embedded in the backend binary, so a new migration file also needs a rebuild.

### Configuration

| Variable | Where | Purpose |
|---|---|---|
| `DATABASE_URL` | compose, backend | Postgres connection string |
| `ADMIN_USERNAME`, `ADMIN_PASSWORD` | compose, backend | First admin user, created only if no users exist |
| `COOKIE_SECURE` | compose, backend | Set `true` to mark the session cookie `Secure` (needed behind HTTPS). Defaults to `false` |
| `HEALTH_BAR_TIMEOUT` | compose, backend | Inactivity after which a health bar loses 0.5 (Go duration, e.g. `24h`, `90m`). Defaults to `24h` |
| `HEALTH_BAR_CHECK_INTERVAL` | compose, backend | How often the decay job runs (Go duration). Defaults to `1h` |
| `GOOGLE_BOOKS_API_KEY` | `.env`, optional | Enables authenticated Google Books lookups. See below |

Copy `.env.skel` to `.env` to set the optional key. `.env` is git-ignored and must never be committed.

The Postgres container is published on `localhost:54320` for development tools. Remove that mapping in `docker-compose.yml` if you don't want it.

## Project layout

```
docker-compose.yml     nginx, frontend, backend, db
nginx/nginx.conf       / -> frontend, /api/ -> backend (re-resolves names so restarts don't cause 502s)
backend/
  main.go, config.go, db.go
  migrations/          numbered goose SQL migrations, applied on startup
  docs/openapi.yaml    OpenAPI documentation for every /api endpoint
  internal/
    auth/              login, logout, sessions, requireAuth/requireRole middleware
    books/             books CRUD handlers, validation, store, health rewards
    exercise/          exercise session log: handlers, validation, store
    mindfulness/       user-managed event types and event log: handlers, validation, store, health effects
    calendar/          strict date/month parsing shared by the exercise and mindfulness logs
    healthbars/        health bars: handlers, store, awards, decay job
    booksearch/        book metadata lookup (Google Books, Open Library fallback)
    ratelimit/         small in-memory per-user rate limiter
    httpx/             JSON helpers and error responses
frontend/src/
  App.svelte           session check, login/board switcher
  api.js               all API calls (relative paths, same-origin cookies)
  components/          Board, Login, Books, BookForm, BookCover, TitleCombobox,
                       StarRating, ProgressBar, Pagination
```

## Authentication and roles

- Cookie-based sessions. `POST /api/auth/login` sets an `HttpOnly`, `SameSite=Lax` cookie named `session`, valid for 7 days.
- Only a SHA-256 hash of the session token is stored in the database. Passwords are hashed with bcrypt.
- Roles are `admin` and `user`. Role checks exist as middleware for future endpoints.
- The frontend calls `GET /api/me` on load. A 200 shows the board and a 401 shows the login page. Any later 401 sends the user back to login.
- Every user only sees and modifies their own data. Requesting another user's book returns 404.
- There are no user-management endpoints yet. New users have to be inserted into the database directly.

## API

All endpoints are documented in [`backend/docs/openapi.yaml`](backend/docs/openapi.yaml). Every `/api/*` endpoint must be documented there in the same change that adds or alters it.

| Method | Path | Notes |
|---|---|---|
| GET | `/api/health` | Public |
| POST | `/api/auth/login` | Sets the session cookie |
| POST | `/api/auth/logout` | Clears the session, always 204 |
| GET | `/api/me` | Current user, or 401 Unauthorized |
| GET | `/api/books` | Filters `status`, `q`, `page`, `page_size`. Returns per-status `counts` |
| POST | `/api/books` | Create |
| GET | `/api/books/{id}` | Read |
| PUT | `/api/books/{id}` | Full replace. Omitted optional fields reset to defaults |
| DELETE | `/api/books/{id}` | 204 |
| GET | `/api/books/lookup` | Search book metadata (`q`, `limit`) |
| GET | `/api/healthbars/{section}` | Health 0 to 10 (steps of 0.5). Created at 5 on first read. Unknown section is 404 |
| PUT | `/api/healthbars/{section}` | Set health to an absolute value, e.g. `{"health": 7.5}` |
| GET | `/api/exercise-sessions` | Sessions of one calendar month, `?month=YYYY-MM` (required), oldest first |
| POST | `/api/exercise-sessions` | Log a session: `{"type": "weight_training"\|"swimming", "date": "YYYY-MM-DD"}`. `date` is optional |
| GET | `/api/mindfulness-types` | The user's event types with `session_count`, oldest first. Creates the 5 defaults on first access |
| POST | `/api/mindfulness-types` | `{"name", "kind": "positive"\|"negative", "icon"?}`. 409 on duplicate name (case-insensitive) or over 50 types |
| PUT | `/api/mindfulness-types/{id}` | Full replace. 409 when changing `kind` of a type that has sessions |
| DELETE | `/api/mindfulness-types/{id}` | 204. 409 with `session_count` when the type has sessions |
| GET | `/api/mindfulness-sessions` | Events of one calendar month, `?month=YYYY-MM` (required), oldest first, with their type's fields |
| POST | `/api/mindfulness-sessions` | Log an event: `{"type_id", "date"?: "YYYY-MM-DD", "note"?}` |

Errors are JSON: `{"error": "message"}`, and validation errors add `"fields": {"name": "message"}`.

## Books

Books have a status (`to_read`, `reading`, `finished`), a progress percentage (0 to 100), an optional rating (1 to 5 in 0.5 steps), and optional `cover_url`, `description` and `external_id`.

- A `to_read` book is forced to 0% progress and a `finished` book to 100%.
- Progress is a percentage, not pages, because page counts differ between editions.
- The UI has status tabs with counts, debounced search, pagination, and add, edit and delete forms. Cards show a cover (with a generated fallback), a progress bar, stars, and an expandable description.
- The add form has a title search. Picking a result fills in the title, author, cover and description. It is optional, and a failed search never blocks saving.

### Book search

`GET /api/books/lookup` queries Google Books first and falls back to Open Library when Google fails or returns nothing. Results are cached briefly, and each user is limited to 30 searches per minute.

Anonymous Google Books requests were returning 429 (quota 0) when this was last tested, so lookups were being served by Open Library. Open Library needs no key but returns no descriptions. For descriptions, create a free Google Books API key and set `GOOGLE_BOOKS_API_KEY` in `.env`. That path has not been tested against the real Google API.

Cover images are loaded by the browser directly from the cover host (Open Library or Google).

## Exercise

Backend only so far (no UI yet). A session has a `type` (`weight_training` or `swimming`) and a `date`.

- `date` is the calendar day the user says the session happened, in their own local time, sent by the client. It is stored as a plain `DATE` and never derived from the server timestamp, so evening sessions never land on the wrong day. If omitted it defaults to the current UTC date. It must be in `YYYY-MM-DD` format, not before 2000-01-01 and not later than UTC today + 1 day (time zones ahead of UTC).
- Several sessions on the same day are allowed.
- Sessions are per user. Nobody sees another user's sessions.
- `GET /api/exercise-sessions?month=YYYY-MM` returns that calendar month's sessions ordered by date and then id, which is what a GitHub-style calendar needs. An empty month returns `"items": []`.
- Sessions can't be edited or deleted yet. Each logged session earns health, see [Health bars](#health-bars).

## Mindfulness

Backend only so far (no UI yet). The user keeps a list of event **types**, each `positive` or `negative`, and logs **sessions** (events) of those types.

- Types are per user and editable (name, kind, icon). Names are 1 to 60 characters, unique per user ignoring case, and a user may have at most 50 types.
- Defaults: every user gets Meditation, Phone downtime, Hiking in nature, Socializing (positive) and Fit of anger (negative), exactly once. Existing users were seeded by the migration. For everyone else it happens on the first access to the types (list or create), recorded in `mindfulness_seeded_users`, so it also works for the bootstrap admin created after the migrations. A deleted default is never re-created, and concurrent first requests cannot double-seed.
- Icons are a fixed whitelist the frontend draws as SVGs: `lotus`, `phone_off`, `mountain`, `people`, `flame`, `heart` (the default), `sun`, `moon`, `leaf`, `water`, `music`, `cloud`. The whitelist lives in Go only, so adding an icon needs no migration.
- A session has a type, a `date` and an optional `note` (trimmed, up to 500 characters, blank becomes null). `date` follows the same rules as [Exercise](#exercise): the user's local calendar day, defaulting to the current UTC date, between 2000-01-01 and UTC today + 1 day. Several sessions per day are allowed. Sessions can't be edited or deleted yet.
- `GET /api/mindfulness-sessions?month=YYYY-MM` returns the month's sessions ordered by date and then id, with the type's name, kind and icon. An empty month returns `"items": []`.
- A type that has sessions can't be deleted (409 with `session_count`; the database foreign key backs the check up, so a race can't cause a 500) and its `kind` can't be changed (409), so history and health points stay consistent. Renaming and changing the icon are always allowed.
- Everything is per user: another user's type id is a 404, and a session can't use another user's type (400 on `type_id`).
- Health: a positive event adds 1.0 to the mindfulness bar, a negative one removes 1.0, see [Health bars](#health-bars).

## Health bars

Each life area has a health bar from 0 to 10 in steps of 0.5, new bars start at 5/10 (10 points in the database, which stores half-points: 0 to 20). A migration gives every existing user a bar for each section at 5/10 without touching bars that already exist; bars of users created later are created lazily on first use, also at 5/10. The starting value is the `healthbars.health` column default, so it lives in one place.

- Books earn health: a new book +0.5, moving a book's progress forward +1, finishing a book (reaching 100%) +2 instead of +1. Lowering progress or editing only the rating or title earns nothing. Deleting earns nothing.
- Exercise earns health: every logged session +2.0, for both types. A missing bar is created at 5 first and the gain applied on top (a first session gives 7). Every successfully created session earns it regardless of its `date`, so backfilling past days also earns health; sessions can't be deleted yet, so this can be farmed by logging many sessions. Rejected requests (400/401) earn nothing.
- Mindfulness changes health both ways: a positive event +1.0, a negative event -1.0 (not below 0). A missing bar is created at 5 first and the change applied on top. A negative event does **not** reset the bar's `last_updated`: a bad event must not postpone the inactivity decay. A positive event resets it like any other activity. Rejected requests (400/401/404/409) change nothing.
- Every gain is capped at 10 and resets the bar's `last_updated`, even when the bar is already full.
- Decay: a bar loses 0.5 for every full `HEALTH_BAR_TIMEOUT` (24h by default) without activity, down to 0. A job inside the backend process (a goroutine, no cron daemon) runs at startup and then every `HEALTH_BAR_CHECK_INTERVAL`. It advances `last_updated` by whole timeouts, not to now, so the schedule keeps its phase. Bars already at 0 are skipped.
- After downtime the missed decay is applied all at once on the next start, so a long outage can cost several points.
- Awarding is best-effort: if it fails, the book, exercise or mindfulness request still succeeds and a warning is logged.

## Design

- Palette: Rosy Taupe `#9b514d`, Old Rose `#8e4168`, Amethyst Smoke `#783d78`, Dusty Lavender `#68466f`, Space Indigo `#3b3b58`, on white and light gray. These are brand colors, not status colors. Errors use a separate red with an icon and text.
- Fonts: Fraunces (headings) and Instrument Sans (body), both self-hosted.
- Accessibility: WCAG AA contrast, visible keyboard focus, status never shown by color alone, and `prefers-reduced-motion` respected.

## Conventions

- Migrations are numbered SQL files in `backend/migrations/`.
- Match the existing hand-written `database/sql` style. No ORM.
- Pin exact dependency versions.
- Before finishing backend changes, run `go build ./...` and `go vet ./...` in `backend/`. For the frontend, run `npm run build` in `frontend/`. Then run `docker compose config --quiet`.

## Known limitations and ideas

- The login, board and Books UI were verified by build and API checks only. They have not been reviewed visually in a browser.
- The rate limiter and lookup cache are in-memory, so they are per backend instance.
- Learning has no features yet, and Exercise and Mindfulness have no UI.
- No user-management endpoints or UI.
- Ideas: Google Books key for descriptions, proxying cover images through the backend, a hot-reload dev setup for the frontend, and more areas such as exercise tracking.
