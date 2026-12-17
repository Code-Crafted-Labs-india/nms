-- Canonical, idempotent NMS schema recovery migration.
-- Usage: psql -U postgres -d nms_db -v ON_ERROR_STOP=1 -f migration.sql

CREATE EXTENSION IF NOT EXISTS timescaledb CASCADE;

CREATE TABLE IF NOT EXISTS device_models (
    id SERIAL PRIMARY KEY,
    series TEXT NOT NULL,
    model_name TEXT NOT NULL UNIQUE
);

CREATE TABLE IF NOT EXISTS nms_runtime_settings (
    setting_key TEXT PRIMARY KEY,
    setting_value TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO nms_runtime_settings (setting_key, setting_value)
VALUES ('monitoring_mode', 'test')
ON CONFLICT (setting_key) DO NOTHING;

CREATE TABLE IF NOT EXISTS devices (
    id SERIAL PRIMARY KEY,
    hostname VARCHAR(255) NOT NULL UNIQUE,
    ip_address INET NOT NULL UNIQUE,
    snmp_version VARCHAR(10) NOT NULL DEFAULT 'v2c',
    snmp_community VARCHAR(100) NOT NULL DEFAULT 'public',
    device_type VARCHAR(100) NOT NULL DEFAULT 'unknown_discovered',
    location VARCHAR(255),
    asset_tag VARCHAR(255),
    serial_number VARCHAR(255),
    cpu_model VARCHAR(255),
    firmware_version VARCHAR(255),
    memory_total_kb BIGINT,
    is_monitored BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS interfaces (
    id SERIAL PRIMARY KEY,
    device_id INT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    if_index INT NOT NULL,
    if_descr VARCHAR(255) NOT NULL,
    if_type INT,
    speed BIGINT,
    UNIQUE (device_id, if_index)
);

CREATE TABLE IF NOT EXISTS device_health_metrics (
    time TIMESTAMPTZ NOT NULL,
    device_id INT REFERENCES devices(id) ON DELETE CASCADE,
    icmp_status INT,
    icmp_rtt_ms DOUBLE PRECISION,
    icmp_packet_loss DOUBLE PRECISION,
    cpu_utilization DOUBLE PRECISION,
    memory_utilization DOUBLE PRECISION,
    ntp_skew_seconds DOUBLE PRECISION,
    host TEXT,
    url TEXT,
    result_code INT,
    packets_transmitted INT,
    packets_received INT,
    percent_packet_loss DOUBLE PRECISION,
    average_response_ms DOUBLE PRECISION
);

CREATE TABLE IF NOT EXISTS interface_performance_metrics (
    time TIMESTAMPTZ NOT NULL,
    interface_id INT REFERENCES interfaces(id) ON DELETE CASCADE,
    if_oper_status INT,
    if_admin_status INT,
    rx_bytes_delta BIGINT,
    tx_bytes_delta BIGINT,
    rx_errors_delta BIGINT,
    tx_errors_delta BIGINT,
    rx_discards_delta BIGINT,
    tx_discards_delta BIGINT,
    optical_rx_dbm DOUBLE PRECISION,
    optical_tx_dbm DOUBLE PRECISION,
    agent_host TEXT,
    host TEXT,
    "sysName" TEXT,
    "ifIndex" BIGINT,
    "ifDescr" TEXT,
    "ifSpeed" BIGINT,
    "ifHighSpeed" BIGINT,
    "ifOperStatus" BIGINT,
    "ifAdminStatus" BIGINT,
    "ifInOctets" BIGINT,
    "ifHCInOctets" NUMERIC,
    "ifOutOctets" BIGINT,
    "ifHCOutOctets" NUMERIC,
    "ifInErrors" BIGINT,
    "ifOutErrors" BIGINT,
    "ifInDiscards" BIGINT,
    "ifOutDiscards" BIGINT,
    target_device TEXT,
    target_port TEXT
);

ALTER TABLE interface_performance_metrics
    ADD COLUMN IF NOT EXISTS "ifIndex" BIGINT,
    ADD COLUMN IF NOT EXISTS "ifDescr" TEXT,
    ADD COLUMN IF NOT EXISTS "ifSpeed" BIGINT,
    ADD COLUMN IF NOT EXISTS "ifHighSpeed" BIGINT,
    ADD COLUMN IF NOT EXISTS "ifInOctets" BIGINT,
    ADD COLUMN IF NOT EXISTS "ifHCInOctets" NUMERIC,
    ADD COLUMN IF NOT EXISTS "ifOutOctets" BIGINT,
    ADD COLUMN IF NOT EXISTS "ifHCOutOctets" NUMERIC,
    ADD COLUMN IF NOT EXISTS "ifInErrors" BIGINT,
    ADD COLUMN IF NOT EXISTS "ifOutErrors" BIGINT,
    ADD COLUMN IF NOT EXISTS "ifInDiscards" BIGINT,
    ADD COLUMN IF NOT EXISTS "ifOutDiscards" BIGINT;

CREATE TABLE IF NOT EXISTS snmp_device_health (
    time TIMESTAMPTZ NOT NULL,
    agent_host TEXT,
    host TEXT,
    "sysName" TEXT,
    "sysUpTime" BIGINT,
    "sysDescr" TEXT,
    "sysObjectID" TEXT,
    cpu_idle DOUBLE PRECISION,
    cpu_load_1 DOUBLE PRECISION,
    mem_total_kb BIGINT,
    mem_available_kb BIGINT,
    mem_used_bytes BIGINT,
    mem_free_bytes BIGINT
);

ALTER TABLE snmp_device_health
    ADD COLUMN IF NOT EXISTS "sysUpTime" BIGINT,
    ADD COLUMN IF NOT EXISTS "sysDescr" TEXT,
    ADD COLUMN IF NOT EXISTS "sysObjectID" TEXT,
    ADD COLUMN IF NOT EXISTS cpu_idle DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS cpu_load_1 DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS mem_total_kb BIGINT,
    ADD COLUMN IF NOT EXISTS mem_available_kb BIGINT,
    ADD COLUMN IF NOT EXISTS mem_used_bytes BIGINT,
    ADD COLUMN IF NOT EXISTS mem_free_bytes BIGINT;

CREATE TABLE IF NOT EXISTS network_events (
    id BIGSERIAL,
    time TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    device_id INT REFERENCES devices(id) ON DELETE CASCADE,
    alarm_id INT NOT NULL,
    -- alarm_id catalog:
    --   1=device_down  2=link_down  3=high_cpu  4=admin_oper_mismatch
    --   5=high_memory  6=snmp_failure
    event_type VARCHAR(100) NOT NULL,
    severity VARCHAR(20) NOT NULL CHECK (severity IN ('INFO', 'WARNING', 'CRITICAL')),
    message TEXT,
    resolved BOOLEAN NOT NULL DEFAULT FALSE,
    resolved_at TIMESTAMPTZ,
    resolution_note TEXT,
    acknowledged BOOLEAN NOT NULL DEFAULT FALSE,
    acknowledged_at TIMESTAMPTZ,
    acknowledged_by TEXT,
    suppressed_until TIMESTAMPTZ,
    suppression_reason TEXT,
    assigned_to TEXT,
    assigned_at TIMESTAMPTZ,
    assigned_by TEXT,
    source VARCHAR(20) NOT NULL DEFAULT 'poll',
    source_payload TEXT
);

CREATE TABLE IF NOT EXISTS alarm_maintenance_windows (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    device_id INT REFERENCES devices(id) ON DELETE CASCADE,
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL,
    reason TEXT,
    created_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (ends_at > starts_at)
);

CREATE TABLE IF NOT EXISTS notification_policies (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    severity_filter VARCHAR(20) NOT NULL DEFAULT 'ALL',
    target_type VARCHAR(20) NOT NULL CHECK (target_type IN ('webhook', 'email')),
    target TEXT NOT NULL,
    created_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS notification_deliveries (
    id BIGSERIAL PRIMARY KEY,
    policy_id BIGINT REFERENCES notification_policies(id) ON DELETE CASCADE,
    alarm_id BIGINT,
    status VARCHAR(20) NOT NULL CHECK (status IN ('queued', 'sent', 'failed')),
    attempts INTEGER NOT NULL DEFAULT 0,
    last_attempt_at TIMESTAMPTZ,
    error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS discovery_rules (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    cidr VARCHAR(43) NOT NULL,
    snmp_community VARCHAR(100) NOT NULL DEFAULT 'public',
    snmp_version VARCHAR(10) NOT NULL DEFAULT 'v2c',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS dynamic_groups (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    match_field VARCHAR(50) NOT NULL,
    match_value VARCHAR(255) NOT NULL,
    created_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS dashboard_layouts (
    id BIGSERIAL PRIMARY KEY,
    owner_name TEXT NOT NULL,
    name VARCHAR(255) NOT NULL,
    layout_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(owner_name,name)
);

CREATE TABLE IF NOT EXISTS configuration_archives (
    id BIGSERIAL PRIMARY KEY,
    device_id INT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    captured_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    source VARCHAR(50) NOT NULL,
    size_bytes BIGINT NOT NULL DEFAULT 0,
    checksum VARCHAR(128),
    firmware_version TEXT,
    content_encrypted BOOLEAN NOT NULL DEFAULT FALSE,
    content TEXT,
    created_by TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS flow_samples (
    time TIMESTAMPTZ NOT NULL,
    device_id INT REFERENCES devices(id) ON DELETE CASCADE,
    source_address INET,
    destination_address INET,
    source_port INT,
    destination_port INT,
    protocol VARCHAR(20),
    bytes BIGINT NOT NULL DEFAULT 0,
    packets BIGINT NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS firmware_images (
    id BIGSERIAL PRIMARY KEY,
    vendor VARCHAR(255) NOT NULL,
    model VARCHAR(255) NOT NULL,
    firmware_version VARCHAR(255) NOT NULL,
    image_uri TEXT,
    checksum VARCHAR(128),
    approved BOOLEAN NOT NULL DEFAULT FALSE,
    created_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

SELECT create_hypertable('flow_samples', 'time', if_not_exists => TRUE);

-- Application access and administration activity. Store request metadata only;
-- never persist request bodies, credentials, query strings, or client addresses.
CREATE TABLE IF NOT EXISTS audit_events (
    id BIGSERIAL PRIMARY KEY,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    actor TEXT NOT NULL,
    action TEXT NOT NULL,
    outcome TEXT NOT NULL CHECK (outcome IN ('success', 'failure')),
    method TEXT NOT NULL DEFAULT '',
    path TEXT NOT NULL DEFAULT '',
    status_code INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS auth_roles (
    id BIGSERIAL PRIMARY KEY,
    slug TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    is_system BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (slug ~ '^[a-z][a-z0-9_-]{1,31}$')
);

CREATE TABLE IF NOT EXISTS auth_permissions (
    code TEXT PRIMARY KEY,
    description TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS auth_role_permissions (
    role_id BIGINT NOT NULL REFERENCES auth_roles(id) ON DELETE CASCADE,
    permission_code TEXT NOT NULL REFERENCES auth_permissions(code) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_code)
);

CREATE TABLE IF NOT EXISTS auth_users (
    id BIGSERIAL PRIMARY KEY,
    username TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role_id BIGINT NOT NULL REFERENCES auth_roles(id),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (username ~ '^[a-zA-Z0-9_.-]{3,64}$')
);

CREATE TABLE IF NOT EXISTS auth_sessions (
    user_id BIGINT PRIMARY KEY REFERENCES auth_users(id) ON DELETE CASCADE,
    session_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_auth_sessions_expires_at
    ON auth_sessions (expires_at);

-- Configuration plans have an auditable execution lifecycle. Only explicitly
-- qualified strategies may move a plan beyond draft.
CREATE TABLE IF NOT EXISTS configuration_changes (
    id BIGSERIAL PRIMARY KEY,
    device_id INTEGER NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    profile TEXT NOT NULL,
    operation TEXT NOT NULL,
    parameters JSONB NOT NULL,
    commands TEXT[] NOT NULL,
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'running', 'sent', 'verified', 'rolled_back', 'rollback_failed', 'failed')),
    created_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    execution_started_at TIMESTAMPTZ,
    execution_completed_at TIMESTAMPTZ,
    execution_error TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_configuration_changes_created_at
    ON configuration_changes (created_at DESC);

CREATE TABLE IF NOT EXISTS configuration_templates (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    vendor TEXT NOT NULL,
    model TEXT NOT NULL,
    os_family TEXT NOT NULL,
    os_version TEXT NOT NULL,
    profile TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    commands TEXT[] NOT NULL,
    created_by TEXT NOT NULL,
    updated_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (name, model, os_version)
);
CREATE INDEX IF NOT EXISTS idx_configuration_templates_updated_at
    ON configuration_templates (updated_at DESC);

CREATE TABLE IF NOT EXISTS network_topology (
    id SERIAL PRIMARY KEY,
    time TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    source_device TEXT NOT NULL,
    source_port TEXT,
    target_device TEXT NOT NULL,
    target_port TEXT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (source_device, source_port, target_device, target_port)
);

-- Raw Telegraf tables are pre-created so discovery/topology workers can query
-- safely before the first successful SNMP poll. Telegraf may add more columns.
CREATE TABLE IF NOT EXISTS snmp (
    time TIMESTAMPTZ NOT NULL,
    agent_host TEXT,
    host TEXT,
    "sysName" TEXT
);

CREATE TABLE IF NOT EXISTS snmp_interface (
    time TIMESTAMPTZ NOT NULL,
    agent_host TEXT,
    host TEXT,
    "sysName" TEXT,
    "ifIndex" BIGINT,
    "ifDescr" TEXT,
    "ifOperStatus" BIGINT,
    "ifAdminStatus" BIGINT
);

CREATE TABLE IF NOT EXISTS snmp_lldp_topology (
    time TIMESTAMPTZ NOT NULL,
    agent_host TEXT,
    host TEXT,
    "index" TEXT,
    lldp_local_port_num INTEGER,
    lldp_rem_chassis_id TEXT,
    lldp_rem_sys_name TEXT,
    lldp_rem_port_id TEXT,
    target_device TEXT,
    target_port TEXT
);

SELECT create_hypertable('device_health_metrics', 'time', if_not_exists => TRUE);
SELECT create_hypertable('interface_performance_metrics', 'time', if_not_exists => TRUE);
SELECT create_hypertable('snmp_device_health', 'time', if_not_exists => TRUE);
SELECT create_hypertable('network_events', 'time', if_not_exists => TRUE);
SELECT create_hypertable('snmp', 'time', if_not_exists => TRUE);
SELECT create_hypertable('snmp_interface', 'time', if_not_exists => TRUE);
SELECT create_hypertable('snmp_lldp_topology', 'time', if_not_exists => TRUE);

CREATE INDEX IF NOT EXISTS idx_device_health_device_time
    ON device_health_metrics (device_id, time DESC);
CREATE INDEX IF NOT EXISTS idx_interface_perf_interface_time
    ON interface_performance_metrics (interface_id, time DESC);
CREATE INDEX IF NOT EXISTS idx_interface_raw_target_index_time
    ON interface_performance_metrics (agent_host, "ifIndex", time DESC);
CREATE INDEX IF NOT EXISTS idx_snmp_health_agent_time
    ON snmp_device_health (agent_host, time DESC);
CREATE INDEX IF NOT EXISTS idx_network_events_open
    ON network_events (resolved, severity, time DESC);
CREATE INDEX IF NOT EXISTS idx_audit_events_occurred_at
    ON audit_events (occurred_at DESC);
CREATE INDEX IF NOT EXISTS idx_topology_updated
    ON network_topology (updated_at DESC);

INSERT INTO devices (hostname, ip_address, device_type, location) VALUES
    ('mock-switch-01', '192.168.10.10', 'Switch', 'Virtual Rack 1'),
    ('mock-switch-02', '192.168.10.11', 'Switch', 'Virtual Rack 1'),
    ('mock-router-01', '192.168.10.19', 'Router', 'Virtual Rack 2'),
    ('mock-router-02', '192.168.10.20', 'Router', 'Virtual Rack 2'),
    ('mock-core-01',   '192.168.10.30', 'Core',   'Virtual Core')
ON CONFLICT DO NOTHING;
