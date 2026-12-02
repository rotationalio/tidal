package migrations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.rtnl.ai/tidal/conn"
)

const (
	sq3HasAppNameSQL = `
SELECT EXISTS (
    SELECT 1 FROM pragma_table_info('migrations') WHERE name = 'app_name'
);`

	sq3LastAppliedSQL     = `SELECT id FROM migrations WHERE app_name = :app_name ORDER BY id DESC LIMIT 1;`
	sq3InsertMigrationSQL = `INSERT INTO migrations (app_name, id, name, version) VALUES (:app_name, :id, :name, :version);`
)

// Applies pending migrations to SQLite and should be run when the database is first
// connected to. The history table is created or upgraded before pending migrations run.
// SQLite's write lock serializes migration runs against the same database.
func (m Migrations) ApplySQLite(ctx context.Context, db conn.Beginner, version string) (err error) {
	// Start a transaction to upgrade the history table and apply migrations.
	var tx *sql.Tx
	if tx, err = db.SQLDB().BeginTx(ctx, &sql.TxOptions{ReadOnly: false}); err != nil {
		return fmt.Errorf("could not begin transaction: %w", err)
	}
	defer tx.Rollback()

	// Apply internal migrations, including upgrading legacy history tables.
	internalMigrations, err := loadInternalMigrations(db.Provider())
	if err != nil {
		return err
	}
	if err = upgradeLegacyMigrationTable(ctx, tx, db.Provider(), internalMigrations, sq3HasAppNameSQL, version); err != nil {
		return err
	}
	if err = applySQLiteMigrations(ctx, tx, internalMigrations, tidalMigrationAppName, version); err != nil {
		return err
	}

	// Apply the app's migrations.
	if err = applySQLiteMigrations(ctx, tx, m, migrationAppName(db), version); err != nil {
		return err
	}

	// Commit the transaction.
	return tx.Commit()
}

// Applies pending migrations for one SQLite app history.
func applySQLiteMigrations(ctx context.Context, tx *sql.Tx, migrations Migrations, appName, version string) error {
	lastApplied, err := sq3LastApplied(tx, appName)
	if err != nil {
		return err
	}

	for _, migration := range migrations {
		if migration.ID <= lastApplied {
			continue
		}

		query, err := migration.SQL()
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("could not apply migration %d: %w", migration.ID, err)
		}

		params := []any{
			sql.Named("app_name", appName),
			sql.Named("id", migration.ID),
			sql.Named("name", migration.Name),
			sql.Named("version", version),
		}
		if _, err = tx.ExecContext(ctx, sq3InsertMigrationSQL, params...); err != nil {
			return fmt.Errorf("could not insert migration record for %d: %w", migration.ID, err)
		}
	}
	return nil
}

// Finds the latest recorded migration for appName, returning zero when none exist.
func sq3LastApplied(tx *sql.Tx, appName string) (lastApplied int, err error) {
	row := tx.QueryRow(sq3LastAppliedSQL, sql.Named("app_name", appName))
	if err = row.Scan(&lastApplied); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
		return 0, fmt.Errorf("could not retrieve last applied migration: %w", err)
	}
	return lastApplied, nil
}
