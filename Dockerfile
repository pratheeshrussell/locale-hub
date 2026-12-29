# ==============================================================================
# LocaleHub All-in-One Image
# Bundles: localehub-migrate + localehub-server (Go Fiber) + built Vue SPA + OpenAPI
# ==============================================================================

# Stage 1: Build standalone migration binary (with embedded SQL files)
FROM golang:1.26-alpine AS migration-builder
WORKDIR /src
COPY localeHub-migration/go.mod localeHub-migration/go.sum ./
RUN go mod download
COPY localeHub-migration/ .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/localehub-migrate .

# Stage 2: Build Go Fiber backend server
FROM golang:1.26-alpine AS service-builder
WORKDIR /src
COPY localeHub-service/go.mod localeHub-service/go.sum ./
RUN go mod download
COPY localeHub-service/ .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/localehub-server ./cmd/server

# Stage 3: Build Vue 3 + Tailwind CSS v4 frontend bundle
FROM node:22-alpine AS ui-builder
WORKDIR /ui
COPY localeHub-ui/package.json localeHub-ui/package-lock.json* ./
RUN npm install
COPY localeHub-ui/ .
RUN npm run build-only

# Stage 4: Minimal single-process runtime image
FROM alpine:3.21
RUN apk --no-cache add ca-certificates tzdata wget \
    && adduser -D -H -u 10001 appuser

WORKDIR /app
COPY --from=migration-builder /out/localehub-migrate /usr/local/bin/localehub-migrate
COPY --from=service-builder /out/localehub-server /usr/local/bin/localehub-server
COPY --from=ui-builder /ui/dist /app/web
COPY docs/openapi.yaml /app/docs/openapi.yaml
COPY scripts/entrypoint.sh /usr/local/bin/entrypoint.sh
RUN chmod +x /usr/local/bin/entrypoint.sh

ENV APP_PORT=8080 \
    AUTO_MIGRATE=true \
    STATIC_DIR=/app/web \
    OPENAPI_SPEC_PATH=/app/docs/openapi.yaml

USER appuser
EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
