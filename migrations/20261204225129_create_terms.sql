-- +goose Up
CREATE EXTENSION IF NOT EXISTS btree_gist;

-- True when a date is consistent with how precisely it is known.
-- +goose StatementBegin
CREATE FUNCTION date_fits(d DATE, p date_precision) RETURNS BOOLEAN
LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE
        WHEN p IS NULL OR p = 'unknown' THEN d IS NULL
        WHEN d IS NULL      THEN false
        WHEN p = 'month'    THEN EXTRACT(DAY FROM d) = 1
        WHEN p = 'year'     THEN EXTRACT(DOY FROM d) = 1
        ELSE true
    END
$$;
-- +goose StatementEnd

CREATE TABLE party_memberships (
    id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug            TEXT NOT NULL UNIQUE,
    person_id       BIGINT NOT NULL REFERENCES people (id),
    party_id        BIGINT REFERENCES parties (id),  -- NULL: belonged to no party
    start_date      DATE,
    start_precision date_precision NOT NULL DEFAULT 'unknown',
    end_date        DATE,
    end_precision   date_precision,                  -- NULL: still a member
    published       BOOLEAN NOT NULL DEFAULT false,
    notes           TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT membership_start_fits CHECK (date_fits(start_date, start_precision)),
    CONSTRAINT membership_end_fits CHECK (date_fits(end_date, end_precision)),
    CONSTRAINT membership_dates_ordered CHECK (end_date >= start_date)
);
CREATE INDEX idx_memberships_person ON party_memberships (person_id);

-- A term is one mandate: one election and one oath. A re-election starts a new
-- term. candidacy_id is added by the elections migration.
-- A term covers [start, end): the end date is the day the person left.
CREATE TABLE terms (
    id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug            TEXT NOT NULL UNIQUE,
    person_id       BIGINT NOT NULL REFERENCES people (id),
    office_id       BIGINT NOT NULL REFERENCES offices (id),
    party_id        BIGINT REFERENCES parties (id),  -- party on taking office
    title           TEXT NOT NULL,                   -- as held then: Governor, Military Governor, Administrator
    capacity        TEXT NOT NULL DEFAULT 'substantive'
                    CHECK (capacity IN ('substantive', 'acting')),
    start_date      DATE,
    start_precision date_precision NOT NULL DEFAULT 'unknown',
    end_date        DATE,
    end_precision   date_precision,                  -- NULL: still serving
    how_selected    TEXT NOT NULL CHECK (how_selected IN (
                        'elected', 'court_declaration', 'constitutional_succession',
                        'chosen_by_parliament', 'appointed', 'military_appointment',
                        'military_seizure', 'unknown')),
    how_ended       TEXT CHECK (how_ended IN (
                        'term_completed', 'died', 'resigned', 'impeached', 'removed_by_court',
                        'military_coup', 'acting_period_ended', 'other', 'unknown')),
    overlap_note    TEXT,                            -- only for a real, explained overlap
    published       BOOLEAN NOT NULL DEFAULT false,
    notes           TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT term_start_fits CHECK (date_fits(start_date, start_precision)),
    CONSTRAINT term_end_fits CHECK (date_fits(end_date, end_precision)),
    CONSTRAINT term_dates_ordered CHECK (end_date >= start_date),
    CONSTRAINT serving_term_has_no_end_reason CHECK (end_precision IS NOT NULL OR how_ended IS NULL),
    CONSTRAINT one_holder_at_a_time EXCLUDE USING gist (
        office_id WITH =, daterange(start_date, end_date) WITH &&
    ) WHERE (capacity = 'substantive' AND start_precision = 'day'
             AND (end_precision IS NULL OR end_precision = 'day') AND overlap_note IS NULL)
);
CREATE INDEX idx_terms_person ON terms (person_id);
CREATE INDEX idx_terms_office ON terms (office_id, start_date);

-- A period we know we cannot fill yet.
CREATE TABLE record_gaps (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    office_id  BIGINT NOT NULL REFERENCES offices (id),
    from_date  DATE NOT NULL,
    to_date    DATE NOT NULL,
    note       TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT gap_dates_ordered CHECK (to_date > from_date)
);

-- +goose Down
DROP TABLE record_gaps;
DROP TABLE terms;
DROP TABLE party_memberships;
DROP FUNCTION date_fits(DATE, date_precision);