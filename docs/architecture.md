# LocaleHub Architecture

## Overview

LocaleHub separates **authoring (drafts)** from **distribution (immutable published releases)** across four focused components without unnecessary infrastructure (no Redis, no object storage):

1. **`localeHub-migration`** (Go 1.26 + `pgx/v5`): Standalone migration binary embedding numbered SQL files via `//go:embed`. Runs as a one-shot init service in Docker Compose under a PostgreSQL advisory lock (`pg_advisory_lock`) with SHA-256 checksum verification in `schema_migrations`.
2. **`localeHub-service`** (Go 1.26 + Fiber v3 + `pgx/v5`): Stateless REST API serving:
   - **Delivery API (`/api/v1/*`)**: Fast, cache-friendly JSON reads directly from immutable published snapshots.
   - **Administration API (`/api/admin/*`)**: JWT + RBAC management for projects, languages, keys, transactional imports/exports, immutable releases, delivery API keys, and audit logs.
3. **`localeHub-ui`** (Vue 3 + TypeScript + Tailwind CSS v4 + Pinia): Modern developer-tool SPA served by Nginx, which also proxies `/api/*` to the backend.
4. **PostgreSQL 16**: Single source of truth for normalized drafts, immutable release snapshots, RBAC, API key hashes, and audit logs.

---

## Database Schema Decisions

### 1. Why `TEXT` for Published Snapshots vs. `JSONB` for Draft Values

- **Draft values (`translations.value` = `JSONB`)**:
  - Constrained via `CHECK (jsonb_typeof(value) IN ('string', 'number', 'boolean', 'array', 'null'))` so objects are always normalized into dotted `translation_keys`.
  - Cleanly distinguishes a **missing translation** (absence of a row) from an **explicit JSON `null`** (row with `'null'::jsonb`), preserving round-trip fidelity for client-side merging.
- **Published snapshots (`release_translations.json_content` = `TEXT`)**:
  - Serialized deterministically in Go with alphabetically sorted keys and HTML escaping disabled (`SetEscapeHTML(false)`).
  - Exact UTF-8 bytes are hashed with SHA-256 (`content_hash`) and streamed directly to HTTP delivery responses with **zero re-serialization cost** and **guaranteed ETag stability** across PostgreSQL upgrades (unlike `JSONB`, which reorders keys by length and reformats whitespace).

### 2. Engine-Level Release Immutability

Both `releases` and `release_translations` carry a `BEFORE UPDATE` trigger (`prevent_release_mutation`) that raises PostgreSQL `restrict_violation` (`23001`), preventing modification of published releases even at the SQL layer. Rollbacks create a **new** monotonically increasing version (`v(latest+1)`) referencing `restored_from_version`.

### 3. Project Isolation & Optimistic Concurrency

- `translations` uses **composite foreign keys** referencing both `translation_keys(id, project_id)` and `project_locales(project_id, code)`, making cross-project data corruption impossible at the schema level.
- `translation_keys` and `translations` carry an integer `version` column. Single-cell edits and bulk edits require `expectedVersion`; concurrent stale writes fail with `409 Conflict` returning the latest server state so the UI can present a side-by-side resolution dialog.
- Publishing acquires `SELECT ... FROM projects WHERE id = $1 FOR UPDATE`, serializing concurrent releases and guaranteeing contiguous version numbers and atomic all-or-nothing commits.

---

## Caching & Delivery Contract

| Endpoint | Cache-Control (Public Project) | Cache-Control (API Key Project) | Conditional Requests |
|---|---|---|---|
| `/api/v1/{project}/latest.json` | `public, max-age=60, stale-while-revalidate=30` | `private, max-age=60` | `ETag`, `Last-Modified`, `If-None-Match` → `304` |
| `/api/v1/{project}/latest/{locale}.json` | `public, max-age=60, stale-while-revalidate=30` | `private, max-age=60` | `ETag`, `Last-Modified`, `If-None-Match` → `304` |
| `/api/v1/{project}/releases/{v}/{locale}.json` | `public, max-age=31536000, immutable` | `private, max-age=31536000, immutable` | `ETag`, `Last-Modified`, `If-None-Match` → `304` |

Delivery queries read exclusively from `releases` and `release_translations`; unpublished drafts are never touched on the delivery code path.

---

## Security Model

- **Passwords**: Argon2id (`m=19 MiB, t=2, p=1`, concurrency-capped) with constant-time comparison.
- **Sessions**: Short-lived HS256 JWT access tokens (`15m`) + rotating CSPRNG refresh tokens stored SHA-256 hashed in `refresh_tokens` and delivered via `HttpOnly; SameSite=Lax` cookies, with token reuse detection (reusing a revoked token revokes all sessions for that user).
- **RBAC**: Global `super_admin` / `user` roles plus per-project `owner` / `editor` / `viewer` memberships.
- **Delivery API Keys**: Optional per-project protection (`is_public_delivery = false`). Keys use `lh_live_<prefix>_<secret>`, are stored exclusively as SHA-256 hashes, are strictly read-only, and return `403 Forbidden` if used against a different project.
- **JSON Hardening**: Custom streaming `json.Decoder` walker enforces max file size, max nesting depth (default `16`), max key count, valid UTF-8, duplicate object key rejection, and ancestor/descendant path conflict rejection.
- **Audit Logging**: Every administrative mutation and publication writes an immutable row to `audit_logs`.
