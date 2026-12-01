package conn

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// The history table used when no table-name option is provided.
const DefaultMigrationTableName = "migrations"

var (
	// Identifies an empty or unsupported migration history table name.
	ErrInvalidMigrationTableName = errors.New("invalid migration table name")
	migrationTablePartRegex      = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// Applies optional configuration when creating a [DB] with [Open] or [Wrap].
type OpenOption func(*DB)

// Selects the table used by Tidal migrations. A schema-qualified name is supported.
func WithMigrationTable(name string) OpenOption {
	return func(db *DB) {
		db.migrationTableName = name
	}
}

// Validates a table or schema-qualified name and returns its quoted SQL form.
func QuoteMigrationTableName(name string) (string, error) {
	parts := strings.Split(name, ".")
	if len(parts) > 2 {
		return "", fmt.Errorf("%w: %q", ErrInvalidMigrationTableName, name)
	}

	for i, part := range parts {
		if !migrationTablePartRegex.MatchString(part) {
			return "", fmt.Errorf("%w: %q", ErrInvalidMigrationTableName, name)
		}
		parts[i] = `"` + part + `"`
	}

	return strings.Join(parts, "."), nil
}
