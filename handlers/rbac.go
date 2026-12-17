package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"nms-middleware/db"
)

type Permission struct {
	Code        string `json:"code"`
	Description string `json:"description"`
}

var permissionCatalog = []Permission{
	{Code: "dashboard.read", Description: "Read dashboard, events, metrics, and topology"},
	{Code: "inventory.read", Description: "Read device inventory and device details"},
	{Code: "device_models.read", Description: "Read supported device models"},
	{Code: "devices.create", Description: "Create device inventory records"},
	{Code: "devices.update", Description: "Update device inventory records"},
	{Code: "devices.delete", Description: "Delete device inventory records"},
	{Code: "monitoring_mode.read", Description: "Read the current monitoring mode"},
	{Code: "monitoring_mode.manage", Description: "Change the global monitoring mode"},
	{Code: "alarms.resolve", Description: "Resolve active alarms"},
	{Code: "alarms.acknowledge", Description: "Acknowledge active alarms"},
	{Code: "alarms.suppress", Description: "Temporarily suppress active alarms"},
	{Code: "alarms.assign", Description: "Assign alarms to operators"},
	{Code: "alarms.maintenance.manage", Description: "Create and delete alarm maintenance windows"},
	{Code: "notifications.manage", Description: "Create notification policies and view delivery status"},
	{Code: "events.ingest", Description: "Ingest authenticated trap events"},
	{Code: "discovery.manage", Description: "Manage discovery rules and dynamic groups"},
	{Code: "reports.manage", Description: "Generate inventory and operational reports"},
	{Code: "dashboard.manage", Description: "Create and save operator dashboard layouts"},
	{Code: "firmware.manage", Description: "Manage approved firmware image metadata"},
	{Code: "flows.read", Description: "Read network flow analytics"},
	{Code: "flows.manage", Description: "Ingest network flow samples"},
	{Code: "audit.read", Description: "Read audit events"},
	{Code: "configuration.read", Description: "Read device identity and configuration drafts"},
	{Code: "configuration.draft.create", Description: "Create configuration drafts"},
	{Code: "configuration.templates.manage", Description: "Create, update, and delete switch configuration templates"},
	{Code: "configuration.plan.create", Description: "Generate configuration run plans from approved templates"},
	{Code: "configuration.execute", Description: "Execute a qualified and confirmed switch configuration plan"},
	{Code: "users.manage", Description: "Create, update, and disable user accounts"},
	{Code: "roles.manage", Description: "Create roles and assign application permissions"},
}

var roleSlugPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,31}$`)
var usernamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{2,63}$`)

func AvailablePermissions() []Permission {
	result := make([]Permission, len(permissionCatalog))
	copy(result, permissionCatalog)
	return result
}

// SeedRBAC creates the fixed permission catalog and protected built-in admin
// role. Custom roles can only receive permissions from this catalog.
func SeedRBAC(ctx context.Context, database *db.DB) error {
	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin RBAC seed: %w", err)
	}
	defer tx.Rollback(ctx)

	for _, permission := range permissionCatalog {
		if _, err := tx.Exec(ctx, `
			INSERT INTO auth_permissions (code, description)
			VALUES ($1, $2)
			ON CONFLICT (code) DO UPDATE SET description = EXCLUDED.description
		`, permission.Code, permission.Description); err != nil {
			return fmt.Errorf("seed permission %q: %w", permission.Code, err)
		}
	}

	var adminRoleID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO auth_roles (slug, description, is_system)
		VALUES ('admin', 'Full access to NMS administration and operations', TRUE)
		ON CONFLICT (slug) DO UPDATE SET is_system = TRUE
		RETURNING id
	`).Scan(&adminRoleID); err != nil {
		return fmt.Errorf("seed built-in admin role: %w", err)
	}
	for _, permission := range permissionCatalog {
		if _, err := tx.Exec(ctx, `
			INSERT INTO auth_role_permissions (role_id, permission_code)
			VALUES ($1, $2) ON CONFLICT DO NOTHING
		`, adminRoleID, permission.Code); err != nil {
			return fmt.Errorf("grant admin permission %q: %w", permission.Code, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit RBAC seed: %w", err)
	}
	return nil
}

// BootstrapAdmin creates the first local administrator. It refuses to run
// after any account exists so the command cannot silently create extra admins.
func BootstrapAdmin(ctx context.Context, database *db.DB, username, password string) error {
	username, err := normalizeUsername(username)
	if err != nil {
		return err
	}
	passwordHash, err := hashPassword(password)
	if err != nil {
		return err
	}
	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin administrator bootstrap: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `LOCK TABLE auth_users IN EXCLUSIVE MODE`); err != nil {
		return fmt.Errorf("lock administrator bootstrap: %w", err)
	}
	var userCount int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM auth_users`).Scan(&userCount); err != nil {
		return fmt.Errorf("check existing accounts: %w", err)
	}
	if userCount != 0 {
		return errors.New("administrator bootstrap is only available before the first account is created")
	}
	var roleID int64
	if err := tx.QueryRow(ctx, `SELECT id FROM auth_roles WHERE slug = 'admin' AND is_system = TRUE`).Scan(&roleID); err != nil {
		return fmt.Errorf("built-in admin role is unavailable: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO auth_users (username, password_hash, role_id)
		VALUES ($1, $2, $3)
	`, username, passwordHash, roleID); err != nil {
		return fmt.Errorf("create first administrator: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit administrator bootstrap: %w", err)
	}
	return nil
}

type roleView struct {
	ID          int64    `json:"id"`
	Slug        string   `json:"slug"`
	Description string   `json:"description"`
	IsSystem    bool     `json:"isSystem"`
	Permissions []string `json:"permissions"`
}

type roleRequest struct {
	Slug        string   `json:"slug"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
}

func PermissionsHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"permissions": AvailablePermissions()})
	}
}

func RolesHandler(database *db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			rows, err := database.Pool.Query(r.Context(), `
				SELECT r.id, r.slug, r.description, r.is_system,
				       COALESCE(array_agg(rp.permission_code ORDER BY rp.permission_code)
				         FILTER (WHERE rp.permission_code IS NOT NULL), ARRAY[]::TEXT[])
				FROM auth_roles r
				LEFT JOIN auth_role_permissions rp ON rp.role_id = r.id
				GROUP BY r.id ORDER BY r.slug
			`)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "roles unavailable"})
				return
			}
			defer rows.Close()
			roles := make([]roleView, 0)
			for rows.Next() {
				var role roleView
				if err := rows.Scan(&role.ID, &role.Slug, &role.Description, &role.IsSystem, &role.Permissions); err != nil {
					writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "roles unavailable"})
					return
				}
				roles = append(roles, role)
			}
			if err := rows.Err(); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "roles unavailable"})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"roles": roles})
		case http.MethodPost:
			var request roleRequest
			if err := decodeJSON(w, r, &request); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request payload"})
				return
			}
			request = normalizeRoleRequest(request)
			if err := validateRoleRequest(request); err != nil {
				writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
				return
			}
			role, err := createRole(r.Context(), database, request)
			if err != nil {
				writeRoleError(w, err)
				return
			}
			writeJSON(w, http.StatusCreated, map[string]any{"role": role})
		default:
			w.Header().Set("Allow", "GET, POST")
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
	}
}

func RoleHandler(database *db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id < 1 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid role id"})
			return
		}
		switch r.Method {
		case http.MethodPut:
			var request roleRequest
			if err := decodeJSON(w, r, &request); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request payload"})
				return
			}
			request = normalizeRoleRequest(request)
			if err := validateRoleRequest(request); err != nil {
				writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
				return
			}
			role, err := updateRole(r.Context(), database, id, request)
			if err != nil {
				writeRoleError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"role": role})
		case http.MethodDelete:
			if err := deleteRole(r.Context(), database, id); err != nil {
				writeRoleError(w, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			w.Header().Set("Allow", "PUT, DELETE")
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
	}
}

func normalizeRoleRequest(request roleRequest) roleRequest {
	request.Slug = strings.TrimSpace(request.Slug)
	request.Description = strings.TrimSpace(request.Description)
	return request
}

func validateRoleRequest(request roleRequest) error {
	request.Slug = strings.TrimSpace(request.Slug)
	if !roleSlugPattern.MatchString(request.Slug) {
		return errors.New("role slug must be 2-32 lowercase letters, numbers, underscores, or hyphens and start with a letter")
	}
	if request.Slug == "admin" {
		return errors.New("the built-in admin role cannot be created or changed")
	}
	if len(request.Description) > 256 {
		return errors.New("role description must be at most 256 characters")
	}
	if len(request.Permissions) == 0 {
		return errors.New("select at least one permission")
	}
	allowed := make(map[string]bool, len(permissionCatalog))
	for _, permission := range permissionCatalog {
		allowed[permission.Code] = true
	}
	seen := make(map[string]bool, len(request.Permissions))
	for _, permission := range request.Permissions {
		if !allowed[permission] {
			return fmt.Errorf("unsupported permission %q", permission)
		}
		if seen[permission] {
			return fmt.Errorf("duplicate permission %q", permission)
		}
		seen[permission] = true
	}
	return nil
}

func createRole(ctx context.Context, database *db.DB, request roleRequest) (roleView, error) {
	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		return roleView{}, fmt.Errorf("begin role creation: %w", err)
	}
	defer tx.Rollback(ctx)
	var role roleView
	err = tx.QueryRow(ctx, `
		INSERT INTO auth_roles (slug, description) VALUES ($1, $2)
		RETURNING id, slug, description, is_system
	`, request.Slug, strings.TrimSpace(request.Description)).Scan(&role.ID, &role.Slug, &role.Description, &role.IsSystem)
	if err != nil {
		return roleView{}, err
	}
	if err := replaceRolePermissions(ctx, tx, role.ID, request.Permissions); err != nil {
		return roleView{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return roleView{}, fmt.Errorf("commit role creation: %w", err)
	}
	role.Permissions = sortedCopy(request.Permissions)
	return role, nil
}

func updateRole(ctx context.Context, database *db.DB, id int64, request roleRequest) (roleView, error) {
	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		return roleView{}, fmt.Errorf("begin role update: %w", err)
	}
	defer tx.Rollback(ctx)
	var role roleView
	err = tx.QueryRow(ctx, `
		UPDATE auth_roles SET slug=$2, description=$3
		WHERE id=$1 AND is_system=FALSE
		RETURNING id, slug, description, is_system
	`, id, request.Slug, strings.TrimSpace(request.Description)).Scan(&role.ID, &role.Slug, &role.Description, &role.IsSystem)
	if errors.Is(err, pgx.ErrNoRows) {
		var exists bool
		if checkErr := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM auth_roles WHERE id=$1)`, id).Scan(&exists); checkErr != nil {
			return roleView{}, fmt.Errorf("check role existence: %w", checkErr)
		}
		if exists {
			return roleView{}, errProtectedRole
		}
		return roleView{}, pgx.ErrNoRows
	}
	if err != nil {
		return roleView{}, err
	}
	if err := replaceRolePermissions(ctx, tx, role.ID, request.Permissions); err != nil {
		return roleView{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return roleView{}, fmt.Errorf("commit role update: %w", err)
	}
	role.Permissions = sortedCopy(request.Permissions)
	return role, nil
}

func deleteRole(ctx context.Context, database *db.DB, id int64) error {
	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin role deletion: %w", err)
	}
	defer tx.Rollback(ctx)
	var isSystem bool
	err = tx.QueryRow(ctx, `SELECT is_system FROM auth_roles WHERE id=$1 FOR UPDATE`, id).Scan(&isSystem)
	if errors.Is(err, pgx.ErrNoRows) {
		return pgx.ErrNoRows
	}
	if err != nil {
		return fmt.Errorf("load role: %w", err)
	}
	if isSystem {
		return errProtectedRole
	}
	var assigned int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM auth_users WHERE role_id=$1`, id).Scan(&assigned); err != nil {
		return fmt.Errorf("check role assignments: %w", err)
	}
	if assigned != 0 {
		return errRoleInUse
	}
	if _, err := tx.Exec(ctx, `DELETE FROM auth_roles WHERE id=$1`, id); err != nil {
		return fmt.Errorf("delete role: %w", err)
	}
	return tx.Commit(ctx)
}

func replaceRolePermissions(ctx context.Context, tx pgx.Tx, roleID int64, permissions []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM auth_role_permissions WHERE role_id=$1`, roleID); err != nil {
		return fmt.Errorf("remove existing role permissions: %w", err)
	}
	for _, permission := range permissions {
		if _, err := tx.Exec(ctx, `
			INSERT INTO auth_role_permissions (role_id, permission_code) VALUES ($1, $2)
		`, roleID, permission); err != nil {
			return fmt.Errorf("assign role permission %q: %w", permission, err)
		}
	}
	return nil
}

type userView struct {
	ID        int64     `json:"id"`
	Username  string    `json:"username"`
	RoleID    int64     `json:"roleId"`
	Role      string    `json:"role"`
	IsActive  bool      `json:"isActive"`
	CreatedAt time.Time `json:"createdAt"`
}

type userCreateRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	RoleID   int64  `json:"roleId"`
}

type userUpdateRequest struct {
	RoleID   *int64  `json:"roleId"`
	IsActive *bool   `json:"isActive"`
	Password *string `json:"password"`
}

func UsersHandler(database *db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			rows, err := database.Pool.Query(r.Context(), `
				SELECT u.id, u.username, u.role_id, r.slug, u.is_active, u.created_at
				FROM auth_users u JOIN auth_roles r ON r.id=u.role_id
				ORDER BY u.username
			`)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "users unavailable"})
				return
			}
			defer rows.Close()
			users := make([]userView, 0)
			for rows.Next() {
				var user userView
				if err := rows.Scan(&user.ID, &user.Username, &user.RoleID, &user.Role, &user.IsActive, &user.CreatedAt); err != nil {
					writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "users unavailable"})
					return
				}
				users = append(users, user)
			}
			if err := rows.Err(); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "users unavailable"})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"users": users})
		case http.MethodPost:
			current, ok := r.Context().Value(sessionContextKey{}).(session)
			if !ok || !sessionHasPermission(current, "roles.manage") {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "role assignment requires roles.manage"})
				return
			}
			var request userCreateRequest
			if err := decodeJSON(w, r, &request); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request payload"})
				return
			}
			username, err := normalizeUsername(request.Username)
			if err != nil {
				writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
				return
			}
			passwordHash, err := hashPassword(request.Password)
			if err != nil {
				writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
				return
			}
			if request.RoleID < 1 {
				writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "select a valid role"})
				return
			}
			var roleExists bool
			if err := database.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM auth_roles WHERE id=$1)`, request.RoleID).Scan(&roleExists); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not validate selected role"})
				return
			}
			if !roleExists {
				writeUserError(w, errRoleNotFound)
				return
			}
			var user userView
			err = database.Pool.QueryRow(r.Context(), `
				INSERT INTO auth_users (username, password_hash, role_id)
				VALUES ($1, $2, $3)
				RETURNING id, username, role_id,
				          (SELECT slug FROM auth_roles WHERE id=role_id), is_active, created_at
			`, username, passwordHash, request.RoleID).Scan(&user.ID, &user.Username, &user.RoleID, &user.Role, &user.IsActive, &user.CreatedAt)
			if err != nil {
				writeUserError(w, err)
				return
			}
			writeJSON(w, http.StatusCreated, map[string]any{"user": user})
		default:
			w.Header().Set("Allow", "GET, POST")
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
	}
}

func UserHandler(database *db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			w.Header().Set("Allow", "PUT")
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id < 1 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid user id"})
			return
		}
		var request userUpdateRequest
		if err := decodeJSON(w, r, &request); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request payload"})
			return
		}
		if request.RoleID == nil && request.IsActive == nil && request.Password == nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "provide a role, status, or password update"})
			return
		}
		if request.RoleID != nil && *request.RoleID < 1 {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "select a valid role"})
			return
		}
		if request.RoleID != nil {
			current, ok := r.Context().Value(sessionContextKey{}).(session)
			if !ok || !sessionHasPermission(current, "roles.manage") {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "role assignment requires roles.manage"})
				return
			}
		}
		var passwordHash *string
		if request.Password != nil {
			hash, err := hashPassword(*request.Password)
			if err != nil {
				writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
				return
			}
			passwordHash = &hash
		}
		current, ok := r.Context().Value(sessionContextKey{}).(session)
		if ok && current.UserID == id && (request.RoleID != nil || request.IsActive != nil) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "cannot change your own role or active status"})
			return
		}
		user, err := updateUser(r.Context(), database, id, request, passwordHash)
		if err != nil {
			writeUserError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"user": user})
	}
}

func updateUser(ctx context.Context, database *db.DB, id int64, request userUpdateRequest, passwordHash *string) (userView, error) {
	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		return userView{}, fmt.Errorf("begin user update: %w", err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(1426917703)`); err != nil {
		return userView{}, fmt.Errorf("lock administrator update: %w", err)
	}
	var oldRoleID int64
	var oldActive bool
	if err := tx.QueryRow(ctx, `SELECT role_id, is_active FROM auth_users WHERE id=$1 FOR UPDATE`, id).Scan(&oldRoleID, &oldActive); err != nil {
		return userView{}, err
	}
	newRoleID := oldRoleID
	if request.RoleID != nil {
		newRoleID = *request.RoleID
		var roleExists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM auth_roles WHERE id=$1)`, newRoleID).Scan(&roleExists); err != nil {
			return userView{}, fmt.Errorf("validate user role: %w", err)
		}
		if !roleExists {
			return userView{}, errRoleNotFound
		}
	}
	newActive := oldActive
	if request.IsActive != nil {
		newActive = *request.IsActive
	}
	var adminRoleID int64
	if err := tx.QueryRow(ctx, `SELECT id FROM auth_roles WHERE slug='admin' AND is_system=TRUE`).Scan(&adminRoleID); err != nil {
		return userView{}, fmt.Errorf("load built-in admin role: %w", err)
	}
	if oldActive && oldRoleID == adminRoleID && (!newActive || newRoleID != adminRoleID) {
		var otherAdmins int
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*) FROM auth_users
			WHERE is_active=TRUE AND role_id=$1 AND id<>$2
		`, adminRoleID, id).Scan(&otherAdmins); err != nil {
			return userView{}, fmt.Errorf("check remaining administrators: %w", err)
		}
		if otherAdmins == 0 {
			return userView{}, errLastAdministrator
		}
	}
	_, err = tx.Exec(ctx, `
		UPDATE auth_users
		SET role_id=$2, is_active=$3,
		    password_hash=COALESCE($4, password_hash), updated_at=NOW()
		WHERE id=$1
	`, id, newRoleID, newActive, passwordHash)
	if err != nil {
		return userView{}, fmt.Errorf("update user: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM auth_sessions WHERE user_id=$1`, id); err != nil {
		return userView{}, fmt.Errorf("revoke updated user's session: %w", err)
	}
	var user userView
	err = tx.QueryRow(ctx, `
		SELECT u.id, u.username, u.role_id, r.slug, u.is_active, u.created_at
		FROM auth_users u JOIN auth_roles r ON r.id=u.role_id WHERE u.id=$1
	`, id).Scan(&user.ID, &user.Username, &user.RoleID, &user.Role, &user.IsActive, &user.CreatedAt)
	if err != nil {
		return userView{}, fmt.Errorf("read updated user: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return userView{}, fmt.Errorf("commit user update: %w", err)
	}
	return user, nil
}

func normalizeUsername(username string) (string, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	if !usernamePattern.MatchString(username) {
		return "", errors.New("username must be 3-64 characters using letters, numbers, dot, underscore, or hyphen")
	}
	return username, nil
}

func sortedCopy(values []string) []string {
	result := append([]string(nil), values...)
	sort.Strings(result)
	return result
}

var (
	errProtectedRole     = errors.New("the built-in admin role cannot be changed or deleted")
	errRoleInUse         = errors.New("role is assigned to users and cannot be deleted")
	errRoleNotFound      = errors.New("role not found")
	errLastAdministrator = errors.New("cannot disable or demote the last active administrator")
)

func writeRoleError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows), errors.Is(err, errRoleNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "role not found"})
	case errors.Is(err, errProtectedRole), errors.Is(err, errRoleInUse):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	default:
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "a role with that slug already exists"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "role operation failed"})
	}
}

func writeUserError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
	case errors.Is(err, errRoleNotFound):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "selected role does not exist"})
	case errors.Is(err, errLastAdministrator):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	default:
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "a user with that username already exists"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "user operation failed"})
	}
}
