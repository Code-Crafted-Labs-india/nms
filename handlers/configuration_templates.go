package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"nms-middleware/db"
)

type configurationTemplateQueries interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

type configurationTemplate struct {
	ID          int64    `json:"id"`
	Name        string   `json:"name"`
	Vendor      string   `json:"vendor"`
	Model       string   `json:"model"`
	OSFamily    string   `json:"os_family"`
	OSVersion   string   `json:"os_version"`
	Profile     string   `json:"profile"`
	Description string   `json:"description"`
	Commands    []string `json:"commands"`
	CreatedBy   string   `json:"created_by"`
	UpdatedBy   string   `json:"updated_by"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
}

type configurationTemplateRequest struct {
	Name        string   `json:"name"`
	Vendor      string   `json:"vendor"`
	Model       string   `json:"model"`
	OSFamily    string   `json:"os_family"`
	OSVersion   string   `json:"os_version"`
	Profile     string   `json:"profile"`
	Description string   `json:"description"`
	Commands    []string `json:"commands"`
}

type configurationTemplatePlanRequest struct {
	DeviceID  int               `json:"device_id"`
	Variables map[string]string `json:"variables"`
}

var configurationTemplateNamePattern = regexp.MustCompile(`^[\pL\pN][\pL\pN ._()/-]{0,79}$`)
var configurationTemplateProfilePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@+-]{1,119}$`)
var configurationTemplateVariablePattern = regexp.MustCompile(`\{\{([A-Za-z][A-Za-z0-9_]*)\}\}`)
var configurationTemplateVariableValuePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/,-]{0,127}$`)

func ConfigurationTemplatesHandler(database *db.DB) http.HandlerFunc {
	return configurationTemplatesHandler(database.Pool)
}

func configurationTemplatesHandler(database configurationTemplateQueries) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if setupCORS(w, r) {
			return
		}
		switch r.Method {
		case http.MethodGet:
			rows, err := database.Query(r.Context(), `
				SELECT id, name, vendor, model, os_family, os_version, profile,
				       description, commands, created_by, updated_by,
				       created_at::text, updated_at::text
				FROM configuration_templates
				ORDER BY updated_at DESC, id DESC`)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "configuration templates unavailable"})
				return
			}
			defer rows.Close()
			templates := make([]configurationTemplate, 0)
			for rows.Next() {
				var item configurationTemplate
				if err := rows.Scan(
					&item.ID, &item.Name, &item.Vendor, &item.Model, &item.OSFamily,
					&item.OSVersion, &item.Profile, &item.Description, &item.Commands,
					&item.CreatedBy, &item.UpdatedBy, &item.CreatedAt, &item.UpdatedAt,
				); err != nil {
					writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "configuration templates unavailable"})
					return
				}
				templates = append(templates, item)
			}
			if err := rows.Err(); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "configuration templates unavailable"})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"templates": templates})
		case http.MethodPost:
			var request configurationTemplateRequest
			if err := decodeJSON(w, r, &request); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request payload"})
				return
			}
			if err := validateConfigurationTemplateRequest(&request); err != nil {
				writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
				return
			}
			actor := configurationActor(r)
			var item configurationTemplate
			err := database.QueryRow(r.Context(), `
				INSERT INTO configuration_templates
					(name, vendor, model, os_family, os_version, profile, description,
					 commands, created_by, updated_by)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$9)
				RETURNING id, name, vendor, model, os_family, os_version, profile,
				          description, commands, created_by, updated_by,
				          created_at::text, updated_at::text`,
				request.Name, request.Vendor, request.Model, request.OSFamily,
				request.OSVersion, request.Profile, request.Description,
				request.Commands, actor,
			).Scan(
				&item.ID, &item.Name, &item.Vendor, &item.Model, &item.OSFamily,
				&item.OSVersion, &item.Profile, &item.Description, &item.Commands,
				&item.CreatedBy, &item.UpdatedBy, &item.CreatedAt, &item.UpdatedAt,
			)
			if err != nil {
				writeConfigurationTemplateDatabaseError(w, err, "could not save configuration template")
				return
			}
			writeJSON(w, http.StatusCreated, map[string]any{"template": item})
		case http.MethodPut:
			id, ok := configurationTemplateID(w, r)
			if !ok {
				return
			}
			var request configurationTemplateRequest
			if err := decodeJSON(w, r, &request); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request payload"})
				return
			}
			if err := validateConfigurationTemplateRequest(&request); err != nil {
				writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
				return
			}
			var item configurationTemplate
			err := database.QueryRow(r.Context(), `
				UPDATE configuration_templates
				SET name=$2, vendor=$3, model=$4, os_family=$5, os_version=$6,
				    profile=$7, description=$8, commands=$9, updated_by=$10,
				    updated_at=NOW()
				WHERE id=$1
				RETURNING id, name, vendor, model, os_family, os_version, profile,
				          description, commands, created_by, updated_by,
				          created_at::text, updated_at::text`,
				id, request.Name, request.Vendor, request.Model, request.OSFamily,
				request.OSVersion, request.Profile, request.Description,
				request.Commands, configurationActor(r),
			).Scan(
				&item.ID, &item.Name, &item.Vendor, &item.Model, &item.OSFamily,
				&item.OSVersion, &item.Profile, &item.Description, &item.Commands,
				&item.CreatedBy, &item.UpdatedBy, &item.CreatedAt, &item.UpdatedAt,
			)
			if errors.Is(err, pgx.ErrNoRows) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "configuration template not found"})
				return
			}
			if err != nil {
				writeConfigurationTemplateDatabaseError(w, err, "could not update configuration template")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"template": item})
		case http.MethodDelete:
			id, ok := configurationTemplateID(w, r)
			if !ok {
				return
			}
			result, err := database.Exec(r.Context(), `DELETE FROM configuration_templates WHERE id=$1`, id)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not delete configuration template"})
				return
			}
			if result.RowsAffected() == 0 {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "configuration template not found"})
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
	}
}

func ConfigurationTemplatePlanHandler(database *db.DB) http.HandlerFunc {
	return configurationTemplatePlanHandler(database.Pool)
}

func configurationTemplatePlanHandler(database configurationTemplateQueries) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if setupCORS(w, r) {
			return
		}
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		templateID, ok := configurationTemplateID(w, r)
		if !ok {
			return
		}
		var request configurationTemplatePlanRequest
		if err := decodeJSON(w, r, &request); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request payload"})
			return
		}
		if request.DeviceID < 1 {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "select a valid device"})
			return
		}
		item, err := readConfigurationTemplate(r.Context(), database, templateID)
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "configuration template not found"})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not load configuration template"})
			return
		}
		identity, err := readConfigurationDeviceFrom(r.Context(), database, request.DeviceID)
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "device not found or fresh device identity is unavailable"})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not identify the selected device"})
			return
		}
		detectedVersion := extractConfigurationVersion(identity.SysDescr)
		if !strings.EqualFold(strings.TrimSpace(identity.DeviceType), item.Model) || detectedVersion != item.OSVersion {
			writeJSON(w, http.StatusConflict, map[string]any{
				"error": "template model and firmware must exactly match the selected device inventory and latest SNMP description",
				"device": map[string]string{
					"model": identity.DeviceType, "firmware": detectedVersion,
				},
				"template": map[string]string{"model": item.Model, "firmware": item.OSVersion},
			})
			return
		}
		commands, err := renderConfigurationTemplateCommands(item.Commands, request.Variables)
		if err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
			return
		}
		parameters := map[string]any{
			"template_id": item.ID, "template_name": item.Name, "vendor": item.Vendor,
			"model": item.Model, "os_family": item.OSFamily, "os_version": item.OSVersion,
			"variables": configurationTemplateVariableNames(item.Commands),
		}
		encoded, err := json.Marshal(parameters)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not create configuration run plan"})
			return
		}
		actor := configurationActor(r)
		var planID int64
		err = database.QueryRow(r.Context(), `
			INSERT INTO configuration_changes (device_id, profile, operation, parameters, commands, created_by)
			VALUES ($1,$2,'template_run',$3,$4,$5) RETURNING id`,
			request.DeviceID, item.Profile, encoded, commands, actor,
		).Scan(&planID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not save configuration run plan"})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"id": planID, "hostname": identity.Hostname, "template": item.Name,
			"profile": item.Profile, "commands": commands, "status": "draft",
			"message": "Run plan saved. No commands were sent to the device.",
		})
	}
}

func readConfigurationTemplate(ctx context.Context, database configurationTemplateQueries, id int64) (configurationTemplate, error) {
	var item configurationTemplate
	err := database.QueryRow(ctx, `
		SELECT id, name, vendor, model, os_family, os_version, profile, description,
		       commands, created_by, updated_by, created_at::text, updated_at::text
		FROM configuration_templates WHERE id=$1`, id,
	).Scan(
		&item.ID, &item.Name, &item.Vendor, &item.Model, &item.OSFamily,
		&item.OSVersion, &item.Profile, &item.Description, &item.Commands,
		&item.CreatedBy, &item.UpdatedBy, &item.CreatedAt, &item.UpdatedAt,
	)
	return item, err
}

func validateConfigurationTemplateRequest(request *configurationTemplateRequest) error {
	request.Name = strings.TrimSpace(request.Name)
	request.Vendor = strings.TrimSpace(request.Vendor)
	request.Model = strings.TrimSpace(request.Model)
	request.OSFamily = strings.TrimSpace(request.OSFamily)
	request.OSVersion = strings.TrimSpace(request.OSVersion)
	request.Profile = strings.TrimSpace(request.Profile)
	request.Description = strings.TrimSpace(request.Description)
	if !configurationTemplateNamePattern.MatchString(request.Name) {
		return fmt.Errorf("template name must start with a letter or number and contain at most 80 supported characters")
	}
	fields := []struct {
		label string
		value string
	}{
		{label: "vendor", value: request.Vendor},
		{label: "model", value: request.Model},
		{label: "OS family", value: request.OSFamily},
		{label: "OS version", value: request.OSVersion},
	}
	for _, field := range fields {
		if field.value == "" || len(field.value) > 100 || strings.ContainsAny(field.value, "\r\n\x00") {
			return fmt.Errorf("%s is required and must be 100 characters or fewer", field.label)
		}
	}
	if !configurationTemplateProfilePattern.MatchString(request.Profile) {
		return fmt.Errorf("profile must start with a letter or number and contain 2–120 letters, numbers, dots, underscores, @, +, or hyphens")
	}
	if len(request.Description) > 500 {
		return fmt.Errorf("description must be 500 characters or fewer")
	}
	if len(request.Commands) == 0 || len(request.Commands) > 100 {
		return fmt.Errorf("template must contain between 1 and 100 commands")
	}
	for index, command := range request.Commands {
		command = strings.TrimSpace(command)
		if command == "" || len(command) > 512 || strings.ContainsAny(command, "\r\n") {
			return fmt.Errorf("command %d must be one non-empty line of at most 512 characters", index+1)
		}
		for _, character := range command {
			if unicode.IsControl(character) {
				return fmt.Errorf("command %d contains a control character", index+1)
			}
		}
		remaining := configurationTemplateVariablePattern.ReplaceAllString(command, "")
		if strings.Contains(remaining, "{{") || strings.Contains(remaining, "}}") {
			return fmt.Errorf("command %d contains an invalid template variable; use {{NAME}} with letters, numbers, and underscores", index+1)
		}
		request.Commands[index] = command
	}
	if len(configurationTemplateVariableNames(request.Commands)) > 20 {
		return fmt.Errorf("template may contain at most 20 unique variables")
	}
	return nil
}

func configurationTemplateVariableNames(commands []string) []string {
	found := make(map[string]struct{})
	for _, command := range commands {
		for _, match := range configurationTemplateVariablePattern.FindAllStringSubmatch(command, -1) {
			found[match[1]] = struct{}{}
		}
	}
	names := make([]string, 0, len(found))
	for name := range found {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func renderConfigurationTemplateCommands(commands []string, values map[string]string) ([]string, error) {
	variableNames := configurationTemplateVariableNames(commands)
	if len(values) != len(variableNames) {
		return nil, fmt.Errorf("provide a value for every template variable and no unrecognized values")
	}
	for _, name := range variableNames {
		value, ok := values[name]
		if !ok {
			return nil, fmt.Errorf("provide a value for template variable %s", name)
		}
		value = strings.TrimSpace(value)
		if !configurationTemplateVariableValuePattern.MatchString(value) {
			return nil, fmt.Errorf("value for %s must be 1–128 letters, numbers, dots, underscores, colons, slashes, commas, or hyphens", name)
		}
		values[name] = value
	}
	for name := range values {
		if _, ok := slices.BinarySearch(variableNames, name); !ok {
			return nil, fmt.Errorf("unrecognized template variable %s", name)
		}
	}
	rendered := make([]string, len(commands))
	for index, command := range commands {
		rendered[index] = configurationTemplateVariablePattern.ReplaceAllStringFunc(command, func(token string) string {
			match := configurationTemplateVariablePattern.FindStringSubmatch(token)
			return values[match[1]]
		})
	}
	return rendered, nil
}

func configurationTemplateID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid configuration template id"})
		return 0, false
	}
	return id, true
}

func configurationActor(r *http.Request) string {
	if sess, ok := r.Context().Value(sessionContextKey{}).(session); ok && sess.Actor != "" {
		return sess.Actor
	}
	return "unknown"
}

func writeConfigurationTemplateDatabaseError(w http.ResponseWriter, err error, fallback string) {
	var databaseError *pgconn.PgError
	if errors.As(err, &databaseError) && databaseError.Code == "23505" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "a template with this name and device profile already exists"})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": fallback})
}
