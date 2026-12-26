# Momodex System Design

**Status:** Agreed with the owner, 2026-12-26. Section 8 says which parts are built.
**Depends on:** [ADR-0001](adr/0001-sign-in-sessions-and-admin-access.md) (Google sign-in, cookie session), accepted and built.

## Summary

Keep the current shape: one Next.js site, one Go API, one Postgres database. Four things change:

1. **Critic reviews get a history.** Each visit is its own record, and the newest one is the spot's score.
2. **Ratings are never edited.** A person can rate a spot again; the old rating stays visible, and only their newest one counts.
3. **Public pages are cached by the site,** so visitors rarely wait for a sleeping API.
4. **Place search goes through our API,** because the current version breaks OpenStreetMap's rules.

No queue, separate cache or search engine is needed at this size.

---

## 1. Requirements

**What it does**

| Who | Can |
|---|---|
| Visitor | See the map, top list, directory and spot pages; search and filter; share a link |
| Signed-in user | Rate and comment, rate again after another visit, delete their own ratings. No editing |
| Admin (critic) | Add and edit spots, log a new review visit, hide a spot, delete any comment |

**Assumptions** (guesses to size the design, not measurements)

| | First year |
|---|---|
| Spots | 300 |
| Visits | 1,000 a day, 3 pages each |
| Comments | 10,000 in total |
| Admins | 1 |

That is 3,000 page views a day: about 0.03 a second on average, and under 1 a second even at ten times that. The data is likely tens of megabytes. **Load is not the hard part; cost, cold starts and trust in the scores are.**

**Targets**

- Public pages show content within 2 seconds on a phone, even if the API is asleep.
- No monthly cost.
- An hour of downtime is acceptable. Losing reviews is not.
- One person can run it.

**Out of scope:** phone app, photo uploads, several critics, spots suggested by users, owner accounts, ordering.

---

## 2. High-level design

```
        Browser ───────────── map tiles ──────────▶ OpenStreetMap tiles
           │
           │ pages and /api/*  (one origin, session cookie)
           ▼
   ┌───────────────────┐
   │ Next.js site      │  Public pages: rendered on the server, cached
   │ (Vercel)          │  /api/*: forwarded to the API
   └─────────┬─────────┘
             │ HTTPS
             ▼
   ┌───────────────────┐ ── check sign-in ───────▶ Google public keys
   │ Go API (Render)   │
   │ rules, auth       │ ── place search ────────▶ Nominatim
   └─────────┬─────────┘    (admin only, cached)
             ▼
   ┌───────────────────┐
   │ Postgres (Neon)   │  The only place data is kept
   └───────────────────┘
```

The hosts are the ones chosen for Budget Predictor, whose `DEPLOY.md` describes the free plans. Check the limits again before deploying. Vercel's free plan is for non-commercial use, so adverts or paid listings would mean a different plan or host.

**Reading a spot**

1. The site answers with its cached page straight away.
2. If the copy is older than 5 minutes, the site fetches a new one in the background.
3. If the API is asleep, the visitor still sees the older page.

A page nobody has opened since the last deploy has no copy yet, so it can still meet a cold start. Building all spot pages at deploy time avoids most of these.

**Posting a rating**

1. The browser sends it to `/api/v1/spots/:id/ratings` with the session cookie.
2. The API checks the session and the 0 to 5 range.
3. In one transaction: lock the spot, mark the person's previous rating as replaced, save the new one, recalculate the average.
4. The API returns the rating and the new average, which the page shows at once. Other visitors see it when the cached page refreshes.

---

## 3. Data model

```
users ──< ratings >── momo_spots ──< reviews
```

| Table | Main fields | Notes |
|---|---|---|
| `users` | `id`, `google_sub` unique, `email`, `name`, `avatar_url`, `role` | Drop `password` |
| `momo_spots` | `id`, `slug` unique, `name`, `address`, `city`, `latitude`, `longitude`, `price_range`, `specialty_type`, `momo_types[]`, `meat_types[]`, `hidden_at` | Also holds the derived scores below |
| `reviews` (new) | `id`, `spot_id`, `score`, `achar`, `size`, `value`, `notes`, `reason`, `visited_on`, `created_at` | One per critic visit. A mistake is corrected in place; a new visit is a new row |
| `ratings` (now `comments`) | `id`, `spot_id`, `user_id`, `score`, `comment`, `created_at`, `replaced_at` | Many per person. `replaced_at` is empty on the one that counts; a partial unique index on (`spot_id`, `user_id`) allows only one such row |

**Rules kept by the database**

- `CHECK` limits: scores 0 to 5, sub-scores 1 to 5, valid coordinates.
- The uniqueness and foreign keys above.
- Scores are stored as `numeric(2,1)`, so 4.3 stays 4.3.

**Derived values** on `momo_spots`: the official scores copied from the newest review, `audience_score` and `total_audience_count`. The audience figures use only ratings that are not replaced, so they count people, not posts. These copies make lists cheap to read, and are changed only in the same transaction as the review or rating behind them.

**Types become lists.** `momo_type` is now text such as `Steam Momo, Jhol Momo`, so a filter for one type is a text search. A Postgres array makes it an exact match.

**Migrations** become numbered SQL files run at startup with `goose`, as in Budget Predictor. `AutoMigrate` cannot rename, drop or move data, and later changes will need that. The first file creates the new schema.

**Existing data:** the owner confirmed on 2026-12-26 that nothing needs keeping. Start from an empty database with the new tables; no data move is needed.

---

## 4. API

Base path `/api/v1`. Answers stay `{"data": ...}` and `{"error": "..."}`.

| Endpoint | Access | Purpose | Status |
|---|---|---|---|
| `GET /spots` | Public | All visible spots, short form | Change |
| `GET /spots/:slug` | Public | One spot with its reviews and first page of ratings | Change |
| `GET /spots/:id/ratings?page=` | Public | More ratings | New |
| `POST /spots`, `PUT /spots/:id` | Admin | Add (with its first review), edit | Change / new |
| `PUT /spots/:id/hidden` | Admin | Hide or show again; nothing is deleted | New |
| `POST /spots/:id/reviews` | Admin | Log a new visit | New |
| `PUT /reviews/:id` | Admin | Correct a review | New |
| `POST /spots/:id/ratings` | Signed in | Add a rating; it replaces my earlier one in the average | Replaces `POST /comments` |
| `DELETE /ratings/:id` | Author or admin | Remove a rating; if it was the one that counted, the person's previous one counts again | New |
| `GET /places?q=` | Admin | Place search | New |
| `GET /auth/config`, `POST /auth/google`, `POST /auth/logout`, `GET /auth/me` | Mixed | See ADR-0001 | Mixed |

- One new rating per person per spot per day; a second answers 409. This also stops a double tap from creating two.
- Ratings that no longer count are shown with an "earlier rating" label.
- `/leaderboard` goes away: the site sorts the list it already has.
- Status codes: 400 invalid, 401 not signed in, 403 not allowed, 404 missing, 429 too many requests.

---

## 5. Key decisions

### Search and filters: in the browser

The site loads every spot in short form once and filters locally. At 300 spots that should be roughly 100 to 200 KB before compression. Filtering is instant, several types can be combined, and typing causes no API calls.

*Costs:* it stops being sensible at around 1,000 spots. Then move filters and paging to the API.

### Ranking: the critic decides, the audience needs a minimum

The top list sorts by critic score, then by newest review. Sorting by audience includes only spots rated by at least 3 people; otherwise one friend's 5.0 beats a favorite with two hundred ratings. A spot below 3 is still found by search, filters and the map, with its score and count; it just has no place in the audience ranking.

### Place search: on submit, through our API

[Nominatim's policy](https://operations.osmfoundation.org/policies/nominatim/) forbids search-as-you-type, allows at most 1 request a second for the whole site, and asks apps to identify themselves. It also asks for caching, a proxy if possible, and a way to switch provider without a software update. Therefore:

- The admin presses **Search**; nothing is sent while typing.
- The API makes the call with a Momodex `User-Agent`, at most one a second, and remembers results.
- The service address is a setting.
- The admin can drag the pin to the exact door, since addresses in Nepal are often approximate.

### Map tiles

The [tile policy](https://operations.osmfoundation.org/policies/tiles/) asks for the address `https://tile.openstreetmap.org/{z}/{x}/{y}.png`, visible attribution, and a tile address that can be changed. The current code uses the older `{s}.` form. There is no guarantee of service, so the site must still work as a list when the map does not load.

### Postgres only

Remove the SQLite fallback. Search already fails on it, and arrays and `CHECK` rules would widen the gap. Local development uses Postgres in Docker.

---

## 6. Failure and safety

| If this fails | Visitors see | Handling |
|---|---|---|
| API asleep or down | Cached pages; ratings are slow or fail | Say the server is waking up, keep the typed text, offer to retry |
| Database down | Cached pages | API answers 503; `/health` reports it |
| Google sign-in | Everything except rating | Existing sessions keep working |
| Nominatim | Nothing | Admin places the pin by hand |
| Tiles | Grey map | The list still works |

- **Failed is not empty.** `api.ts` now turns errors into empty lists. If the cached page were built from one, everyone would see "no spots". A failed fetch must raise an error so that the old copy is kept.
- **Abuse:** limit ratings per user and sign-ins per address. Google accounts and counting one rating per person stop casual vote stuffing, not a determined person.
- **Backups:** a weekly `pg_dump` kept away from the database host, with a restore tried once before launch. Free hosting is not a backup.
- **Monitoring:** a free uptime check on the site and `/health`, and errors in the host's log. Frequent checks also keep the API awake, which uses up free hours.

---

## 7. Trade-offs

| Choice | Gain | Price |
|---|---|---|
| Keep two services | No rewrite; the Go code stays | Two deployments, API cold starts |
| Cached pages | Fast, and survives a sleeping API | Up to 5 minutes out of date |
| Filter in the browser | Instant and simple | A limit on the number of spots |
| Stored averages | Cheap lists | Every write must recalculate |
| Review history | Shows how a place changes, the site's most distinctive feature | One more table |
| Ratings kept, newest counts | An honest record, and nobody counts twice | A slightly longer write, and older ratings need a label |
| Free hosting | No cost | Cold starts, limits, no guarantees |

**Considered and not chosen: Next.js alone, without the Go API.** One deployment and no cold start from Render make it the simplest thing to run. It means rewriting a working API, and leaves the pattern shared with Budget Predictor. If the Go service becomes a burden, this is the first alternative to look at.

---

## 8. Build order

Each stage can be released by itself.

1. **Make it safe:** done, see ADR-0001.
2. **Follow the map rules:** done.
3. **Get the data right:** done. Hiding a spot (`hidden_at`) waits for stage 5.
4. **Real sign-in:** done, see ADR-0001.
5. **Finish the features:** the review log, its history and push notifications (`NOTIFICATIONS.md`) are done. Editing, hiding and deleting are not.
6. **Go public:** cached server-rendered pages, page titles and share previews, backups, uptime check, deploy.

Stages 1 to 4 come before launch because they change who may write, and what a rating is.

---

## 9. When to revisit

| Signal | Then |
|---|---|
| Around 1,000 spots | Filter and page in the API; group map pins |
| Visitors often meet cold starts | Pay for an API that stays awake, or drop the separate API |
| Traffic strains the free OSM services | A paid or self-hosted tile and search provider |
| A second critic | Add an author to `reviews`; decide how scores combine |
| Photos | Object storage, size limits and moderation, in its own ADR |
| Money is involved | Hosting terms, and separating adverts from scores |

## 10. Owner's decisions (2026-12-26)

1. Nothing in the current database needs keeping.
2. A rating is never changed, but a person can add a new one.
3. The audience ranking needs at least 3 ratings. Search shows every spot.
4. The site stays non-commercial, so Vercel's free plan fits.

Chosen while writing this up, and open to change: only a person's newest rating counts, and they can add one per spot per day.
