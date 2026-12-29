FROM golang:1.26-alpine AS builder

WORKDIR /src
COPY localeHub-service/go.mod localeHub-service/go.sum ./
RUN go mod download

COPY localeHub-service/ .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/localehub-server ./cmd/server

FROM alpine:3.21
RUN apk --no-cache add ca-certificates tzdata wget \
    && adduser -D -H -u 10001 appuser

WORKDIR /app
COPY --from=builder /out/localehub-server /usr/local/bin/localehub-server
COPY docs/openapi.yaml /app/docs/openapi.yaml

ENV OPENAPI_SPEC_PATH=/app/docs/openapi.yaml
USER appuser
EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/localehub-server"]
