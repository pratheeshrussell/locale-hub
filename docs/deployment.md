# LocaleHub Deployment & Operations Guide

LocaleHub supports **two Docker deployment topologies** using the same `.env` configuration:

1. **Single All-in-One Image (`docker-compose.yml`, recommended)** — One Alpine image built from the root [Dockerfile](../Dockerfile) bundling `localehub-migrate`, `localehub-server` (Go Fiber serving both the API and the built Vue SPA), and `openapi.yaml`. Best for straightforward self-hosting (`postgres` + `localehub`).
2. **Split Multi-Container Setup (`docker-compose.split.yml`)** — Separate containers for `postgres`, one-shot `localehub-migration`, `localehub-service` (Go API), and `localehub-ui` (Nginx static SPA + reverse proxy). Best when you want independent container scaling or strict database privilege isolation between migrations and the runtime API.

---

## 1. Option A: Single All-in-One Image (Recommended)

```bash
cp .env.example .env
# Edit .env and set a strong POSTGRES_PASSWORD and JWT_SECRET (>= 32 random chars):
#   openssl rand -hex 32
docker compose up -d --build
```

### How Startup Works (`scripts/entrypoint.sh`)
1. `postgres` boots and passes `pg_isready`.
2. The `localehub` container executes `scripts/entrypoint.sh`:
   - If `AUTO_MIGRATE=true` (default), it runs `/usr/local/bin/localehub-migrate up` (protected by a PostgreSQL advisory lock so concurrent replicas never race).
   - It then replaces itself via `exec /usr/local/bin/localehub-server` so the Go server is PID 1 and handles `SIGTERM` gracefully.
3. Go Fiber serves:
   - `/api/v1/*`, `/api/admin/*`, `/api/docs`, `/api/openapi.yaml`, `/healthz`, `/readyz`
   - The built Vue SPA from `STATIC_DIR=/app/web` (`Cache-Control: public, max-age=31536000, immutable` on `/assets/*`, `no-cache` on `index.html`, and SPA fallback for client routes without intercepting `/api/*`).

### Endpoints
- **Admin UI**: `http://localhost:8088` (configurable via `UI_PORT`)
- **Interactive OpenAPI Docs**: `http://localhost:8088/api/docs`
- **Health Checks**: `http://localhost:8088/healthz` and `http://localhost:8088/readyz`

If `BOOTSTRAP_ADMIN_EMAIL` and `BOOTSTRAP_ADMIN_PASSWORD` were left empty in `.env`, the UI automatically directs you to `/setup` for one-time initial `super_admin` creation.

### Running Migration Commands in the Single Image
```bash
# Inspect applied migrations
docker compose exec localehub localehub-migrate status

# Verify checksums and schema state
docker compose exec localehub localehub-migrate verify

# Or run as a standalone one-shot step with AUTO_MIGRATE=false
docker compose run --rm localehub migrate up
```

---

## 2. Option B: Split Multi-Container Setup

Use [docker-compose.split.yml](../docker-compose.split.yml) to run each component in its own container (`localeHub-migration/Dockerfile`, `localeHub-service/Dockerfile`, `localeHub-ui/Dockerfile`):

```bash
cp .env.example .env
docker compose -f docker-compose.split.yml up -d --build
```

Startup order is enforced automatically:
1. `postgres` boots and passes `pg_isready`.
2. `localehub-migration` runs embedded SQL migrations under an advisory lock and exits `0`.
3. `localehub-service` starts on port `8080` (`STATIC_DIR` unset) and passes `/readyz`.
4. `localehub-ui` (Nginx) starts on port `8088`, serving the Vue SPA and reverse-proxying `/api/*`, `/healthz`, and `/readyz` to `localehub-service:8080`.

```bash
# Standalone migration checks in split mode
docker compose -f docker-compose.split.yml run --rm localehub-migration status
docker compose -f docker-compose.split.yml run --rm localehub-migration verify
```

---

## 2.5 Building Docker Images (`scripts/build-images.sh`)

Use [scripts/build-images.sh](../scripts/build-images.sh) (or the matching `Makefile` targets) to build images individually or all together for local use or registry publishing:

```bash
# Build all-in-one image (localehub:latest)
./scripts/build-images.sh all-in-one

# Build individual split images
./scripts/build-images.sh migration
./scripts/build-images.sh service
./scripts/build-images.sh ui

# Build all 3 split images or all 4 images together
./scripts/build-images.sh split
./scripts/build-images.sh all --tag v1.0.0 --registry ghcr.io/your-org

# Multi-arch build and push
./scripts/build-images.sh all-in-one --tag v1.0.0 --registry ghcr.io/your-org \
  --platform linux/amd64,linux/arm64 --push
```

---

## 3. Environment Variable Reference

| Variable | Default | Description |
|---|---|---|
| `POSTGRES_USER` | `localehub` | PostgreSQL username |
| `POSTGRES_PASSWORD` | *(required)* | PostgreSQL password |
| `POSTGRES_DB` | `localehub` | PostgreSQL database name |
| `POSTGRES_PORT` | `5432` | Exposed PostgreSQL port |
| `UI_PORT` | `8088` | External HTTP port (single-image `localehub` or split `localehub-ui`) |
| `APP_PORT` | `8080` | Internal/exposed backend HTTP port (`localehub-service` in split mode) |
| `AUTO_MIGRATE` | `true` | Single-image only: run `localehub-migrate up` automatically on startup |
| `MIGRATE_WAIT_TIMEOUT` | `30s` | Max time migration binary waits for PostgreSQL connectivity |
| `STATIC_DIR` | `/app/web` *(single image)* / *(empty in split)* | Directory of built Vue SPA files served by Go Fiber |
| `LOG_LEVEL` | `info` | Structured JSON log level (`debug`, `info`, `warn`, `error`) |
| `JWT_SECRET` | *(required, ≥32 chars)* | HMAC-SHA256 signing secret for access JWTs |
| `JWT_ACCESS_TTL` | `15m` | Access token lifetime |
| `REFRESH_TOKEN_TTL` | `168h` | Rotating refresh cookie lifetime |
| `COOKIE_SECURE` | `false` | Set `true` behind HTTPS/TLS in production |
| `BOOTSTRAP_ADMIN_EMAIL` | *(empty)* | Optional auto-seeded initial `super_admin` email |
| `BOOTSTRAP_ADMIN_PASSWORD` | *(empty)* | Optional auto-seeded initial `super_admin` password (≥8 chars) |
| `ADMIN_CORS_ORIGINS` | `http://localhost:8088,http://localhost:5173` | Allowed origins for `/api/admin/*` (with credentials) |
| `DELIVERY_CORS_ORIGINS` | `*` | Allowed origins for `/api/v1/*` delivery endpoints |
| `MAX_IMPORT_BYTES` | `5242880` | Max JSON import payload size in bytes (5 MB) |
| `MAX_JSON_DEPTH` | `16` | Max nested JSON object/array depth |
| `MAX_IMPORT_KEYS` | `25000` | Max flattened keys allowed per import |
| `RATE_LIMIT_AUTH_MAX` | `15` | Auth requests per minute per IP |
| `RATE_LIMIT_ADMIN_MAX` | `300` | Admin API requests per minute per IP |
| `RATE_LIMIT_DELIVERY_MAX` | `1000` | Delivery API requests per minute per IP |

---

## 4. External Reverse Proxy (TLS)

LocaleHub intentionally runs plain HTTP on port `8080` so it fits cleanly behind any existing edge reverse proxy (Nginx, Traefik, Caddy, Cloudflare Tunnel, or Kubernetes Ingress).

Example **Nginx** server block:
```nginx
server {
    listen 443 ssl http2;
    server_name locales.example.com;

    client_max_body_size 10M;

    location / {
        proxy_pass http://127.0.0.1:8088;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

Set `COOKIE_SECURE=true` and `ADMIN_CORS_ORIGINS=https://locales.example.com` in `.env` when serving over HTTPS.

---

## 5. Backup and Restore (PostgreSQL)

Because all draft state, immutable release snapshots, users, and audit logs live exclusively in PostgreSQL, backups are a single atomic dump.

### Create a Compressed Backup
```bash
mkdir -p backups
docker compose exec -T postgres pg_dump \
  -U "${POSTGRES_USER:-localehub}" \
  -d "${POSTGRES_DB:-localehub}" \
  --format=custom --no-owner --no-privileges \
  > "backups/localehub-$(date +%Y%m%d-%H%M%S).dump"
```

### Restore from Backup
```bash
# 1. Stop application writes (use `localehub-service` in split mode)
docker compose stop localehub

# 2. Restore database cleanly
cat backups/localehub-YYYYMMDD-HHMMSS.dump | docker compose exec -T postgres pg_restore \
  -U "${POSTGRES_USER:-localehub}" \
  -d "${POSTGRES_DB:-localehub}" \
  --clean --if-exists --no-owner --no-privileges

# 3. Verify migrations & restart
docker compose run --rm localehub migrate verify
docker compose start localehub
```
