-- normalize existing novels status just in case
UPDATE novels SET status = 'ongoing' WHERE status NOT IN ('ongoing', 'completed', 'paused');
DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'novels_status_check') THEN
        ALTER TABLE novels ADD CONSTRAINT novels_status_check CHECK (status IN ('ongoing', 'completed', 'paused'));
    END IF;
END $$;
UPDATE chapters SET status = 'pending' WHERE status NOT IN ('pending', 'scraping', 'translating', 'failed', 'completed');
DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chapters_status_check') THEN
        ALTER TABLE chapters ADD CONSTRAINT chapters_status_check CHECK (status IN ('pending', 'scraping', 'translating', 'failed', 'completed'));
    END IF;
END $$;
UPDATE chunks SET status = 'pending' WHERE status NOT IN ('pending', 'translating', 'failed', 'completed');
DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chunks_status_check') THEN
        ALTER TABLE chunks ADD CONSTRAINT chunks_status_check CHECK (status IN ('pending', 'translating', 'failed', 'completed'));
    END IF;
END $$;
UPDATE glossary_terms SET status = 'pending_review' WHERE status NOT IN ('pending_review', 'approved', 'rejected');
DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'glossary_terms_status_check') THEN
        ALTER TABLE glossary_terms ADD CONSTRAINT glossary_terms_status_check CHECK (status IN ('pending_review', 'approved', 'rejected'));
    END IF;
END $$;
UPDATE translation_sweep_flags SET status = 'open' WHERE status NOT IN ('open', 'resolved');
DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'translation_sweep_flags_status_check') THEN
        ALTER TABLE translation_sweep_flags ADD CONSTRAINT translation_sweep_flags_status_check CHECK (status IN ('open', 'resolved'));
    END IF;
END $$;
CREATE INDEX IF NOT EXISTS idx_glossary_terms_novel_status ON glossary_terms (novel_id, status);
CREATE INDEX IF NOT EXISTS idx_sweep_flags_status_novel ON translation_sweep_flags (status, novel_id);
CREATE INDEX IF NOT EXISTS idx_chapters_novel_status ON chapters (novel_id, status);
