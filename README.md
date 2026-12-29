# LocaleHub

**LocaleHub** is an open-source, self-hosted, framework-independent localization management and translation distribution service.

Manage nested JSON translations centrally across multiple projects and languages, edit individual keys or import/export bulk JSON in a draft state, publish immutable versioned releases, and distribute translations to any web, mobile, or backend application over standard HTTP GET endpoints — **no client SDK required**.

![LocaleHub Translation Editor](docs/screenshots/01_translations.png)

## Key Features

- **Project & Language Isolation**: Isolated projects with BCP 47 languages, default-language constraints, and per-project RBAC (`owner`, `editor`, `viewer`).
- **Structured & Raw Translation Editor**: Searchable dotted-key table, namespace tree navigation, inline multi-locale editing, missing-translation filtering, JSON leaf types (`string`, `null`, `array`, `number`, `boolean`), raw JSON mode, and optimistic concurrency conflict resolution (`409 Conflict`).
- **Transactional JSON Import & Export**: Dry-run diff preview (`added`, `modified`, `removed`), strict syntax/depth/duplicate-key validation, retain-or-remove missing key modes, and draft or release nested/flat JSON exports.
- **Immutable Releases & Rollbacks**: Atomic all-locale snapshots with monotonically increasing versions, PostgreSQL engine-level immutability triggers, release-to-release comparisons, and non-destructive rollback restores (`v11` → `v14`).
- **Standard HTTP Delivery API**:
  - `GET /api/v1/{project}/latest.json`
  - `GET /api/v1/{project}/latest/{locale}.json` *(supports `?format=flat`)*
  - `GET /api/v1/{project}/releases/{version}/{locale}.json` *(supports `?format=flat`)*
  - Full `ETag` / `Last-Modified` / `If-None-Match` (`304 Not Modified`), `Cache-Control` (`immutable` on versioned releases), configurable CORS, and per-project **Public** (default) or **API Key Protected** (`X-API-Key`) delivery.

## Screenshots

### Immutable Releases & Version History
![LocaleHub Releases](docs/screenshots/02_release.png)

### Transactional JSON Import Preview & Export
![LocaleHub JSON Import & Export](docs/screenshots/03_json_import.png)

### Delivery API Access & Project Keys
![LocaleHub API Access](docs/screenshots/04_api_access.png)

### BCP 47 Languages & Translation Completeness
![LocaleHub Languages](docs/screenshots/05_languages.png)

## Repository Layout

- `localeHub-migration/` — Standalone Go 1.26 migration binary with embedded SQL migrations.
- `localeHub-service/` — Go 1.26 + Fiber v3 + `pgx/v5` REST API backend.
- `localeHub-ui/` — Vue 3 + TypeScript + Tailwind CSS v4 administration UI.
- `examples/` — Zero-SDK consuming examples:
  - [`examples/react-localehub`](examples/react-localehub) (React + `react-i18next`)
  - [`examples/vue-localehub`](examples/vue-localehub) (Vue 3 + `vue-i18n@11`)
  - [`examples/ts-localehub`](examples/ts-localehub) (Vanilla TypeScript)
- `docs/` — [Architecture](docs/architecture.md), [Deployment & Backup](docs/deployment.md), and [OpenAPI 3.1 Spec](docs/openapi.yaml).

## Quickstart

```bash
cp .env.example .env
# Single all-in-one image (migrations + Go Fiber API + Vue SPA) + PostgreSQL
docker compose up -d --build

# Or split multi-container setup (separate migration, API, and Nginx UI containers)
# docker compose -f docker-compose.split.yml up -d --build
```

- Admin UI: `http://localhost:8088`
- OpenAPI Docs: `http://localhost:8088/api/docs`

## Running Tests

```bash
# Start local Postgres for integration tests
make dev-db

# Run all unit tests
make test

# Run full 15-scenario PostgreSQL integration suite
TEST_DATABASE_URL="postgres://localehub:localehub_dev_password@localhost:5432/localehub?sslmode=disable" \
  make test-migration test-backend
```

## License

This project is licensed under the **MIT + NO CLAUDE License (MITNC-1.0)** (`LicenseRef-MITNC-1.0`). See [LICENSE](LICENSE) for full terms.
