# PRL client requirements: compliance analysis and delivery plan

## Executive assessment

The client specification describes a supported, enterprise-class network
management product that can both monitor and configure a multi-campus switch
estate. The current repository is a custom NMS monitoring prototype/demo
with a React UI, Go API, Telegraf, TimescaleDB, basic inventory, alarms, and
LLDP topology. A reusable template catalog and audit-attributed, draft-only
run-planning workflow now exist, but NMS is not a general-purpose switch
configuration manager or a commercially supported NMS product.

**Recommendation:** Do not submit NMS as compliant with this specification
or mark the requirements “Yes” as-is. Requirements 1 and 13 explicitly rule
out a self-developed/custom NMS as the primary platform unless PRL approves an
exception. Seek that written approval before investing in feature development,
or select a supported OEM/enterprise NMS as the primary platform and position
NMS only as an approved supplemental component. If PRL approves NMS,
the other gaps still represent a substantial product and deployment program.

This assessment is based on the provided client text and the code/docs in this
repository, especially `PROJECT_STATUS.md`, `docs/product-future-scope.md`,
`docs/real-world-deployment.md`, and `docs/ui-security-baseline.md`. “Partial”
means some adjacent capability exists, not that the full requirement is met.
For clarification questions to send to the client, see
[`client-clarification-questions-draft.md`](client-clarification-questions-draft.md).

## Client update received 2026-12-15

The client reports that switch operating systems and firmware vary by vendor,
the management IP will be `192.168.0.1`, switches support SNMP v1/v2/v3, MIB
files have been shared, and ACLs are not configured by default. The client
also confirms that switch configuration—not monitoring alone—is required.

These are client-reported details and have not yet been validated against
specific devices. `192.168.0.1` needs clarification (device, NMS, gateway, or
proposed/default address); unique per-device management addresses, vendor and
model inventory, OS/firmware matrix, interface counts, MIB-to-device mapping,
exact SNMP variants/security settings, and the ACL/configuration scope remain
open. “All features” is not a testable configuration scope until required
parameters, supported models, write method, and acceptance criteria are listed.

## Status key

- **No** — no implemented capability meeting the requirement was found.
- **Partial** — a limited or related capability exists; material acceptance
  criteria remain unmet.
- **Unverified** — documentation or code does not establish the required
  platform, scale, certification, or vendor support.
- **Blocking eligibility** — the stated product/ownership criterion conflicts
  with this custom-built project unless the client grants an exception.

## Requirement-by-requirement gap matrix

| Client ref. | Current status | Evidence / gap | Changes or action needed |
|---|---|---|---|
| **1. OEM/established NMS; configure all switch parameters** | **Blocking eligibility; No** | NMS is a custom backend/UI. The client has confirmed that configuration as well as monitoring is required, but the vendor/model/OS/firmware matrix and exact parameter scope are still unknown. A template catalog and draft-plan workflow now allow custom command sets and per-run variables; the legacy VLAN/switchport preview also remains. The workflow does not contact devices. Template vendor and OS-family metadata are not independently checked against inventory, and configuration backup/restore, live changes, and full parameter management are absent. | First obtain written PRL approval for a custom solution, or propose a supported OEM/commercial NMS as primary. If approved, complete vendor/model/OS/firmware matching, qualify command sets and adapters, and add protected credentials, authorization, pre/post validation, execution evidence, rollback, and backup. Convert “all features” into an agreed model-by-model command/API and acceptance scope. |
| **2. RHEL compatibility and virtual hardware details** | **Unverified** | The documented deployment uses Docker Compose. No RHEL release certification, Podman compatibility statement, resource sizing benchmark, or validated PRL virtual-machine bill of materials is present. | Agree the exact RHEL version and container runtime with PRL. Build and qualify on that target. Benchmark representative device/interface counts and retention; then provide CPU, RAM, disk/IOPS, storage growth, NICs, and HA/backup requirements. Do not invent sizing before workload data exists. |
| **3. Unified monitoring and post-audit system** | **Partial** | Dashboard, inventory, telemetry, and alarms are centralized. Metadata-only login/authentication and API activity are written to PostgreSQL and readable in the Audit Events UI and `GET /api/v1/audit`; actors are named local users. There are no field-level before/after records, retention controls, SIEM forwarding, or tamper protection. | Add field-level change records for administrative operations, SIEM export, retention/access controls, and tamper-evident or protected storage. Define a PRL audit event/retention policy and verify coverage against each operation. |
| **4. Preconfigured policies, designated personnel, roles/privileges** | **Partial** | Named local accounts, custom roles, catalog-based permissions, and server-side authorization are implemented. The NMS does not yet provide policy templates/lifecycle, designated activation privileges, approval, or activation/deactivation history. | Add policy templates, activation/deactivation approval, effective-policy view, and audit history. Define who can create, approve, activate, and roll back policies. SSO/MFA and user/group synchronization remain separate identity-provider work. |
| **5. Topology with traffic, performance, access terminals** | **Partial** | Basic LLDP topology is rendered and device health/performance is shown elsewhere. No evidence of traffic overlays, terminal/client discovery, end-to-end campus topology validation, or topology-based navigation for all requested data. | Normalize device/site/link identities; add campus/site hierarchy, edge status, per-link utilization and performance overlays, access-terminal/MAC/ARP/DHCP correlation where available, filters/search/drilldown, and stale-data indication. Agree what “access terminals” means and which device protocols/data sources expose them. |
| **6. Highlight important devices/links; rates, bandwidth, link colors** | **Partial** | Basic topology and interface counters exist, but important-device/link annotations, configurable link colors, and reliable in/out bit-rate and capacity utilization are not complete. The status doc says utilization percentage is not exposed. | Add operator-managed criticality/pinning and link annotations; calculate bps and utilization from 64-bit counters, elapsed sample time, and interface speed with wrap/reset handling; provide configurable state/load color bands and legends. Validate vendor counter behavior. |
| **7. All switches across four campuses / MLLN** | **Partial; scale unverified** | The client reports SNMP v1/v2/v3 support and has shared MIB files, but these have not been mapped and validated by vendor/model/firmware. The repository currently generates Telegraf targets for SNMPv1/v2c from monitored inventory; current seed inventory is demo data. There is no subnet discovery, multi-campus scale result, or service-provider MLLN validation. | Map and validate the supplied MIBs and protocol/security variants against each exact model and OS/firmware. Confirm routed reachability and network ACL/firewall rules across the MLLN, and clarify what `192.168.0.1` identifies. Add campus/site hierarchy, operator-approved discovery, topology boundaries, per-campus views, and scale/latency validation at the confirmed device/interface count. |
| **8. System-wide VLAN configuration and monitoring** | **Partial (draft only)** | The template UI can save reusable command sets and create one-device draft plans; per-run variables are validated. Existing built-in VLAN-create and access/trunk drafts cover ATS and Routing Switch CLI V3.3.1 profiles. Nothing is applied or read back, VLAN state is not monitored, and there is no system-wide staged deployment. The Type 2 bundle is not yet mapped to a model/firmware profile. | Qualify exact syntax against hardware, strengthen device/template matching, then add secure device execution, prechecks, approval, per-device results, post-change verification, rollback, and VLAN inventory/monitoring. Confirm whether system-wide means a multi-device staged rollout and which models are covered. |
| **9. Real-time alarm and notifications (topology, trap, syslog, script, email)** | **Partial** | Polling alarms support acknowledge, assign, timed suppress, resolution notes, maintenance windows, webhook/SMTP notification policies, syslog UDP, and JSON trap ingestion. Native vendor SNMP ASN.1 trap decoding, script actions, templates, correlation, and notification delivery UI status remain incomplete. | Complete native trap decoding, event correlation, script safeguards, notification delivery history UI, templates, and rate/deduplication controls. |
| **10a. Task and long-term performance; four threshold levels** | **Partial** | Inventory-driven ICMP and SNMP identity/uptime/interface collection and several fixed alarm strategies exist. Generic CPU/memory OIDs are not in the current generated profile. Task/scheduled collection and configurable Critical/Major/Minor/Warning thresholds are not evidenced; current rules use fixed thresholds and the severity model is narrower. | Add configurable polling/diagnostic jobs, vendor CPU/memory profiles, retention and historical query controls, per-scope threshold policies, four-level severity mapping, sustained-duration/hysteresis, maintenance windows, stale-data handling, and operator-visible effective thresholds. |
| **10b. Bandwidth, connection, QoS, tags, quarantine, actions policies** | **No** | No policy authoring or switch-control/actuation implementation was found. | Treat as a separate network automation/security control plane. Confirm supported switches and whether capabilities are exposed via NETCONF, RESTCONF, vendor API, or CLI. Implement least-privilege credentials, policy simulation, approvals, staged deployment, rollback, and guardrails. Do not claim support based solely on telemetry. |
| **10c. Asset tags, serial, CPU type, firmware, memory** | **Partial** | The inventory schema/API and device editor now store asset tag, serial number, CPU model, firmware version, and configured memory. SNMP `sysDescr` supplies a firmware fallback and Cisco vendor MIB resource fields can supply live CPU/memory; no ENTITY-MIB serial/CPU polling or universal vendor profile is established. | Validate ENTITY-MIB/vendor serial and CPU mappings per exact model/firmware, persist source/timestamps for observed attributes, and expose unsupported/unknown fields explicitly. |
| **10d. Configuration saved time, size, firmware details** | **No** | No configuration file backup/versioning or configuration metadata view was found. | Add encrypted configuration archive with capture time, size, checksum, device/firmware metadata, access control, retention, and restore/download workflow. Decide whether credentials/secrets are redacted before storage. |
| **10e. Device attribute history and change reporting** | **No** | Current inventory stores current state; no attribute change history/audit is documented. | Add time-stamped snapshots/change events with old/new values, source, actor (if user-initiated), diff view, filters, and reports. Distinguish observed device changes from NMS edits. |
| **10f. Configuration-change and firmware history** | **No** | Draft template plans are stored, but no device execution, configuration backup/diff, approval history, firmware deployment, or firmware history exists. | Add change records linked to approvals, config diffs, execution results, firmware version before/after, and rollback result. Build change windows and maintenance protections. Firmware actions require a model/image compatibility and signed image validation process. |
| **10g. In-depth inventory-planning reports** | **No** | No report builder or scheduled inventory/capacity reports were found. | Define required reports and filters with PRL; add CSV/PDF/export, scheduled delivery, access control, historical inventory, and capacity trends. Audit exports. |
| **10h. Single/multiple device firmware downloads** | **No** | Firmware repository, compatibility validation, image distribution, and upgrade orchestration are absent. | Confirm whether “downloading” means retrieving firmware images or upgrading devices. Add approved image catalog, checksums/signatures, compatibility gates, bandwidth/concurrency controls, staged rollout, progress, failure recovery, and maintenance-window approvals. This is high-risk device automation and should be separately accepted. |
| **10i. Port-level analysis** | **Partial** | Interface status, counters, live receive/transmit rates, utilization meters, and 1/6/24-hour receive/transmit/utilization/error/discard history are present. VLAN/peer/duplex detail, flaps, comparisons, thresholds, canonical interface normalization, and export remain incomplete. | Finish canonical interface model and per-port time-series; add VLAN/peer/duplex detail, CRC/error/discard/flap alarms, comparisons, thresholds, and export. |
| **11a. Unified management of switches** | **Partial** | Central monitoring and inventory exist, and a reusable template/draft-plan layer has been added. The plan gate currently checks model and reported firmware only; it does not verify vendor or OS family, execute commands, or provide a uniform switch configuration plane. | Establish and enforce vendor/model/firmware capability profiles. Unify inventory, credentials, telemetry, config, change control, and outcomes behind a capability-based adapter model. Maintain explicit unsupported-feature reporting. |
| **11b. Security policy configuration and event analysis** | **No** | No switch security-policy deployment or security-event analytics are implemented. | Define policy scope (ACL, port security, 802.1X, DHCP snooping, DAI, etc.), event sources, roles, workflow, and audit requirements. Implement only against vendor-supported interfaces with approval/rollback. Integrate traps/syslog and SIEM. |
| **12a. Customizable reports** | **No** | Fixed dashboards are present; report authoring/scheduling is not. | Build a controlled report catalog and configurable filters/columns/time ranges, exports, schedules, access controls, and audit. Avoid arbitrary client-supplied SQL. |
| **12b. Web, device, and system-wide event views** | **Partial** | A web UI, device detail, and active alarm/event displays exist. Full-history searchable event logs, saved views, and role-aware customization are incomplete. | Add searchable/filterable event history, pagination/retention, device and site drill-through, saved views, user preferences, and export/audit controls. |
| **12c. NTA / traffic distribution and protocol analysis** | **No** | Interface SNMP counters are not NTA. No NetFlow/IPFIX/sFlow/packet-flow receiver and traffic classification pipeline was found. | Confirm switch export support and licensing. Add flow collectors, templates/sampling handling, retention, top-talkers/protocol/application views, campus/site aggregation, and scale testing. Define privacy and data-retention rules. |
| **13. OEM/standard software, references, support, license, lifecycle** | **Blocking eligibility; No** | This repository is a locally developed custom product. It has no OEM product identity, commercial license, official vendor support contract, deployment references, or lifecycle commitments stated in the repo. | Resolve procurement eligibility before technical bid: use an OEM/established supported NMS, or obtain explicit PRL written approval for NMS and document owner, version, license, support/SLA, update cadence, references, vulnerability response, and lifecycle. A feature roadmap cannot satisfy this product-provenance requirement. |

## Recommended delivery plan

### Gate 0 — Procurement and scope decision (do first)

1. Ask PRL whether a custom-built NMS platform is acceptable under clauses
   1 and 13, and obtain the answer in writing.
2. If no exception is granted, stop treating NMS as the primary NMS and
   evaluate the switch OEM's NMS or an established supported commercial product.
3. Identify the exact switch OEM, models, operating systems and firmware
   versions, license/support requirements, RHEL release, virtual environment,
   campus subnets, MLLN topology, device/interface counts, and acceptance
   criteria. Confirm what `192.168.0.1` identifies and request unique
   management addresses for the switches.
4. Clarify ambiguous phrases: “all configurable parameters,” “access
   terminals,” “throttle new network connections,” and firmware “downloading.”
5. Split monitoring requirements from configuration/automation requirements.
   Confirm whether each is mandatory for initial acceptance or can be phased.

**Exit:** procurement path, product eligibility, supported device matrix, and
written requirements/acceptance tests are agreed. Do not commit to a compliance
matrix until this gate passes.

### Gate 1 — Platform qualification and architecture

- Prove installation and upgrade on PRL's RHEL image and approved runtime.
- Produce a security architecture, network-flow/firewall matrix, HA/backup
  approach, and hardware sizing from representative benchmarks.
- Define identity, roles, audit retention/SIEM, secret handling, TLS, database
  roles, image supply chain, and security-assessment needs.
- Validate management reachability across all campuses and MLLN paths.
- Define vendor capability profiles and test the client-reported SNMP
  v1/v2/v3 support (including the exact v2 variant and v3 security settings)
  and supplied MIB coverage against each model/OS/firmware combination.

**Exit:** PRL accepts deployment architecture, resource bill of materials,
security controls, and the support/upgrade model.

### Gate 2 — Monitoring foundation and campus pilot

- Extend inventory-driven polling with protected credential profiles,
  client-required SNMP versions, operator-approved subnet discovery, and
  vendor/model polling profiles. The current implementation generates
  SNMPv1/v2c targets from monitored inventory, but has plaintext communities
  and no subnet discovery.
- Normalize device identity, site/campus, interfaces, VLANs, counters, alarms,
  and poll health.
- Add per-user identity/RBAC and audit trail before operational use.
- Complete reliable interface rates, topology annotations/traffic, severity
  thresholds, event history, and notification integrations needed for pilot.
- Pilot representative switches from each campus and model; compare telemetry
  against device CLI and validate failure/recovery cases.
- Run scale, storage-retention, failover/restore, security, and egress-soak
  exercises.

**Exit:** signed pilot results show coverage, data correctness, alert behavior,
performance, security, restore, and operator workflows meet agreed thresholds.

### Gate 3 — Configuration management and advanced functions

If NMS remains in scope after explicit approval, extend the implemented
template catalog and non-executing run-plan workflow into qualified switch
configuration management. Implement VLAN/QoS/security policy workflows,
configuration backup/history/diff, approvals and rollback, and firmware
lifecycle as separate capability releases. Add traps/syslog, event correlation,
reports, and flow analytics (NTA) according to agreed priority. Each
device-changing operation needs vendor/firmware qualification and lab
acceptance before campus rollout.

**Exit:** every high-risk action has an approved test plan, authorization model,
audit trail, rollback, and device-matrix evidence; PRL accepts each capability.

### Gate 4 — Production acceptance and operations

- Complete security assessment and remediation; approve licensing/support and
  ownership; establish patch/vulnerability and incident processes.
- Demonstrate role separation, audit retrieval, backup/restore, upgrade and
  rollback, failover, alarm notification, and campus-wide inventory reports.
- Document runbooks, support contacts, maintenance process, retention, SLAs,
  training, and operational handover.
- Submit an evidence-based compliance matrix. Mark “Yes” only where a tested
  feature and supporting artifact satisfy the client's acceptance criteria;
  otherwise mark “No” or “Partial” with a dated remediation/exception.

## Bid/response guidance

- **Do not state “Yes”** for clauses 1 or 13 for NMS without written PRL
  exception and the required support/licensing evidence.
- Clauses **2, 3–12 are not generally compliant** based on current repository
  evidence. Use “Partial,” “No,” or “Unverified” per the matrix, rather than
  relying on architecture diagrams or future roadmap entries.
- Separate **current implementation**, **planned change**, and **third-party
  dependency** in the response. For example, email notifications, SNMP traps,
  syslog, and NTA require features/services not in this repo today.
- Hardware sizing, RHEL certification, device compatibility, support life, and
  multi-campus scale are evidence tasks; do not make unsupported claims.

## Evidence to collect from PRL

1. Switch OEM/model/firmware inventory and management protocol capabilities.
2. Campus topology, management VLAN/subnets, MLLN routing/latency/ACL details.
3. Total and growth device/interface counts; expected poll interval and data
   retention.
4. RHEL release, hypervisor, approved container runtime, storage class, HA and
   backup constraints.
5. Identity provider, role definitions, SIEM, email relay, syslog/trap policy,
   and audit retention.
6. Required configuration domains, approval/rollback rules, firmware
   sourcing/validation, and change windows.
7. Formal acceptance thresholds and procurement decision for custom software.

## Progress and timeline checkpoint — 2026-11-14

- **Requirements transcription:** all numbered clauses and subclauses in the
  supplied text are represented in the gap matrix. A source transcription was
  added; clause 13's final sentence remains incomplete in the supplied source.
- **Compliance assessment:** initial code/document review and candidate
  evaluation baseline are recorded. No clause is promoted to “Yes”; hardware,
  vendor support, procurement eligibility, scale, and device-lab evidence are
  still missing.
- **Commercial candidate:** OpManager Enterprise with NCM and NetFlow Analyzer
  is a candidate for qualification, not an approved selection. A live read-only
  inventory integration has been started on the
  `feat/commercial-nms-adoption` branch; it is not merged and remains subject
  to a credentialed lab check. On 2026-11-14, `go test ./...` passed in Ubuntu
  with `CGO_ENABLED=0`, and the UI production build passed with Bun. The
  OpManager client tests use a mocked API. No lab credentials are configured,
  so validation against a live OpManager instance remains pending.
- **Next sequence:** (1) recover the complete clause 13 source and get PRL's
  eligibility decision; (2) obtain the switch/firmware and RHEL inventory;
  (3) confirm vendor compatibility, add-on licensing, and support in writing;
  (4) test the integration and run a product proof of concept; (5) update
  compliance statuses only from recorded evidence.
- **Schedule:** the existing indicative ranges remain 2–4 weeks for the
  eligibility/scope gate, 4–6 weeks for device/platform discovery, and 4–12
  weeks for commercial selection/procurement (partly overlapping). From
  kickoff, the commercial deployment and multi-campus acceptance range remains
  8–12 months, subject to procurement, lab access, PRL inputs, and confirmed
  scope. These are estimates, not commitments; rebaseline after Gate 0 and
  discovery.
- **Branch discipline:** each new capability starts on a `feat/...` branch.
  Do not merge a branch until its implementation is complete, relevant tests
  pass, and the user has reviewed the result. Before each merge, remind the
  user to test and merge the finished branch.
