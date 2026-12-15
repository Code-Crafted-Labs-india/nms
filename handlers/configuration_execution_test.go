package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"nms-middleware/credentialstore"
)

type executionTestRow struct {
	values []any
	err    error
}

func (r executionTestRow) Scan(destinations ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(destinations) != len(r.values) {
		return errors.New("unexpected scan destination count")
	}
	for i, destination := range destinations {
		target := reflect.ValueOf(destination).Elem()
		value := reflect.ValueOf(r.values[i])
		if !value.IsValid() {
			target.SetZero()
			continue
		}
		if value.Type().AssignableTo(target.Type()) {
			target.Set(value)
		} else if value.Type().ConvertibleTo(target.Type()) {
			target.Set(value.Convert(target.Type()))
		} else {
			return errors.New("unexpected scan value type")
		}
	}
	return nil
}

type executionTestDB struct {
	planValues   []any
	deviceValues []any
	queryCount   int
	execCount    int
	execStatus   []string
	claimRows    int64
	finalRows    int64
}

func (d *executionTestDB) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row {
	d.queryCount++
	if d.queryCount == 1 {
		return executionTestRow{values: d.planValues}
	}
	return executionTestRow{values: d.deviceValues}
}

func (d *executionTestDB) Exec(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	d.execCount++
	if strings.Contains(query, "SET status='running'") {
		return pgconn.NewCommandTag("UPDATE " + itoa64(d.claimRows)), nil
	}
	d.execStatus = append(d.execStatus, args[1].(string))
	return pgconn.NewCommandTag("UPDATE " + itoa64(d.finalRows)), nil
}

func itoa64(n int64) string {
	return strconv.FormatInt(n, 10)
}

type executionTestCredentials struct{}

func (executionTestCredentials) GetSSHCredentials(context.Context, int64) (credentialstore.SSHCredentials, error) {
	return credentialstore.SSHCredentials{
		Username: "test", Password: "test",
		HostKeyFingerprints: []string{"SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"},
	}, nil
}

type executionTestRunner struct {
	responses []string
	errors    map[int]error
	calls     [][]string
}

func (r *executionTestRunner) Run(_ context.Context, _ string, _ credentialstore.SSHCredentials, commands []string) (string, error) {
	call := len(r.calls)
	r.calls = append(r.calls, append([]string(nil), commands...))
	if err := r.errors[call]; err != nil {
		return "", err
	}
	if call >= len(r.responses) {
		return "", errors.New("unexpected SSH call")
	}
	return r.responses[call], nil
}

func TestConfigurationPlanExecutionHandlerVerifiesAndSavesCiscoVLAN(t *testing.T) {
	handler, database, runner := newConfigurationExecutionFixture(t, nil)
	response := executeTestRequest(handler, `{"confirm_hostname":"edge-01","confirm_operation":"create_vlan"}`)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"status":"verified"`) {
		t.Fatalf("response does not report verified: %s", response.Body.String())
	}
	if !reflect.DeepEqual(database.execStatus, []string{"verified"}) {
		t.Fatalf("persisted statuses = %v", database.execStatus)
	}
	if len(runner.calls) != 4 || !reflect.DeepEqual(runner.calls[3], []string{"write memory"}) {
		t.Fatalf("SSH command sequence = %v", runner.calls)
	}
}

func TestConfigurationPlanExecutionHandlerRejectsTamperedPlanAndHostname(t *testing.T) {
	handler, database, runner := newConfigurationExecutionFixture(t, nil)
	database.planValues[5] = []string{"configure terminal", "vlan 120", "name staff", "end", "reload"}
	response := executeTestRequest(handler, `{"confirm_hostname":"edge-01","confirm_operation":"create_vlan"}`)
	if response.Code != http.StatusConflict || len(runner.calls) != 0 || database.execCount != 0 {
		t.Fatalf("tampered plan status=%d SSH calls=%d DB writes=%d", response.Code, len(runner.calls), database.execCount)
	}

	handler, database, runner = newConfigurationExecutionFixture(t, nil)
	response = executeTestRequest(handler, `{"confirm_hostname":"other-switch","confirm_operation":"create_vlan"}`)
	if response.Code != http.StatusConflict || len(runner.calls) != 0 || database.execCount != 0 {
		t.Fatalf("wrong hostname status=%d SSH calls=%d DB writes=%d", response.Code, len(runner.calls), database.execCount)
	}

	handler, database, runner = newConfigurationExecutionFixture(t, nil)
	database.deviceValues[1] = "8.8.8.8"
	response = executeTestRequest(handler, `{"confirm_hostname":"edge-01","confirm_operation":"create_vlan"}`)
	if response.Code != http.StatusConflict || len(runner.calls) != 0 || database.execCount != 0 {
		t.Fatalf("public management IP status=%d SSH calls=%d DB writes=%d", response.Code, len(runner.calls), database.execCount)
	}
}

func TestConfigurationPlanExecutionHandlerRejectsConcurrentClaim(t *testing.T) {
	handler, database, runner := newConfigurationExecutionFixture(t, nil)
	database.claimRows = 0
	response := executeTestRequest(handler, `{"confirm_hostname":"edge-01","confirm_operation":"create_vlan"}`)
	if response.Code != http.StatusConflict || len(runner.calls) != 0 || database.execCount != 1 {
		t.Fatalf("status=%d SSH calls=%d DB writes=%d", response.Code, len(runner.calls), database.execCount)
	}
}

func TestConfigurationPlanExecutionHandlerRollsBackWhenVerificationFails(t *testing.T) {
	handler, database, runner := newConfigurationExecutionFixture(t, []string{
		"VLAN id 120 not found in current VLAN database",
		"Switch#",
		"120 wrong-name active",
		"Switch#",
		"VLAN id 120 not found in current VLAN database",
	})
	response := executeTestRequest(handler, `{"confirm_hostname":"edge-01","confirm_operation":"create_vlan"}`)
	if response.Code != http.StatusBadGateway || !strings.Contains(response.Body.String(), "compensating rollback") {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	if !reflect.DeepEqual(database.execStatus, []string{"rolled_back"}) {
		t.Fatalf("persisted statuses = %v", database.execStatus)
	}
	if !reflect.DeepEqual(runner.calls[3], []string{"configure terminal", "no vlan 120", "end", "write memory"}) {
		t.Fatalf("rollback commands = %v", runner.calls[3])
	}
}

func TestConfigurationPlanExecutionHandlerRecordsRollbackFailure(t *testing.T) {
	handler, database, runner := newConfigurationExecutionFixture(t, []string{
		"VLAN id 120 not found in current VLAN database",
		"Switch#",
		"120 wrong-name active",
	})
	runner.errors = map[int]error{3: errors.New("SSH disconnected")}
	response := executeTestRequest(handler, `{"confirm_hostname":"edge-01","confirm_operation":"create_vlan"}`)
	if response.Code != http.StatusBadGateway || !strings.Contains(response.Body.String(), "rollback failed") {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	if !reflect.DeepEqual(database.execStatus, []string{"rollback_failed"}) {
		t.Fatalf("persisted statuses = %v", database.execStatus)
	}
}

func newConfigurationExecutionFixture(t *testing.T, responses []string) (http.HandlerFunc, *executionTestDB, *executionTestRunner) {
	t.Helper()
	const vlanID = 120
	const vlanName = "staff"
	commands, parameters, err := renderConfigurationCommands(configurationPlanRequest{
		DeviceID: 7, Profile: ciscoC9200LVLANProfile,
		Operation: "create_vlan", VLANID: vlanID, VLANName: vlanName,
	})
	if err != nil {
		t.Fatal(err)
	}
	rawParameters, err := json.Marshal(parameters)
	if err != nil {
		t.Fatal(err)
	}
	database := &executionTestDB{
		planValues: []any{int64(44), int64(7), ciscoC9200LVLANProfile, "create_vlan", json.RawMessage(rawParameters), commands, "draft"},
		deviceValues: []any{
			"edge-01", "10.0.0.10", "C9200L-24P-4G",
			"Cisco IOS XE Software, Version 17.12.4, C9200L", "1.3.6.1.4.1.9.1.3000", "2026-03-06T12:00:00Z",
		},
		claimRows: 1, finalRows: 1,
	}
	if responses == nil {
		responses = []string{
			"VLAN id 120 not found in current VLAN database",
			"Switch#",
			"120 staff active",
			"Building configuration...\n[OK]",
		}
	}
	runner := &executionTestRunner{responses: responses, errors: map[int]error{}}
	return configurationPlanExecutionHandler(database, executionTestCredentials{}, runner), database, runner
}

func executeTestRequest(handler http.HandlerFunc, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/configuration/plans/44/execute", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.SetPathValue("id", "44")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
