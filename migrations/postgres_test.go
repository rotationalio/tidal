package migrations_test

import (
	"context"
	"embed"
	"testing"

	"go.rtnl.ai/tidal/conn"
	"go.rtnl.ai/tidal/suite"

	. "go.rtnl.ai/tidal/migrations"
)

// Exercises migration behavior against PostgreSQL.
type PostgresTestSuite struct {
	suite.PostgresSuite
}

//go:embed testdata/postgres
var postgresFS embed.FS

// Starts the PostgreSQL migration test suite.
func TestPostgres(t *testing.T) {
	s := &PostgresTestSuite{}
	s.Teardown = suite.TeardownDropAndMigrate
	suite.Run(t, s)
}

// Applies embedded migrations and checks the final PostgreSQL history record.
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
}

// Confirms separate PostgreSQL history tables track overlapping IDs independently.
func (s *PostgresTestSuite) TestCustomMigrationTables() {
	require := s.Require()
	ctx := context.Background()
	migrations, err := Load(postgresFS)
	require.NoError(err)

	componentDB := conn.Wrap(s.DB.SQLDB(), s.DB.DSN(), conn.WithMigrationTable("public.component_migrations"))
	otherDB := conn.Wrap(s.DB.SQLDB(), s.DB.DSN(), conn.WithMigrationTable("public.other_migrations"))

	err = migrations.ApplyPostgres(ctx, componentDB, "component-v1")
	require.NoError(err)
	err = migrations[:1].ApplyPostgres(ctx, otherDB, "other-v1")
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
