# Traceline

A multi-tenant, real-time Kanban and issue tracking platform built with **Go (Echo v4)**, **Vue 3 + TypeScript**, **PostgreSQL 16**, and **Redis 7**.

Traceline is engineered around real-world distributed state challenges: **Optimistic Concurrency Control (OCC)** on concurrent issue edits, **Fractional Indexing** for single-row drag-and-drop reordering, **Redis Pub/Sub WebSocket fan-out** with single-use upgrade tickets, and strict **`workspace_id` tenant isolation** across every database query and API route.

---

## Versions & Changelog

| Branch | Version | Summary |
| :--- | :--- | :--- |
| **`main`** *(current)* | **v2** | Full workspace/project/column/label lifecycle, issue archiving & deletion, user profile & active session management, contact support widget, and 404/legal UX polish. |
| **`v1`** | **v1** | Initial release snapshot: multi-tenant Kanban board, fractional drag-and-drop, OCC, WIP limits, cycles, telemetry, Redis Pub/Sub WebSockets, Argon2id + OAuth auth, and command palette. |

### What's New in `main` (Since `v1`)
- **User Profile, Account & Active Session Management (Migration `000009`):** Edit profile details (`full_name`, `role_title`, `timezone`), change passwords (`POST /api/v1/auth/change-password`), list and revoke individual or all other device sessions (`GET/DELETE /api/v1/auth/sessions`, tracking `user_agent` and `ip_address`), and delete accounts cleanly (`DELETE /api/v1/auth/me` with `issues.reporter_id` `ON DELETE SET NULL`).
- **Workspace, Project & Custom Column Lifecycle:** Rename or delete workspaces (`PATCH`/`DELETE /api/v1/workspaces/:slug`), leave workspaces (`DELETE /members/me`), manage project metadata & deletion via `ProjectSettingsModal`, and create, update, or delete custom Kanban columns (`POST`/`PATCH`/`DELETE /projects/:projectId/columns`) with real-time `COLUMN_DELETED` sync.
- **Workspace Labels, Rich Issue Metadata & Issue Archiving (Migration `000008`):** Full workspace label CRUD (`/labels`) with issue tagging, `due_date` and `estimate_points` support in issue creation and `IssueDetailDrawer`, plus issue archiving (`POST /issues/:issueId/archive`), restoring (`POST /issues/:issueId/restore`), archived listing (`GET /projects/:projectId/issues/archived`), and permanent owner/admin deletion (`DELETE /issues/:issueId`) with real-time `ISSUE_ARCHIVED`, `ISSUE_RESTORED`, and `ISSUE_DELETED` events.
- **Contact Support Widget & Public Support Endpoint:** Floating `ContactWidget` connected to `POST /api/v1/contact` with reason validation, honeypot spam protection, rate limiting (`5` requests / `15m`), optional JWT context enrichment, and SMTP delivery via `CONTACT_ADMIN_EMAIL`.
- **Routing, Legal & Test Polish:** Dedicated 404 `NotFoundPage`, `LegalDocumentModal` for Terms & Privacy documents, dev-only `/test/spinner` route, regenerated Swagger/OpenAPI specs, and expanded backend & frontend test suites (`18` Vitest files / `135` tests).

---

## Demo Showcase

### Real-Time Multi-Tab Sync, WIP Limits & Live Collaboration

Side-by-side browser sessions connected over WebSockets (`Live` indicator). Dragging issues updates connected clients in real time, enforces column WIP caps (`Limit: 3`) with instant rollback and error feedback, and syncs issue drawer edits and discussion comments across tabs.

![Real-Time Multi-Tab Sync, WIP Limits & Live Collaboration](gitimages/1.gif)

### Issue Creation & Fractional Drag-and-Drop Triage

Switch across projects, create scoped issues (`WEB-5`) with status, priority, assignee, and sprint cycle metadata, and triage work smoothly across columns with single-row fractional positioning.

![Issue Creation & Fractional Drag-and-Drop Triage](gitimages/4.gif)

### Cycles, Project Telemetry, Multi-Tenant Workspaces & RBAC

Manage workspace members and roles (`Owner`, `Member`, `Viewer`), track sprint completion and story points in Cycles, inspect category/priority/WIP breakdowns in Telemetry, provision isolated tenant workspaces, and configure Argon2id account security.

![Cycles, Project Telemetry, Multi-Tenant Workspaces & RBAC](gitimages/2.gif)

### Landing Page, Interactive Board Preview & Auth Flow

Explore the interactive sprint board preview and feature overview on the landing page, manage privacy & storage preferences, and sign in via email/password or GitHub and Google OAuth.

![Landing Page, Interactive Board Preview & Auth Flow](gitimages/3.gif)

---

## Architecture

```mermaid
flowchart LR
    Browser["Vue 3 + TypeScript SPA<br/>(Pinia + TanStack Query)"] -->|HTTP /api/* & WS /api/v1/ws| Nginx["Nginx Reverse Proxy<br/>(:5173 -> :80)"]
    Nginx -->|"/api/* & /docs/*"| API["Go 1.27 Echo API<br/>(:8080 REST + Swagger)"]
    Nginx -->|"/api/v1/ws Upgrade"| WSHub["WebSocket Hub<br/>(Gorilla WebSocket)"]
    API -->|"Auth / Tenant / RBAC<br/>& Service Layer"| PG[("PostgreSQL 16<br/>Multi-Tenant Store")]
    API -->|"Publish Events &<br/>Issue WS Tickets (30s TTL)"| Redis[("Redis 7<br/>Pub/Sub & Ephemeral Cache")]
    Redis -->|"ws:workspace:{id}:project:{id}<br/>GETDEL ws:ticket:{token}"| WSHub
    WSHub -.->|"Broadcast Real-Time Events"| Browser
```

---

## Key Engineering Decisions (ADRs)

1. **Shared-Schema Multi-Tenant Isolation (`workspace_id`)**
   - Every tenant-owned table (`projects`, `columns`, `cycles`, `issues`, `labels`, `issue_labels`, `comments`, `activity_logs`, `workspace_invitations`) scopes rows by `workspace_id` and enforces compound foreign keys (e.g., `(project_id, column_id)`, `(workspace_id, issue_id)`).
   - `TenantMiddleware` resolves `:slug`, verifies membership via `workspace_members` (with short-lived Redis role caching), and `RBACMiddleware` enforces route-level roles (`owner`, `admin`, `member`, `viewer`).

2. **Optimistic Concurrency Control (`409 Conflict`)**
   - `issues.version` (`INTEGER >= 1`) is checked and incremented atomically on every issue edit and column move (`WHERE id = $1 AND workspace_id = $2 AND version = $3`).
   - Stale concurrent writes return `409 Conflict` with the latest server state so the client surfaces a reload/reconcile banner instead of silently overwriting changes.

3. **Fractional Indexing & Auto-Rebalancing**
   - Card ordering uses `DOUBLE PRECISION` (`float64`) `position` values. Dropping a card computes `(prevPos + nextPos) / 2.0`, updating a single database row.
   - When adjacent gaps fall below `0.0001`, the backend rebalances column positions (`1000.0, 2000.0, ...`) inside a transaction and emits a `BOARD_REBALANCED` WebSocket event.

4. **Hybrid HTTP Writes + Redis Pub/Sub WebSocket Fan-Out**
   - All mutations execute over REST (`POST`/`PATCH`/`DELETE`) for strict validation, HTTP error codes (`409`, `422`), and `client_mutation_id` echo deduplication.
   - WebSockets are read-only event streams authenticated via single-use 30-second opaque tickets (`POST /api/v1/workspaces/:slug/projects/:projectId/ws-ticket` -> `GET /api/v1/ws?ticket=...`, consumed atomically via Redis `GETDEL`), keeping JWTs out of URLs and proxy logs.

5. **Custom Go Auth (Argon2id + Refresh Token Rotation & Reuse Detection)**
   - Passwords are hashed with Argon2id (`m=65536, t=3, p=2`) and verified in constant time.
   - Short-lived HS256 JWT access tokens (`15m`) pair with `HttpOnly`, `SameSite=Lax` `refresh_token` cookies (`Path=/api/v1/auth`, `14d`) persisted as SHA-256 hashes with `family_id` rotation and automatic family revocation on token reuse. Optional Google/GitHub OAuth2 (`oauth_state` cookie) and Maildog SMTP password reset flows are also supported.

6. **Normalized Pinia Board Store & Optimistic Rollback**
   - `boardStore` normalizes `columnsById` and `issuesById` rather than nesting issues inside columns, enabling `O(1)` WebSocket merges, computed filtered views, and snapshot rollback when an optimistic move fails.

7. **Strict WIP Limits & Single Active Cycle Enforcement**
   - Columns support configurable `wip_limit` (`0` = unlimited, configurable by workspace owners and admins); cross-column moves into columns at capacity fail with `422 WIP_LIMIT_EXCEEDED`.
   - PostgreSQL partial unique index `uq_cycles_one_active_per_project` enforces at most one `active` cycle per project.

---

## Quick Start (Docker Compose)

### 1. Configure Environment Variables

> **Local backend vs. Docker Compose:** Local backend runs read [`backend/.env`](backend/.env.example) (`DATABASE_URL` + `JWT_SECRET` — see [Local Development & Testing](#local-development--testing)). Full Docker Compose runs (`docker-compose.yml`) instead interpolate `POSTGRES_PASSWORD` and `JWT_SECRET` from a repository-root `.env` file (or your shell environment).

To run the full Docker Compose stack, create a `.env` file at the repository root with the two required variables:

```env
POSTGRES_PASSWORD=your-postgres-password
JWT_SECRET=your-random-32-byte-hex-secret
```

- `POSTGRES_PASSWORD` — Used only by `docker-compose.yml` to initialize the `postgres` container and build the `backend` container's `DATABASE_URL` (`postgres://...@postgres:5432/...`). It is **not** used in `backend/.env`.
- `JWT_SECRET` — Random signing key (e.g. `openssl rand -hex 32`)

Optional settings supported by both `docker-compose.yml` and [`backend/.env.example`](backend/.env.example):
- `SEED_DEMO_PASSWORD` (overrides the default demo password for `traceline-seed`)
- `MAILDOG_HOST`, `MAILDOG_PORT`, `MAILDOG_USERNAME`, `MAILDOG_PASSWORD`, `MAILDOG_FROM`, `CONTACT_ADMIN_EMAIL` (password reset & contact support emails)
- `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, `GITHUB_CLIENT_ID`, `GITHUB_CLIENT_SECRET`, `OAUTH_REDIRECT_BASE_URL` (OAuth 2.0 SSO)
- `CLOUDINARY_URL` or `CLOUDINARY_CLOUD_NAME`, `CLOUDINARY_API_KEY`, `CLOUDINARY_API_SECRET` (avatar uploads)

### 2. Build & Start All Services

```bash
docker compose up --build -d
```

This starts four containers (`postgres:16-alpine`, `redis:7-alpine`, Go `backend`, and Nginx `frontend`). On boot, the backend automatically runs all SQL migrations (`000001`–`000009`) via `AutoMigrate` (failing fast if any migration fails).

### 3. Seed Demo Data (Idempotent)

```bash
docker compose exec backend /app/traceline-seed
```

The seed CLI is transactional and idempotent—safe to run multiple times without duplicating records.

### 4. Access the Application

- **Web App (Nginx SPA + API/WS Proxy):** `http://localhost:5173`
- **Backend API Direct:** `http://localhost:8080`
- **Swagger / OpenAPI Docs:** `http://localhost:5173/docs/` (or `http://localhost:8080/docs/`)
- **Liveness / Readiness Probes:** `GET /healthz` (`GET /health`) and `GET /readyz`

---

## Demo Credentials

After running `traceline-seed`, log in to workspace **`Acme Corp`** (slug: `acme`) with any of the following seeded accounts:

| Role | Email | Full Name | Password |
| :--- | :--- | :--- | :--- |
| **Owner** | `owner@traceline.dev` | Ada Lovelace | `TracelineDemo!2026` *(or `SEED_DEMO_PASSWORD`)* |
| **Member** | `member@traceline.dev` | Grace Hopper | `TracelineDemo!2026` *(or `SEED_DEMO_PASSWORD`)* |
| **Viewer** | `viewer@traceline.dev` | Alan Turing | `TracelineDemo!2026` *(or `SEED_DEMO_PASSWORD`)* |

Seeded workspace highlights:
- **Projects:** `ENG` (*Engineering*) and `WEB` (*Web Platform*), each with `Backlog`, `Todo`, `In Progress` (`wip_limit = 3`), and `Done` columns.
- **Cycles:** `Sprint 1` (`completed`) and `Sprint 2` (`active`) per project.
- **Issues & Activity:** 19 issues across `ENG` (`ENG-1`..`ENG-15`, with `ENG` *In Progress* at `3/3` WIP capacity and 8 `Backlog` issues demonstrating column pagination) and `WEB` (`WEB-1`..`WEB-4`), workspace labels (`bug`, `feature`, `infra`, `ux`, `security`), comments, and audit `activity_logs`.

---

## API Overview

All API endpoints are versioned under `/api/v1` (except system probes and Swagger docs). Tenant routes enforce `AuthMiddleware`, `TenantMiddleware`, and role checks via `RBACMiddleware`.

| Group | Endpoints |
| :--- | :--- |
| **System & Docs** | `GET /health`, `GET /healthz`, `GET /readyz`, `GET /docs/*` |
| **Auth & Sessions** (`/api/v1/auth`) | `POST /register`, `POST /login`, `POST /forgot-password`, `POST /reset-password`, `POST /refresh`, `POST /logout`, `GET /providers`, `POST /oauth/:provider`, `GET /oauth/:provider`, `GET /oauth/:provider/callback`, `GET /me`, `PATCH /me`, `DELETE /me`, `POST /change-password`, `GET /sessions`, `DELETE /sessions`, `DELETE /sessions/:sessionId`, `POST /avatar`, `DELETE /avatar` |
| **Contact Support** (`/api/v1`) | `POST /contact` |
| **Workspaces & Notifications** (`/api/v1`) | `POST /workspaces`, `GET /workspaces`, `GET /notifications`, `POST /notifications/invitations/:invitationId/accept`, `POST /notifications/invitations/:invitationId/decline` |
| **Tenant Workspace, Members & Invitations** (`/api/v1/workspaces/:slug`) | `GET ""`, `PATCH ""`, `DELETE ""`, `DELETE /members/me`, `POST /members`, `PATCH /members/:userId`, `DELETE /members/:userId`, `POST /invitations`, `GET /invitations`, `DELETE /invitations/:invitationId` |
| **Projects, Columns & Labels** (`/api/v1/workspaces/:slug`) | `POST /projects`, `GET /projects`, `PATCH /projects/:projectId`, `DELETE /projects/:projectId`, `GET /projects/:projectId/board`, `POST /projects/:projectId/columns`, `PATCH /projects/:projectId/columns/:columnId`, `DELETE /projects/:projectId/columns/:columnId`, `GET /labels`, `POST /labels`, `PATCH /labels/:labelId`, `DELETE /labels/:labelId` |
| **Issues & Comments** (`/api/v1/workspaces/:slug`) | `POST /projects/:projectId/issues`, `GET /projects/:projectId/issues/archived`, `GET /issues/:issueId`, `PATCH /issues/:issueId`, `PATCH /issues/:issueId/move`, `POST /issues/:issueId/archive`, `POST /issues/:issueId/restore`, `DELETE /issues/:issueId`, `POST /issues/:issueId/comments`, `PATCH /issues/:issueId/comments/:commentId`, `DELETE /issues/:issueId/comments/:commentId` |
| **Cycles** (`/api/v1/workspaces/:slug`) | `GET /projects/:projectId/cycles`, `POST /projects/:projectId/cycles`, `GET /cycles/:cycleId`, `PATCH /cycles/:cycleId`, `DELETE /cycles/:cycleId` |
| **Telemetry & Audit** (`/api/v1/workspaces/:slug`) | `GET /activity`, `GET /projects/:projectId/telemetry` |
| **Real-Time WebSocket** | `POST /api/v1/workspaces/:slug/projects/:projectId/ws-ticket`, `GET /api/v1/ws?ticket=<token>` |

---

## Local Development & Testing

### Environment Setup (`backend/.env`)

Copy [`backend/.env.example`](backend/.env.example) to `backend/.env` and configure at least `DATABASE_URL` and `JWT_SECRET`:

```bash
cp backend/.env.example backend/.env
```

```env
DATABASE_URL=postgres://postgres:<password>@localhost:5432/traceline?sslmode=disable
REDIS_URL=redis://localhost:6379/0
JWT_SECRET=your-random-32-byte-hex-secret
```

- `backend/internal/config/config.go` loads `backend/.env` automatically when run from `backend/`. `DATABASE_URL` works with any local or managed PostgreSQL instance (or discrete `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`, `DB_SSLMODE` variables if `DATABASE_URL` is omitted). `POSTGRES_PASSWORD` is not read by the Go backend.
- For local database/cache containers instead of an external PostgreSQL/Redis instance, you can run `npm run up:infra` (`docker compose up -d postgres redis`, which requires `POSTGRES_PASSWORD` in your shell or a root `.env` file).

### Backend (Go 1.27)

```bash
cd backend
go run ./cmd/api        # starts API on :8080 and runs AutoMigrate
go run ./cmd/seed       # optional: seeds idempotent demo data
go vet ./...
go test -v ./...
go build ./...
```

*(In CI, `go test -v -race ./...` and `golangci-lint` v2 via [`backend/.golangci.yml`](backend/.golangci.yml) also run automatically.)*

### Frontend (Node 22 + Vue 3 + Vite)

```bash
npm ci
npm run dev             # starts Vite dev server on :5173 (proxies /api and /ws to :8080)
npm --workspace=frontend run type-check
npm --workspace=frontend test
npm --workspace=frontend run build
```

---

## Repository Structure

```text
.
├── .github/workflows/ci.yml      # GitHub Actions CI (Go vet/lint/test/build + Vue type-check/test/build)
├── docker-compose.yml            # PostgreSQL 16, Redis 7, Go backend, and Nginx frontend stack
├── backend/
│   ├── .golangci.yml             # golangci-lint v2 configuration
│   ├── cmd/
│   │   ├── api/main.go           # API server entrypoint
│   │   └── seed/main.go          # Idempotent demo data seed CLI (/app/traceline-seed)
│   ├── controllers/              # HTTP & WebSocket handlers + health probes
│   ├── docs/                     # Generated Swagger/OpenAPI artifacts
│   ├── internal/                 # Domain, services, repositories, auth, realtime, config, middleware
│   ├── migrations/               # Versioned PostgreSQL SQL migrations (000001–000009)
│   └── routes/                   # Echo route wiring
├── frontend/
│   ├── nginx.conf                # SPA fallback + /api/ and /api/v1/ws reverse proxy
│   └── src/                      # Vue 3 SPA (api, components, composables, layouts, pages, router, stores, terms, types, utils)
├── migrations/                   # Canonical SQL migrations (000001–000009)
└── gitimages/                    # Product demo GIFs embedded in README showcase
```
