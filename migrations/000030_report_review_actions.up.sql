ALTER TABLE store_comment_reports
    ADD COLUMN delete_comment BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN author_display_name_snapshot TEXT,
    ADD CONSTRAINT store_comment_reports_delete_requires_review
        CHECK (NOT delete_comment OR status = 'reviewed');

UPDATE store_comment_reports rep
SET author_display_name_snapshot = NULLIF(btrim(u.full_name), '')
FROM store_comments c JOIN users u ON u.id = c.author_id
WHERE c.public_id = rep.comment_id;
