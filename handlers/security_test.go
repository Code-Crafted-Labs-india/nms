package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"nms-middleware/db"
)

func TestNewSessionStoreRequiresDatabaseAndStrongSecret(t *testing.T) {
	if _, err := NewSessionStore(nil, "test-only-jwt-secret-with-32-characters"); err == nil {
		t.Fatal("expected a database requirement")
	}
	if _, err := NewSessionStore(&db.DB{Pool: &pgxpool.Pool{}}, "short"); err == nil {
		t.Fatal("expected a minimum JWT secret length requirement")
	}
}

func TestAuthenticationRequiresSession(t *testing.T) {
	protected := (&SessionStore{}).Authenticate(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	request := httptest.NewRequest(http.MethodGet, "http://console.local/api/v1/devices", nil)
	recorder := httptest.NewRecorder()
	protected.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated request returned %d, want %d", recorder.Code, http.StatusUnauthorized)
	}
}

func TestPermissionMiddlewareAllowsOnlyGrantedPermission(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler := (&SessionStore{}).RequirePermission("inventory.read", next)

	allowed := httptest.NewRequest(http.MethodGet, "http://console.local/api/v1/devices", nil)
	allowed = allowed.WithContext(context.WithValue(allowed.Context(), sessionContextKey{}, session{
		Permissions: []string{"inventory.read"},
	}))
	allowedRecorder := httptest.NewRecorder()
	handler.ServeHTTP(allowedRecorder, allowed)
	if allowedRecorder.Code != http.StatusNoContent {
		t.Fatalf("granted permission returned %d", allowedRecorder.Code)
	}

	denied := httptest.NewRequest(http.MethodGet, "http://console.local/api/v1/devices", nil)
	denied = denied.WithContext(context.WithValue(denied.Context(), sessionContextKey{}, session{
		Permissions: []string{"dashboard.read"},
	}))
	deniedRecorder := httptest.NewRecorder()
	handler.ServeHTTP(deniedRecorder, denied)
	if deniedRecorder.Code != http.StatusForbidden {
		t.Fatalf("ungranted permission returned %d", deniedRecorder.Code)
	}
}

func TestRejectsCrossOriginLogin(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "http://console.local/api/session", nil)
	request.Host = "console.local"
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://attacker.invalid")
	recorder := httptest.NewRecorder()
	(&SessionStore{}).HandleSession(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("cross-origin login returned %d", recorder.Code)
	}
}

func TestSecurityHeaders(t *testing.T) {
	handler := SecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://console.local/api/v1/dashboard", nil))

	for _, header := range []string{"Content-Security-Policy", "Cross-Origin-Opener-Policy", "X-Content-Type-Options", "X-Frame-Options", "Permissions-Policy"} {
		if recorder.Header().Get(header) == "" {
			t.Errorf("missing security header %s", header)
		}
	}
}
