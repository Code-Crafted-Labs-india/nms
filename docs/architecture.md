# NMS architecture: current implementation

This document explains the behavior in the checked-in code and Compose files.
It is a guide for reading and changing the system, not a claim that every
feature required for a production NMS is complete. For the actual local startup
procedure, see [running.md](running.md). For the real-network pilot checklist,
see [real-world-deployment.md](real-world-deployment.md).

## 1. Current architecture at a glance

```mermaid
flowchart LR
  D[Managed devices] -->|SNMP polls, generated from monitored inventory| T[Telegraf]
  D -->|ICMP echo, inventory-driven| P[Go ping worker]
  T -->|PostgreSQL output| DB[(TimescaleDB / PostgreSQL)]
  P -->|health samples| DB
  DB --> DISC[Go discovery worker]
  DB --> TOPO[Go topology worker]
  DB --> AL[Go alarm evaluator]
  DB --> API[Go REST API]
  DISC --> DB
  TOPO --> DB
  AL --> DB
  UI[Browser: React UI] -->|same-origin /api proxy| NG[Nginx in nms-ui]
  NG --> API
  GF[Grafana: engineering aid] --> DB
```

The graph below separates the checked-in implementation from the roadmap in
[`product-future-scope.md`](product-future-scope.md). Solid arrows and green
nodes describe current behavior; amber nodes identify existing but incomplete
paths; dashed arrows and blue nodes are planned capabilities, not delivered
features.

```mermaid
flowchart LR
  DEV[Managed switches and routers]
  T[Telegraf<br/>SNMPv1/v2c, IF-MIB, LLDP]
  P[Go ICMP worker]
  DB[(TimescaleDB / PostgreSQL)]
  W[Go workers<br/>discovery, topology, alarms]
  API[Go REST API<br/>inventory, dashboard, alarm lifecycle, audit, templates, drafts]
  UI[React operator UI]
  NG[Nginx API proxy]
  GF[Grafana engineering dashboards]
  DRAFT[Configuration templates and draft plans<br/>no device execution]

  DEV -->|inventory-generated polling| T
  DEV -->|reachability checks| P
  T --> DB
  P --> DB
  DB --> W
  W --> DB
  DB --> API
  UI --> NG --> API
  API --> DRAFT --> DB
  DB --> GF
  DB --> INCIDENTS[Alarm lifecycle<br/>acknowledge/suppress/resolve]
  INCIDENTS --> DB
  API --> INCIDENTS

  subgraph Planned["Planned product scope — not implemented"]
    SEC[Protected credentials<br/>SNMPv3 and vendor profiles]
    NORM[Canonical telemetry<br/>and poll health]
    EVENTS[Trap and syslog ingestion]
    NOTIFY[Alarm notifications and assignment]
    CONFIG[Approved configuration management<br/>vendor adapters, backup, diff, rollback]
    REPORTS[Configurable dashboards,<br/>reports and service views]
  end

  SEC -.-> T
  T -.-> NORM
  DEV -.-> EVENTS
  NORM -.-> NOTIFY
  EVENTS -.-> NOTIFY
  INCIDENTS -.-> NOTIFY
  API -.-> CONFIG
  CONFIG -.-> DEV
  API -.-> REPORTS

  classDef done fill:#173d35,stroke:#57d3a0,color:#e7fff5
  classDef partial fill:#45391b,stroke:#f0bb55,color:#fff6dd
  classDef planned fill:#172d4a,stroke:#72a7ff,color:#eaf2ff
  class DEV,T,P,DB,API,UI,NG,GF done
  class W,DRAFT,INCIDENTS partial
  class SEC,NORM,EVENTS,NOTIFY,CONFIG,REPORTS planned
```

Telegraf's base settings and PostgreSQL output are in
[`../telegraf.conf`](../telegraf.conf). The Go process generates Telegraf SNMP
and Telegraf ICMP inputs from monitored inventory into a shared volume; a local
Telegraf config watcher reloads when that file changes. The Go process also
reads inventory for its own ICMP sweeps and alarm evaluation. Both processes
write to the same database. The React application uses the Go API through
Nginx. Grafana is present as an engineering aid; the operator application is
the React UI.

## 2. Compose services and network boundaries

The authoritative configuration is [`../docker-compose.yml`](../docker-compose.yml).

| Service | Role | Network attachment / exposure |
|---|---|---|
| `timescaledb` | PostgreSQL 15 with TimescaleDB, persistent database volume | `data_net` (`internal: true`); port 5432 is not published to the host |
| `telegraf` | Polls SNMP and Telegraf ICMP targets generated from monitored inventory; inserts metrics | `nms_net` and `data_net`; reads generated config from a read-only named volume |
| `nms-middleware` | Go API, ICMP worker, Telegraf target generator, discovery, topology, and alarm workers | `nms_net`, `data_net`, `app_net`; container port 8080 is exposed internally, not host-published; writes generated config to a named volume |
| `nms-ui` | Static React build served by Nginx; proxies `/api/` to Go | `app_net`; host bind defaults to `127.0.0.1:3000` |
| `mock-*` | Simulated SNMP/ICMP agents for the demo lab | Static addresses on `nms_net` |
| `grafana` | Optional engineering dashboards | `data_net`; host bind defaults to loopback port 3001 |

The Compose DB and Telegraf image tags use `latest` tags today. The middleware
and UI containers use read-only filesystems, drop Linux capabilities, and set
`no-new-privileges`; those container controls do not replace network policy,
TLS, secrets management, backups, or host hardening. `DB_PASSWORD` and
`NMS_JWT_SECRET` are supplied from `.env`; the DB DSN currently sets
`sslmode=disable`, which is suitable only for the private Compose network unless
the deployment changes the database transport design.

Browser request path:

1. The browser loads the static UI from `nms-ui` at port 3000.
2. The UI calls relative `/api/...` URLs, with same-origin cookies.
3. Nginx forwards `/api/session` and `/api/` to `nms-middleware:8080` on
   `app_net`.
4. Middleware queries or mutates PostgreSQL over `data_net`.

The backend listens on `:8080` because other containers need to reach it. The
Compose file does not publish that port to the host.

## 3. Startup sequence and ownership

Read [`../main.go`](../main.go) top to bottom to follow process startup:

1. The separate `bootstrap-admin` CLI command opens the database, runs schema
   synchronization, seeds the permission catalog, and interactively creates
   the first administrator if no users exist.
2. Normal startup parses `-db-dsn` and `-env`; `NMS_DB_DSN` provides the
   default DSN. The production flag selects JSON logging; otherwise logs are
   text.
3. Open and ping a `pgxpool` (maximum 25, minimum 5 connections), create the
   signal-cancelled root context, run `db.RunMigrations`, and seed RBAC.
4. Create the JWT session store using `NMS_JWT_SECRET`, then install the audit
   recorder before launching engines.
5. Start ICMP sweeps every 15 seconds, topology sync every 30 seconds, device
   discovery every minute, and five alarm workers with a 30-second evaluation
   tick.
6. Register HTTP routes and start the API on `:8080`.
7. On SIGINT/SIGTERM, stop the HTTP listener gracefully (up to 10 seconds) and
   close the DB pool. Worker loops observe the root context.

`migration.sql` initializes a fresh DB through the PostgreSQL image's
entrypoint. `db.RunMigrations` runs on every middleware start as an additional,
application-owned schema synchronization pass. It is separate from the SQL
file: for existing DBs, it patches a selected set of tables/columns and seeds
`device_models`; it is not a general migration-version framework. Read both
[`../migration.sql`](../migration.sql) and [`../db/db.go`](../db/db.go) before
changing schema behavior.

## 4. Telemetry pipeline

### SNMP and Telegraf

[`../telegraf.conf`](../telegraf.conf) contains the agent settings and database
output. The generated file is written by [`../telegrafconfig/config.go`](../telegrafconfig/config.go)
to the `telegraf_generated` Docker volume. It creates these input tracks for
monitored devices:

| Track | Current collection | Destination / consumer |
|---|---|---|
| ICMP | `inputs.ping` against monitored inventory IPs, every 15 seconds, two probes | Telegraf PostgreSQL output table `device_health_metrics` (raw plugin fields) |
| Device identity/uptime/resource | SNMPv1/v2c, standard `sysName`, `sysUpTime`, `sysDescr`, `sysObjectID`, plus Cisco CPU/memory MIB fields | `snmp_device_health`; identity/freshness, firmware fallback, and observed resource data. Vendor coverage is not universal |
| Interfaces | IF-MIB interface table: admin/oper, speed/high speed, HC and legacy counters, errors/discards | `interface_performance_metrics`; device detail currently reads these raw rows |
| LLDP | LLDP remote-system table every 60 seconds | `snmp_lldp_topology`; Go topology worker |

The PostgreSQL output flush interval is 10 seconds. The generator reads
`snmp_version` and `snmp_community` from monitored `devices`, excludes generic
`unknown_discovered` records until they are explicitly enrolled as a supported
model, groups targets with matching credentials, and generates separate SNMP input instances for
health, interfaces, and LLDP. It currently supports `v1` and `v2c`; SNMPv3 is
skipped because the schema does not store SNMPv3 security credentials. New or
updated inventory is checked every 15 seconds, and Telegraf watches the shared
config directory using filesystem notifications.

Communities are currently stored in plaintext in `devices.snmp_community` and
appear in the generated config file. The file is mode 0640 in a Docker volume
readable by the middleware and Telegraf group, but this is not encrypted
credential storage. For a production deployment use approved secret storage
and restrict access to the database, Docker host, and volume. The generated
configuration polls Cisco CPU and memory pool MIB fields where supported.
Other models require vendor-specific OIDs and units, and unsupported values
must remain unknown rather than inferred.

This is inventory-driven polling, not subnet scanning. An operator must add a
device through the inventory UI first. The existing telemetry discovery worker
can create generic `unknown_discovered` records from observed SNMP telemetry;
the target generator deliberately excludes those rows. The service does not
discover unknown routers on a CIDR range or provide a pending-candidate
approval queue.

### Test/production device mode

The authenticated UI selector changes the persistent `monitoring_mode` value
in `nms_runtime_settings`. A fresh installation starts in `test` mode. In test
mode, Telegraf polling, Go ICMP sweeps, alarm evaluation, dashboard data, and
Fleet inventory are scoped to monitored hostnames beginning `mock-`. In
production mode, those paths use monitored, enrolled devices whose hostname
does not begin `mock-`. `unknown_discovered` records are excluded from both
mode until an operator enrolls them as a supported model. The UI asks for
confirmation before switching and displays the number of monitored devices in
the target scope. Telegraf reconciles the changed target set within about 15
seconds; ICMP and alarm loops use their normal intervals. The mode is global
for this NMS instance and survives restarts.

This naming convention is the current test/production boundary. Use `mock-`
only for lab agents. Switching to production starts collection for every
enabled enrolled non-mock device, so use the selector only after checking the
inventory and device ACLs.

Telegraf emits raw SNMP interface samples into `interface_performance_metrics`
with `agent_host`, `ifIndex`, `ifDescr`, and mixed-case SNMP field names. That
table also has normalized columns such as `interface_id`, `rx_bytes_delta`,
and `if_oper_status`, but Telegraf does not populate those normalized columns.
Quoted identifiers matter: SQL must spell fields such as `"ifIndex"` with the
same case.

### Go ICMP worker

[`../ping/pinger.go`](../ping/pinger.go) queries monitored `devices`, launches
one goroutine per device, sends an ICMP echo with a two-second socket deadline,
and inserts `icmp_status`, `icmp_rtt_ms`, and `icmp_packet_loss` into
`device_health_metrics`. It performs a sweep immediately on startup and then
each configured interval (15 seconds in `main.go`). The worker creates an ICMP
socket for each target. It does not use Telegraf's static `inputs.ping` list.

### Discovery worker

[`../discovery/discovery.go`](../discovery/discovery.go) checks recent
`snmp_interface.agent_host` values once a minute. If an IP is missing from
`devices`, it inserts a generic record named `discovered-<ip>` with type
`unknown_discovered`, SNMPv2c, community `public`, and monitoring enabled. It
does not identify the real vendor/model, populate interfaces, or add the host
to Telegraf's target list. Because it uses the raw telemetry table, a successful
Telegraf poll must already have happened before it can discover the address.

### Topology worker

[`../topology/topology.go`](../topology/topology.go) queries LLDP rows no older
than five minutes, resolves local and remote names against `devices`, and
upserts visible edges into `network_topology`. It derives the local port from
the LLDP local port field or the second component of the Telegraf row index.
Unresolved neighbors are skipped. Edges not refreshed in five minutes are
deleted except for synthetic mock-to-mock edges seeded at middleware startup;
`network_topology` is therefore a current graph, not a topology event history.
Devices need LLDP enabled and readable with the configured SNMP credentials.

The dashboard renders inventory and discovered endpoints in role lanes and
supports search by hostname, address, or location plus role and health filters.
The graph uses a scrollable SVG canvas so larger inventories do not collapse
into one fixed-size ring. VLAN membership is not present in the topology payload:
VLAN and switchport operations, including plans generated from reusable
templates, are saved as command drafts only. They do not update device state,
so the UI labels VLAN overlays unavailable instead of fabricating membership.

## 5. Database model and data ownership

The exact starting schema is [`../migration.sql`](../migration.sql); Telegraf
may create/extend output tables depending on its version and metric fields.

| Table | Intended role | Current writer / consumer notes |
|---|---|---|
| `devices` | Inventory: address, hostname, type, location, asset tag, serial, CPU model, firmware, memory, SNMP settings, monitored flag | Migration seed, API CRUD, discovery; ICMP and alarm workers read it |
| `nms_runtime_settings` | Persistent global polling mode (`test` or `production`) | Mode selector API writes it; Telegraf/ICMP/alarm/API queries use it to select device scope |
| `device_models` | Model catalog used to validate device CRUD | Seeded by `db.RunMigrations`; read by catalog API and device form |
| `interfaces` | Canonical relational interface records linked to a device | Schema exists; current discovery does not populate it automatically |
| `device_health_metrics` (hypertable) | ICMP results and schema fields for health telemetry | Go ping writes device-linked ICMP rows; Telegraf ping may write plugin rows with different fields; dashboard queries device-linked rows |
| `interface_performance_metrics` (hypertable) | Raw IF-MIB rows plus reserved normalized columns | Telegraf writes raw SNMP fields. Device detail derives bps/utilization from the latest two samples by `agent_host` + `ifIndex` |
| `snmp_device_health` (hypertable) | System identity/uptime plus vendor resource samples | Telegraf writes standard identity and Cisco CPU/memory MIB fields; firmware may be derived from `sysDescr`, and device detail shows the latest health observation timestamp |
| `snmp`, `snmp_interface`, `snmp_lldp_topology` (hypertables) | Generic system, interface, and LLDP raw telemetry | Telegraf writes; discovery reads `snmp_interface`, topology reads LLDP table. The active IF-MIB table is named `interface_performance_metrics` rather than `snmp_interface` |
| `network_topology` | Current LLDP edge list | Topology worker writes; dashboard API reads |
| `network_events` (hypertable) | Alarm instances with event type, severity, acknowledgement, timed suppression, resolution state and timestamp | Alarm strategies insert/auto-resolve; operator API can acknowledge, suppress, and resolve with notes |
| `audit_events` | Request metadata for authentication and protected API activity | Session/auth middleware and `AuditActivity`; bounded read API |
| `configuration_templates` | Reusable vendor/model/OS metadata and command sets | Template API writes; run-plan API reads; no device secrets are stored |
| `configuration_changes` | Saved configuration command plans, status-constrained to `draft` | Legacy VLAN/switchport and template plan APIs write; plan history API reads; not a device config archive |

Database notes for implementation:

- Timescale hypertables are partitioned by `time`; indexes are defined in
  `migration.sql` for common device/interface/time lookups.
- The schema includes some nullable normalized columns for future or alternate
  writers. Their presence does not prove a writer currently fills them.
- The alarm worker's link and admin/oper mismatch strategies join
  `interface_performance_metrics.interface_id` to `interfaces.id`. Telegraf's
  current raw interface rows do not fill `interface_id`, and the current
  discovery code does not populate `interfaces`. Therefore these two alarm
  strategies require that normalized relationship to be populated by another
  path before they can evaluate those raw Telegraf rows.
- `device_health_metrics` also receives Telegraf ping plugin metrics. Confirm
  which columns are populated by the deployed Telegraf/PostgreSQL output version
  before relying on those rows; the Go worker is the explicit writer for the
  device-linked ICMP columns used by device-down evaluation.
- The high-CPU alarm reads `device_health_metrics.cpu_utilization`. The current
  Telegraf health track writes `cpu_idle`/`cpu_load_1` to
  `snmp_device_health`, and the Go ping worker does not write CPU data. Unless
  another writer fills `cpu_utilization`, the configured high-CPU strategy has
  no CPU input to evaluate.
- Seed rows in `migration.sql` are demo inventory. A real deployment must
  review/remove demo records and confirm schema behavior before using an
  existing database.
- `network_events` has a runtime-added `id` column for alarm detail and lifecycle
  mutations, plus acknowledgement, suppression, and resolution-note fields.
  Fresh databases receive these columns from `migration.sql`; existing databases
  receive selected repairs from `db.RunMigrations`.

## 6. Alarm evaluation

[`../alert/evaluator.go`](../alert/evaluator.go) runs a 30-second producer tick,
loads all monitored device IDs, and sends jobs to a buffered queue serviced by
five workers. Each worker invokes every strategy for its device. Strategies
and thresholds are registered in `main.go` and implemented in
[`../alert/strategiesImpl.go`](../alert/strategiesImpl.go).

| Alarm ID | Check performed in current code | Current severity / recovery behavior |
|---|---|---|
| 1 | ICMP samples from the previous minute; alarm if all available statuses are down; silence suppresses alarm | Critical; clears when at least one sample succeeds |
| 2 | Latest recent normalized interface status; `ifOperStatus=2` unless administratively down | Warning; clears when oper status returns up |
| 3 | Average `device_health_metrics.cpu_utilization` over two minutes exceeds 85% | Critical; clears at 80% or lower |
| 4 | Admin up + oper down in normalized interface rows | Warning; clears when both are up |
| 5 | Average memory utilization computed from `snmp_device_health` over two minutes | Warning at 80%, critical at 95%; clears at 75% or lower |
| 6 | No recent matching SNMP health/interface samples within five minutes | Critical; clears when fresh SNMP data returns |

The same event is generally suppressed through a query for an already-open
device/alarm pair. The database does not enforce a unique active alarm
fingerprint. Alarm ID 2/4 need the normalized interface join described above.
`DeviceDownStrategy` stores a `windowDuration` constructor argument, but its
query currently uses a literal one-minute interval; changing that constructor
argument does not change the query window.
Operators can acknowledge unresolved events, temporarily suppress them for
active dashboard views and open-alert counts, and resolve them with an optional
note. Suppressed events remain stored and reappear after their expiry; clearing
or resolution is unaffected. Assignment and maintenance windows are not yet
implemented. There are no email, SMS, or webhook notifications in this path:
events are stored and displayed through the UI/API. The 19-item client alarm
list is not fully implemented by these six strategies.

## 7. HTTP API, authentication, and audit

Routes are registered in [`../main.go`](../main.go); handlers are in
[`../handlers`](../handlers). The UI API wrapper is
[`../ui/src/api.ts`](../ui/src/api.ts).

| Method and path | Authentication | Handler behavior |
|---|---|---|
| `GET /healthz` | None | Liveness response, HTTP 204 |
| `POST /api/session` | Username and password | Checks same-origin, verifies password hash, issues JWT cookie and CSRF token |
| `GET /api/session` | Session cookie | Returns current CSRF token/session status |
| `DELETE /api/session` | Session + CSRF | Ends session |
| `GET /api/v1/dashboard` | Session | Dashboard aggregates, events, recent series and topology |
| `GET /api/v1/device-models` | Session | Supported model catalog |
| `GET /api/v1/devices` | Session | Inventory; `page`, `page_size`, `q`, `type`, `status`, `monitored` query parameters |
| `GET /api/v1/devices/{id}` | Session | Device identity, latest health, alarms, interface counters and derived live rates |
| `GET /api/v1/devices/{id}/interface-history` | Session | 1/6/24-hour interface receive/transmit rate, utilization, error, and discard deltas |
| `POST /api/devices` | Session + CSRF | Create inventory record |
| `PUT /api/devices/{id}` | Session + CSRF | Edit inventory record |
| `DELETE /api/devices/{id}` | Session + CSRF | Delete inventory record and matching topology edges |
| `POST /api/v1/alarms/{id}/resolve` | Session + CSRF | Manually resolve event row |
| `POST /api/v1/alarms/{id}/acknowledge` | Session + CSRF | Mark an unresolved event acknowledged by the active operator |
| `POST /api/v1/alarms/{id}/suppress` | Session + CSRF | Hide an unresolved event from active views until its 1–10080 minute expiry |
| `POST /api/v1/alarms/{id}/assign` | Session + CSRF | Assign an unresolved event to an operator name |
| `GET /api/v1/notifications` | Session | List alarm notification policies |
| `POST /api/v1/notifications` | Session + CSRF | Create webhook or SMTP email notification policy |
| `GET/POST /api/v1/maintenance-windows` | Session + CSRF | List or create active maintenance windows |
| `POST /api/v1/events/trap` | Session + CSRF | Accept a bounded JSON trap event |
| `GET/POST /api/v1/discovery-groups` | Session + CSRF | List or create discovery rules and dynamic groups |
| `GET /api/v1/reports/inventory.csv` | Session | Download current inventory as CSV |
| `GET/PUT /api/v1/dashboard-layouts` | Session + `dashboard.manage` (CSRF on PUT) | Read or save the authenticated operator's widget layout |
| `GET/POST /api/v1/configuration/archives` | Session + CSRF | List or store configuration archive metadata/content |
| `GET/POST /api/v1/firmware` | Session + CSRF | List or catalog firmware images |
| `GET/POST /api/v1/flows` | Session + CSRF | Read top-talkers or ingest flow samples |
| `GET /api/v1/audit` | Session | Newest-first paginated audit metadata |
| `GET /api/v1/configuration/devices` | Session | Current SNMP identity evidence and detected OS/profile eligibility for each monitored device |
| `GET /api/v1/configuration/plans` | Session | Newest-first list of the latest 100 plans, including execution status and timestamps |
| `POST /api/v1/configuration/plans` | Session + CSRF | Validate and save a VLAN or switchport command preview; never contacts a device |
| `GET /api/v1/configuration/templates` | Session (`configuration.read`) | List reusable command templates |
| `POST /api/v1/configuration/templates` | Session + CSRF (`configuration.templates.manage`) | Create a validated template |
| `PUT/DELETE /api/v1/configuration/templates/{id}` | Session + CSRF (`configuration.templates.manage`) | Update or delete a template |
| `POST /api/v1/configuration/templates/{id}/plans` | Session + CSRF (`configuration.plan.create`) | Validate a selected device and per-run variables, then save an attributed draft; never contacts a device |
| `POST /api/v1/configuration/plans/{id}/execute` | Session + CSRF (`configuration.execute`) | Execute only the constrained Cisco C9200L IOS XE 17.12.4 VLAN-create strategy after exact hostname/operation confirmation |
| `GET /api/v1/permissions` | Session (`roles.manage`) | Fixed application permission catalog |
| `GET/POST /api/v1/roles`, `PUT/DELETE /api/v1/roles/{id}` | Session (`roles.manage`); CSRF for writes | List and manage custom roles; the built-in admin role is protected |
| `GET/POST /api/v1/users`, `PUT /api/v1/users/{id}` | Session (`users.manage`); CSRF for writes | List and manage accounts; role assignment additionally requires `roles.manage` |

`handlers/security.go` issues eight-hour HS256 JWTs and validates each against
the active PostgreSQL session row. A new login replaces the user's prior
session; disabling a user or changing their role invalidates it. Passwords are
stored as Argon2id hashes. The built-in admin role is protected, while custom
roles can receive only permissions from the fixed application catalog.
Permission checks are enforced by API middleware, not only by frontend
navigation; creating an account or changing its role also requires `roles.manage`.
Cookies are HttpOnly and SameSite=Strict; HTTPS requests use a `__Host-` cookie
with Secure. Mutating requests require same-origin and a CSRF token. Nginx adds
browser security headers and rate limits login/API requests.

Audit records contain actor, action, outcome, HTTP method/path, status code and
time. They intentionally omit request bodies and query strings. The recorder is
best effort: a failed audit insert is logged, but does not roll back the API
operation. It is activity logging, not a tamper-proof compliance ledger.

## 8. UI request and view flow

The React application is under [`../ui/src`](../ui/src). `api.ts` is the typed
fetch wrapper and owns the in-memory CSRF token. `App.tsx` manages the views,
authentication state, detail panels and refresh timer. Once authenticated, the
main dashboard data is refreshed every 15 seconds. Nginx serves the built UI
and proxies `/api/` to the middleware. Grafana is separate and is not used by
the React application for its data.

The configuration UI has separate Template Library and Run Configuration
pages. Authorized users can maintain reusable templates with vendor, model,
OS-family/version metadata, profile, notes, and command lines; command lines
may contain up to 20 unique `{{NAME}}` variables. Per-run values are restricted
to a narrow character allowlist. The template plan API requires a fresh SNMP
identity, checks the model case-insensitively and the extracted firmware
version exactly, then saves the rendered commands in `configuration_changes`
as a draft. It does not independently verify template vendor or OS family
against the device. Template management requires
`configuration.templates.manage`; plan creation requires
`configuration.plan.create`. Execution additionally requires
`configuration.execute`, which is separately assignable through RBAC and is
granted to the built-in administrator.

The legacy configuration-plan endpoint also retains VLAN and switchport
command preview generation for documented profiles. Telegraf collects
`sysDescr` and `sysObjectID` with each identity poll; the legacy
configuration-device endpoint uses a system description no older than 15
minutes to identify ATS and Routing Switch profiles. ATS profile IDs include
the reported release (for example, `ats-cli@<version>`); Routing Switch
commands are enabled only for version 3.3.1. The Type 3 ATS-3900-24P6X profile
is enabled only for AOS 3.3.1.1 and uses the documented `config`, `vlan-view`,
and `switchport` command syntax. The supplied private MIB has a version scalar
under its enterprise tree, but its `operate` parent declaration is commented
out and it does not identify the ATS-3900 product; NMS therefore does not poll
that unverified OID. Other Type 3 models and firmware still need qualification.
The execution endpoint is intentionally narrow: it accepts only a new VLAN
plan on a monitored device whose recent SNMP identity resolves to the exact
C9200L IOS XE 17.12.4 profile, with a private management IP and pinned SSH
host-key fingerprints retrieved from OpenBao. The operator must type the
target hostname and confirm the saved operation. The service checks that the
VLAN is absent, applies the strategy-generated commands, verifies the VLAN
name/state, and saves startup configuration. If apply, verification, or save
fails, it attempts to remove the newly created VLAN and verifies that
compensating rollback. Plan status records `running`, `verified`, `rolled_back`,
`rollback_failed`, or `failed`; the UI flags rollback failure for urgent
operator inspection.

This is not a general configuration-management engine. The compensating
rollback covers only a newly created VLAN; there is no encrypted running-config
backup/diff, generic restore, change-approval workflow, firmware deployment,
or physical-device qualification. The SSH local simulator and mocked handler
tests do not establish device behavior. The execution API uses the configured
OpenBao provider, but Compose does not yet provision its Agent/token mount;
configure it explicitly for a native service deployment. Keep live writes off
until an isolated C9200L on the exact IOS XE release has been tested with
console recovery available.

### Credential-store provider contract

The optional OpenBao provider is configured for a native service deployment
with:

- `NMS_OPENBAO_ADDR`: HTTPS URL of the approved OpenBao service.
- `NMS_OPENBAO_TOKEN_FILE`: absolute path to a regular, owner-only file
  populated by OpenBao Agent. The application does not accept a token in an
  environment variable.
- `NMS_OPENBAO_KV_MOUNT`: KV v2 mount (default `secret`).
- `NMS_OPENBAO_DEVICE_PATH_PREFIX`: path prefix (default `nms/devices`); the
  lookup key appends the NMS device ID.

Each KV record must contain exactly one of `password` or `private_key`,
`username`, optional `private_key_passphrase` (key auth only), and one or more
`host_key_fingerprints` values in OpenSSH SHA256 fingerprint form. A narrowly
scoped OpenBao policy should grant `read` only to the per-device records that
the execution service is authorized to access. Do not grant the NMS token
write, delete, policy-management, or broad KV-list rights. The Agent's own
authentication and token sink still need deployment-specific review.

This provider is not a full credential lifecycle integration: no secret
provisioning/rotation UI exists, and it is not wired into the Compose
deployment. Its credentials are consumed only by the restricted Cisco VLAN
execution route when the service is explicitly configured with OpenBao.

To trace a user-visible field end-to-end, follow this chain:

1. UI view and TypeScript type in `ui/src/App.tsx` and `ui/src/api.ts`.
2. Endpoint registration and middleware wrapper in `main.go`.
3. Handler query and response struct in `handlers/*.go`.
4. Writer/query source in `ping/`, `discovery/`, `topology/`, `alert/`, or
   `telegraf.conf`.
5. Columns/indexes in `migration.sql` and any runtime repair in `db/db.go`.

## 9. Repository structure and file responsibilities

This tree lists project source, configuration, documentation, tests, and
operator-facing assets. `node_modules`, build output, and generated runtime
data are not checked in.

```text
nms/
├── .agents/skills/taste/
│   ├── SKILL.md                         Project UI design conventions
│   └── agents/openai.yaml               Skill agent metadata
├── .github/workflows/go.yml             Go CI workflow
├── .dockerignore                        Files excluded from Docker build contexts
├── .env.example                         Local environment variable template
├── .gitignore                           Git exclusions
├── Dockerfile.mock                      Image recipe for mock SNMP agents
├── PROJECT_STATUS.md                    Implementation snapshot and known gaps
├── README.md                            Project overview and documentation entry point
├── docker-compose.yml                   Local services, networks, volumes, and ports
├── dockerfile                           Go middleware container build
├── go.mod, go.sum                       Go module and dependency checksums
├── auth_bootstrap.go                    Interactive one-time first-admin CLI
├── main.go                              Startup, workers, routes, shutdown
├── migration.sql                        Fresh-database schema and demo seed data
├── mock-entrypoint.sh                   Mock-agent container startup
├── telegraf.conf                        Shared Telegraf defaults and database output
├── ucd-sim                              Mock SNMP agent simulator
├── alert/
│   ├── evaluator.go                     Alarm scheduling and worker pool
│   ├── observer.go                      Alarm observation/query helpers
│   ├── strategiesImpl.go                Implemented alarm conditions and recovery
│   ├── strategy.go                      Alarm strategy contract
│   └── types.go                         Alarm types and shared data
├── db/
│   ├── db.go                            Pool, runtime schema setup, model catalog
│   └── sample_data.sql                  Optional demo dataset
├── discovery/
│   └── discovery.go                     Discovery from observed SNMP interface rows
├── docs/
│   ├── architecture.md                  Current architecture, graph, tree, code map
│   ├── client-clarification-questions-draft.md
│   │                                     Questions-only client email draft
│   ├── client-requirements-gap-plan.md  PRL-specific compliance gaps and gates
│   ├── client-response-and-delivery-estimate.md
│   │                                     PRL-specific response draft and estimate
│   ├── data-boundary.md                 App traffic and outbound-data boundaries
│   ├── product-future-scope.md          Product backlog and proposed release sequence
│   ├── real-world-deployment.md         Real-device pilot and deployment checklist
│   ├── running.md                       Setup, run, test, and troubleshooting guide
│   ├── security-hardening-future-scope.md
│   │                                     Deployment security backlog
│   └── ui-security-baseline.md          Current UI security controls and requirements
├── grafana/
│   ├── Dockerfile                       Branded Grafana image build
│   ├── branding/
│   │   ├── apple-touch-icon.png          Apple touch icon
│   │   ├── fav32.png                     Browser favicon
│   │   └── nms-logo.svg                  NMS logo
│   └── provisioning/
│       ├── dashboards/
│       │   ├── dashboards.yaml           Dashboard provisioning configuration
│       │   └── json/
│       │       ├── interface-engineering.json
│       │       │                           Interface metrics dashboard
│       │       ├── network-topology.json  Topology dashboard
│       │       └── noc-overview.json      NOC overview dashboard
│       └── datasources/
│           └── datasources.yaml           PostgreSQL datasource configuration
├── handlers/
│   ├── audit.go                         Audit event API and request activity recording
│   ├── catalog.go                       Supported device model catalog endpoint
│   ├── configuration.go                 Draft-plan validation and persistence
│   ├── configuration_os.go              Switch identity and profile detection
│   ├── configuration_db_test_helpers_test.go
│   │                                     Configuration handler test doubles
│   ├── configuration_handler_test.go   Configuration plan persistence tests
│   ├── configuration_http_test.go      Configuration HTTP boundary tests
│   ├── configuration_os_test.go        OS/profile detection tests
│   ├── configuration_test.go           Command rendering validation tests
│   ├── dashboard.go                     Dashboard data API
│   ├── devices.go                       Device inventory CRUD and model validation
│   ├── inventory.go                     Fleet and device-detail APIs
│   ├── monitoring_mode.go               Test/production monitoring mode API
│   ├── password.go                      Argon2id hashing and verification
│   ├── password_test.go                 Password hashing and validation tests
│   ├── rbac.go                           Permission catalog, roles, and user APIs
│   ├── rbac_test.go                      User role-assignment authorization tests
│   ├── security.go                      JWT sessions, CSRF, origin checks, security headers
│   └── security_test.go                 Authentication and security tests
├── output/pdf/
│   └── nms-statement-of-work.pdf         Project statement-of-work document
├── ping/
│   └── pinger.go                        Inventory-driven ICMP checks
├── scripts/
│   └── push-images.sh                   Multi-platform image publishing helper
├── telegrafconfig/
│   └── config.go                        Generated Telegraf target configuration
├── topology/
│   └── topology.go                      LLDP neighbor resolution and edge sync
└── ui/
    ├── .dockerignore                     UI Docker build exclusions
    ├── .gitignore                        UI Git exclusions
    ├── .oxlintrc.json                   Frontend lint rules
    ├── Dockerfile                       UI build and static serving image
    ├── README.md                        UI-specific development notes
    ├── bun.lock                         Frontend dependency lockfile
    ├── index.html                        Browser document shell
    ├── nginx.conf                       Static UI server and API reverse proxy
    ├── package.json                      Frontend dependencies and scripts
    ├── tsconfig.app.json                 Application TypeScript settings
    ├── tsconfig.json                     Shared TypeScript settings
    ├── tsconfig.node.json                Vite/tooling TypeScript settings
    ├── vite.config.ts                   Vite build and development configuration
    ├── public/
    │   ├── ccl-logo-dark.png             Dark-background logo
    │   ├── ccl-logo.png                  Primary brand logo
    │   ├── favicon.svg                   Browser favicon
    │   └── icons.svg                     Shared SVG icon set
    └── src/
        ├── App.tsx                       Views, navigation, forms, and UI state
        ├── App.css                       App-level styles
        ├── api.ts                        Typed API client and session/CSRF requests
        ├── index.css                     Global styles and design tokens
        ├── main.tsx                      React application entry point
        └── assets/
            ├── hero.png                  Bundled hero artwork
            ├── react.svg                 Starter React graphic
            └── vite.svg                  Starter Vite graphic
```

In the diagram, “configuration management” means a planned capability, not
the current configuration draft feature. The implemented path saves VLAN and
port VLAN command previews only; no command is sent to a switch.

### Typical coding sequence: add a device metric

1. Verify its device MIB/OID, value type, unit, access and polling cost.
2. Add/configure the generated input/profile in `telegrafconfig/config.go`;
   reserve `telegraf.conf` for shared agent and output settings.
3. Decide whether the data remains raw, or needs a normalized destination and
   an explicit writer/mapping step. Do not assume a matching column is written.
4. Update `migration.sql` and `db/db.go` only if a durable schema change is
   needed; handle both fresh and existing databases.
5. Add query/response logic in the relevant handler or alarm strategy.
6. Add/update TypeScript types and UI rendering.
7. Update this document and `PROJECT_STATUS.md` to state exactly what is
   implemented and what still needs device validation.

### Typical coding sequence: add an alarm

1. Define input data, device/resource identity, data freshness rules, and what
   should happen when telemetry is missing.
2. Implement an `AlarmStrategy` in `alert/`, including duplicate suppression,
   recovery, and severity.
3. Register it in `main.go`; assign a stable alarm ID/event type and update the
   catalog documentation.
4. Confirm that its input fields are actually populated by the deployed writer.
5. Confirm the event is returned by the dashboard/detail API and displayed by
   the UI. Notification delivery is a separate feature.

## 10. What this implementation does not currently provide

- Protected credential profiles, SNMPv3, config validation before activation,
  reload status/rollback, and vendor-specific CPU/memory polling profiles.
- Automatic canonical interface inventory population and normalization of the
  raw Telegraf IF-MIB rows used by the two interface-state strategies.
- The full client alarm list, traps, syslog, email/SMS/webhook delivery, or
  configuration changes pushed to routers/switches. The template and legacy
  configuration endpoints only validate and store draft commands; they do not
  validate vendor syntax against hardware or apply changes.
- Per-user identity, SSO, granular roles, audit retention controls, or a
  tamper-evident audit store.
- A tested scale envelope, HA deployment, backup/restore procedure, retention
  policy, or vendor-by-vendor validation. These require deployment design and
  a representative real-device pilot.

Treat the default Compose stack as a development/demo environment until its
seed inventory, plaintext credentials, supported OIDs, routing, TLS,
persistence, backup, and monitoring are adapted and verified for the customer
network.

## 11. Technology and protocol study guide

This section maps the technologies and network protocols to the code that uses
them. “Current” means present in the repository; “planned” means a gap or
candidate from [`product-future-scope.md`](product-future-scope.md), not an
implemented feature.

### Detailed runtime and protocol graph

```mermaid
flowchart LR
  SW[Switches and routers]
  TG[Telegraf collector]
  GO[Go middleware]
  VOL[(Shared generated-config volume)]
  DB[(PostgreSQL with TimescaleDB)]
  WEB[Operator browser<br/>React and TypeScript]
  NGINX[Nginx UI container]
  GF[Grafana engineering UI]

  SW -->|SNMP GET/table polling<br/>UDP 161; v1/v2c today| TG
  SW -->|ICMP Echo requests| GO
  TG -->|PostgreSQL wire protocol<br/>TCP 5432 in Compose| DB
  GO -->|pgx / PostgreSQL wire protocol<br/>TCP 5432 in Compose| DB
  WEB -->|HTTP, JSON, session cookie,<br/>CSRF-protected writes| NGINX
  NGINX -->|HTTP reverse proxy<br/>TCP 8080 inside Compose| GO
  GF -->|SQL datasource<br/>TCP 5432 in Compose| DB
  GO -->|Generated Telegraf TOML| VOL
  VOL -->|Read-only mount and config watch| TG

  subgraph CurrentPollData["Current polled data"]
    SYS[SNMP system MIB<br/>sysName, sysDescr, uptime, sysObjectID]
    IFMIB[IF-MIB<br/>interface state and counters]
    LLMIB[LLDP-MIB<br/>neighbor table]
  end
  TG -.-> SYS
  TG -.-> IFMIB
  TG -.-> LLMIB

  subgraph Planned["Partially implemented or planned"]
    V3[SNMPv3 authPriv<br/>credential profiles]
    TRAP[SNMP traps and informs<br/>commonly UDP 162]
    SYSLOG[Syslog ingestion<br/>transport/port policy TBD]
    VAULT[OpenBao KV v2 lookup<br/>backend provider only]
    CFG[Restricted Cisco VLAN executor<br/>single profile, lab qualification pending]
    CLI[SSH CLI transport<br/>local simulator tested]
    NETCONF[NETCONF over SSH<br/>candidate: TCP 830]
    RESTCONF[RESTCONF over HTTPS<br/>candidate: HTTPS]
    VERIFY[Backup, diff, approval,<br/>apply, verify, rollback]
  end
  SW -.->|secure polling| V3
  SW -.->|device events| TRAP
  SW -.->|device events| SYSLOG
  GO -.-> CFG
  VAULT -.-> CFG
  CFG -.-> CLI
  CFG -.-> NETCONF
  CFG -.-> RESTCONF
  CFG -.-> VERIFY

  classDef current fill:#173d35,stroke:#57d3a0,color:#e7fff5
  classDef planned fill:#172d4a,stroke:#72a7ff,color:#eaf2ff
  class SW,TG,GO,DB,WEB,NGINX,GF,VOL,SYS,IFMIB,LLMIB current
  class VAULT planned
  class V3,TRAP,SYSLOG,CFG,CLI,NETCONF,RESTCONF,VERIFY planned
```

The project renders CLI text for review and stores it in PostgreSQL. It now has
a bounded interactive SSH transport, tested against a local virtual SSH
server, but no configuration API or worker invokes it. The local test does not
simulate a switch OS, prompts, command grammar, or recovery. NETCONF and
RESTCONF clients are not implemented. Command rendering is organized into
profile-specific strategies for existing ATS and Routing Switch examples;
this is a code pattern, not evidence of hardware qualification.

The `credentialstore` package includes an OpenBao KV v2 read provider: it
requires HTTPS, reads an owner-only token file (intended to be populated by an
OpenBao Agent), rejects redirects, and requires pinned SSH host-key
fingerprints in the retrieved record. `main.go` can initialize the provider,
but no execution route consumes it. The supplied Compose stack does not mount
the Agent token. OpenBao approval, authentication method, policy, deployment,
and token delivery remain deployment decisions. No device write is enabled.

Select and qualify a write protocol only after checking the exact switch
model/firmware, vendor support, authentication requirements, and lab acceptance
criteria. The current Compose DB connection uses `sslmode=disable`; the
internal HTTP paths are not a replacement for TLS at a real deployment boundary.

### Protocols and concepts to study

| Protocol or concept | Where it appears | Current status and what to learn |
|---|---|---|
| **SNMP polling** | `telegrafconfig/config.go`; generated `inventory-targets.conf` | Current SNMPv1/v2c polling over UDP 161 uses community strings; configure device access as read-only. Study manager/agent roles, GET, table walks, OIDs, MIBs, timeouts, retries, and access views. Communities are currently stored in plaintext; this is a deployment risk, not a credential pattern to copy. |
| **MIB-II system group** | Generated Telegraf system fields | Current identity and freshness use `sysName`, `sysDescr`, `sysUpTime`, and `sysObjectID`. Study scalar OIDs, value types, sysObjectID vendor identification, and why sysDescr parsing is not a robust model database. |
| **IF-MIB (including ifXTable)** | Generated interface table; `handlers/inventory.go` | Current collection includes interface index, description, admin/oper state, speed, 64-bit counters, errors, and discards. Study ifIndex/table indexes, 32- vs 64-bit counters, counter wrap/reset, sample intervals, and deriving bits/second. Raw telemetry is not fully normalized into canonical interface records. |
| **LLDP and LLDP-MIB** | Telegraf LLDP table; `topology/topology.go` | LLDP is a Layer-2 neighbor protocol; this NMS reads neighbor information from LLDP-MIB using SNMP rather than directly decoding Ethernet LLDP frames. Study chassis/port IDs, remote system names, table indexes, and neighbor-to-inventory matching. |
| **ICMP Echo** | `ping/pinger.go`; generated Telegraf ping input | Current reachability checks use ICMP Echo, with Go and Telegraf polling paths. Study echo request/reply, RTT, packet loss, timeout behavior, and network ACLs. ICMP has no TCP/UDP port. |
| **HTTP and JSON API** | `main.go`, `handlers/`, `ui/src/api.ts`, `ui/nginx.conf` | Current browser-to-API path is same-origin HTTP/JSON through Nginx; the Go API listens on internal port 8080. Study request methods, status codes, JSON validation, cookies, session handling, CSRF, origin checks, and reverse proxies. |
| **PostgreSQL wire protocol and SQL** | `db/db.go`, `migration.sql`, Telegraf output | Go uses `pgx`; Telegraf writes through its PostgreSQL output plugin. Study relational keys, transactions, indexes, parameterized queries, hypertables, time-series retention, and raw-versus-normalized data. Compose uses TCP 5432 only on its internal data network. |
| **Docker Compose networking** | `docker-compose.yml` | Current services are separated across `app_net`, `nms_net`, and internal `data_net`; the browser reaches Nginx, while the API and database are not host-published. Study service DNS, port publishing versus `expose`, named volumes, health checks, and network boundaries. |
| **SNMPv3** | Product/security future scope | Planned, not supported by the current target generator. Study USM security levels, `authPriv`, engine IDs, credential rotation, and per-device access control before designing credential profiles. |
| **SNMP traps/informs** | Product future scope | Not received by the current app. Study event receiver behavior, trap versus inform reliability, UDP 162, authentication, rate limiting, parsing, and event-to-alarm mapping. |
| **Syslog** | Product future scope | Not ingested today. Study message framing, severity/facility, vendor formats, UDP/TCP/TLS transport trade-offs, parsing, and bounded event retention. Port selection must follow deployment policy. |
| **Switch write protocols** | Configuration roadmap | None implemented. Compare vendor CLI over SSH, NETCONF over SSH with YANG models, and RESTCONF over HTTPS only if the target switch supports them. Study candidate configuration, commit/confirmed-commit where available, idempotency, read-back verification, backup/diff, failure recovery, and least-privilege accounts. |

### Recommended reading order

1. **Run and network boundaries:** [`../docker-compose.yml`](../docker-compose.yml)
   and [`running.md`](running.md).
2. **Process startup and API routes:** [`../main.go`](../main.go), then
   [`../handlers/security.go`](../handlers/security.go) and
   [`../handlers`](../handlers).
3. **Collection and protocols:** [`../telegraf.conf`](../telegraf.conf),
   [`../telegrafconfig/config.go`](../telegrafconfig/config.go), and
   [`../ping/pinger.go`](../ping/pinger.go).
4. **Storage and schema:** [`../db/db.go`](../db/db.go) and
   [`../migration.sql`](../migration.sql).
5. **Processing:** [`../topology/topology.go`](../topology/topology.go),
   [`../discovery/discovery.go`](../discovery/discovery.go), and
   [`../alert`](../alert).
6. **User interface:** [`../ui/src/api.ts`](../ui/src/api.ts),
   [`../ui/src/App.tsx`](../ui/src/App.tsx), and
   [`../ui/nginx.conf`](../ui/nginx.conf).
7. **Configuration scope:** [`../handlers/configuration_os.go`](../handlers/configuration_os.go),
   [`../handlers/configuration.go`](../handlers/configuration.go), then the
   configuration section in [`product-future-scope.md`](product-future-scope.md).

Follow the protocols in the table for the behavior that exists now. Treat the
planned protocol options as research topics until a specific switch model,
firmware, supported management interface, and acceptance test are agreed.
