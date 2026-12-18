-- +goose Up
CREATE TYPE date_precision AS ENUM ('day', 'month', 'year', 'unknown');

CREATE TABLE IF NOT EXISTS people (
    id BIGSERIAL PRIMARY KEY,
    slug VARCHAR(50) UNIQUE NOT NULL,
    full_name TEXT NOT NULL,
    sort_name TEXT NOT NULL,
    gender TEXT Check (gender IN ('male', 'female', 'other')),
    birth_date DATE,
    birth_date_precision date_precision NOT NULL DEFAULT 'unknown',
    death_date DATE,
    death_date_precision date_precision,
    state_of_origin_id BIGINT,
    photo_path TEXT,
    photo_credit TEXT,
    merged_into_id BIGINT REFERENCES people(id),
    created_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT check_photo_path CHECK (
        (photo_path IS NULL AND photo_credit IS NULL) OR
        (photo_path IS NOT NULL AND photo_credit IS NOT NULL)
    ),
    CONSTRAINT birth_date_matches_precision
        CHECK ((birth_date_precision = 'unknown') = (birth_date IS NULL)),
    CONSTRAINT death_date_matches_precision
        CHECK ((death_date IS NOT NULL) = COALESCE(death_date_precision <> 'unknown', false)),
    CONSTRAINT check_person_not_merged_into_self CHECK (merged_into_id IS NULL OR merged_into_id <> id),
        CONSTRAINT birth_date_normalised CHECK (
        (birth_date_precision <> 'month' OR EXTRACT(DAY FROM birth_date) = 1) AND
        (birth_date_precision <> 'year'  OR EXTRACT(DOY FROM birth_date) = 1)
    ),
    CONSTRAINT death_date_normalised CHECK (
        (death_date_precision <> 'month' OR EXTRACT(DAY FROM death_date) = 1) AND
        (death_date_precision <> 'year'  OR EXTRACT(DOY FROM death_date) = 1)
    )
);


CREATE TABLE IF NOT EXISTS person_names(
    id BIGSERIAL PRIMARY KEY,
    slug TEXT NOT NULL UNIQUE,
    person_id BIGINT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    kind TEXT NOT NULL Check (kind IN ('alias', 'former', 'nickname', 'with_title', 'spelling')),
    normalized_name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT person_id_name_unique UNIQUE (person_id, name)
);

CREATE INDEX idx_person_names_normalized_name ON person_names(normalized_name);


CREATE TABLE IF NOT EXISTS person_education (
    id BIGSERIAL PRIMARY KEY,
    person_id BIGINT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    institution TEXT NOT NULL,
    qualification TEXT,
    field TEXT,
    start_year INT,
    end_year INT,
    created_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT check_start_end_year CHECK (start_year IS NULL OR end_year IS NULL OR start_year <= end_year)
);

-- +goose Down
DROP TABLE IF EXISTS person_education CASCADE;
DROP TABLE IF EXISTS person_names CASCADE;
DROP TABLE IF EXISTS people CASCADE;
DROP TYPE IF EXISTS date_precision;
