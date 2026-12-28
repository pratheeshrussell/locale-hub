package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"locale-hub-migration/internal/migrator"
	"locale-hub-migration/migrations"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cmd := "up"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}

	if cmd == "-h" || cmd == "--help" || cmd == "help" {
		fmt.Println("Usage: localehub-migrate [up|status|verify]")
		os.Exit(0)
	}

	databaseURL := os.Getenv("DATABASE_URL")
	waitTimeout := 30 * time.Second
	if raw := os.Getenv("MIGRATE_WAIT_TIMEOUT"); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d > 0 {
			waitTimeout = d
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := migrator.WaitForDatabase(ctx, databaseURL, waitTimeout, logger)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	runner := migrator.New(pool, migrations.FS, logger)

	switch cmd {
	case "up":
		applied, err := runner.Up(ctx)
		if err != nil {
			logger.Error("migration failed", "error", err)
			os.Exit(1)
		}
		logger.Info("migrations complete", "applied_count", applied)

	case "status":
		entries, err := runner.Status(ctx)
		if err != nil {
			logger.Error("failed to read migration status", "error", err)
			os.Exit(1)
		}
		for _, e := range entries {
			state := "pending"
			appliedAt := "-"
			if e.Applied {
				state = "applied"
				if e.Drift {
					state = "DRIFT"
				}
				if e.AppliedAt != nil {
					appliedAt = e.AppliedAt.UTC().Format(time.RFC3339)
				}
			}
			fmt.Printf("%06d  %-8s  %-25s  %s\n", e.Version, state, appliedAt, e.Filename)
		}

	case "verify":
		if err := runner.Verify(ctx); err != nil {
			logger.Error("migration verification failed", "error", err)
			os.Exit(1)
		}
		logger.Info("all migrations verified")

	default:
		logger.Error("unknown command", "command", cmd, "valid_commands", "up, status, verify")
		os.Exit(2)
	}
}
