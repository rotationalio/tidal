package conn

// Provides the fallback app name for migration history when no option is provided.
const DefaultAppName = "default_app"

// Configures a [DB] created with [Open] or [Wrap].
type OpenOption func(*DB)

// Assigns migration history to name so applications can share a database.
func WithAppName(name string) OpenOption {
	return func(db *DB) {
		db.appName = name
	}
}
