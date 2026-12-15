package handlers

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestValidateConfigurationTemplateRequest(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*configurationTemplateRequest)
		wantErr string
	}{
		{name: "accepts vendor-specific commands", mutate: func(r *configurationTemplateRequest) {}},
		{name: "rejects empty name", mutate: func(r *configurationTemplateRequest) { r.Name = " " }, wantErr: "template name"},
		{name: "rejects missing device identity", mutate: func(r *configurationTemplateRequest) { r.Model = "" }, wantErr: "model is required"},
		{name: "rejects malformed profile", mutate: func(r *configurationTemplateRequest) { r.Profile = "bad profile" }, wantErr: "profile"},
		{name: "rejects empty command", mutate: func(r *configurationTemplateRequest) { r.Commands = []string{"show version", " "} }, wantErr: "command 2"},
		{name: "rejects command containing newline", mutate: func(r *configurationTemplateRequest) { r.Commands = []string{"show version\nreload"} }, wantErr: "one non-empty line"},
		{name: "rejects malformed variable token", mutate: func(r *configurationTemplateRequest) { r.Commands = []string{"interface {{PORT}"} }, wantErr: "invalid template variable"},
		{name: "rejects more than one hundred commands", mutate: func(r *configurationTemplateRequest) { r.Commands = make([]string, 101) }, wantErr: "between 1 and 100"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := configurationTemplateRequest{
				Name: "  Access switch baseline  ", Vendor: "Vendor X", Model: "Model-X",
				OSFamily: "Network OS", OSVersion: "5.4.2", Profile: "vendor-x@5.4.2",
				Commands: []string{" configure terminal ", "show version"},
			}
			tt.mutate(&request)
			err := validateConfigurationTemplateRequest(&request)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected validation error: %v", err)
				}
				if request.Name != "Access switch baseline" || request.Commands[0] != "configure terminal" {
					t.Fatalf("request was not normalized: %#v", request)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("validation error = %v, want text %q", err, tt.wantErr)
			}
		})
	}
}

func TestConfigurationTemplatesHandlerRejectsInvalidRequests(t *testing.T) {
	tests := []struct {
		name    string
		method  string
		body    string
		want    int
		wantErr string
	}{
		{name: "unsupported method", method: http.MethodPatch, want: http.StatusMethodNotAllowed, wantErr: "method not allowed"},
		{name: "invalid JSON", method: http.MethodPost, body: "{", want: http.StatusBadRequest, wantErr: "invalid request payload"},
		{name: "invalid template name", method: http.MethodPost, body: `{"name":"invalid$name"}`, want: http.StatusUnprocessableEntity, wantErr: "template name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			database := &fakeConfigurationQueries{}
			request, recorder := configurationHTTPRequest(tt.method, tt.body)
			configurationTemplatesHandler(database).ServeHTTP(recorder, request)
			if recorder.Code != tt.want || !strings.Contains(recorder.Body.String(), tt.wantErr) {
				t.Fatalf("response = %d %s, want %d containing %q", recorder.Code, recorder.Body.String(), tt.want, tt.wantErr)
			}
			if database.rowCalls+database.queryCalls != 0 {
				t.Fatalf("invalid request reached the database: %#v", database)
			}
		})
	}
}

func TestConfigurationTemplatesHandlerCreateRecordsActor(t *testing.T) {
	database := &fakeConfigurationQueries{rowResults: []fakeConfigurationRowResult{{
		values: []any{
			int64(9), "Access switch baseline", "Vendor X", "Model-X", "Network OS",
			"5.4.2", "vendor-x@5.4.2", "", []string{"configure terminal"},
			"network-operator", "network-operator", "2026-12-15T12:00:00Z",
			"2026-12-15T12:00:00Z",
		},
	}}}
	body := `{"name":"Access switch baseline","vendor":"Vendor X","model":"Model-X","os_family":"Network OS","os_version":"5.4.2","profile":"vendor-x@5.4.2","commands":["configure terminal"]}`
	request, recorder := configurationHTTPRequest(http.MethodPost, body)
	request = request.WithContext(context.WithValue(request.Context(), sessionContextKey{}, session{Actor: "network-operator"}))
	configurationTemplatesHandler(database).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d: %s", recorder.Code, http.StatusCreated, recorder.Body.String())
	}
	if len(database.lastRowArgs) != 9 || database.lastRowArgs[8] != "network-operator" {
		t.Fatalf("template insert omitted actor: %#v", database.lastRowArgs)
	}
}

func TestConfigurationTemplatePlanRequiresExactDeviceModelAndVersion(t *testing.T) {
	templateRow := []any{
		int64(5), "Access switch baseline", "Vendor X", "Model-X", "Network OS",
		"5.4.2", "vendor-x@5.4.2", "", []string{"configure terminal"},
		"operator", "operator", "created", "updated",
	}
	tests := []struct {
		name       string
		identity   fakeConfigurationRowResult
		wantStatus int
		wantInsert bool
	}{
		{
			name:       "model mismatch",
			identity:   fakeConfigurationRowResult{values: []any{"edge-1", "Other-Model", "ExampleOS version 5.4.2", "", "observed"}},
			wantStatus: http.StatusConflict,
		},
		{
			name:       "firmware mismatch",
			identity:   fakeConfigurationRowResult{values: []any{"edge-1", "Model-X", "ExampleOS version 5.4.3", "", "observed"}},
			wantStatus: http.StatusConflict,
		},
		{
			name:       "exact model and firmware creates a draft plan",
			identity:   fakeConfigurationRowResult{values: []any{"edge-1", "Model-X", "ExampleOS version 5.4.2", "", "observed"}},
			wantStatus: http.StatusCreated,
			wantInsert: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			database := &fakeConfigurationQueries{rowResults: []fakeConfigurationRowResult{
				{values: templateRow}, tt.identity,
			}}
			if tt.wantInsert {
				database.rowResults = append(database.rowResults, fakeConfigurationRowResult{values: []any{int64(44)}})
			}
			request, recorder := configurationHTTPRequest(http.MethodPost, `{"device_id":7}`)
			request.SetPathValue("id", "5")
			configurationTemplatePlanHandler(database).ServeHTTP(recorder, request)
			if recorder.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d: %s", recorder.Code, tt.wantStatus, recorder.Body.String())
			}
			if tt.wantInsert {
				if database.rowCalls != 3 || database.lastRowArgs[0] != 7 || database.lastRowArgs[1] != "vendor-x@5.4.2" {
					t.Fatalf("unexpected run-plan insert: calls=%d args=%#v", database.rowCalls, database.lastRowArgs)
				}
				if !strings.Contains(recorder.Body.String(), "No commands were sent") {
					t.Fatalf("response did not disclose draft-only behavior: %s", recorder.Body.String())
				}
			} else if database.rowCalls != 2 {
				t.Fatalf("mismatched target unexpectedly reached plan insert: calls=%d", database.rowCalls)
			}
		})
	}
}

func TestRenderConfigurationTemplateCommands(t *testing.T) {
	tests := []struct {
		name    string
		values  map[string]string
		want    []string
		wantErr string
	}{
		{
			name:   "substitutes all declared values",
			values: map[string]string{"PORT": "GigabitEthernet1/0/1", "VLAN_ID": "10"},
			want:   []string{"interface GigabitEthernet1/0/1", "switchport access vlan 10"},
		},
		{name: "rejects missing value", values: map[string]string{"PORT": "eth1"}, wantErr: "provide a value for template variable VLAN_ID"},
		{name: "rejects command separators", values: map[string]string{"PORT": "eth1;reload", "VLAN_ID": "10"}, wantErr: "value for PORT"},
		{name: "rejects unrecognized value", values: map[string]string{"PORT": "eth1", "VLAN_ID": "10", "EXTRA": "x"}, wantErr: "unrecognized"},
	}
	commands := []string{"interface {{PORT}}", "switchport access vlan {{VLAN_ID}}"}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := renderConfigurationTemplateCommands(commands, tt.values)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want text %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("rendered commands = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestConfigurationTemplatePlanSubstitutesSafeVariableValues(t *testing.T) {
	templateRow := []any{
		int64(5), "Port VLAN", "Vendor X", "Model-X", "Network OS",
		"5.4.2", "vendor-x@5.4.2", "", []string{"interface {{PORT}}", "switchport access vlan {{VLAN_ID}}"},
		"operator", "operator", "created", "updated",
	}
	database := &fakeConfigurationQueries{rowResults: []fakeConfigurationRowResult{
		{values: templateRow},
		{values: []any{"edge-1", "Model-X", "ExampleOS version 5.4.2", "", "observed"}},
		{values: []any{int64(44)}},
	}}
	body := `{"device_id":7,"variables":{"PORT":"GigabitEthernet1/0/1","VLAN_ID":"10"}}`
	request, recorder := configurationHTTPRequest(http.MethodPost, body)
	request.SetPathValue("id", "5")
	configurationTemplatePlanHandler(database).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d: %s", recorder.Code, http.StatusCreated, recorder.Body.String())
	}
	want := []string{"interface GigabitEthernet1/0/1", "switchport access vlan 10"}
	if !reflect.DeepEqual(database.lastRowArgs[3], want) {
		t.Fatalf("stored plan commands = %#v, want %#v", database.lastRowArgs[3], want)
	}
}

func TestConfigurationTemplatesHandlerDeleteOutcomes(t *testing.T) {
	tests := []struct {
		name       string
		affected   int64
		execErr    error
		wantStatus int
	}{
		{name: "deleted", affected: 1, wantStatus: http.StatusNoContent},
		{name: "not found", wantStatus: http.StatusNotFound},
		{name: "database error", execErr: errors.New("delete unavailable"), wantStatus: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			database := &fakeConfigurationQueries{affected: tt.affected, execErr: tt.execErr}
			request, recorder := configurationHTTPRequest(http.MethodDelete, "")
			request.SetPathValue("id", "12")
			configurationTemplatesHandler(database).ServeHTTP(recorder, request)
			if recorder.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d: %s", recorder.Code, tt.wantStatus, recorder.Body.String())
			}
		})
	}
}

func TestConfigurationTemplatePlanRejectsMissingDeviceBeforeDatabase(t *testing.T) {
	database := &fakeConfigurationQueries{}
	request, recorder := configurationHTTPRequest(http.MethodPost, `{"device_id":0}`)
	request.SetPathValue("id", "1")
	configurationTemplatePlanHandler(database).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnprocessableEntity || database.rowCalls != 0 {
		t.Fatalf("response = %d, DB calls = %d; expected validation failure without DB access", recorder.Code, database.rowCalls)
	}
}

func TestReadConfigurationTemplateDatabaseError(t *testing.T) {
	database := &fakeConfigurationQueries{rowResults: []fakeConfigurationRowResult{{err: errors.New("query failed")}}}
	if _, err := readConfigurationTemplate(context.Background(), database, 1); err == nil {
		t.Fatal("expected query error")
	}
	if _, err := readConfigurationTemplate(context.Background(), &fakeConfigurationQueries{rowResults: []fakeConfigurationRowResult{{err: pgx.ErrNoRows}}}, 1); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("not-found error = %v, want pgx.ErrNoRows", err)
	}
}
