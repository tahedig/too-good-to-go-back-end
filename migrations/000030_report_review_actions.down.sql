ALTER TABLE store_comment_reports
    DROP CONSTRAINT store_comment_reports_delete_requires_review,
    DROP COLUMN author_display_name_snapshot,
    DROP COLUMN delete_comment;
