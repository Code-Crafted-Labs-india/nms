# Network Management System (NMS)

This repository contains a single-site NMS prototype: a Go API and background
workers, a Telegraf collector, a TimescaleDB/PostgreSQL database, and a React
operator interface. The checked-in Compose configuration and Telegraf targets
are built around a simulated network. The implementation and production gaps
are documented explicitly; this repository does not claim scale or production
readiness without a deployment-specific pilot.

## Architecture and implementation guide

[`docs/architecture.md`](docs/architecture.md) is the code-aligned guide to
the current architecture. It includes a repository tree with file
responsibilities, a current-versus-planned architecture graph, startup and
data flows, API/authentication, and known gaps.

The shorter operational workflow is in [`docs/running.md`](docs/running.md).
The desired product capabilities and their proposed delivery sequence are in
[`docs/product-future-scope.md`](docs/product-future-scope.md). Planned scope is
not a statement that those features are implemented or committed for delivery.

## 🚀 Deployment & Operational Verification

For complete setup, development, verification, shutdown, and troubleshooting
instructions, see [`docs/running.md`](docs/running.md).

For a real-device pilot and production-readiness checklist, see the
[`real-world deployment guide`](docs/real-world-deployment.md). The checked-in
Compose and Telegraf configurations are for the simulated demo environment and
must be adapted and security-reviewed before polling real equipment.

<<<<<<< HEAD
PRL-specific requirements and response drafts are kept separate from the
product roadmap: see [`docs/client-requirements-gap-plan.md`](docs/client-requirements-gap-plan.md)
and [`docs/client-response-and-delivery-estimate.md`](docs/client-response-and-delivery-estimate.md)
only when working on that client evaluation.
=======
The PRL client-specification gap analysis and staged delivery plan are in
[`docs/client-requirements-gap-plan.md`](docs/client-requirements-gap-plan.md).
The client-facing response draft, indicative timeline, assumptions, and
internal delivery checklist are in
[`docs/client-response-and-delivery-estimate.md`](docs/client-response-and-delivery-estimate.md).

The commercial product evaluation baseline and qualification checklist are in
[`docs/commercial-nms-evaluation.md`](docs/commercial-nms-evaluation.md).

The active scope is limited to clauses 1–13 of the supplied PRL
specification. The authoritative compliance matrix and staged plan are in
[`docs/client-requirements-gap-plan.md`](docs/client-requirements-gap-plan.md).
Items outside that specification are out of scope unless PRL approves them.
>>>>>>> feat/commercial-nms-adoption

### Secure React command center

The operator UI is a static React/TypeScript application built with Bun, Vite,
and Tailwind CSS. It is available at `http://127.0.0.1:3000` by default;
Grafana remains engineering-only at `http://127.0.0.1:3001`.

Create local secrets before starting the stack:

```bash
cp .env.example .env
# Replace every placeholder. Generate NMS_JWT_SECRET with:
openssl rand -hex 32
# Start the database and create the first administrator interactively:
docker compose run --build --rm -it nms-middleware /usr/local/bin/nms-middleware bootstrap-admin -username admin
# Start the NMS services:
docker compose up --build -d
```

Sign in with the username and password created by the one-time bootstrap
command. The password is prompted interactively and is never passed in command
arguments. JWT secret rotation and account management instructions are in
[`docs/running.md`](docs/running.md). For any networked deployment, terminate
approved TLS in front of the UI and complete the controls in
`docs/ui-security-baseline.md`; the loopback HTTP binding is development only.

### Publish deployment images to Docker Hub

The middleware and UI images are tagged as `ritiklrt/nms-middleware` and
`ritiklrt/nms-ui`. Authenticate with a Docker Hub access token using Docker's
interactive login, then push a versioned multi-platform tag:

```bash
docker login --username ritiklrt
./scripts/push-images.sh 1.0.0
```

The script pushes both the requested tag and `latest` for `linux/amd64` and
`linux/arm64`. To target a different platform set, pass it as the second
argument, for example `./scripts/push-images.sh 1.0.0 linux/amd64`.

On the deployment host, set the same version tag and pull/start the NMS
services without building from source:

```bash
export NMS_IMAGE_TAG=1.0.0
docker login --username ritiklrt
docker compose pull nms-middleware nms-ui
docker compose up --no-build -d timescaledb telegraf-config-volume-init nms-middleware telegraf nms-ui
```

Keep `.env`, `migration.sql`, and the reviewed Telegraf configuration with the
deployment files. The command above omits mock devices and Grafana; add those
services only when they are wanted in that environment.

### Complete Environment Initialization

Spin up the coordinated core pipeline infrastructure stack using Docker Compose:

```bash
# Bring up the stack without deleting the database volume or historical metrics
docker compose up --build -d
```

The Grafana image is built locally with the NMS logo in place of Grafana's
sidebar, sign-in, and browser icon assets. To use a different logo, replace
`grafana/branding/nms-logo.svg`, regenerate the two PNG files in that folder,
and rebuild the `grafana` service.

The TimescaleDB container applies `migration.sql` automatically when a new,
empty database volume is initialized. Grafana dashboards are stored as JSON
under `grafana/provisioning/dashboards/json`, so they are recreated from source
even if the Grafana data volume is replaced.

### Load dashboard sample data

For development or demonstrations, load the repeatable sample dataset after
the database is healthy:

```bash
docker compose exec -T timescaledb \
  psql -U postgres -d nms_db -v ON_ERROR_STOP=1 -f /dev/stdin \
  < db/sample_data.sql
```

The sample seed is not applied automatically and must not be run against a
production database. Production isolation and security work is tracked in
`docs/security-hardening-future-scope.md`.

The running mock devices expose SNMP and ICMP for the demo configuration.
Middleware generates Telegraf targets from monitored inventory; the base
`telegraf.conf` contains only agent/output settings. This validates the demo
pipeline, not vendor compatibility or real-network readiness. Current generated
SNMP supports v1/v2c and generic system/IF-MIB/LLDP polling. Communities remain
plaintext, SNMPv3 and CIDR discovery are not implemented, and vendor CPU/memory
profiles need to be added and validated. Follow
[`docs/real-world-deployment.md`](docs/real-world-deployment.md) for a real
device pilot. The UI's persistent Device mode selector scopes polling to
`mock-*` devices in TEST mode or enabled enrolled non-mock devices in
PRODUCTION mode; review inventory before switching.



### Streaming the Real-time Event Pipeline Logs

To verify that the Go application loop and the database integration layer are writing transactions correctly, monitor the container stream output:

```bash
docker compose logs -f nms-middleware
```



### Manual Metric Inspection via Interactive Shell

Log straight into the relational engine to assert that raw metrics are correctly writing down to disk:

```bash
# Connect directly to the underlying database engine console instance
docker exec -it nms-timescaledb psql -U postgres -d nms_db
```

```sql
-- Query the time-series hypertable to assert metric ingestion
SELECT time, device_id, icmp_status, icmp_rtt_ms 
FROM device_health_metrics 
ORDER BY time DESC 
LIMIT 4;
```
