-- +goose Up
CREATE TABLE elections (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug           TEXT NOT NULL UNIQUE,
    office_id      BIGINT NOT NULL REFERENCES offices (id),
    held_on        DATE NOT NULL,          -- scheduled date if not yet held
    cycle          INT NOT NULL,
    kind           TEXT NOT NULL CHECK (kind IN (
                       'general', 'off_cycle', 'rerun', 'supplementary', 'by_election')),
    status         TEXT NOT NULL CHECK (status IN (
                       'scheduled', 'held', 'postponed', 'annulled', 'nullified_by_court')),
    registered     BIGINT CHECK (registered >= 0),
    accredited     BIGINT CHECK (accredited >= 0),
    valid_votes    BIGINT CHECK (valid_votes >= 0),
    rejected_votes BIGINT CHECK (rejected_votes >= 0),
    published      BOOLEAN NOT NULL DEFAULT false,
    notes          TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT election_unique UNIQUE (office_id, held_on, kind)
);

CREATE TABLE candidacies (
    id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug            TEXT NOT NULL UNIQUE,
    election_id     BIGINT NOT NULL REFERENCES elections (id),
    person_id       BIGINT NOT NULL REFERENCES people (id),
    party_id        BIGINT REFERENCES parties (id),
    running_mate_id BIGINT REFERENCES people (id),
    ballot_status   TEXT NOT NULL DEFAULT 'on_ballot' CHECK (ballot_status IN (
                        'on_ballot', 'withdrawn', 'disqualified', 'substituted')),
    votes           BIGINT CHECK (votes >= 0),      -- NULL: not recorded
    outcome         TEXT NOT NULL DEFAULT 'pending' CHECK (outcome IN (
                        'pending', 'won', 'lost', 'won_overturned', 'won_by_court', 'unknown')),
    published       BOOLEAN NOT NULL DEFAULT false,
    notes           TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT one_candidacy_per_person UNIQUE (election_id, person_id),
    CONSTRAINT running_mate_is_someone_else CHECK (running_mate_id <> person_id)
);
CREATE INDEX idx_candidacies_person ON candidacies (person_id);

-- The candidacy that produced a term. NULL: appointed or military, or an
-- elected term whose election is not researched yet.
ALTER TABLE terms ADD COLUMN candidacy_id BIGINT REFERENCES candidacies (id);
CREATE UNIQUE INDEX one_term_per_candidacy ON terms (candidacy_id) WHERE candidacy_id IS NOT NULL;

CREATE TABLE court_rulings (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug        TEXT NOT NULL UNIQUE,
    election_id BIGINT NOT NULL REFERENCES elections (id),
    court       TEXT NOT NULL,
    decided_on  DATE NOT NULL,
    summary     TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- +goose Down
DROP TABLE court_rulings;
ALTER TABLE terms DROP COLUMN candidacy_id;
DROP TABLE candidacies;
DROP TABLE elections;