package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"warkoporder/internal/auth"
	"warkoporder/internal/config"
	"warkoporder/internal/platform/database"
)

// Simple zero-dependency SQL migration + seed runner for local development.
// Usage: go run ./cmd/migrate [seed]
func main() {
	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "connect postgres failed: %v\n", err)
		os.Exit(1)
	}
	defer pool.Close()

	_, err = pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations_log (
			filename TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`)
	if err != nil {
		fmt.Fprintf(os.Stderr, "create migrations table failed: %v\n", err)
		os.Exit(1)
	}

	files, err := filepath.Glob(filepath.Join("migrations", "*.up.sql"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "glob migrations failed: %v\n", err)
		os.Exit(1)
	}
	sort.Strings(files)

	for _, f := range files {
		base := filepath.Base(f)
		var exists bool
		_ = pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations_log WHERE filename = $1)`, base).Scan(&exists)
		if exists {
			fmt.Printf("[skip] migration %s already applied\n", base)
			continue
		}
		sqlBytes, err := os.ReadFile(f)
		if err != nil {
			fmt.Fprintf(os.Stderr, "read %s failed: %v\n", base, err)
			os.Exit(1)
		}
		if _, err := pool.Exec(ctx, string(sqlBytes)); err != nil {
			fmt.Fprintf(os.Stderr, "apply %s failed: %v\n", base, err)
			os.Exit(1)
		}
		_, _ = pool.Exec(ctx, `INSERT INTO schema_migrations_log (filename) VALUES ($1)`, base)
		fmt.Printf("[ok]   applied migration %s\n", base)
	}

	runSeed := len(os.Args) > 1 && strings.EqualFold(os.Args[1], "seed")
	if runSeed {
		seedFiles, _ := filepath.Glob(filepath.Join("seeds", "*.sql"))
		sort.Strings(seedFiles)
		for _, sf := range seedFiles {
			sqlBytes, err := os.ReadFile(sf)
			if err != nil {
				fmt.Fprintf(os.Stderr, "read seed %s failed: %v\n", sf, err)
				os.Exit(1)
			}
			if _, err := pool.Exec(ctx, string(sqlBytes)); err != nil {
				fmt.Fprintf(os.Stderr, "run seed %s failed: %v\n", sf, err)
				os.Exit(1)
			}
			fmt.Printf("[ok]   executed seed %s\n", filepath.Base(sf))
		}

		authRepo := auth.NewRepository()
		if err := authRepo.SeedDefaultStaff(ctx, pool); err != nil {
			fmt.Fprintf(os.Stderr, "seed default staff failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("[ok]   default staff accounts ensured (owner/owner123, kasir/kasir123, dapur/dapur123)")
	}
}
