-- +goose Up
-- This is a reconciliation migration to ensure all chapters.chapter_number
-- are strictly NUMERIC(10,2). Even though 000004_decimal_chapters was previously
-- skipped by the main application, this will ensure everything behaves uniformly.
ALTER TABLE chapters ALTER COLUMN chapter_number TYPE NUMERIC(10,2) USING chapter_number::numeric;
