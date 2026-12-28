# Too Good To Go: Backend

Go + Gin backend, organized with Clean Architecture.

## Run

Requires Go 1.24+.

```bash
go run ./cmd/api
```

That's the only command needed. (On a fresh clone without `go.sum`, run
`go mod tidy` once first and commit the generated `go.sum`.) Configuration comes from environment variables
(see `.env.example`). Every variable has a safe development default, so the
server starts without any setup. To override values locally:

```bash
cp .env.example .env     # Windows: copy .env.example .env
```

Real environment variables always take precedence over `.env`. The `.env` file
is parsed by `godotenv`; application-specific types and constraints are then
validated by the config loader. Invalid values (e.g. `HTTP_PORT=abc`) stop
startup with an error listing every bad variable.

Check it is up:

```bash
curl -i http://localhost:8080/health
```

Run tests:

```bash
go test ./...
```

The dependency graph is generated with Google Wire. After changing providers in
`internal/injector/wire.go`, regenerate the checked-in implementation with:

```bash
go generate ./internal/injector
```

Build a binary with a version stamp:

```bash
go build -ldflags "-X main.version=v0.1.0" -o bin/api ./cmd/api
```

## Configuration

| Variable | Default | Description |
|---|---|---|
| `APP_ENV` | `development` | `development`, `staging` or `production` |
| `HTTP_HOST` | (all interfaces) | Listen host |
| `HTTP_PORT` | `8080` | Listen port |
| `HTTP_READ_TIMEOUT` | `10s` | Max time to read a request |
| `HTTP_WRITE_TIMEOUT` | `15s` | Max time to write a response |
| `HTTP_IDLE_TIMEOUT` | `60s` | Keep-alive idle timeout |
| `HTTP_SHUTDOWN_TIMEOUT` | `10s` | Grace period for in-flight requests on SIGINT/SIGTERM |
| `HEALTH_CHECK_TIMEOUT` | `2s` | Timeout per dependency check in `/health` |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `HTTP_MAX_BODY_BYTES` | `1048576` | Max request body size (1 KiB to 64 MiB); larger bodies get `413` |
| `OTP_LENGTH` | `6` | Digits in an OTP (4-8) |
| `OTP_TTL` | `5m` | OTP lifetime |
| `OTP_MAX_ATTEMPTS` | `5` | Verification attempts per OTP (1-20) |
| `OTP_RESEND_COOLDOWN` | `1m` | Minimum time between two codes for the same phone |
| `OTP_EXPOSE_CODE` | `false` | Enable `debug_code` with fake SMS outside production or for listed Ferzz test numbers in staging. Local Docker Compose defaults to `true` |
| `OTP_EXPOSE_CODE_PHONES` | (none) | Comma-separated test numbers required when exposing Ferzz codes in staging |
| `SMS_PROVIDER` | `fake` | Use `fake` for the local sandbox or `ferzz` for real OTP SMS |
| `FERZZ_ACCESS_TOKEN` | (none) | Required when `SMS_PROVIDER=ferzz` |
| `AUTH_RATE_LIMIT` | `20` | Requests per client IP per window on `/auth/otp/*` |
| `AUTH_RATE_WINDOW` | `1m` | Window for `AUTH_RATE_LIMIT` |
| `REDIS_URL` | (none) | `redis://[:password@]host:port/db` (`rediss://` for TLS). Stores OTPs and rate-limit counters. **Required** when `APP_ENV` is not `development`; unset in development falls back to process memory |
| `REDIS_KEY_PREFIX` | `tgtg:` | Prefix for every Redis key, so environments can share one Redis |
| `DATABASE_URL` | (none) | `postgres://user:pass@host:5432/db?sslmode=disable`. Stores users and their roles. **Required** when `APP_ENV` is not `development`; unset in development falls back to process memory (users are lost on restart) |
| `JWT_SECRET` | (random in development) | HS256 signing secret, min 32 chars. **Required** when `APP_ENV` is not `development`; unset in development generates a random one per start |
| `JWT_ISSUER` | `too-good-to-go-backend` | `iss` claim, checked on every request |
| `JWT_ACCESS_TTL` | `1h` | Access token lifetime |
| `ADMIN_PHONES` | (none) | Comma separated phones that become `admin` on first login |
| `VENDOR_PHONES` | (none) | Comma separated phones that become `vendor` on first login |
| `TRUSTED_PROXIES` | (none) | Comma separated proxy IPs/CIDRs for `X-Forwarded-For` |

No secret or environment specific value is committed: `.env` is git-ignored and
only `.env.example` (placeholders and defaults) is tracked.

## OTP authentication

Login is passwordless: the client requests a one-time code by SMS, then
verifies it. A successful verify logs the user in (creating the account on
first login) and returns a JWT access token.

| Method | Path | Auth | Description |
|---|---|---|---|
| `POST` | `/auth/otp/request` | none | `{"phone": "09123456789"}` sends a code. Iranian local, `98...` and E.164 formats are accepted |
| `POST` | `/auth/otp/verify` | none | `{"phone": "...", "code": "123456"}` checks and consumes the code, then returns a session (below) |

Successful verify response:

```json
{
  "verified": true,
  "phone": "+989123456789",
  "access_token": "eyJhbGciOiJIUzI1NiIs...",
  "token_type": "Bearer",
  "expires_in": 3600,
  "user": { "id": "5f0c6d1e-...", "phone": "+989123456789", "role": "customer" }
}
```

Send the token as `Authorization: Bearer <access_token>`. `expires_in` is in
seconds (`JWT_ACCESS_TTL`); there is no refresh token yet, so log in again
after it expires.

Error codes clients should handle:

| Status | `code` | Meaning |
|---|---|---|
| 400 | `INVALID_PHONE_NUMBER` | Phone cannot be parsed |
| 400 | `BAD_REQUEST` | Body is not JSON, or the code has the wrong length or non-digits (does **not** use up an attempt) |
| 400 | `OTP_INVALID` | Wrong code; `details.remaining_attempts` says how many tries are left |
| 400 | `OTP_EXPIRED` | Code expired, already used, or never requested |
| 429 | `OTP_ATTEMPTS_EXCEEDED` | Too many wrong codes; request a new one |
| 429 | `OTP_RESEND_TOO_SOON` | New code requested within `OTP_RESEND_COOLDOWN` |
| 429 | `TOO_MANY_REQUESTS` | Per-IP limit on `/auth/otp/*` hit |
| 413 | `PAYLOAD_TOO_LARGE` | Body larger than `HTTP_MAX_BODY_BYTES` |

Every `429` carries a `Retry-After` header (seconds) and
`details.retry_after_seconds`.

Abuse protection: OTPs are stored only as salted hashes, attempts are counted
atomically before comparing, codes are single use, and SMS sending is limited
per phone (cooldown) and per IP (rate limit). The rate limiter keys on the
client IP, so set `TRUSTED_PROXIES` correctly behind a reverse proxy. If Redis
is unreachable the rate limiter lets requests through (and logs an error)
rather than blocking all logins; OTP operations fail with 500.

**Storage.** With `REDIS_URL` set, OTPs and rate-limit counters live in Redis
and are shared by every instance:

| Key | Type | TTL |
|---|---|---|
| `<prefix>otp:<phone>` | hash: `code_hash`, `salt`, `created_at`, `expires_at` (Unix ms), `attempts`, `used` | `max(OTP_TTL, OTP_RESEND_COOLDOWN)` |
| `<prefix>ratelimit:auth:<ip>` | counter | `AUTH_RATE_WINDOW` |

Every write is a Lua script, so cooldown, attempt counting and single use stay
atomic across instances. Scripts only use commands from Redis 2.6+, so any
Redis version works. Redis is pinged at startup (a wrong `REDIS_URL` stops the
server) and is reported in `/health` as `checks.redis`.

With `SMS_PROVIDER=fake`, use `LOG_LEVEL=debug` to read the code in the
`fake sms sent` log, or enable `OTP_EXPOSE_CODE` to receive `debug_code`
from `/auth/otp/request` outside production.

For real SMS, create a Ferzz service and access token. Match its code length
and expiry to `OTP_LENGTH` and `OTP_TTL`, then set `SMS_PROVIDER=ferzz`,
`FERZZ_ACCESS_TOKEN`, and `OTP_EXPOSE_CODE=false` in the backend environment.
Test delivery to your own number through `POST /auth/otp/request`, then submit
the received code to `POST /auth/otp/verify`.

In staging, set `OTP_EXPOSE_CODE=true` and list dedicated test account numbers
in `OTP_EXPOSE_CODE_PHONES` to receive `debug_code` after a successful Ferzz
send for those numbers. Requests for other numbers still send an SMS. Anyone
who can reach the staging API can sign in as a listed test account, so keep
administrator and real user numbers out of this list.

## Health endpoint

`GET /health` (also `HEAD`)

| Status | When |
|---|---|
| `200 OK` | Service and every registered dependency check pass |
| `503 Service Unavailable` | A dependency check fails or times out, or the server is shutting down |

```json
{
  "status": "ok",
  "version": "dev",
  "timestamp": "2026-10-25T10:00:00Z",
  "checks": { "postgres": { "status": "ok", "latency_ms": 3 } }
}
```

`checks` appears once dependencies are registered. To add one, implement
`serviceinterface.HealthChecker` (`Name()`, `Check(ctx)`) in the infrastructure
layer and pass it to `service.NewHealthService` in `internal/injector`.
Failure reasons are logged, never returned, because `/health` is public.

## Authentication and RBAC (JWT)

Protected routes require an HS256 access token:
`Authorization: Bearer <access_token>`.

| Method | Path | Access | Description |
|---|---|---|---|
| `GET` | `/auth/me` | any role | User id and role proven by the token |
| `GET` | `/test/customer` | `customer` | RBAC test route |
| `GET` | `/test/vendor` | `vendor` | RBAC test route |
| `GET` | `/test/admin` | `admin` | RBAC test route |
| any | `/vendor/stores...`, `/vendor/store-requests...`, `/vendor/dashboard` | `vendor` | Vendor store & dashboard management |

A missing, malformed, expired or wrongly signed token, a wrong issuer or
algorithm, or an unknown role gets `401 UNAUTHORIZED`; a valid token with the
wrong role gets `403 FORBIDDEN`.

Tokens are issued by `POST /auth/otp/verify`, which calls
`SessionService.Login` once the code is accepted. It loads or creates the user;
new users are `customer` unless their number is in `ADMIN_PHONES` /
`VENDOR_PHONES`. Roles of existing users are never changed on login.

### Users in PostgreSQL

With `DATABASE_URL` set, users live in the `users`, `roles` and `user_roles`
tables and orders in `orders`, `order_items` and `payments` (with `stores` and
`offers`), all from `migrations/`. The migrations need the **PostGIS**
extension (`stores.location`) and a superuser to create it; the
`postgis/postgis:16-3.4` Docker image has it. Apply them before starting the
server:

```bash
make migrate-up DB_URL="postgres://app:app@localhost:5432/tgtg?sslmode=disable"
```

The server checks the schema at startup and refuses to start with
`database schema is missing or outdated` if the migrations were not applied.
`/health` reports `postgres` once it is connected.

- **IDs.** Tokens and API responses carry `users.public_id` (UUID). The numeric
  `users.id` never leaves the database.
- **First login** inserts the user and grants one role: `customer`,
  `vendor_owner` (for `VENDOR_PHONES`) or `admin` (for `ADMIN_PHONES`). It is a
  single `INSERT ... ON CONFLICT (phone)`, so parallel first logins create one
  user. `last_login_at` is updated on every successful login.
- **Roles.** A user acts with one role: the strongest they have in
  `user_roles` (`admin` > `vendor_owner`/`vendor_staff` → `vendor` >
  `customer`). `support` has no API role yet and is ignored. A user with no
  mapped role is never given a default one: they get `403 FORBIDDEN`
  (`this account has no role assigned`).
- **Status.** `suspended` or `deleted` users get `403 FORBIDDEN`
  (`this account is not active`) and no token.
- **Every request is checked.** `Authenticate` reloads the user by the token's
  ID, so suspending a user, deleting them or changing their roles takes effect
  on their next request, not when the token expires. The role used for access
  checks is the stored one, not the one in the token. A token for a user that
  no longer exists gets `401`.

OTP codes stay in Redis (the `otp_codes` table is not used): they are
short-lived and Redis expires them on its own.

Integration tests run against a real database when `TEST_DATABASE_URL` is set
(each test creates and drops its own schema, so any empty database works);
otherwise they are skipped:

```bash
TEST_DATABASE_URL="postgres://app:app@localhost:5432/tgtg_test?sslmode=disable"   go test ./internal/infrastructure/repository/postgres/
```

To protect a new route:

```go
group := r.Group("/vendor", authMW.Authenticate(), authMW.RequireRoles(enum.RoleVendor))
```

Handlers read the caller with `c.GetString(bootstrap.CtxKeyUserID)` and
`c.GetString(bootstrap.CtxKeyUserRole)`.

## My orders

`GET /orders` returns the signed-in user's order history, newest first. Any
role may call it (vendors and admins can buy too); the query is always scoped
to the caller, so other users' orders can never be listed.

| Query | Meaning |
|---|---|
| `group` | `all` (default), `upcoming` (`pending_payment`, `paid`, `ready`) or `past` (`completed`, `cancelled`, `expired`, `no_show`) |
| `status` | comma-separated statuses, e.g. `completed,cancelled`; with `group`, only statuses in both apply |
| `limit` | page size, 1-50 (default 20) |
| `cursor` | `next_cursor` of the previous page |

```bash
curl -H "Authorization: Bearer $TOKEN" "http://localhost:8080/orders?group=upcoming&limit=10"
```

```json
{
  "orders": [{
    "id": "787f7da2-dc02-4da1-aede-0656d14aac47",
    "status": "paid",
    "group": "upcoming",
    "payment_status": "succeeded",
    "store": { "id": "47c2b53a-...", "name": "نان صبحگاهی", "pickup_address": "تهران، خیابان ولیعصر، پلاک ۱۲" },
    "items": [{ "title": "بسته شانسی نان", "offer_type": "surprise_bag", "quantity": 1, "unit_price": 40000 }],
    "items_total": 40000, "service_fee": 0, "total_amount": 40000,
    "pickup_start": "2026-11-13T14:30:00Z", "pickup_end": "2026-11-13T15:30:00Z",
    "created_at": "2026-11-13T10:00:00Z"
  }],
  "next_cursor": null
}
```

- Amounts are in Toman and times in UTC; the client formats them (Jalali
  dates, "today").
- `payment_status` is the latest payment attempt (`initiated`, `succeeded`,
  `failed`), or `null` before payment starts. `reserved_until` (the payment
  deadline) is only present for `pending_payment`.
- The pickup window comes from the ordered offers; the store address is the
  pickup address.
- Pagination is keyset on `(created_at, id)`: pages stay stable while new
  orders arrive. An empty history is `200` with `"orders": []`.
- Invalid `group`, `status`, `limit` or `cursor` is `400` with the bad fields
  in `details`.

Without `DATABASE_URL` orders are kept in memory and the list starts empty:
nothing creates orders yet.

## Vendor dashboard

`GET /vendor/dashboard` returns dashboard metrics for the authenticated vendor (`vendor` role only: `401` without a valid token, `403` for any other role), scoped strictly to stores owned by that vendor.

| Query | Meaning |
|---|---|
| `store_id` | Optional UUID of an owned store to narrow the summary; unknown or unowned store IDs return `404` |
| `recent_limit` | Maximum recent reservations returned, 1-50 (default 10) |

- Returns `active_store`, `stores`, `pending_store_requests`, `kpis` (`received_revenue`, `reserved_packages`, `available_packages`, `active_offers`), `reservation_counts` (per status plus `active` and `total`), `today` (Asia/Tehran day activity), `financial` (payout summary + commission plan), `nearest_reservation`, and `recent_reservations`.
- All queries run inside a single read-only `RepeatableRead` snapshot in PostgreSQL, with `Cache-Control: no-store`. Amounts are in Toman and timestamps are UTC.

## Admin panel endpoints

All routes below require an admin JWT. Admin GETs set `Cache-Control: no-store`.
Lists use `page` (1-1,000,000, default 1) and `limit` (1-100, default 20).

### Global offers and orders

- `GET /admin/offers`: filters `search`, `status=active|inactive|draft|sold_out|expired|cancelled`, `category=<category id>`, `page`, and `limit`. `inactive` means every non-active offer status.
- `GET /admin/orders`: filters `search`, `status` or `active`, `store_id`, `vendor_id`, Tehran local `date=YYYY-MM-DD`, `page`, and `limit`.
- `GET /admin/orders/:id`: full order detail. `vendor_id` is `vendors.public_id`; `delivery_status` is `pending`, `ready_for_pickup`, `delivered`, or `not_delivered`.
- `GET /admin/customers`, `GET /admin/customers/:id`, and `GET /admin/customers/:id/orders`: customer profiles and histories.

### Finance

- Overview/report, plans, commission, subscriptions, transactions, settlements:
  `GET/PATCH /admin/finance/...`.
- Sales count when `status` is `paid`, `ready`, `completed`, or `no_show`.
- Financial and daily totals use Toman snapshot columns and Asia/Tehran day boundaries.
- Pending settlements include `pending` and `approved` payout requests.
- Transactions are a read-only union of payments, refunds, paid payouts, and active subscription fees.
- Effective checkout commission precedence is vendor override, active subscription plan, category override, platform default, then 15%.

### Support, settings, and activity

- `GET /admin/support/tickets`, `GET /admin/support/tickets/:id`, and `POST /admin/support/tickets/:id/reply`.
- `GET/PATCH /admin/settings` for `support_phone`, `cancel_window_hours`, and `maintenance_mode`.
- `GET /admin/activity` for the admin audit log.

## Docker

### Order notifications

Migration `000029` enables a durable in-app notification inbox. The API process
runs a worker every 15 seconds. A database trigger queues a vendor notification
when an order becomes paid, in the same transaction as confirmation. Replayed
requests and paid-to-ready transitions keep a single notification per recipient,
order, and kind. Existing paid orders are not backfilled as new orders.

The worker queues pickup reminders for the customer and store owner during the
30 minutes before the earliest pickup window of a paid or ready order. Completed,
cancelled and expired orders are skipped. Jobs survive restarts and inbox inserts
are atomic with job completion. Multiple API instances share the same durable queue.

Delivery uses `NotificationService`, which checks the saved account preferences
before inserting the message into the inbox. A disabled preference consumes that
event without delivering it. Turning a preference back on applies to future
events. Preferences do not remove notifications already delivered.

`GET /account/notifications?page=1&limit=20` requires the account's bearer token
and returns `{items, page, has_more}`. Items contain `id`, `kind`, `title`, `body`,
`order_id`, and `created_at`. Results are scoped to the signed-in account.
The frontend's `/api` proxy exposes this as `/api/account/notifications`.
This channel stores real inbox entries. A visual inbox, browser push and SMS
delivery require their respective frontend or provider integrations.

To check locally, rebuild with `docker compose up -d --build`, sign in as the
store owner, enable new-order notifications, and confirm a new customer order.
Wait up to 15 seconds, then call the inbox endpoint with the vendor's token.
Disable the preference and confirm a different order to verify no new message
is delivered. Use fresh orders for each check. For a local sandbox that has no
payment confirmation endpoint, confirm only your disposable test reservation
in PostgreSQL by updating its status from `pending_payment` to `paid`.

To check reminders, use a paid or ready test order whose pickup starts within
30 minutes. Check both recipient inboxes after the next worker cycle. A future
test order can be rescheduled through the existing offer editor. Updating
preferences after a reminder was processed does not replay that reminder.

Start PostgreSQL/PostGIS, Redis, migrations, seed profile, and the API:

```bash
docker compose up -d --build
docker compose --profile seed run --rm seed
docker compose ps
curl http://localhost:8080/health
```

## Vendor approval (admin)

Admins review stores under `/admin/vendors` (admin role only: `401` without a
valid token, `403` for any other role). Approval is per store, so a "vendor"
here is a store; `stores.status` is the only status there is.

| Action | From | To | Body |
|---|---|---|---|
| `POST /admin/vendors/{id}/approve` | `pending` | `approved` | none |
| `POST /admin/vendors/{id}/reject` | `pending` | `rejected` (final) | `reason_code`, `message` |
| `POST /admin/vendors/{id}/suspend` | `approved` | `suspended` | `reason_code`, `message` |
| `POST /admin/vendors/{id}/reactivate` | `suspended` | `approved` | none |

- `GET /admin/vendors?status=pending,approved&search=نان&page=1&page_size=20`
  lists stores newest first. `total` counts the filtered stores; `counts`
  counts every store per status (ignoring filters) for the summary cards.
  `GET /admin/vendors/{id}` returns one store.
- `message` must be 20-500 characters after trimming. Reject reasons:
  `unverifiable_address`, `invalid_owner_info`, `invalid_contact`,
  `missing_documents`, `ineligible_category`, `other`. Suspend reasons:
  `customer_complaints`, `missed_pickups`, `frequent_cancellations`,
  `expired_license`, `policy_violation`, `unpaid_balance`, `vendor_request`,
  `other`.
- Checks run in this order: `401`, `403`, `404` (no such store), `400`
  (invalid body), `409` (transition not allowed from the current status, or
  another admin changed it first). Messages are in Persian and safe to show.
- The status change and its `store_status_history` row are written in one
  transaction, and the update only applies if the store is still in the
  expected status, so concurrent decisions cannot both succeed. The admin
  comes from the token; extra body fields such as `status` are ignored.
- Every response is the full updated store. `decision` holds the latest
  rejection or suspension and is `null` otherwise.
- **One status.** Publishing an offer is refused by the database unless the
  store is `approved`, so suspending a store stops new offers at once and
  reactivating it restores them; nothing else has to be updated. Paid orders
  of a suspended store stay valid and must still be fulfilled.

Browsers on other origins (the admin panel) need `CORS_ALLOWED_ORIGINS`; in
development it defaults to `http://localhost:5173`.

## Admin dashboard

`GET /admin/dashboard` returns an admin-only platform summary (`admin` role only: `401` without a valid token, `403` for any other role).

| Query | Meaning |
|---|---|
| `activity_limit` | Maximum recent-activity items returned, 1-50 (default 10) |
| `activity_type` | Optional comma-separated filter: `store_application`, `store_decision`, `reservation` |

- Returns `totals` (`customers`, `vendors`, `registered_stores`, `active_stores`, `active_offers`, `pending_applications`, `total_reservations`, `active_reservations`, `completed_reservations`, `platform_commission`), `applications` (counts per `store_status`), `reservations` (counts per `order_status` plus `active` and `total`), and `recent_activity` (newest first).
- All queries run inside a single read-only `RepeatableRead` snapshot in PostgreSQL, with `Cache-Control: no-store`. Amounts are in Toman and timestamps are UTC.

## Error response format

Every error from every endpoint (including 404, 405 and recovered panics) has
the same shape:

```json
{
  "error": {
    "code": "NOT_FOUND",
    "message": "route not found",
    "details": null,
    "request_id": "3f2a9c..."
  }
}
```

`details` is omitted when empty; for validation errors it holds a list of
`{"field": "...", "message": "..."}`. Clients should switch on `code`, not on
`message`. 5xx responses never include internal error text.

In handlers, never write error bodies yourself. Return a typed error from
`internal/domain/exception` and attach it:

```go
if err != nil {
    _ = c.Error(err) // or the abortWithError helper in handler/helpers.go
    c.Abort()
    return
}
```

Errors that are not an `exception.AppError` become `500 INTERNAL_SERVER_ERROR`.

## Logging

All logs are single-line JSON on stdout (`log/slog`). Each request produces one
`http request` entry with `request_id`, `method`, `path`, `route`, `status`,
`latency_ms`, `client_ip`, `user_agent`, and `user_id` once auth sets it.
`/health` hits are logged at debug level to avoid noise. Keys containing
`password`, `token`, `secret`, `otp`, `authorization`, `cookie` and similar are
masked as `[REDACTED]`.

The request id comes from an incoming `X-Request-ID` header (if well formed) or
is generated, and is returned in the response header and in error bodies. To
log with it from any layer:

```go
logger.FromContext(ctx, s.log).Info("offer reserved", "offer_id", id)
```

## Seed & Demo Data

The repository includes an idempotent seeder (`cmd/seed`) for local development and staging validation. It refuses to run when `APP_ENV=production`.

What it seeds:
- **Demo accounts:** 1 `admin`, 2 `vendor_owner`, and 2 `customer` accounts (with default customer addresses).
- **Stores:** 6 stores across multiple categories (`5` `approved` + `1` `pending` for admin review), with working hours, primary images, and approval history.
- **Offers:** 22 offers across approved stores (`active`, `sold_out`, `expired`, `inactive`), varied prices/discounts, quantities, and allergens.
- **Reservations (orders):** 22 orders covering `pending_payment`, `paid`, `ready`, `completed`, `cancelled` (by customer, vendor, and admin), `expired`, and `no_show`, along with `order_items`, `order_status_history`, and `payments`.

### Running the seeder

1. Apply migrations first:
   ```bash
   make migrate-up DB_URL="postgres://app:app@localhost:5432/tgtg?sslmode=disable"
   ```
2. Configure environment variables in `.env` (never commit `.env` or real phone numbers):
   - `DATABASE_URL` (required)
   - `SEED_ADMIN_PHONE`, `SEED_VENDOR_PHONES`, `SEED_CUSTOMER_PHONES` (comma-separated; required in `staging`, optional in `development` where synthetic `+989000000001`–`+989000000005` defaults are used).
3. Run the seeder (safe to re-run repeatedly without creating duplicates):
   ```bash
   make seed
   # or: go run ./cmd/seed
   # or with Docker Compose:
   docker compose --profile seed run --rm seed
   ```

### Accessing demo accounts safely

Authentication is passwordless OTP + JWT. With fake SMS in local development and staging, set `OTP_EXPOSE_CODE=true` in `.env` so `POST /auth/otp/request` returns `debug_code`:

1. Request an OTP for a configured demo phone (`POST /auth/otp/request` with `{"phone": "<demo_phone>"}`).
2. Verify using the returned `debug_code` (`POST /auth/otp/verify` with `{"phone": "<demo_phone>", "code": "<debug_code>"}`) to obtain a role-scoped `access_token`.

## Project layout

```
cmd/api/                  entrypoint: config, logger, server, graceful shutdown
cmd/seed/                 idempotent dev/staging database seeder
internal/
  bootstrap/              env config and constants
  domain/                 models, enums, repository interfaces, typed exceptions
  application/            DTOs, service interfaces and implementations, workers
  infrastructure/         Postgres/Redis repositories, storage, realtime, ...
  presentation/           handlers, middleware, router
  injector/               Wire injector and generated dependency wiring
pkg/                      reusable helpers with no project dependencies (logger, ...)
docs/                     Swagger output
```

Dependency rule: `presentation → application → domain`, and `infrastructure`
implements interfaces declared in `domain`/`application`. Inner layers never
import outer ones.
