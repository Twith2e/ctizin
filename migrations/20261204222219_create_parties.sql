-- +goose Up
CREATE TABLE parties (
    id                  BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug                TEXT NOT NULL UNIQUE,
    name                TEXT NOT NULL,
    acronym             TEXT NOT NULL,
    founded_date        DATE,
    founded_precision   date_precision NOT NULL DEFAULT 'unknown',
    dissolved_date      DATE,
    dissolved_precision date_precision,          -- NULL: not dissolved
    logo_path           TEXT,
    logo_credit         TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT founded_date_matches_precision CHECK (
        (founded_date IS NOT NULL) = (founded_precision <> 'unknown')
    ),
    CONSTRAINT founded_date_normalised CHECK (
        (founded_precision <> 'month' OR EXTRACT(DAY FROM founded_date) = 1) AND
        (founded_precision <> 'year'  OR EXTRACT(DOY FROM founded_date) = 1)
    ),
    CONSTRAINT dissolved_date_matches_precision CHECK (
        (dissolved_date IS NOT NULL) = COALESCE(dissolved_precision <> 'unknown', false)
    ),
    CONSTRAINT dissolved_date_normalised CHECK (
        (dissolved_precision <> 'month' OR EXTRACT(DAY FROM dissolved_date) = 1) AND
        (dissolved_precision <> 'year'  OR EXTRACT(DOY FROM dissolved_date) = 1)
    ),
    CONSTRAINT dissolved_after_founded CHECK (dissolved_date >= founded_date),
    CONSTRAINT logo_needs_credit CHECK ((logo_path IS NULL) = (logo_credit IS NULL))
);

CREATE INDEX idx_parties_acronym ON parties (acronym);

-- Earlier names of the same legal party.
CREATE TABLE party_names (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug       TEXT NOT NULL UNIQUE,
    party_id   BIGINT NOT NULL REFERENCES parties (id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    acronym    TEXT,
    start_year INT,
    end_year   INT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT party_name_unique UNIQUE (party_id, name),
    CONSTRAINT party_name_years_ordered CHECK (end_year >= start_year)
);

-- How one party relates to another.
CREATE TABLE party_links (
    id                 BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug               TEXT NOT NULL UNIQUE,
    from_party_id      BIGINT NOT NULL REFERENCES parties (id),
    to_party_id        BIGINT NOT NULL REFERENCES parties (id),
    kind               TEXT NOT NULL CHECK (kind IN ('merged_into', 'succeeded_by', 'split_into')),
    happened_date      DATE,
    happened_precision date_precision NOT NULL DEFAULT 'unknown',
    created_at         TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT party_link_unique UNIQUE (from_party_id, to_party_id, kind),
    CONSTRAINT party_link_not_self CHECK (from_party_id <> to_party_id),
    CONSTRAINT happened_date_matches_precision CHECK (
        (happened_date IS NOT NULL) = (happened_precision <> 'unknown')
    ),
    CONSTRAINT happened_date_normalised CHECK (
        (happened_precision <> 'month' OR EXTRACT(DAY FROM happened_date) = 1) AND
        (happened_precision <> 'year'  OR EXTRACT(DOY FROM happened_date) = 1)
    )
);

CREATE INDEX idx_party_links_to ON party_links (to_party_id);

-- +goose Down
DROP TABLE party_links;
DROP TABLE party_names;
DROP TABLE parties;