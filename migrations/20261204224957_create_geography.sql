-- +goose Up
-- Needed for the exclusion constraint on geo_unit_names.
CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE TABLE geo_units (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug       TEXT NOT NULL UNIQUE,
    name       TEXT NOT NULL,
    kind       TEXT NOT NULL CHECK (kind IN (
                   'country', 'region', 'federal_territory', 'state', 'fct', 'zone',
                   'lga', 'area_council', 'ward', 'senatorial_district', 'federal_constituency')),
    capital    TEXT,
    valid_from DATE NOT NULL,
    valid_from_precision date_precision NOT NULL DEFAULT 'day',
    valid_to   DATE,               -- first day it no longer existed; NULL: still exists
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT geo_unit_dates_ordered CHECK (valid_to > valid_from),
    CONSTRAINT geo_unit_valid_from_known CHECK (valid_from_precision <> 'unknown'),
    CONSTRAINT geo_unit_valid_from_normalised CHECK (
        (valid_from_precision <> 'month' OR EXTRACT(DAY FROM valid_from) = 1) AND
        (valid_from_precision <> 'year'  OR EXTRACT(DOY FROM valid_from) = 1)
    )
);

-- Names of the same unit over time. A boundary change is a geo_link instead.
CREATE TABLE geo_unit_names (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    geo_unit_id BIGINT NOT NULL REFERENCES geo_units (id),
    name        TEXT NOT NULL,
    valid_from  DATE NOT NULL,
    valid_to    DATE,               -- first day it no longer had this name
    created_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT geo_unit_name_dates_ordered CHECK (valid_to > valid_from),
    CONSTRAINT one_name_at_a_time EXCLUDE USING gist (
        geo_unit_id WITH =, daterange(valid_from, valid_to) WITH &&)
);

CREATE TABLE geo_links (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug       TEXT NOT NULL UNIQUE,
    from_id    BIGINT NOT NULL REFERENCES geo_units (id),
    to_id      BIGINT NOT NULL REFERENCES geo_units (id),
    kind       TEXT NOT NULL CHECK (kind IN (
                   'part_of', 'split_into', 'renamed_to', 'merged_into', 'carved_from')),
    valid_from DATE NOT NULL,
    valid_to   DATE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT geo_link_unique UNIQUE (from_id, to_id, kind, valid_from),
    CONSTRAINT geo_link_not_self CHECK (from_id <> to_id),
    CONSTRAINT geo_link_dates_ordered CHECK (valid_to > valid_from)
);

CREATE INDEX idx_geo_links_to ON geo_links (to_id);

ALTER TABLE people
    ADD CONSTRAINT people_state_of_origin_fk
    FOREIGN KEY (state_of_origin_id) REFERENCES geo_units (id);

-- +goose Down
ALTER TABLE people DROP CONSTRAINT people_state_of_origin_fk;
DROP TABLE geo_links;
DROP TABLE geo_unit_names;
DROP TABLE geo_units;