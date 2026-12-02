package migrations_test

import (
	"context"
	"embed"
	"testing"

	"github.com/stretchr/testify/require"
	"go.rtnl.ai/tidal/conn"
	"go.rtnl.ai/tidal/suite"

	. "go.rtnl.ai/tidal/migrations"
)

type PostgresTestSuite struct {
	suite.PostgresSuite
}

//go:embed testdata/postgres
var postgresFS embed.FS

func TestPostgres(t *testing.T) {
	s := &PostgresTestSuite{}
	s.Teardown = suite.TeardownDropAndMigrate
	suite.Run(t, s)
}

func (s *PostgresTestSuite) TestMigrations() {
	require := s.Require()
	migrations, err := Load(postgresFS)
	require.NoError(err)
	require.NotNil(migrations)

	err = migrations.ApplyPostgres(context.Background(), s.DB, "v1.0.0")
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

// Confirms PostgreSQL histories isolate app names even when their migration IDs overlap.
func (s *PostgresTestSuite) TestAppNamesIsolateMigrations() {
	require := s.Require()
	ctx := context.Background()
	migrations := appNameMigration(s.T())
	appDB := conn.Wrap(s.DB.SQLDB(), s.DB.DSN(), conn.WithAppName("billing"))

	require.NoError(migrations.ApplyPostgres(ctx, s.DB, "default-v1"))
	require.NoError(migrations.ApplyPostgres(ctx, appDB, "billing-v1"))

	defaultLast, err := LastApplied(ctx, s.DB)
	require.NoError(err)
	billingLast, err := LastApplied(ctx, appDB)
	require.NoError(err)

	require.Equal(1, defaultLast.ID)
	require.Equal("default-v1", defaultLast.Version)
	require.Equal(1, billingLast.ID)
	require.Equal("billing-v1", billingLast.Version)
}

// Groups PostgreSQL migration history schema-upgrade tests.
func (s *PostgresTestSuite) TestUpgradeMigrationTable() {
	s.T().Run("app name column added", func(t *testing.T) {
		assertions := require.New(t)
		ctx := context.Background()
		_, err := s.DB.Exec(`
CREATE TABLE migrations (
    id INTEGER PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    version VARCHAR(32) NOT NULL,
    applied TIMESTAMPTZ NOT NULL DEFAULT NOW()
);`)
		assertions.NoError(err)
		_, err = s.DB.Exec(`INSERT INTO migrations (id, name, version) VALUES (1, 'Legacy', 'legacy-v1');`)
		assertions.NoError(err)

		appDB := conn.Wrap(s.DB.SQLDB(), s.DB.DSN(), conn.WithAppName("billing"))
		assertions.NoError(appNameMigration(t).ApplyPostgres(ctx, appDB, "billing-v1"))

		defaultLast, err := LastApplied(ctx, s.DB)
		assertions.NoError(err)
		billingLast, err := LastApplied(ctx, appDB)
		assertions.NoError(err)
		assertions.Equal("Legacy", defaultLast.Name)
		assertions.Equal("legacy-v1", defaultLast.Version)
		assertions.Equal(1, billingLast.ID)
		assertions.Equal("billing-v1", billingLast.Version)

		var defaultApp string
		assertions.NoError(s.DB.QueryRow(`SELECT app_name FROM migrations WHERE id = $1 AND name = $2`, 1, "Legacy").Scan(&defaultApp))
		assertions.Equal(conn.DefaultAppName, defaultApp)
		assertTidalMigrationHistory(t, s.DB)
	})
}

// Confirms an upgraded history table is baselined without changing its rows.
func (s *PostgresTestSuite) TestUpgradeExistingAppNameMigrationTable() {
	require := s.Require()
	ctx := context.Background()
	_, err := s.DB.Exec(`
CREATE TABLE migrations (
    app_name TEXT NOT NULL DEFAULT 'default_app',
    id INTEGER NOT NULL,
    name VARCHAR(255) NOT NULL,
    version VARCHAR(32) NOT NULL,
    applied TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (app_name, id)
);`)
	require.NoError(err)
	_, err = s.DB.Exec(`INSERT INTO migrations (app_name, id, name, version) VALUES ('default_app', 1, 'Legacy', 'legacy-v1');`)
	require.NoError(err)

	appDB := conn.Wrap(s.DB.SQLDB(), s.DB.DSN(), conn.WithAppName("billing"))
	require.NoError(appNameMigration(s.T()).ApplyPostgres(ctx, appDB, "billing-v1"))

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

// Checks PostgreSQL migrations can be applied incrementally in ID order.
func (s *PostgresTestSuite) TestApplyOrdered() {
	require := s.Require()
	migrations, err := Load(postgresFS)
	require.NoError(err)
	require.NotNil(migrations)

	alpha := migrations[0:1]
	bravo := migrations[1:2]
	charlie := migrations[2:]

	require.Len(alpha, 1, "expected 1 migration")
	err = alpha.ApplyPostgres(context.Background(), s.DB, "v1.0.0")
	require.NoError(err)

	last, err := LastApplied(context.Background(), s.DB)
	require.NoError(err)
	require.Equal(1, last.ID)
	require.Equal("v1.0.0", last.Version)

	require.Len(bravo, 1, "expected 1 migration")
	err = bravo.ApplyPostgres(context.Background(), s.DB, "v1.1.0")
	require.NoError(err)

	last, err = LastApplied(context.Background(), s.DB)
	require.NoError(err)
	require.Equal(2, last.ID)
	require.Equal("v1.1.0", last.Version)

	require.Len(charlie, 1, "expected 1 migration")
	err = charlie.ApplyPostgres(context.Background(), s.DB, "v1.2.0")
	require.NoError(err)

	last, err = LastApplied(context.Background(), s.DB)
	require.NoError(err)
	require.Equal(3, last.ID)
	require.Equal("v1.2.0", last.Version)
}
