-- +goose Up
-- photo_path is the image URL (we link to it, we do not host it). A photo is only
-- ever shown with its author, its licence and the page that proves the licence.
ALTER TABLE people
    ADD COLUMN photo_license TEXT,
    ADD COLUMN photo_source_url TEXT,
    ADD COLUMN photo_retrieved_on DATE;

ALTER TABLE people DROP CONSTRAINT check_photo_path;
ALTER TABLE people ADD CONSTRAINT check_photo_complete CHECK (
    (photo_path IS NULL AND photo_credit IS NULL AND photo_license IS NULL
        AND photo_source_url IS NULL AND photo_retrieved_on IS NULL) OR
    (photo_path IS NOT NULL AND photo_credit IS NOT NULL AND photo_license IS NOT NULL
        AND photo_source_url IS NOT NULL AND photo_retrieved_on IS NOT NULL)
);
-- Only free licences: public domain, CC0, or Creative Commons BY / BY-SA with a version.
ALTER TABLE people ADD CONSTRAINT check_photo_license CHECK (
    photo_license IS NULL OR photo_license ~ '^(public-domain|cc0-1\.0|cc-by-[0-9]\.[0-9]|cc-by-sa-[0-9]\.[0-9])$'
);
ALTER TABLE people ADD CONSTRAINT check_photo_urls CHECK (
    (photo_path IS NULL OR photo_path ~ '^https://') AND
    (photo_source_url IS NULL OR photo_source_url ~ '^https://')
);

-- +goose Down
ALTER TABLE people DROP CONSTRAINT check_photo_urls;
ALTER TABLE people DROP CONSTRAINT check_photo_license;
ALTER TABLE people DROP CONSTRAINT check_photo_complete;
ALTER TABLE people ADD CONSTRAINT check_photo_path CHECK (
    (photo_path IS NULL AND photo_credit IS NULL) OR
    (photo_path IS NOT NULL AND photo_credit IS NOT NULL)
);
ALTER TABLE people
    DROP COLUMN photo_retrieved_on,
    DROP COLUMN photo_source_url,
    DROP COLUMN photo_license;
