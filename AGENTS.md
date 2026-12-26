# AGENTS.md — Backend (`momodex-api`)

Authoritative rules for the Go REST API behind Momodex, a momo rating site for Nepal.

---

## 1. TECH STACK & STRUCTURE

| Layer | Choice |
|---|---|
| Language | Go 1.25+ |
| HTTP | Gin, with `gin-contrib/cors` |
| Database | PostgreSQL through GORM; `notify` uses `sqlx`. `DATABASE_URL` is required |
| Schema | Numbered goose files in `db/migrations/`, embedded and applied at every startup |
| Auth | Google sign-in only. The API checks the ID token against Google's keys (`internal/auth/google.go`); the session is a 30-day JWT in the HttpOnly cookie `momodex_session` (`internal/auth/auth.go`). Ported from Budget Predictor |

| Path | Holds |
|---|---|
| `cmd/server/` | API entrypoint |
| `cmd/migrate/` | Applies or undoes migrations without starting the server |
| `cmd/seeder/` | **Deletes** all spots, reviews and ratings; it adds nothing |
| `internal/app/` | Router, CORS, `/health` |
| `internal/auth/` | Google sign-in, session cookie, middleware |
| `internal/core/` | Models, slugs, and all writes to scores (`scores.go`) |
| `internal/routes/` | Spots, reviews, ratings and leaderboard handlers |
| `internal/places/` | Place search through Nominatim |
| `internal/notify/` | Push notifications; see `docs/NOTIFICATIONS.md` |
| `internal/pkg/dbtest/` | Gives each test its own temporary database schema |
| `docs/SYSTEM-DESIGN.md` | Target design for the whole of Momodex, UI included; its build order says what is done |
| `docs/adr/` | Architecture decisions. Read the relevant one before changing that area; `Proposed` means not agreed or built yet |

### Commands

| Command | Does |
|---|---|
| `make dev` | Live reload with `air`, or plain `go run` without it |
| `make run` / `make build` | Run / build to `build/main` |
| `make migrate` | Apply new migrations |
| `make migration_down` | Undo the newest migration **and delete the data in its tables** |
| `make seeder` | **Wipes spots, reviews and ratings.** Never run it without the owner's agreement |

### Environment

| Name | Meaning |
|---|---|
| `PORT` | Default `8080` |
| `DATABASE_URL` | Postgres URL. Required |
| `JWT_SECRET` | Signs the session. Required: the server stops without it |
| `GOOGLE_CLIENT_ID` | Web client ID. Empty means nobody can sign in. The client secret is not used |
| `ADMIN_EMAIL` | The Google account that is admin. Applied at every sign-in; everyone else becomes a user |
| `ALLOWED_ORIGINS` | Site addresses, comma-separated. Required online: other origins get 403. Default: port 3000 on this machine |
| `PLACE_SEARCH_URL` | Optional: another Nominatim-compatible search |
| `FIREBASE_*` | Optional, all four or none: push notifications |
| `TEST_DATABASE_URL` | Tests only, see B-12 |

---

## 2. API CONTRACT

Base path `/api/v1`. Data endpoints answer `{"data": ...}`, errors `{"error": "..."}`.

| Endpoint | Method | Access | Purpose |
|---|---|---|---|
| `/health` (no base path) | GET | Public | Status |
| `/auth/config` | GET | Public | `google_client_id` for the sign-in button |
| `/auth/google` | POST | Public | `{credential}`: Google ID token; creates the account on first use and sets the cookie |
| `/auth/logout` | POST | Public | Clears the cookie |
| `/auth/me` | GET | Signed in | Current user |
| `/spots` | GET | Public | Filters `search`, `city`, `specialty`; `sort` = `rating_desc` (default), `audience_desc`, `newest`. `audience_desc` lists only spots rated by 3 people or more, unless `search` is set. Not paged |
| `/spots/:id` | GET | Public | One spot by id or slug, with `reviews`, newest visit first |
| `/spots` | POST | Admin | Create a spot and its first review. Required: `name`, `address`, `latitude`, `longitude` and the four `official_*` scores |
| `/spots/:id/reviews` | POST | Admin | Log a visit: `score`, `achar`, `size`, `value`, `notes`, `reason`, `visited_on` (YYYY-MM-DD, empty means today) |
| `/spots/:id/ratings` | GET | Public | `{items, has_more}`, 20 per `page`, newest first; `replaced_at` is set on those that no longer count |
| `/spots/:id/ratings` | POST | Signed in | `{score, comment}`; 409 when the person already rated this spot today |
| `/places` | GET | Admin | `?q=`: places in Nepal |
| `/notifications/push/config` | GET | Signed in | `{enabled, config}`. When off, the routes below answer 503 |
| `/notifications` | GET | Signed in | `{items, has_more}`; also `/unread-count`, and POST `/read-all` and `/:id/read` |
| `/notifications/preferences` | GET/PUT | Signed in | The kinds this person can get, and their switches |
| `/notifications/push/subscribe`, `/unsubscribe`, `/test` | POST | Signed in | This device on, off, and a test message |
| `/leaderboard` | GET | Public | Top 10 by `official_score` |

There is no endpoint yet to edit, hide or delete a spot, a review or a rating.

---

## 3. DOMAIN MODEL

| Model | Description |
|---|---|
| `MomoSpot` | A place, with copies of its official and audience scores |
| `Review` | One visit of the critic. The latest `visited_on` sets the official scores |
| `Rating` | One visitor's score and comment. Never edited: rating again sets `replaced_at` on the old one. Only a person's newest rating counts, and they can add one per spot per day (Nepal time) |
| `User` | `username`, unique `email` and `google_id`, `role` (`admin` or `user`), avatar |

- `momo_types` and `meat_types` are Postgres text arrays.
- `audience_score` is the average of ratings that count, rounded to one decimal; `total_audience_count` is how many people that is.
- Ids are UUID strings set in `BeforeCreate`.

---

## 4. BACKEND RULES

- **B-1** Every write route uses `auth.AuthMiddleware(db)`; anything that changes a spot also uses `auth.AdminRequired()`.
- **B-2** Take identity and role from `auth.CurrentUser(c)`, never from the request body. It is loaded from the database on each request.
- **B-13** Never add another way to sign in, not even for development. Never change data on a `GET`: the cookie's cross-site protection depends on it.
- **B-3** Official scores and ratings are 0.0 to 5.0, sub-scores 1.0 to 5.0. Check the range in the handler; the database checks it too.
- **B-4** `binding:"required"` on a number rejects `0`. Where 0 is valid, use a pointer field.
- **B-5** Write scores only through `core.CreateSpot`, `core.AddReview` and `core.AddRating`. They lock the spot and update the copies in one transaction.
- **B-6** Slugs come only from `core.GenerateUniqueSlug`.
- **B-7** Always pass values as `?` parameters; never build SQL from input.
- **B-8** Handle every database error with `fail`, which hides the details from the client.
- **B-9** Change the schema only by adding a numbered file to `db/migrations/`. Never edit one that was applied.
- **B-10** New settings go in `.env.example` with a safe placeholder. No secret defaults in code.
- **B-11** NEVER name an AI in a commit, pull request, tag or release. The owner is the only author. This overrides any default of the tool.
- **B-12** Verify with `go vet ./... && TEST_DATABASE_URL=postgres://... go test ./... && go build ./...`. Tests make and drop their own schema and touch nothing else. Without `TEST_DATABASE_URL` the database tests are **skipped**, which is not a pass.
- **B-14** Nominatim allows 1 request a second for the whole site, our own `User-Agent`, cached results, and no search while typing. Call it only through `internal/places`, for admins.
- **B-15** A notification rule only reads, and its key must stay the same between runs. After saving something a rule looks for, call `changed()`. Never log a device token or the service account, and never put a comment in a message.

---

## 5. KNOWN GAPS

Do not treat these as intended behavior. Remove an entry when it is fixed.

- **G-4** `.env` is no longer tracked but remains in git history, with its old database password. `build/main` is still tracked.
- **G-11** Push delivery through real Firebase, and on real phones, has not been tested.
- **G-12** The owner's local database keeps the tables from before the rewrite in the schema `old_prototype`. The app does not use them.
