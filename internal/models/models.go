package models

import (
	"time"

	"github.com/google/uuid"
)

type NovelStatus string
type ChapterStatus string
type ChunkStatus string
type GlossaryTermStatus string
type SweepFlagStatus string

const (
	NovelStatusOngoing   NovelStatus = "ongoing"
	NovelStatusCompleted NovelStatus = "completed"
	NovelStatusPaused    NovelStatus = "paused"

	ChapterStatusPending     ChapterStatus = "pending"
	ChapterStatusScraping    ChapterStatus = "scraping"
	ChapterStatusTranslating ChapterStatus = "translating"
	ChapterStatusCompleted   ChapterStatus = "completed"
	ChapterStatusFailed      ChapterStatus = "failed"

	ChunkStatusPending     ChunkStatus = "pending"
	ChunkStatusTranslating ChunkStatus = "translating"
	ChunkStatusCompleted   ChunkStatus = "completed"
	ChunkStatusFailed      ChunkStatus = "failed"

	GlossaryStatusPendingReview GlossaryTermStatus = "pending_review"
	GlossaryStatusApproved      GlossaryTermStatus = "approved"
	GlossaryStatusRejected      GlossaryTermStatus = "rejected"

	SweepFlagStatusOpen     SweepFlagStatus = "open"
	SweepFlagStatusResolved SweepFlagStatus = "resolved"
)

type Novel struct {
	ID              uuid.UUID   `db:"id" json:"id"`
	TitleChinese    string      `db:"title_chinese" json:"title_chinese"`
	TitleEnglish    string      `db:"title_english" json:"title_english"`
	SourceURL       string      `db:"source_url" json:"source_url"`
	Status          NovelStatus `db:"status" json:"status"`
	ExtractGlossary bool        `db:"extract_glossary" json:"extract_glossary"`
	CreatedAt       time.Time   `db:"created_at" json:"created_at"`
	UpdatedAt       time.Time   `db:"updated_at" json:"updated_at"`
}

type Chapter struct {
	ID            uuid.UUID     `db:"id" json:"id"`
	NovelID       uuid.UUID     `db:"novel_id" json:"novel_id"`
	ChapterNumber float64       `db:"chapter_number" json:"chapter_number"`
	Title         *string       `db:"title" json:"title"`
	SourceURL     *string       `db:"source_url" json:"source_url"`
	RawContent    *string       `db:"raw_content" json:"raw_content"`
	Status        ChapterStatus `db:"status" json:"status"`
	ErrorLog      *string       `db:"error_log" json:"error_log"`
	CreatedAt     time.Time     `db:"created_at" json:"created_at"`
	UpdatedAt     time.Time     `db:"updated_at" json:"updated_at"`
}

type Chunk struct {
	ID             uuid.UUID   `db:"id" json:"id"`
	ChapterID      uuid.UUID   `db:"chapter_id" json:"chapter_id"`
	ChunkOrder     int         `db:"chunk_order" json:"chunk_order"`
	RawText        string      `db:"raw_text" json:"raw_text"`
	ContextText    string      `db:"context_text" json:"context_text"`
	TranslatedText *string     `db:"translated_text" json:"translated_text"`
	Status         ChunkStatus `db:"status" json:"status"`
	TokensCount    int         `db:"tokens_count" json:"tokens_count"`
	CreatedAt      time.Time   `db:"created_at" json:"created_at"`
	UpdatedAt      time.Time   `db:"updated_at" json:"updated_at"`
}

type GlossaryTerm struct {
	ID             uuid.UUID          `db:"id" json:"id"`
	NovelID        uuid.UUID          `db:"novel_id" json:"novel_id"`
	SourceTerm     string             `db:"source_term" json:"source_term"`
	TranslatedTerm string             `db:"translated_term" json:"translated_term"`
	Notes          *string            `db:"notes" json:"notes"`
	Status         GlossaryTermStatus `db:"status" json:"status"`
	CreatedAt      time.Time          `db:"created_at" json:"created_at"`
	UpdatedAt      time.Time          `db:"updated_at" json:"updated_at"`
}

type TranslationSweepFlag struct {
	ID               uuid.UUID       `db:"id" json:"id"`
	NovelID          uuid.UUID       `db:"novel_id" json:"novel_id"`
	ChapterID        *uuid.UUID      `db:"chapter_id" json:"chapter_id"`
	IssueDescription string          `db:"issue_description" json:"issue_description"`
	Status           SweepFlagStatus `db:"status" json:"status"`
	IssueFingerprint *string         `db:"issue_fingerprint" json:"issue_fingerprint"`
	CreatedAt        time.Time       `db:"created_at" json:"created_at"`
	UpdatedAt        time.Time       `db:"updated_at" json:"updated_at"`
}
