package switchssh

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/crypto/ssh"
	"nms-middleware/credentialstore"
)

const (
	defaultTimeout       = 15 * time.Second
	defaultMaxOutputSize = 1 << 20
	maxCommands          = 100
	maxCommandBytes      = 512
)

var defaultPromptPattern = regexp.MustCompile(`(?m)^[^\r\n]{1,128}[>#]\s*$`)
var defaultCommandErrorPattern = regexp.MustCompile(`(?i)(% ?(invalid|incomplete|ambiguous)|syntax error|unknown command)`)

type Client struct {
	Timeout           time.Duration
	MaxOutputBytes    int
	PromptPattern     *regexp.Regexp
	CommandErrorMatch *regexp.Regexp
}

type CommandError struct {
	Index int
}

func (e *CommandError) Error() string {
	return fmt.Sprintf("switch rejected command %d", e.Index)
}

// Run executes a bounded command sequence in an interactive SSH shell. The
// caller is responsible for allowing only commands produced by a qualified
// device strategy; this method deliberately has no public HTTP route.
func (c Client) Run(ctx context.Context, address string, credentials credentialstore.SSHCredentials, commands []string) (string, error) {
	if err := validateRequest(address, credentials, commands); err != nil {
		return "", err
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	maxOutput := c.MaxOutputBytes
	if maxOutput <= 0 || maxOutput > defaultMaxOutputSize {
		maxOutput = defaultMaxOutputSize
	}
	promptPattern := c.PromptPattern
	if promptPattern == nil {
		promptPattern = defaultPromptPattern
	}
	errorPattern := c.CommandErrorMatch
	if errorPattern == nil {
		errorPattern = defaultCommandErrorPattern
	}

	authMethod, err := sshAuthentication(credentials)
	if err != nil {
		return "", err
	}
	allowedHostKeys := make(map[string]struct{}, len(credentials.HostKeyFingerprints))
	for _, fingerprint := range credentials.HostKeyFingerprints {
		allowedHostKeys[fingerprint] = struct{}{}
	}

	dialer := net.Dialer{Timeout: timeout}
	connection, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return "", errors.New("could not connect to switch SSH endpoint")
	}
	defer connection.Close()

	deadline := time.Now().Add(timeout)
	if contextDeadline, ok := ctx.Deadline(); ok && contextDeadline.Before(deadline) {
		deadline = contextDeadline
	}
	if err := connection.SetDeadline(deadline); err != nil {
		return "", errors.New("could not set switch SSH deadline")
	}
	stopClose := context.AfterFunc(ctx, func() { _ = connection.Close() })
	defer stopClose()

	config := &ssh.ClientConfig{
		User:            credentials.Username,
		Auth:            []ssh.AuthMethod{authMethod},
		Timeout:         timeout,
		HostKeyCallback: pinnedHostKeyCallback(allowedHostKeys),
	}
	sshConnection, channels, requests, err := ssh.NewClientConn(connection, address, config)
	if err != nil {
		return "", errors.New("switch SSH authentication or host-key verification failed")
	}
	client := ssh.NewClient(sshConnection, channels, requests)
	defer client.Close()

	session, err := client.NewSession()
	if err != nil {
		return "", errors.New("could not open switch SSH session")
	}
	defer session.Close()

	stdin, err := session.StdinPipe()
	if err != nil {
		return "", errors.New("could not open switch SSH input")
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		return "", errors.New("could not open switch SSH output")
	}
	stderr, err := session.StderrPipe()
	if err != nil {
		return "", errors.New("could not open switch SSH error output")
	}
	if err := session.RequestPty("vt100", 40, 120, ssh.TerminalModes{
		ssh.ECHO:          0,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}); err != nil {
		return "", errors.New("switch SSH server does not support an interactive terminal")
	}

	output := &boundedOutput{limit: maxOutput, notify: make(chan struct{}, 1)}
	readErrors := make(chan error, 2)
	var readers sync.WaitGroup
	readers.Add(2)
	go copyOutput(&readers, readErrors, output, stdout)
	go copyOutput(&readers, readErrors, output, stderr)
	if err := session.Shell(); err != nil {
		return output.String(), errors.New("switch SSH server rejected an interactive shell")
	}

	cursor := 0
	if err := waitForPrompt(ctx, output, readErrors, promptPattern, &cursor); err != nil {
		return output.String(), fmt.Errorf("switch SSH prompt not received: %w", err)
	}
	for index, command := range commands {
		start := output.Len()
		if _, err := io.WriteString(stdin, command+"\n"); err != nil {
			return output.String(), errors.New("could not send a command to the switch")
		}
		if err := waitForPrompt(ctx, output, readErrors, promptPattern, &cursor); err != nil {
			return output.String(), fmt.Errorf("switch did not return to a prompt after command %d: %w", index+1, err)
		}
		transcript := output.String()
		if start < len(transcript) && errorPattern.MatchString(transcript[start:]) {
			return transcript, &CommandError{Index: index + 1}
		}
	}
	return output.String(), nil
}

func validateRequest(address string, credentials credentialstore.SSHCredentials, commands []string) error {
	host, port, err := net.SplitHostPort(address)
	if err != nil || strings.TrimSpace(host) == "" || port == "" {
		return errors.New("switch SSH address must include a host and port")
	}
	if len(commands) == 0 || len(commands) > maxCommands {
		return fmt.Errorf("switch command sequence must contain between 1 and %d commands", maxCommands)
	}
	for index, command := range commands {
		if command == "" || len(command) > maxCommandBytes {
			return fmt.Errorf("switch command %d must be non-empty and at most %d bytes", index+1, maxCommandBytes)
		}
		for _, character := range command {
			if character == '\r' || character == '\n' || unicode.IsControl(character) {
				return fmt.Errorf("switch command %d must be a single line without control characters", index+1)
			}
		}
	}
	if credentials.Username == "" {
		return errors.New("switch SSH username is required")
	}
	if credentials.Password == "" && credentials.PrivateKey == "" {
		return errors.New("switch SSH credentials are missing")
	}
	if credentials.Password != "" && credentials.PrivateKey != "" {
		return errors.New("choose either switch SSH password or private-key authentication")
	}
	if len(credentials.HostKeyFingerprints) == 0 {
		return errors.New("switch SSH host-key fingerprints are required")
	}
	return nil
}

func sshAuthentication(credentials credentialstore.SSHCredentials) (ssh.AuthMethod, error) {
	if credentials.Password != "" {
		return ssh.Password(credentials.Password), nil
	}
	var signer ssh.Signer
	var err error
	if credentials.PrivateKeyPassphrase != "" {
		signer, err = ssh.ParsePrivateKeyWithPassphrase(
			[]byte(credentials.PrivateKey),
			[]byte(credentials.PrivateKeyPassphrase),
		)
	} else {
		signer, err = ssh.ParsePrivateKey([]byte(credentials.PrivateKey))
	}
	if err != nil {
		return nil, errors.New("switch SSH private key could not be parsed")
	}
	return ssh.PublicKeys(signer), nil
}

func pinnedHostKeyCallback(allowed map[string]struct{}) ssh.HostKeyCallback {
	return func(_ string, _ net.Addr, key ssh.PublicKey) error {
		fingerprint := ssh.FingerprintSHA256(key)
		if _, ok := allowed[fingerprint]; !ok {
			return errors.New("switch SSH host key does not match a pinned fingerprint")
		}
		return nil
	}
}

type boundedOutput struct {
	mu       sync.Mutex
	buffer   bytes.Buffer
	limit    int
	tooLarge bool
	notify   chan struct{}
}

func (o *boundedOutput) Write(value []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	available := o.limit - o.buffer.Len()
	if available <= 0 {
		o.tooLarge = true
		return len(value), nil
	}
	if len(value) > available {
		_, _ = o.buffer.Write(value[:available])
		o.tooLarge = true
	} else {
		_, _ = o.buffer.Write(value)
	}
	select {
	case o.notify <- struct{}{}:
	default:
	}
	return len(value), nil
}

func (o *boundedOutput) snapshot() (string, int, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buffer.String(), o.buffer.Len(), o.tooLarge
}

func (o *boundedOutput) Len() int {
	_, size, _ := o.snapshot()
	return size
}

func (o *boundedOutput) String() string {
	value, _, _ := o.snapshot()
	return value
}

func copyOutput(readers *sync.WaitGroup, readErrors chan<- error, output *boundedOutput, source io.Reader) {
	defer readers.Done()
	if _, err := io.Copy(output, source); err != nil {
		readErrors <- err
	}
}

func waitForPrompt(
	ctx context.Context,
	output *boundedOutput,
	readErrors <-chan error,
	promptPattern *regexp.Regexp,
	cursor *int,
) error {
	for {
		transcript, size, tooLarge := output.snapshot()
		if tooLarge {
			return errors.New("switch output exceeded the configured limit")
		}
		if *cursor < size {
			match := promptPattern.FindStringIndex(transcript[*cursor:])
			if match != nil {
				*cursor += match[1]
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-readErrors:
			if err != nil {
				return errors.New("switch SSH output stream closed")
			}
			return errors.New("switch SSH output stream closed")
		case <-output.notify:
		}
	}
}
