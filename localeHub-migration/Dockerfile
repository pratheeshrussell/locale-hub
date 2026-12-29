FROM golang:1.26-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/localehub-migrate .

FROM alpine:3.21
RUN apk --no-cache add ca-certificates tzdata \
    && adduser -D -H -u 10001 appuser

COPY --from=builder /out/localehub-migrate /usr/local/bin/localehub-migrate
USER appuser

ENTRYPOINT ["/usr/local/bin/localehub-migrate"]
CMD ["up"]
