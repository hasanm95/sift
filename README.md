# Sift

A marketplace where sellers post items with photos, and buyers search and filter a huge number of them fast.

This is a proof of work project. The goal is not many features. The goal is to show that the system **stays fast at scale**: millions of listings, many people searching at the same time, and photos that never slow a listing down.

Live URL: TODO
Status: TODO (update as you build)

---

## 1. Scope

### In scope
- Seller posts an item: title, details, price, location, photos
- Seller edits, removes, or marks an item as sold
- The system prepares uploaded photos automatically so they load fast
- Buyer searches by words and filters by price, type, and location
- Buyer opens an item to see full details

### Out of scope (do not build)
- Payments
- Chat / messaging
- Accounts beyond what posting and searching need
- Notifications, favourites, reviews
- Anything not needed for fast search and fast photos

If a feature is not on the in scope list, it waits until the load test is done.

---

## 2. Rules that must never break

| # | Rule | How it is protected |
|---|------|---------------------|
| 1 | Search never shows a sold or removed item as available | Search only returns `status = 'active'`. If search moves to a replica or search engine, results are checked again on the primary database. |
| 2 | A half-finished upload never creates a broken listing | The listing is complete without photos. An unfinished upload only leaves a `pending` photo row, which buyers never see. |
| 3 | Photos never block a listing from showing up | The listing is `active` as soon as it is saved. Photos are processed in the background. |
| 4 | Fast search still returns correct results | Search reads from the same table that is edited, so changes show at once. |

Extra rules:
- Never trust a `status` field sent by the client. Status is set by the server.
- Always take `seller_id` from the login token. Never from the request body or URL.
- Never delete a listing row when a seller removes it. Set `status = 'removed'`.
- A photo URL is only returned for photos with `status = 'ready'`.

---

## 3. Stack

| Part | Choice |
|------|--------|
| Language | Go |
| Database | PostgreSQL 16 on RDS |
| Search | Postgres full-text (`tsvector` + GIN) plus `pg_trgm` for typo/prefix |
| Backend shape | One Go module, two binaries: `api` and `worker` |
| DB access | `pgx` and `sqlc` for typed queries, `goose` for migrations |
| Photo storage | S3, uploaded directly with pre-signed URLs |
| Photo delivery | CloudFront |
| Photo processing | `govips` (libvips) inside `worker`, output WebP, metadata stripped |
| Queue | River (job queue inside Postgres). SQS with an outbox table is the escape hatch. |
| Cache | None at the start. Redis is a fix, not a foundation. |
| Frontend | Minimal static HTML/JS served by the API |
| Hosting | AWS: ALB, 2x EC2 `c7g.large` for api, 1x EC2 for worker, RDS `r6g.large` gp3 |
| Load test | k6 on its own EC2 in the same region |
| Observability | `slog` for logs, Prometheus `/metrics`, `pg_stat_statements` on |

### Why this stack

- **Go, not Nest.** The thing being proven is latency under many concurrent searches. Go uses little memory and handles concurrent work well with goroutines.
- **Postgres first for search.** Fewer moving parts means the load test measures my schema and indexes, not my skill at running a search cluster. If Postgres is not enough, the load test gives the numbers that justify moving.
- **Pre-signed uploads.** The raw file never passes through the api server, so uploads do not use its bandwidth.
- **River, not SQS, at first.** The photo update and its job are saved in one transaction. River also handles retries and stuck jobs. The risk is that jobs add load to the same database as search. The load test must check this.
- **Separate worker machine.** Resizing cannot take CPU from the api.
- **No cache yet.** Redis before testing would hide the real database cost.
- **Fixed instances, not autoscaling.** The point is to find where it breaks.
- **`pg_stat_statements` from day one.** It shows the slow queries.

Build note: `c7g` is ARM, and `govips` needs CGO and libvips. Build the worker image for `arm64`.

### Search index plan (Postgres)

- `search_vector` is a stored generated column: `title` weighted A, `details` weighted B.
- GIN index on `search_vector` for word search.
- `pg_trgm` GIN index on `title` for typo tolerance and prefix matching.
- B-tree indexes for filters and sort:
  - `(status, created_at DESC, id DESC)` for the default page
  - `(status, price)`, `(status, type)`, `(status, location)` for filters
- Keyset (cursor) pagination, not `OFFSET`.
- No exact `COUNT(*)`. Fetch `limit + 1` rows to know if there is a next page.
- Known risk: the GIN index finds matches, but it cannot sort by `ts_rank`. A common word means ranking every match. Measure this in the load test.

---

## 4. Data model

Tables:

- `users` (seller and buyer are the same table)
- `listings`
- `listing_photos`
- `categories` (`id`, `name`) — item `type`
- `locations` (`id`, `name`) — city or area. No "within 5 km" search.
- River's own tables (created by River migrations)

### The most important table: `listings`

| Column | Purpose |
|--------|---------|
| `id` | Primary key |
| `seller_id` | Who posted it |
| `title` | Searchable |
| `details` | Searchable |
| `price` | Filterable |
| `type` | Filterable (category) |
| `location` | Filterable |
| `status` | `active`, `sold`, `removed` |
| `search_vector` | Generated text vector for full-text search |
| `created_at` | Sort order |
| `updated_at` | Last change |

`sold` and `removed` rows stay in the table, but never show in search.

### `listing_photos`

| Column | Purpose |
|--------|---------|
| `id` | Primary key |
| `listing_id` | Owner |
| `status` | `pending`, `processing`, `ready`, `failed` |
| `original_key` | Where the raw upload is stored |
| `display_key` | The prepared image. Filled when `ready`. |
| `width`, `height`, `bytes` | Filled after processing |
| `created_at` | Used to find old `pending` rows |

### Data rules the code must check
- Only the seller can edit, remove, or mark a listing as sold.
- A photo belongs to one listing.
- A listing needs a title, price, type, and location. Photos are optional.

### Units
- `price` is stored in the smallest currency unit, never as a float.
- All times are stored in UTC.

---

## 5. API design

All endpoints except signup, login, search, listing detail, and the reference-data reads (`GET /categories`, `GET /locations`) need a valid token.

### Auth
| Method | Path | Notes |
|--------|------|-------|
| POST | `/signup` | Creates a user. |
| POST | `/login` | Returns a token with `user_id`. Passwords stored as hashes. |

Buyers do not need an account. Only sellers do.

### Reference data
| Method | Path | Notes |
|--------|------|-------|
| GET | `/categories` | Lists item types. Public, so buyers can build search filters. |
| POST | `/categories` | Creates an item type. Needs a token. |
| GET | `/locations` | Lists locations. Public. |
| POST | `/locations` | Creates a location. Needs a token. |

`GET` is public because buyers filter search by type and location without an account. Any authenticated user can create entries. Seed starter data with `make seed` (idempotent).

### Seller
| Method | Path | Notes |
|--------|------|-------|
| POST | `/listings` | Creates an `active` listing. |
| PATCH | `/listings/:id` | Edits title, details, price, type, location. |
| POST | `/listings/:id/sold` | Marks it `sold`. |
| DELETE | `/listings/:id` | Marks it `removed`. |
| POST | `/listings/:id/photos` | Creates a `pending` photo and returns an upload URL. |
| POST | `/listings/:id/photos/:photoId/complete` | Says the upload is done. Queues the job. |
| DELETE | `/listings/:id/photos/:photoId` | Removes a photo. |

### Buyer
| Method | Path | Returns |
|--------|------|---------|
| GET | `/search` | Query `q`, `price_min`, `price_max`, `type`, `location`, `cursor`, `limit`. |
| GET | `/listings/:id` | Full details and ready photos. |

### Behavior decisions

**POST `/listings`**
- Validate title, price, type, location.
- Save as `active`.
- Safe to repeat? TODO (idempotency key, or accept duplicates).

**Photo upload**
1. The api creates a `pending` row and a pre-signed S3 PUT URL.
2. The client uploads straight to S3.
3. The client calls `complete`. The api checks that the file exists and is not too big, then inserts the River job in the same transaction.
4. The worker resizes, converts to WebP, strips metadata, and sets `ready`.

**When photo jobs fail**
- Max 5 attempts. After the last one, set the photo to `failed` so the seller can retry.
- A broken file is cancelled at once, not retried.
- Set a job timeout and a short rescue time for stuck jobs.
- Jobs must be safe to run twice. Use fixed file names per photo.
- A scheduled job checks `pending` photos older than 1 hour. If the file is in S3, queue it. If not, mark it `failed`.
- Alert on discarded jobs.
- Never keep a transaction open while downloading, resizing, or uploading.

**DELETE `/listings/:id`**
- Set `status = 'removed'`. It leaves search at once.
- Clean up S3 files later in a background job.

**GET `/search`**
- Only `status = 'active'`.
- `websearch_to_tsquery` on `search_vector`, plus `pg_trgm` for prefix/typo.
- Sort by `ts_rank` then `id` when there is a query. Sort by `created_at` then `id` when there is not.
- The cursor holds the last row's sort value and `id`.
- Cap `limit` at 100.

**GET `/listings/:id`**
- `removed` returns 404.
- `sold` is returned and marked as sold.
- Only `ready` photos are returned.

### Error responses
TODO: decide the list (401, 403, 404, 409, 422).

---

## 6. Build order

Do these one by one. Do not start the next until the current one works on production.

- [ ] 0. Tiny deploy: `/health` reads one row from the production database
- [ ] 1. Post an item, no photos (create, edit, sold, remove)
- [ ] 2. Search and filter
- [ ] 3. Photo upload and automatic preparation
- [ ] 4. Item detail page
- [ ] 5. Fake data script (millions of listings)
- [ ] 6. Load test, find the slow point, fix, test again
- [ ] 7. Finish this README

Set an AWS Budget alert before step 0. Time box: this should not become a three week build.

---

## 7. Load test plan

### Each simulated buyer
Searches by words, applies filters, pages through results, opens one listing.

### Each simulated seller (a smaller share)
Posts a listing, uploads a few photos, edits it, marks it sold or removes it.

### Setup
- Fake data script inserts 1,000,000+ listings with `pgx` batch inserts. Most photo rows are marked `ready`.
- Test runs against the real production setup.
- k6 runs on its own EC2 in the same VPC. Watch its CPU too.
- Start with 100 concurrent buyers, then 500, 1,000, 5,000.

### Three runs to compare
1. Search only
2. Search while many photos are uploading
3. Same as run 2, after the fix

### Numbers to record
- Concurrent buyers and sellers, requests per second
- Median, p95, p99 response time
- Error rate
- Search query time in the database
- Database CPU and connection count
- Server CPU and memory
- Search correctness
- Photo ready time (upload to `ready`, p95)

### Targets
- Search p95 under 150 ms
- Listing detail p95 under 100 ms
- Error rate under 1%
- Wrong results in search: 0
- Broken listings from a half-finished upload: 0

### Likely trouble spots
- Ranking very common words
- Missing indexes
- River jobs adding database load
- Connection pool running out (give api and worker separate limits)

Do not fix these in advance. Test first, then fix what breaks. Possible fixes, in order: better queries and indexes, fewer workers, read replica, search engine or SQS.

### Also test these cases
- A listing is removed or sold while a buyer is searching
- Read a listing before its photo is ready
- Kill the worker mid-job: the listing still shows, and the job runs again
- Close the browser after upload, before `complete`
- Upload a broken file
- Search with no filters, and with all filters

---

## 8. Results

Fill this in after testing. Write what really happened.

### Round 1
- Setup: TODO
- Data size: TODO
- Concurrent buyers / sellers: TODO
- Result: TODO
- What broke: TODO
- Why it broke: TODO
- How I fixed it: TODO
- Result after the fix: TODO

(Repeat for each round.)

### Final numbers

| Metric | Before fixes | After fixes |
|--------|--------------|-------------|
| Listings | TODO | TODO |
| Requests per second | TODO | TODO |
| Search p95 | TODO | TODO |
| Detail p95 | TODO | TODO |
| Photo ready p95 | TODO | TODO |
| Error rate | TODO | TODO |
| Wrong results | TODO | TODO |

### What would break next at 10x
TODO

---

## 9. Definition of done

- [ ] Runs on real production
- [ ] Loaded a large number of listings
- [ ] Ran many searches at once
- [ ] Found the slow point
- [ ] Fixed it and tested again
- [ ] Section 8 is complete
- [ ] All four rules in section 2 are tested

---

## 10. How to run locally

TODO (install, database, object storage, environment variables, start command)

## 11. How to run the load test

TODO (fake data command, load test command)