import { useCallback, useEffect, useState } from 'react'
import { AlertTriangle, CheckCircle, CircleCheck, Cpu, MemoryStick, RefreshCw, X } from 'lucide-react'
import { dashboardApi, type DeviceAlarm, type DeviceDetail, type DeviceInterface, type InterfaceHistory } from '../../api'
import { formatTime } from '../../utils/format'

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
        {!alarm.resolved && alarm.acknowledged && <span className="rounded border border-sky-400/20 bg-sky-400/8 px-1.5 py-0.5 text-[10px] text-sky-300">acknowledged</span>}
        {!alarm.resolved && alarm.suppressedUntil && new Date(alarm.suppressedUntil).getTime() > Date.now() && <span className="rounded border border-amber-400/20 bg-amber-400/8 px-1.5 py-0.5 text-[10px] text-amber-300">suppressed</span>}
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

function HistoryChart({ history, series }: {
  history: InterfaceHistory
  series: 'rate'|'utilization'|'errors'
}) {
  const points = history.points
  if (points.length < 2) return <div className="grid h-48 place-items-center text-xs text-slate-600">Awaiting interface samples</div>

  const keys = series === 'rate'
    ? ['rxBps','txBps'] as const
    : series === 'utilization'
      ? ['rxUtilizationPct','txUtilizationPct'] as const
      : ['rxErrorsDelta','txErrorsDelta','rxDiscardsDelta','txDiscardsDelta'] as const
  const values = points.flatMap(point => keys.map(key => point[key]).filter((value): value is number => value != null))
  const max = Math.max(1, ...values)
  const colors = ['#34d399','#38bdf8','#fb7185','#f59e0b']
  return <div className="h-48">
    <svg viewBox="0 0 600 180" role="img" aria-label={`${series} history for ${history.ifDescr}`} className="h-full w-full overflow-visible">
      {[0,0.25,0.5,0.75,1].map(v => <line key={v} x1="0" x2="600" y1={180*v} y2={180*v} stroke="rgba(255,255,255,.06)" />)}
      {keys.map((key,index) => {
        const seriesValues = points.map(point => point[key]).filter((value): value is number => value != null)
        if (seriesValues.length < 2) return null
        const seriesPoints = points.flatMap((point,pointIndex) => point[key] == null ? [] : [[pointIndex/(points.length-1)*600,180-(point[key] as number/max)*160] as [number,number]])
        const polyline = seriesPoints.map(([x,y]) => `${x},${y}`).join(' ')
        return <polyline key={key} points={polyline} fill="none" stroke={colors[index]} strokeWidth="2" strokeLinejoin="round" strokeLinecap="round" />
      })}
    </svg>
  </div>
}

export function DeviceDetailPanel({ deviceId, onClose, canResolveAlarms }: { deviceId: number; onClose: () => void; canResolveAlarms:boolean }) {
  const [detail, setDetail] = useState<DeviceDetail | null>(null)
  const [loading, setLoading] = useState(true)
  const [tab, setTab] = useState<'overview'|'interfaces'|'alarms'>('overview')
  const [selectedIfIndex, setSelectedIfIndex] = useState<number|null>(null)
  const [historyMinutes, setHistoryMinutes] = useState(60)
  const [history, setHistory] = useState<InterfaceHistory|null>(null)
  const [historyLoading, setHistoryLoading] = useState(false)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const result = await dashboardApi.deviceDetail(deviceId)
      setDetail(result)
      setSelectedIfIndex(current => current ?? result.interfaces[0]?.ifIndex ?? null)
    } finally { setLoading(false) }
  }, [deviceId])

  useEffect(() => { load() }, [load])

  useEffect(() => {
    if (tab !== 'interfaces' || selectedIfIndex == null) return
    let cancelled = false
    setHistoryLoading(true)
    dashboardApi.interfaceHistory(deviceId, selectedIfIndex, historyMinutes)
      .then(result => { if (!cancelled) setHistory(result) })
      .catch(() => { if (!cancelled) setHistory(null) })
      .finally(() => { if (!cancelled) setHistoryLoading(false) })
    return () => { cancelled = true }
  }, [deviceId, tab, selectedIfIndex, historyMinutes])

  async function resolveAlarm(id: number) {
    const note = window.prompt('Optional resolution note', '') ?? ''
    await dashboardApi.resolveAlarm(id, note)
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
              { label: 'Asset tag', value: detail.assetTag || '—' },
              { label: 'Serial number', value: detail.serialNumber || '—' },
              { label: 'CPU', value: detail.cpuModel || '—' },
              { label: 'Firmware', value: detail.firmwareVersion || '—' },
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
              <div className="space-y-4">
                <div className="flex flex-wrap items-center gap-2">
                  <select aria-label="Interface" value={selectedIfIndex ?? ''} onChange={e=>setSelectedIfIndex(Number(e.target.value))}
                    className="rounded-lg border border-white/10 bg-[#080f0e] px-3 py-2 text-sm text-slate-200">
                    {detail.interfaces.map(iface => <option key={iface.id} value={iface.ifIndex}>{iface.ifDescr}</option>)}
                  </select>
                  <select aria-label="History range" value={historyMinutes} onChange={e=>setHistoryMinutes(Number(e.target.value))}
                    className="rounded-lg border border-white/10 bg-[#080f0e] px-3 py-2 text-sm text-slate-200">
                    <option value={60}>Last hour</option>
                    <option value={360}>Last 6 hours</option>
                    <option value={1440}>Last 24 hours</option>
                  </select>
                </div>
                {historyLoading && <div className="grid h-48 place-items-center"><RefreshCw className="animate-spin text-emerald-400" size={20}/></div>}
                {!historyLoading && history && <>
                  <div className="grid gap-3 xl:grid-cols-2">
                    <article className="rounded-xl border border-white/8 bg-white/[.02] p-4"><p className="label">Receive / transmit rate</p><HistoryChart history={history} series="rate"/></article>
                    <article className="rounded-xl border border-white/8 bg-white/[.02] p-4"><p className="label">Receive / transmit utilization</p><HistoryChart history={history} series="utilization"/></article>
                  </div>
                  <article className="rounded-xl border border-white/8 bg-white/[.02] p-4"><p className="label">Errors and discards</p><HistoryChart history={history} series="errors"/></article>
                </>}
                <div className="overflow-x-auto">
                  <table className="w-full min-w-[500px] text-left">
                    <thead className="text-[10px] uppercase tracking-wider text-slate-600">
                      <tr><th className="pb-2 pr-3">Interface</th><th className="pb-2">State</th><th className="pb-2">Capacity</th><th className="pb-2">Receive rate / use</th><th className="pb-2">Transmit rate / use</th><th className="pb-2">Errors</th></tr>
                    </thead>
                    <tbody>{detail.interfaces.map(iface => <InterfaceRow key={iface.id} iface={iface}/>)}</tbody>
                  </table>
                  {!detail.interfaces.length && <p className="py-8 text-center text-sm text-slate-500">No interface data available.</p>}
                </div>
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
