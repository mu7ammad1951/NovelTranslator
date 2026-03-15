DROP INDEX IF EXISTS idx_translation_sweep_flags_unique_issue;
ALTER TABLE translation_sweep_flags DROP COLUMN IF EXISTS issue_fingerprint;
