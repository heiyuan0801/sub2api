-- Optional observations, independent of the existing video billing snapshot.
ALTER TABLE usage_logs ADD COLUMN IF NOT EXISTS video_metadata JSONB;
COMMENT ON COLUMN usage_logs.video_metadata IS 'Measured output width/height, playback duration_ms and upstream generation_ms. No media URLs or credentials.';
