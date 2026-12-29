#!/bin/sh
set -eu

# Allow running migration subcommands directly, e.g.:
#   docker compose exec localehub migrate status
#   docker run --rm localehub localehub-migrate verify
if [ "$#" -gt 0 ]; then
  if [ "$1" = "migrate" ]; then
    shift
    exec /usr/local/bin/localehub-migrate "$@"
  fi
  exec "$@"
fi

# Run embedded SQL migrations automatically before starting the server (enabled by default).
# Set AUTO_MIGRATE=false to run migrations separately (e.g. Kubernetes initContainer / CI step).
if [ "${AUTO_MIGRATE:-true}" = "true" ]; then
  /usr/local/bin/localehub-migrate up
fi

# Hand over PID 1 directly to the Go server for clean SIGTERM/SIGINT graceful shutdown.
exec /usr/local/bin/localehub-server
