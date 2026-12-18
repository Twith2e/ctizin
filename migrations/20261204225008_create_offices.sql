-- +goose Up
CREATE TABLE office_types (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug        TEXT NOT NULL UNIQUE,
    name        TEXT NOT NULL,
    level       TEXT NOT NULL CHECK (level IN ('federal', 'state', 'local')),
    description TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- A specific seat, such as the governorship of one state.
CREATE TABLE offices (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug           TEXT NOT NULL UNIQUE,
    office_type_id BIGINT NOT NULL REFERENCES office_types (id),
    geo_unit_id    BIGINT NOT NULL REFERENCES geo_units (id),
    name           TEXT NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT one_office_per_type_and_place UNIQUE (office_type_id, geo_unit_id)
);

CREATE INDEX idx_offices_geo_unit ON offices (geo_unit_id);

-- +goose Down
DROP TABLE offices;
DROP TABLE office_types;