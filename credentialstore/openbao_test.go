package credentialstore

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenBaoReadsPinnedSSHCredentialsFromKVv2(t *testing.T) {
	fingerprint := "SHA256:" + base64.RawStdEncoding.EncodeToString(make([]byte, 32))
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/secret/data/nms/devices/42" {
			t.Errorf("unexpected OpenBao request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("X-Vault-Token") != "test-agent-token" {
			t.Error("request did not use the agent token")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"data":{"data":{"username":"netops","private_key":"test-key","host_key_fingerprints":[%q]}}}`, fingerprint)
	}))
	defer server.Close()

	provider := newTestOpenBao(t, server, "test-agent-token")
	credentials, err := provider.GetSSHCredentials(context.Background(), 42)
	if err != nil {
		t.Fatalf("GetSSHCredentials() error = %v", err)
	}
	if credentials.Username != "netops" || credentials.PrivateKey != "test-key" {
		t.Fatalf("unexpected credentials returned: username=%q, private key present=%t", credentials.Username, credentials.PrivateKey != "")
	}
	if len(credentials.HostKeyFingerprints) != 1 || credentials.HostKeyFingerprints[0] != fingerprint {
		t.Fatalf("unexpected host-key pins: %#v", credentials.HostKeyFingerprints)
	}
}

func TestOpenBaoDoesNotFollowRedirects(t *testing.T) {
	redirectTargetCalled := false
	target := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		redirectTargetCalled = true
	}))
	defer target.Close()
	redirect := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", target.URL)
		w.WriteHeader(http.StatusFound)
	}))
	defer redirect.Close()

	provider := newTestOpenBao(t, redirect, "test-agent-token")
	_, err := provider.GetSSHCredentials(context.Background(), 42)
	if err == nil {
		t.Fatal("GetSSHCredentials() unexpectedly followed/accepted a redirect")
	}
	if redirectTargetCalled {
		t.Fatal("OpenBao token was sent to a redirect target")
	}
}

func TestOpenBaoRejectsWorldReadableAgentToken(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("OpenBao was contacted despite an insecure token file")
	}))
	defer server.Close()
	tokenFile := filepath.Join(t.TempDir(), "agent-token")
	if err := os.WriteFile(tokenFile, []byte("test-agent-token"), 0o644); err != nil {
		t.Fatal(err)
	}
	provider, err := NewOpenBao(OpenBaoConfig{
		Address:          server.URL,
		TokenFile:        tokenFile,
		KVMount:          "secret",
		DevicePathPrefix: "nms/devices",
		HTTPClient:       server.Client(),
	})
	if err != nil {
		t.Fatalf("NewOpenBao() error = %v", err)
	}
	if _, err := provider.GetSSHCredentials(context.Background(), 42); err == nil {
		t.Fatal("GetSSHCredentials() unexpectedly accepted a world-readable token file")
	}
}

func TestOpenBaoRejectsMissingAndInvalidCredentials(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "missing secret", body: `{"data":{"data":{}}}`},
		{name: "missing host pin", body: `{"data":{"data":{"username":"netops","password":"secret"}}}`},
		{name: "multiple auth methods", body: `{"data":{"data":{"username":"netops","password":"secret","private_key":"key","host_key_fingerprints":["SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"]}}}`},
		{name: "invalid host pin", body: `{"data":{"data":{"username":"netops","password":"secret","host_key_fingerprints":["SHA256:bad"]}}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()

			provider := newTestOpenBao(t, server, "test-agent-token")
			if _, err := provider.GetSSHCredentials(context.Background(), 42); err == nil {
				t.Fatal("GetSSHCredentials() unexpectedly accepted invalid credentials")
			}
		})
	}
}

func TestNewOpenBaoRequiresHTTPSAndSafePaths(t *testing.T) {
	tokenFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenFile, []byte("token"), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []OpenBaoConfig{
		{Address: "http://openbao.example", TokenFile: tokenFile, KVMount: "secret", DevicePathPrefix: "nms/devices"},
		{Address: "https://openbao.example", TokenFile: tokenFile, KVMount: "secret/data", DevicePathPrefix: "nms/devices"},
		{Address: "https://openbao.example", TokenFile: tokenFile, KVMount: "secret", DevicePathPrefix: "nms/../devices"},
	}
	for _, config := range tests {
		if _, err := NewOpenBao(config); err == nil {
			t.Errorf("NewOpenBao(%+v) unexpectedly succeeded", config)
		}
	}
}

func TestNewOpenBaoFromEnvDefaultsAndFailsClosed(t *testing.T) {
	t.Setenv("NMS_OPENBAO_ADDR", "")
	t.Setenv("NMS_OPENBAO_TOKEN_FILE", "")
	t.Setenv("NMS_OPENBAO_KV_MOUNT", "")
	t.Setenv("NMS_OPENBAO_DEVICE_PATH_PREFIX", "")
	if provider, err := NewOpenBaoFromEnv(); provider != nil || err != ErrNotConfigured {
		t.Fatalf("unconfigured OpenBao = (%v, %v), want (nil, ErrNotConfigured)", provider, err)
	}

	t.Setenv("NMS_OPENBAO_ADDR", "https://openbao.example:8200")
	if _, err := NewOpenBaoFromEnv(); err == nil {
		t.Fatal("partial OpenBao configuration unexpectedly succeeded")
	}

	tokenFile := filepath.Join(t.TempDir(), "agent-token")
	if err := os.WriteFile(tokenFile, []byte("token"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NMS_OPENBAO_TOKEN_FILE", tokenFile)
	provider, err := NewOpenBaoFromEnv()
	if err != nil {
		t.Fatalf("NewOpenBaoFromEnv() error = %v", err)
	}
	if provider.kvMount != "secret" || len(provider.devicePathPrefix) != 2 ||
		provider.devicePathPrefix[0] != "nms" || provider.devicePathPrefix[1] != "devices" {
		t.Fatalf("unexpected OpenBao defaults: mount=%q prefix=%v", provider.kvMount, provider.devicePathPrefix)
	}
}

func newTestOpenBao(t *testing.T, server *httptest.Server, token string) *OpenBao {
	t.Helper()
	tokenFile := filepath.Join(t.TempDir(), "agent-token")
	if err := os.WriteFile(tokenFile, []byte(token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	provider, err := NewOpenBao(OpenBaoConfig{
		Address:          server.URL,
		TokenFile:        tokenFile,
		KVMount:          "secret",
		DevicePathPrefix: "nms/devices",
		HTTPClient:       server.Client(),
	})
	if err != nil {
		t.Fatalf("NewOpenBao() error = %v", err)
	}
	return provider
}
