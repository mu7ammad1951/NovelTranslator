-- +goose Down
ALTER TABLE chapters ALTER COLUMN chapter_number TYPE INTEGER USING ceil(chapter_number)::integer;
