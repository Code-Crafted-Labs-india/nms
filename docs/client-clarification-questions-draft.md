# Client clarification questions — draft

**Subject:** Information requested to confirm NMS scope and requirements

Dear [Client Contact],

Thank you for the initial details. We understand that switch operating
systems/firmware vary by vendor, the management IP provided is
`192.168.0.1`, switches support SNMP v1, v2, and v3, MIB files have been
shared, and ACLs are not configured by default. We also understand that the
requirement is to configure switches as well as monitor them.

To confirm the supported device matrix, configuration scope, and delivery
estimate, could you please clarify:

1. **Device and interface inventory:** Please share the site/campus list and
   inventory by switch, including vendor, exact model, hardware revision,
   operating system and firmware version, and management IP/subnet. Please
   provide the interface count for each model and the total deployed count.
   By interface count, do you mean physical switch ports only, or should
   logical interfaces (such as VLAN interfaces and link aggregations) also
   be counted? Please include expected growth.
2. **Management IP:** Does `192.168.0.1` identify one switch, the NMS server,
   a management gateway, or a proposed/default address? Please provide the
   unique management address for each switch and confirm how the switches are
   reached across the sites.
3. **Vendor OS/firmware and MIBs:** Please map each shared MIB file to the
   applicable vendor, model, and OS/firmware version, and confirm whether
   vendor-specific MIBs or API/CLI references are available for configuration
   and read-back verification. Please also confirm the exact SNMP variants
   supported (for example, SNMPv2c) and the approved SNMPv3 authentication and
   privacy settings.
4. **Configuration scope and access:** Which switch parameters and workflows
   must be configurable in the first accepted release (for example, VLANs,
   ports, routing, QoS, ACLs, security, and management services)? “All
   features” needs a model-by-model parameter list and acceptance criteria.
   Which write-access methods are approved, and what backup, approval,
   maintenance-window, pre/post-check, and rollback procedures are required?
5. **ACL baseline:** When you say ACLs are not configured by default, do you
   mean the switches currently have no ACL rules, or that ACL configuration
   is not required? Should creating and managing ACLs be included in the
   configuration scope?
6. **Product eligibility:** Can a custom-developed NMS be considered as the
   primary platform? If an exception is required, can you confirm that in
   writing? If not, which OEM or commercial products are approved?
7. **Deployment, identity, and integrations:** Which RHEL release and runtime
   are required? Please confirm identity/MFA/roles, SIEM, email, trap/syslog
   integrations, audit retention, infrastructure constraints, and
   availability/recovery targets.
8. **Monitoring, NTA, acceptance, and phasing:** Which flow sources (NetFlow,
   IPFIX, sFlow, or other) are available? Please specify polling intervals,
   alarm thresholds/latency, retention, reports, topology coverage, measurable
   acceptance criteria, and which requirements may be delivered later.

Please share any available device inventory, network diagrams, security
standards, MIB files with their vendor/model/version mapping, and
acceptance-test documents. Please do not send passwords, SNMP communities, or
other credentials by email; we can coordinate an approved secure method.

Regards,  
[Name]
