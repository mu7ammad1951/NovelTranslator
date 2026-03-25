package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
	"github.com/mu7ammad1951/NovelTranslator/internal/api/testutil"
	"github.com/mu7ammad1951/NovelTranslator/internal/orchestrator"
	"github.com/mu7ammad1951/NovelTranslator/internal/sweeper"
)

const testAdminToken = "test-secret-token"

func generateTestJWT() string {
	return generateTestJWTWithRole("admin")
}

func generateTestJWTWithRole(role string) string {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id":  1,
		"username": role,
		"role":     role,
		"exp":      time.Now().Add(time.Hour).Unix(),
	})
	tokenString, _ := token.SignedString([]byte(testAdminToken))
	return tokenString
}

func recreateUsersTable(t *testing.T, db *sql.DB) {
	t.Helper()

	_, err := db.Exec(`
		DROP TABLE IF EXISTS users CASCADE;
		CREATE TABLE users (
			id SERIAL PRIMARY KEY,
			username VARCHAR(50) UNIQUE NOT NULL,
			password_hash VARCHAR(255) NOT NULL,
			role VARCHAR(20) NOT NULL DEFAULT 'reader',
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		);
	`)
	if err != nil {
		t.Fatalf("failed recreating users table: %v", err)
	}

	t.Cleanup(func() {
		db.Exec(`DROP TABLE IF EXISTS users CASCADE;`)
	})
}

func TestAdminAuthMiddleware_MissingHeader(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	registry := orchestrator.NewCancellationRegistry()
	server := NewAdminServer(db, registry, testAdminToken, nil, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	req, _ := http.NewRequest("GET", "/api/admin/sweeps/open", nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if status := rr.Code; status != http.StatusUnauthorized {
		t.Errorf("expected 401 for missing auth header, got %v", status)
	}
}

func TestAdminAuthMiddleware_WrongToken(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	registry := orchestrator.NewCancellationRegistry()
	server := NewAdminServer(db, registry, testAdminToken, nil, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	req, _ := http.NewRequest("GET", "/api/admin/sweeps/open", nil)
	req.Header.Set("Authorization", "Bearer wrong-token")
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if status := rr.Code; status != http.StatusUnauthorized {
		t.Errorf("expected 401 for wrong token, got %v", status)
	}
}

func TestAdminAuthMiddleware_MalformedBearer(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	registry := orchestrator.NewCancellationRegistry()
	server := NewAdminServer(db, registry, testAdminToken, nil, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	req, _ := http.NewRequest("GET", "/api/admin/sweeps/open", nil)
	req.Header.Set("Authorization", "Basic some-creds")
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if status := rr.Code; status != http.StatusUnauthorized {
		t.Errorf("expected 401 for malformed bearer, got %v", status)
	}
}

func TestAdminAuthMiddleware_CorrectToken(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	registry := orchestrator.NewCancellationRegistry()
	server := NewAdminServer(db, registry, testAdminToken, nil, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	req, _ := http.NewRequest("GET", "/api/admin/sweeps/open", nil)
	req.Header.Set("Authorization", "Bearer "+generateTestJWT())
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if status := rr.Code; status != http.StatusOK {
		t.Errorf("expected 200 with correct token, got %v", status)
	}
}

func TestAdminAuthMiddleware_BrokenConfig(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	// Empty admin token = broken config, rejects everything
	registry := orchestrator.NewCancellationRegistry()
	server := NewAdminServer(db, registry, "", nil, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	req, _ := http.NewRequest("GET", "/api/admin/sweeps/open", nil)
	req.Header.Set("Authorization", "Bearer anything")
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if status := rr.Code; status != http.StatusUnauthorized {
		t.Errorf("expected 401 when ADMIN_TOKEN is missing from config, got %v", status)
	}
}

func TestEditorTokenCanAccessEditorLevelRoutes(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	pm := &mockPromptManager{prompt: "Editor-visible prompt"}
	server := NewAdminServer(db, orchestrator.NewCancellationRegistry(), testAdminToken, pm, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	req, _ := http.NewRequest(http.MethodGet, "/api/admin/prompt", nil)
	req.Header.Set("Authorization", "Bearer "+generateTestJWTWithRole("editor"))
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestReaderTokenRejectedFromEditorLevelRoutes(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	pm := &mockPromptManager{prompt: "Editor-visible prompt"}
	server := NewAdminServer(db, orchestrator.NewCancellationRegistry(), testAdminToken, pm, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	req, _ := http.NewRequest(http.MethodGet, "/api/admin/prompt", nil)
	req.Header.Set("Authorization", "Bearer "+generateTestJWTWithRole("reader"))
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rr.Code)
	}
}

func TestEditorTokenRejectedFromAdminOnlyRoutes(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	pm := &mockPromptManager{}
	server := NewAdminServer(db, orchestrator.NewCancellationRegistry(), testAdminToken, pm, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	req, _ := http.NewRequest(http.MethodGet, "/api/admin/system/status", nil)
	req.Header.Set("Authorization", "Bearer "+generateTestJWTWithRole("editor"))
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rr.Code)
	}
}

func TestAdminTokenCanAccessAdminOnlyRoutes(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	pm := &mockPromptManager{}
	server := NewAdminServer(db, orchestrator.NewCancellationRegistry(), testAdminToken, pm, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	req, _ := http.NewRequest(http.MethodGet, "/api/admin/system/status", nil)
	req.Header.Set("Authorization", "Bearer "+generateTestJWT())
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestHandleGetUsersReturnsOrderedUserRecords(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	recreateUsersTable(t, db)

	_, err := db.ExecContext(context.Background(), `
		INSERT INTO users (username, password_hash, role, created_at)
		VALUES
			('zeta', 'hash-1', 'reader', '2026-01-02 03:04:05'),
			('alpha', 'hash-2', 'editor', '2026-01-03 04:05:06')
	`)
	if err != nil {
		t.Fatalf("failed seeding users: %v", err)
	}

	server := NewAdminServer(db, orchestrator.NewCancellationRegistry(), testAdminToken, nil, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	req, _ := http.NewRequest(http.MethodGet, "/api/admin/users", nil)
	req.Header.Set("Authorization", "Bearer "+generateTestJWT())
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var users []struct {
		ID        int       `json:"id"`
		Username  string    `json:"username"`
		Role      string    `json:"role"`
		CreatedAt time.Time `json:"created_at"`
	}
	if err := json.NewDecoder(rr.Body).Decode(&users); err != nil {
		t.Fatalf("failed decoding response: %v", err)
	}

	if len(users) != 2 {
		t.Fatalf("expected 2 users, got %d", len(users))
	}
	if users[0].ID >= users[1].ID {
		t.Fatalf("expected users ordered by id asc, got ids %d and %d", users[0].ID, users[1].ID)
	}
	if users[0].Username != "zeta" || users[1].Username != "alpha" {
		t.Fatalf("unexpected usernames: %+v", users)
	}
	if users[0].Role != "reader" || users[1].Role != "editor" {
		t.Fatalf("unexpected roles: %+v", users)
	}
}

func TestHandleGetUsersReturnsServerErrorOnQueryFailure(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	recreateUsersTable(t, db)

	server := NewAdminServer(db, orchestrator.NewCancellationRegistry(), testAdminToken, nil, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	if err := db.Close(); err != nil {
		t.Fatalf("failed closing db: %v", err)
	}

	req, _ := http.NewRequest(http.MethodGet, "/api/admin/users", nil)
	req.Header.Set("Authorization", "Bearer "+generateTestJWT())
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rr.Code)
	}
}

func TestHandleUpdateUserRoleAcceptsValidRoles(t *testing.T) {
	validRoles := []string{"reader", "editor", "admin"}

	for _, role := range validRoles {
		t.Run(role, func(t *testing.T) {
			db, cleanup := testutil.SetupTestDB(t)
			defer cleanup()
			recreateUsersTable(t, db)

			var userID int
			err := db.QueryRowContext(context.Background(), `
				INSERT INTO users (username, password_hash, role)
				VALUES ($1, 'hash', 'reader')
				RETURNING id
			`, "user_"+role).Scan(&userID)
			if err != nil {
				t.Fatalf("failed seeding user: %v", err)
			}

			server := NewAdminServer(db, orchestrator.NewCancellationRegistry(), testAdminToken, nil, nil, nil, nil)
			r := chi.NewRouter()
			server.RegisterRoutes(r)

			body := `{"role":"` + role + `"}`
			req, _ := http.NewRequest(http.MethodPatch, "/api/admin/users/"+strconv.Itoa(userID)+"/role", bytes.NewBufferString(body))
			req.Header.Set("Authorization", "Bearer "+generateTestJWT())
			rr := httptest.NewRecorder()
			r.ServeHTTP(rr, req)

			if rr.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
			}

			var updatedRole string
			if err := db.QueryRowContext(context.Background(), `SELECT role FROM users WHERE id = $1`, userID).Scan(&updatedRole); err != nil {
				t.Fatalf("failed reading updated role: %v", err)
			}
			if updatedRole != role {
				t.Fatalf("expected role %q, got %q", role, updatedRole)
			}
		})
	}
}

func TestHandleUpdateUserRoleRejectsInvalidRole(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	recreateUsersTable(t, db)

	var userID int
	err := db.QueryRowContext(context.Background(), `
		INSERT INTO users (username, password_hash, role)
		VALUES ('invalid-role-user', 'hash', 'reader')
		RETURNING id
	`).Scan(&userID)
	if err != nil {
		t.Fatalf("failed seeding user: %v", err)
	}

	server := NewAdminServer(db, orchestrator.NewCancellationRegistry(), testAdminToken, nil, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	req, _ := http.NewRequest(http.MethodPatch, "/api/admin/users/"+strconv.Itoa(userID)+"/role", bytes.NewBufferString(`{"role":"superadmin"}`))
	req.Header.Set("Authorization", "Bearer "+generateTestJWT())
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}
}

func TestHandleUpdateUserRoleReturnsNotFoundWhenUserDoesNotExist(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	recreateUsersTable(t, db)

	server := NewAdminServer(db, orchestrator.NewCancellationRegistry(), testAdminToken, nil, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	req, _ := http.NewRequest(http.MethodPatch, "/api/admin/users/9999/role", bytes.NewBufferString(`{"role":"editor"}`))
	req.Header.Set("Authorization", "Bearer "+generateTestJWT())
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rr.Code)
	}
}

func TestHandleUpdateUserRoleUpdatesDatabaseForValidAdminRequest(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	recreateUsersTable(t, db)

	var userID int
	err := db.QueryRowContext(context.Background(), `
		INSERT INTO users (username, password_hash, role)
		VALUES ('update-role-user', 'hash', 'reader')
		RETURNING id
	`).Scan(&userID)
	if err != nil {
		t.Fatalf("failed seeding user: %v", err)
	}

	server := NewAdminServer(db, orchestrator.NewCancellationRegistry(), testAdminToken, nil, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	req, _ := http.NewRequest(http.MethodPatch, "/api/admin/users/"+strconv.Itoa(userID)+"/role", bytes.NewBufferString(`{"role":"admin"}`))
	req.Header.Set("Authorization", "Bearer "+generateTestJWT())
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var updatedRole string
	if err := db.QueryRowContext(context.Background(), `SELECT role FROM users WHERE id = $1`, userID).Scan(&updatedRole); err != nil {
		t.Fatalf("failed reading updated role: %v", err)
	}
	if updatedRole != "admin" {
		t.Fatalf("expected role admin, got %q", updatedRole)
	}
}

func TestHandleUpdateGlossary(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	// Seed glossary item
	_, err := db.ExecContext(context.Background(), `
		INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('Test', 'Test', 'http://test.com') RETURNING id
	`)
	if err != nil {
		t.Fatalf("failed inserting novel: %v", err)
	}

	var novelID string
	err = db.QueryRowContext(context.Background(), "SELECT id FROM novels LIMIT 1").Scan(&novelID)
	if err != nil {
		t.Fatalf("failed fetching novel id: %v", err)
	}

	_, err = db.ExecContext(context.Background(), `
		INSERT INTO glossary_terms (id, novel_id, source_term, translated_term, status) 
		VALUES ('11111111-1111-1111-1111-111111111111', $1, 'Test', 'Original Translation', 'pending_review')
	`, novelID)
	if err != nil {
		t.Fatalf("failed inserting glossary term: %v", err)
	}

	registry := orchestrator.NewCancellationRegistry()
	server := NewAdminServer(db, registry, testAdminToken, nil, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	tests := []struct {
		name         string
		reqBody      string
		expectedCode int
		verifyDB     func()
	}{
		{
			name:         "Approve Valid",
			reqBody:      `{"translated_term":"Updated Translation", "notes":"Looks good", "status":"approved"}`,
			expectedCode: http.StatusOK,
			verifyDB: func() {
				var status, translated string
				db.QueryRow(`SELECT status, translated_term FROM glossary_terms WHERE id='11111111-1111-1111-1111-111111111111'`).Scan(&status, &translated)
				if status != "approved" || translated != "Updated Translation" {
					t.Errorf("DB state invalid: status=%s, translated=%s", status, translated)
				}
			},
		},
		{
			name:         "Approve Blank Term (Fails)",
			reqBody:      `{"translated_term":"   ", "notes":"Blank test", "status":"approved"}`,
			expectedCode: http.StatusBadRequest,
			verifyDB:     func() {},
		},
		{
			name:         "Reject Blank Term (Succeeds)",
			reqBody:      `{"translated_term":"  ", "notes":"Rejected it", "status":"rejected"}`,
			expectedCode: http.StatusOK,
			verifyDB: func() {
				var status string
				db.QueryRow(`SELECT status FROM glossary_terms WHERE id='11111111-1111-1111-1111-111111111111'`).Scan(&status)
				if status != "rejected" {
					t.Errorf("Expected rejected status, got %s", status)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest("PUT", "/api/admin/glossary/11111111-1111-1111-1111-111111111111", bytes.NewBuffer([]byte(tc.reqBody)))
			req.Header.Set("Authorization", "Bearer "+generateTestJWT())
			rr := httptest.NewRecorder()
			r.ServeHTTP(rr, req)

			if rr.Code != tc.expectedCode {
				t.Errorf("Expected code %d, got %d", tc.expectedCode, rr.Code)
			}
			tc.verifyDB()
		})
	}
}

// ---------------------------------------------------------------------------
// Glossary Application to Chapters Tests
// ---------------------------------------------------------------------------

func TestHandleGetNovelGlossary(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	var novelID string
	db.QueryRowContext(context.Background(), `INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('T', 'T', 'u1') RETURNING id`).Scan(&novelID)
	// Insert one approved, one pending
	db.ExecContext(context.Background(), `INSERT INTO glossary_terms (novel_id, source_term, translated_term, status) VALUES ($1, 'A', 'A_trans', 'approved')`, novelID)
	db.ExecContext(context.Background(), `INSERT INTO glossary_terms (novel_id, source_term, translated_term, status) VALUES ($1, 'B', 'B_trans', 'pending_review')`, novelID)

	server := NewAdminServer(db, orchestrator.NewCancellationRegistry(), testAdminToken, nil, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	req, _ := http.NewRequest("GET", "/api/admin/novels/"+novelID+"/glossary", nil)
	req.Header.Set("Authorization", "Bearer "+generateTestJWT())
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}

	var items []map[string]any
	json.NewDecoder(rr.Body).Decode(&items)
	if len(items) != 1 {
		t.Errorf("expected 1 approved item, got %d", len(items))
	}
	if items[0]["source_term"] != "A" {
		t.Errorf("expected source_term 'A', got %v", items[0]["source_term"])
	}
}

func TestHandleSearchNovelChunks(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	var novelID string
	db.QueryRow(`INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('T', 'T', 'u2') RETURNING id`).Scan(&novelID)
	var chapterID string
	db.QueryRow(`INSERT INTO chapters (novel_id, chapter_number) VALUES ($1, 1) RETURNING id`, novelID).Scan(&chapterID)

	db.Exec(`INSERT INTO chunks (chapter_id, chunk_order, raw_text, translated_text) VALUES ($1, 1, 'rw1', 'The brave hero walked')`, chapterID)
	db.Exec(`INSERT INTO chunks (chapter_id, chunk_order, raw_text, translated_text) VALUES ($1, 2, 'rw2', 'Then the hero slept')`, chapterID)
	db.Exec(`INSERT INTO chunks (chapter_id, chunk_order, raw_text, translated_text) VALUES ($1, 3, 'rw3', 'Another person walked')`, chapterID)

	server := NewAdminServer(db, orchestrator.NewCancellationRegistry(), testAdminToken, nil, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	req, _ := http.NewRequest("GET", "/api/admin/novels/"+novelID+"/search?query=hero", nil)
	req.Header.Set("Authorization", "Bearer "+generateTestJWT())
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var results []map[string]any
	json.NewDecoder(rr.Body).Decode(&results)
	if len(results) != 2 {
		t.Fatalf("expected 2 matches, got %d", len(results))
	}
}

func TestHandleSearchNovelChunks_TreatsSpecialCharactersLiterally(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	var novelID string
	db.QueryRow(`INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('T', 'T', 'u2-special') RETURNING id`).Scan(&novelID)
	var chapterID string
	db.QueryRow(`INSERT INTO chapters (novel_id, chapter_number) VALUES ($1, 1) RETURNING id`, novelID).Scan(&chapterID)

	var literalChunkID, wildcardChunkID string
	db.QueryRow(`INSERT INTO chunks (chapter_id, chunk_order, raw_text, translated_text) VALUES ($1, 1, 'rw1', 'literal alpha%_beta match') RETURNING id`, chapterID).Scan(&literalChunkID)
	db.QueryRow(`INSERT INTO chunks (chapter_id, chunk_order, raw_text, translated_text) VALUES ($1, 2, 'rw2', 'wildcard alphaZZbeta match') RETURNING id`, chapterID).Scan(&wildcardChunkID)

	server := NewAdminServer(db, orchestrator.NewCancellationRegistry(), testAdminToken, nil, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	req, _ := http.NewRequest("GET", "/api/admin/novels/"+novelID+"/search?query=alpha%25_beta", nil)
	req.Header.Set("Authorization", "Bearer "+generateTestJWT())
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var results []map[string]any
	json.NewDecoder(rr.Body).Decode(&results)
	if len(results) != 1 {
		t.Fatalf("expected 1 literal match, got %d", len(results))
	}
	if results[0]["id"] != literalChunkID {
		t.Fatalf("expected only the literal chunk %s, got %+v", literalChunkID, results[0])
	}
}

func TestHandleReplaceNovelChunks(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	var novelID string
	db.QueryRow(`INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('T', 'T', 'u3') RETURNING id`).Scan(&novelID)
	var chapterID string
	db.QueryRow(`INSERT INTO chapters (novel_id, chapter_number) VALUES ($1, 1) RETURNING id`, novelID).Scan(&chapterID)

	var chunk1, chunk2, chunk3 string
	db.QueryRow(`INSERT INTO chunks (chapter_id, chunk_order, raw_text, translated_text) VALUES ($1, 1, 'rw1', 'The hero is strong') RETURNING id`, chapterID).Scan(&chunk1)
	db.QueryRow(`INSERT INTO chunks (chapter_id, chunk_order, raw_text, translated_text) VALUES ($1, 2, 'rw2', 'The hero is fast') RETURNING id`, chapterID).Scan(&chunk2)
	db.QueryRow(`INSERT INTO chunks (chapter_id, chunk_order, raw_text, translated_text) VALUES ($1, 3, 'rw3', 'Not a hero') RETURNING id`, chapterID).Scan(&chunk3)

	server := NewAdminServer(db, orchestrator.NewCancellationRegistry(), testAdminToken, nil, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	// Test specific chunks replacement
	bodySpecific := map[string]any{
		"search_term":  "hero",
		"replace_term": "protagonist",
		"chunk_ids":    []string{chunk1},
		"update_all":   false,
	}
	bSpecific, _ := json.Marshal(bodySpecific)

	req, _ := http.NewRequest("POST", "/api/admin/novels/"+novelID+"/replace", bytes.NewBuffer(bSpecific))
	req.Header.Set("Authorization", "Bearer "+generateTestJWT())
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var resp map[string]any
	json.NewDecoder(rr.Body).Decode(&resp)
	if resp["updated_count"].(float64) != 1 {
		t.Errorf("expected 1 updated, got %v", resp["updated_count"])
	}

	var tText string
	db.QueryRow(`SELECT translated_text FROM chunks WHERE id = $1`, chunk1).Scan(&tText)
	if tText != "The protagonist is strong" {
		t.Errorf("expected replacement in chunk1, got %s", tText)
	}
	db.QueryRow(`SELECT translated_text FROM chunks WHERE id = $1`, chunk2).Scan(&tText)
	if tText != "The hero is fast" {
		t.Errorf("chunk2 should not be replaced, got %s", tText)
	}

	// Test update_all
	bodyAll := map[string]any{
		"search_term":  "hero",
		"replace_term": "champion",
		"update_all":   true,
	}
	bAll, _ := json.Marshal(bodyAll)

	req2, _ := http.NewRequest("POST", "/api/admin/novels/"+novelID+"/replace", bytes.NewBuffer(bAll))
	req2.Header.Set("Authorization", "Bearer "+generateTestJWT())
	rr2 := httptest.NewRecorder()
	r.ServeHTTP(rr2, req2)

	if rr2.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr2.Code, rr2.Body.String())
	}

	var resp2 map[string]any
	json.NewDecoder(rr2.Body).Decode(&resp2)
	if resp2["updated_count"].(float64) != 2 {
		t.Errorf("expected 2 updated, got %v", resp2["updated_count"])
	}

	db.QueryRow(`SELECT translated_text FROM chunks WHERE id = $1`, chunk2).Scan(&tText)
	if tText != "The champion is fast" {
		t.Errorf("chunk2 should be updated, got %s", tText)
	}
	db.QueryRow(`SELECT translated_text FROM chunks WHERE id = $1`, chunk3).Scan(&tText)
	if tText != "Not a champion" {
		t.Errorf("chunk3 should be updated, got %s", tText)
	}
}

func TestHandleReplaceNovelChunks_UpdateAllTreatsSpecialCharactersLiterally(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	var novelID string
	db.QueryRow(`INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('T', 'T', 'u3-special') RETURNING id`).Scan(&novelID)
	var chapterID string
	db.QueryRow(`INSERT INTO chapters (novel_id, chapter_number) VALUES ($1, 1) RETURNING id`, novelID).Scan(&chapterID)

	var literalChunk, wildcardChunk string
	db.QueryRow(`INSERT INTO chunks (chapter_id, chunk_order, raw_text, translated_text) VALUES ($1, 1, 'rw1', 'alpha%_beta appears here') RETURNING id`, chapterID).Scan(&literalChunk)
	db.QueryRow(`INSERT INTO chunks (chapter_id, chunk_order, raw_text, translated_text) VALUES ($1, 2, 'rw2', 'alphaZZbeta appears here') RETURNING id`, chapterID).Scan(&wildcardChunk)

	server := NewAdminServer(db, orchestrator.NewCancellationRegistry(), testAdminToken, nil, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	body := map[string]any{
		"search_term":  "alpha%_beta",
		"replace_term": "OMEGA",
		"update_all":   true,
	}
	payload, _ := json.Marshal(body)

	req, _ := http.NewRequest("POST", "/api/admin/novels/"+novelID+"/replace", bytes.NewBuffer(payload))
	req.Header.Set("Authorization", "Bearer "+generateTestJWT())
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var resp map[string]any
	json.NewDecoder(rr.Body).Decode(&resp)
	if resp["updated_count"].(float64) != 1 {
		t.Fatalf("expected 1 literal update, got %v", resp["updated_count"])
	}

	var tText string
	db.QueryRow(`SELECT translated_text FROM chunks WHERE id = $1`, literalChunk).Scan(&tText)
	if tText != "OMEGA appears here" {
		t.Errorf("expected literal chunk to be updated, got %s", tText)
	}
	db.QueryRow(`SELECT translated_text FROM chunks WHERE id = $1`, wildcardChunk).Scan(&tText)
	if tText != "alphaZZbeta appears here" {
		t.Errorf("wildcard-like chunk should remain unchanged, got %s", tText)
	}
}

// ---------------------------------------------------------------------------
// Prompt tests
// ---------------------------------------------------------------------------

type mockPromptManager struct {
	prompt string
}

func (m *mockPromptManager) GetSystemPrompt() string {
	return m.prompt
}

func (m *mockPromptManager) UpdateSystemPrompt(newPrompt string) {
	m.prompt = newPrompt
}

func (m *mockPromptManager) Pause() {}

func (m *mockPromptManager) Resume() {}

func (m *mockPromptManager) IsPaused() bool {
	return false
}

type blockingSweepEngine struct {
	started chan struct{}
	release chan struct{}
}

func newBlockingSweepEngine() *blockingSweepEngine {
	return &blockingSweepEngine{
		started: make(chan struct{}, 1),
		release: make(chan struct{}),
	}
}

func (e *blockingSweepEngine) RunAudit(ctx context.Context, novelID string, depth int) error {
	select {
	case e.started <- struct{}{}:
	default:
	}
	<-e.release
	return nil
}

func TestHandleGetPrompt(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	pm := &mockPromptManager{prompt: "Test prompt content"}
	server := NewAdminServer(db, orchestrator.NewCancellationRegistry(), testAdminToken, pm, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	req, _ := http.NewRequest("GET", "/api/admin/prompt", nil)
	req.Header.Set("Authorization", "Bearer "+generateTestJWT())
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}

	var resp map[string]string
	json.NewDecoder(rr.Body).Decode(&resp)
	if resp["prompt"] != "Test prompt content" {
		t.Errorf("expected 'Test prompt content', got %q", resp["prompt"])
	}
}

func TestHandleUpdatePrompt(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	pm := &mockPromptManager{prompt: "Original prompt"}
	server := NewAdminServer(db, orchestrator.NewCancellationRegistry(), testAdminToken, pm, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	// Valid update
	body := `{"prompt": "New custom prompt"}`
	req, _ := http.NewRequest("PUT", "/api/admin/prompt", bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer "+generateTestJWT())
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 on valid update, got %d", rr.Code)
	}

	if pm.prompt != "New custom prompt" {
		t.Errorf("expected prompt to be updated, got %q", pm.prompt)
	}

	// Test empty prompt
	bodyEmpty := `{"prompt": "   "}`
	req2, _ := http.NewRequest("PUT", "/api/admin/prompt", bytes.NewBufferString(bodyEmpty))
	req2.Header.Set("Authorization", "Bearer "+generateTestJWT())
	rr2 := httptest.NewRecorder()
	r.ServeHTTP(rr2, req2)

	if rr2.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for empty prompt, got %d", rr2.Code)
	}
}

func TestHandleTriggerSweep(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	// Seed a novel
	var novelID string
	err := db.QueryRowContext(context.Background(), `
		INSERT INTO novels (title_chinese, title_english, source_url) 
		VALUES ('Test', 'Test', 'http://test-sweep.com') RETURNING id
	`).Scan(&novelID)
	if err != nil {
		t.Fatalf("failed seeding novel: %v", err)
	}

	engine := newBlockingSweepEngine()
	defer close(engine.release)
	server := NewAdminServer(db, orchestrator.NewCancellationRegistry(), testAdminToken, nil, nil, sweeper.NewSweeperService(engine), nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	// Test valid trigger
	body := `{"depth": 10}`
	start := time.Now()
	req, _ := http.NewRequest("POST", "/api/admin/novels/"+novelID+"/sweep", bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer "+generateTestJWT())
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	elapsed := time.Since(start)

	if rr.Code != http.StatusAccepted {
		t.Errorf("expected 202 Accepted, got %d", rr.Code)
	}
	if elapsed >= 50*time.Millisecond {
		t.Fatalf("expected sweep endpoint to return immediately, took %v", elapsed)
	}

	var resp map[string]string
	json.NewDecoder(rr.Body).Decode(&resp)
	if resp["status"] != "sweep started in background" {
		t.Errorf("expected 'sweep started in background', got %q", resp["status"])
	}

	select {
	case <-engine.started:
	case <-time.After(200 * time.Millisecond):
		t.Fatal("expected background sweep to start")
	}

	rr2 := httptest.NewRecorder()
	req2, _ := http.NewRequest("POST", "/api/admin/novels/"+novelID+"/sweep", bytes.NewBufferString(body))
	req2.Header.Set("Authorization", "Bearer "+generateTestJWT())
	r.ServeHTTP(rr2, req2)

	if rr2.Code != http.StatusConflict {
		t.Errorf("expected 409 Conflict, got %d", rr2.Code)
	}
}
