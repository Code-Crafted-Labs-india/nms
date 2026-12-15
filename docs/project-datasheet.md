# Network Management System (NMS) — rough project datasheet

**Status:** Working draft · **Updated:** 2026-12-15

> This is a preliminary project overview, not a product compliance statement,
> vendor certification, sizing commitment, or production-readiness guarantee.
> Client-reported capabilities and implemented NMS capabilities are identified
> separately below.

## Project summary

NMS is a web-based network operations platform for maintaining switch
inventory, viewing network health and topology, reviewing alarms, and preparing
vendor/model/OS-specific switch configuration plans.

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

## Operator configuration workflow

The first template-driven configuration slice separates reusable command
authoring from target selection:

1. **Configuration Templates page:** Authorized users maintain a library with
   a name, vendor, exact model, OS family/version, profile key, notes, and
   vendor-reviewed command lines.
2. **Run Configuration page:** An operator selects a template and an inventory
   device. The device must match the template's exact model and the latest
   firmware version reported in its SNMP system description.
3. **Run plan:** NMS saves the selected commands as an attributed,
   audit-recorded draft plan for review. The command list and target are shown
   in the plan queue.

### Execution boundary

The current configuration workflow **does not connect to switches or apply
commands**. “Create run plan” means save a reviewable plan, not execute a
configuration change. Live execution, backup/diff, change approvals,
verification, rollback, and firmware deployment are not implemented.

Templates must not contain passwords, SNMP communities, private keys, or other
secrets. The initial slice has no secret vault or secret-substitution feature.
Live execution should remain disabled until a supported transport, protected
credential store, device lab, role/approval policy, pre/post checks, and
rollback behavior are designed and validated.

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
profiles; the new template catalog stores custom command sets and matches a
target by inventory model and fresh reported firmware version. A match does
not certify that the commands are correct or safe for that device.

## Current capability snapshot

**Available in the project:** device inventory, dashboard, health and interface
telemetry, alarms, basic LLDP topology, local accounts/RBAC, audit-event view,
OS identity detection for a limited set of command references, reusable
configuration templates, and draft run-plan history.

**Not yet available:** live switch configuration execution, multi-vendor
qualification, protected device credential storage, command approval and
rollback, config backup/diff, firmware lifecycle, SNMP trap/syslog processing,
NTA/flow analysis, customer-scale validation, and OEM/commercial vendor
support.

## Preliminary operating assumptions

- Start with one target device per run plan; bulk deployment is not part of
  this initial slice.
- Create separate templates for each exact vendor/model/OS/firmware profile.
- Confirm each command set in a vendor reference and lab before any future
  live execution.
- Treat all run plans as drafts until a separately approved execution
  capability exists.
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
5. Approved write transport, credential-management system, approvers,
   maintenance windows, backup, pre/post checks, and rollback requirements.
6. Deployment platform, availability/recovery targets, data retention,
   identity provider, SIEM, and support expectations.

## Suggested next milestone

Populate and review templates for the client's confirmed switch matrix, then
validate device matching and plan audit history against a lab or simulator.
After the client approves the configuration domains and execution controls,
design live execution as a separate phase with vendor-specific adapters and
explicit safety gates.

For the detailed customer-specific gap assessment and open questions, see
[`client-requirements-gap-plan.md`](client-requirements-gap-plan.md) and
[`client-clarification-questions-draft.md`](client-clarification-questions-draft.md).
