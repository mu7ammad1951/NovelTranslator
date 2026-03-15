-- +goose Up
ALTER TABLE chapters ALTER COLUMN chapter_number TYPE NUMERIC(10,2) USING chapter_number::numeric;
