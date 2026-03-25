package api

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const middlewareTestSecret = "middleware-test-secret"

func TestNewAuthMiddleware_MissingAuthorizationHeaderReturnsUnauthorized(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	nextCalled := false
	NewAuthMiddleware(middlewareTestSecret)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
	})).ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
	if nextCalled {
		t.Fatal("expected next handler not to be called")
	}
}

func TestNewAuthMiddleware_InvalidAuthSchemeReturnsUnauthorized(t *testing.T) {
	tokenString := createHMACTestToken(t, middlewareTestSecret, validMiddlewareClaims())

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "bearer "+tokenString)

	nextCalled := false
	NewAuthMiddleware(middlewareTestSecret)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
	})).ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
	if nextCalled {
		t.Fatal("expected next handler not to be called")
	}
}

func TestNewAuthMiddleware_EmptyBearerTokenReturnsUnauthorized(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer ")

	nextCalled := false
	NewAuthMiddleware(middlewareTestSecret)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
	})).ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
	if nextCalled {
		t.Fatal("expected next handler not to be called")
	}
}

func TestNewAuthMiddleware_WrongSecretReturnsUnauthorized(t *testing.T) {
	tokenString := createHMACTestToken(t, "different-secret", validMiddlewareClaims())

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+tokenString)

	nextCalled := false
	NewAuthMiddleware(middlewareTestSecret)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
	})).ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
	if nextCalled {
		t.Fatal("expected next handler not to be called")
	}
}

func TestNewAuthMiddleware_MalformedTokenReturnsUnauthorized(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer not-a-jwt")

	nextCalled := false
	NewAuthMiddleware(middlewareTestSecret)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
	})).ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
	if nextCalled {
		t.Fatal("expected next handler not to be called")
	}
}

func TestNewAuthMiddleware_InvalidSigningMethodReturnsUnauthorized(t *testing.T) {
	tokenString := createRSATestToken(t, validMiddlewareClaims())

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+tokenString)

	nextCalled := false
	NewAuthMiddleware(middlewareTestSecret)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
	})).ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
	if nextCalled {
		t.Fatal("expected next handler not to be called")
	}
}

func TestNewAuthMiddleware_ExpiredTokenReturnsUnauthorized(t *testing.T) {
	claims := validMiddlewareClaims()
	claims["exp"] = time.Now().Add(-time.Hour).Unix()

	tokenString := createHMACTestToken(t, middlewareTestSecret, claims)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+tokenString)

	nextCalled := false
	NewAuthMiddleware(middlewareTestSecret)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
	})).ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
	if nextCalled {
		t.Fatal("expected next handler not to be called")
	}
}

func TestNewAuthMiddleware_MissingUsernameReturnsUnauthorized(t *testing.T) {
	claims := validMiddlewareClaims()
	delete(claims, "username")

	tokenString := createHMACTestToken(t, middlewareTestSecret, claims)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+tokenString)

	nextCalled := false
	NewAuthMiddleware(middlewareTestSecret)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
	})).ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
	if nextCalled {
		t.Fatal("expected next handler not to be called")
	}
}

func TestNewAuthMiddleware_MissingRoleReturnsUnauthorized(t *testing.T) {
	claims := validMiddlewareClaims()
	delete(claims, "role")

	tokenString := createHMACTestToken(t, middlewareTestSecret, claims)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+tokenString)

	nextCalled := false
	NewAuthMiddleware(middlewareTestSecret)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
	})).ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
	if nextCalled {
		t.Fatal("expected next handler not to be called")
	}
}

func TestNewAuthMiddleware_ValidTokenSetsContextValuesAndCallsNext(t *testing.T) {
	tokenString := createHMACTestToken(t, middlewareTestSecret, validMiddlewareClaims())

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+tokenString)

	var username string
	var role string
	nextCalled := false

	NewAuthMiddleware(middlewareTestSecret)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
		username, _ = r.Context().Value(userContextKey).(string)
		role, _ = r.Context().Value(roleContextKey).(string)
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rr.Code)
	}
	if !nextCalled {
		t.Fatal("expected next handler to be called")
	}
	if username != "alice" {
		t.Fatalf("expected username alice, got %q", username)
	}
	if role != "admin" {
		t.Fatalf("expected role admin, got %q", role)
	}
}

func TestRequireRole_AdminWithNoRoleInContextReturnsUnauthorized(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	nextCalled := false
	RequireRole("admin")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
	})).ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
	if nextCalled {
		t.Fatal("expected next handler not to be called")
	}
}

func TestRequireRole_AdminWithDisallowedRoleReturnsForbidden(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), roleContextKey, "reader"))

	nextCalled := false
	RequireRole("admin")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
	})).ServeHTTP(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rr.Code)
	}
	if nextCalled {
		t.Fatal("expected next handler not to be called")
	}
}

func TestRequireRole_AdminOrEditorWithAllowedRoleSucceeds(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), roleContextKey, "editor"))

	nextCalled := false
	RequireRole("admin", "editor")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rr.Code)
	}
	if !nextCalled {
		t.Fatal("expected next handler to be called")
	}
}

func createHMACTestToken(t *testing.T, secret string, claims jwt.MapClaims) string {
	t.Helper()

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("failed to sign HMAC token: %v", err)
	}

	return tokenString
}

func createRSATestToken(t *testing.T, claims jwt.MapClaims) string {
	t.Helper()

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate RSA key: %v", err)
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tokenString, err := token.SignedString(privateKey)
	if err != nil {
		t.Fatalf("failed to sign RSA token: %v", err)
	}

	return tokenString
}

func validMiddlewareClaims() jwt.MapClaims {
	return jwt.MapClaims{
		"username": "alice",
		"role":     "admin",
		"exp":      time.Now().Add(time.Hour).Unix(),
	}
}
