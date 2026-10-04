# AGENTS.md — Qurafy Backend (Go API Service)

This file is read automatically by AI coding assistants at the start of every session working on this repo. Its contents are fixed rules — not suggestions.

---

## 1. Project Context

This is the backend API service for Qurafy — a Quran khatam-planning mobile app. This service is consumed by the Flutter mobile app (separate repo). Core responsibility: Auth, Quran content proxy/cache, and the Khatam Plan tracker (the product's core feature).

Reference documents (read these first before starting work):

- `docs/core/business-rules.md` — **single source of truth for all business rules** (`BR-CORE`, `BR-REM`, `BR-PAUSE`, `BR-ARCH`, `BR-SHARE`, `BR-GROUP`, `BR-RMD`, `BR-NOTIF`, `MR`). Read this before touching business logic; other docs only reference rule IDs
- `docs/core/prd-core.md` — core product requirements, domain model, and MVP flows (business rules moved to `business-rules.md`)
- `docs/core/prd-next-phase.md` — business requirements for the next features (reminder, pause mode, khatam archive, share cards, group khatam, Ramadan mode)
- `docs/core/subscription-feature-spec.md` — subscription plan: free vs Pro package split, pricing, red lines, subscription rules
- `docs/core/api-contract.md` — the single source of truth for API contract: endpoints, request/response shapes, error format (shared with the mobile repo)
- `docs/core/backend-requirements.md` — this repo's engineering rules: business logic contracts, Go best practices, database design, Redis usage
- `docs/core/backend-tech-stack.md` — definitive package list (router, DB driver, migration tool, etc.) — the source of truth for what to `go get`
- `docs/core/backend-roadmap.md` — project goals, phased build order (checklist per phase), Definition of Done, and the subscription (Qurafy Pro) execution detail
- `docs/core/security-register.md` — **single source of truth for security findings** (`SEC-*`): every vulnerability with severity, evidence, and fix. Read before touching auth, access control, webhooks, or secrets; reference rule IDs — never copy finding text elsewhere
- `docs/core/security-remediation-roadmap.md` — phased execution plan to close the findings in `security-register.md`
- `docs/features/khatam-group.md` — authoritative requirement spec for the Group Khatam (Khatam Bareng) feature

### Document map — where each kind of truth lives

Documents are split by **kind of information**, not by feature. Before writing or editing docs, put the change in the right home:

| Kind of information | Home | Rule |
| --- | --- | --- |
| **Binding business rules** (`BR-*`, `MR-*`) | `docs/core/business-rules.md` | Single source of truth. Write/edit rules **only** here. Everywhere else references the rule ID — never copy the rule text |
| **Business context** (problem, goals, metrics, risks, acceptance criteria) | `docs/core/prd-core.md` (MVP), `docs/core/prd-next-phase.md` (post-MVP features), `docs/core/subscription-feature-spec.md` (Free vs Pro) | These are PRDs. They describe *why/what*; they only reference rule IDs |
| **Technical contracts & execution** (schema, wire shape, roadmap, engineering rules) | `docs/core/api-contract.md`, `docs/core/backend-requirements.md`, `docs/core/backend-roadmap.md`, `docs/features/khatam-group.md` | Implementation detail lives here, not in PRDs |
| **Security findings & their remediation** (`SEC-*`) | `docs/core/security-register.md` (register), `docs/core/security-remediation-roadmap.md` (execution) | Single source of truth for vulnerabilities. Record/edit a finding **only** in the register; reference the `SEC-*` ID elsewhere — never copy finding text. Update status only after verification evidence exists |

Practical consequences:
- Changing a business rule → edit `business-rules.md` only; update its index there. Do not edit PRDs for a rule change.
- A PRD section titled "Aturan bisnis" / "Business rules" is an **index/pointer**, not the rule text. The rule text lives in `business-rules.md`.
- When adding a rule, give it an ID in `business-rules.md` §8 index; when adding a feature, add it to the relevant PRD, not to a new per-feature doc (per `prd-next-phase.md` §17.3).

Stack: Go · PostgreSQL (`pgx/v5`) · Redis (`go-redis/v9`) · external Quran API · JWT (`golang-jwt/jwt/v5`) · `chi` router · `goose` migrations. Full package list: `docs/core/backend-tech-stack.md`.

---

## 2. Architecture — Mandatory, Non-Negotiable

Clean Architecture, per-domain, mirroring the Flutter app's structure:

```
cmd/
  api/            main.go + run.go only — process lifecycle, no wiring
  migrate/        migration runner
  seed_quran/     Quran master-data seeder
internal/
  container/      composition root: builds the whole graph (see §2.1)
  adapter/        cross-domain adapters (a domain's port implemented by another domain)
  <domain>/       {entity,handler,usecase,repository}/ — one folder per domain:
                  auth, khatam, quran, settings, savedverse, analytics, recap,
                  reminder, notification, subscription
  config/         the single Config struct, loaded once from env
  firebase/       Firebase app, Auth verifier, Messaging client
  httpserver/     the chi router and its Dependencies struct
  middleware/     HTTP middleware (JWT auth, rate limit, basic auth, timezone)
pkg/              shared, domain-agnostic helpers:
                  apperror, database, redis, httpresponse, jsonutil, pagination,
                  quiethours, quran, timeutil, entitlement, push
migrations/
db/               queries/<domain>.sql + generated/ (sqlc output, committed)
```

**Hard rules:**

1. `usecase/` is framework-and-driver agnostic — no `net/http`, no HTTP router, no direct DB driver import. It only talks to `repository/` through interfaces.
2. `repository/` interfaces are defined near the usecase that consumes them; concrete Postgres/Redis implementations live in a separate sub-package so they're swappable for tests.
3. `handler/` stays thin: parse request → validate → call usecase → format response. No business logic in handlers.
4. Every business rule in `docs/core/backend-requirements.md` §2 **must** have a unit test in `usecase/*_test.go`, run against a mocked repository — not a live database.
5. One domain = one folder under `internal/`. Don't merge Khatam logic into `auth/` or vice versa, even for a "quick" shared helper — if something is genuinely shared, put it in `pkg/`.
6. SQL queries live in `db/queries/<domain>.sql` and are generated into Go code via `sqlc generate` — never hand-write raw `pgx.Query`/`Scan()` for something sqlc can handle. Generated code (`db/generated/`) is committed to the repo.
7. This service is containerized with Docker (see `docs/core/backend-tech-stack.md` §10) — a multi-stage `Dockerfile` for the production image, `docker-compose.yml` for local dev (Postgres + Redis). Don't introduce a different local-dev orchestration approach without discussion.
8. `usecase/` files must be split modularly per concern/feature (e.g. `service.go` for struct & `New()`, `plan.go`, `schedule.go`, `session.go`, `regenerate.go`, etc.) under the same package and receiver `(s *Service)` — never build a single monolith usecase file.
9. `cmd/api/` contains **only** process lifecycle: `main.go` loads config, builds the container, and owns `os.Exit`; `run.go` starts the HTTP server and background jobs, then waits for signals. Dependency wiring (repositories, usecases, adapters, handlers, jobs) belongs in `internal/container/`, never in `cmd/`.
10. Adapters that let one domain satisfy another domain's port live in `internal/adapter/` as `adapter.NewXxx(...)` constructors — not inline in `cmd/` and not inside either domain, so neither domain imports the other.

### 2.1 Composition root — `internal/container/`

`internal/container` is the one place allowed to import every domain; nothing else may. `main` depends on it, not the reverse.

- `container.New(ctx, cfg, logger)` opens infrastructure (Postgres pool, Redis, Firebase) and wires the full graph. It returns an error, and converts a constructor `panic` into that error so a wiring fault fails startup cleanly instead of dumping a stack trace.
- `container.Close()` releases the resources it opened, logging any failure (it runs on the shutdown path, so there is no caller left to act on an error).
- Wiring lives in `services.go` (repositories + usecases + adapters), `http.go` (handlers + router), `jobs.go` + `push.go` (background jobs and the shared push sender), and `infra.go` (external resources).
- The container exposes only what the process needs — the router, the jobs, and a small `ServerSettings` slice — so `cmd/` never reaches into the whole `Config`. `Config` stays unexported on the container.
- Shutdown order is one-way and enforced by `run.go`: stop the HTTP server, then cancel and wait for the jobs, and only then close the database and Redis. Never close a resource while a background job that uses it can still be running.

---

## 3. Business Rules — Follow the PRD and core/backend-requirements.md, Don't Assume

These live in `docs/core/prd-core.md` §8 and `docs/core/backend-requirements.md` §2, and **must** be enforced in code, not just documented:

1. A user may have only 1 `active` KhatamPlan at a time — enforced at BOTH the database level (partial unique index) and the service layer. Don't rely on only one.
2. Completion requests are re-validated server-side against the stored `PlanSchedule` boundary — never trust the client's claim that a range was read.
3. Schedule status has only 2 persisted values: `completed`/`missed`. Don't add a third status without discussing it first.
4. Regenerating a plan or changing its target date NEVER mutates or deletes past `PlanSchedule`/`ReadingSession` rows — only inserts/updates rows for today onward.
5. "Complete reading" is a multi-step operation and **must** run inside a single DB transaction with proper rollback on failure.
6. Mutating endpoints for completion/session-creation **must** be idempotent via a client-supplied `request_id`, deduped through Redis (see core/backend-requirements.md §2.6).

If any instruction from me appears to contradict these rules, **ask for confirmation first** before implementing.

---

## 4. Go Conventions — Mandatory

- Concrete types only: never use `any` (`interface{}`) as return types or signatures in domain/usecase functions where concrete structs can be defined.
- Structured logging only (`slog`/`zerolog`/`zap`) — never `fmt.Println` for application logs. Never log tokens or passwords.
- All I/O-bound functions (DB, Redis, external HTTP) take `context.Context` as the first parameter, propagated from the request — never `context.Background()` mid-chain.
- Errors are values, not panics, for expected failure cases (validation, not-found, conflict). `panic`/`recover` is only a last-resort safety net in middleware.
- Config loads once from environment variables into the single `Config` struct in `internal/config` — no scattered `os.Getenv` calls. `main` calls `config.Load()` and hands the struct to the container.
- No hardcoded credentials or secrets anywhere in the codebase.
- Every new schema change is a new migration file (up + down) — never edit a previously-applied migration.
- Keep Go code vertically readable: prefer one meaningful operation per line and avoid dense multi-statement lines.
- Add one blank line after a completed `if`, `for`, or `switch` block before the next logical statement. Do not add blank lines inside a control block between its condition and body.
- All API request bodies, response payloads, query params, path parameters, and validation error messages must strictly use `camelCase` (e.g. `startDate`, `targetDate`, `durationSeconds`, `requestId`, `recitationId`, `verseKey`, `arabicFontSize`, `arabicFontFamily`, `sampleAudioUrl`, `audioFiles`, `audioFile`). Any external/upstream proxy responses (such as Quran.com audio/recitations) must be mapped and formatted to `camelCase` before returning to the client.
- **API Standard Response Structure:**
  - **Non-paginated responses:** Must strictly use the shape `{"code": "200", "message": "success", "data": <T>}`. If `<T>` is a slice/array, put the slice directly into `"data"` without wrapping it inside an extra dictionary/object key (e.g. `"data": [...]`, NEVER `"data": {"items": [...]}`).
  - **Paginated responses:** Must strictly use `httpresponse.Paginated(w, status, data, meta)` with the shape `{"code": "200", "message": "success", "data": [...], "pagination": {"page": int, "limit": int, "totalItems": int, "totalPages": int, "hasNextPage": bool}}`.
- Always run `gofmt` after editing Go files; formatting must pass `make fmt`.

---

## 5. Not Allowed Without Confirmation

- Adding a new framework or major dependency outside what's listed in `docs/core/backend-tech-stack.md`.
- Changing the core folder structure (`internal/`, `pkg/`) without discussion.
- Changing the API contract (`docs/core/api-contract.md`) without updating that document first — the Flutter app is built against it.
- Building anything outside MVP scope (Hifz, Habit, Notes, Analytics, subscriptions, audio, OCR) unless explicitly requested.
- Changing any business rule in §3 above.
- Storing raw refresh tokens (must be hashed) or logging sensitive data.

---

## 6. Expected Way of Working

- For any task spanning more than one domain/endpoint, produce a short plan (files to create/change) before writing code.
- If a requirement is ambiguous or not covered by `docs/core/prd-core.md`, `docs/core/prd-next-phase.md`, or `docs/core/backend-requirements.md`, ask — don't invent an assumption.
- After creating/changing files, briefly list which files were affected.
- New business logic touching the rules in §3 ships with a test in the same PR — not as a follow-up.
