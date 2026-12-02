package migrations_test

import (
	"context"
	"embed"
	"testing"

	"go.rtnl.ai/tidal/conn"
	"go.rtnl.ai/tidal/suite"

	. "go.rtnl.ai/tidal/migrations"
)

//go:embed testdata/sqlite
var sqliteFS embed.FS

type SQLiteTestSuite struct {
	suite.SQLiteSuite
}

func TestSQLite(t *testing.T) {
	s := &SQLiteTestSuite{}
	s.Teardown = suite.TeardownDropAndMigrate
	suite.Run(t, s)
}

func (s *SQLiteTestSuite) TestMigrations() {
	require := s.Require()
	migrations, err := Load(sqliteFS)
	require.NoError(err)
	require.NotNil(migrations)

	err = migrations.ApplySQLite(context.Background(), s.DB, "v1.0.0")
	require.NoError(err)

	last, err := LastApplied(context.Background(), s.DB)
	require.NoError(err)
	require.NotNil(last)
	require.Equal(3, last.ID)
	require.Equal("Post Meta", last.Name)
	require.Equal("v1.0.0", last.Version)
	require.NotNil(last.Applied)
	assertTidalMigrationHistory(s.T(), s.DB)
}

// Confirms SQLite histories isolate app names even when their migration IDs overlap.
func (s *SQLiteTestSuite) TestAppNamesIsolateMigrations() {
	require := s.Require()
	ctx := context.Background()
	migrations := appNameMigration(s.T())
	appDB := conn.Wrap(s.DB.SQLDB(), s.DB.DSN(), conn.WithAppName("billing"))

	require.NoError(migrations.ApplySQLite(ctx, s.DB, "default-v1"))
	require.NoError(migrations.ApplySQLite(ctx, appDB, "billing-v1"))

	defaultLast, err := LastApplied(ctx, s.DB)
	require.NoError(err)
	billingLast, err := LastApplied(ctx, appDB)
	require.NoError(err)

	require.Equal(1, defaultLast.ID)
	require.Equal("default-v1", defaultLast.Version)
	require.Equal(1, billingLast.ID)
	require.Equal("billing-v1", billingLast.Version)
}

// Upgrades legacy SQLite history rows into the default app and permits overlapping IDs.
func (s *SQLiteTestSuite) TestUpgradeLegacyMigrationTable() {
	require := s.Require()
	ctx := context.Background()
	_, err := s.DB.Exec(`
CREATE TABLE migrations (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    version TEXT NOT NULL,
    applied DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);`)
	require.NoError(err)
	_, err = s.DB.Exec(`INSERT INTO migrations (id, name, version, applied) VALUES (?, ?, ?, ?);`, 1, "Legacy", "legacy-v1", "2026-01-01 00:00:00")
	require.NoError(err)

	appDB := conn.Wrap(s.DB.SQLDB(), s.DB.DSN(), conn.WithAppName("billing"))
	require.NoError(appNameMigration(s.T()).ApplySQLite(ctx, appDB, "billing-v1"))

	defaultLast, err := LastApplied(ctx, s.DB)
	require.NoError(err)
	billingLast, err := LastApplied(ctx, appDB)
	require.NoError(err)
	require.Equal("Legacy", defaultLast.Name)
	require.Equal("legacy-v1", defaultLast.Version)
	require.Equal(1, billingLast.ID)
	require.Equal("billing-v1", billingLast.Version)

	var defaultApp string
	require.NoError(s.DB.QueryRow(`SELECT app_name FROM migrations WHERE id = ? AND name = ?`, 1, "Legacy").Scan(&defaultApp))
	require.Equal(conn.DefaultAppName, defaultApp)
	assertTidalMigrationHistory(s.T(), s.DB)
}

// Confirms an upgraded history table is baselined without changing its rows.
func (s *SQLiteTestSuite) TestUpgradeExistingAppNameMigrationTable() {
	require := s.Require()
	ctx := context.Background()
	_, err := s.DB.Exec(`
CREATE TABLE migrations (
    app_name TEXT NOT NULL DEFAULT 'default_app',
    id INTEGER NOT NULL,
    name TEXT NOT NULL,
    version TEXT NOT NULL,
    applied DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (app_name, id)
);`)
	require.NoError(err)
	_, err = s.DB.Exec(`INSERT INTO migrations (app_name, id, name, version) VALUES (?, ?, ?, ?);`, "default_app", 1, "Legacy", "legacy-v1")
	require.NoError(err)

	appDB := conn.Wrap(s.DB.SQLDB(), s.DB.DSN(), conn.WithAppName("billing"))
	require.NoError(appNameMigration(s.T()).ApplySQLite(ctx, appDB, "billing-v1"))

	defaultLast, err := LastApplied(ctx, s.DB)
	require.NoError(err)
	billingLast, err := LastApplied(ctx, appDB)
	require.NoError(err)
	require.Equal("Legacy", defaultLast.Name)
	require.Equal("legacy-v1", defaultLast.Version)
	require.Equal(1, billingLast.ID)
	require.Equal("billing-v1", billingLast.Version)
	assertTidalMigrationHistory(s.T(), s.DB)
}

// Checks SQLite migrations can be applied incrementally in ID order.
func (s *SQLiteTestSuite) TestApplyOrdered() {
	require := s.Require()
	migrations, err := Load(sqliteFS)
	require.NoError(err)
	require.NotNil(migrations)

	alpha := migrations[0:1]
	bravo := migrations[1:2]
	charlie := migrations[2:]

	require.Len(alpha, 1, "expected 1 migration")
	err = alpha.ApplySQLite(context.Background(), s.DB, "v1.0.0")
	require.NoError(err)

	last, err := LastApplied(context.Background(), s.DB)
	require.NoError(err)
	require.Equal(1, last.ID)
	require.Equal("v1.0.0", last.Version)

	require.Len(bravo, 1, "expected 1 migration")
	err = bravo.ApplySQLite(context.Background(), s.DB, "v1.1.0")
	require.NoError(err)

	last, err = LastApplied(context.Background(), s.DB)
	require.NoError(err)
	require.Equal(2, last.ID)
	require.Equal("v1.1.0", last.Version)

	require.Len(charlie, 1, "expected 1 migration")
	err = charlie.ApplySQLite(context.Background(), s.DB, "v1.2.0")
	require.NoError(err)

	last, err = LastApplied(context.Background(), s.DB)
	require.NoError(err)
	require.Equal(3, last.ID)
	require.Equal("v1.2.0", last.Version)
}
