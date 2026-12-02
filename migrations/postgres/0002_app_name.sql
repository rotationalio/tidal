-- Existing migration history belongs to the default application.
-- Each app_name has an independent migration sequence.
-- PostgreSQL fills existing rows with this constant default as the column is added.
ALTER TABLE migrations ADD COLUMN app_name TEXT NOT NULL DEFAULT 'default_app';
ALTER TABLE migrations DROP CONSTRAINT migrations_pkey;
ALTER TABLE migrations ADD CONSTRAINT migrations_pkey PRIMARY KEY (app_name, id);
