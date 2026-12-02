-- SQLite cannot change a primary key in place, so rebuild the table and copy its rows.
-- Each app_name has an independent migration sequence.
ALTER TABLE migrations RENAME TO migrations_legacy;

CREATE TABLE migrations (
    app_name TEXT NOT NULL DEFAULT 'default_app',
    id       INTEGER NOT NULL,
    name     TEXT NOT NULL,
    version  TEXT NOT NULL,
    applied  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (app_name, id)
);

INSERT INTO migrations (app_name, id, name, version, applied)
SELECT 'default_app', id, name, version, applied FROM migrations_legacy;

DROP TABLE migrations_legacy;
