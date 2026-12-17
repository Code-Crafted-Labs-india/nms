export type MetricPoint = { time: string; device: string; value: number }
export type Device = { id:number; hostname:string; ipAddress:string; type:string; location:string; status:'online'|'offline'; rttMs:number|null; lastUpdate:string|null }
export type NetworkEvent = { id:number; time:string; device:string; severity:'INFO'|'WARNING'|'CRITICAL'; type:string; message:string; acknowledged:boolean; assignedTo:string }
export type TopologyEdge = { id:string; source:string; target:string; sourcePort:string; targetPort:string }
export type DashboardData = { generatedAt:string; overview:{ monitored:number; online:number; offline:number; openAlerts:number }; devices:Device[]; events:NetworkEvent[]; latency:MetricPoint[]; cpu:MetricPoint[]; memory:MetricPoint[]; topology:TopologyEdge[] }
export type DashboardLayout = { name:string; widgets:string[] }

// Inventory types — align with handlers/inventory.go
export type InventoryDevice = {
  id: number; hostname: string; ipAddress: string; deviceType: string; location: string
  assetTag: string; serialNumber: string; cpuModel: string; firmwareVersion: string
  memoryTotalKb: number|null
  isMonitored: boolean; snmpVersion: string; createdAt: string
  status: 'online'|'offline'|'unknown'
  rttMs: number|null; packetLoss: number|null; openAlarms: number; lastPoll: string|null
  upInterfaces: number; downInterfaces: number
}
export type InventoryResponse = { devices: InventoryDevice[]; total: number; page: number; pageSize: number; totalPages: number }
export type DeviceModel = { series: string; modelName: string }
export type OpManagerDevice = {
  id: string; moid: number; deviceName: string; displayName: string; ipaddress: string
  vendorName: string; type: string; category: string; statusStr: string
  statusNum: string; interfaceCount: number; isSNMP: boolean; isSuppressed: boolean
}
export type OpManagerDevicePage = { devices: OpManagerDevice[]; total: number; page: number; page_size: number }

export type AuditEvent = {
  id: number; occurred_at: string; actor: string; action: string
  outcome: 'success'|'failure'; method: string; path: string; status_code: number
}
export type AuditResponse = { events: AuditEvent[]; page: number; page_size: number }
export type MonitoringMode = 'test'|'production'
export type MonitoringModeState = { mode:MonitoringMode; testDeviceCount:number; liveDeviceCount:number }
export type NotificationPolicy = { id:number; name:string; enabled:boolean; severityFilter:string; targetType:'webhook'|'email'; target:string; createdBy:string; createdAt:string }
export type MaintenanceWindow = { id:number; name:string; deviceId:number|null; hostname:string; startsAt:string; endsAt:string; reason:string; createdBy:string }
export type AuthSession = {
  csrfToken:string; username:string; role:string; permissions:string[]
}
export type AuthPermission = { code:string; description:string }
export type AuthRole = {
  id:number; slug:string; description:string; isSystem:boolean; permissions:string[]
}
export type AuthUser = {
  id:number; username:string; roleId:number; role:string; isActive:boolean; createdAt:string
}
export type RolePayload = { slug:string; description:string; permissions:string[] }
export type UserCreatePayload = { username:string; password:string; roleId:number }
export type UserUpdatePayload = { roleId?:number; isActive?:boolean; password?:string }
export type ConfigurationPlan = {
  id:number; device_id:number; hostname:string; profile:string; operation:string
  parameters:Record<string, unknown>; commands:string[]
  status:'draft'|'running'|'sent'|'verified'|'rolled_back'|'rollback_failed'|'failed'
  created_by:string; created_at:string; execution_started_at:string|null
  execution_completed_at:string|null; execution_error:string
}
export type ConfigurationPlanRequest = {
  device_id:number; profile:string; operation:'create_vlan'|'configure_port'; vlan_id:number
  vlan_name?:string; interface?:string; port_mode?:'access'|'trunk'; allowed_vlans?:number[]
}
export type ConfigurationOSDetection = {
  status:'supported'|'unidentified'|'version_unreported'|'unsupported_version'|'identity_unconfirmed'|'unsupported'
  family:string; version:string; profile:string; profileName:string
  confidence:'high'|'medium'|'low'|'none'; reason:string; evidence:string[]; observedAt:string
}
export type ConfigurationDevice = {
  id:number; hostname:string; ipAddress:string; deviceType:string
  osDetection:ConfigurationOSDetection
}
export type ConfigurationTemplate = {
  id:number; name:string; vendor:string; model:string; os_family:string; os_version:string
  profile:string; description:string; commands:string[]; created_by:string; updated_by:string
  created_at:string; updated_at:string
}
export type ConfigurationTemplatePayload = {
  name:string; vendor:string; model:string; os_family:string; os_version:string
  profile:string; description:string; commands:string[]
}
export type ConfigurationTemplatePlanResponse = {
  id:number; hostname:string; template:string; profile:string; commands:string[]
  status:'draft'; message:string
}
export type DevicePayload = {
  hostname: string; ip_address: string; device_type: string; location: string
  asset_tag: string; serial_number: string; cpu_model: string
  firmware_version: string; memory_total_kb: number|null
  snmp_community: string; snmp_version: string; is_monitored: boolean
}

export type DeviceAlarm = {
  id: number; time: string; severity: string; eventType: string; message: string
  resolved: boolean; resolvedAt: string|null
  resolutionNote: string|null
  acknowledged: boolean; acknowledgedAt: string|null; acknowledgedBy: string|null
  suppressedUntil: string|null; suppressionReason: string|null
  assignedTo:string|null
}
export type DeviceInterface = {
  id: number; ifIndex: number; ifDescr: string; speedBps: number|null
  rxBps: number|null; txBps: number|null
  rxUtilizationPct: number|null; txUtilizationPct: number|null
  operStatus: number; adminStatus: number
  rxBytesDelta: number|null; txBytesDelta: number|null
  rxErrors: number|null; txErrors: number|null; rxDiscards: number|null; txDiscards: number|null
  opticalRxDbm: number|null; opticalTxDbm: number|null; lastSeen: string|null
}
export type InterfaceHistoryPoint = {
  time:string
  rxBps:number|null; txBps:number|null
  rxUtilizationPct:number|null; txUtilizationPct:number|null
  rxErrorsDelta:number|null; txErrorsDelta:number|null
  rxDiscardsDelta:number|null; txDiscardsDelta:number|null
}
export type InterfaceHistory = {
  ifIndex:number; ifDescr:string; minutes:number
  points:InterfaceHistoryPoint[]
}
export type DeviceDetail = {
  id: number; hostname: string; ipAddress: string; deviceType: string; location: string
  assetTag: string; serialNumber: string; cpuModel: string; firmwareVersion: string
  memoryTotalKb: number|null
  isMonitored: boolean; snmpVersion: string; createdAt: string
  status: string; rttMs: number|null; packetLoss: number|null; lastPoll: string|null
  cpuUtilization: number|null; memoryUtilization: number|null
  healthObservedAt: string|null
  openAlarmCount: number; alarms: DeviceAlarm[]; interfaces: DeviceInterface[]
}

export class ApiError extends Error {
  status: number
  constructor(status:number, message?:string) { super(message || `API request failed: ${status}`); this.status = status }
}
let csrfToken = ''
async function request<T>(path:string, init:RequestInit={}) {
  const response = await fetch(path, { credentials:'same-origin', cache:'no-store', ...init, headers:{ ...(init.body?{'Content-Type':'application/json'}:{}), ...(csrfToken?{'X-CSRF-Token':csrfToken}:{}), ...init.headers } })
  if(!response.ok) {
    let message = ''
    try { message = (await response.json() as {error?:string}).error ?? '' } catch { /* Keep the status fallback. */ }
    throw new ApiError(response.status, message)
  }
  if(response.status===204) return undefined as T
  return response.json() as Promise<T>
}
export const dashboardApi = {
  async login(username:string,password:string) { const session=await request<AuthSession>('/api/session',{method:'POST',body:JSON.stringify({username,password})}); csrfToken=session.csrfToken; return session },
  async session() { const session=await request<AuthSession>('/api/session'); csrfToken=session.csrfToken; return session },
  async logout() { await request<void>('/api/session',{method:'DELETE'}); csrfToken='' },
  dashboard() { return request<DashboardData>('/api/v1/dashboard') },
  dashboardLayout() { return request<DashboardLayout>('/api/v1/dashboard-layouts') },
  saveDashboardLayout(widgets:string[]) { return request<{status:string}>('/api/v1/dashboard-layouts',{method:'PUT',body:JSON.stringify({widgets})}) },
  monitoringMode() { return request<MonitoringModeState>('/api/v1/monitoring-mode') },
  setMonitoringMode(mode:MonitoringMode) { return request<MonitoringModeState>('/api/v1/monitoring-mode',{method:'PUT',body:JSON.stringify({mode})}) },
  inventory(params: Record<string, string|number> = {}) {
    const qs = new URLSearchParams(Object.entries(params).map(([k,v])=>[k,String(v)])).toString()
    return request<InventoryResponse>(`/api/v1/devices${qs ? '?'+qs : ''}`)
  },
  deviceModels() { return request<DeviceModel[]>('/api/v1/device-models') },
  createDevice(payload: DevicePayload) { return request<void>('/api/devices', { method:'POST', body:JSON.stringify(payload) }) },
  updateDevice(id:number, payload:DevicePayload) { return request<void>(`/api/devices/${id}`, { method:'PUT', body:JSON.stringify(payload) }) },
  deleteDevice(id:number) { return request<void>(`/api/devices/${id}`, { method:'DELETE' }) },
  deviceDetail(id: number) { return request<DeviceDetail>(`/api/v1/devices/${id}`) },
  interfaceHistory(id: number, ifIndex: number, minutes = 60) {
    return request<InterfaceHistory>(`/api/v1/devices/${id}/interface-history?if_index=${ifIndex}&minutes=${minutes}`)
  },
  resolveAlarm(id: number, note = '') { return request<void>(`/api/v1/alarms/${id}/resolve`, { method: 'POST', body: JSON.stringify({note}) }) },
  acknowledgeAlarm(id: number) { return request<void>(`/api/v1/alarms/${id}/acknowledge`, { method: 'POST', body: '{}' }) },
  suppressAlarm(id: number, minutes: number, reason: string) { return request<void>(`/api/v1/alarms/${id}/suppress`, { method: 'POST', body: JSON.stringify({minutes, reason}) }) },
  assignAlarm(id: number, assignee: string) { return request<void>(`/api/v1/alarms/${id}/assign`, { method: 'POST', body: JSON.stringify({assignee}) }) },
  notifications() { return request<{policies:NotificationPolicy[]}>('/api/v1/notifications') },
  createNotification(payload:{name:string;enabled:boolean;severityFilter:string;targetType:'webhook'|'email';target:string}) { return request<{status:string;id:string}>('/api/v1/notifications',{method:'POST',body:JSON.stringify(payload)}) },
  maintenanceWindows() { return request<{windows:MaintenanceWindow[]}>('/api/v1/maintenance-windows') },
  createMaintenanceWindow(payload:{name:string;deviceId:number|null;startsAt:string;endsAt:string;reason:string}) { return request<{status:string;id:string}>('/api/v1/maintenance-windows',{method:'POST',body:JSON.stringify(payload)}) },
  audit(page = 1, pageSize = 50) { return request<AuditResponse>(`/api/v1/audit?page=${page}&page_size=${pageSize}`) },
  permissions() { return request<{permissions:AuthPermission[]}>('/api/v1/permissions') },
  roles() { return request<{roles:AuthRole[]}>('/api/v1/roles') },
  createRole(payload:RolePayload) { return request<{role:AuthRole}>('/api/v1/roles',{method:'POST',body:JSON.stringify(payload)}) },
  updateRole(id:number,payload:RolePayload) { return request<{role:AuthRole}>(`/api/v1/roles/${id}`,{method:'PUT',body:JSON.stringify(payload)}) },
  deleteRole(id:number) { return request<void>(`/api/v1/roles/${id}`,{method:'DELETE'}) },
  users() { return request<{users:AuthUser[]}>('/api/v1/users') },
  createUser(payload:UserCreatePayload) { return request<{user:AuthUser}>('/api/v1/users',{method:'POST',body:JSON.stringify(payload)}) },
  updateUser(id:number,payload:UserUpdatePayload) { return request<{user:AuthUser}>(`/api/v1/users/${id}`,{method:'PUT',body:JSON.stringify(payload)}) },
  configurationPlans() { return request<{plans:ConfigurationPlan[]}>('/api/v1/configuration/plans') },
  executeConfigurationPlan(id:number, hostname:string, operation:string) {
    return request<{id:number;hostname:string;status:string;message:string}>(`/api/v1/configuration/plans/${id}/execute`,{
      method:'POST',body:JSON.stringify({confirm_hostname:hostname,confirm_operation:operation}),
    })
  },
  configurationDevices() { return request<{devices:ConfigurationDevice[]}>('/api/v1/configuration/devices') },
  createConfigurationPlan(payload:ConfigurationPlanRequest) { return request<{id:number;hostname:string;profile:string;operation:string;commands:string[];status:'draft'}>('/api/v1/configuration/plans',{method:'POST',body:JSON.stringify(payload)}) },
  configurationTemplates() { return request<{templates:ConfigurationTemplate[]}>('/api/v1/configuration/templates') },
  createConfigurationTemplate(payload:ConfigurationTemplatePayload) { return request<{template:ConfigurationTemplate}>('/api/v1/configuration/templates',{method:'POST',body:JSON.stringify(payload)}) },
  updateConfigurationTemplate(id:number,payload:ConfigurationTemplatePayload) { return request<{template:ConfigurationTemplate}>(`/api/v1/configuration/templates/${id}`,{method:'PUT',body:JSON.stringify(payload)}) },
  deleteConfigurationTemplate(id:number) { return request<void>(`/api/v1/configuration/templates/${id}`,{method:'DELETE'}) },
  createConfigurationTemplatePlan(id:number,deviceId:number,variables:Record<string,string>) { return request<ConfigurationTemplatePlanResponse>(`/api/v1/configuration/templates/${id}/plans`,{method:'POST',body:JSON.stringify({device_id:deviceId,variables})}) },
}
