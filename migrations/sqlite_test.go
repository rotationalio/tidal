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

// Exercises migration behavior against SQLite.
type SQLiteTestSuite struct {
	suite.SQLiteSuite
}

// Starts the SQLite migration test suite.
func TestSQLite(t *testing.T) {
	s := &SQLiteTestSuite{}
	s.Teardown = suite.TeardownDropAndMigrate
	suite.Run(t, s)
}

// Applies embedded migrations and checks the final SQLite history record.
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
}

// Confirms separate SQLite history tables track overlapping IDs independently.
func (s *SQLiteTestSuite) TestCustomMigrationTables() {
	require := s.Require()
	ctx := context.Background()
	migrations, err := Load(sqliteFS)
	require.NoError(err)

	componentDB := conn.Wrap(s.DB.SQLDB(), s.DB.DSN(), conn.WithMigrationTable("main.component_migrations"))
	otherDB := conn.Wrap(s.DB.SQLDB(), s.DB.DSN(), conn.WithMigrationTable("main.other_migrations"))

	err = migrations.ApplySQLite(ctx, componentDB, "component-v1")
	require.NoError(err)
	err = migrations[:1].ApplySQLite(ctx, otherDB, "other-v1")
	require.NoError(err)

	componentLast, err := LastApplied(ctx, componentDB)
	require.NoError(err)
	require.Equal(3, componentLast.ID)
	require.Equal("component-v1", componentLast.Version)

	otherLast, err := LastApplied(ctx, otherDB)
	require.NoError(err)
	require.Equal(1, otherLast.ID)
	require.Equal("other-v1", otherLast.Version)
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
