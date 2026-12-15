package credentialstore

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	ErrNotConfigured     = errors.New("OpenBao credential store is not configured")
	ErrCredentialMissing = errors.New("device SSH credentials were not found")
)

const (
	maxTokenBytes   = 16 * 1024
	maxResponseSize = 128 * 1024
)

var openBaoPathSegment = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
var sshUsernamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)

type SSHCredentials struct {
	Username             string   `json:"username"`
	Password             string   `json:"password,omitempty"`
	PrivateKey           string   `json:"private_key,omitempty"`
	PrivateKeyPassphrase string   `json:"private_key_passphrase,omitempty"`
	HostKeyFingerprints  []string `json:"host_key_fingerprints"`
}

type SSHCredentialProvider interface {
	GetSSHCredentials(context.Context, int64) (SSHCredentials, error)
}

type OpenBaoConfig struct {
	Address          string
	TokenFile        string
	KVMount          string
	DevicePathPrefix string
	HTTPClient       *http.Client
}

type OpenBao struct {
	address          *url.URL
	tokenFile        string
	kvMount          string
	devicePathPrefix []string
	httpClient       *http.Client
}

func NewOpenBaoFromEnv() (*OpenBao, error) {
	address := strings.TrimSpace(os.Getenv("NMS_OPENBAO_ADDR"))
	tokenFile := strings.TrimSpace(os.Getenv("NMS_OPENBAO_TOKEN_FILE"))
	if address == "" && tokenFile == "" {
		return nil, ErrNotConfigured
	}
	if address == "" || tokenFile == "" {
		return nil, errors.New("NMS_OPENBAO_ADDR and NMS_OPENBAO_TOKEN_FILE must both be set")
	}
	mount := strings.TrimSpace(os.Getenv("NMS_OPENBAO_KV_MOUNT"))
	if mount == "" {
		mount = "secret"
	}
	prefix := strings.TrimSpace(os.Getenv("NMS_OPENBAO_DEVICE_PATH_PREFIX"))
	if prefix == "" {
		prefix = "nms/devices"
	}
	return NewOpenBao(OpenBaoConfig{
		Address:          address,
		TokenFile:        tokenFile,
		KVMount:          mount,
		DevicePathPrefix: prefix,
	})
}

func NewOpenBao(config OpenBaoConfig) (*OpenBao, error) {
	address, err := url.Parse(strings.TrimSpace(config.Address))
	if err != nil || address.Scheme != "https" || address.Host == "" ||
		address.User != nil || address.RawQuery != "" || address.Fragment != "" {
		return nil, errors.New("OpenBao address must be an HTTPS URL without credentials, query, or fragment")
	}
	if !strings.HasPrefix(config.TokenFile, "/") {
		return nil, errors.New("OpenBao token file must be an absolute path")
	}
	if !openBaoPathSegment.MatchString(config.KVMount) {
		return nil, errors.New("OpenBao KV mount must be a single safe path segment")
	}
	pathSegments, err := validateDevicePathPrefix(config.DevicePathPrefix)
	if err != nil {
		return nil, err
	}

	client := &http.Client{Timeout: 5 * time.Second}
	if config.HTTPClient != nil {
		copy := *config.HTTPClient
		client = &copy
		if client.Timeout <= 0 {
			client.Timeout = 5 * time.Second
		}
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	address.Path = strings.TrimRight(address.Path, "/")
	return &OpenBao{
		address:          address,
		tokenFile:        config.TokenFile,
		kvMount:          config.KVMount,
		devicePathPrefix: pathSegments,
		httpClient:       client,
	}, nil
}

func (b *OpenBao) GetSSHCredentials(ctx context.Context, deviceID int64) (SSHCredentials, error) {
	if deviceID < 1 {
		return SSHCredentials{}, errors.New("device ID must be positive")
	}
	token, err := readTokenFile(b.tokenFile)
	if err != nil {
		return SSHCredentials{}, err
	}

	segments := []string{"v1", b.kvMount, "data"}
	segments = append(segments, b.devicePathPrefix...)
	segments = append(segments, strconv.FormatInt(deviceID, 10))
	target := *b.address
	for _, segment := range segments {
		target = *target.JoinPath(segment)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return SSHCredentials{}, errors.New("could not create OpenBao request")
	}
	request.Header.Set("X-Vault-Token", token)
	request.Header.Set("Accept", "application/json")

	response, err := b.httpClient.Do(request)
	if err != nil {
		return SSHCredentials{}, errors.New("OpenBao credential lookup failed")
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return SSHCredentials{}, ErrCredentialMissing
	}
	if response.StatusCode != http.StatusOK {
		return SSHCredentials{}, fmt.Errorf("OpenBao credential lookup returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseSize+1))
	if err != nil || len(body) > maxResponseSize {
		return SSHCredentials{}, errors.New("OpenBao credential response was unreadable or too large")
	}

	var payload struct {
		Data struct {
			Data SSHCredentials `json:"data"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return SSHCredentials{}, errors.New("OpenBao returned an invalid credential response")
	}
	if err := validateSSHCredentials(payload.Data.Data); err != nil {
		return SSHCredentials{}, err
	}
	return payload.Data.Data, nil
}

func readTokenFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", errors.New("could not read OpenBao agent token file")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
		return "", errors.New("OpenBao agent token file must be a regular file accessible only by its owner")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxTokenBytes+1))
	if err != nil {
		return "", errors.New("could not read OpenBao agent token file")
	}
	if len(data) > maxTokenBytes {
		return "", errors.New("OpenBao agent token file is too large")
	}
	token := strings.TrimSpace(string(data))
	if token == "" || strings.ContainsAny(token, "\r\n") {
		return "", errors.New("OpenBao agent token file is empty or invalid")
	}
	return token, nil
}

func validateDevicePathPrefix(prefix string) ([]string, error) {
	if prefix == "" || strings.HasPrefix(prefix, "/") || strings.HasSuffix(prefix, "/") {
		return nil, errors.New("OpenBao device path prefix is invalid")
	}
	segments := strings.Split(prefix, "/")
	for _, segment := range segments {
		if segment == "." || segment == ".." || !openBaoPathSegment.MatchString(segment) {
			return nil, errors.New("OpenBao device path prefix is invalid")
		}
	}
	return segments, nil
}

func validateSSHCredentials(credentials SSHCredentials) error {
	if !sshUsernamePattern.MatchString(credentials.Username) {
		return errors.New("OpenBao SSH credentials have an invalid username")
	}
	if len(credentials.Password) > 4096 || len(credentials.PrivateKey) > 64*1024 ||
		len(credentials.PrivateKeyPassphrase) > 4096 {
		return errors.New("OpenBao SSH credential field exceeds the maximum supported size")
	}
	hasPassword := credentials.Password != ""
	hasKey := credentials.PrivateKey != ""
	if hasPassword == hasKey {
		return errors.New("OpenBao SSH credentials must contain exactly one password or private key")
	}
	if credentials.PrivateKeyPassphrase != "" && !hasKey {
		return errors.New("OpenBao SSH private-key passphrase requires a private key")
	}
	if len(credentials.HostKeyFingerprints) == 0 || len(credentials.HostKeyFingerprints) > 8 {
		return errors.New("OpenBao SSH credentials require one to eight pinned host-key fingerprints")
	}
	seen := make(map[string]struct{}, len(credentials.HostKeyFingerprints))
	for _, fingerprint := range credentials.HostKeyFingerprints {
		if !strings.HasPrefix(fingerprint, "SHA256:") || strings.ContainsAny(fingerprint, " \t\r\n") {
			return errors.New("OpenBao SSH credentials contain an invalid host-key fingerprint")
		}
		decoded, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(fingerprint, "SHA256:"))
		if err != nil || len(decoded) != 32 {
			return errors.New("OpenBao SSH credentials contain an invalid host-key fingerprint")
		}
		if _, ok := seen[fingerprint]; ok {
			return errors.New("OpenBao SSH credentials contain duplicate host-key fingerprints")
		}
		seen[fingerprint] = struct{}{}
	}
	return nil
}
