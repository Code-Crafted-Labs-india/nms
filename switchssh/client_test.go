package switchssh

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"reflect"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"nms-middleware/credentialstore"
)

func TestRunUsesPinnedHostKeyAndSendsCommandsInOrder(t *testing.T) {
	server, fingerprint, commands := newTestSSHServer(t, false)
	defer server.Close()

	client := Client{Timeout: 2 * time.Second}
	output, err := client.Run(context.Background(), server.Addr(), credentialstore.SSHCredentials{
		Username:            "netops",
		Password:            "test-password",
		HostKeyFingerprints: []string{fingerprint},
	}, []string{"configure terminal", "vlan 10", "name users"})
	if err != nil {
		t.Fatalf("Run() error = %v; output=%q", err, output)
	}
	if !reflect.DeepEqual(commands(), []string{"configure terminal", "vlan 10", "name users"}) {
		t.Fatalf("commands received by SSH server = %#v", commands())
	}
	if !contains(output, "switch#") {
		t.Fatalf("output did not contain switch prompt: %q", output)
	}
}

func TestRunRejectsUnpinnedHostKey(t *testing.T) {
	server, _, _ := newTestSSHServer(t, false)
	defer server.Close()

	_, err := (Client{Timeout: time.Second}).Run(context.Background(), server.Addr(), credentialstore.SSHCredentials{
		Username:            "netops",
		Password:            "test-password",
		HostKeyFingerprints: []string{"SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"},
	}, []string{"show version"})
	if err == nil {
		t.Fatal("Run() accepted an unpinned SSH host key")
	}
}

func TestRunRejectsUnsafeCommandInputBeforeConnecting(t *testing.T) {
	tests := []struct {
		name     string
		address  string
		commands []string
	}{
		{name: "multiline command", address: "127.0.0.1:22", commands: []string{"show version\nreload"}},
		{name: "no commands", address: "127.0.0.1:22"},
		{name: "missing port", address: "127.0.0.1", commands: []string{"show version"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := (Client{}).Run(context.Background(), tt.address, credentialstore.SSHCredentials{
				Username: "netops", Password: "test-password", HostKeyFingerprints: []string{"pinned"},
			}, tt.commands)
			if err == nil {
				t.Fatal("Run() unexpectedly accepted invalid input")
			}
		})
	}
}

func TestRunStopsWhenCommandIsRejected(t *testing.T) {
	server, fingerprint, _ := newTestSSHServer(t, true)
	defer server.Close()
	output, err := (Client{Timeout: 2 * time.Second}).Run(context.Background(), server.Addr(), credentialstore.SSHCredentials{
		Username:            "netops",
		Password:            "test-password",
		HostKeyFingerprints: []string{fingerprint},
	}, []string{"configure terminal", "bad-command", "vlan 10"})
	if err == nil {
		t.Fatal("Run() did not report a rejected command")
	}
	if _, ok := err.(*CommandError); !ok {
		t.Fatalf("Run() error type = %T, want *CommandError", err)
	}
	if contains(output, "vlan 10") {
		t.Fatalf("Run() continued after a rejected command: %q", output)
	}
}

func newTestSSHServer(t *testing.T, rejectBadCommand bool) (*testSSHServer, string, func() []string) {
	t.Helper()
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hostSigner, err := ssh.NewSignerFromKey(privateKey)
	if err != nil {
		t.Fatal(err)
	}
	serverConfig := &ssh.ServerConfig{
		PasswordCallback: func(metadata ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
			if metadata.User() != "netops" || string(password) != "test-password" {
				return nil, ssh.ErrNoAuth
			}
			return nil, nil
		},
	}
	serverConfig.AddHostKey(hostSigner)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	recorded := make([]string, 0)
	var recordedMu sync.Mutex
	server := &testSSHServer{listener: listener}
	go func() {
		rawConnection, err := listener.Accept()
		if err != nil {
			return
		}
		connection, channels, requests, err := ssh.NewServerConn(rawConnection, serverConfig)
		if err != nil {
			return
		}
		go ssh.DiscardRequests(requests)
		defer connection.Close()
		for channelRequest := range channels {
			if channelRequest.ChannelType() != "session" {
				_ = channelRequest.Reject(ssh.UnknownChannelType, "unsupported channel")
				continue
			}
			channel, requests, err := channelRequest.Accept()
			if err != nil {
				continue
			}
			go func() {
				for request := range requests {
					switch request.Type {
					case "pty-req":
						_ = request.Reply(true, nil)
					case "shell":
						_ = request.Reply(true, nil)
						_, _ = channel.Write([]byte("switch# "))
						scanner := bufio.NewScanner(channel)
						for scanner.Scan() {
							command := scanner.Text()
							recordedMu.Lock()
							recorded = append(recorded, command)
							recordedMu.Unlock()
							if rejectBadCommand && command == "bad-command" {
								_, _ = channel.Write([]byte("bad-command\r\n% Invalid input\r\nswitch# "))
								continue
							}
							_, _ = channel.Write([]byte(command + "\r\nOK\r\nswitch# "))
						}
						_ = channel.Close()
						return
					default:
						_ = request.Reply(false, nil)
					}
				}
			}()
		}
	}()
	server.close = func() { _ = listener.Close() }
	return server, ssh.FingerprintSHA256(hostSigner.PublicKey()), func() []string {
		recordedMu.Lock()
		defer recordedMu.Unlock()
		return append([]string(nil), recorded...)
	}
}

type testSSHServer struct {
	listener net.Listener
	close    func()
}

func (s *testSSHServer) Addr() string { return s.listener.Addr().String() }
func (s *testSSHServer) Close()       { s.close() }

func contains(value, substring string) bool {
	for i := 0; i+len(substring) <= len(value); i++ {
		if value[i:i+len(substring)] == substring {
			return true
		}
	}
	return false
}
