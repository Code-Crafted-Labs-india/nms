# Network Management System (NMS) — rough project datasheet

**Status:** Working draft · **Updated:** 2026-12-15

> This is a preliminary project overview, not a product compliance statement,
> vendor certification, sizing commitment, or production-readiness guarantee.
> Client-reported capabilities and implemented NMS capabilities are identified
> separately below.

## Project summary

NMS is a web-based network operations platform for maintaining switch
inventory, viewing network health and topology, reviewing alarms, and preparing
switch configuration plans from reusable templates with vendor/model/OS
metadata.

The intended operators are network and NOC teams. The current repository is a
custom-developed prototype/demo and is not an OEM-certified or established
commercial NMS. The client has stated that its required solution must support
configuration as well as monitoring.

## Current platform

| Area | Current project implementation |
|---|---|
| Operator UI | React 19, TypeScript, Vite, Tailwind CSS |
| Application API | Go HTTP service |
| Data store | PostgreSQL / TimescaleDB |
| Telemetry collector | Telegraf |
| Monitoring | Inventory-driven SNMP polling, ICMP health, interface counters, alarms, and LLDP topology |
| Access control | Local authenticated accounts, roles, permissions, CSRF protections, and metadata-only API audit events |
| Deployment | Docker Compose for the simulated/demo environment |

This stack description reflects the repository, not a claim that the system
has been certified or sized for a particular customer environment.

## Progress check (2026-12-15)

- The configuration template service supports create, list, update, and delete
  operations, with permission checks and audit events.
- A separate run-planning workflow stores attributed draft plans. Templates can
  use named per-run variables; the API rejects missing, extra, or unsafe values.
- Command rendering now uses profile-specific strategy implementations,
  retaining the existing ATS and Routing Switch preview syntax.
- A backend OpenBao KV v2 provider can retrieve per-device SSH credentials
  over HTTPS using an owner-only OpenBao Agent token file. Credentials require
  pinned SSH host-key fingerprints and are not written to the NMS database.
- A bounded interactive SSH transport has been tested against a local virtual
  SSH server for pinned host-key verification, ordered commands, command-error
  stopping, and multiline-input rejection. This is not a switch OS simulator
  and does not validate any vendor CLI.
- Backend tests pass, all five configuration UI tests pass, and the UI
  production build succeeds. These checks validate software behavior only;
  they do not qualify commands on customer switches.

## Operator configuration workflow

The first template-driven configuration slice separates reusable command
authoring from target selection:

1. **Configuration Templates page:** Authorized users maintain a library with
   a name, vendor, exact model, OS family/version, profile key, notes, and
    command lines. Commands may contain up to 20 unique named placeholders
    (for example, `{{VLAN_ID}}`) for values supplied when preparing a plan.
2. **Run Configuration page:** An operator selects a template and an inventory
    device with a fresh SNMP identity. The API checks the model
    case-insensitively and requires an exact match for the firmware version
    extracted from the system description. Vendor and OS-family values are
    recorded as template metadata but are not independently checked against
    inventory.
3. **Run plan:** NMS saves the selected commands as an attributed,
   audit-recorded draft plan for review. The command list and target are shown
    in the plan queue. The API validates supplied variable values and rejects
    missing or undeclared variables.

### Execution boundary

A narrow live-write path is now implemented for **Cisco Catalyst 9200L on
IOS XE 17.12.4, VLAN creation only**. The execution API revalidates the
monitored device's fresh SNMP identity, requires a private management IP and
pinned SSH host key, reads credentials from OpenBao, requires the operator to
type the exact hostname and confirm the operation, and atomically claims the
draft. It checks VLAN absence, applies only the registered VLAN command
sequence, verifies the requested VLAN, saves startup configuration, and
attempts a compensating VLAN removal if apply/verification/save fails.
Execution state and errors are stored with the plan and shown in the run queue.
Arbitrary template commands, other models/firmware, and other operations
remain non-executable.

This implementation has **not** been validated against physical or virtual
switch hardware. Local SSH simulator and mocked-handler tests do not prove
IOS XE prompt behavior or command compatibility. Compose does not yet mount an
OpenBao Agent token file, so an operator must configure the provider in a
native deployment before this route can run. Backups/diffs, approvals,
general-purpose rollback, firmware deployment, and other vendor strategies
remain unimplemented. Use an isolated lab switch and console recovery before
any real-device write.

Templates must not contain passwords, SNMP communities, private keys, or other
secrets. Credentials belong in OpenBao; keep its policy read-only and limited
to the device records the execution service needs.

## Device and protocol scope

### Client-reported inputs

- Switch vendors may use different operating systems and firmware versions.
- The client reports SNMP v1, v2, and v3 support and says MIB files have been
  shared.
- The client reports that ACLs are not configured by default.
- The supplied management address `192.168.0.1` still needs clarification:
  it may refer to a switch, NMS host, gateway, or proposed/default address.
- The client requires switch configuration in addition to monitoring.

These are client statements, not NMS-validated compatibility claims. Exact
vendor/model/OS/firmware combinations, device and interface counts, MIB
mapping, SNMPv2 variant, SNMPv3 security settings, ACL requirements, and
management addressing remain to be confirmed.

### Current implementation boundary

The current collector configuration supports SNMP v1/v2c. SNMPv3 support and
vendor-specific MIB profiles still require implementation and device-lab
validation. Existing command generation is limited to previously documented
profiles. The template catalog stores custom command sets and records vendor,
model, OS family, and version; plan creation currently matches only inventory
model and fresh reported firmware version. A match does not certify that the
commands are correct or safe for that device.

## Current capability snapshot

**Available in the project:** device inventory, dashboard, health and interface
telemetry, alarms, basic LLDP topology, local accounts/RBAC, audit-event view,
OS identity detection for a limited set of command references, reusable
configuration templates, per-run variable validation, draft run-plan history,
and a guarded Cisco C9200L IOS XE 17.12.4 VLAN-create execution path with
verification and compensating rollback logic.

**Not yet available:** physical/virtual switch validation, multi-vendor
qualification, OpenBao Agent provisioning in Compose, change approvals,
configuration backup/diff and general restore, firmware lifecycle, SNMP
trap/syslog processing, NTA/flow analysis, customer-scale validation, and
OEM/commercial vendor support.

## Preliminary operating assumptions

- Start with one target device per run plan; bulk deployment is not part of
  this initial slice.
- Create separate templates for each exact vendor/model/OS/firmware profile.
- Treat all plans outside the exact C9200L IOS XE 17.12.4 VLAN-create strategy
  as drafts; lab-qualify the narrow executable strategy before live use.
- Require console or independent out-of-band recovery before any device write.
- Do not infer scale or infrastructure sizing from the current demo data.

## Inputs needed to baseline a customer deployment

1. Vendor, model, hardware revision, OS/firmware, management IP, and physical
   interface count for every switch; clarify whether logical interfaces count.
2. Meaning of `192.168.0.1`, site/campus addressing, management reachability,
   and expected fleet growth.
3. MIB-to-model/version mapping, SNMP variant details, and approved v3
   authentication/privacy settings.
4. Required command domains and acceptance tests, including whether ACL,
   VLAN, QoS, routing, firmware, and security settings are in scope.
5. Approval of OpenBao (or an alternative secrets manager), the OpenBao Agent
   deployment/authentication method, approved write transport, approvers,
   maintenance windows, backup, pre/post checks, and rollback requirements.
6. Deployment platform, availability/recovery targets, data retention,
   identity provider, SIEM, and support expectations.

## Suggested next milestone

First complete template/device matching to validate vendor and OS-family
metadata as well as model and firmware. Then populate and review templates for
the client's confirmed switch matrix and validate plan audit history against a
lab or simulator. After the client approves the configuration domains and
execution controls, design live execution as a separate phase with
vendor-specific adapters and explicit safety gates.

For the detailed customer-specific gap assessment and open questions, see
[`client-requirements-gap-plan.md`](client-requirements-gap-plan.md) and
[`client-clarification-questions-draft.md`](client-clarification-questions-draft.md).
