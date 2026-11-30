# AGENTS.md — Traceline Root Guidelines

## 1. Project Context & Source of Truth
Traceline is a multi-tenant, real-time Kanban and issue tracking platform (Go Echo backend, Vue 3 + TS frontend, PostgreSQL, Redis).
- **Single Source of Truth:** `./Project.md` (or `./project_architecture_and_development_guide.md`). Do not invent features outside the active slice.
- **Local Scopes:** Follow `./backend/AGENTS.md` and `./frontend/AGENTS.md` when working inside those directories. Local files govern domain-specific rules; this root file enforces cross-cutting invariants.

## 2. Repository Map
- `backend/` — Go Echo REST & WebSocket API. See `backend/AGENTS.md` for MVP controller/route architecture and Swagger specs.
- `frontend/` — Vue 3 SPA. See `frontend/AGENTS.md` for store normalization and toast notification guidelines.
- `migrations/` — Versioned PostgreSQL migrations (`up.sql` / `down.sql`). Never edit applied migrations.

## 3. Global Invariants (Non-Negotiable)
- **Multi-Tenancy:** Every tenant query and mutation MUST be scoped by `workspace_id`. Never trust client-supplied IDs without verifying workspace ownership.
- **No Scope Creep:** Do not add third-party dependencies, change database schemas, or introduce features not in the active slice without approval.
- **Secrets & Sensitive Variables:** Never hardcode sensitive variables, credentials, or tokens in code. Agents must tell the user exactly what environment variables are needed in the `.env` file so the user can add them. Never commit credentials, tokens, or `.env` values.
- **Clean Diffs:** Keep edits focused strictly on the requested task. Do not refactor unrelated files.
- **Cleanup Disposable Test Files:** Always delete temporary test files, scratch scripts, or throwaway harnesses created during development/verification if they will not be used again.

## 4. Verification & Output Standards
- **Scoped Verification:** Run only the relevant directory checks (`cd backend; go test ./...` or `cd frontend; npm test`). Never claim code works without running tests.
- **Reporting Format:** After code changes, concisely summarize:
  1. Files created/modified (with clickable markdown file links).
  2. Exact commands executed and pass/fail status.
  3. Assumptions, blockers, or schema/API impacts.
