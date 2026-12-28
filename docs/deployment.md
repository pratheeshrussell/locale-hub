# LocaleHub Deployment & Operations Guide

## 1. Quickstart (Docker Compose)

```bash
cp .env.example .env
# Edit .env and set a strong POSTGRES_PASSWORD and JWT_SECRET (>= 32 random chars):
#   openssl rand -hex 32
docker compose up -d --build
```

Startup order is enforced automatically:
1. `postgres` boots and passes `pg_isready`.
2. `localehub-migration` runs embedded SQL migrations under an advisory lock and exits `0`.
3. `localehub-service` starts on port `8080` and passes `/readyz`.
4. `localehub-ui` starts on port `8088` (configurable via `UI_PORT`), serving the SPA and proxying `/api/*`.

Open:
- **Admin UI**: `http://localhost:8088`
- **Interactive OpenAPI Docs**: `http://localhost:8088/api/docs`
- **Health Checks**: `http://localhost:8088/healthz` and `http://localhost:8088/readyz`

If `BOOTSTRAP_ADMIN_EMAIL` and `BOOTSTRAP_ADMIN_PASSWORD` were left empty in `.env`, the UI automatically directs you to `/setup` for one-time initial super-admin creation.

---

## 2. Environment Variable Reference

| Variable | Default | Description |
|---|---|---|
| `POSTGRES_USER` | `localehub` | PostgreSQL username |
| `POSTGRES_PASSWORD` | *(required)* | PostgreSQL password |
| `POSTGRES_DB` | `localehub` | PostgreSQL database name |
| `APP_PORT` | `8080` | Backend HTTP port |
| `UI_PORT` | `8088` | Exposed UI/Nginx port |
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

## 3. Standalone Migration Binary (`localeHub-migration`)

Migrations live in `localeHub-migration/migrations/` and are compiled directly into the `localehub-migrate` binary.

```bash
# Check status
docker compose run --rm localehub-migration status

# Apply pending migrations
docker compose run --rm localehub-migration up

# Verify all migrations applied with zero checksum drift
docker compose run --rm localehub-migration verify
```

For bare-metal or custom startup scripts:
```bash
DATABASE_URL="postgres://localehub:secret@localhost:5432/localehub?sslmode=disable" \
  ./localehub-migrate up && ./localehub-server
```

---

## 4. Production TLS Reverse Proxy Example (Caddy)

```caddyfile
locales.example.com {
    reverse_proxy 127.0.0.1:8088
}
```

Set `COOKIE_SECURE=true` and `ADMIN_CORS_ORIGINS=https://locales.example.com` in `.env`.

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
# 1. Stop API traffic so no writes occur during restore
docker compose stop localehub-service

# 2. Restore database cleanly
cat backups/localehub-YYYYMMDD-HHMMSS.dump | docker compose exec -T postgres pg_restore \
  -U "${POSTGRES_USER:-localehub}" \
  -d "${POSTGRES_DB:-localehub}" \
  --clean --if-exists --no-owner --no-privileges

# 3. Verify migrations & restart service
docker compose run --rm localehub-migration verify
docker compose start localehub-service
```
