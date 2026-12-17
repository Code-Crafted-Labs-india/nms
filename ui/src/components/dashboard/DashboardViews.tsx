import { useEffect, useMemo, useState } from 'react'
import type { ReactNode } from 'react'
import { Bell, ChevronDown, ChevronUp, CircleCheck, Cpu, MemoryStick, Network, Search, Server, Wifi, WifiOff } from 'lucide-react'
import { dashboardApi, type DashboardData, type MetricPoint } from '../../api'

// ────────────────────────── SPARKLINE ──────────────────────────
function Sparkline({ points, color = '#34d399' }: { points: MetricPoint[], color?: string }) {
  const values = points.slice(-36).map(point => point.value)
  if (values.length < 2) return <div className="grid h-28 place-items-center text-xs text-slate-600">Awaiting telemetry</div>
  const min = Math.min(...values), max = Math.max(...values), range = Math.max(max - min, 1)
  const line = values.map((value, index) => `${(index / (values.length - 1)) * 300},${100 - ((value - min) / range) * 80}`).join(' ')
  return <svg viewBox="0 0 300 110" className="h-28 w-full overflow-visible" role="img" aria-label="Recent metric trend">{[20, 60, 100].map(y => <line key={y} x1="0" x2="300" y1={y} y2={y} stroke="rgba(148,163,184,.09)" />)}<polyline points={line} fill="none" stroke={color} strokeWidth="2.2" strokeLinejoin="round" strokeLinecap="round" /></svg>
}

// ────────────────────────── STAT CARD ──────────────────────────
function Stat({ label, value, detail, icon, tone = 'emerald' }: { label: string, value: number, detail: string, icon: ReactNode, tone?: 'emerald'|'rose'|'amber'|'sky' }) {
  const tones = { emerald:'text-emerald-300 bg-emerald-400/10 border-emerald-400/20', rose:'text-rose-300 bg-rose-400/10 border-rose-400/20', amber:'text-amber-300 bg-amber-400/10 border-amber-400/20', sky:'text-sky-300 bg-sky-400/10 border-sky-400/20' }
  return <article className="panel p-5"><div className="flex items-start justify-between"><div><p className="label">{label}</p><p className="mt-3 text-3xl font-semibold tracking-tight text-white">{value}</p></div><div className={`grid size-10 place-items-center rounded-lg border ${tones[tone]}`}>{icon}</div></div><p className="mt-4 text-xs text-slate-500">{detail}</p></article>
}

function MetricCard({ title, icon, points, color, suffix }: { title:string, icon:ReactNode, points:MetricPoint[], color:string, suffix:string }) {
  const last = points.at(-1)?.value
  return <article className="panel p-5"><header className="flex items-center justify-between"><div className="flex items-center gap-2 text-sm font-semibold text-slate-200">{icon}{title}</div><div className="text-lg font-semibold text-white">{last == null ? '—' : `${last.toFixed(1)}${suffix}`}</div></header><div className="mt-2"><Sparkline points={points} color={color}/></div></article>
}

// ────────────────────────── DEVICE TABLE ──────────────────────────
function DeviceTable({ devices }: { devices: DashboardData['devices'] }) {
  return <section className="panel overflow-hidden"><header className="flex items-center justify-between border-b border-white/7 px-5 py-4"><div><p className="label">Asset status</p><h2 className="mt-1 font-semibold text-white">Managed infrastructure</h2></div><Network className="text-slate-500" size={20}/></header><div className="overflow-x-auto"><table className="w-full min-w-[700px] text-left text-sm"><thead className="bg-black/10 text-[11px] uppercase tracking-wider text-slate-500"><tr><th>Asset</th><th>Address</th><th>Role</th><th>Location</th><th>Latency</th><th>Status</th></tr></thead><tbody>{devices.map(device=><tr key={device.id} className="border-t border-white/[.055]"><td><div className="font-medium text-slate-200">{device.hostname}</div></td><td className="font-mono text-xs text-slate-400">{device.ipAddress}</td><td>{device.type}</td><td>{device.location}</td><td>{device.rttMs == null ? '—' : `${device.rttMs.toFixed(1)} ms`}</td><td><span className={`status ${device.status === 'online' ? 'status-up':'status-down'}`}><span className="size-1.5 rounded-full bg-current"/>{device.status}</span></td></tr>)}</tbody></table>{!devices.length && <div className="p-10 text-center text-sm text-slate-500">No managed assets returned by the telemetry service.</div>}</div></section>
}

// ────────────────────────── TOPOLOGY ──────────────────────────
export function TopologyMap({ data }: { data: DashboardData }) {
  const [search, setSearch] = useState('')
  const [typeFilter, setTypeFilter] = useState('all')
  const [statusFilter, setStatusFilter] = useState('all')
  const [selectedNode, setSelectedNode] = useState<string|null>(null)
  const [zoom, setZoom] = useState(1)
  const devicesByName = useMemo(() => new Map(data.devices.map(device => [device.hostname, device])), [data.devices])
  const linkCountByName = useMemo(() => {
    const counts = new Map<string,number>()
    data.topology.forEach(edge => {
      counts.set(edge.source,(counts.get(edge.source)??0)+1)
      if(edge.target!==edge.source) counts.set(edge.target,(counts.get(edge.target)??0)+1)
    })
    return counts
  },[data.topology])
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
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-white/7 px-4 py-2 text-[11px] text-slate-500">
        <span>Showing {nodes.length} of {allNodes.length} devices · {visibleEdges.length} visible links</span>
        <div className="flex items-center gap-2" aria-label="Topology zoom controls">
          <button type="button" aria-label="Zoom out topology" title="Zoom out" disabled={zoom<=0.5} onClick={()=>setZoom(current=>Math.max(0.5,Math.round((current-0.1)*10)/10))} className="grid size-7 place-items-center rounded border border-white/10 text-slate-300 hover:bg-white/5 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#d6ff8a] disabled:opacity-40">−</button>
          <span aria-live="polite" className="min-w-12 text-center tabular-nums">{Math.round(zoom*100)}%</span>
          <button type="button" aria-label="Zoom in topology" title="Zoom in" disabled={zoom>=2.5} onClick={()=>setZoom(current=>Math.min(2.5,Math.round((current+0.1)*10)/10))} className="grid size-7 place-items-center rounded border border-white/10 text-slate-300 hover:bg-white/5 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#d6ff8a] disabled:opacity-40">+</button>
          <button type="button" onClick={()=>setZoom(1)} disabled={zoom===1} className="rounded border border-white/10 px-2 py-1 text-slate-400 hover:bg-white/5 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#d6ff8a] disabled:opacity-40">Reset</button>
        </div>
      </div>
      <div className="max-h-[72vh] min-h-[480px] overflow-auto bg-[radial-gradient(circle_at_center,rgba(52,211,153,.045),transparent_48%)] p-3">
        {nodes.length ? <svg width={Math.round(canvasWidth*zoom)} height={Math.round(canvasHeight*zoom)} viewBox={`0 0 ${canvasWidth} ${canvasHeight}`} role="img" aria-label={`Network topology showing ${nodes.length} devices and ${visibleEdges.length} links at ${Math.round(zoom*100)} percent zoom`}>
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
            const degree = linkCountByName.get(node.name)??0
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
const defaultDashboardWidgets = ['summary','latency','posture','resources','devices'] as const
type DashboardWidgetId = typeof defaultDashboardWidgets[number]
const defaultDashboardWidgetList:DashboardWidgetId[] = [...defaultDashboardWidgets]
const dashboardWidgetLabels: Record<DashboardWidgetId,string> = {
  summary:'Fleet summary',
  latency:'Network latency',
  posture:'Fleet posture',
  resources:'CPU and memory',
  devices:'Managed infrastructure',
}

function DashboardSummary({ data }: { data:DashboardData }) {
  const health = data.overview.monitored ? Math.round(data.overview.online / data.overview.monitored * 100) : 0
  return <section className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
    <Stat label="Monitored assets" value={data.overview.monitored} detail="Inventory under active supervision" icon={<Server size={19}/>} tone="sky"/>
    <Stat label="Operational" value={data.overview.online} detail={`${health}% fleet availability`} icon={<Wifi size={19}/>}/>
    <Stat label="Unreachable" value={data.overview.offline} detail="No response within five minutes" icon={<WifiOff size={19}/>} tone="rose"/>
    <Stat label="Open alerts" value={data.overview.openAlerts} detail="Unresolved operational events" icon={<Bell size={19}/>} tone="amber"/>
  </section>
}

function NetworkLatencyWidget({ points }: { points:MetricPoint[] }) {
  return <article className="panel p-5">
    <header className="flex items-center justify-between">
      <div><p className="label">Network latency</p><h2 className="mt-1 font-semibold text-white">Response time · last 30 minutes</h2></div>
      <div className="flex items-center gap-2 text-xs text-emerald-300"><span className="size-2 rounded-full bg-emerald-400"/>Live</div>
    </header>
    <div className="mt-5"><Sparkline points={points}/></div>
  </article>
}

function FleetPostureWidget({ data }: { data:DashboardData }) {
  const health = data.overview.monitored ? Math.round(data.overview.online / data.overview.monitored * 100) : 0
  return <article className="panel p-5">
    <p className="label">Fleet posture</p>
    <div className="mt-5 flex items-center gap-6">
      <div className="relative grid size-28 shrink-0 place-items-center rounded-full" style={{background:`conic-gradient(#34d399 ${health}%, #25302e 0)`}}>
        <div className="grid size-20 place-items-center rounded-full bg-[#0d1817]"><span className="text-2xl font-semibold text-white">{health}%</span></div>
      </div>
      <div className="w-full space-y-3 text-sm">
        <div className="flex justify-between text-slate-400"><span>Operational</span><strong className="text-emerald-300">{data.overview.online}</strong></div>
        <div className="h-px bg-white/8"/>
        <div className="flex justify-between text-slate-400"><span>Unreachable</span><strong className="text-rose-300">{data.overview.offline}</strong></div>
        <div className="h-px bg-white/8"/>
        <div className="flex justify-between text-slate-400"><span>Unclassified</span><strong className="text-slate-200">{Math.max(data.overview.monitored-data.overview.online-data.overview.offline,0)}</strong></div>
      </div>
    </div>
  </article>
}

export function Overview({ data, canCustomize }: { data:DashboardData; canCustomize:boolean }) {
  const [widgets,setWidgets] = useState<DashboardWidgetId[]>(defaultDashboardWidgetList)
  const [customizing,setCustomizing] = useState(false)
  const [loadingLayout,setLoadingLayout] = useState(canCustomize)
  const [savingLayout,setSavingLayout] = useState(false)
  const [layoutError,setLayoutError] = useState('')
  const [layoutNotice,setLayoutNotice] = useState('')
  const latency = useMemo(() => data.latency.slice(-80), [data.latency])

  useEffect(() => {
    if (!canCustomize) return
    let active = true
    dashboardApi.dashboardLayout()
      .then(layout => {
        if (!active) return
        const savedWidgets = Array.isArray(layout.widgets) ? layout.widgets : []
        const valid = [...new Set(savedWidgets.filter((item):item is DashboardWidgetId =>
          defaultDashboardWidgets.some(known=>known===item)))]
        setWidgets(valid.length ? valid : defaultDashboardWidgetList)
      })
      .catch(() => { if (active) setLayoutError('Could not load your saved dashboard layout.') })
      .finally(() => { if (active) setLoadingLayout(false) })
    return () => { active = false }
  }, [canCustomize])

  function toggleWidget(widget:DashboardWidgetId, enabled:boolean) {
    setLayoutNotice('')
    setWidgets(current => {
      if (enabled) return current.includes(widget) ? current : [...current,widget]
      if (current.length===1) return current
      return current.filter(item=>item!==widget)
    })
  }
  function moveWidget(index:number, offset:-1|1) {
    setLayoutNotice('')
    setWidgets(current => {
      const target=index+offset
      if (target<0 || target>=current.length) return current
      const next=[...current]
      ;[next[index],next[target]]=[next[target],next[index]]
      return next
    })
  }
  async function saveLayout() {
    setSavingLayout(true);setLayoutError('');setLayoutNotice('')
    try {
      await dashboardApi.saveDashboardLayout(widgets)
      setLayoutNotice('Dashboard layout saved.')
      setCustomizing(false)
    } catch (err) {
      setLayoutError(err instanceof Error ? err.message : 'Could not save your dashboard layout.')
    } finally { setSavingLayout(false) }
  }

  const widgetContent:Record<DashboardWidgetId,ReactNode> = {
    summary:<DashboardSummary data={data}/>,
    latency:<NetworkLatencyWidget points={latency}/>,
    posture:<FleetPostureWidget data={data}/>,
    resources:<section className="grid gap-4 sm:grid-cols-2"><MetricCard title="CPU utilization" icon={<Cpu size={17}/>} points={data.cpu} color="#38bdf8" suffix="%"/><MetricCard title="Memory utilization" icon={<MemoryStick size={17}/>} points={data.memory} color="#a78bfa" suffix="%"/></section>,
    devices:<DeviceTable devices={data.devices.slice(0,6)}/>,
  }

  return <div className="space-y-4">
    {canCustomize&&<section className="panel p-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div><p className="label">Dashboard layout</p><p className="mt-1 text-xs text-slate-500">Choose widgets and order for your operator account.</p></div>
        <button type="button" onClick={()=>{setCustomizing(value=>!value);setLayoutError('');setLayoutNotice('')}} disabled={loadingLayout||savingLayout} className="rounded-lg border border-white/10 px-3 py-2 text-xs font-semibold text-slate-200 hover:bg-white/5 disabled:opacity-50">
          {loadingLayout?'Loading layout…':customizing?'Close editor':'Customize dashboard'}
        </button>
      </div>
      {customizing&&<div className="mt-4 border-t border-white/8 pt-4">
        <ul className="space-y-2">
          {defaultDashboardWidgets.map(widget=>{
            const index=widgets.indexOf(widget)
            const enabled=index>=0
            return <li key={widget} className="flex flex-wrap items-center gap-3 rounded-lg border border-white/8 bg-white/[.02] px-3 py-2">
              <label className="flex min-w-0 flex-1 items-center gap-2 text-sm text-slate-200">
                <input type="checkbox" checked={enabled} disabled={enabled&&widgets.length===1} onChange={event=>toggleWidget(widget,event.target.checked)} className="accent-[#d6ff8a]"/>
                {dashboardWidgetLabels[widget]}
              </label>
              {enabled&&<div className="flex gap-1">
                <button type="button" aria-label={`Move ${dashboardWidgetLabels[widget]} up`} title="Move up" disabled={index===0} onClick={()=>moveWidget(index,-1)} className="grid size-8 place-items-center rounded border border-white/10 text-slate-300 hover:bg-white/5 disabled:opacity-35"><ChevronUp size={15}/></button>
                <button type="button" aria-label={`Move ${dashboardWidgetLabels[widget]} down`} title="Move down" disabled={index===widgets.length-1} onClick={()=>moveWidget(index,1)} className="grid size-8 place-items-center rounded border border-white/10 text-slate-300 hover:bg-white/5 disabled:opacity-35"><ChevronDown size={15}/></button>
              </div>}
            </li>
          })}
        </ul>
        <div className="mt-3 flex flex-wrap items-center justify-between gap-3">
          {layoutError?<p role="alert" className="text-xs text-rose-300">{layoutError}</p>:layoutNotice?<p role="status" className="text-xs text-emerald-300">{layoutNotice}</p>:<span/>}
          <div className="flex gap-2">
            <button type="button" onClick={()=>{setWidgets(defaultDashboardWidgetList);setLayoutError('');setLayoutNotice('')}} disabled={savingLayout} className="rounded-lg border border-white/10 px-3 py-2 text-xs text-slate-400 hover:text-white">Reset default</button>
            <button type="button" onClick={saveLayout} disabled={savingLayout||widgets.length===0} className="rounded-lg bg-[#d6ff8a] px-3 py-2 text-xs font-bold text-[#10150b] disabled:opacity-50">{savingLayout?'Saving…':'Save layout'}</button>
          </div>
        </div>
      </div>}
      {!customizing&&layoutError&&<p role="alert" className="mt-3 text-xs text-amber-300">{layoutError}</p>}
      {!customizing&&layoutNotice&&<p role="status" className="mt-3 text-xs text-emerald-300">{layoutNotice}</p>}
    </section>}
    <div className="grid gap-4 xl:grid-cols-2">
      {widgets.map(widget=><div key={widget} data-dashboard-widget={widget} className={widget==='summary'||widget==='resources'||widget==='devices'?'min-w-0 xl:col-span-2':'min-w-0'}>{widgetContent[widget]}</div>)}
      {!widgets.length&&<p className="panel p-8 text-center text-sm text-slate-500">Choose at least one dashboard widget.</p>}
    </div>
  </div>
}
