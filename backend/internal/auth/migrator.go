package auth

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// AutoMigrate applies all idempotent *.up.sql migration files to the database.
func AutoMigrate(ctx context.Context, pool *pgxpool.Pool) error {
	candidateDirs := []string{
		"migrations",
		"backend/migrations",
		"../migrations",
		"../../migrations",
	}

	var migDir string
	for _, dir := range candidateDirs {
		if abs, err := filepath.Abs(dir); err == nil {
			if stat, err := os.Stat(abs); err == nil && stat.IsDir() {
				migDir = abs
				break
			}
		}
	}

	if migDir == "" {
		return fmt.Errorf("no migrations directory found")
	}

	files, err := os.ReadDir(migDir)
	if err != nil {
		return fmt.Errorf("read migrations directory: %w", err)
	}

	var upFiles []string
	for _, f := range files {
		if !f.IsDir() && strings.HasSuffix(f.Name(), ".up.sql") {
			upFiles = append(upFiles, filepath.Join(migDir, f.Name()))
		}
	}

	sort.Strings(upFiles)

	for _, migFile := range upFiles {
		content, err := os.ReadFile(migFile)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", filepath.Base(migFile), err)
		}

		if _, err := pool.Exec(ctx, string(content)); err != nil {
			return fmt.Errorf("apply migration %s: %w", filepath.Base(migFile), err)
		}
		slog.Debug("applied schema migration", "file", filepath.Base(migFile))
	}

	return nil
}
