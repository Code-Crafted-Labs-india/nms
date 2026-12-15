# Engineering handoffs

## 2026-12-15 — Backend → QA and DevOps

Produced: `credentialstore/openbao.go`, `credentialstore/openbao_test.go`,
`switchssh/client.go`, `switchssh/client_test.go`, strategy-based command
rendering in `handlers/configuration.go`, and updates to
`docs/architecture.md`, `docs/project-datasheet.md`,
`docs/real-world-deployment.md`, and `PROJECT_STATUS.md`.

Decisions made:

- Use OpenBao KV v2 over HTTPS for the initial SSH credential-provider
  contract. Read the token from an owner-only file intended to be populated by
  OpenBao Agent; require pinned SSH host-key fingerprints per device.
- Use an interactive SSH transport with bounded input/output and prompt
  detection. Keep it disconnected from the run-plan API until a
  device-specific execution lifecycle is implemented.
- Preserve per-profile strategy command rendering. Existing ATS and Routing
  Switch syntax is not hardware-qualified by this work.

Open questions / risks:

- OpenBao Agent authentication, deployment, token policy, and Compose secret
  mount are not configured.
- The SSH transport has only been exercised against a local test SSH server;
  no vendor CLI, physical switch, backup, approval, verification, or rollback
  behavior has been validated.
- A named hardware model, firmware, management path, and vendor-supported
  command/recovery references are required before enabling a live write path.

Checks run:

- `go test -race ./...` — passed.
- `go vet ./...` — passed.
- `git diff --check` — passed.
