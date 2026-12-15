package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"nms-middleware/credentialstore"
	"nms-middleware/db"
)

const ciscoC9200LVLANProfile = "cisco-c9200l-iosxe@17.12.4"

type configurationExecutionQueries interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

type configurationCommandRunner interface {
	Run(context.Context, string, credentialstore.SSHCredentials, []string) (string, error)
}

type configurationPlanExecutionRequest struct {
	ConfirmHostname  string `json:"confirm_hostname"`
	ConfirmOperation string `json:"confirm_operation"`
}

type executableConfigurationPlan struct {
	ID         int64
	DeviceID   int64
	Profile    string
	Operation  string
	Parameters json.RawMessage
	Commands   []string
	Status     string
}

type executableConfigurationDevice struct {
	Hostname   string
	IPAddress  string
	DeviceType string
	SysDescr   string
	SysObject  string
	ObservedAt string
}

func ConfigurationPlanExecutionHandler(
	database *db.DB,
	credentials credentialstore.SSHCredentialProvider,
	runner configurationCommandRunner,
) http.HandlerFunc {
	return configurationPlanExecutionHandler(database.Pool, credentials, runner)
}

func configurationPlanExecutionHandler(
	database configurationExecutionQueries,
	credentials credentialstore.SSHCredentialProvider,
	runner configurationCommandRunner,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if setupCORS(w, r) {
			return
		}
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		if credentials == nil || runner == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"error": "configuration execution requires the OpenBao credential provider and SSH transport",
			})
			return
		}
		planID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || planID < 1 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid configuration plan id"})
			return
		}
		var request configurationPlanExecutionRequest
		if err := decodeJSON(w, r, &request); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request payload"})
			return
		}
		if request.ConfirmOperation == "" || strings.TrimSpace(request.ConfirmHostname) == "" {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{
				"error": "confirm the target hostname and operation",
			})
			return
		}

		plan, err := readExecutableConfigurationPlan(r.Context(), database, planID)
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "configuration plan not found"})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not load configuration plan"})
			return
		}
		if plan.Status != "draft" {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "only a draft configuration plan can be executed"})
			return
		}
		if plan.Profile != ciscoC9200LVLANProfile ||
			(plan.Operation != "create_vlan" && plan.Operation != "template_run") {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{
				"error": "live execution is currently limited to the Cisco Catalyst 9200L IOS XE 17.12.4 VLAN-create strategy",
			})
			return
		}
		if request.ConfirmOperation != plan.Operation {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "confirmed operation does not match the saved plan"})
			return
		}
		vlanID, vlanName, err := executableCiscoVLANParameters(plan)
		if err != nil {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "saved commands do not match the registered device strategy"})
			return
		}

		device, err := readExecutableConfigurationDevice(r.Context(), database, plan.DeviceID)
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "device is not monitored or does not have fresh SNMP identity"})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not validate the current device identity"})
			return
		}
		if request.ConfirmHostname != device.Hostname {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "confirmed hostname does not match the selected device"})
			return
		}
		identity := deviceIdentity{
			Hostname: device.Hostname, DeviceType: device.DeviceType,
			SysDescr: device.SysDescr, SysObject: device.SysObject, ObservedAt: device.ObservedAt,
		}
		detection := detectConfigurationOS(identity)
		if detection.Status != "supported" || detection.Profile != plan.Profile {
			writeJSON(w, http.StatusConflict, map[string]any{
				"error":       "current device identity does not match the qualified configuration profile",
				"osDetection": detection,
			})
			return
		}
		hostIP := net.ParseIP(device.IPAddress)
		if hostIP == nil || !hostIP.IsPrivate() {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "switch writes are restricted to private management addresses"})
			return
		}
		sshCredentials, err := credentials.GetSSHCredentials(r.Context(), plan.DeviceID)
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "device SSH credentials are unavailable"})
			return
		}
		actor := configurationActor(r)
		tag, err := database.Exec(r.Context(), `
			UPDATE configuration_changes
			SET status='running', execution_started_at=NOW(), execution_error=''
			WHERE id=$1 AND status='draft'`, plan.ID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not claim configuration plan for execution"})
			return
		}
		if tag.RowsAffected() != 1 {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "configuration plan is already being executed or is no longer a draft"})
			return
		}

		address := net.JoinHostPort(hostIP.String(), "22")
		executionContext, cancelExecution := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Minute)
		defer cancelExecution()
		executionErr := executeCiscoVLANChange(executionContext, runner, address, sshCredentials, vlanID, vlanName, plan.Commands)
		if executionErr != nil {
			status, publicError := "failed", "configuration change failed; inspect the switch and its audit record before retrying"
			if errors.Is(executionErr, errConfigurationRollbackFailed) {
				status, publicError = "rollback_failed", "configuration change and automatic rollback failed; inspect the switch immediately"
			} else if errors.Is(executionErr, errConfigurationRolledBack) {
				status, publicError = "rolled_back", "configuration verification failed; the VLAN was removed by the compensating rollback"
			}
			if err := finishConfigurationExecution(r.Context(), database, plan.ID, status, executionErr.Error()); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "configuration execution failed and its final status could not be recorded"})
				return
			}
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": publicError})
			return
		}
		if err := finishConfigurationExecution(r.Context(), database, plan.ID, "verified", ""); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "change was verified but its final status could not be recorded"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id": plan.ID, "hostname": device.Hostname, "status": "verified",
			"message":     "VLAN creation was verified and saved to startup configuration.",
			"executed_by": actor,
		})
	}
}

var (
	ciscoVLANMissingPrefix         = regexp.MustCompile(`(?i)\bVLAN (?:id )?`)
	ciscoVLANNotFound              = regexp.MustCompile(`(?i)\bnot found\b`)
	errConfigurationRolledBack     = errors.New("configuration change rolled back")
	errConfigurationRollbackFailed = errors.New("configuration rollback failed")
)

func executeCiscoVLANChange(
	ctx context.Context,
	runner configurationCommandRunner,
	address string,
	credentials credentialstore.SSHCredentials,
	vlanID int,
	vlanName string,
	commands []string,
) error {
	precheck, err := runner.Run(ctx, address, credentials, []string{fmt.Sprintf("show vlan id %d", vlanID)})
	if err != nil {
		return fmt.Errorf("VLAN precheck SSH request failed")
	}
	if !ciscoVLANAbsent(precheck, vlanID) {
		return errors.New("VLAN precheck did not prove the VLAN is absent; no write was sent")
	}

	if _, err := runner.Run(ctx, address, credentials, commands); err != nil {
		return rollbackCiscoVLAN(ctx, runner, address, credentials, vlanID, err)
	}
	verification, err := runner.Run(ctx, address, credentials, []string{fmt.Sprintf("show vlan id %d", vlanID)})
	if err != nil || !ciscoVLANExists(verification, vlanID, vlanName) {
		return rollbackCiscoVLAN(ctx, runner, address, credentials, vlanID, errors.New("VLAN verification did not match the requested ID and name"))
	}
	if _, err := runner.Run(ctx, address, credentials, []string{"write memory"}); err != nil {
		return rollbackCiscoVLAN(ctx, runner, address, credentials, vlanID, errors.New("saving startup configuration failed"))
	}
	return nil
}

func ciscoVLANExists(output string, vlanID int, vlanName string) bool {
	pattern := regexp.MustCompile(fmt.Sprintf(`(?m)^\s*%d\s+%s\s+active\b`, vlanID, regexp.QuoteMeta(vlanName)))
	return pattern.MatchString(output)
}

func ciscoVLANAbsent(output string, vlanID int) bool {
	match := ciscoVLANMissingPrefix.FindStringIndex(output)
	if match == nil {
		return false
	}
	remaining := strings.TrimSpace(output[match[1]:])
	return strings.HasPrefix(remaining, strconv.Itoa(vlanID)) &&
		ciscoVLANNotFound.MatchString(remaining)
}

func executableCiscoVLANParameters(plan executableConfigurationPlan) (int, string, error) {
	if plan.Operation == "create_vlan" {
		var parameters struct {
			VLANID   int    `json:"vlan_id"`
			VLANName string `json:"vlan_name"`
		}
		if err := json.Unmarshal(plan.Parameters, &parameters); err != nil {
			return 0, "", err
		}
		expected, _, err := renderConfigurationCommands(configurationPlanRequest{
			DeviceID: int(plan.DeviceID), Profile: plan.Profile, Operation: plan.Operation,
			VLANID: parameters.VLANID, VLANName: parameters.VLANName,
		})
		if err != nil || !slices.Equal(expected, plan.Commands) {
			return 0, "", errors.New("saved plan differs from the device strategy")
		}
		return parameters.VLANID, parameters.VLANName, nil
	}
	if plan.Operation != "template_run" || len(plan.Commands) != 4 ||
		plan.Commands[0] != "configure terminal" || plan.Commands[3] != "end" {
		return 0, "", errors.New("template commands are outside the executable strategy")
	}
	idMatch := regexp.MustCompile(`^vlan ([2-9][0-9]{0,3})$`).FindStringSubmatch(plan.Commands[1])
	nameMatch := regexp.MustCompile(`^name ([A-Za-z0-9_.-]{1,32})$`).FindStringSubmatch(plan.Commands[2])
	if idMatch == nil || nameMatch == nil {
		return 0, "", errors.New("template commands are outside the executable strategy")
	}
	id, err := strconv.Atoi(idMatch[1])
	if err != nil || id > 4094 {
		return 0, "", errors.New("template VLAN ID is invalid")
	}
	expected, _, err := renderConfigurationCommands(configurationPlanRequest{
		DeviceID: int(plan.DeviceID), Profile: plan.Profile, Operation: "create_vlan",
		VLANID: id, VLANName: nameMatch[1],
	})
	if err != nil || !slices.Equal(expected, plan.Commands) {
		return 0, "", errors.New("template commands differ from the registered device strategy")
	}
	return id, nameMatch[1], nil
}

func rollbackCiscoVLAN(
	ctx context.Context,
	runner configurationCommandRunner,
	address string,
	credentials credentialstore.SSHCredentials,
	vlanID int,
	cause error,
) error {
	rollbackContext, cancelRollback := context.WithTimeout(context.WithoutCancel(ctx), 45*time.Second)
	defer cancelRollback()
	rollback := []string{"configure terminal", fmt.Sprintf("no vlan %d", vlanID), "end", "write memory"}
	if _, err := runner.Run(rollbackContext, address, credentials, rollback); err != nil {
		return fmt.Errorf("%w: %v", errConfigurationRollbackFailed, cause)
	}
	output, err := runner.Run(rollbackContext, address, credentials, []string{fmt.Sprintf("show vlan id %d", vlanID)})
	if err != nil || !ciscoVLANAbsent(output, vlanID) {
		return fmt.Errorf("%w: %v", errConfigurationRollbackFailed, cause)
	}
	return fmt.Errorf("%w: %v", errConfigurationRolledBack, cause)
}

func readExecutableConfigurationPlan(ctx context.Context, database configurationExecutionQueries, id int64) (executableConfigurationPlan, error) {
	var plan executableConfigurationPlan
	err := database.QueryRow(ctx, `
		SELECT id, device_id, profile, operation, parameters, commands, status
		FROM configuration_changes WHERE id=$1`, id).Scan(
		&plan.ID, &plan.DeviceID, &plan.Profile, &plan.Operation,
		&plan.Parameters, &plan.Commands, &plan.Status,
	)
	return plan, err
}

func readExecutableConfigurationDevice(ctx context.Context, database configurationExecutionQueries, id int64) (executableConfigurationDevice, error) {
	var device executableConfigurationDevice
	err := database.QueryRow(ctx, `
		SELECT d.hostname, host(d.ip_address), d.device_type,
		       COALESCE(h."sysDescr", ''), COALESCE(h."sysObjectID", ''),
		       COALESCE(to_char(h.time AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '')
		FROM devices d
		LEFT JOIN LATERAL (
			SELECT "sysDescr", "sysObjectID", time
			FROM snmp_device_health
			WHERE agent_host=host(d.ip_address)
			  AND time >= NOW() - INTERVAL '15 minutes'
			ORDER BY time DESC LIMIT 1
		) h ON TRUE
		WHERE d.id=$1 AND d.is_monitored=TRUE AND `+deviceModePredicate("d"), id).Scan(
		&device.Hostname, &device.IPAddress, &device.DeviceType, &device.SysDescr,
		&device.SysObject, &device.ObservedAt,
	)
	return device, err
}

func finishConfigurationExecution(ctx context.Context, database configurationExecutionQueries, id int64, status, failure string) error {
	tag, err := database.Exec(ctx, `
		UPDATE configuration_changes
		SET status=$2, execution_completed_at=NOW(), execution_error=$3
		WHERE id=$1 AND status='running'`, id, status, failure)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("configuration plan was not in running state when execution completed")
	}
	return nil
}
