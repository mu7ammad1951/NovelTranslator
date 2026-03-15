DROP INDEX IF EXISTS idx_chapters_novel_status;
DROP INDEX IF EXISTS idx_sweep_flags_status_novel;
DROP INDEX IF EXISTS idx_glossary_terms_novel_status;

ALTER TABLE translation_sweep_flags DROP CONSTRAINT IF EXISTS translation_sweep_flags_status_check;
ALTER TABLE glossary_terms DROP CONSTRAINT IF EXISTS glossary_terms_status_check;
ALTER TABLE chunks DROP CONSTRAINT IF EXISTS chunks_status_check;
ALTER TABLE chapters DROP CONSTRAINT IF EXISTS chapters_status_check;
ALTER TABLE novels DROP CONSTRAINT IF EXISTS novels_status_check;
