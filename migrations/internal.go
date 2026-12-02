package migrations

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"

	"go.rtnl.ai/tidal/bind"
	"go.rtnl.ai/x/dsn"
)

//go:embed postgres/*.sql sqlite/*.sql
var internalMigrationFiles embed.FS

const (
	tidalMigrationAppName = "go.rtnl.ai/tidal/migrations"

	internalInsertMigrationSQL = `
INSERT INTO migrations (app_name, id, name, version)
VALUES (:app_name, :id, :name, :version)
ON CONFLICT (app_name, id) DO NOTHING;
`
)

// Loads Tidal's provider-specific migrations using the public migration loader.
func loadInternalMigrations(provider string) (Migrations, error) {
	directory := provider
	if provider == dsn.SQLite3 {
		directory = "sqlite"
	}

	files, err := fs.Sub(internalMigrationFiles, directory)
	if err != nil {
		return nil, fmt.Errorf("could not open %s internal migrations: %w", directory, err)
	}

	migrations, err := Load(files)
	if err != nil {
		return nil, fmt.Errorf("could not load %s internal migrations: %w", directory, err)
	}
	if len(migrations) < 2 ||
		migrations[0].ID != 1 || migrations[0].Name != "Legacy Table" ||
		migrations[1].ID != 2 || migrations[1].Name != "App Name" {
		return nil, fmt.Errorf("%s internal migrations must begin with version 1 'Legacy Table' and version 2 'App Name'", directory)
	}

	return migrations, nil
}

// Creates or upgrades the history table before the regular migration loop runs.
func upgradeLegacyMigrationTable(ctx context.Context, tx *sql.Tx, provider string, migrations Migrations, hasAppNameSQL, version string) error {
	// Apply the legacy table migration first; its history cannot be recorded yet.
	legacySQL, err := migrations[0].SQL()
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, legacySQL); err != nil {
		return fmt.Errorf("could not create migrations table: %w", err)
	}

	// Add app_name before recording the bootstrap migrations.
	var hasAppName bool
	if err = tx.QueryRowContext(ctx, hasAppNameSQL).Scan(&hasAppName); err != nil {
		return fmt.Errorf("could not inspect migrations table schema: %w", err)
	}
	if !hasAppName {
		appNameSQL, err := migrations[1].SQL()
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, appNameSQL); err != nil {
			return fmt.Errorf("could not add app_name to migrations table: %w", err)
		}
	}

	for _, migration := range migrations[:2] {
		if err = recordInternalMigration(ctx, tx, provider, migration, version); err != nil {
			return err
		}
	}
	return nil
}

// Stores a Tidal migration without duplicating an existing history row.
func recordInternalMigration(ctx context.Context, tx *sql.Tx, provider string, migration *Migration, version string) error {
	bound, err := bind.Rewrite(
		internalInsertMigrationSQL,
		[]sql.NamedArg{
			sql.Named("app_name", tidalMigrationAppName),
			sql.Named("id", migration.ID),
			sql.Named("name", migration.Name),
			sql.Named("version", version),
		},
		bind.PlaceholderFor(provider),
	)
	if err != nil {
		return fmt.Errorf("could not bind internal migration record: %w", err)
	}
	if _, err = tx.ExecContext(ctx, bound.SQL(), bound.Args()...); err != nil {
		return fmt.Errorf("could not record internal migration %d: %w", migration.ID, err)
	}
	return nil
}
