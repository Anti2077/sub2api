-- Preserve legacy orders. New delivery constraints survive restarts and edits.
ALTER TABLE async_video_jobs
 DROP CONSTRAINT async_video_jobs_resolution_check,
 DROP CONSTRAINT async_video_jobs_ratio_check,
 ADD CONSTRAINT async_video_jobs_resolution_check CHECK (resolution IN ('480p','720p','768p','1080p','2k','4k')),
 ADD CONSTRAINT async_video_jobs_ratio_check CHECK (ratio IN ('16:9','9:16','1:1','4:3','3:4','21:9','3:2','2:3')),
 ADD COLUMN mono_variant varchar(80),
 ADD COLUMN expected_width integer,
 ADD COLUMN expected_height integer,
 ADD COLUMN reference_seconds integer,
 ADD COLUMN media_sha256 varchar(64),
 ADD COLUMN vendor_spend_cny numeric(20,8) CHECK (vendor_spend_cny >= 0),
 ADD CONSTRAINT mono_delivery_requirements CHECK (mono_variant IS NULL OR
 (mono_media AND expected_width IS NOT NULL AND expected_height IS NOT NULL AND
 expected_width BETWEEN 64 AND 8192 AND expected_height BETWEEN 64 AND 8192 AND
 reference_seconds IS NOT NULL AND reference_seconds BETWEEN 0 AND 3000 AND
 (status <> 'completed' OR (media_sha256 IS NOT NULL AND length(media_sha256)=64 AND vendor_spend_cny IS NOT NULL AND vendor_spend_cny=purchase))));
