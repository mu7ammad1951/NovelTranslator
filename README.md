# NovelTranslator

A fault-tolerant pipeline for scraping Chinese web novels, translating them chapter-by-chapter via LLM, and serving the results through a clean reading interface.

Built in Go (backend + worker queue) and React/Vite (frontend), backed by PostgreSQL.

---

## Getting Started

### Prerequisites

- Docker and Docker Compose
- (Optional) Go 1.25+ and Node.js 20+ for local development without Docker

### Quick Start with Docker

```bash
# Clone the repo
git clone https://github.com/mu7ammad1951/NovelTranslator.git
cd NovelTranslator

# Start all services (Postgres + Go backend + React frontend)
GEMINI_API_KEY=your-key-here docker compose up --build
```

Once running, you can access:

| Service | URL | Notes |
|---------|-----|-------|
| **Reader UI** | http://localhost:5173 | Browse and read translated novels |
| **Admin Dashboard** | http://localhost:5173/admin | JWT-based auth. With `docker-compose.yml` defaults: `admin` / `admin` |
| **Backend API** | http://localhost:8080/api/novels | Raw JSON API |
| **PostgreSQL** | `localhost:5432` | user: `novel_admin`, pass: `local_secret`, db: `novel_translator` |

### Local Development (without Docker)

```bash
# Terminal 1: Start Postgres (or use an existing instance)
# Set DATABASE_URL in your environment

# Terminal 2: Run the Go server
export DATABASE_URL="postgres://user:pass@localhost:5432/novel_translator?sslmode=disable"
export JWT_SECRET="replace-with-a-local-secret"
export INITIAL_ADMIN_USER="admin"      # required only when the users table is empty
export INITIAL_ADMIN_PASS="admin"      # required only when the users table is empty
export GEMINI_API_KEY="your-key"       # optional for boot; required for translation and sweeps in the default APP_MODE=all
go run ./cmd/server

# Terminal 3: Run the React dev server
cd reader-ui
npm install
npm run dev
```

The Vite dev server at `:5173` proxies `/api` requests to the Go backend at `:8080`.

When you run `go run ./cmd/server` directly, the application does not synthesize defaults for `JWT_SECRET`, `INITIAL_ADMIN_USER`, or `INITIAL_ADMIN_PASS`. Those development defaults are only provided by `docker-compose.yml` or by copying values from `.env.example`.

---

## Usage

### Adding a Novel

Use the **Add Novel** tab in the Admin Dashboard at http://localhost:5173/admin, or via curl:

```bash
# Create a novel
curl -X POST http://localhost:8080/api/admin/novels \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"title_chinese": "斗破苍穹", "title_english": "Battle Through the Heavens", "source_url": "https://example.com/btth"}'

# Add chapters (workers will scrape and translate them automatically)
curl -X POST http://localhost:8080/api/admin/novels/<novel-id>/chapters \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"chapters": [
    {"chapter_number": 1, "source_url": "https://example.com/btth/1"},
    {"chapter_number": 2, "source_url": "https://example.com/btth/2"}
  ]}'
# Quick Auto-Import from Table of Contents
curl -X POST http://localhost:8080/api/admin/novels/<novel-id>/auto-import \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"toc_url": "https://example.com/btth/toc", "link_selector": ".chapter-list a"}'
```

Once a chapter reaches `completed` status, it appears in the Reader UI.

### Admin Workflow

1. Navigate to http://localhost:5173/admin. Log in with your credentials (the first admin account is seeded based on `INITIAL_ADMIN_USER` and `INITIAL_ADMIN_PASS`).
2. **Role-Based Access Control (RBAC)** — Users are assigned `admin`, `editor`, or `reader` roles. Editors can inspect novel status, retry/retranslate chapters, review glossary terms, resolve sweep flags, search/replace novel text, and read the system prompt. Admins additionally create/import novels, bulk-restart failures, trigger sweeps, delete content, edit the prompt, and manage users/system state.
3. **Manage Users** (Admin Only) — View system users and change their roles.
4. **Add Novel** (Admin Only) — Create novels, import chapters manually, or Auto-Import directly from a URL.
5. **Novel Status** — Monitor translation progress per novel, inspect error logs, and use the actions permitted by your role: editors can retry/retranslate individual chapters, while admins also get delete, bulk restart, sweep, import, and novel-setting controls.
6. **Glossary Review** — Review auto-extracted terms, edit translations, approve or reject.
7. **Sweep Flags** — Review consistency audit flags and resolve them.
8. **System Prompt** — Edit the live XML-based translation prompt cleanly from the browser.

### Monitoring & Recovery

```bash
# Obtain a JWT token first
TOKEN=$(curl -s -X POST http://localhost:8080/api/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"<admin-user>", "password":"<admin-pass>"}' | jq -r .token)

# Check a novel's translation status
curl http://localhost:8080/api/admin/novels/<novel-id>/status \
  -H "Authorization: Bearer $TOKEN"

# Restart all failed chapters for a novel (Admin only; skips completed)
curl -X POST http://localhost:8080/api/admin/novels/<novel-id>/restart \
  -H "Authorization: Bearer $TOKEN"
# Retranslate a specific chapter (Editor or Admin)
curl -X POST http://localhost:8080/api/admin/chapters/<chapter-id>/retranslate \
  -H "Authorization: Bearer $TOKEN"
# Delete a chapter (Admin only)
curl -X DELETE http://localhost:8080/api/admin/chapters/<chapter-id> \
  -H "Authorization: Bearer $TOKEN"
```

### Translation Prompt

The system prompt controlling translation style, glossary enforcement, and entity extraction can be edited live from the **System Prompt** tab in the Admin Dashboard, or via the API:

```bash
# Read current prompt
curl http://localhost:8080/api/admin/prompt \
  -H "Authorization: Bearer $TOKEN"

# Update prompt
curl -X PUT http://localhost:8080/api/admin/prompt \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"prompt": "Your new system prompt here..."}'
```

The default prompt lives in `internal/translator/prompts.go` as `DefaultSystemPrompt`.

### Adding a New Scraping Site

Domain-specific scraping rules are in `internal/scraper/config.go`. To add a new site:

```go
if strings.Contains(hostname, "newsite.com") {
    return SiteScrapeConfig{
        Domain:          "newsite.com",
        ContentSelector: ".chapter-text",      // CSS selector for chapter body
        TitleSelector:   "h1.chapter-title",   // CSS selector for chapter title
        RemoveSelectors: []string{"script", "style", ".ads"},
    }
}
```

The fallback config uses `#chapter-content` and `h1`.

### Running Tests

```bash
# Go tests (integration tests require a local Postgres, skip gracefully if unavailable)
go test ./... -v

# Frontend build check
cd reader-ui && npx vite build
```

---

## Configuration

### Environment Variables

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `DATABASE_URL` | Yes | — | PostgreSQL connection string |
| `GEMINI_API_KEY` | No | — | Gemini key for translation and sweeping when `llm_provider` is `gemini` and workers are running |
| `OPENAI_API_KEY` | No | — | OpenAI key for translation and sweeping when `llm_provider` is `openai` and workers are running |
| `JWT_SECRET` | Yes for `APP_MODE=all` or `server` | — | Secret used to sign JWT tokens |
| `INITIAL_ADMIN_USER` | Yes when `users` is empty | — | Username for the first seeded admin account |
| `INITIAL_ADMIN_PASS` | Yes when `users` is empty | — | Password for the first seeded admin account |
| `APP_MODE` | No | `all` | Process mode: `all` runs API + workers, `server` runs only the HTTP API, and `worker` runs only background workers |
| `PORT` | No | `8080` | HTTP server port |
| `READER_CORS_ALLOW_ORIGIN` | No | `*` | Allowed browser origin for the reader/admin frontend |
| `VITE_API_URL` | No | `http://localhost:8080` | Backend URL used by the frontend build/dev setup |

`docker-compose.yml` supplies development defaults for `JWT_SECRET`, `INITIAL_ADMIN_USER`, and `INITIAL_ADMIN_PASS`, but the application itself expects explicit values whenever those startup conditions apply.

### Docker Compose Services

| Service | Image | Port | Persistence |
|---------|-------|------|-------------|
| `db` | `postgres:15-alpine` | 5432 | `.pgdata/` volume |
| `backend` | Built from `./Dockerfile` | 8080 | — |
| `frontend` | Built from `./reader-ui/Dockerfile` | 5173 | Source bind-mount for HMR |

---

## Architecture Overview

```
┌─────────────┐     ┌──────────────────────────────────────────┐     ┌──────────────┐
│  React SPA  │────▶│              Go Server (:8080)           │────▶│  PostgreSQL   │
│  (:5173)    │     │                                          │     │              │
│             │     │  ┌──────────┐  ┌───────────┐             │     │  novels      │
│  Reader UI  │◀───▶│  │Reader API│  │ Admin API │             │     │  chapters    │
│  Admin UI   │     │  └──────────┘  └───────────┘             │     │  chunks      │
└─────────────┘     │                                          │     │  glossary    │
                    │  ┌──────────────────────────────┐        │     │  sweep_flags │
                    │  │      Orchestrator             │        │     └──────────────┘
                    │  │  ┌─────────┐ ┌────────────┐  │        │
                    │  │  │ Scraper │ │ Translator  │  │        │
                    │  │  └─────────┘ └────────────┘  │        │
                    │  │         ┌──────────┐         │        │
                    │  │         │ Sweeper  │         │        │
                    │  └─────────┴──────────┴─────────┘        │
                    └──────────────────────────────────────────┘
```

The system has two planes:

1. **Data Plane** — The Orchestrator runs background workers that poll the database for pending chapters, scrape them, chunk the text, translate each chunk via an LLM, and mark the chapter complete.
2. **Control Plane** — REST APIs serve translated content to readers and give admins tools to manage glossary terms and translation quality flags.

---

## Project Structure

```
NovelTranslator/
├── cmd/server/
│   └── main.go                  # Server entry point (DB connect, migrations, router)
├── internal/
│   ├── api/
│   │   ├── admin_api.go         # Admin endpoints (11 routes: novels, chapters, glossary, sweeps, prompt)
│   │   ├── reader_api.go        # Public read-only endpoints (novels, chapters)
│   │   └── testutil/
│   │       └── testutil.go      # Postgres test DB setup helper
│   ├── models/
│   │   └── models.go            # Go structs for all DB tables
│   ├── orchestrator/
│   │   ├── orchestrator.go      # Pipeline: scrape → chunk → translate → complete
│   │   └── registry.go          # CancellationRegistry for stopping active work
│   ├── scraper/
│   │   ├── config.go            # Per-domain scraping rules (CSS selectors)
│   │   ├── limiter.go           # Dynamic rate limiter
│   │   └── scraper.go           # HTTP fetch + HTML text extraction
│   ├── sweeper/
│   │   └── sweeper.go           # Post-translation consistency audit via LLM
│   └── translator/
│       ├── chunker.go           # Split chapters into overlapping rune-limited chunks
│       ├── glossary_filter.go   # Aho-Corasick multi-pattern matcher for glossary
│       ├── prompts.go           # Centralized translation system prompt
│       └── translator.go        # LLMClient interface definition
├── db/migrations/               # PostgreSQL migration files
├── reader-ui/                   # React + Vite + Tailwind CSS frontend
│   ├── src/
│   │   ├── App.jsx              # Router, dark mode, novel index (home page)
│   │   ├── NovelView.jsx        # Novel detail + chapter list
│   │   ├── ChapterView.jsx      # Chapter reader with font controls + navigation
│   │   ├── AdminApp.jsx         # Admin login + nav shell (5 tabs)
│   │   ├── AddNovel.jsx         # Novel creation + batch chapter import
│   │   ├── NovelStatus.jsx      # Per-novel status dashboard + actions
│   │   ├── GlossaryReview.jsx   # Glossary approval/rejection table
│   │   ├── SweepFlags.jsx       # Translation consistency flag cards
│   │   └── SystemPrompt.jsx     # Live prompt editor
│   └── Dockerfile
├── Dockerfile                   # Multi-stage Go build
├── docker-compose.yml           # db + backend + frontend
├── go.mod
└── go.sum
```

---

## Database Schema

Five tables, all using UUID primary keys:

### `novels`
The top-level entity. Each novel has a Chinese title, English title, source URL, a status (`ongoing` / `completed` / `paused`), and an `extract_glossary` toggle defining LLM behavior.

### `users`
System accounts used to log in. Tracks `username`, `password_hash`, `role` (admin/editor/reader), and `created_at`.

### `chapters`
Belongs to a novel. Tracks the chapter number, source URL, raw scraped content, and pipeline status:
- `pending` → `scraping` → `translating` → `completed`
- Any failure sets status to `failed` with an `error_log`.
- `title` field now populated accurately either from the TOC crawler upon generation or extracted using the translation LLM.

Unique constraint on `(novel_id, chapter_number)`.

### `chunks`
Belongs to a chapter. Each chapter is split into ordered text chunks for LLM translation. Fields:
- `chunk_order` — sequential position within the chapter
- `raw_text` — the Chinese source text for this chunk
- `context_text` — trailing paragraphs from the previous chunk (for LLM context)
- `translated_text` — the English output (NULL until translated)
- `status` — `pending` / `translating` / `completed` / `failed`

Unique constraint on `(chapter_id, chunk_order)`.

### `glossary_terms`
Per-novel terminology mapping. The LLM auto-extracts character names and special terms during translation, inserting them as `pending_review`. An admin then reviews them:
- `pending_review` → `approved` or `rejected`

Approved terms are injected into future translations as a mini-glossary so the LLM maintains consistency.

Unique constraint on `(novel_id, source_term)`.

### `translation_sweep_flags`
Quality issues found by the Sweeper's post-translation audit. Each flag has:
- `issue_description` — JSON with `source_context` and `description`
- `issue_fingerprint` — SHA-256 hash for global deduplication
- `status` — `open` / `resolved`

Partial unique index on `(novel_id, issue_fingerprint)` where fingerprint is not null.

---

## The Translation Pipeline

The Orchestrator runs N concurrent workers (goroutines) that continuously poll the `chapters` table:

### Step 1 — Atomic Queue Poll
```sql
SELECT id FROM chapters
WHERE status = 'pending'
ORDER BY created_at ASC
LIMIT 1 FOR UPDATE SKIP LOCKED
```
`SKIP LOCKED` ensures multiple workers never grab the same chapter.

### Step 2 — Scrape
The Scraper fetches the chapter's `source_url`, decodes the charset, and extracts the text content using domain-specific CSS selectors (configured in `scraper/config.go`). Features:
- Exponential backoff on HTTP 429 / 5xx
- Dynamic rate limiting per domain
- Automatic charset detection (handles GBK, GB2312, etc.)

### Step 3 — Chunk
The Chunker splits the raw Chinese text into rune-limited segments (~2000 runes each) respecting paragraph boundaries. Each chunk carries 2 paragraphs of overlap from the previous chunk as `context_text`, giving the LLM continuity.

### Step 4 — Translate
Each chunk is sent to an LLM with:
- The raw Chinese text
- Context from the previous chunk
- A mini-glossary of approved terms found in this chunk (via Aho-Corasick matching)
- The system prompt from `translator.DefaultSystemPrompt`

The LLM returns the translation and extracts new terminology (inserted as `pending_review` glossary terms and structured via XML-Schema).

Translation uses exponential backoff (up to 3 minutes) for API resilience.

### Step 5 — Complete
Once all chunks are translated, the chapter status is set to `completed`.

### Crash Recovery
On startup, the Orchestrator resets any chapters stranded in `scraping` or `translating` back to `pending`, and stalled chunks back to `pending`. This makes the entire pipeline idempotent and crash-safe.

---

## API Reference

### Public Reader API

No authentication required. CORS enabled for all origins.

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/novels` | List all novels (ordered by `title_english`) |
| `GET` | `/api/novels/{id}` | Novel metadata + completed chapters list |
| `GET` | `/api/chapters/{id}` | Full translated chapter text + prev/next navigation |

**Chapter response** includes:
- `content` — all chunk translations concatenated via SQL `string_agg`
- `prev_chapter_id` / `next_chapter_id` — adjacent *completed* chapters only (via `LAG`/`LEAD` window functions)
- `novel_id` — for linking back to the table of contents

### Admin API

All routes under `/api/admin/*` require `Authorization: Bearer <jwt-token>` obtained from the `/api/auth/login` endpoint. Role-based middleware enforces the required role on each route.

| Method | Endpoint | Description | Role Required |
|--------|----------|-------------|---------------|
| `POST` | `/api/auth/login` | Obtain a JWT token (Public) | None |
| `GET` | `/api/admin/users` | List database users | Admin |
| `PATCH` | `/api/admin/users/{id}/role` | Change a user's access role | Admin |
| `POST` | `/api/admin/novels` | Create a novel | Admin |
| `POST` | `/api/admin/novels/{id}/auto-import` | Auto-import chapters from TOC | Admin |
| `DELETE` | `/api/admin/novels/{id}` | Delete a novel entirely | Admin |
| `POST` | `/api/admin/novels/{id}/chapters` | Batch-import chapters | Admin |
| `GET` | `/api/admin/novels/{id}/status` | Novel metadata + chapter statuses | Editor |
| `POST` | `/api/admin/novels/{id}/restart` | Reset failed chapters → pending | Admin |
| `DELETE` | `/api/admin/chapters/{id}` | Delete chapter + cascade chunks | Admin |
| `POST` | `/api/admin/chapters/{id}/retranslate` | Retranslate a chapter | Editor |
| `GET` | `/api/admin/glossary/pending` | List pending glossary terms | Editor |
| `PUT` | `/api/admin/glossary/{id}` | Approve or reject a term | Editor |
| `GET` | `/api/admin/sweeps/open` | List open consistency flags | Editor |
| `PUT` | `/api/admin/sweeps/{id}/resolve` | Mark a flag as resolved | Editor |
| `POST` | `/api/admin/novels/{id}/sweep` | Trigger background consistency sweep | Admin |
| `GET` | `/api/admin/prompt` | Read current system prompt | Editor |
| `PUT` | `/api/admin/prompt` | Update system prompt at runtime | Admin |

---

## Frontend

The React SPA at `reader-ui/` serves two interfaces:

### Reader UI (`/`, `/novels/:id`, `/chapters/:id`)

A minimalist, typography-first reading experience:
- **Dark mode** — toggled globally, persisted in `localStorage`
- **Font size controls** — adjustable 14–28px, persisted
- **Reading history** — stores `{ novelId: lastChapterId }` in `localStorage` for "Continue Reading" buttons
- **Chapter reader** — Merriweather serif font, generous line height, paragraph rendering from `\n\n` splits, sticky settings bar, top/bottom navigation

### Admin UI (`/admin`)

An operational dashboard for pipeline management with 5 tabs:
- **Add Novel** — create a novel, batch-import, or *Auto-Import* chapters via a fully customizable TOC crawler hook.
- **Novel Status** — per-novel dashboard: status counters (pending/scraping/translating/completed/failed), chapter table with error logs, editor-visible Retry/Retranslate actions, and admin-only chapter import, Delete, bulk "Restart All Failed", "Run Consistency Sweep", and glossary extraction controls
- **Glossary Review** — data table with editable translation/notes and Approve/Reject buttons
- **Sweep Flags** — card layout showing parsed issue descriptions with "Mark as Resolved" actions
- **System Prompt** — textarea editor for the live translation prompt with dirty-state tracking

---

## Key Design Decisions

- **PostgreSQL as job queue** — `SELECT ... FOR UPDATE SKIP LOCKED` provides a robust, transactional work queue without Redis or RabbitMQ
- **Rune-based chunking** — token limits are approximated using Unicode rune counts rather than byte counts, critical for CJK text
- **Aho-Corasick glossary matching** — O(n) multi-pattern matching finds all relevant glossary terms in each chunk efficiently
- **Fingerprinted deduplication** — sweep flags use SHA-256 fingerprints with a partial unique index to prevent duplicate issues
- **Idempotent pipeline** — crash recovery + `ON CONFLICT DO NOTHING` ensures safe retries
- **Centralized prompt** — translation behaviour is defined in one place (`translator.DefaultSystemPrompt`) and can be swapped at runtime
