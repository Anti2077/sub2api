-- Keep old rows and unconfigured orders on their original domains. Only an
-- exact, persisted and verified variant may use another resolution or ratio.
ALTER TABLE async_video_jobs
 DROP CONSTRAINT async_video_jobs_resolution_check,
 DROP CONSTRAINT async_video_jobs_ratio_check,
 ADD CONSTRAINT async_video_jobs_resolution_check CHECK (
   resolution IN ('480p','720p','768p','1080p','2k','4k') OR
   (mono_variant IS NOT NULL AND resolution <> 'default' AND resolution ~ '^[a-z0-9][a-z0-9_-]{0,9}$')),
 ADD CONSTRAINT async_video_jobs_ratio_check CHECK (
   ratio IN ('16:9','9:16','1:1','4:3','3:4','21:9','3:2','2:3') OR
   (mono_variant IS NOT NULL AND ratio ~ '^([1-9][0-9]?|100):([1-9][0-9]?|100)$'));
