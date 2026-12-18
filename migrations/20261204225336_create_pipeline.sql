-- +goose Up
-- One row per distinct downloaded file.
CREATE TABLE raw_files (
    content_hash TEXT PRIMARY KEY,
    file_path    TEXT NOT NULL,
    byte_size    BIGINT NOT NULL CHECK (byte_size >= 0),
    first_seen   TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- One row per attempt, including failures.
CREATE TABLE fetches (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    source_id    BIGINT NOT NULL REFERENCES sources (id),
    fetched_at   TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    http_status  INT,
    content_hash TEXT REFERENCES raw_files (content_hash),
    error        TEXT,
    CONSTRAINT fetch_has_result CHECK (content_hash IS NOT NULL OR error IS NOT NULL)
);

CREATE TABLE staged_records (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    fetch_id       BIGINT NOT NULL REFERENCES fetches (id),
    record_type    TEXT NOT NULL,
    natural_key    TEXT NOT NULL,          -- how the source identifies the thing
    payload        JSONB NOT NULL,
    payload_hash   TEXT GENERATED ALWAYS AS (md5(payload::text)) STORED,
    parser_version TEXT NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT staged_once UNIQUE (record_type, natural_key, payload_hash)
);

CREATE TABLE proposed_changes (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    staged_record_id BIGINT NOT NULL UNIQUE REFERENCES staged_records (id),
    target_table     TEXT NOT NULL,
    target_id        BIGINT,               -- NULL: would create a new record
    old_value        JSONB,
    new_value        JSONB NOT NULL,
    status           TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    reviewed_at      TIMESTAMPTZ,
    review_note      TEXT,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT review_is_timed CHECK ((status = 'pending') = (reviewed_at IS NULL))
);

-- +goose Down
DROP TABLE proposed_changes;
DROP TABLE staged_records;
DROP TABLE fetches;
DROP TABLE raw_files;