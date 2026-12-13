# Running NMS

## Prerequisites

- Docker Engine with Docker Compose v2
- Bun 1.3 or newer only when developing the UI outside Docker
- Go 1.25 or newer only when developing the middleware outside Docker

The normal deployment path uses Docker and does not require Bun or Go on the
host.

## First-time secure setup

Copy the environment template:

```bash
cp .env.example .env
```

Generate three different random values:

```bash
openssl rand -hex 32
openssl rand -base64 48
openssl rand -base64 48
```

Put them in `.env` as `NMS_JWT_SECRET`, `DB_PASSWORD`, and
`GRAFANA_ADMIN_PASSWORD`. Do not reuse values. The `.env` file is ignored by
Git and must not be committed.

The default bind address is `127.0.0.1`. Keep it that way for local operation.
For network access, place the application behind an approved TLS and identity
gateway before changing `NMS_BIND_ADDRESS`.

Review [the data boundary and outbound traffic](data-boundary.md) before
deployment. NMS stores operational data locally and disables its identified
optional phone-home features, while still sending SNMP and ICMP to configured
devices. Enforce device-only egress with customer firewall rules.

## Create the first administrator

From the repository root:

```bash
docker compose run --build --rm -it nms-middleware /usr/local/bin/nms-middleware bootstrap-admin -username admin
```

The command runs database schema setup and prompts twice for an administrator
password without echoing it or exposing it in process arguments. It can only
succeed while no user account exists. Replace `admin` with the desired
lowercase username. The first admin is assigned the protected built-in `admin`
role, which can create users and custom roles from the permission catalog.

## Start the complete stack

```bash
docker compose up --build -d
docker compose ps
```

After changing UI or API source, rebuild and replace the running containers with:

```bash
docker compose up -d --build --force-recreate nms-ui nms-middleware
```

`docker compose build` alone only creates updated images; it does not replace
containers already serving the old images. This command preserves the database
volume and historical metrics.

Wait until TimescaleDB is healthy and the remaining services show as running.
The initial image build can take several minutes.

Open:

- Command center: `http://127.0.0.1:3000`
- Engineering Grafana: `http://127.0.0.1:3001`

Sign in to the command center with the administrator username and password.
Passwords are stored as Argon2id hashes. The UI receives an eight-hour JWT in
an HttpOnly, SameSite=Strict cookie; the session is checked against PostgreSQL
on each request so a second login or account/role change revokes prior access.

Use the **Device mode** selector in the top bar to choose the global polling
scope. New installations start in **TEST**, which includes monitored devices
 whose hostname begins `mock-`. **PRODUCTION** includes monitored, enrolled
devices whose hostname does not begin `mock-`; the UI asks for confirmation
because real SNMP/ICMP collection may begin. Unknown discovered records are
excluded until they are enrolled as a supported device model. Changes persist
across restarts. Telegraf updates its target file within about 15 seconds;
allow the next ICMP/alarm cycles to complete before judging the dashboard.
The selector changes polling scope only; it does not start or stop mock
containers. Check Fleet inventory before switching to production.

`NMS_JWT_SECRET` is a signing key, not a login credential. Keep it only in the
Git-ignored `.env` or an approved secrets manager. To rotate it, generate a
replacement and update `NMS_JWT_SECRET` in `.env`, then recreate the middleware:

```bash
openssl rand -hex 32
docker compose up -d --force-recreate nms-middleware
```

All existing sessions are invalidated by secret rotation. User passwords and
roles can be managed from **Access control** by an administrator; do not
re-run the bootstrap command after the first account exists.

## Verify ingestion

Follow the collector and middleware logs:

```bash
docker compose logs --tail=100 telegraf nms-middleware
docker compose logs -f telegraf nms-middleware
```

Verify that the database is receiving records:

```bash
docker compose exec timescaledb psql -U postgres -d nms_db -c \
  "SELECT COUNT(*) AS health_samples FROM device_health_metrics;"

docker compose exec timescaledb psql -U postgres -d nms_db -c \
  "SELECT COUNT(*) AS interface_samples FROM interface_performance_metrics;"
```

The command center refreshes every 15 seconds. Allow at least one polling cycle
after all containers have started.

The topology collector walks the standard LLDP-MIB remote systems table for
monitored inventory targets. The middleware generates these targets and
Telegraf watches the shared generated-config volume; do not edit target lists
in `telegraf.conf`. Devices must have LLDP enabled and
the configured SNMP credentials must be allowed to read LLDP-MIB. The bundled
mock `snmpd` agents do not implement LLDP, so startup seeds a fixed illustrative
topology among the `mock-*` devices. These mock-only links are refreshed on
every middleware startup (including after a new build with a reused database
volume) and are retained by the topology expiry worker. Production inventory
does not receive synthetic links; production graph results remain sourced from
LLDP. Newly enrolled devices are reconciled into Telegraf's target list within about
15 seconds. The generator supports only SNMPv1/v2c, and it skips unsupported
versions or blank communities. Communities are presently stored in plaintext
in the database and generated file. SNMPv3, protected credential profiles,
config validation/rollback, and subnet scanning are not implemented.

The Fleet inventory page supports adding, editing, and deleting devices. New
devices must use a model in the middleware's supported hardware catalog.
SNMP community values are write-only in the UI: an existing value is never
returned to the browser, and leaving the edit field blank preserves it. New
devices require an explicit read-only community; the form no longer defaults
to `public`. The credential-profile workflow and connectivity preflight described in
`product-future-scope.md` are not implemented yet.

## Optional demonstration data

The mock devices generate live ICMP and SNMP telemetry, and the illustrative
mock topology is seeded automatically when the middleware starts. To additionally
load the repeatable historical telemetry and alert demonstration dataset:

```bash
docker compose exec -T timescaledb \
  psql -U postgres -d nms_db -v ON_ERROR_STOP=1 -f /dev/stdin \
  < db/sample_data.sql
```

Do not load sample data in a production database.

## UI development with Bun

Keep the Docker database and middleware running. The middleware is intentionally
not published to the host in the hardened Compose configuration, so expose it
temporarily using a development-only override:

```yaml
# compose.dev.yaml
services:
  nms-middleware:
    ports:
      - "127.0.0.1:8080:8080"
```

Start the backend with the override:

```bash
docker compose -f docker-compose.yml -f compose.dev.yaml up -d timescaledb nms-middleware telegraf
```

Then start Vite:

```bash
cd ui
bun install --frozen-lockfile
bun run dev
```

Open `http://127.0.0.1:5173`. Vite proxies `/api` to
`http://127.0.0.1:8080`. Delete the temporary override when it is no longer
needed; never expose port 8080 on an untrusted interface.

## Build and test

```bash
go test ./...
go vet ./...

cd ui
bun run lint
bun run build
bun audit --production
```

Validate the resolved Compose file before deployment:

```bash
docker compose config --quiet
```

## Stop and restart

Stop containers while retaining database and Grafana volumes:

```bash
docker compose down
```

Start them again:

```bash
docker compose up -d
```

Do not add `-v` unless the intention is to permanently remove stored database
and Grafana data.

## Troubleshooting an empty dashboard

1. Confirm every container is running with `docker compose ps`.
2. Check `telegraf` logs for SNMP or PostgreSQL errors.
3. Check `nms-middleware` logs for migration, database, or ICMP errors.
4. Run the two database count queries above.
5. Verify the selected devices have `is_monitored = TRUE`.
6. Verify the browser is using port 3000, not the engineering Grafana port.
7. Restart only the affected service after correcting its configuration:

```bash
docker compose restart telegraf
docker compose restart nms-middleware
```

If the database volume was created using a different `DB_PASSWORD`, changing
the `.env` value alone will not change PostgreSQL's existing password. Restore
the original secret or rotate the database role password deliberately; do not
delete the volume merely to bypass the mismatch.

## Production boundary

The included loopback deployment is a hardened development baseline, not a
military or government authorization to operate. Before production, complete
the TLS, organizational SSO/MFA, SNMPv3, database mTLS, image pinning, audit,
testing, and accreditation work listed in
[`ui-security-baseline.md`](ui-security-baseline.md).
