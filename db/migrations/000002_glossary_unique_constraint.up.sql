DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'unique_novel_source_term'
    ) THEN
        ALTER TABLE glossary_terms ADD CONSTRAINT unique_novel_source_term UNIQUE (novel_id, source_term);
    END IF;
END $$;
