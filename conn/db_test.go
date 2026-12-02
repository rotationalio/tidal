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

// Checks that opening a connection applies the default and configured app names.
func TestOpenAppName(t *testing.T) {
	tests := []struct {
		name        string
		option      conn.OpenOption
		wantAppName string
	}{
		{
			name:        "default",
			wantAppName: conn.DefaultAppName,
		},
		{
			name:        "custom",
			option:      conn.WithAppName("billing"),
			wantAppName: "billing",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			db, err := conn.Open(context.Background(), &dsn.DSN{Provider: dsn.SQLite3, Path: ":memory:"}, test.option)
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })

			require.Equal(t, test.wantAppName, db.AppName())
		})
	}
}

// Checks that wrapping an existing connection also applies the app-name option.
func TestWrapAppName(t *testing.T) {
	db := conn.Wrap(nil, &dsn.DSN{Provider: dsn.SQLite3}, conn.WithAppName("billing"))
	require.Equal(t, "billing", db.AppName())
}
