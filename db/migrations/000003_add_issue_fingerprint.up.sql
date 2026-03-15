ALTER TABLE translation_sweep_flags ADD COLUMN IF NOT EXISTS issue_fingerprint VARCHAR(64);
CREATE UNIQUE INDEX IF NOT EXISTS idx_translation_sweep_flags_unique_issue ON translation_sweep_flags(novel_id, issue_fingerprint) WHERE issue_fingerprint IS NOT NULL;
