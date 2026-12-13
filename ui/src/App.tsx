import { useCallback, useEffect, useMemo, useState } from 'react'
import type { FormEvent } from 'react'
import {
  Activity, AlertTriangle, Bell, CheckCircle, ChevronLeft, ChevronRight, ClipboardList,
  CircleCheck, Cpu, Filter, LayoutDashboard, LockKeyhole, LogOut,
  MemoryStick, Network, Plus, Radio, RefreshCw, Search,
  Server, ShieldCheck, Wifi, WifiOff, X, Zap, Settings2, ShieldAlert, Save,
  Pencil, Trash2,
} from 'lucide-react'
import {
  ApiError, dashboardApi,
  type AuthPermission, type AuthRole, type AuthSession, type AuthUser,
  type DashboardData, type MetricPoint,
  type InventoryDevice, type DeviceDetail, type DeviceAlarm, type DeviceInterface,
  type DeviceModel, type DevicePayload, type AuditEvent, type MonitoringMode, type MonitoringModeState,
<<<<<<< HEAD
  type ConfigurationPlan, type ConfigurationPlanRequest, type ConfigurationDevice, type RolePayload,
} from './api'

type View = 'overview' | 'topology' | 'alerts' | 'inventory' | 'configuration' | 'audit' | 'access'
=======
  type ConfigurationPlan, type ConfigurationPlanRequest, type ConfigurationDevice,
  type OpManagerDevicePage,
} from './api'

type View = 'overview' | 'topology' | 'alerts' | 'inventory' | 'configuration' | 'audit' | 'opmanager'
>>>>>>> feat/commercial-nms-adoption
const emptyDashboard: DashboardData = {
  generatedAt: '', overview: { monitored: 0, online: 0, offline: 0, openAlerts: 0 },
  devices: [], events: [], latency: [], cpu: [], memory: [], topology: [],
}

// ────────────────────────── LOGIN ──────────────────────────
function Login({ onAuthenticated }: { onAuthenticated: (session:AuthSession) => void }) {
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  async function submit(event: FormEvent) {
    event.preventDefault(); setBusy(true); setError('')
    try { const session=await dashboardApi.login(username,password); setPassword(''); onAuthenticated(session) }
    catch (err) {
      if (err instanceof ApiError && err.status===401) setError('Invalid username or password.')
      else setError(err instanceof Error ? err.message : 'Unable to sign in right now.')
    }
    finally { setBusy(false) }
  }
  return <main className="grid min-h-screen place-items-center bg-[#07100f] px-6 text-slate-100">
    <div className="absolute inset-0 bg-[radial-gradient(circle_at_50%_0%,rgba(36,211,164,.12),transparent_42%)]" />
    <section className="relative w-full max-w-md rounded-2xl border border-white/10 bg-[#0c1716]/95 p-8 shadow-2xl shadow-black/40">
      <div className="mb-8 flex items-center gap-3"><img src="/ccl-logo-dark.png" alt="Code Crafted Labs" className="size-12 rounded-full object-cover"/><div><p className="text-xs font-semibold uppercase tracking-[.18em] text-[#d6ff8a]">Code Crafted Labs</p><h1 className="text-xl font-semibold">NMS operations</h1></div></div>
      <div className="mb-6 rounded-lg border border-white/8 bg-white/[.025] p-4 text-sm leading-6 text-slate-400"><div className="mb-1 flex items-center gap-2 font-medium text-slate-200"><LockKeyhole size={15} /> Restricted system</div>Authorized personnel only. Activity is subject to monitoring and audit.</div>
      <form onSubmit={submit} className="space-y-4">
        <label className="block text-xs font-semibold uppercase tracking-wider text-slate-400" htmlFor="username">Username<input id="username" autoComplete="username" required maxLength={64} value={username} onChange={e=>setUsername(e.target.value)} className="mt-2 w-full rounded-lg border border-white/10 bg-black/20 px-4 py-3 text-sm normal-case outline-none transition focus:border-emerald-400/60 focus:ring-2 focus:ring-emerald-400/10"/></label>
        <label className="block text-xs font-semibold uppercase tracking-wider text-slate-400" htmlFor="password">Password<input id="password" type="password" autoComplete="current-password" required value={password} onChange={e=>setPassword(e.target.value)} className="mt-2 w-full rounded-lg border border-white/10 bg-black/20 px-4 py-3 text-sm normal-case outline-none transition focus:border-emerald-400/60 focus:ring-2 focus:ring-emerald-400/10"/></label>
        {error && <p role="alert" className="text-sm text-rose-300">{error}</p>}
        <button disabled={busy} className="flex w-full items-center justify-center gap-2 rounded-lg bg-emerald-400 px-4 py-3 text-sm font-bold text-[#06100e] transition hover:bg-emerald-300 disabled:opacity-50">{busy ? <RefreshCw className="animate-spin" size={16} /> : <LockKeyhole size={16} />} Sign in</button>
      </form>
      <p className="mt-6 text-center text-xs text-slate-600">Passwords are verified by the NMS server and are not stored by this client.</p>
    </section>
  </main>
}

// ────────────────────────── SPARKLINE ──────────────────────────
function Sparkline({ points, color = '#34d399' }: { points: MetricPoint[], color?: string }) {
  const values = points.slice(-36).map(point => point.value)
  if (values.length < 2) return <div className="grid h-28 place-items-center text-xs text-slate-600">Awaiting telemetry</div>
  const min = Math.min(...values), max = Math.max(...values), range = Math.max(max - min, 1)
  const line = values.map((value, index) => `${(index / (values.length - 1)) * 300},${100 - ((value - min) / range) * 80}`).join(' ')
  return <svg viewBox="0 0 300 110" className="h-28 w-full overflow-visible" role="img" aria-label="Recent metric trend">{[20, 60, 100].map(y => <line key={y} x1="0" x2="300" y1={y} y2={y} stroke="rgba(148,163,184,.09)" />)}<polyline points={line} fill="none" stroke={color} strokeWidth="2.2" strokeLinejoin="round" strokeLinecap="round" /></svg>
}

// ────────────────────────── STAT CARD ──────────────────────────
function Stat({ label, value, detail, icon, tone = 'emerald' }: { label: string, value: number, detail: string, icon: React.ReactNode, tone?: 'emerald'|'rose'|'amber'|'sky' }) {
  const tones = { emerald:'text-emerald-300 bg-emerald-400/10 border-emerald-400/20', rose:'text-rose-300 bg-rose-400/10 border-rose-400/20', amber:'text-amber-300 bg-amber-400/10 border-amber-400/20', sky:'text-sky-300 bg-sky-400/10 border-sky-400/20' }
  return <article className="panel p-5"><div className="flex items-start justify-between"><div><p className="label">{label}</p><p className="mt-3 text-3xl font-semibold tracking-tight text-white">{value}</p></div><div className={`grid size-10 place-items-center rounded-lg border ${tones[tone]}`}>{icon}</div></div><p className="mt-4 text-xs text-slate-500">{detail}</p></article>
}

function MetricCard({ title, icon, points, color, suffix }: { title:string, icon:React.ReactNode, points:MetricPoint[], color:string, suffix:string }) {
  const last = points.at(-1)?.value
  return <article className="panel p-5"><header className="flex items-center justify-between"><div className="flex items-center gap-2 text-sm font-semibold text-slate-200">{icon}{title}</div><div className="text-lg font-semibold text-white">{last == null ? '—' : `${last.toFixed(1)}${suffix}`}</div></header><div className="mt-2"><Sparkline points={points} color={color}/></div></article>
}

// ────────────────────────── DEVICE TABLE ──────────────────────────
function DeviceTable({ devices }: { devices: DashboardData['devices'] }) {
  return <section className="panel mt-4 overflow-hidden"><header className="flex items-center justify-between border-b border-white/7 px-5 py-4"><div><p className="label">Asset status</p><h2 className="mt-1 font-semibold text-white">Managed infrastructure</h2></div><Network className="text-slate-500" size={20}/></header><div className="overflow-x-auto"><table className="w-full min-w-[700px] text-left text-sm"><thead className="bg-black/10 text-[11px] uppercase tracking-wider text-slate-500"><tr><th>Asset</th><th>Address</th><th>Role</th><th>Location</th><th>Latency</th><th>Status</th></tr></thead><tbody>{devices.map(device=><tr key={device.id} className="border-t border-white/[.055]"><td><div className="font-medium text-slate-200">{device.hostname}</div></td><td className="font-mono text-xs text-slate-400">{device.ipAddress}</td><td>{device.type}</td><td>{device.location}</td><td>{device.rttMs == null ? '—' : `${device.rttMs.toFixed(1)} ms`}</td><td><span className={`status ${device.status === 'online' ? 'status-up':'status-down'}`}><span className="size-1.5 rounded-full bg-current"/>{device.status}</span></td></tr>)}</tbody></table>{!devices.length && <div className="p-10 text-center text-sm text-slate-500">No managed assets returned by the telemetry service.</div>}</div></section>
}

// ────────────────────────── TOPOLOGY ──────────────────────────
function TopologyMap({ data }: { data: DashboardData }) {
  const [search, setSearch] = useState('')
  const [typeFilter, setTypeFilter] = useState('all')
  const [statusFilter, setStatusFilter] = useState('all')
  const [selectedNode, setSelectedNode] = useState<string|null>(null)
  const devicesByName = useMemo(() => new Map(data.devices.map(device => [device.hostname, device])), [data.devices])
  const allNodes = useMemo(() => {
    const names = new Set(data.devices.map(device => device.hostname))
    data.topology.forEach(edge => { names.add(edge.source); names.add(edge.target) })
    return [...names].map(name => {
      const device = devicesByName.get(name)
      const rawType = device?.type || 'Unmanaged'
      const type = /core/i.test(rawType) ? 'Core' : /router/i.test(rawType) ? 'Router' : /firewall|security/i.test(rawType) ? 'Security' : /switch/i.test(rawType) ? 'Switch' : /wireless|access.?point|ap\b/i.test(rawType) ? 'Wireless' : 'Other'
      return { name, device, type }
    }).sort((a, b) => a.type.localeCompare(b.type) || a.name.localeCompare(b.name))
  }, [data.devices, data.topology, devicesByName])
  const types = [...new Set(allNodes.map(node => node.type))]
  const nodes = allNodes.filter(node => {
    const text = `${node.name} ${node.device?.ipAddress || ''} ${node.device?.location || ''}`.toLowerCase()
    return (!search || text.includes(search.toLowerCase())) && (typeFilter === 'all' || node.type === typeFilter) && (statusFilter === 'all' || (node.device?.status || 'unknown') === statusFilter)
  })
  const canvasWidth = Math.max(900, types.length * 220 + 60)
  const grouped = new Map<string, typeof nodes>()
  nodes.forEach(node => grouped.set(node.type, [...(grouped.get(node.type) || []), node]))
  let maxRows = 1
  const positions = new Map<string, (typeof nodes)[number] & { x:number; y:number }>()
  types.forEach((type, column) => {
    const group = grouped.get(type) || []
    maxRows = Math.max(maxRows, group.length)
    group.forEach((node, row) => positions.set(node.name, { ...node, x: 110 + column * 220, y: 92 + row * 98 }))
  })
  const canvasHeight = Math.max(500, maxRows * 98 + 100)
  const visibleEdges = data.topology.filter(edge => positions.has(edge.source) && positions.has(edge.target))
  const offline = nodes.flatMap(node => node.device?.status === 'offline' ? [node.device] : [])
  const selected = selectedNode ? positions.get(selectedNode) : undefined
  const statusColor = (status?: string) => status === 'online' ? '#34d399' : status === 'offline' ? '#fb7185' : '#64748b'
  const selectClass = 'min-w-0 rounded-lg border border-white/10 bg-[#0c1716] px-3 py-2 text-xs text-slate-200 outline-none focus:border-emerald-400/50'

  return <section className="grid min-w-0 gap-4 xl:grid-cols-[minmax(0,1fr)_280px]">
    <article className="panel min-w-0 overflow-hidden">
      <header className="flex flex-wrap items-center justify-between gap-3 border-b border-white/7 px-5 py-4"><div><p className="label">Network topology</p><h2 className="mt-1 font-semibold text-white">Device interconnection map</h2><p className="mt-1 text-xs text-slate-500">Role lanes, search and filters keep larger inventories navigable.</p></div><div className="flex gap-4 text-xs"><span className="flex items-center gap-2 text-slate-400"><i className="size-2 rounded-full bg-emerald-400"/>Online</span><span className="flex items-center gap-2 text-slate-400"><i className="size-2 rounded-full bg-rose-400"/>Down</span><span className="flex items-center gap-2 text-slate-400"><i className="size-2 rounded-full bg-slate-500"/>Unknown</span></div></header>
      <div className="grid gap-2 border-b border-white/7 p-4 sm:grid-cols-[minmax(180px,1fr)_150px_150px]"><label className="relative"><Search size={14} className="absolute left-3 top-1/2 -translate-y-1/2 text-slate-500"/><input aria-label="Search topology" className={`${selectClass} w-full pl-9`} placeholder="Find device, IP or location" value={search} onChange={event=>setSearch(event.target.value)}/></label><select aria-label="Filter topology by role" className={selectClass} value={typeFilter} onChange={event=>setTypeFilter(event.target.value)}><option value="all">All roles</option>{types.map(type=><option key={type} value={type}>{type}</option>)}</select><select aria-label="Filter topology by status" className={selectClass} value={statusFilter} onChange={event=>setStatusFilter(event.target.value)}><option value="all">All statuses</option><option value="online">Online</option><option value="offline">Down</option><option value="unknown">Unknown</option></select></div>
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-white/7 px-4 py-2 text-[11px] text-slate-500"><span>Showing {nodes.length} of {allNodes.length} devices · {visibleEdges.length} visible links</span><span>Scroll the map to inspect all devices</span></div>
      <div className="max-h-[72vh] min-h-[480px] overflow-auto bg-[radial-gradient(circle_at_center,rgba(52,211,153,.045),transparent_48%)] p-3">
        {nodes.length ? <svg width={canvasWidth} height={canvasHeight} viewBox={`0 0 ${canvasWidth} ${canvasHeight}`} role="img" aria-label={`Network topology showing ${nodes.length} devices and ${visibleEdges.length} links`}>
          <defs><pattern id="topologyGrid" width="32" height="32" patternUnits="userSpaceOnUse"><circle cx="1" cy="1" r="1" fill="rgba(148,163,184,.10)"/></pattern></defs>
          <rect width={canvasWidth} height={canvasHeight} fill="url(#topologyGrid)"/>
          {types.map((type, column)=><g key={type}><text x={110+column*220} y="28" textAnchor="middle" fill="#94a3b8" fontSize="12" fontWeight="700" letterSpacing="1">{type.toUpperCase()}</text><line x1={110+column*220} y1="42" x2={110+column*220} y2={canvasHeight-24} stroke="rgba(148,163,184,.08)" strokeDasharray="3 7"/></g>)}
          {visibleEdges.map(edge => {
            const source = positions.get(edge.source)!, target = positions.get(edge.target)!
            const down = source.device?.status === 'offline' || target.device?.status === 'offline'
            const highlighted = selectedNode === edge.source || selectedNode === edge.target
            const midX = (source.x + target.x) / 2
            return <g key={edge.id} opacity={selectedNode && !highlighted ? .16 : .8}><path d={`M ${source.x} ${source.y} C ${midX} ${source.y}, ${midX} ${target.y}, ${target.x} ${target.y}`} fill="none" stroke={down ? '#fb7185' : highlighted ? '#d6ff8a' : '#34d399'} strokeWidth={highlighted ? 2.5 : 1.5} strokeDasharray={down ? '6 5' : undefined}/><title>{edge.source} · {edge.sourcePort || 'port'} ↔ {edge.target} · {edge.targetPort || 'port'}</title></g>
          })}
          {nodes.map(node => {
            const point = positions.get(node.name)!, color = statusColor(node.device?.status), isSelected = selectedNode === node.name
            const degree = data.topology.filter(edge => edge.source === node.name || edge.target === node.name).length
            return <g key={node.name} transform={`translate(${point.x} ${point.y})`} tabIndex={0} role="button" aria-label={`${node.name}, ${node.device?.status || 'unknown'}, ${degree} links`} onClick={()=>setSelectedNode(isSelected ? null : node.name)} onKeyDown={event=>{if(event.key==='Enter'||event.key===' '){event.preventDefault();setSelectedNode(isSelected ? null : node.name)}}} className="cursor-pointer outline-none">
              <rect x="-86" y="-29" width="172" height="58" rx="10" fill="#0d1917" stroke={isSelected ? '#d6ff8a' : color} strokeWidth={isSelected ? 2.5 : 1.5}/><circle cx="-69" cy="0" r="6" fill={color}/>
              <text x="-57" y="-3" fill="#e2e8f0" fontSize="12" fontWeight="600">{node.name.length > 20 ? `${node.name.slice(0,19)}…` : node.name}</text><text x="-57" y="15" fill="#64748b" fontSize="10">{node.device?.ipAddress || 'Unmanaged'} · {degree} links</text>
              <title>{node.name} · {node.device?.type || 'Unmanaged'} · {node.device?.location || 'No location'} · {node.device?.status || 'unknown'}</title>
            </g>
          })}
        </svg> : <div className="grid min-h-[420px] place-items-center p-8 text-center"><div><Network className="mx-auto text-slate-600" size={28}/><p className="mt-3 text-sm font-medium text-slate-300">No devices match these filters</p><p className="mt-1 text-xs text-slate-500">Clear the search or choose another role or status.</p></div></div>}
        {!data.topology.length && nodes.length > 0 && <div className="mx-auto mt-3 max-w-xl rounded-lg border border-amber-400/15 bg-amber-400/[.04] p-3 text-xs leading-5 text-slate-400">No LLDP links have been received. Nodes are shown from managed inventory; enable LLDP and allow LLDP-MIB reads to populate connections.</div>}
      </div>
    </article>
    <aside className="min-w-0 space-y-4"><article className="panel p-5"><p className="label">Topology summary</p><div className="mt-4 space-y-3"><div className="flex justify-between text-sm text-slate-400"><span>Devices shown</span><strong className="text-white">{nodes.length} / {allNodes.length}</strong></div><div className="h-px bg-white/7"/><div className="flex justify-between text-sm text-slate-400"><span>Visible links</span><strong className="text-white">{visibleEdges.length}</strong></div><div className="h-px bg-white/7"/><div className="flex justify-between text-sm text-slate-400"><span>Down devices</span><strong className={offline.length ? 'text-rose-300':'text-emerald-300'}>{offline.length}</strong></div></div></article>
      <article className="panel p-4"><p className="label">Selected device</p>{selected ? <div className="mt-3 space-y-2 text-xs"><p className="break-all font-semibold text-slate-100">{selected.name}</p><p className="text-slate-400">{selected.device?.ipAddress || 'Unmanaged'} · {selected.device?.status || 'unknown'}</p><p className="text-slate-500">{selected.device?.type || 'Unmanaged'} · {selected.device?.location || 'No location'}</p><p className="text-slate-500">{selected.device?.rttMs == null ? 'RTT unavailable' : `RTT ${selected.device.rttMs.toFixed(1)} ms`}</p><div className="border-t border-white/7 pt-2"><p className="mb-1 text-slate-400">Connected ports</p>{data.topology.filter(edge=>edge.source===selected.name||edge.target===selected.name).slice(0,12).map(edge=><p key={edge.id} className="break-all py-1 text-[10px] text-slate-500">{edge.source===selected.name ? `${edge.sourcePort} ↔ ${edge.target} ${edge.targetPort}` : `${edge.targetPort} ↔ ${edge.source} ${edge.sourcePort}`}</p>)}</div></div> : <p className="mt-3 text-xs leading-5 text-slate-500">Select a device in the map to inspect its address, health, location and connected ports.</p>}</article>
      <article className="rounded-xl border border-sky-400/15 bg-sky-400/[.035] p-4"><p className="text-xs font-semibold text-sky-200">VLAN overlay · not available yet</p><p className="mt-2 text-xs leading-5 text-slate-400">Current telemetry does not report VLAN membership. VLAN configuration is stored as draft plans only, so this graph will not imply VLANs until membership data is collected.</p></article>
      <article className="panel overflow-hidden"><header className="border-b border-white/7 p-4"><p className="label">Service impact</p></header>{offline.length ? <div className="max-h-72 divide-y divide-white/[.06] overflow-auto">{offline.map(device=><div key={device.id} className="flex items-center gap-3 p-3"><span className="size-2 shrink-0 rounded-full bg-rose-400 shadow-[0_0_8px_#fb7185]"/><div className="min-w-0"><p className="truncate text-sm font-medium text-slate-200">{device.hostname}</p><p className="text-xs text-slate-500">{device.ipAddress}</p></div></div>)}</div> : <div className="grid place-items-center gap-2 p-8 text-center text-sm text-slate-500"><CircleCheck className="text-emerald-400" size={24}/>All visible devices operational</div>}</article>
    </aside>
  </section>
}

// ────────────────────────── OVERVIEW ──────────────────────────
function Overview({ data }: { data: DashboardData }) {
  const latency = useMemo(() => data.latency.slice(-80), [data.latency])
  const health = data.overview.monitored ? Math.round(data.overview.online / data.overview.monitored * 100) : 0
  return <><section className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4"><Stat label="Monitored assets" value={data.overview.monitored} detail="Inventory under active supervision" icon={<Server size={19}/>} tone="sky" /><Stat label="Operational" value={data.overview.online} detail={`${health}% fleet availability`} icon={<Wifi size={19}/>} /><Stat label="Unreachable" value={data.overview.offline} detail="No response within five minutes" icon={<WifiOff size={19}/>} tone="rose" /><Stat label="Open alerts" value={data.overview.openAlerts} detail="Unresolved operational events" icon={<Bell size={19}/>} tone="amber" /></section>
    <section className="mt-4 grid gap-4 xl:grid-cols-[1.6fr_1fr]"><article className="panel p-5"><header className="flex items-center justify-between"><div><p className="label">Network latency</p><h2 className="mt-1 font-semibold text-white">Response time · last 30 minutes</h2></div><div className="flex items-center gap-2 text-xs text-emerald-300"><span className="size-2 rounded-full bg-emerald-400"/> Live</div></header><div className="mt-5"><Sparkline points={latency}/></div></article><article className="panel p-5"><p className="label">Fleet posture</p><div className="mt-5 flex items-center gap-6"><div className="relative grid size-28 shrink-0 place-items-center rounded-full" style={{background:`conic-gradient(#34d399 ${health}%, #25302e 0)`}}><div className="grid size-20 place-items-center rounded-full bg-[#0d1817]"><span className="text-2xl font-semibold text-white">{health}%</span></div></div><div className="w-full space-y-3 text-sm"><div className="flex justify-between text-slate-400"><span>Operational</span><strong className="text-emerald-300">{data.overview.online}</strong></div><div className="h-px bg-white/8"/><div className="flex justify-between text-slate-400"><span>Unreachable</span><strong className="text-rose-300">{data.overview.offline}</strong></div><div className="h-px bg-white/8"/><div className="flex justify-between text-slate-400"><span>Unclassified</span><strong className="text-slate-200">{Math.max(data.overview.monitored-data.overview.online-data.overview.offline,0)}</strong></div></div></div></article></section>
    <section className="mt-4 grid gap-4 xl:grid-cols-2"><MetricCard title="CPU utilization" icon={<Cpu size={17}/>} points={data.cpu} color="#38bdf8" suffix="%" /><MetricCard title="Memory utilization" icon={<MemoryStick size={17}/>} points={data.memory} color="#a78bfa" suffix="%" /></section><DeviceTable devices={data.devices.slice(0, 6)} /></>
}

// ────────────────────────── ALERTS ──────────────────────────
function Alerts({ events }: { events: DashboardData['events'] }) {
  return <section className="panel overflow-hidden"><header className="border-b border-white/7 px-5 py-5"><p className="label">Event stream</p><h2 className="mt-1 text-lg font-semibold text-white">Active alerts</h2></header><div className="divide-y divide-white/[.06]">{events.map((event,index)=><article key={`${event.time}-${index}`} className="flex gap-4 p-5"><div className={`mt-0.5 grid size-9 shrink-0 place-items-center rounded-lg ${event.severity==='CRITICAL'?'bg-rose-400/10 text-rose-300':'bg-amber-400/10 text-amber-300'}`}><AlertTriangle size={17}/></div><div className="min-w-0 flex-1"><div className="flex flex-wrap items-center gap-2"><strong className="text-sm text-slate-200">{event.type}</strong><span className="text-xs text-slate-500">{event.device}</span></div><p className="mt-1 text-sm text-slate-400">{event.message}</p><time className="mt-2 block text-xs text-slate-600">{formatTime(event.time)}</time></div></article>)}{!events.length&&<div className="grid place-items-center gap-3 p-16 text-sm text-slate-500"><CircleCheck size={28} className="text-emerald-400"/>No unresolved alerts</div>}</div></section>
}

function AuditView() {
  const [events, setEvents] = useState<AuditEvent[]>([])
  const [page, setPage] = useState(1)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  useEffect(() => {
    let active = true
    setLoading(true); setError('')
    dashboardApi.audit(page).then(result => { if (active) setEvents(result.events) })
      .catch(() => { if (active) setError('Audit activity could not be loaded.') })
      .finally(() => { if (active) setLoading(false) })
    return () => { active = false }
  }, [page])
  return <section className="panel overflow-hidden">
    <header className="flex flex-wrap items-center justify-between gap-3 border-b border-white/7 px-5 py-5">
      <div><p className="label">Administrative activity</p><h2 className="mt-1 text-lg font-semibold text-white">Audit events</h2>
        <p className="mt-1 text-xs text-slate-500">Activity is attributed to the authenticated user account.</p></div>
      <div className="flex items-center gap-2">
        <button disabled={page<=1||loading} onClick={()=>setPage(p=>Math.max(1,p-1))} className="rounded-lg border border-white/10 px-3 py-2 text-xs disabled:opacity-40">Previous</button>
        <span className="text-xs text-slate-500">Page {page}</span>
        <button disabled={events.length<50||loading} onClick={()=>setPage(p=>p+1)} className="rounded-lg border border-white/10 px-3 py-2 text-xs disabled:opacity-40">Next</button>
      </div>
    </header>
    {error&&<p role="alert" className="m-5 rounded-lg border border-rose-400/20 bg-rose-400/5 p-3 text-sm text-rose-300">{error}</p>}
    {loading?<p className="p-8 text-sm text-slate-500">Loading audit events…</p>:<div className="overflow-x-auto">
      <table className="w-full min-w-[760px] text-left text-sm"><thead className="bg-black/10 text-[10px] uppercase tracking-wider text-slate-500"><tr>
        <th className="px-5 py-3">Time</th><th className="px-5 py-3">Actor</th><th className="px-5 py-3">Action</th><th className="px-5 py-3">Request</th><th className="px-5 py-3">Result</th>
      </tr></thead><tbody>{events.map(event=><tr key={event.id} className="border-t border-white/[.055]">
        <td className="whitespace-nowrap px-5 py-3 text-xs text-slate-500">{formatTime(event.occurred_at)}</td>
        <td className="px-5 py-3 text-xs text-slate-300">{event.actor}</td>
        <td className="px-5 py-3 text-xs text-slate-300">{event.action}</td>
        <td className="px-5 py-3 font-mono text-[11px] text-slate-500">{event.method} {event.path}</td>
        <td className="px-5 py-3"><span className={event.outcome==='success'?'text-emerald-300':'text-rose-300'}>{event.outcome} · {event.status_code}</span></td>
      </tr>)}</tbody></table>
      {!events.length&&!error&&<div className="grid place-items-center gap-3 p-12 text-sm text-slate-500"><ClipboardList size={25}/>No audit events recorded yet</div>}
    </div>}
  </section>
}

<<<<<<< HEAD
function AccessControlView({ permissions, username }: { permissions:string[]; username:string }) {
  const canManageRoles = permissions.includes('roles.manage')
  const canManageUsers = permissions.includes('users.manage')
  const [roles, setRoles] = useState<AuthRole[]>([])
  const [users, setUsers] = useState<AuthUser[]>([])
  const [catalog, setCatalog] = useState<AuthPermission[]>([])
  const [roleID, setRoleID] = useState<number|null>(null)
  const [roleSlug, setRoleSlug] = useState('')
  const [roleDescription, setRoleDescription] = useState('')
  const [rolePermissions, setRolePermissions] = useState<string[]>([])
  const [newUsername, setNewUsername] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [newUserRole, setNewUserRole] = useState('')
  const [resetPasswords, setResetPasswords] = useState<Record<number,string>>({})
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')

  const refresh = useCallback(async () => {
    setLoading(true); setError('')
    try {
      const results = await Promise.all([
        canManageRoles ? Promise.all([dashboardApi.roles(), dashboardApi.permissions()]) : Promise.resolve(null),
        canManageUsers ? dashboardApi.users() : Promise.resolve(null),
      ])
      if (results[0]) {
        setRoles(results[0][0].roles)
        setCatalog(results[0][1].permissions)
      }
      if (results[1]) setUsers(results[1].users)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unable to load access-control data.')
    } finally { setLoading(false) }
  }, [canManageRoles, canManageUsers])

  useEffect(() => {
    const timer = window.setTimeout(() => { void refresh() }, 0)
    return () => window.clearTimeout(timer)
  }, [refresh])

  function clearRoleForm() {
    setRoleID(null); setRoleSlug(''); setRoleDescription(''); setRolePermissions([])
  }
  function editRole(role:AuthRole) {
    setRoleID(role.id); setRoleSlug(role.slug); setRoleDescription(role.description); setRolePermissions(role.permissions)
  }
  async function saveRole(event:FormEvent) {
    event.preventDefault(); setBusy(true); setError(''); setNotice('')
    const payload:RolePayload = { slug:roleSlug.trim(), description:roleDescription.trim(), permissions:rolePermissions }
    try {
      if (roleID===null) await dashboardApi.createRole(payload)
      else await dashboardApi.updateRole(roleID,payload)
      clearRoleForm(); await refresh(); setNotice('Role saved.')
    } catch (err) { setError(err instanceof Error ? err.message : 'Unable to save this role.') }
    finally { setBusy(false) }
  }
  async function deleteRole(role:AuthRole) {
    if (!window.confirm(`Delete the ${role.slug} role? Users assigned to it must be moved first.`)) return
    setBusy(true); setError(''); setNotice('')
    try { await dashboardApi.deleteRole(role.id); await refresh(); setNotice('Role deleted.') }
    catch (err) { setError(err instanceof Error ? err.message : 'Unable to delete this role.') }
    finally { setBusy(false) }
  }
  async function createUser(event:FormEvent) {
    event.preventDefault(); setBusy(true); setError(''); setNotice('')
    try {
      await dashboardApi.createUser({ username:newUsername.trim(), password:newPassword, roleId:Number(newUserRole) })
      setNewUsername(''); setNewPassword(''); setNewUserRole(''); await refresh(); setNotice('User created.')
    } catch (err) { setError(err instanceof Error ? err.message : 'Unable to create this user.') }
    finally { setBusy(false) }
  }
  async function updateUser(user:AuthUser, change:{roleId?:number;isActive?:boolean;password?:string}) {
    setBusy(true); setError(''); setNotice('')
    try {
      await dashboardApi.updateUser(user.id,change)
      if (change.password) setResetPasswords(current=>({...current,[user.id]:''}))
      await refresh(); setNotice(`Updated ${user.username}.`)
    } catch (err) { setError(err instanceof Error ? err.message : `Unable to update ${user.username}.`) }
    finally { setBusy(false) }
  }

  const field = 'rounded-lg border border-white/10 bg-[#080f0e] px-3 py-2 text-sm text-slate-200 outline-none focus:border-[#d6ff8a]/50'
  return <div className="space-y-4">
    {(error||notice)&&<div role={error?'alert':'status'} className={`rounded-lg border px-4 py-3 text-sm ${error?'border-rose-400/20 bg-rose-400/5 text-rose-300':'border-emerald-400/20 bg-emerald-400/5 text-emerald-300'}`}>{error||notice}</div>}
    {loading?<div className="panel flex items-center gap-3 p-8 text-sm text-slate-500"><RefreshCw size={15} className="animate-spin"/>Loading access controls…</div>:<>
      {canManageRoles&&<section className="panel p-5">
        <header className="mb-5"><p className="label">Authorization policy</p><h2 className="mt-1 text-lg font-semibold text-white">Roles and permissions</h2><p className="mt-1 text-xs text-slate-500">Assign only permissions from the application catalog. The built-in admin role cannot be changed or deleted.</p></header>
        <form onSubmit={saveRole} className="space-y-4 rounded-xl border border-white/8 bg-white/[.02] p-4">
          <div className="grid gap-3 sm:grid-cols-2">
            <label className="space-y-1 text-xs text-slate-400">Role key<input className={`${field} mt-1 block w-full`} required minLength={2} maxLength={32} pattern="[a-z][a-z0-9_-]+" value={roleSlug} onChange={event=>setRoleSlug(event.target.value)} placeholder="network_operator" disabled={roles.find(role=>role.id===roleID)?.isSystem}/></label>
            <label className="space-y-1 text-xs text-slate-400">Description<input className={`${field} mt-1 block w-full`} maxLength={255} value={roleDescription} onChange={event=>setRoleDescription(event.target.value)} placeholder="Can monitor and manage inventory"/></label>
          </div>
          <fieldset><legend className="mb-2 text-xs font-semibold text-slate-400">Permissions</legend><div className="grid gap-2 sm:grid-cols-2 xl:grid-cols-3">
            {catalog.map(permission=><label key={permission.code} className="flex items-start gap-2 rounded-lg border border-white/[.06] p-2 text-xs text-slate-400"><input type="checkbox" className="mt-0.5 accent-[#d6ff8a]" checked={rolePermissions.includes(permission.code)} onChange={event=>setRolePermissions(current=>event.target.checked?[...current,permission.code]:current.filter(code=>code!==permission.code))}/><span><strong className="block text-slate-300">{permission.code}</strong>{permission.description}</span></label>)}
          </div></fieldset>
          <div className="flex gap-2"><button disabled={busy} className="inline-flex items-center gap-2 rounded-lg bg-[#d6ff8a] px-3 py-2 text-xs font-bold text-[#10150b] disabled:opacity-50"><Save size={14}/>{roleID===null?'Create role':'Save role'}</button>{roleID!==null&&<button type="button" onClick={clearRoleForm} className="rounded-lg border border-white/10 px-3 py-2 text-xs text-slate-400">Cancel</button>}</div>
        </form>
        <div className="mt-4 divide-y divide-white/[.06]">
          {roles.map(role=><article key={role.id} className="flex flex-wrap items-center gap-3 py-3">
            <div className="min-w-0 flex-1"><strong className="text-sm text-slate-200">{role.slug}</strong>{role.isSystem&&<span className="ml-2 rounded bg-[#d6ff8a]/10 px-2 py-0.5 text-[10px] text-[#d6ff8a]">system</span>}<p className="mt-1 text-xs text-slate-500">{role.description||'No description'} · {role.permissions.length} permissions</p></div>
            {!role.isSystem&&<><button type="button" onClick={()=>editRole(role)} className="rounded-lg border border-white/10 px-3 py-2 text-xs text-slate-400 hover:text-white">Edit</button><button type="button" disabled={busy} onClick={()=>deleteRole(role)} className="rounded-lg border border-rose-400/20 px-3 py-2 text-xs text-rose-300 disabled:opacity-50">Delete</button></>}
          </article>)}
          {!roles.length&&<p className="py-4 text-sm text-slate-500">No roles returned.</p>}
        </div>
      </section>}
      {canManageUsers&&<section className="panel p-5">
        <header className="mb-5"><p className="label">Account lifecycle</p><h2 className="mt-1 text-lg font-semibold text-white">Users</h2><p className="mt-1 text-xs text-slate-500">Deactivating or changing a user’s role invalidates their current session.</p></header>
        {canManageRoles&&<form onSubmit={createUser} className="mb-5 grid gap-3 rounded-xl border border-white/8 bg-white/[.02] p-4 sm:grid-cols-2 xl:grid-cols-4">
          <input className={field} required minLength={3} maxLength={64} pattern="[a-z0-9][a-z0-9_.-]+" value={newUsername} onChange={event=>setNewUsername(event.target.value)} placeholder="Username"/>
          <input className={field} required type="password" autoComplete="new-password" minLength={12} maxLength={128} value={newPassword} onChange={event=>setNewPassword(event.target.value)} placeholder="Initial password"/>
          <select className={field} required value={newUserRole} onChange={event=>setNewUserRole(event.target.value)}><option value="" disabled>Select role</option>{roles.map(role=><option key={role.id} value={role.id}>{role.slug}</option>)}</select>
          <button disabled={busy||!roles.length} className="inline-flex items-center justify-center gap-2 rounded-lg bg-[#d6ff8a] px-3 py-2 text-xs font-bold text-[#10150b] disabled:opacity-50"><Plus size={14}/>Create user</button>
        </form>}
        {canManageUsers&&!canManageRoles&&<p className="mb-4 text-xs text-amber-300">Role selection requires the roles.manage permission.</p>}
        <div className="overflow-x-auto"><table className="w-full min-w-[760px] text-left text-sm"><thead className="text-[10px] uppercase tracking-wider text-slate-500"><tr><th className="px-3 py-2">Username</th><th className="px-3 py-2">Role</th><th className="px-3 py-2">State</th><th className="px-3 py-2">Reset password</th></tr></thead><tbody>
          {users.map(user=>{const isSelf=user.username===username;return <tr key={user.id} className="border-t border-white/[.06]">
            <td className="px-3 py-3 text-slate-200">{user.username}{isSelf&&<span className="ml-2 text-[10px] text-slate-500">you</span>}</td>
            <td className="px-3 py-3"><select className={field} value={user.roleId} disabled={busy||isSelf||!canManageRoles} onChange={event=>updateUser(user,{roleId:Number(event.target.value)})}>{roles.map(role=><option key={role.id} value={role.id}>{role.slug}</option>)}</select></td>
            <td className="px-3 py-3"><label className="flex items-center gap-2 text-xs text-slate-400"><input type="checkbox" checked={user.isActive} disabled={busy||isSelf} onChange={event=>updateUser(user,{isActive:event.target.checked})} className="accent-[#d6ff8a]"/>Active</label></td>
            <td className="px-3 py-3"><div className="flex gap-2"><input className={`${field} min-w-0 flex-1`} type="password" autoComplete="new-password" minLength={12} maxLength={128} disabled={busy} value={resetPasswords[user.id]??''} onChange={event=>setResetPasswords(current=>({...current,[user.id]:event.target.value}))} placeholder="New password"/><button type="button" disabled={busy||(resetPasswords[user.id]??'').length<12} onClick={()=>updateUser(user,{password:resetPasswords[user.id]})} className="rounded-lg border border-white/10 px-3 text-xs text-slate-300 disabled:opacity-40">Reset</button></div></td>
          </tr>})}
          {!users.length&&<tr><td colSpan={4} className="px-3 py-6 text-center text-sm text-slate-500">No user accounts found.</td></tr>}
        </tbody></table></div>
      </section>}
    </>}
  </div>
}

function ConfigurationView({ canCreateDraft }: { canCreateDraft:boolean }) {
=======
function OpManagerInventoryView() {
  const [page, setPage] = useState(1)
  const [result, setResult] = useState<OpManagerDevicePage|null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    try {
      setResult(await dashboardApi.opManagerDevices(page))
      setError('')
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'OpManager inventory could not be loaded.')
    } finally {
      setLoading(false)
    }
  }, [page])

  useEffect(() => { void load() }, [load])

  const totalPages = Math.max(1, Math.ceil((result?.total ?? 0) / (result?.page_size ?? 50)))
  return <section className="panel overflow-hidden">
    <header className="flex flex-wrap items-center justify-between gap-3 border-b border-white/7 px-5 py-4">
      <div><p className="label">Commercial NMS · read only</p><h2 className="mt-1 font-semibold text-white">OpManager device inventory</h2></div>
      <button onClick={() => void load()} disabled={loading} className="inline-flex items-center gap-2 rounded-lg border border-white/10 px-3 py-2 text-xs text-slate-400 hover:text-white disabled:opacity-50">
        <RefreshCw size={14} className={loading ? 'animate-spin' : ''}/> Refresh
      </button>
    </header>
    <div className="border-b border-white/[.055] bg-sky-400/[.035] px-5 py-3 text-xs leading-5 text-slate-400">
      Data is fetched live from OpManager. This view does not edit or copy devices into the prototype inventory.
    </div>
    {error && <div role="alert" className="m-5 rounded-lg border border-amber-400/20 bg-amber-400/[.045] p-3 text-sm text-amber-200">{error}</div>}
    {loading && !result ? <p className="p-8 text-sm text-slate-500">Loading OpManager devices…</p> : result && <>
      <div className="overflow-x-auto">
        <table className="w-full min-w-[760px] text-left text-sm">
          <thead className="bg-black/10 text-[11px] uppercase tracking-wider text-slate-500"><tr>
            <th className="px-5 py-3">Device</th><th className="px-5 py-3">Address</th><th className="px-5 py-3">Vendor / model</th>
            <th className="px-5 py-3">Category</th><th className="px-5 py-3">Interfaces</th><th className="px-5 py-3">Status</th>
          </tr></thead>
          <tbody>{result.devices.map(device => {
            const status = device.statusStr || 'Unknown'
            const tone = status.toLowerCase() === 'clear' ? 'text-emerald-300' : /critical|trouble|down/i.test(status) ? 'text-rose-300' : 'text-amber-200'
            return <tr key={device.id || String(device.moid) || device.deviceName} className="border-t border-white/[.055]">
              <td className="px-5 py-3"><div className="font-medium text-slate-200">{device.displayName || device.deviceName || '—'}</div><div className="mt-0.5 font-mono text-[10px] text-slate-600">{device.deviceName}</div></td>
              <td className="px-5 py-3 font-mono text-xs text-slate-400">{device.ipaddress || '—'}</td>
              <td className="px-5 py-3 text-slate-300">{[device.vendorName, device.type].filter(Boolean).join(' · ') || '—'}</td>
              <td className="px-5 py-3 text-slate-400">{device.category || '—'}</td>
              <td className="px-5 py-3 text-slate-400">{device.interfaceCount}</td>
              <td className="px-5 py-3"><span className={tone}>{status}{device.isSuppressed ? ' · suppressed' : ''}</span></td>
            </tr>
          })}</tbody>
        </table>
        {!result.devices.length && <div className="p-10 text-center text-sm text-slate-500">OpManager returned no devices on this page.</div>}
      </div>
      <footer className="flex items-center justify-between border-t border-white/8 px-4 py-3">
        <span className="text-xs text-slate-500">{result.total} devices · Page {result.page} of {totalPages}</span>
        <div className="flex gap-2">
          <button disabled={page <= 1 || loading} onClick={() => setPage(value => value - 1)} className="rounded-lg border border-white/8 px-3 py-1.5 text-xs text-slate-400 disabled:opacity-40">Previous</button>
          <button disabled={page >= totalPages || loading} onClick={() => setPage(value => value + 1)} className="rounded-lg border border-white/8 px-3 py-1.5 text-xs text-slate-400 disabled:opacity-40">Next</button>
        </div>
      </footer>
    </>}
  </section>
}

function ConfigurationView() {
>>>>>>> feat/commercial-nms-adoption
  const [devices,setDevices] = useState<ConfigurationDevice[]>([])
  const [plans,setPlans] = useState<ConfigurationPlan[]>([])
  const [deviceID,setDeviceID] = useState('')
  const [operation,setOperation] = useState<'create_vlan'|'configure_port'>('create_vlan')
  const [vlanID,setVlanID] = useState('10')
  const [vlanName,setVlanName] = useState('users')
  const [iface,setIface] = useState('eth-0-1')
  const [portMode,setPortMode] = useState<'access'|'trunk'>('access')
  const [allowed,setAllowed] = useState('10,20')
  const [preview,setPreview] = useState<string[]>([])
  const [busy,setBusy] = useState(false)
  const [loading,setLoading] = useState(true)
  const [error,setError] = useState('')
  const [notice,setNotice] = useState('')
  const selectedDevice=devices.find(device=>String(device.id)===deviceID)
  const profile=selectedDevice?.osDetection.profile??''

  const refresh = useCallback(async () => {
    setLoading(true)
    try {
      const [configuration,result] = await Promise.all([dashboardApi.configurationDevices(),dashboardApi.configurationPlans()])
      setDevices(configuration.devices)
      setPlans(result.plans)
      if (!configuration.devices.some(device=>String(device.id)===deviceID)) setDeviceID(configuration.devices.length?String(configuration.devices[0].id):'')
      setError('')
    } catch { setError('Configuration plans or device inventory could not be loaded.') }
    finally { setLoading(false) }
  },[deviceID])
  useEffect(()=>{void refresh()},[refresh])

  function makeRequest(): ConfigurationPlanRequest {
    const request: ConfigurationPlanRequest = {device_id:Number(deviceID),profile,operation,vlan_id:Number(vlanID)}
    if(operation==='create_vlan') request.vlan_name=vlanName.trim()
    else {
      request.interface=iface.trim(); request.port_mode=portMode
      if(portMode==='trunk') request.allowed_vlans=allowed.split(',').map(value=>Number(value.trim()))
    }
    return request
  }
  async function createPlan(event:FormEvent) {
    event.preventDefault();setBusy(true);setError('');setNotice('');setPreview([])
    if(!canCreateDraft) {
      setError('You do not have permission to create configuration drafts.')
      setBusy(false)
      return
    }
    if(!selectedDevice||selectedDevice.osDetection.status!=='supported'||!profile) {
      setError(selectedDevice?.osDetection.reason||'Select a device with a detected, supported OS version before preparing commands.')
      setBusy(false)
      return
    }
    try {
      const result=await dashboardApi.createConfigurationPlan(makeRequest())
      setPreview(result.commands);setNotice(`Draft ${result.id} saved for ${result.hostname}. No switch command was sent.`)
      const updated=await dashboardApi.configurationPlans();setPlans(updated.plans)
    } catch(err) {setError(err instanceof Error?err.message:'Unable to save the configuration draft.')}
    finally {setBusy(false)}
  }
  const input='mt-1.5 w-full rounded-lg border border-white/10 bg-[#080f0e] px-3 py-2.5 text-sm text-slate-100 outline-none focus:border-emerald-400/50'
  const label='block text-xs font-semibold text-slate-400'
  const profileName=(value:string)=>value==='ats3900-aos@3.3.1.1'?'ATS-3900-24P6X · AOS 3.3.1.1':value.startsWith('ats-cli@')?`ATS CLI · ${value.slice('ats-cli@'.length)}`:value==='ats-cli'?'ATS CLI':value==='routing-v3.3.1'?'Routing Switch CLI · V3.3.1':'No qualified profile'
  return <div className="space-y-4">
    <div className="flex items-start gap-3 rounded-xl border border-amber-400/20 bg-amber-400/[.045] p-4">
      <ShieldAlert size={18} className="mt-0.5 shrink-0 text-amber-300"/>
      <div><p className="text-sm font-semibold text-amber-200">OS-matched drafts only</p><p className="mt-1 text-xs leading-5 text-slate-400">NMS reads the switch system description and uses a matching profile for the reported OS version. Unsupported or stale identity data blocks draft creation. This view still does not connect to switches or apply commands.</p></div>
    </div>
    <section className="grid gap-4 xl:grid-cols-[minmax(0,1fr)_minmax(320px,.8fr)]">
      <form onSubmit={createPlan} className="panel space-y-5 p-5">
        <header><p className="label">Change builder</p><h2 className="mt-1 text-lg font-semibold text-white">Create a configuration draft</h2></header>
        <fieldset disabled={!canCreateDraft} className="grid gap-4 sm:grid-cols-2 disabled:opacity-60">
          <label className={label}>Target switch<select className={input} value={deviceID} onChange={e=>{setDeviceID(e.target.value);setPreview([]);setNotice('');setError('')}} required><option value="">Select a device</option>{devices.map(d=><option key={d.id} value={d.id}>{d.hostname} · {d.ipAddress}</option>)}</select></label>
          <div className="rounded-lg border border-white/8 bg-black/15 p-3"><p className={label}>Detected OS and command profile</p>{selectedDevice?.osDetection.status==='supported'?<><p className="mt-2 text-sm font-medium text-slate-200">{selectedDevice.osDetection.family} {selectedDevice.osDetection.version} · {profileName(profile)}</p><p className="mt-1 text-[11px] leading-4 text-emerald-300">{selectedDevice.osDetection.confidence} confidence · {selectedDevice.osDetection.reason}</p><p className="mt-1 text-[10px] text-slate-500">Last identified {formatTime(selectedDevice.osDetection.observedAt)}</p></>:<><p className="mt-2 text-sm text-amber-200">{selectedDevice?.osDetection.family||'Not identified'}{selectedDevice?.osDetection.version?` ${selectedDevice.osDetection.version}`:''}</p><p className="mt-1 text-[11px] leading-4 text-slate-400">{selectedDevice?.osDetection.reason||'Select a switch to inspect its OS identification status.'}</p>{selectedDevice?.osDetection.observedAt&&<p className="mt-1 text-[10px] text-slate-500">Last identified {formatTime(selectedDevice.osDetection.observedAt)}</p>}</>}</div>
          <label className={label}>Configuration task<select className={input} value={operation} onChange={e=>setOperation(e.target.value as typeof operation)}><option value="create_vlan">Create VLAN</option><option value="configure_port">Configure port VLAN membership</option></select></label>
          <label className={label}>VLAN ID<input className={input} type="number" min="2" max="4094" value={vlanID} onChange={e=>setVlanID(e.target.value)} required/></label>
          {operation==='create_vlan'&&<label className={label}>VLAN name<input className={input} value={vlanName} onChange={e=>setVlanName(e.target.value)} maxLength={32} placeholder="users"/></label>}
          {operation==='configure_port'&&<>
            <label className={label}>Interface name<input className={input} value={iface} onChange={e=>setIface(e.target.value)} maxLength={32} placeholder={profile.startsWith('ats-cli')?'g0/1':profile.startsWith('ats3900-')?'g0/0/1':'eth-0-1'} required/></label>
            <label className={label}>Port mode<select className={input} value={portMode} onChange={e=>setPortMode(e.target.value as typeof portMode)}><option value="access">Access</option><option value="trunk">Trunk</option></select></label>
            {portMode==='trunk'&&<label className={label}>Allowed VLAN IDs<input className={input} value={allowed} onChange={e=>setAllowed(e.target.value)} placeholder="10,20,30"/><span className="mt-1 block text-[10px] font-normal text-slate-600">Comma-separated values, 1–4094.</span></label>}
          </>}
        </fieldset>
        {canCreateDraft?<button disabled={busy||loading||!devices.length||selectedDevice?.osDetection.status!=='supported'} className="inline-flex items-center gap-2 rounded-lg bg-[#d6ff8a] px-4 py-2.5 text-sm font-bold text-[#10150b] disabled:opacity-50">{busy?<RefreshCw size={15} className="animate-spin"/>:<Save size={15}/>} Save draft and preview</button>:<p className="text-xs text-slate-500">You can review saved drafts. Configuration draft creation is not granted to your role.</p>}
        {!devices.length&&!loading&&<p className="text-xs text-slate-500">Enroll a switch in Fleet Inventory before creating a plan.</p>}
        {error&&<p role="alert" className="rounded-lg border border-rose-400/20 bg-rose-400/5 p-3 text-sm text-rose-300">{error}</p>}
        {notice&&<p role="status" className="rounded-lg border border-emerald-400/20 bg-emerald-400/5 p-3 text-sm text-emerald-200">{notice}</p>}
        {!!preview.length&&<div><p className="label">Generated command preview · {profileName(profile)}</p><pre className="mt-2 overflow-x-auto rounded-lg border border-white/8 bg-black/30 p-4 text-xs leading-6 text-emerald-200">{preview.join('\n')}</pre></div>}
      </form>
      <aside className="panel p-5"><p className="label">Included in this first slice</p><div className="mt-4 space-y-3 text-sm"><p className="text-slate-300">✓ VLAN creation</p><p className="text-slate-300">✓ Access port VLAN assignment</p><p className="text-slate-300">✓ Trunk mode and allowed VLANs</p><p className="text-slate-500">Device execution, configuration backup and rollback are not enabled.</p></div><div className="mt-5 border-t border-white/8 pt-4"><p className="label">Detection sources</p><p className="mt-2 text-xs leading-5 text-slate-500">NMS uses SNMP sysDescr and the inventory model. Routing Switch V3.3.1, ATS CLI, and ATS-3900-24P6X AOS 3.3.1.1 are recognized. Other Type 3 models and versions remain blocked until qualified.</p></div></aside>
    </section>
    <section className="panel overflow-hidden"><header className="flex items-center justify-between border-b border-white/7 px-5 py-4"><div><p className="label">Saved change plans</p><h2 className="mt-1 font-semibold text-white">Draft queue</h2></div><button onClick={()=>void refresh()} className="rounded-lg border border-white/10 px-3 py-2 text-xs text-slate-400 hover:text-white">Refresh</button></header>
      {loading?<p className="p-6 text-sm text-slate-500">Loading plans…</p>:plans.length?<div className="divide-y divide-white/[.06]">{plans.map(plan=><article key={plan.id} className="grid gap-3 p-4 sm:grid-cols-[1fr_auto]"><div><div className="flex flex-wrap items-center gap-2"><strong className="text-sm text-slate-200">{plan.hostname}</strong><span className="rounded-full border border-amber-400/20 bg-amber-400/5 px-2 py-0.5 text-[10px] text-amber-200">DRAFT · NOT APPLIED</span></div><p className="mt-1 text-xs text-slate-500">{plan.operation==='create_vlan'?'Create VLAN':'Configure port'} · {profileName(plan.profile)} · {formatTime(plan.created_at)}</p><pre className="mt-3 overflow-x-auto rounded-lg bg-black/25 p-3 text-[11px] leading-5 text-slate-300">{plan.commands.join('\n')}</pre></div><div className="text-xs text-slate-600">Plan #{plan.id}<br/>by {plan.created_by}</div></article>)}</div>:<p className="p-8 text-center text-sm text-slate-500">No configuration drafts have been saved.</p>}
    </section>
  </div>
}

// ────────────────────────── DEVICE DETAIL PANEL ──────────────────────────
function StatusBadge({ status }: { status: string }) {
  const map: Record<string, string> = {
    online: 'bg-emerald-400/10 text-emerald-300 border-emerald-400/20',
    offline: 'bg-rose-400/10 text-rose-300 border-rose-400/20',
    unknown: 'bg-slate-400/10 text-slate-400 border-slate-400/20',
  }
  return <span className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-medium ${map[status] ?? map.unknown}`}><span className="size-1.5 rounded-full bg-current"/>{status}</span>
}

function AlarmRow({ alarm, onResolve, canResolve }: { alarm: DeviceAlarm; onResolve: (id: number) => void; canResolve:boolean }) {
  const sevColor = alarm.severity === 'CRITICAL' ? 'text-rose-300' : alarm.severity === 'WARNING' ? 'text-amber-300' : 'text-slate-400'
  return <div className="flex items-start gap-3 border-b border-white/[.055] py-3 last:border-0">
    <AlertTriangle size={15} className={`mt-0.5 shrink-0 ${sevColor}`} />
    <div className="min-w-0 flex-1">
      <div className="flex flex-wrap items-center gap-2">
        <span className={`text-xs font-semibold ${sevColor}`}>{alarm.severity}</span>
        <span className="text-xs text-slate-500">{alarm.eventType}</span>
        {alarm.resolved && <span className="rounded bg-emerald-400/10 px-1.5 py-0.5 text-[10px] text-emerald-300">resolved</span>}
      </div>
      <p className="mt-1 text-xs text-slate-400">{alarm.message}</p>
      <time className="mt-1 block text-[10px] text-slate-600">{formatTime(alarm.time)}</time>
    </div>
    {!alarm.resolved && canResolve && (
      <button onClick={() => onResolve(alarm.id)} title="Resolve alarm"
        className="mt-0.5 grid size-7 shrink-0 place-items-center rounded-lg border border-emerald-400/20 bg-emerald-400/10 text-emerald-300 hover:bg-emerald-400/20 transition">
        <CheckCircle size={13}/>
      </button>
    )}
  </div>
}

function InterfaceRow({ iface }: { iface: DeviceInterface }) {
  const operColor = iface.operStatus === 1 ? 'text-emerald-400' : 'text-rose-400'
  const speedStr = iface.speedBps ? (iface.speedBps >= 1e9 ? `${(iface.speedBps/1e9).toFixed(0)}G` : `${(iface.speedBps/1e6).toFixed(0)}M`) : '—'
  const traffic = (rate: number|null, utilization: number|null) => {
    const width = utilization == null ? 0 : Math.min(100, Math.max(0, utilization))
    return <div className="min-w-28">
      <div className="text-slate-300">{formatRate(rate)}{utilization != null && <span className="ml-1 text-slate-500">{utilization.toFixed(1)}%</span>}</div>
      <div className="mt-1 h-1 overflow-hidden rounded bg-white/8"><div className="h-full rounded bg-emerald-400" style={{width:`${width}%`}}/></div>
    </div>
  }
  return <tr className="border-t border-white/[.05] text-xs">
    <td className="py-2 pr-3 font-mono text-slate-300">{iface.ifDescr}</td>
    <td><span className={operColor}>{iface.operStatus === 1 ? 'UP' : iface.operStatus === 2 ? 'DOWN' : '?'}</span></td>
    <td className="text-slate-500">{speedStr}</td>
    <td>{traffic(iface.rxBps, iface.rxUtilizationPct)}</td>
    <td>{traffic(iface.txBps, iface.txUtilizationPct)}</td>
    <td className="text-rose-400/80">{(iface.rxErrors ?? 0) + (iface.txErrors ?? 0) > 0 ? (iface.rxErrors ?? 0) + (iface.txErrors ?? 0) : '—'}</td>
  </tr>
}

function formatRate(value: number|null) {
  if (value == null || !Number.isFinite(value) || value < 0) return '—'
  if (value >= 1e9) return `${(value/1e9).toFixed(2)} Gbps`
  if (value >= 1e6) return `${(value/1e6).toFixed(2)} Mbps`
  if (value >= 1e3) return `${(value/1e3).toFixed(1)} Kbps`
  return `${value.toFixed(0)} bps`
}

function DeviceDetailPanel({ deviceId, onClose, canResolveAlarms }: { deviceId: number; onClose: () => void; canResolveAlarms:boolean }) {
  const [detail, setDetail] = useState<DeviceDetail | null>(null)
  const [loading, setLoading] = useState(true)
  const [tab, setTab] = useState<'overview'|'interfaces'|'alarms'>('overview')

  const load = useCallback(async () => {
    setLoading(true)
    try { setDetail(await dashboardApi.deviceDetail(deviceId)) } finally { setLoading(false) }
  }, [deviceId])

  useEffect(() => { load() }, [load])

  async function resolveAlarm(id: number) {
    await dashboardApi.resolveAlarm(id)
    load()
  }

  return (
    <div className="fixed inset-0 z-50 flex items-start justify-end bg-black/50 backdrop-blur-sm" onClick={onClose}>
      <aside className="h-full w-full max-w-2xl overflow-y-auto bg-[#0c1716] shadow-2xl"
        onClick={e => e.stopPropagation()}>
        <header className="sticky top-0 z-10 flex items-center justify-between border-b border-white/8 bg-[#0c1716]/95 px-6 py-4 backdrop-blur">
          <div>
            <p className="text-xs font-semibold uppercase tracking-widest text-emerald-400">Device detail</p>
            <h2 className="text-lg font-semibold text-white">{detail?.hostname ?? '…'}</h2>
          </div>
          <button onClick={onClose} className="grid size-9 place-items-center rounded-lg border border-white/10 text-slate-500 hover:text-white"><X size={18}/></button>
        </header>

        {loading && <div className="grid h-64 place-items-center"><RefreshCw className="animate-spin text-emerald-400" size={24}/></div>}

        {!loading && detail && <>
          {/* Identity row */}
          <div className="grid grid-cols-2 gap-3 border-b border-white/8 p-6 sm:grid-cols-4">
            {[
              { label: 'IP address', value: detail.ipAddress },
              { label: 'Type', value: detail.deviceType },
              { label: 'Location', value: detail.location },
              { label: 'SNMP', value: detail.snmpVersion },
            ].map(item => (
              <div key={item.label}>
                <p className="text-[10px] uppercase tracking-widest text-slate-600">{item.label}</p>
                <p className="mt-1 text-sm text-slate-200">{item.value}</p>
              </div>
            ))}
          </div>

          {/* Status bar */}
          <div className="flex flex-wrap items-center gap-4 border-b border-white/8 px-6 py-4">
            <StatusBadge status={detail.status} />
            {detail.rttMs != null && <span className="text-sm text-slate-400">RTT <strong className="text-white">{detail.rttMs.toFixed(1)} ms</strong></span>}
            {detail.packetLoss != null && detail.packetLoss > 0 && <span className="text-sm text-rose-300">Loss <strong>{detail.packetLoss.toFixed(1)}%</strong></span>}
            {detail.cpuUtilization != null && <span className="flex items-center gap-1 text-sm text-slate-400"><Cpu size={13}/><strong className="text-white">{detail.cpuUtilization.toFixed(1)}%</strong> CPU</span>}
            {detail.memoryUtilization != null && <span className="flex items-center gap-1 text-sm text-slate-400"><MemoryStick size={13}/><strong className="text-white">{detail.memoryUtilization.toFixed(1)}%</strong> Mem</span>}
            {detail.openAlarmCount > 0 && <span className="flex items-center gap-1 text-sm text-amber-300"><AlertTriangle size={13}/>{detail.openAlarmCount} open alarm{detail.openAlarmCount !== 1 && 's'}</span>}
          </div>

          {/* Tabs */}
          <div className="flex border-b border-white/8">
            {(['overview','interfaces','alarms'] as const).map(t => (
              <button key={t} onClick={() => setTab(t)}
                className={`px-5 py-3 text-xs font-semibold uppercase tracking-wider transition ${tab === t ? 'border-b-2 border-emerald-400 text-emerald-300' : 'text-slate-500 hover:text-slate-300'}`}>
                {t}{t === 'alarms' && detail.alarms.length > 0 ? ` (${detail.alarms.length})` : ''}
              </button>
            ))}
          </div>

          {/* Tab body */}
          <div className="p-6">
            {tab === 'overview' && (
              <div className="space-y-4">
                <div className="grid grid-cols-2 gap-3">
                  <div className="rounded-xl border border-white/8 bg-white/[.02] p-4">
                    <p className="text-[10px] uppercase tracking-widest text-slate-600">Last poll</p>
                    <p className="mt-1 text-sm text-slate-200">{detail.lastPoll ? formatTime(detail.lastPoll) : '—'}</p>
                  </div>
                  <div className="rounded-xl border border-white/8 bg-white/[.02] p-4">
                    <p className="text-[10px] uppercase tracking-widest text-slate-600">Discovered</p>
                    <p className="mt-1 text-sm text-slate-200">{formatTime(detail.createdAt)}</p>
                  </div>
                </div>
                <div className="rounded-xl border border-white/8 bg-white/[.02] p-4">
                  <p className="mb-3 text-[10px] uppercase tracking-widest text-slate-600">Interface summary</p>
                  <div className="flex gap-6 text-sm">
                    <div><p className="text-slate-500">Up</p><p className="text-2xl font-semibold text-emerald-300">{detail.interfaces.filter(i=>i.operStatus===1).length}</p></div>
                    <div><p className="text-slate-500">Down</p><p className="text-2xl font-semibold text-rose-300">{detail.interfaces.filter(i=>i.operStatus===2).length}</p></div>
                    <div><p className="text-slate-500">Total</p><p className="text-2xl font-semibold text-white">{detail.interfaces.length}</p></div>
                  </div>
                </div>
              </div>
            )}

            {tab === 'interfaces' && (
              <div className="overflow-x-auto">
                <table className="w-full min-w-[500px] text-left">
                  <thead className="text-[10px] uppercase tracking-wider text-slate-600">
                    <tr><th className="pb-2 pr-3">Interface</th><th className="pb-2">State</th><th className="pb-2">Capacity</th><th className="pb-2">Receive rate / use</th><th className="pb-2">Transmit rate / use</th><th className="pb-2">Errors</th></tr>
                  </thead>
                  <tbody>{detail.interfaces.map(iface => <InterfaceRow key={iface.id} iface={iface}/>)}</tbody>
                </table>
                {!detail.interfaces.length && <p className="py-8 text-center text-sm text-slate-500">No interface data available.</p>}
              </div>
            )}

            {tab === 'alarms' && (
              <div>
                {detail.alarms.map(alarm => <AlarmRow key={alarm.id} alarm={alarm} onResolve={resolveAlarm} canResolve={canResolveAlarms}/>)}
                {!detail.alarms.length && <div className="grid place-items-center gap-3 py-12 text-sm text-slate-500"><CircleCheck size={24} className="text-emerald-400"/>No alarm history for this device.</div>}
              </div>
            )}
          </div>
        </>}
      </aside>
    </div>
  )
}

// ────────────────────────── INVENTORY VIEW ──────────────────────────
type DeviceDraft = {
  hostname: string; ipAddress: string; deviceType: string; location: string
  snmpVersion: string; snmpCommunity: string; isMonitored: boolean
}

function DeviceEditor({ device, models, onClose, onSave }: {
  device: InventoryDevice|null; models: DeviceModel[]; onClose: () => void
  onSave: (payload: DevicePayload) => Promise<void>
}) {
  const [draft, setDraft] = useState<DeviceDraft>({
    hostname: device?.hostname ?? '', ipAddress: device?.ipAddress ?? '',
    deviceType: device?.deviceType ?? models[0]?.modelName ?? '', location: device?.location ?? '',
    snmpVersion: device?.snmpVersion ?? 'v2c', snmpCommunity: '', isMonitored: device?.isMonitored ?? true,
  })
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const update = <K extends keyof DeviceDraft>(key: K, value: DeviceDraft[K]) => setDraft(current => ({ ...current, [key]: value }))
  async function submit(event: FormEvent) {
    event.preventDefault(); setBusy(true); setError('')
    try {
      await onSave({ hostname:draft.hostname.trim(), ip_address:draft.ipAddress.trim(), device_type:draft.deviceType,
        location:draft.location.trim(), snmp_community:draft.snmpCommunity, snmp_version:draft.snmpVersion,
        is_monitored:draft.isMonitored })
    } catch (err) { setError(err instanceof Error ? err.message : 'Unable to save this device.') }
    finally { setBusy(false) }
  }
  const field = 'mt-1.5 w-full rounded-lg border border-white/10 bg-[#080f0e] px-3 py-2.5 text-sm text-slate-100 outline-none transition placeholder:text-slate-600 focus:border-[#d6ff8a]/60 focus:ring-2 focus:ring-[#d6ff8a]/10'
  const label = 'block text-xs font-semibold text-slate-400'
  return <div className="fixed inset-0 z-[60] grid place-items-center overflow-y-auto bg-black/70 p-4 backdrop-blur-sm" onMouseDown={event=>{if(event.target===event.currentTarget)onClose()}}>
    <section role="dialog" aria-modal="true" aria-labelledby="device-form-title" className="my-auto w-full max-w-2xl overflow-hidden rounded-2xl border border-white/10 bg-[#0c1210] shadow-2xl shadow-black/60">
      <header className="flex items-center justify-between border-b border-white/8 px-6 py-5"><div className="flex items-center gap-3"><img src="/ccl-logo-dark.png" alt="" className="size-10 rounded-full object-cover"/><div><p className="text-[10px] font-bold uppercase tracking-[.2em] text-[#d6ff8a]">Code Crafted Labs · NMS</p><h2 id="device-form-title" className="mt-1 text-lg font-semibold text-white">{device ? 'Edit device' : 'Add a device'}</h2></div></div><button type="button" onClick={onClose} aria-label="Close" className="grid size-9 place-items-center rounded-lg border border-white/10 text-slate-500 hover:text-white"><X size={17}/></button></header>
      <form onSubmit={submit} className="space-y-6 p-6">
        <div><p className="label">Device identity</p><div className="mt-3 grid gap-4 sm:grid-cols-2">
          <label className={label}>Hostname <span className="text-[#d6ff8a]">*</span><input className={field} value={draft.hostname} onChange={e=>update('hostname',e.target.value)} required maxLength={255} placeholder="edge-router-01" autoFocus /></label>
          <label className={label}>Management IP <span className="text-[#d6ff8a]">*</span><input className={field} type="text" inputMode="decimal" value={draft.ipAddress} onChange={e=>update('ipAddress',e.target.value)} required placeholder="192.168.10.10" pattern="[0-9a-fA-F:.]+(/[0-9]{1,3})?" title="Enter an IPv4 or IPv6 address, optionally with a CIDR prefix" /></label>
          <label className={label}>Hardware model <span className="text-[#d6ff8a]">*</span><select className={field} value={draft.deviceType} onChange={e=>update('deviceType',e.target.value)} required><option value="" disabled>Select supported model</option>{device&&!models.some(model=>model.modelName===device.deviceType)&&<option value={device.deviceType}>{device.deviceType} · current</option>}{models.map(model=><option key={model.modelName} value={model.modelName}>{model.modelName}</option>)}</select>{!models.length&&<span className="mt-1 block text-[11px] text-amber-300">Hardware catalog unavailable</span>}</label>
          <label className={label}>Site / location<input className={field} value={draft.location} onChange={e=>update('location',e.target.value)} maxLength={255} placeholder="Data center · Rack 04" /></label>
        </div></div>
        <div className="border-t border-white/8 pt-5"><p className="label">Monitoring and access</p><div className="mt-3 grid gap-4 sm:grid-cols-2">
          <label className={label}>SNMP version<select className={field} value={draft.snmpVersion} onChange={e=>update('snmpVersion',e.target.value)}><option value="v2c">SNMPv2c · migration / lab</option>{device?.snmpVersion==='v3'&&<option value="v3">SNMPv3 · current</option>}</select>{!device&&<span className="mt-1 block text-[11px] text-slate-600">SNMPv3 onboarding is available when credential profiles are added.</span>}</label>
          {(draft.snmpVersion==='v2c'||draft.snmpVersion==='v1')&&<label className={label}>SNMP community{device&&<span className="ml-1 font-normal text-slate-600">(leave blank to keep current)</span>}<input className={field} type="password" autoComplete="new-password" value={draft.snmpCommunity} onChange={e=>update('snmpCommunity',e.target.value)} placeholder={device?'Stored value is hidden':'Enter the device read-only community'} required={!device} /></label>}
        </div>
        <label className="mt-4 flex cursor-pointer items-start gap-3 rounded-xl border border-white/8 bg-white/[.02] p-4"><input type="checkbox" checked={draft.isMonitored} onChange={e=>update('isMonitored',e.target.checked)} className="mt-0.5 accent-[#d6ff8a]"/><span><strong className="block text-sm font-medium text-slate-200">Monitor this device</strong><span className="mt-1 block text-xs text-slate-500">Include this device in reachability monitoring and fleet health.</span></span></label>
        </div>
        {error&&<p role="alert" className="rounded-lg border border-rose-400/20 bg-rose-400/8 px-3 py-2 text-sm text-rose-300">{error}</p>}
        <footer className="flex flex-col-reverse gap-2 border-t border-white/8 pt-4 sm:flex-row sm:justify-end"><button type="button" onClick={onClose} className="rounded-lg border border-white/10 px-4 py-2.5 text-sm text-slate-400 hover:text-white">Cancel</button><button disabled={busy||!models.length} className="inline-flex items-center justify-center gap-2 rounded-lg bg-[#d6ff8a] px-4 py-2.5 text-sm font-bold text-[#10150b] transition hover:bg-[#e2ffad] disabled:opacity-50">{busy?<RefreshCw size={15} className="animate-spin"/>:<CheckCircle size={15}/>} {device?'Save changes':'Add device'}</button></footer>
      </form>
    </section>
  </div>
}

function InventoryView({ permissions }: { permissions:string[] }) {
  const [devices, setDevices] = useState<InventoryDevice[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [totalPages, setTotalPages] = useState(1)
  const [loading, setLoading] = useState(false)
  const [search, setSearch] = useState('')
  const [statusFilter, setStatusFilter] = useState('')
  const [typeFilter, setTypeFilter] = useState('')
  const [selectedId, setSelectedId] = useState<number|null>(null)
  const [models, setModels] = useState<DeviceModel[]>([])
  const [editorDevice, setEditorDevice] = useState<InventoryDevice|null|undefined>(undefined)
  const [deleteTarget, setDeleteTarget] = useState<InventoryDevice|null>(null)
  const [actionError, setActionError] = useState('')
  const [saving, setSaving] = useState(false)
  const [reloadKey, setReloadKey] = useState(0)
  const canCreate = permissions.includes('devices.create')
  const canUpdate = permissions.includes('devices.update')
  const canDelete = permissions.includes('devices.delete')
  const canResolveAlarms = permissions.includes('alarms.resolve')
  const canManageDevices = canCreate || canUpdate || canDelete

  useEffect(() => {
    if (canCreate || canUpdate) dashboardApi.deviceModels().then(setModels).catch(() => setModels([]))
  }, [canCreate, canUpdate])

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const params: Record<string, string|number> = { page, page_size: 50 }
      if (search) params.q = search
      if (statusFilter) params.status = statusFilter
      if (typeFilter) params.type = typeFilter
      const res = await dashboardApi.inventory(params)
      setDevices(res.devices ?? [])
      setTotal(res.total ?? 0)
      setTotalPages(res.totalPages ?? 1)
    } finally {
      setLoading(false)
    }
  }, [page, search, statusFilter, typeFilter, reloadKey])

  async function saveDevice(payload:DevicePayload) {
    if (editorDevice) await dashboardApi.updateDevice(editorDevice.id,payload)
    else await dashboardApi.createDevice(payload)
    setEditorDevice(undefined); setActionError(''); setReloadKey(key=>key+1)
  }

  async function deleteDevice() {
    if (!deleteTarget) return
    setSaving(true); setActionError('')
    try { await dashboardApi.deleteDevice(deleteTarget.id); setDeleteTarget(null); setSelectedId(null); setReloadKey(key=>key+1) }
    catch (err) { setActionError(err instanceof Error ? err.message : 'Unable to delete this device.') }
    finally { setSaving(false) }
  }

  useEffect(() => { load() }, [load])

  const statusColors: Record<string, string> = {
    online:  'text-emerald-300 border-emerald-400/30 bg-emerald-400/10',
    offline: 'text-rose-300 border-rose-400/30 bg-rose-400/10',
    unknown: 'text-slate-400 border-slate-600/30 bg-slate-400/10',
  }

  return (
    <div className="space-y-4">
      {/* Filters bar */}
      <div className="panel flex flex-wrap items-center gap-3 p-4">
        <div className="relative flex-1 min-w-48">
          <Search className="absolute left-3 top-1/2 -translate-y-1/2 text-slate-600" size={14}/>
          <input value={search} onChange={e=>{setSearch(e.target.value);setPage(1)}}
            placeholder="Search hostname or IP…"
            className="w-full rounded-lg border border-white/8 bg-black/20 py-2 pl-9 pr-3 text-sm outline-none focus:border-emerald-400/40"/>
        </div>
        <div className="flex items-center gap-2">
          <Filter size={14} className="text-slate-500"/>
          <select value={statusFilter} onChange={e=>{setStatusFilter(e.target.value);setPage(1)}}
            className="rounded-lg border border-white/8 bg-[#0c1716] px-3 py-2 text-sm text-slate-300 outline-none focus:border-emerald-400/40">
            <option value="">All statuses</option>
            <option value="online">Online</option>
            <option value="offline">Offline</option>
            <option value="unknown">Unknown</option>
          </select>
          <input value={typeFilter} onChange={e=>{setTypeFilter(e.target.value);setPage(1)}}
            placeholder="Filter by type…"
            className="rounded-lg border border-white/8 bg-black/20 px-3 py-2 text-sm text-slate-300 outline-none focus:border-emerald-400/40 w-36"/>
        </div>
        <div className="ml-auto flex items-center gap-2 text-xs text-slate-500">
          {loading ? <RefreshCw size={13} className="animate-spin"/> : null}
          <span>{total} device{total !== 1 ? 's' : ''}</span>
        </div>
        {canCreate&&<button onClick={()=>{setActionError('');setSelectedId(null);setEditorDevice(null)}} className="inline-flex items-center gap-2 rounded-lg bg-[#d6ff8a] px-3.5 py-2 text-xs font-bold text-[#10150b] transition hover:bg-[#e2ffad]"><Plus size={15}/> Add device</button>}
      </div>
      {actionError&&!deleteTarget&&<div role="alert" className="flex items-center gap-2 rounded-lg border border-rose-400/20 bg-rose-400/8 px-4 py-3 text-sm text-rose-300"><AlertTriangle size={15}/>{actionError}</div>}

      {/* Table */}
      <div className="panel overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full min-w-[1020px] text-left text-sm">
            <thead className="bg-black/10 text-[11px] uppercase tracking-wider text-slate-500">
              <tr>
                <th className="px-4 py-3">Hostname</th>
                <th className="px-4 py-3">Address</th>
                <th className="px-4 py-3">Type</th>
                <th className="px-4 py-3">Location</th>
                <th className="px-4 py-3">Status</th>
                <th className="px-4 py-3">RTT</th>
                <th className="px-4 py-3">Interfaces</th>
                <th className="px-4 py-3">Alarms</th>
                <th className="px-4 py-3">Last poll</th>
                {canManageDevices&&<th className="px-4 py-3 text-right">Manage</th>}
              </tr>
            </thead>
            <tbody>
              {devices.map(device => (
                <tr key={device.id}
                  onClick={() => setSelectedId(device.id)}
                  className="cursor-pointer border-t border-white/[.05] transition hover:bg-white/[.025]">
                  <td className="px-4 py-3 font-medium text-slate-200">{device.hostname}</td>
                  <td className="px-4 py-3 font-mono text-xs text-slate-400">{device.ipAddress}</td>
                  <td className="px-4 py-3 text-slate-400">{device.deviceType}</td>
                  <td className="px-4 py-3 text-slate-400">{device.location}</td>
                  <td className="px-4 py-3">
                    <span className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs font-medium ${statusColors[device.status] ?? statusColors.unknown}`}>
                      <span className="size-1.5 rounded-full bg-current"/>
                      {device.status}
                    </span>
                  </td>
                  <td className="px-4 py-3 text-slate-400">{device.rttMs != null ? `${device.rttMs.toFixed(1)} ms` : '—'}</td>
                  <td className="px-4 py-3 text-xs">
                    <span className="text-emerald-400">{device.upInterfaces}↑</span>
                    {device.downInterfaces > 0 && <span className="ml-1 text-rose-400">{device.downInterfaces}↓</span>}
                  </td>
                  <td className="px-4 py-3">
                    {device.openAlarms > 0
                      ? <span className="inline-flex items-center gap-1 rounded bg-amber-400/10 px-2 py-0.5 text-xs text-amber-300"><AlertTriangle size={11}/>{device.openAlarms}</span>
                      : <span className="text-xs text-slate-600">—</span>}
                  </td>
                  <td className="px-4 py-3 text-xs text-slate-600">{device.lastPoll ? formatTime(device.lastPoll) : '—'}</td>
                  {canManageDevices&&<td className="px-4 py-3"><div className="flex justify-end gap-1">
                    {canUpdate&&<button aria-label={`Edit ${device.hostname}`} title="Edit device" onClick={event=>{event.stopPropagation();setActionError('');setSelectedId(null);setEditorDevice(device)}} className="grid size-8 place-items-center rounded-lg border border-white/8 text-slate-500 hover:border-[#d6ff8a]/30 hover:text-[#d6ff8a]"><Pencil size={14}/></button>}
                    {canDelete&&<button aria-label={`Delete ${device.hostname}`} title="Delete device" onClick={event=>{event.stopPropagation();setActionError('');setDeleteTarget(device)}} className="grid size-8 place-items-center rounded-lg border border-white/8 text-slate-500 hover:border-rose-400/30 hover:text-rose-300"><Trash2 size={14}/></button>}
                  </div></td>}
                </tr>
              ))}
            </tbody>
          </table>
          {!loading && !devices.length && <div className="p-12 text-center text-sm text-slate-500">No devices match the current filters.</div>}
        </div>

        {/* Pagination */}
        {totalPages > 1 && (
          <div className="flex items-center justify-between border-t border-white/8 px-4 py-3">
            <button disabled={page <= 1} onClick={() => setPage(p => p-1)}
              className="flex items-center gap-1 rounded-lg border border-white/8 px-3 py-1.5 text-xs text-slate-400 disabled:opacity-40 hover:border-emerald-400/30 hover:text-emerald-300 transition">
              <ChevronLeft size={14}/> Previous
            </button>
            <span className="text-xs text-slate-500">Page {page} of {totalPages}</span>
            <button disabled={page >= totalPages} onClick={() => setPage(p => p+1)}
              className="flex items-center gap-1 rounded-lg border border-white/8 px-3 py-1.5 text-xs text-slate-400 disabled:opacity-40 hover:border-emerald-400/30 hover:text-emerald-300 transition">
              Next <ChevronRight size={14}/>
            </button>
          </div>
        )}
      </div>

      {selectedId != null && (
        <DeviceDetailPanel deviceId={selectedId} onClose={() => setSelectedId(null)} canResolveAlarms={canResolveAlarms}/>
      )}
      {editorDevice !== undefined&&((editorDevice===null&&canCreate)||(editorDevice!==null&&canUpdate))&&<DeviceEditor device={editorDevice} models={models} onClose={()=>setEditorDevice(undefined)} onSave={saveDevice}/>}
      {deleteTarget&&<div className="fixed inset-0 z-[60] grid place-items-center bg-black/70 p-4 backdrop-blur-sm"><section role="alertdialog" aria-modal="true" className="w-full max-w-md rounded-2xl border border-white/10 bg-[#0c1210] p-6 shadow-2xl"><div className="flex items-start gap-3"><div className="grid size-10 shrink-0 place-items-center rounded-xl bg-rose-400/10 text-rose-300"><Trash2 size={18}/></div><div><h2 className="font-semibold text-white">Delete {deleteTarget.hostname}?</h2><p className="mt-2 text-sm leading-6 text-slate-400">This removes the device from inventory and deletes its stored topology links. This action cannot be undone.</p></div></div>{actionError&&<p role="alert" className="mt-4 text-sm text-rose-300">{actionError}</p>}<div className="mt-6 flex justify-end gap-2"><button onClick={()=>setDeleteTarget(null)} className="rounded-lg border border-white/10 px-4 py-2 text-sm text-slate-400 hover:text-white">Cancel</button><button disabled={saving} onClick={deleteDevice} className="inline-flex items-center gap-2 rounded-lg bg-rose-400 px-4 py-2 text-sm font-bold text-[#1b090c] hover:bg-rose-300 disabled:opacity-50">{saving&&<RefreshCw size={14} className="animate-spin"/>}Delete device</button></div></section></div>}
    </div>
  )
}

// ────────────────────────── HELPERS ──────────────────────────
function formatTime(value:string) { return value ? new Intl.DateTimeFormat(undefined,{dateStyle:'medium',timeStyle:'short'}).format(new Date(value)) : '—' }

// ────────────────────────── APP ROOT ──────────────────────────
export default function App() {
  const [authenticated, setAuthenticated] = useState<boolean|null>(null)
  const [session, setSession] = useState<AuthSession|null>(null)
  const [data, setData] = useState(emptyDashboard)
  const [view, setView] = useState<View>('overview')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [monitoringMode, setMonitoringMode] = useState<MonitoringMode|null>(null)
  const [modeState, setModeState] = useState<MonitoringModeState|null>(null)
  const [changingMode, setChangingMode] = useState(false)

  const load = useCallback(async () => {
    if (!session?.permissions.includes('dashboard.read')) return
    setLoading(true)
    try { setData(await dashboardApi.dashboard()); setError('') }
    catch (err) {
      if (err instanceof ApiError && err.status===401) { setAuthenticated(false); setSession(null) }
      else setError('Telemetry service is temporarily unavailable.')
    }
    finally { setLoading(false) }
  }, [session])

  useEffect(()=>{ dashboardApi.session().then(current=>{setSession(current);setAuthenticated(true)}).catch(()=>{setSession(null);setAuthenticated(false)}) },[])
  useEffect(()=>{
    if(!authenticated||!session?.permissions.includes('monitoring_mode.read')) return
    dashboardApi.monitoringMode().then(result=>{setMonitoringMode(result.mode);setModeState(result)}).catch(()=>setError('Unable to read the active device mode.'))
  },[authenticated,session])
  useEffect(()=>{ if(!authenticated||!session?.permissions.includes('dashboard.read'))return; const first=window.setTimeout(load,0); const id=window.setInterval(load,15000); return()=>{ window.clearTimeout(first); window.clearInterval(id) } },[authenticated,session,load])

  const hasPermission = (permission:string) => session?.permissions.includes(permission) ?? false
  const nav: {id:View,label:string,icon:React.ReactNode,count?:number}[] = [
    ...(hasPermission('dashboard.read')?[{id:'overview' as View,label:'Operations',icon:<LayoutDashboard size={18}/>}]:[]),
    ...(hasPermission('dashboard.read')?[{id:'topology' as View,label:'Network topology',icon:<Network size={18}/>,count:data.topology.length}]:[]),
    ...(hasPermission('inventory.read')?[{id:'inventory' as View,label:'Fleet inventory',icon:<Server size={18}/>,count:data.overview.monitored}]:[]),
    ...(hasPermission('configuration.read')?[{id:'configuration' as View,label:'Switch configuration',icon:<Settings2 size={18}/>}]:[]),
    ...(hasPermission('dashboard.read')?[{id:'alerts' as View,label:'Active alerts',icon:<AlertTriangle size={18}/>,count:data.overview.openAlerts}]:[]),
    ...(hasPermission('audit.read')?[{id:'audit' as View,label:'Audit events',icon:<ClipboardList size={18}/>}]:[]),
    ...(hasPermission('roles.manage')&&hasPermission('users.manage')?[{id:'access' as View,label:'Access control',icon:<ShieldAlert size={18}/>}]:[]),
  ]
  const activeView = nav.some(item=>item.id===view)?view:nav[0]?.id??'overview'

  async function changeMode(nextMode:MonitoringMode) {
    if (!hasPermission('monitoring_mode.manage')||!monitoringMode || nextMode===monitoringMode || changingMode) return
    const targetCount=nextMode==='test'?modeState?.testDeviceCount??0:modeState?.liveDeviceCount??0
    const scope = nextMode==='test'
      ? `This will poll ${targetCount} monitored mock device${targetCount===1?'':'s'}.`
      : `This will stop mock polling and begin polling ${targetCount} monitored real device${targetCount===1?'':'s'}.`
    if (!window.confirm(`Switch NMS to ${nextMode.toUpperCase()} mode? ${scope} Changes reach collectors within about 15 seconds.`)) return
    setChangingMode(true); setError('')
    try {
      const result=await dashboardApi.setMonitoringMode(nextMode)
      setMonitoringMode(result.mode)
      setModeState(result)
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unable to change device mode.')
    } finally { setChangingMode(false) }
  }

  if(authenticated===null) return <div className="grid min-h-screen place-items-center bg-[#07100f] text-emerald-300"><RefreshCw className="animate-spin"/></div>
  if(!authenticated) return <Login onAuthenticated={current=>{setSession(current);setMonitoringMode(null);setModeState(null);setAuthenticated(true)}}/>

<<<<<<< HEAD
  async function signOut() {
    try {
      await dashboardApi.logout()
      setSession(null);setMonitoringMode(null);setModeState(null);setAuthenticated(false)
    }
    catch (err) { setError(err instanceof Error ? err.message : 'Unable to terminate the server session.') }
  }
=======
  const nav: {id:View,label:string,icon:React.ReactNode,count?:number}[] = [
    {id:'overview',label:'Operations',icon:<LayoutDashboard size={18}/>},
    {id:'topology',label:'Network topology',icon:<Network size={18}/>,count:data.topology.length},
    {id:'inventory',label:'Fleet inventory',icon:<Server size={18}/>,count:data.overview.monitored},
    {id:'configuration',label:'Switch configuration',icon:<Settings2 size={18}/>},
    {id:'alerts',label:'Active alerts',icon:<AlertTriangle size={18}/>,count:data.overview.openAlerts},
    {id:'audit',label:'Audit events',icon:<ClipboardList size={18}/>},
    {id:'opmanager',label:'OpManager inventory',icon:<Server size={18}/>},
  ]
>>>>>>> feat/commercial-nms-adoption

  return (
    <div className="min-h-screen bg-[#07100f] text-slate-300">
      {/* Sidebar */}
      <aside className="fixed inset-y-0 left-0 z-20 hidden w-64 flex-col border-r border-white/7 bg-[#091312] lg:flex">
        <div className="flex h-20 items-center gap-3 border-b border-white/7 px-5">
          <img src="/ccl-logo-dark.png" alt="Code Crafted Labs" className="size-10 rounded-full object-cover" />
          <div><p className="text-xs font-bold tracking-wide text-white">CODE CRAFTED LABS</p><p className="text-[10px] uppercase tracking-[.18em] text-[#d6ff8a]">NMS · Command center</p></div>
        </div>
        <nav className="min-h-0 flex-1 overflow-y-auto p-4">
          <p className="px-3 py-3 text-[10px] font-bold uppercase tracking-[.2em] text-slate-600">Monitor</p>
          {nav.map(item=>(
            <button key={item.id} onClick={()=>setView(item.id)}
              className={`mb-1 flex w-full items-center gap-3 rounded-lg px-3 py-2.5 text-sm transition ${activeView===item.id?'bg-emerald-400/10 text-emerald-300':'text-slate-500 hover:bg-white/[.035] hover:text-slate-300'}`}>
              {item.icon}<span className="flex-1 text-left">{item.label}</span>
              {item.count!=null&&<span className="rounded bg-black/20 px-1.5 py-0.5 text-[10px]">{item.count}</span>}
            </button>
          ))}
          {/* Alarm matrix badge */}
          <div className="mt-4 rounded-xl border border-amber-400/20 bg-amber-400/5 p-3">
            <div className="flex items-center gap-2 text-xs font-semibold text-amber-300"><Zap size={13}/>Alarm rules active</div>
            <p className="mt-1.5 text-[10px] leading-relaxed text-slate-500">6 strategies: device-down, link-state, admin/oper mismatch, high CPU, high memory, SNMP failure</p>
          </div>
        </nav>
        <div className="mt-auto border-t border-white/7 p-4">
          <p className="mb-3 px-2 text-[10px] leading-4 tracking-wide text-slate-600">A network operations platform by <span className="text-slate-400">Code Crafted Labs</span></p>
          <div className="mb-3 flex items-center gap-3 rounded-lg bg-white/[.025] p-3">
            <div className="grid size-8 place-items-center rounded-full bg-emerald-400/10 text-emerald-300"><ShieldCheck size={16}/></div>
            <div><p className="text-xs font-medium text-slate-300">{session?.username??'Operator'}</p><p className="text-[10px] text-emerald-400">{session?.role??'Authenticated'} · secure session</p></div>
          </div>
          <button onClick={signOut} className="flex w-full items-center gap-2 px-3 py-2 text-xs text-slate-500 hover:text-rose-300"><LogOut size={15}/>Terminate session</button>
        </div>
      </aside>

      {/* Main content */}
      <div className="lg:pl-64">
        <header className="sticky top-0 z-10 flex h-20 items-center gap-4 border-b border-white/7 bg-[#07100f]/90 px-5 backdrop-blur-xl sm:px-8">
          <div className="lg:hidden flex items-center gap-2"><img src="/ccl-logo-dark.png" alt="Code Crafted Labs" className="size-8 rounded-full object-cover"/><Radio className="text-[#d6ff8a]"/></div>
          <div className="flex-1"/>
          {hasPermission('monitoring_mode.read')&&<label className="flex items-center gap-2 text-xs">
            <span className="hidden text-slate-500 sm:inline">Device mode</span>
            <select aria-label="Device mode" value={monitoringMode ?? ''} disabled={!monitoringMode||changingMode||!hasPermission('monitoring_mode.manage')}
              onChange={event=>changeMode(event.target.value as MonitoringMode)}
              className={`rounded-lg border px-3 py-2 text-xs font-semibold outline-none ${monitoringMode==='production'?'border-rose-400/40 bg-rose-400/10 text-rose-200':'border-emerald-400/30 bg-emerald-400/10 text-emerald-200'} disabled:opacity-60`}>
              <option value="test">TEST · mock devices</option>
              <option value="production">PRODUCTION · real devices</option>
            </select>
          </label>}
          {hasPermission('dashboard.read')&&<button onClick={load} aria-label="Refresh dashboard" className="grid size-9 place-items-center rounded-lg border border-white/8 text-slate-500 hover:text-emerald-300">
            <RefreshCw className={loading?'animate-spin':''} size={16}/>
          </button>}
          {hasPermission('dashboard.read')&&<div className="hidden items-center gap-2 text-xs text-slate-500 sm:flex">
            <span className="size-2 rounded-full bg-emerald-400 shadow-[0_0_8px_#34d399]"/>Pipeline connected
          </div>}
        </header>

        <main className="mx-auto max-w-[1500px] p-5 sm:p-8">
          {!nav.length?<section className="panel p-8 text-center"><h1 className="text-lg font-semibold text-white">No permissions assigned</h1><p className="mt-2 text-sm text-slate-400">Contact an administrator to request access to NMS modules.</p></section>:<>
          <div className="mb-7 flex flex-wrap items-end justify-between gap-3">
            <div>
<<<<<<< HEAD
              <p className="mb-2 flex items-center gap-2 text-xs font-semibold uppercase tracking-[.18em] text-emerald-400"><Activity size={13}/>{activeView==='configuration'?'Change planning':'Live telemetry'}</p>
              <h1 className="text-2xl font-semibold tracking-tight text-white">{nav.find(item=>item.id===activeView)?.label}</h1>
              <p className="mt-1 text-xs text-slate-500">{activeView==='configuration'?'Draft planning only · no commands are sent to devices':monitoringMode==='test'?`Test mode · ${modeState?.testDeviceCount??'…'} monitored mock devices`:monitoringMode==='production'?`Production mode · ${modeState?.liveDeviceCount??'…'} monitored real devices`:'Reading active device mode…'}</p>
=======
              <p className="mb-2 flex items-center gap-2 text-xs font-semibold uppercase tracking-[.18em] text-emerald-400"><Activity size={13}/>{view==='configuration'?'Change planning':'Live telemetry'}</p>
              <h1 className="text-2xl font-semibold tracking-tight text-white">{nav.find(item=>item.id===view)?.label}</h1>
              <p className="mt-1 text-xs text-slate-500">{view==='configuration'?'Draft planning only · no commands are sent to devices':view==='opmanager'?'Read-only view · data from the commercial NMS':monitoringMode==='test'?`Test mode · ${modeState?.testDeviceCount??'…'} monitored mock devices`:monitoringMode==='production'?`Production mode · ${modeState?.liveDeviceCount??'…'} monitored real devices`:'Reading active device mode…'}</p>
>>>>>>> feat/commercial-nms-adoption
            </div>
            <p className="text-xs text-slate-600">Last synchronized {formatTime(data.generatedAt)}</p>
          </div>
          {error&&<div role="alert" className="mb-4 flex items-center gap-2 rounded-lg border border-amber-400/20 bg-amber-400/8 p-3 text-sm text-amber-200"><AlertTriangle size={16}/>{error}</div>}
<<<<<<< HEAD
          {activeView==='overview'&&hasPermission('dashboard.read')&&<Overview data={data}/>}
          {activeView==='topology'&&hasPermission('dashboard.read')&&<TopologyMap data={data}/>}
          {activeView==='inventory'&&hasPermission('inventory.read')&&<InventoryView key={monitoringMode ?? 'loading'} permissions={session?.permissions??[]}/>}
          {activeView==='configuration'&&hasPermission('configuration.read')&&<ConfigurationView canCreateDraft={hasPermission('configuration.draft.create')}/>}
          {activeView==='alerts'&&hasPermission('dashboard.read')&&<Alerts events={data.events}/>}
          {activeView==='audit'&&hasPermission('audit.read')&&<AuditView/>}
          {activeView==='access'&&hasPermission('roles.manage')&&hasPermission('users.manage')&&<AccessControlView permissions={session?.permissions??[]} username={session?.username??''}/>}
          </>}
=======
          {view==='overview'&&<Overview data={data}/>}
          {view==='topology'&&<TopologyMap data={data}/>}
          {view==='inventory'&&<InventoryView key={monitoringMode ?? 'loading'}/>}
          {view==='configuration'&&<ConfigurationView/>}
          {view==='alerts'&&<Alerts events={data.events}/>}
          {view==='audit'&&<AuditView/>}
          {view==='opmanager'&&<OpManagerInventoryView/>}
>>>>>>> feat/commercial-nms-adoption
        </main>
      </div>
    </div>
  )
}
