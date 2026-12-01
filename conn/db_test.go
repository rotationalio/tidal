package conn_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"go.rtnl.ai/tidal/conn"
	"go.rtnl.ai/tidal/errors"
	"go.rtnl.ai/x/dsn"
)

// Tests that [conn.Open] returns an error when given an unsupported provider.
func TestOpenUnsupportedProvider(t *testing.T) {
	_, err := conn.Open(context.Background(), &dsn.DSN{Provider: "mysql"})
	require.Error(t, err)

	var unsupported errors.UnsupportedProvider
	require.ErrorAs(t, err, &unsupported)
	require.Equal(t, "mysql", string(unsupported))
}

// Checks that opening a connection applies default, custom, and invalid table options.
func TestOpenMigrationTable(t *testing.T) {
	tests := []struct {
		name     string
		option   conn.OpenOption
		wantName string
		wantErr  error
	}{
		{
			name:     "default",
			wantName: conn.DefaultMigrationTableName,
		},
		{
			name:     "custom",
			option:   conn.WithMigrationTable("billing_migrations"),
			wantName: "billing_migrations",
		},
		{
			name:    "invalid",
			option:  conn.WithMigrationTable("main.migrations; DROP TABLE users"),
			wantErr: conn.ErrInvalidMigrationTableName,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			uri := &dsn.DSN{Provider: dsn.SQLite3, Path: ":memory:"}
			db, err := conn.Open(context.Background(), uri, test.option)
			if test.wantErr != nil {
				require.ErrorIs(t, err, test.wantErr)
				return
			}
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })

			require.Equal(t, test.wantName, db.MigrationTableName())
		})
	}
}
