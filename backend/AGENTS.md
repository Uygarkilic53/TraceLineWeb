# AGENTS.md — Backend Guidelines

## 1. Architecture & Boundaries
- Go 1.22+, Echo v4, PostgreSQL (`pgx/v5`), Redis 7.
- **MVP / Controller-Route Pattern:** Agents must strictly separate controllers and routes:
  - **Controllers (`handlers/`):** API design and endpoint logic only (bind/parse requests, validate DTOs, invoke services, return JSON responses). Never write raw SQL or core domain logic in controllers.
  - **Routes (`routes/` or router setup):** Explicit routing layer to route controllers (define route groups, bind HTTP methods/paths to controller actions, and attach middleware).
  - **Services & Domain (`service/`, `domain/`):** Business logic, OCC, transactions, and Redis Pub/Sub events.
  - **Repositories (`repository/`):** Database access. Every query must enforce `workspace_id` tenant scoping.

## 2. API Documentation & Swagger (Port `/docs`)
All agents adding or modifying backend endpoints **must** document them using Swagger (OpenAPI):
- **Documentation Endpoint:** The interactive Swagger UI documentation is hosted directly on the backend port at `/docs` (e.g., `http://localhost:<PORT>/docs`).
- **Mandatory Annotations:** Every controller/handler endpoint must be annotated with Swag declarative comments above the handler function:
  - `@Summary`: Concise action summary (e.g., `Register a new user`).
  - `@Description`: Detailed explanation of behavior, permissions, and workspace scoping rules.
  - `@Tags`: Grouping domain tag (e.g., `auth`, `projects`, `issues`, `workspaces`).
  - `@Accept json` and `@Produce json`.
  - `@Param`: Explicit definitions for path params, query params, headers, and request body structs.
  - `@Success`: HTTP status code, description, and return DTO (e.g., `200 {object} auth.AuthResponse`).
  - `@Failure`: Expected error codes mapped to the standard error envelope (e.g., `400 {object} domain.ErrorResponse`).
  - `@Router`: Relative route path and HTTP method (e.g., `/api/v1/auth/login [post]`).
  - `@Security`: Authentication requirements (e.g., Bearer token or session cookie) when the route is protected.
- **Spec Maintenance & Generation:**
  - Whenever a new API route or payload structure is added or modified, update the handler annotations and regenerate Swagger specs:
    ```bash
    swag init -g cmd/api/main.go -o ./docs --parseDependency --parseInternal
    ```
  - Ensure the Swagger endpoint in Echo router (`/docs` or `/docs/*`) correctly serves the updated documentation on the running server's port.
  - Never introduce new endpoints or modify existing request/response contracts without updating the Swagger docs at `/docs`.

## 3. Error Responses & UI Decoupling
- **No UI / Toast Awareness:** The backend never knows about toasts or presentation layers. Toasts are strictly frontend concerns.
- **Standard Error Envelope:** Always return errors matching the standard format:
  ```json
  {
    "error": {
      "code": "STRING_CONSTANT",
      "message": "Human readable error description",
      "request_id": "req_...",
      "details": {}
    }
  }
  ```
- Map domain errors (`domain.ErrConflict`, `domain.ErrWIPLimitExceeded`, etc.) to HTTP status codes (`409`, `422`, `400`, `404`) centrally. The frontend parses `error.message` for toast or banner display.

## 4. Multi-Tenancy Invariant
- Every tenant-owned route, query, and mutation must verify and enforce workspace ownership (`workspace_id`).
- Never trust client-supplied entity IDs without verifying that the entity belongs to the active tenant/workspace.

## 5. Verification
Run scoped Go tests:
```bash
go test ./...
```

## 6. Avatar Storage (Cloudinary)
- User avatars are stored and managed via Cloudinary using standard Go `net/http` REST calls without external SDKs.
- All user avatars MUST be uploaded to the folder `traceline/avatar` with a generated unique ID.
- Supported image formats: PNG, JPEG, WebP. Maximum file size: 5MB.
- Endpoints:
  - `POST /api/v1/auth/avatar`: Accepts multipart/form-data with key `avatar`, validates format/size, uploads to `traceline/avatar`, updates database `users.avatar_url`, and cleans up previous Cloudinary avatar if set.
  - `DELETE /api/v1/auth/avatar`: Removes avatar from Cloudinary and sets `users.avatar_url = NULL`.
- Configuration: Set `CLOUDINARY_URL` (`cloudinary://<api_key>:<api_secret>@<cloud_name>`) or individual variables `CLOUDINARY_CLOUD_NAME`, `CLOUDINARY_API_KEY`, `CLOUDINARY_API_SECRET`.
