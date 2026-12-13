package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"nms-middleware/db"
)

func TestCreatingUserRequiresRoleManagementPermission(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/users", strings.NewReader(`{"username":"operator1","password":"long-enough-password","roleId":1}`))
	request.Header.Set("Content-Type", "application/json")
	request = request.WithContext(context.WithValue(request.Context(), sessionContextKey{}, session{
		Permissions: []string{"users.manage"},
	}))
	recorder := httptest.NewRecorder()
	UsersHandler(&db.DB{}).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("user creation without roles.manage returned %d", recorder.Code)
	}
}

func TestChangingUserRoleRequiresRoleManagementPermission(t *testing.T) {
	request := httptest.NewRequest(http.MethodPut, "/api/v1/users/2", strings.NewReader(`{"roleId":1}`))
	request.Header.Set("Content-Type", "application/json")
	request.SetPathValue("id", "2")
	request = request.WithContext(context.WithValue(request.Context(), sessionContextKey{}, session{
		Permissions: []string{"users.manage"},
	}))
	recorder := httptest.NewRecorder()
	UserHandler(&db.DB{}).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("role update without roles.manage returned %d", recorder.Code)
	}
}
