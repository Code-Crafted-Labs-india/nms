import { useCallback, useEffect, useState } from 'react'
import type { FormEvent } from 'react'
import { AlertTriangle, CircleCheck } from 'lucide-react'
import { dashboardApi, type DashboardData, type MaintenanceWindow, type NotificationPolicy } from '../../api'
import { formatTime } from '../../utils/format'

// ────────────────────────── ALERT OPERATIONS ──────────────────────────
export function NotificationPolicyView({ canManage }: { canManage:boolean }) {
  const [policies,setPolicies]=useState<NotificationPolicy[]>([])
  const [windows,setWindows]=useState<MaintenanceWindow[]>([])
  const [loading,setLoading]=useState(true)
  const [error,setError]=useState('')
  const [name,setName]=useState('')
  const [severity,setSeverity]=useState('ALL')
  const [targetType,setTargetType]=useState<'webhook'|'email'>('webhook')
  const [target,setTarget]=useState('')
  const [windowName,setWindowName]=useState('')
  const [startsAt,setStartsAt]=useState('')
  const [endsAt,setEndsAt]=useState('')
  const [reason,setReason]=useState('')
  const load=useCallback(async()=>{
    setLoading(true);setError('')
    try {
      const [policyResult,windowResult]=await Promise.all([dashboardApi.notifications(),dashboardApi.maintenanceWindows()])
      setPolicies(policyResult.policies??[])
      setWindows(windowResult.windows??[])
    } catch { setError('Unable to load notification policies or maintenance windows.') }
    finally { setLoading(false) }
  },[])
  useEffect(()=>{load()},[load])
  async function createPolicy(event:FormEvent) {
    event.preventDefault(); setError('')
    try { await dashboardApi.createNotification({name:name.trim(),enabled:true,severityFilter:severity,targetType,target:target.trim()}); setName('');setTarget('');await load() }
    catch (err) { setError(err instanceof Error?err.message:'Unable to create notification policy.') }
  }
  async function createWindow(event:FormEvent) {
    event.preventDefault(); setError('')
    try { await dashboardApi.createMaintenanceWindow({name:windowName.trim(),deviceId:null,startsAt:new Date(startsAt).toISOString(),endsAt:new Date(endsAt).toISOString(),reason:reason.trim()}); setWindowName('');setStartsAt('');setEndsAt('');setReason('');await load() }
    catch (err) { setError(err instanceof Error?err.message:'Unable to create maintenance window.') }
  }
  return <div className="grid gap-4 xl:grid-cols-2">
    <section className="panel p-5">
      <header><p className="label">Alarm delivery</p><h2 className="mt-1 text-lg font-semibold text-white">Notification policies</h2></header>
      {canManage&&<form onSubmit={createPolicy} className="mt-4 grid gap-3">
        <input aria-label="Policy name" className="rounded-lg border border-white/10 bg-[#080f0e] px-3 py-2 text-sm" value={name} onChange={e=>setName(e.target.value)} required placeholder="Policy name"/>
        <div className="grid grid-cols-2 gap-3">
          <select aria-label="Severity" className="rounded-lg border border-white/10 bg-[#080f0e] px-3 py-2 text-sm" value={severity} onChange={e=>setSeverity(e.target.value)}><option>ALL</option><option>INFO</option><option>WARNING</option><option>CRITICAL</option></select>
          <select aria-label="Target type" className="rounded-lg border border-white/10 bg-[#080f0e] px-3 py-2 text-sm" value={targetType} onChange={e=>setTargetType(e.target.value as 'webhook'|'email')}><option value="webhook">Webhook</option><option value="email">Email</option></select>
        </div>
        <input aria-label="Delivery target" className="rounded-lg border border-white/10 bg-[#080f0e] px-3 py-2 text-sm" value={target} onChange={e=>setTarget(e.target.value)} required placeholder={targetType==='webhook'?'https://hooks.example/nms':'ops@example.com'}/>
        <button className="rounded-lg bg-[#d6ff8a] px-3 py-2 text-xs font-bold text-[#10150b]">Add policy</button>
      </form>}
      {error&&<p role="alert" className="mt-3 text-xs text-rose-300">{error}</p>}
      {loading?<p className="mt-5 text-xs text-slate-500">Loading…</p>:<div className="mt-5 divide-y divide-white/[.06]">{policies.map(policy=><div key={policy.id} className="py-3"><p className="text-sm text-slate-200">{policy.name}</p><p className="mt-1 text-xs text-slate-500">{policy.severityFilter} · {policy.targetType} · {policy.target}</p></div>)}{!policies.length&&<p className="py-6 text-xs text-slate-500">No notification policies configured.</p>}</div>}
    </section>
    <section className="panel p-5">
      <header><p className="label">Planned service impact</p><h2 className="mt-1 text-lg font-semibold text-white">Maintenance windows</h2></header>
      {canManage&&<form onSubmit={createWindow} className="mt-4 grid gap-3">
        <input aria-label="Window name" className="rounded-lg border border-white/10 bg-[#080f0e] px-3 py-2 text-sm" value={windowName} onChange={e=>setWindowName(e.target.value)} required placeholder="Window name"/>
        <input aria-label="Starts at" type="datetime-local" className="rounded-lg border border-white/10 bg-[#080f0e] px-3 py-2 text-sm" value={startsAt} onChange={e=>setStartsAt(e.target.value)} required/>
        <input aria-label="Ends at" type="datetime-local" className="rounded-lg border border-white/10 bg-[#080f0e] px-3 py-2 text-sm" value={endsAt} onChange={e=>setEndsAt(e.target.value)} required/>
        <input aria-label="Window reason" className="rounded-lg border border-white/10 bg-[#080f0e] px-3 py-2 text-sm" value={reason} onChange={e=>setReason(e.target.value)} placeholder="Reason"/>
        <button className="rounded-lg border border-amber-400/20 px-3 py-2 text-xs font-semibold text-amber-300">Add window</button>
      </form>}
      <div className="mt-5 divide-y divide-white/[.06]">{windows.map(window=><div key={window.id} className="py-3"><p className="text-sm text-slate-200">{window.name}</p><p className="mt-1 text-xs text-slate-500">{formatTime(window.startsAt)} → {formatTime(window.endsAt)} · {window.hostname||'All devices'}</p></div>)}{!windows.length&&<p className="py-6 text-xs text-slate-500">No active maintenance windows.</p>}</div>
    </section>
  </div>
}

// ────────────────────────── ALERTS ──────────────────────────
export function Alerts({ events, permissions, onChanged }: { events: DashboardData['events']; permissions:string[]; onChanged:()=>void }) {
  const [busyId, setBusyId] = useState<number|null>(null)
  async function acknowledge(id:number) {
    setBusyId(id)
    try { await dashboardApi.acknowledgeAlarm(id); onChanged() } finally { setBusyId(null) }
  }
  async function suppress(id:number) {
    const minutesText = window.prompt('Suppress for how many minutes? (1–10080)', '60')
    if (!minutesText) return
    const minutes = Number(minutesText)
    if (!Number.isInteger(minutes)||minutes<1||minutes>10080) return
    const reason = window.prompt('Optional suppression reason', '') ?? ''
    setBusyId(id)
    try { await dashboardApi.suppressAlarm(id, minutes, reason); onChanged() } finally { setBusyId(null) }
  }
  async function assign(id:number) {
    const assignee = window.prompt('Assign this alarm to:', '')?.trim()
    if (!assignee) return
    setBusyId(id)
    try { await dashboardApi.assignAlarm(id, assignee); onChanged() } finally { setBusyId(null) }
  }
  return <section className="panel overflow-hidden">
    <header className="border-b border-white/7 px-5 py-5"><p className="label">Event stream</p><h2 className="mt-1 text-lg font-semibold text-white">Active alerts</h2></header>
    <div className="divide-y divide-white/[.06]">{events.map((event,index)=><article key={`${event.time}-${index}`} className="flex gap-4 p-5">
      <div className={`mt-0.5 grid size-9 shrink-0 place-items-center rounded-lg ${event.severity==='CRITICAL'?'bg-rose-400/10 text-rose-300':'bg-amber-400/10 text-amber-300'}`}><AlertTriangle size={17}/></div>
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-2"><strong className="text-sm text-slate-200">{event.type}</strong><span className="text-xs text-slate-500">{event.device}</span>{event.acknowledged&&<span className="rounded border border-sky-400/20 bg-sky-400/8 px-2 py-0.5 text-[10px] text-sky-300">Acknowledged</span>}{event.assignedTo&&<span className="rounded border border-violet-400/20 bg-violet-400/8 px-2 py-0.5 text-[10px] text-violet-300">Assigned: {event.assignedTo}</span>}</div>
        <p className="mt-1 text-sm text-slate-400">{event.message}</p><time className="mt-2 block text-xs text-slate-600">{formatTime(event.time)}</time>
      </div>
      <div className="flex shrink-0 items-start gap-2">
        {permissions.includes('alarms.acknowledge')&&<button disabled={busyId===event.id||event.acknowledged} onClick={()=>acknowledge(event.id)} className="rounded-lg border border-sky-400/20 px-3 py-2 text-xs text-sky-300 hover:bg-sky-400/8 disabled:opacity-50">{busyId===event.id?'Working…':'Acknowledge'}</button>}
        {permissions.includes('alarms.assign')&&<button disabled={busyId===event.id} onClick={()=>assign(event.id)} className="rounded-lg border border-violet-400/20 px-3 py-2 text-xs text-violet-300 hover:bg-violet-400/8 disabled:opacity-50">Assign</button>}
        {permissions.includes('alarms.suppress')&&<button disabled={busyId===event.id} onClick={()=>suppress(event.id)} className="rounded-lg border border-amber-400/20 px-3 py-2 text-xs text-amber-300 hover:bg-amber-400/8 disabled:opacity-50">Suppress</button>}
      </div>
    </article>)}{!events.length&&<div className="grid place-items-center gap-3 p-16 text-sm text-slate-500"><CircleCheck size={28} className="text-emerald-400"/>No unresolved alerts</div>}</div>
  </section>
}
