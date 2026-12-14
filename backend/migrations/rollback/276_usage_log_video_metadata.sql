-- Run only after reverting the application. Existing billing fields are retained.
ALTER TABLE usage_logs DROP COLUMN IF EXISTS video_metadata;
