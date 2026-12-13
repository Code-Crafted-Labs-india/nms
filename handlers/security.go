package handlers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"nms-middleware/db"
)

type sessionContextKey struct{}

type session struct {
	UserID      int64
	Actor       string
	Role        string
	Permissions []string
	CSRF        string
	SessionHash string
	ExpiresAt   time.Time
}

type tokenClaims struct {
	CSRF string `json:"csrf"`
	jwt.RegisteredClaims
}

type sessionUser struct {
	ID           int64
	Username     string
	PasswordHash string
	Role         string
	Permissions  []string
	IsActive     bool
}

type sessionResponse struct {
	CSRFToken   string   `json:"csrfToken"`
	Username    string   `json:"username"`
	Role        string   `json:"role"`
	Permissions []string `json:"permissions"`
}

type AuditRecorder func(context.Context, string, string, string, string, string, int) error

// SessionStore validates signed JWTs against the active database session so a
// second login revokes the first session and role changes take effect at once.
type SessionStore struct {
	database  *db.DB
	jwtSecret []byte
	ttl       time.Duration
	dummyHash string
	audit     AuditRecorder
}

func NewSessionStore(database *db.DB, jwtSecret string) (*SessionStore, error) {
	if database == nil || database.Pool == nil {
		return nil, errors.New("authentication database is required")
	}
	if len(jwtSecret) < 32 {
		return nil, errors.New("NMS_JWT_SECRET must contain at least 32 characters")
	}
	dummyHash, err := hashPassword("not-a-real-password-used-for-timing")
	if err != nil {
		return nil, fmt.Errorf("initialize password verifier: %w", err)
	}
	return &SessionStore{
		database:  database,
		jwtSecret: []byte(jwtSecret),
		ttl:       8 * time.Hour,
		dummyHash: dummyHash,
	}, nil
}

func (s *SessionStore) SetAuditRecorder(recorder AuditRecorder) {
	s.audit = recorder
}

func (s *SessionStore) recordAudit(actor, action, outcome, method, path string, status int) {
	if s.audit == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = s.audit(ctx, actor, action, outcome, method, path, status)
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func (s *SessionStore) HandleSession(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		s.login(w, r)
	case http.MethodGet:
		current, ok, err := s.current(r)
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "session service unavailable"})
			return
		}
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
			return
		}
		writeJSON(w, http.StatusOK, responseForSession(current))
	case http.MethodDelete:
		current, ok, err := s.current(r)
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "session service unavailable"})
			return
		}
		provided := r.Header.Get("X-CSRF-Token")
		if !ok || !sameOrigin(r) || subtle.ConstantTimeCompare([]byte(provided), []byte(current.CSRF)) != 1 {
			actor := "anonymous"
			if ok {
				actor = current.Actor
			}
			s.recordAudit(actor, "auth.logout", "failure", r.Method, r.URL.Path, http.StatusForbidden)
			jsonResponse(w, http.StatusForbidden, map[string]string{"error": "request verification failed"})
			return
		}
		if _, err := s.database.Pool.Exec(r.Context(), `
			DELETE FROM auth_sessions WHERE user_id=$1 AND session_hash=$2
		`, current.UserID, current.SessionHash); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not terminate session"})
			return
		}
		clearSessionCookie(w, r)
		s.recordAudit(current.Actor, "auth.logout", "success", r.Method, r.URL.Path, http.StatusNoContent)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Allow", "GET, POST, DELETE")
		jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (s *SessionStore) login(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		s.recordAudit("anonymous", "auth.login", "failure", r.Method, r.URL.Path, http.StatusForbidden)
		jsonResponse(w, http.StatusForbidden, map[string]string{"error": "origin rejected"})
		return
	}
	var credentials struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &credentials); err != nil {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	username, usernameErr := normalizeUsername(credentials.Username)
	if usernameErr != nil || len(credentials.Password) == 0 || len(credentials.Password) > passwordMaxBytes {
		_, _ = verifyPassword(s.dummyHash, credentials.Password)
		s.loginFailure(w, r)
		return
	}

	user, err := s.loadUser(r.Context(), username)
	if errors.Is(err, pgx.ErrNoRows) {
		_, _ = verifyPassword(s.dummyHash, credentials.Password)
		s.loginFailure(w, r)
		return
	}
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "authentication service unavailable"})
		return
	}
	matches, err := verifyPassword(user.PasswordHash, credentials.Password)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "stored password verifier is invalid"})
		return
	}
	if !matches || !user.IsActive {
		s.loginFailure(w, r)
		return
	}

	sessionID, err := randomToken()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not create session"})
		return
	}
	csrf, err := randomToken()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not create session"})
		return
	}
	expires := time.Now().Add(s.ttl)
	claims := tokenClaims{
		CSRF: csrf,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "nms",
			Subject:   strconv.FormatInt(user.ID, 10),
			Audience:  jwt.ClaimStrings{"nms-ui"},
			ExpiresAt: jwt.NewNumericDate(expires),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now().Add(-time.Second)),
			ID:        sessionID,
		},
	}
	tokenString, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.jwtSecret)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not create session"})
		return
	}
	sessionHash := hashSessionID(sessionID)
	if _, err := s.database.Pool.Exec(r.Context(), `
		INSERT INTO auth_sessions (user_id, session_hash, expires_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id) DO UPDATE
		SET session_hash=EXCLUDED.session_hash, expires_at=EXCLUDED.expires_at, created_at=NOW()
	`, user.ID, sessionHash, expires); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not create session"})
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieName(r), Value: tokenString, Path: "/", HttpOnly: true,
		Secure: isHTTPS(r), SameSite: http.SameSiteStrictMode,
		Expires: expires, MaxAge: int(s.ttl.Seconds()),
	})
	s.recordAudit(user.Username, "auth.login", "success", r.Method, r.URL.Path, http.StatusOK)
	writeJSON(w, http.StatusOK, sessionResponse{
		CSRFToken: csrf, Username: user.Username, Role: user.Role,
		Permissions: user.Permissions,
	})
}

func (s *SessionStore) loginFailure(w http.ResponseWriter, r *http.Request) {
	s.recordAudit("anonymous", "auth.login", "failure", r.Method, r.URL.Path, http.StatusUnauthorized)
	time.Sleep(250 * time.Millisecond)
	jsonResponse(w, http.StatusUnauthorized, map[string]string{"error": "invalid username or password"})
}

func (s *SessionStore) loadUser(ctx context.Context, username string) (sessionUser, error) {
	var user sessionUser
	err := s.database.Pool.QueryRow(ctx, `
		SELECT u.id, u.username, u.password_hash, u.is_active, r.slug,
		       COALESCE(array_agg(rp.permission_code ORDER BY rp.permission_code)
		         FILTER (WHERE rp.permission_code IS NOT NULL), ARRAY[]::TEXT[])
		FROM auth_users u
		JOIN auth_roles r ON r.id=u.role_id
		LEFT JOIN auth_role_permissions rp ON rp.role_id=r.id
		WHERE u.username=$1
		GROUP BY u.id, r.id
	`, username).Scan(&user.ID, &user.Username, &user.PasswordHash, &user.IsActive, &user.Role, &user.Permissions)
	return user, err
}

func (s *SessionStore) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current, ok, err := s.current(r)
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "authentication service unavailable"})
			return
		}
		if !ok {
			s.recordAudit("anonymous", "auth.request", "failure", r.Method, r.URL.Path, http.StatusUnauthorized)
			jsonResponse(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			provided := r.Header.Get("X-CSRF-Token")
			if !sameOrigin(r) || subtle.ConstantTimeCompare([]byte(provided), []byte(current.CSRF)) != 1 {
				s.recordAudit(current.Actor, "auth.csrf_rejected", "failure", r.Method, r.URL.Path, http.StatusForbidden)
				jsonResponse(w, http.StatusForbidden, map[string]string{"error": "request verification failed"})
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionContextKey{}, current)))
	})
}

func (s *SessionStore) RequirePermission(permission string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current, ok := r.Context().Value(sessionContextKey{}).(session)
		if !ok {
			jsonResponse(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
			return
		}
		if sessionHasPermission(current, permission) {
			next.ServeHTTP(w, r)
			return
		}
		jsonResponse(w, http.StatusForbidden, map[string]string{"error": "permission denied"})
	})
}

func sessionHasPermission(current session, permission string) bool {
	for _, granted := range current.Permissions {
		if granted == permission {
			return true
		}
	}
	return false
}

func (s *SessionStore) current(r *http.Request) (session, bool, error) {
	cookie, err := r.Cookie(cookieName(r))
	if err != nil || cookie.Value == "" {
		return session{}, false, nil
	}
	claims := &tokenClaims{}
	token, err := jwt.ParseWithClaims(cookie.Value, claims, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, errors.New("unexpected JWT signing method")
		}
		return s.jwtSecret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer("nms"), jwt.WithAudience("nms-ui"),
		jwt.WithExpirationRequired(), jwt.WithIssuedAt())
	if err != nil || token == nil || !token.Valid || claims.ID == "" || claims.CSRF == "" {
		return session{}, false, nil
	}
	userID, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || userID < 1 {
		return session{}, false, nil
	}
	sessionHash := hashSessionID(claims.ID)
	var current session
	current.UserID = userID
	current.SessionHash = sessionHash
	current.CSRF = claims.CSRF
	err = s.database.Pool.QueryRow(r.Context(), `
		SELECT u.username, r.slug, s.expires_at,
		       COALESCE(array_agg(rp.permission_code ORDER BY rp.permission_code)
		         FILTER (WHERE rp.permission_code IS NOT NULL), ARRAY[]::TEXT[])
		FROM auth_sessions s
		JOIN auth_users u ON u.id=s.user_id AND u.is_active=TRUE
		JOIN auth_roles r ON r.id=u.role_id
		LEFT JOIN auth_role_permissions rp ON rp.role_id=r.id
		WHERE s.user_id=$1 AND s.session_hash=$2 AND s.expires_at > NOW()
		GROUP BY u.id, r.id, s.expires_at
	`, userID, sessionHash).Scan(&current.Actor, &current.Role, &current.ExpiresAt, &current.Permissions)
	if errors.Is(err, pgx.ErrNoRows) {
		return session{}, false, nil
	}
	if err != nil {
		return session{}, false, err
	}
	return current, true, nil
}

func responseForSession(current session) sessionResponse {
	return sessionResponse{
		CSRFToken: current.CSRF, Username: current.Actor, Role: current.Role,
		Permissions: current.Permissions,
	}
}

func hashSessionID(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:])
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieName(r), Value: "", Path: "/", HttpOnly: true,
		Secure: isHTTPS(r), SameSite: http.SameSiteStrictMode, MaxAge: -1,
	})
}

func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	if r.Header.Get("Content-Type") != "application/json" {
		return errors.New("content type must be application/json")
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	var extra any
	if !errors.Is(decoder.Decode(&extra), io.EOF) {
		return errors.New("request body must contain a single JSON value")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	scheme := "http"
	if isHTTPS(r) {
		scheme = "https"
	}
	return strings.EqualFold(origin, scheme+"://"+r.Host)
}

func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func cookieName(r *http.Request) string {
	if isHTTPS(r) {
		return "__Host-nms_session"
	}
	return "nms_session_dev"
}
