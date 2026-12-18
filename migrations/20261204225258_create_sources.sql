-- +goose Up
CREATE TABLE sources (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug         TEXT NOT NULL UNIQUE,
    title        TEXT NOT NULL,
    publisher    TEXT NOT NULL,
    kind         TEXT NOT NULL CHECK (kind IN ('primary', 'secondary', 'news', 'reference')),
    url          TEXT,
    archived_url TEXT,
    file_path    TEXT,
    published_on DATE,
    retrieved_on DATE NOT NULL,
    notes        TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT source_is_locatable CHECK (num_nonnulls(url, file_path, notes) >= 1)
);

CREATE TABLE citations (
    id                  BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    source_id           BIGINT NOT NULL REFERENCES sources (id),
    stance              TEXT NOT NULL DEFAULT 'supports' CHECK (stance IN ('supports', 'contradicts')),
    field               TEXT,   -- e.g. 'birth_date'; NULL: the whole record
    locator             TEXT,   -- page, table or paragraph
    resolution          TEXT,   -- why a contradiction no longer applies
    person_id           BIGINT REFERENCES people (id),
    party_id            BIGINT REFERENCES parties (id),
    geo_unit_id         BIGINT REFERENCES geo_units (id),
    geo_link_id         BIGINT REFERENCES geo_links (id),
    person_name_id      BIGINT REFERENCES person_names (id),
    party_name_id       BIGINT REFERENCES party_names (id),
    party_link_id       BIGINT REFERENCES party_links (id),
    party_membership_id BIGINT REFERENCES party_memberships (id),
    term_id             BIGINT REFERENCES terms (id),
    election_id         BIGINT REFERENCES elections (id),
    candidacy_id        BIGINT REFERENCES candidacies (id),
    court_ruling_id     BIGINT REFERENCES court_rulings (id),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT cites_exactly_one_record CHECK (num_nonnulls(
        person_id, party_id, geo_unit_id, geo_link_id, person_name_id, party_name_id,
        party_link_id, party_membership_id, term_id, election_id, candidacy_id,
        court_ruling_id) = 1)
);
CREATE INDEX idx_citations_term ON citations (term_id);
CREATE INDEX idx_citations_candidacy ON citations (candidacy_id);
CREATE INDEX idx_citations_person ON citations (person_id);

-- Status is calculated from the evidence. Records with no citation are absent: treat as unverified.
CREATE VIEW record_status AS
SELECT r.record_type, r.record_id,
    CASE
        WHEN bool_or(c.stance = 'contradicts' AND c.resolution IS NULL) THEN 'disputed'
        WHEN bool_or(c.stance = 'supports' AND s.kind = 'primary') THEN 'verified'
        WHEN count(DISTINCT lower(s.publisher))
             FILTER (WHERE c.stance = 'supports' AND s.kind <> 'reference') >= 2 THEN 'corroborated'
        ELSE 'unverified'
    END AS status
FROM citations c
JOIN sources s ON s.id = c.source_id
CROSS JOIN LATERAL (VALUES
    ('person', c.person_id), ('party', c.party_id), ('geo_unit', c.geo_unit_id),
    ('geo_link', c.geo_link_id), ('person_name', c.person_name_id),
    ('party_name', c.party_name_id), ('party_link', c.party_link_id),
    ('party_membership', c.party_membership_id),
    ('term', c.term_id), ('election', c.election_id), ('candidacy', c.candidacy_id),
    ('court_ruling', c.court_ruling_id)
) AS r (record_type, record_id)
WHERE r.record_id IS NOT NULL
GROUP BY r.record_type, r.record_id;

-- Publishing requires a supporting source that is not 'reference'.
-- +goose StatementBegin
CREATE FUNCTION assert_evidence(tbl TEXT, col TEXT, rid BIGINT) RETURNS VOID
LANGUAGE plpgsql AS $$
DECLARE missing BOOLEAN;
BEGIN
    EXECUTE format(
        'SELECT EXISTS (SELECT 1 FROM %I t WHERE t.id = $1 AND t.published AND NOT EXISTS (
             SELECT 1 FROM citations c JOIN sources s ON s.id = c.source_id
             WHERE c.%I = t.id AND c.stance = ''supports'' AND s.kind <> ''reference''))', tbl, col)
    INTO missing USING rid;
    IF missing THEN
        RAISE EXCEPTION '% % cannot be published without a supporting source', tbl, rid
            USING ERRCODE = 'check_violation';
    END IF;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION check_record_evidence() RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    PERFORM assert_evidence(TG_TABLE_NAME, TG_ARGV[0], NEW.id);
    RETURN NULL;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION check_citation_change() RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    PERFORM assert_evidence('party_memberships', 'party_membership_id', OLD.party_membership_id);
    PERFORM assert_evidence('terms', 'term_id', OLD.term_id);
    PERFORM assert_evidence('elections', 'election_id', OLD.election_id);
    PERFORM assert_evidence('candidacies', 'candidacy_id', OLD.candidacy_id);
    RETURN NULL;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION recheck_citations() RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    UPDATE citations SET source_id = source_id WHERE source_id = NEW.id;
    RETURN NULL;
END $$;
-- +goose StatementEnd

CREATE CONSTRAINT TRIGGER evidence_required AFTER INSERT OR UPDATE ON party_memberships
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION check_record_evidence('party_membership_id');
CREATE CONSTRAINT TRIGGER evidence_required AFTER INSERT OR UPDATE ON terms
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION check_record_evidence('term_id');
CREATE CONSTRAINT TRIGGER evidence_required AFTER INSERT OR UPDATE ON elections
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION check_record_evidence('election_id');
CREATE CONSTRAINT TRIGGER evidence_required AFTER INSERT OR UPDATE ON candidacies
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION check_record_evidence('candidacy_id');
CREATE CONSTRAINT TRIGGER evidence_kept AFTER UPDATE OR DELETE ON citations
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION check_citation_change();
CREATE TRIGGER source_kind_changed AFTER UPDATE OF kind ON sources
    FOR EACH ROW EXECUTE FUNCTION recheck_citations();

-- +goose Down
DROP TRIGGER evidence_required ON party_memberships;
DROP TRIGGER evidence_required ON terms;
DROP TRIGGER evidence_required ON elections;
DROP TRIGGER evidence_required ON candidacies;
DROP VIEW record_status;
DROP TABLE citations;
DROP TABLE sources;
DROP FUNCTION recheck_citations();
DROP FUNCTION check_citation_change();
DROP FUNCTION check_record_evidence();
DROP FUNCTION assert_evidence(TEXT, TEXT, BIGINT);