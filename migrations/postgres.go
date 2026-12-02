package migrations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.rtnl.ai/tidal/conn"
)

const (
	pgHasAppNameSQL = `
SELECT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = current_schema()
      AND table_name = 'migrations'
      AND column_name = 'app_name'
);
`

	pgLastAppliedSQL        = `SELECT id FROM migrations WHERE app_name = $1 ORDER BY id DESC LIMIT 1;`
	pgInsertMigrationSQL    = `INSERT INTO migrations (app_name, id, name, version) VALUES ($1, $2, $3, $4);`
	acquireMigrationLockSQL = `SELECT pg_advisory_lock($1);`
	releaseMigrationLockSQL = `SELECT pg_advisory_unlock($1);`

	// AdvisoryLockID is the Postgres advisory lock used by [Migrations.ApplyPostgres].
	AdvisoryLockID = int64(4006367007158143198)
)

// Applies any pending migrations to PostgreSQL and should be run when the database is
// first connected to. The history table is created or upgraded as needed, and an advisory
// lock ensures only one instance applies migrations at a time.
func (m Migrations) ApplyPostgres(ctx context.Context, db conn.Beginner, version string) (err error) {
	// Acquire a single connection so that we can acquire the advisory lock.
	var c *sql.Conn
	if c, err = db.SQLDB().Conn(ctx); err != nil {
		return fmt.Errorf("could not acquire connection: %w", err)
	}
	defer c.Close()

	// Acquire the advisory lock.
	if _, err = c.ExecContext(ctx, acquireMigrationLockSQL, AdvisoryLockID); err != nil {
		return fmt.Errorf("could not acquire advisory lock: %w", err)
	}

	// Ensure the advisory lock is released.
	defer func() {
		if _, cerr := c.ExecContext(ctx, releaseMigrationLockSQL, AdvisoryLockID); cerr != nil {
			err = errors.Join(err, cerr)
		}
	}()

	// Start a transaction to upgrade the history table and apply migrations.
	var tx *sql.Tx
	if tx, err = c.BeginTx(ctx, &sql.TxOptions{ReadOnly: false}); err != nil {
		return fmt.Errorf("could not begin transaction: %w", err)
	}
	defer tx.Rollback()

	// Apply internal migrations, including upgrading legacy history tables.
	internalMigrations, err := loadInternalMigrations(db.Provider())
	if err != nil {
		return err
	}
	if err = upgradeLegacyMigrationTable(ctx, tx, db.Provider(), internalMigrations, pgHasAppNameSQL, version); err != nil {
		return err
	}
	if err = applyPostgresMigrations(ctx, tx, internalMigrations, tidalMigrationAppName, version); err != nil {
		return err
	}

	// Apply the app's migrations.
	if err = applyPostgresMigrations(ctx, tx, m, migrationAppName(db), version); err != nil {
		return err
	}

	// Commit the transaction.
	return tx.Commit()
}

// Applies pending migrations for one PostgreSQL app history.
func applyPostgresMigrations(ctx context.Context, tx *sql.Tx, migrations Migrations, appName, version string) error {
	lastApplied, err := pgLastApplied(tx, appName)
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
		if _, err = tx.ExecContext(ctx, pgInsertMigrationSQL, appName, migration.ID, migration.Name, version); err != nil {
			return fmt.Errorf("could not insert migration record for %d: %w", migration.ID, err)
		}
	}
	return nil
}

// Finds the latest recorded migration for appName, returning zero when none exist.
func pgLastApplied(tx *sql.Tx, appName string) (lastApplied int, err error) {
	if row := tx.QueryRow(pgLastAppliedSQL, appName); row != nil {
		if err = row.Scan(&lastApplied); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return 0, nil
			}
			return 0, fmt.Errorf("could not retrieve last applied migration: %w", err)
		}
	}
	return lastApplied, nil
}
