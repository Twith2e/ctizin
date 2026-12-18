-- +goose Up
CREATE TABLE eras (
    id        BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug      TEXT NOT NULL UNIQUE,
    name      TEXT NOT NULL,
    starts_on DATE NOT NULL,
    ends_on   DATE,                        -- NULL: current era
    regime    TEXT NOT NULL CHECK (regime IN ('civilian', 'military', 'interim')),
    system    TEXT NOT NULL CHECK (system IN ('parliamentary', 'presidential', 'military', 'interim')),
    notes     TEXT,
    CONSTRAINT era_dates_ordered CHECK (ends_on > starts_on),
    CONSTRAINT eras_do_not_overlap EXCLUDE USING gist (daterange(starts_on, ends_on) WITH &&)
);

CREATE TABLE data_revisions (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    table_name TEXT NOT NULL,
    operation  TEXT NOT NULL,
    old_row    JSONB,
    new_row    JSONB,
    reason     TEXT,                       -- set with: SET LOCAL app.reason = '...'
    changed_by TEXT NOT NULL DEFAULT current_user,
    changed_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- +goose StatementBegin
CREATE FUNCTION log_revision() RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO data_revisions (table_name, operation, old_row, new_row, reason)
    VALUES (TG_TABLE_NAME, TG_OP,
            CASE WHEN TG_OP <> 'INSERT' THEN to_jsonb(OLD) END,
            CASE WHEN TG_OP <> 'DELETE' THEN to_jsonb(NEW) END,
            NULLIF(current_setting('app.reason', true), ''));
    RETURN NULL;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION forbid_history_change() RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'revision history cannot be changed';
END $$;
-- +goose StatementEnd

CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON data_revisions
    FOR EACH STATEMENT EXECUTE FUNCTION forbid_history_change();

-- +goose StatementBegin
DO $$
DECLARE t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY['people','person_names','person_education','parties','party_names',
        'party_links','geo_units','geo_unit_names','geo_links','office_types','offices','party_memberships','terms',
        'record_gaps','elections','candidacies','court_rulings','sources','citations','eras']
    LOOP
        EXECUTE format('CREATE TRIGGER revisions AFTER INSERT OR UPDATE OR DELETE ON %I
                        FOR EACH ROW EXECUTE FUNCTION log_revision()', t);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
-- CASCADE removes the "revisions" triggers that use this function.
DROP FUNCTION log_revision() CASCADE;
DROP TABLE data_revisions;
DROP FUNCTION forbid_history_change();
DROP TABLE eras;