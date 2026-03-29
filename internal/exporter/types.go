package exporter

import "errors"

var (
	ErrNovelNotFound       = errors.New("novel not found")
	ErrNoCompletedChapters = errors.New("no completed chapters available for export")
)

type ExportOptions struct {
	IncludeGlossary  bool
	IncludeTitlePage bool
}

type NovelExportData struct {
	NovelID       string
	TitleEnglish  string
	TitleChinese  string
	Status        string
	Chapters      []ChapterExportData
	GlossaryTerms []GlossaryTermExportData
}

type ChapterExportData struct {
	ID            string
	ChapterNumber float64
	Title         string
	Content       string
}

type GlossaryTermExportData struct {
	SourceTerm     string
	TranslatedTerm string
	Notes          *string
}
