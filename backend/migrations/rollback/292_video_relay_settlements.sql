-- Drain and reconcile unfinished tasks before rolling back.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM video_relay_settlements WHERE state NOT IN ('billed','failed')) THEN
        RAISE EXCEPTION 'video relay billing jobs remain unsettled';
    END IF;
END $$;
DROP TABLE video_relay_settlements;
